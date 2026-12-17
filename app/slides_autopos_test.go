package main

import (
	"testing"
)

// The stack puts the blocks one under another, using the heights they measured
// at; a block whose height is still unknown stops the prediction rather than
// guessing.
func TestTheStackUsesMeasuredHeights(t *testing.T) {
	blocks := []slideBlock{{text: "## 一"}, {text: "二"}, {text: "三"}}
	heights := map[uint64]float32{
		blockID("## 一"): 60,
		blockID("二"):    20,
		blockID("三"):    20,
	}
	tops, ok := slideStack(blocks, heights, 28, 14)
	if !ok {
		t.Fatal("a fully measured slide was not placed")
	}
	if tops[blockID("## 一")] != 28 {
		t.Fatalf("the first block starts at %v", tops[blockID("## 一")])
	}
	if got := tops[blockID("二")]; got != 28+60+14 {
		t.Fatalf("the second block starts at %v", got)
	}
	if got := tops[blockID("三")]; got != 28+60+14+20+14 {
		t.Fatalf("the third block starts at %v", got)
	}

	delete(heights, blockID("三"))
	if _, ok := slideStack(blocks, heights, 28, 14); ok {
		t.Fatal("a slide with an unmeasured block was placed anyway")
	}
}

// The shift is what an auto-animated block travels: where it stood on the slide
// before, less where it stands now.
func TestTheShiftIsTheOldPlaceLessTheNewOne(t *testing.T) {
	tops := map[uint64]float32{
		blockID("标题"): 120,
		blockID("正文"): 200,
	}
	prev := map[uint64]slideRect{
		blockID("标题"): {X: 0, Y: 300, W: 400, H: 60},
		// 正文 was not on the slide before: it gets no shift.
	}
	shift := autoShift(prev, tops)
	if got := shift[blockID("标题")]; got != 180 {
		t.Fatalf("the heading shifts by %v", got)
	}
	if _, ok := shift[blockID("正文")]; ok {
		t.Fatal("a block the slide before did not draw got a shift")
	}
}
