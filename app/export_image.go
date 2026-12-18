package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"time"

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
		).Children(func() { a.previewNative(n) })
	}
	// A page generously taller than the note: the preview lays its text out at
	// its own height and leaves the rest as paper, which the crop trims.
	img, err := a.renderOffscreen(view, width, estimateNoteHeight(n.body(), previewSizeOf(p), p.LineHeight))
	if err != nil {
		return nil, err
	}
	return cropToInk(img), nil
}

// renderTurns is how many turns of the window's loop an offscreen render
// takes: the first lets the loop run what the view queued as it mounted, the
// rest let what that made — its blocks, a picture that arrived — paint.
const renderTurns = 4

// renderPause is how long each turn is given: the loop flushes what a turn
// queued as it ends, and the frame after it paints the result.
const renderPause = 25 * time.Millisecond

// renderOffscreen paints view into a page of width×height and returns it.
//
// A Markdown view makes its blocks in a watch the engine runs once the turn
// that queued it has ended. Rendered in the app, the frames therefore run one
// to a turn of the window's loop, with the loop free in between: frames run
// back to back in one turn would take the picture before the watch had made
// anything, and the page would hold only what the view drew directly — a
// picture block — with none of its text. Off any window, as in the tests, the
// frames run in place.
func (a *notebookApp) renderOffscreen(view func(), width, height float32) (*image.RGBA, error) {
	if a.ctx == nil || a.win == nil {
		tester := ui.NewTester(view, width, height)
		tester.Frame()
		ui.Flush()
		tester.Frame()
		return tester.Image(), nil
	}
	var (
		tester *ui.Tester
		err    error
	)
	// onUI runs fn on the UI thread, the only place views may be made, and
	// turns a panic there into an error: a crash would cost the user their
	// window.
	onUI := func(fn func()) {
		done := make(chan struct{})
		a.ctx.Post(func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("导出渲染失败：%v", r)
				}
				close(done)
			}()
			fn()
		})
		<-done
	}
	onUI(func() { tester = ui.NewTester(view, width, height) })
	for i := 0; i < renderTurns && err == nil; i++ {
		time.Sleep(renderPause)
		onUI(func() { tester.Frame() })
	}
	var img *image.RGBA
	onUI(func() { img = tester.Image() })
	return img, err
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
		img, err := a.noteImage(n)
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
