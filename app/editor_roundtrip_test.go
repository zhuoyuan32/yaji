package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

// A note goes through the editor's document and comes back as it was. MyGo's
// document used to change four things: a fence's language, the backslashes of a
// formula, a thematic break, and the <sub>/<sup> of a note's own markup.
func TestEditorRoundTripKeepsTheSource(t *testing.T) {
	cases := map[string]string{
		"围栏语言":  "# 代码\n\n```mermaid\ngraph TD\nA --> B\n```\n",
		"公式反斜杠": "# 公式\n\n黄金分割：$$\\phi = \\frac{1 + \\sqrt{5}}{2}$$\n",
		"分隔线":   "# 分节\n\n第一部分\n\n---\n\n第二部分\n",
		"上下标标签": "水分子为H<sub>2</sub>O，约16<sup>世纪</sup>末期。\n",
		"行内代码":  "答曰「`山中有舍`」。\n",
		// `==…==` is a highlight: the editor draws it on the highlight color
		// and writes the pairs back, so the note keeps its bytes.
		"行内高亮": "此女子==巧笑如花==，令人心驰神往。\n",
		"两个围栏": "```go\nfunc main() {}\n```\n\n```python\nprint(1)\n```\n",
		// A table cell is not the start of a line, so a decimal in it stays a
		// decimal: `9.5分` was written `9\.5分`, a backslash in every cell.
		"表格小数": "| 名 | 分 |\n| --- | --- |\n| 婴宁 | 9.5分 |\n",
		"行首序号": "1. 第一件事\n",
	}
	for name, src := range cases {
		got := strings.TrimSpace(richtext.ParseMarkdown(src).Markdown())
		if want := strings.TrimSpace(src); got != want {
			t.Fatalf("%s:\n got %q\nwant %q", name, got, want)
		}
	}
}

// A note of that shape now opens in 所见即所得 rather than falling back to 源码.
func TestChartNoteOpensInWysiwygAndSavesUnchanged(t *testing.T) {
	body := "# 图表与公式\n\n```mermaid\ngraph TD\nA --> B\n```\n\n## 公式\n\n黄金分割：$$\\phi = \\frac{1 + \\sqrt{5}}{2}$$\n\n---\n\n水分子为H<sub>2</sub>O\n"
	n := newSession("图表与公式.md", snapshot{Body: body})
	if n.source {
		t.Fatalf("the note fell back to 源码:\n%s", n.body())
	}
	if got := n.body(); got != body {
		t.Fatalf("the note's bytes changed:\n got %q\nwant %q", got, body)
	}
}
