package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writePreviewPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 40, G: 120, B: 90, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// The original previews a note in a web view, so a Markdown image shows. Native
// shows each image reference as its own block between the paragraphs.
func TestPreviewShowsImagesBetweenParagraphs(t *testing.T) {
	a, tt := newUITest(t)
	folder := filepath.Join(a.lib.root, "工作")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	writePreviewPNG(t, filepath.Join(folder, "图.png"), 120, 80)
	body := "# 乙\n\n前面一段\n\n![示意图](图.png)\n\n后面一段\n"
	put(t, a.lib, "工作/乙.md", body)
	a.open("工作/乙.md")
	settleIO(t, a, tt)
	a.workspace.previewOnly.Set(true)
	tt.Frame()

	blocks := splitPreviewBlocks(body)
	if len(blocks) != 3 || blocks[1].ref != "图.png" || blocks[1].alt != "示意图" {
		t.Fatalf("blocks = %+v", blocks)
	}
	loaded := a.loadPreviewImage("工作/乙.md", "图.png")
	if loaded.bitmap == nil || loaded.width != 120 || loaded.height != 80 {
		t.Fatalf("image not loaded: %+v", loaded)
	}
	// The image is drawn next to the two text runs.
	if _, ok := tt.Find("笔记预览"); !ok {
		t.Fatal("preview text missing")
	}
}

// A reference outside the library or a remote one is refused, as the original
// never fetches a preview image from the network.
func TestPreviewRefusesRemoteAndOutsideImages(t *testing.T) {
	a, _ := newUITest(t)
	if got := a.loadPreviewImage("工作/乙.md", "https://example.com/a.png"); got.bitmap != nil || got.err == "" {
		t.Fatalf("remote image accepted: %+v", got)
	}
	if got := a.loadPreviewImage("工作/乙.md", "../../etc/passwd"); got.bitmap != nil || got.err == "" {
		t.Fatalf("outside path accepted: %+v", got)
	}
	if got := a.loadPreviewImage("工作/乙.md", "缺失.png"); got.bitmap != nil || got.err == "" {
		t.Fatalf("missing image reported as loaded: %+v", got)
	}
}

// A line that is only an <img> tag is a picture of its own, as the syntax
// guide's remote picture is: left inside a paragraph, a picture that loads
// after the first layout paints over the text below it.
func TestHTMLImageLineBecomesItsOwnBlock(t *testing.T) {
	body := "更多作品请访问。\n\n<img src=\"https://example.com/a.jpg\" width=\"500\">\n\n古典文学网站。\n"
	blocks := splitPreviewBlocks(body)
	var found int
	for i, b := range blocks {
		if b.ref != "" {
			found++
			if b.ref != "https://example.com/a.jpg" {
				t.Fatalf("block %d has ref %q", i, b.ref)
			}
			if b.alt != "" {
				t.Fatalf("block %d has alt %q, want none", i, b.alt)
			}
			if b.line != 3 {
				t.Fatalf("block %d is on line %d, want 3", i, b.line)
			}
		}
	}
	if found != 1 {
		t.Fatalf("found %d picture blocks, want 1: %+v", found, blocks)
	}
	// The alternative text and the width the tag gives are kept.
	if b, ok := htmlImageLine(`<img alt="照片" src="i/a.png" width="500">`); !ok || b.ref != "i/a.png" || b.alt != "照片" || b.width != 500 {
		t.Fatalf("htmlImageLine = %+v %v", b, ok)
	}
	// A tag in the middle of text is not a block of its own.
	if _, ok := htmlImageLine(`文字 <img src="i/a.png"> 结尾`); ok {
		t.Fatal("a tag inside text read as a picture line")
	}
}
