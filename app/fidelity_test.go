package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

// A note keeps the way it was written, not the way this package would write it:
// the spaces it indents a list with, the width of an image it wrote as HTML,
// the rule of its table, the TeX between dollars, a line ending of its own and
// the `>` of a quotation. Each came from 《语法指南》, which a real user wrote.
func TestTheNoteKeepsItsOwnSpelling(t *testing.T) {
	cases := map[string]string{
		"两级缩进":  "  - 一\n    - 二\n",
		"编号缩进":  "1. 一\n   1. 二\n",
		"图片宽度":  "<img src=\"https://example.test/a.png\" width=\"500\">\n",
		"表格分隔行": "| 名 | 分 |\n|------|-----:|\n| 婴宁 | 9.5分 |\n",
		"紧凑表格":  "|名|分|\n|---|--:|\n|甲|1|\n",
		"数学原样":  "黄金分割：$$\\phi = \\frac{1 + \\sqrt{5}}{2}$$\n\n行内 $a\\_b + \\lim_{t\\to0} c$ 到此\n",
		"独立公式":  "古人云：\n$$\\sum_{n=1}^{\\infty} \\frac{n}{2^n}$$\n",
		"软换行":   "第一行\n第二行\n",
		"嵌套引用":  "> 一\n>> 二\n>>> 三\n",
		"引用空行":  "> 一\n>\n> 二\n",
	}
	for name, src := range cases {
		got := richtext.ParseMarkdown(src).Markdown()
		if strings.TrimSpace(got) != strings.TrimSpace(src) {
			t.Errorf("%s:\n got %q\nwant %q", name, strings.TrimSpace(got), strings.TrimSpace(src))
		}
	}
}

// 《语法指南》 is a note a person wrote, with two-space list indent, a table
// whose rule is `|------|`, TeX, footnotes, quotations and line breaks of its
// own: it goes through the editor's document and comes back as it was, which
// is what lets it open in 所见即所得.
func TestTheGuideOpensInWysiwyg(t *testing.T) {
	body := strings.Join([]string{
		"# 语法指南",
		"",
		"## 列表",
		"",
		"- 一级",
		"  - 二级",
		"    - 三级",
		"",
		"| 名 | 分 |",
		"|------|-----:|",
		"| 婴宁 | 9.5分 |",
		"",
		"公式：",
		"$$\\phi = \\frac{1 + \\sqrt{5}}{2}$$",
		"",
		"行内 $a\\_b + \\lim_{t\\to0} c$ 到此",
		"",
		"> 才非干宝。",
		">",
		"> 闻则命笔。",
		">> 生问：\"何笑？\"",
		"",
		"**第一阶段：初遇山中**",
		"王子服游学途中",
		"",
		"结尾[^1]。",
		"",
		"[^1]: 注释一",
		"[^2]: 注释二",
		"",
	}, "\n")
	n := newSession("语法指南.md", snapshot{Body: body})
	if n.source {
		t.Fatalf("the note fell back to 源码:\n%s", n.body())
	}
}

// A formula is drawn where it is written: inline math is an attachment as wide
// as its glyphs measure, and the note keeps its dollars on the way back.
func TestAFormulaIsDrawnInTheEditor(t *testing.T) {
	body := "黄金分割：\n$$\\phi = \\frac{1+\\sqrt{5}}{2}$$\n\n行内 $a^2 + b^2 = c^2$ 到此\n"
	n := newSession("公式.md", snapshot{Body: body})
	if n.source {
		t.Fatalf("the note fell back to 源码:\n%s", n.body())
	}
	inline, display := 0, 0
	for _, p := range n.doc.Text().Paragraphs() {
		for _, r := range p.Runs {
			at := r.Attributes.Attachment
			if at == nil {
				continue
			}
			mt, ok := at.Data.(*richtext.MathText)
			if !ok {
				continue
			}
			if mt.Display {
				display++
				if at.Element == nil {
					t.Fatal("a display formula has no element to draw")
				}
				continue
			}
			inline++
			if at.Width <= 0 || at.Height <= 0 {
				t.Fatalf("an inline formula has no box: %vx%v", at.Width, at.Height)
			}
		}
	}
	if inline != 1 || display != 1 {
		t.Fatalf("formulas: %d inline, %d display", inline, display)
	}
	if got := n.body(); got != body {
		t.Fatalf("the note's bytes changed:\n got %q\nwant %q", got, body)
	}
}
