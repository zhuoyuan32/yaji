package main

import (
	"bytes"
	"image"
	"image/color"
	"strconv"
	"strings"
	"testing"
)

// The PDF export prints the note's picture on A4 pages: a page per slice of the
// picture, the picture centred in the margins.
func TestPDFSlicesThePictureIntoPages(t *testing.T) {
	// A picture of A4's width and twice a page's content height: two pages.
	pageW, pageH, margin := float64(pdfPageWidth), float64(pdfPageHeight), float64(pdfMargin)
	width := int(pageW)
	sliceH := int((pageH - 2*margin) * float64(width) / (pageW - 2*margin))
	img := image.NewRGBA(image.Rect(0, 0, width, sliceH*2))
	for y := 0; y < sliceH*2; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 255), uint8(y % 255), 90, 255})
		}
	}
	data, err := pdfFromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-1.4\n")) {
		t.Fatal("the file does not start with a PDF header")
	}
	if !bytes.HasSuffix(data, []byte("%%EOF\n")) {
		t.Fatal("the file has no EOF marker")
	}
	if !strings.Contains(string(data), "/Type /Pages /Kids [3 0 R 6 0 R] /Count 2") {
		t.Fatalf("the page tree is not two pages: %s", firstPagesLine(data))
	}
	if got := strings.Count(string(data), "/Type /Page "); got != 2 {
		t.Fatalf("the file holds %d page objects", got)
	}
	if !strings.Contains(string(data), "/MediaBox [0 0 595.276 841.890]") {
		t.Fatal("the page is not A4")
	}
	// Every object the xref names sits where it says.
	if !xrefPointsAtObjects(data) {
		t.Fatal("the xref table does not point at its objects")
	}
}

// One short note fits on a single page.
func TestPDFShortNoteIsOnePage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 120))
	for y := 0; y < 120; y++ {
		for x := 0; x < 400; x++ {
			img.Set(x, y, color.RGBA{250, 250, 250, 255})
		}
	}
	data, err := pdfFromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "/Count 1") {
		t.Fatalf("a short note came out as %s", firstPagesLine(data))
	}
}

// The picture itself is in the file, compressed as an image XObject.
func TestPDFCarriesThePicture(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 200; x++ {
			img.Set(x, y, color.RGBA{40, 120, 90, 255})
		}
	}
	data, err := pdfFromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"/Subtype /Image", "/ColorSpace /DeviceRGB", "/Filter /FlateDecode", "/Width 200 /Height 80"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the PDF has no %q", want)
		}
	}
	if strings.Contains(text, "/Type /Page /Parent 2 0 R /MediaBox [0 0 0.000") {
		t.Fatal("a page has no size")
	}
}

// firstPagesLine is the page tree, for a readable failure.
func firstPagesLine(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, "/Type /Pages") {
			return line
		}
	}
	return "(no page tree)"
}

// xrefPointsAtObjects checks the byte offsets the xref table gives.
func xrefPointsAtObjects(data []byte) bool {
	text := string(data)
	start := strings.LastIndex(text, "xref\n")
	if start < 0 {
		return false
	}
	lines := strings.Split(text[start:], "\n")
	// lines[0] is "xref", lines[1] is "0 N", then the entries.
	for i := 2; i < len(lines); i++ {
		entry := lines[i]
		if len(entry) < 18 || strings.HasPrefix(entry, "trailer") {
			break
		}
		offset, err := strconv.Atoi(strings.TrimSpace(entry[:10]))
		if err != nil {
			break
		}
		if offset == 0 {
			continue
		}
		if offset >= len(data) || !strings.HasSuffix(text[:offset], "\n") {
			return false
		}
		rest := text[offset:]
		if !strings.Contains(rest[:min(20, len(rest))], "obj") {
			return false
		}
	}
	return true
}

// Pages break between lines: no page edge runs through a line of text, and every
// row of the picture lands on exactly one page.
func TestPDFBreaksBetweenLines(t *testing.T) {
	// Text bands of 12 rows with 6 blank rows between them, over three pages.
	const bandH, gapH, width = 12, 6, 300
	rows := (bandH + gapH) * 120
	img := image.NewRGBA(image.Rect(0, 0, width, rows))
	for y := 0; y < rows; y++ {
		for x := 0; x < width; x++ {
			c := color.RGBA{255, 255, 255, 255}
			if (y%(bandH+gapH)) < bandH && x > 20 && x < width-20 {
				c = color.RGBA{40, 40, 40, 255}
			}
			img.Set(x, y, c)
		}
	}
	data, err := pdfFromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "/Type /Pages") {
		t.Fatalf("no page tree: %s", firstPagesLine(data))
	}
	// The pages cover the picture: their heights add up to all of it.
	heights := []int{}
	for _, span := range pdfPageSpans(img) {
		heights = append(heights, span[1]-span[0])
	}
	sum := 0
	for _, h := range heights {
		sum += h
	}
	if sum != rows {
		t.Fatalf("pages cover %d of %d rows: %v", sum, rows, heights)
	}
	if len(heights) < 2 {
		t.Fatalf("a picture of %d rows came out on %d page(s)", rows, len(heights))
	}
	for i, span := range pdfPageSpans(img) {
		last := span[1] - 1
		if last >= rows {
			last = rows - 1
		}
		for x := 0; x < width; x++ {
			r, _, _, _ := img.At(x, last).RGBA()
			if r>>8 < 245 {
				t.Fatalf("page %d ends on line ink at row %d", i+1, last)
			}
		}
	}
}
