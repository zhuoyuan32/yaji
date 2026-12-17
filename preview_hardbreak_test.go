package main

import (
	"testing"

	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestHardBreakSurvivesThePreviewPipeline(t *testing.T) {
	src := "😊 终日笑容满面，如春花绽放  \n😍 对王子服一见钟情  \n🤔 对人世间的好奇与疑惑"
	out := displayFenceSpec(src)
	t.Logf("pipeline: %q", out)
	d := parser.Parse(out)
	breaks := 0
	for i := 1; i < d.Len(); i++ {
		for _, in := range d.Inlines(i) {
			if in.Kind == parser.LineBreak {
				breaks++
			}
		}
	}
	if breaks != 2 {
		t.Fatalf("got %d line breaks, want 2 (pipeline %q)", breaks, out)
	}
}
