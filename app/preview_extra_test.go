package main

import (
	"strings"
	"testing"
)

// A short code becomes its emoji, an unknown one stays, and code fences keep
// theirs, as the original's emoji plugin does inside a webview.
func TestEmojiShortcodesSkipCodeFences(t *testing.T) {
	cases := map[string]string{
		"今天 :smile: 了":                "今天 😄 了",
		":thumbsup: :+1:":             "👍 👍",
		"未知的 :not_a_code: 保留":         "未知的 :not_a_code: 保留",
		"```\n:smile:\n```":           "```\n:smile:\n```",
		"文本 :fire:\n```\n:fire:\n```": "文本 🔥\n```\n:fire:\n```",
	}
	for in, want := range cases {
		if got := emojiShortcodes(in); got != want {
			t.Fatalf("emojiShortcodes(%q) = %q, want %q", in, got, want)
		}
	}
}

// A task line's box flips; indentation and the rest of the line stay, and a
// line that is not a task is left alone.
func TestToggleTaskMarkerTouchesOnlyTasks(t *testing.T) {
	cases := []struct {
		line    string
		checked bool
		want    string
		ok      bool
	}{
		{"- [ ] 还没做", true, "- [x] 还没做", true},
		{"- [x] 已经做完", false, "- [ ] 已经做完", true},
		{"  * [ ] 缩进的任务", true, "  * [x] 缩进的任务", true},
		{"+ [ ] 加号列表", true, "+ [x] 加号列表", true},
		{"- 普通列表", true, "- 普通列表", false},
		{"普通文本", true, "普通文本", false},
		{"# 标题", true, "# 标题", false},
	}
	for _, tc := range cases {
		got, ok := toggleTaskMarker(tc.line, tc.checked)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("toggleTaskMarker(%q, %v) = %q, %v; want %q, %v", tc.line, tc.checked, got, ok, tc.want, tc.ok)
		}
	}
}

// The block a task belongs to says where it starts, so the view's own line
// numbering can be turned into the note's line.
func TestPreviewBlocksCarryTheirStartLine(t *testing.T) {
	body := "# 标题\n\n一段话\n\n![示意图](图.png)\n\n- [ ] 任务\n"
	blocks := splitPreviewBlocks(body)
	if len(blocks) != 3 {
		t.Fatalf("blocks = %+v", blocks)
	}
	if blocks[0].line != 1 || blocks[1].ref == "" || blocks[1].line != 5 || blocks[2].line != 7 {
		t.Fatalf("lines = %d/%d/%d (%+v)", blocks[0].line, blocks[1].line, blocks[2].line, blocks)
	}
}

// Ticking a box in the reading view writes the note, frontmatter and all, and
// the save lands on disk.
func TestPreviewTaskWritesBackToTheNote(t *testing.T) {
	a, tt := newUITest(t)
	body := "---\ntitle: 任务\n---\n# 任务\n\n- [ ] 第一件\n- [x] 第二件\n"
	put(t, a.lib, "任务.md", body)
	a.open("任务.md")
	settleIO(t, a, tt)
	n := a.current.Peek()
	if n == nil {
		t.Fatal("no session")
	}
	// The body the reading view numbers starts after the frontmatter:
	// line 1 is the heading, line 3 is "- [ ] 第一件".
	a.togglePreviewTask(n, 3, true)
	a.flush()
	settleIO(t, a, tt)
	got := read(t, a.lib, "任务.md").Body
	if !strings.Contains(got, "- [x] 第一件") {
		t.Fatalf("the note was not ticked: %q", got)
	}
	if !strings.Contains(got, "- [x] 第二件") || strings.Contains(got, "[ ] 第二件") {
		t.Fatalf("the other task changed: %q", got)
	}
	if !strings.HasPrefix(got, "---\ntitle: 任务\n---\n") {
		t.Fatalf("the frontmatter was lost: %q", got)
	}
	// A line that is not a task is refused rather than rewritten.
	a.togglePreviewTask(n, 1, true)
	a.flush()
	settleIO(t, a, tt)
	if after := read(t, a.lib, "任务.md").Body; after != got {
		t.Fatalf("a heading was rewritten: %q", after)
	}
}

// The picture zooms: the overlay is up and shows the note's alternative text.
func TestLightboxShowsThePictureAndItsAltText(t *testing.T) {
	a, tt := newUITest(t)
	writePreviewPNG(t, a.lib.root+"/图.png", 60, 40)
	loaded := a.loadPreviewImage("甲.md", "图.png")
	if loaded.bitmap == nil {
		t.Fatalf("image not loaded: %+v", loaded)
	}
	a.openLightbox(loaded, "示意图")
	tt.Frame()
	if !a.lightbox.Peek() {
		t.Fatal("the lightbox did not open")
	}
	if texts := strings.Join(tt.Texts(), "\n"); !strings.Contains(texts, "示意图") {
		t.Fatalf("the lightbox has no alternative text:\n%s", texts)
	}
	a.lightbox.Set(false)
	tt.Frame()
	if a.lightbox.Peek() {
		t.Fatal("the lightbox did not close")
	}
}

// A note that opens in source mode can be ticked in the reading view too: the
// source is the document then, so it is built again as source.
func TestPreviewTaskWritesBackInSourceMode(t *testing.T) {
	a, tt := newUITest(t)
	// A fence keeps its language through the editor now, so this note opens in
	// 所见即所得; the source editing this tests is asked for with ⌘3.
	body := "短码 :smile:\n\n- [ ] 源码模式里的任务\n\n```go\nfunc main() {}\n```\n"
	put(t, a.lib, "源码.md", body)
	a.open("源码.md")
	settleIO(t, a, tt)
	n := a.current.Peek()
	if n == nil {
		t.Fatal("no note")
	}
	if n.source {
		t.Fatal("the note opened in source mode on its own")
	}
	n.toggleMode()
	if !n.source {
		t.Fatal("⌘3 did not switch to source")
	}
	a.togglePreviewTask(n, 3, true)
	a.flush()
	settleIO(t, a, tt)
	got := read(t, a.lib, "源码.md").Body
	if !strings.Contains(got, "- [x] 源码模式里的任务") {
		t.Fatalf("source mode did not write the note: %q", got)
	}
	if !strings.Contains(got, "```go") {
		t.Fatalf("the fence was lost: %q", got)
	}
}
