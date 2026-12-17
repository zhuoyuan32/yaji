package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The image export draws the preview off the window, so a long note comes out
// whole rather than cut at the screen.
func TestNoteImageHoldsAWholeLongNote(t *testing.T) {
	a, tt := newUITest(t)
	tt.Frame()
	short, err := a.noteImage(a.current.Peek())
	if err != nil {
		t.Fatal(err)
	}

	var body strings.Builder
	body.WriteString("# 长文\n\n")
	for i := 0; i < 40; i++ {
		body.WriteString("第 ")
		body.WriteString(itoa(i + 1))
		body.WriteString(" 段：用来检验导出图片不会把长文截断。\n\n")
	}
	body.WriteString("## 结束标记\n")
	put(t, a.lib, "长文.md", body.String())
	long := newSession("长文.md", read(t, a.lib, "长文.md"))
	a.sessions["长文.md"] = long
	tt.Frame()

	img, err := a.noteImage(long)
	if err != nil {
		t.Fatal(err)
	}
	sb, lb := short.Bounds(), img.Bounds()
	if lb.Dy() <= sb.Dy() {
		t.Fatalf("the long note came out %dx%d, no taller than %dx%d", lb.Dx(), lb.Dy(), sb.Dx(), sb.Dy())
	}
	// The note's own width is the reading measure; the height is the note.
	if lb.Dx() != int(previewWidthOf(a.workspace.prefs.Peek())) {
		t.Fatalf("image width %d, want the preview width", lb.Dx())
	}
	// The page ends right after the ink: the drawing reached the last line and
	// nothing more was cut.
	if lb.Dy() < 200 || lb.Dy() > 6000 {
		t.Fatalf("the page is %d tall, which is not a cropped note", lb.Dy())
	}
}

// The export writes a real PNG, and a second export never lands on the first.
func TestExportImageWritesPNGAndKeepsTheFirst(t *testing.T) {
	a, tt := newUITest(t)
	tt.Frame()
	img, err := a.noteImage(a.current.Peek())
	if err != nil {
		t.Fatal(err)
	}
	data, err := encodePNG(img)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatal("the export is not a PNG")
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Fatalf("the PNG does not decode: %v", err)
	}
	path := filepath.Join(t.TempDir(), "导出.png")
	if err := exportFile(path, string(data)); err != nil {
		t.Fatal(err)
	}
	if err := exportFile(path, string(data)); err == nil {
		t.Fatal("the second export overwrote the first")
	}
	if got, err := os.Stat(path); err != nil || got.Size() != int64(len(data)) {
		t.Fatalf("the first export changed: %v", err)
	}
}

// The crop ends right after the last line: ink sits within the margin of the
// picture's bottom, which is what proves the note was not cut short.
func TestNoteImageEndsAtItsLastLine(t *testing.T) {
	a, tt := newUITest(t)
	tt.Frame()
	var long strings.Builder
	long.WriteString("# 长文\n\n")
	for i := 0; i < 30; i++ {
		long.WriteString("第 ")
		long.WriteString(itoa(i + 1))
		long.WriteString(" 段：很长很长的一段话。\n\n")
	}
	put(t, a.lib, "长文.md", long.String())
	n := newSession("长文.md", read(t, a.lib, "长文.md"))
	a.sessions["长文.md"] = n
	tt.Frame()
	img, err := a.noteImage(n)
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	ink := -1
	for y := b.Max.Y - 1; y >= b.Min.Y && ink < 0; y-- {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r>>8 < 200 || g>>8 < 200 || bl>>8 < 200 {
				ink = y
				break
			}
		}
	}
	if ink < 0 {
		t.Fatal("the picture has no ink")
	}
	if gap := b.Max.Y - 1 - ink; gap > 80 {
		t.Fatalf("the picture ends %d rows after its last line", gap)
	}
}

// A note names its images the way the original's webview does: /i/x.png is the
// library root's i/. The preview and the export both find it there.
func TestPreviewFindsRootRelativeImages(t *testing.T) {
	a, tt := newUITest(t)
	put(t, a.lib, "带图.md", "# 带图\n\n![](/i/小图.png)\n")
	if err := os.MkdirAll(filepath.Join(a.lib.root, "i"), 0o755); err != nil {
		t.Fatal(err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, 4, 4))
	canvas.Set(1, 1, color.RGBA{40, 120, 90, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.lib.root, "i", "小图.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	n := newSession("带图.md", read(t, a.lib, "带图.md"))
	a.sessions["带图.md"] = n
	a.current.Set(n)
	tt.Frame()
	if img := a.loadPreviewImage("带图.md", "/i/小图.png"); img.bitmap == nil {
		t.Fatalf("the root-relative image did not load: %q", img.err)
	}
}
