package main

import (
	"strings"
	"testing"
)

// A picture inside a line of text is drawn where it stands: the text before it,
// the picture, then the text after it — what the original's webview shows.
func TestInlineImageSplitsItsLine(t *testing.T) {
	blocks := splitPreviewBlocks("照片：![](i/a.png) 结尾\n\n下一段")
	if len(blocks) != 3 {
		t.Fatalf("blocks = %d, want 3 (text, picture, the rest): %+v", len(blocks), blocks)
	}
	if blocks[0].text != "照片：" || blocks[0].line != 1 {
		t.Fatalf("before = %+v", blocks[0])
	}
	if blocks[1].ref != "i/a.png" || blocks[1].alt != "" || blocks[1].line != 1 {
		t.Fatalf("picture = %+v", blocks[1])
	}
	// The text after the picture goes on as a run, taking the lines below it.
	if !strings.Contains(blocks[2].text, "结尾") || !strings.Contains(blocks[2].text, "下一段") {
		t.Fatalf("after = %+v", blocks[2])
	}
}

// A picture alone on its line is still one block, and two pictures on a line
// keep their places.
func TestInlineImagesKeepTheirPlaces(t *testing.T) {
	alone := splitPreviewBlocks("![](i/a.png)")
	if len(alone) != 1 || alone[0].ref != "i/a.png" {
		t.Fatalf("alone = %+v", alone)
	}
	pair := splitPreviewBlocks("前 ![](i/a.png) 中 ![图](i/b.png) 后")
	if len(pair) != 5 {
		t.Fatalf("pair = %d blocks: %+v", len(pair), pair)
	}
	if pair[1].ref != "i/a.png" || pair[3].ref != "i/b.png" || pair[3].alt != "图" {
		t.Fatalf("pictures = %+v", pair)
	}
	if pair[2].text != "中" || pair[4].text != "后" {
		t.Fatalf("text = %+v", pair)
	}
}

// A raw <img> tag in a line is cut out too, and carries the width it asks for;
// a list item, quote or table row keeps its Markdown whole.
func TestInlineHTMLImageAndStructuredLines(t *testing.T) {
	blocks := splitPreviewBlocks("前 <img src=\"i/a.png\" alt=\"图\" width=\"120\"> 后")
	if len(blocks) != 3 {
		t.Fatalf("blocks = %d: %+v", len(blocks), blocks)
	}
	if blocks[1].ref != "i/a.png" || blocks[1].alt != "图" || blocks[1].width != 120 {
		t.Fatalf("picture = %+v", blocks[1])
	}
	if blocks[0].text != "前" || blocks[2].text != "后" {
		t.Fatalf("text = %+v", blocks)
	}
	item := splitPreviewBlocks("- 一 ![](i/a.png) 二")
	if len(item) != 1 || !strings.Contains(item[0].text, "![](i/a.png)") {
		t.Fatalf("list item = %+v", item)
	}
}
