package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Image export draws the note the way the preview draws it — the same function,
// off the window and on the CPU — so the picture holds the whole note rather
// than the part on screen, as the original prints its preview webview. The page
// is the reading measure the settings choose, and the ink is cropped of the
// paper below it.

const (
	exportImageMinHeight float32 = 320
	exportImageMaxHeight float32 = 12000
)

// noteImage renders one note as the preview shows it.
func (a *notebookApp) noteImage(n *editorSession) (image.Image, error) {
	p := a.workspace.prefs.Peek()
	width := previewWidthOf(p)
	// The preview draws its own images and Markdown; it reads the note's body.
	view := func() {
		ui.Column().Style(
			s.Width(width), s.Background(func() s.Color { return a.pageFill() }),
			s.Padding(12, 32), s.Gap(10),
		).Children(func() { a.preview(n, false) })
	}
	// A page generously taller than the note: the preview lays its text out at
	// its own height and leaves the rest as paper, which the crop trims.
	img, err := renderOffscreen(view, width, estimateNoteHeight(n.body(), previewSizeOf(p), p.LineHeight))
	if err != nil {
		return nil, err
	}
	return cropToInk(img), nil
}

// renderOffscreen paints view into a page of width×height and returns it.
func renderOffscreen(view func(), width, height float32) (*image.RGBA, error) {
	tester := ui.NewTester(view, width, height)
	tester.Frame()
	return tester.Image(), nil
}

// estimateNoteHeight guesses the page a body needs, generously: one line per
// line, at the line height, with room for headings, wrapping and images.
func estimateNoteHeight(body string, size float32, lineHeight float64) float32 {
	lines := float32(1)
	for _, r := range body {
		if r == '\n' {
			lines++
		}
	}
	if size <= 0 {
		size = 16
	}
	if lineHeight <= 0 {
		lineHeight = 1.3
	}
	// Generous on purpose: the paper below the note costs nothing once cropped,
	// while a page too short would cut the note off.
	height := lines*size*float32(lineHeight)*2.6 + exportImageMinHeight
	if height < 1600 {
		return 1600
	}
	if height > exportImageMaxHeight {
		return exportImageMaxHeight
	}
	return height
}

// cropToInk trims the paper below the last ink row, keeping a small margin.
func cropToInk(img *image.RGBA) image.Image {
	b := img.Bounds()
	paper := paperOf(img)
	last := b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x += 3 {
			if colorDiff(img.RGBAAt(x, y), paper) > 12 {
				last = y
				break
			}
		}
	}
	bottom := last + 48
	if bottom > b.Max.Y {
		bottom = b.Max.Y
	}
	return img.SubImage(image.Rect(b.Min.X, b.Min.Y, b.Max.X, bottom))
}

// paperOf is the page's own colour, read from a corner the note cannot reach.
func paperOf(img *image.RGBA) color.RGBA {
	b := img.Bounds()
	c := img.RGBAAt(b.Min.X+1, b.Min.Y+1)
	c.A = 255
	return c
}

// colorDiff is the largest channel difference between two colours.
func colorDiff(a, b color.RGBA) int {
	worst := 0
	for _, pair := range [3][2]uint8{{a.R, b.R}, {a.G, b.G}, {a.B, b.B}} {
		v := int(pair[0]) - int(pair[1])
		if v < 0 {
			v = -v
		}
		if v > worst {
			worst = v
		}
	}
	return worst
}

// encodePNG is the bytes the export writes.
func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// exportNoteImage is 文件 ▸ 导出图片…: the note as the preview draws it, saved
// as a PNG the way the original saves the webview's snapshot.
func (a *notebookApp) exportNoteImage() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	name := noteTitleOf(n.path) + "-导出.png"
	a.runIO(func() (func(), error) {
		img, err := a.renderOnUIThread(n)
		if err != nil {
			return nil, err
		}
		data, err := encodePNG(img)
		if err != nil {
			return nil, err
		}
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: a.win, Title: tr("导出图片"), DefaultPath: name,
			Message: tr("请选择新文件名；导出不会覆盖已有文件。"), CreateDirectories: true,
			Filters: []mygo.FileFilter{{Name: "PNG", Extensions: []string{"png"}}},
		})
		if err != nil || path == "" {
			return nil, err
		}
		if err = exportFile(path, string(data)); err != nil {
			return nil, err
		}
		return func() { a.status.Set("已导出：" + path) }, nil
	})
}

// renderOnUIThread renders the note where a view may be built: the renderer
// makes elements, which only the UI thread can do. A panic inside it is turned
// into an error, since a crash here would cost the user their window.
func (a *notebookApp) renderOnUIThread(n *editorSession) (img image.Image, err error) {
	type answer struct {
		img image.Image
		err error
	}
	done := make(chan answer, 1)
	render := func() {
		defer func() {
			if r := recover(); r != nil {
				done <- answer{err: errors.New("导出渲染失败：" + fmt.Sprint(r))}
			}
		}()
		picture, renderErr := a.noteImage(n)
		done <- answer{img: picture, err: renderErr}
	}
	if a.ctx == nil {
		render()
	} else {
		a.ctx.Post(render)
	}
	got := <-done
	return got.img, got.err
}
