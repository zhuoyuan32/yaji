package main

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/color"
	"os"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PDF export prints the note the way the preview draws it: the page is the
// picture the image export makes, sliced into A4 pages. The original prints its
// webview as vector text, so its PDF can be selected and searched; this one
// cannot — the words are pixels. That limit is what the menu item says.

// A4 in PDF points, and the margin the picture is set in.
const (
	pdfPageWidth  = 595.276
	pdfPageHeight = 841.89
	pdfMargin     = 36.0
)

// pdfFromImages writes one image per page, each fitted to the page's content box
// with its own proportions.
func pdfFromImages(pages []image.Image, pageW, pageH, margin float64) ([]byte, error) {
	if len(pages) == 0 {
		return nil, fmt.Errorf("没有可导出的页面")
	}
	contentW, contentH := pageW-2*margin, pageH-2*margin
	type page struct {
		stream  []byte
		width   int
		height  int
		drawnW  float64
		drawnH  float64
		offsetY float64
		offsetX float64
	}
	built := make([]page, 0, len(pages))
	for _, img := range pages {
		b := img.Bounds()
		w, h := b.Dx(), b.Dy()
		if w <= 0 || h <= 0 {
			return nil, fmt.Errorf("页面为空")
		}
		drawnW, drawnH := contentW, contentW*float64(h)/float64(w)
		if drawnH > contentH {
			drawnH, drawnW = contentH, contentH*float64(w)/float64(h)
		}
		built = append(built, page{
			stream: rgbStream(img, b.Min.X, b.Min.Y, w, h), width: w, height: h,
			drawnW: drawnW, drawnH: drawnH,
			offsetX: margin + (contentW-drawnW)/2, offsetY: margin + (contentH-drawnH)/2,
		})
	}
	var out bytes.Buffer
	offsets := []int{}
	writeObj := func(body string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	out.WriteString("%PDF-1.4\n")
	writeObj("<< /Type /Catalog /Pages 2 0 R >>")
	kids := make([]string, len(built))
	for i := range built {
		kids[i] = fmt.Sprintf("%d 0 R", 3+i*3)
	}
	writeObj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(built)))
	for i, p := range built {
		pageID := 3 + i*3
		writeObj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.3f %.3f] /Resources << /XObject << /Im0 %d 0 R >> >> /Contents %d 0 R >>",
			pageW, pageH, pageID+2, pageID+1))
		commands := fmt.Sprintf("q\n%.3f 0 0 %.3f %.3f %.3f cm\n/Im0 Do\nQ\n", p.drawnW, p.drawnH, p.offsetX, p.offsetY)
		writeObj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(commands), commands))
		writeObj(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream",
			p.width, p.height, len(p.stream), string(p.stream)))
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, off := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return out.Bytes(), nil
}

// pdfFromImage slices img into A4 pages and returns the file's bytes.
func pdfFromImage(img image.Image) ([]byte, error) {
	b := img.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, fmt.Errorf("图片为空，无法导出 PDF")
	}
	contentW := pdfPageWidth - 2*pdfMargin
	contentH := pdfPageHeight - 2*pdfMargin
	// One page of the picture is as tall as the page, in the picture's pixels.
	sliceH := int(contentH * float64(srcW) / contentW)
	if sliceH < 1 {
		sliceH = 1
	}
	bounds := pdfPageSpans(img)
	var slices [][]byte
	for _, span := range bounds {
		slices = append(slices, rgbStream(img, b.Min.X, span[0]+b.Min.Y, srcW, span[1]-span[0]))
	}

	var out bytes.Buffer
	offsets := []int{}
	writeObj := func(body string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	out.WriteString("%PDF-1.4\n")
	// 1: catalog, 2: pages, then per page: page, contents, image.
	pageIDs := make([]int, len(slices))
	writeObj("<< /Type /Catalog /Pages 2 0 R >>")
	kids := make([]string, len(slices))
	for i := range slices {
		pageIDs[i] = 3 + i*3
		kids[i] = fmt.Sprintf("%d 0 R", pageIDs[i])
	}
	writeObj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(slices)))

	for i, stream := range slices {
		slicePxH := bounds[i][1] - bounds[i][0]
		drawnH := contentW * float64(slicePxH) / float64(srcW)
		if drawnH > contentH {
			drawnH = contentH
		}
		y := pdfPageHeight - pdfMargin - drawnH
		contentID, imageID := pageIDs[i]+1, pageIDs[i]+2
		writeObj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.3f %.3f] /Resources << /XObject << /Im0 %d 0 R >> >> /Contents %d 0 R >>",
			pdfPageWidth, pdfPageHeight, imageID, contentID))
		commands := fmt.Sprintf("q\n%.3f 0 0 %.3f %.3f %.3f cm\n/Im0 Do\nQ\n", contentW, drawnH, pdfMargin, y)
		writeObj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(commands), commands))
		writeObj(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream",
			srcW, slicePxH, len(stream), string(stream)))
	}

	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, off := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return out.Bytes(), nil
}

