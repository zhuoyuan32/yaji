package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image/png"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// A block of a note — a display formula, or a fence this app draws — is drawn by
// the original's page, and the page draws it once: what it painted is kept, and
// the block draws that picture from then on. A page per block costs a WebKit view
// for every formula on screen (see editor_overlay.go); a picture costs a bitmap,
// and the editor lays it out like any block, scrolls it and clicks it.
//
// A picture is keyed by what it shows and the width and faces it was drawn with:
// another width, another theme or another font is another picture, and the block
// goes back to the page until that one is drawn.

// blockPicturesOn says whether a block is kept as a picture of the page's
// drawing of it. Off for now: the pictures the page paints here are laid out in
// the fallback font — left-aligned and smaller than the reader's — so a block
// drawn from one looks nothing like the reading column. Blocks are drawn by the
// page itself until that is fixed (see docs/next-editor-overlay.md).
const blockPicturesOn = false

// blockPicture is one block, as the page painted it.
type blockPicture struct {
	bitmap *ui.Bitmap
	// width and height are the DIPs it is drawn at: the width the block was
	// drawn at, and the height the page measured for it.
	width, height float32
	// used orders the cache by use, so that a long session does not keep every
	// picture ever drawn.
	used uint64
	// pixels is how many the picture takes, which the cache is bounded by: a
	// Retina capture of a wide block is a megabyte or two.
	pixels int
}

var blockPictures = struct {
	sync.Mutex
	m      map[string]*blockPicture
	used   uint64
	pixels int
}{m: map[string]*blockPicture{}}

// blockPictureEpoch ticks when a picture arrives: the block that the app drew
// itself is made again from the picture on the frame after.
var blockPictureEpoch = ui.NewSignal(0)

// blockPictureKey names the picture of a block: the page's HTML for it, and the
// faces and inks the page is given. The width it was drawn at is kept with the
// picture, since another width is another picture of the same block.
func blockPictureKey(markup, css string) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s", markup, css))
	return hex.EncodeToString(sum[:12])
}

// blockPictureOf returns the picture of a block drawn at width, and whether the
// page has painted one: a picture of another width is another picture, and the
// block draws the app's own until this one has been painted.
func blockPictureOf(key string, width float32) (*blockPicture, bool) {
	blockPictures.Lock()
	defer blockPictures.Unlock()
	p, ok := blockPictures.m[key]
	if !ok || abs32(p.width-width) > 1 {
		return nil, false
	}
	blockPictures.used++
	p.used = blockPictures.used
	return p, true
}

// putBlockPicture keeps what the page painted for a block, as the PNG it
// returned, drawn at width by height DIPs. It reports whether the block has a
// picture now.
func putBlockPicture(key string, pngBytes []byte, width, height float32) bool {
	if width <= 0 || height <= 0 {
		return false
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return false
	}
	px := img.Bounds().Dx() * img.Bounds().Dy()
	p := &blockPicture{bitmap: ui.NewBitmap(img), width: width, height: height, pixels: px}
	blockPictures.Lock()
	blockPictures.used++
	p.used = blockPictures.used
	if old, ok := blockPictures.m[key]; ok {
		blockPictures.pixels -= old.pixels
	}
	blockPictures.pixels += p.pixels
	blockPictures.m[key] = p
	pruneBlockPictures()
	blockPictures.Unlock()
	return true
}

// The cache is bounded twice: by how many pictures, and by how many pixels they
// take, since a picture is a bitmap the renderer keeps on the GPU.
const (
	blockPictureLimit  = 96
	blockPicturePixels = 24 << 20
)

// pruneBlockPictures drops the pictures used longest ago until the cache is within
// its bounds. It is called with the cache's lock held.
func pruneBlockPictures() {
	for len(blockPictures.m) > blockPictureLimit || blockPictures.pixels > blockPicturePixels {
		var oldest string
		at := ^uint64(0)
		for key, p := range blockPictures.m {
			if p.used < at {
				oldest, at = key, p.used
			}
		}
		if p, ok := blockPictures.m[oldest]; ok {
			blockPictures.pixels -= p.pixels
			delete(blockPictures.m, oldest)
			continue
		}
		break
	}
}

// blockPictureCSS is the faces and inks the page is given, which a picture is
// drawn with: the app sets it, and nil — before the window exists, or in the
// tests' bare app — leaves every block drawn by this app's own renderer.
var blockPictureCSS func() string

// blockFaceFor is blockFace for a block's attachment: the key is the Markdown the
// attachment writes itself back as, which is what the page is handed to draw, and
// what the overlay keeps its picture under.
func blockFaceFor(at *richtext.Attachment, width float32, native func(width float32) ui.Element, onClick func()) ui.Element {
	markup, ok := markupOfAttachment(at)
	if !blockPicturesOn || !ok || blockPictureCSS == nil {
		child := native(width)
		if onClick != nil {
			child.OnClick(onClick)
		}
		return child
	}
	return blockFace(blockPictureKey(markup, blockPictureCSS()), width, native, onClick)
}

// markupOfAttachment is the HTML the page draws for a block's attachment: the
// Markdown the attachment writes itself back as. It reports false for an
// attachment that is not a display formula or a fence this app draws.
func markupOfAttachment(at *richtext.Attachment) (string, bool) {
	if at == nil {
		return "", false
	}
	switch data := at.Data.(type) {
	case *richtext.MathText:
		if !data.Display {
			return "", false
		}
		return overlayBlockHTML(data.Markdown())
	case *richtext.FenceText:
		return overlayBlockHTML(data.Markdown())
	}
	return "", false
}

// blockFace is the element a block shows: what the page painted for it when it
// has painted one, and the app's own drawing until then. It makes its child again
// when a picture arrives, which is how a block already on screen switches from one
// drawing of it to the other.
//
// The width is the block's, the one its picture was drawn at: a block laid out at
// another width is another picture, and draws the app's own until it has one.
func blockFace(key string, width float32, native func(width float32) ui.Element, onClick func()) ui.Element {
	el := ui.Box().Style(s.Width(width), s.MinWidth(width))
	el.Children(func() {
		ui.Dynamic(func() {
			blockPictureEpoch.Get()
			if p, ok := blockPictureOf(key, width); ok {
				img := ui.Image(p.bitmap).Style(s.Width(p.width), s.Height(p.height))
				if onClick != nil {
					img.OnClick(onClick)
				}
				return
			}
			child := native(width)
			if onClick != nil {
				child.OnClick(onClick)
			}
		})
	})
	return el
}