// pdfPageSpans is where the pages cut the picture: page breaks fall on the blank
// rows between lines, so no line is cut in half where the next page starts.
func pdfPageSpans(img image.Image) [][2]int {
	b := img.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	contentW := pdfPageWidth - 2*pdfMargin
	contentH := pdfPageHeight - 2*pdfMargin
	sliceH := int(contentH * float64(srcW) / contentW)
	if sliceH < 1 {
		sliceH = 1
	}
	var bounds [][2]int
	for top := 0; top < srcH; {
		bottom := top + sliceH
		if bottom >= srcH {
			bottom = srcH
		} else {
			bottom = blankRowBefore(img, b.Min.X, b.Min.Y+top, srcW, bottom, sliceH/4)
		}
		if bottom <= top {
			bottom = min(top+sliceH, srcH)
		}
		bounds = append(bounds, [2]int{top, bottom})
		top = bottom
	}
	return bounds
}

// blankRowBefore is the row at or above bottom on which nothing is drawn, so a
// page can end between two lines; bottom itself when no such row is near.
func blankRowBefore(img image.Image, left, top, width, bottom, lookUp int) int {
	limit := bottom - lookUp
	if limit < top+1 {
		limit = top + 1
	}
	for y := bottom - 1; y >= limit; y-- {
		blank := true
		for x := 0; x < width; x += 2 {
			r, g, b, _ := img.At(left+x, y).RGBA()
			// The paper is near white; anything darker is ink.
			if r>>8 < 245 || g>>8 < 245 || b>>8 < 245 {
				blank = false
				break
			}
		}
		if blank {
			return y + 1
		}
	}
	return bottom
}

// rgbStream is rows [top, top+h) of img as Flate-compressed RGB bytes, the
// image a PDF page draws.
func rgbStream(img image.Image, left, top, width, height int) []byte {
	raw := make([]byte, 0, width*height*3)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			c := color.RGBAModel.Convert(img.At(left+x, top+y)).(color.RGBA)
			raw = append(raw, c.R, c.G, c.B)
		}
	}
	var buf bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&buf, zlib.BestSpeed)
	zw.Write(raw)
	zw.Close()
	return buf.Bytes()
}

// exportNotePDF is 文件 ▸ 导出 PDF…: the same picture the image export draws,
// on A4 pages.
func (a *notebookApp) exportNotePDF() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	name := noteTitleOf(n.path) + "-导出.pdf"
	a.runIO(func() (func(), error) {
		img, err := a.renderOnUIThread(n)
		if err != nil {
			return nil, err
		}
		data, err := pdfFromImage(img)
		if err != nil {
			return nil, err
		}
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: a.win, Title: tr("导出 PDF"), DefaultPath: name,
			Message:           tr("请选择新文件名；导出不会覆盖已有文件。PDF 由预览渲染成图分页，文字不可选中。"),
			CreateDirectories: true,
			Filters:           []mygo.FileFilter{{Name: "PDF", Extensions: []string{"pdf"}}},
		})
		if err != nil || path == "" {
			return nil, err
		}
		if err = os.WriteFile(path, data, 0o644); err != nil {
			return nil, err
		}
		return func() { a.status.Set("已导出：" + path) }, nil
	})
}

// A slide deck's page is A4 on its side, one slide to a page.
const (
	pdfDeckWidth  = 841.89
	pdfDeckHeight = 595.276
)

// slideImage draws one slide at the size the deck uses.
func (a *notebookApp) slideImage(slide string) (image.Image, error) {
	p := a.workspace.prefs.Peek()
	size := float32(p.SlideSize)
	if size <= 0 {
		size = 24
	}
	width := previewWidthOf(p)
	view := func() {
		ui.Column().Style(
			s.Width(width), s.Background(func() s.Color { return a.pageFill() }),
			s.Padding(24, 48), s.Gap(10),
		).Children(func() {
			a.previewTextWith(slide, "演示正文", previewFontOf(p), size, p)
		})
	}
	img, err := renderOffscreen(view, width, estimateNoteHeight(slide, size, p.LineHeight))
	if err != nil {
		return nil, err
	}
	return cropToInk(img), nil
}

// exportNoteDeckPDF is 文件 ▸ 导出雅记 PPT PDF…: every slide on a page of its
// own, as the original prints its Reveal deck once for export.
func (a *notebookApp) exportNoteDeckPDF() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	name := noteTitleOf(n.path) + "-幻灯片.pdf"
	a.runIO(func() (func(), error) {
		slides := noteSlides(n.body())
		pages := make([]image.Image, 0, len(slides))
		for _, slide := range slides {
			var picture image.Image
			var err error
			done := make(chan struct{})
			render := func() {
				defer func() {
					if r := recover(); r != nil {
						err = fmt.Errorf("幻灯片渲染失败：%v", r)
					}
					close(done)
				}()
				picture, err = a.slideImage(slide)
			}
			if a.ctx != nil {
				a.ctx.Post(render)
			} else {
				render()
			}
			<-done
			if err != nil {
				return nil, err
			}
			pages = append(pages, picture)
		}
		data, err := pdfFromImages(pages, pdfDeckWidth, pdfDeckHeight, pdfMargin)
		if err != nil {
			return nil, err
		}
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: a.win, Title: tr("导出雅记 PPT PDF"), DefaultPath: name,
			Message:           tr("请选择新文件名；导出不会覆盖已有文件。每张幻灯片一页，画面由预览渲染成图，文字不可选中。"),
			CreateDirectories: true,
			Filters:           []mygo.FileFilter{{Name: "PDF", Extensions: []string{"pdf"}}},
		})
		if err != nil || path == "" {
			return nil, err
		}
		if err = os.WriteFile(path, data, 0o644); err != nil {
			return nil, err
		}
		return func() { a.status.Set("已导出：" + path) }, nil
	})
}
