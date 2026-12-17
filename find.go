package main

import (
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The original's editor uses the system find bar (findStyle="bar"): ⌘F shows a
// bar under the title, Enter finds the next match, Escape puts it away.
// Native keeps the same shape with its own bar.

// findNext selects the next occurrence of the query, forward or back, wrapping
// around the document, and reports where it landed.
func (a *notebookApp) findNext(forward bool) {
	if a.current == nil {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	query := strings.ToLower(strings.TrimSpace(a.findQuery.Peek()))
	if query == "" {
		a.status.Set("输入要查找的文字")
		return
	}
	text := n.doc.Text().PlainText()
	lower := strings.ToLower(text)
	anchor, caret := n.doc.Selection()
	total := strings.Count(lower, query)
	if total == 0 {
		a.findCount.Set("无匹配")
		a.status.Set("没有匹配：" + query)
		return
	}
	from, to := caret, len(lower)
	if !forward {
		from, to = 0, anchor
	}
	match := -1
	if forward {
		if idx := strings.Index(lower[from:], query); idx >= 0 {
			match = from + idx
		} else if idx := strings.Index(lower[:from], query); idx >= 0 {
			match = idx
		}
	} else {
		if idx := strings.LastIndex(lower[:to], query); idx >= 0 {
			match = idx
		} else if idx := strings.LastIndex(lower, query); idx >= 0 {
			match = idx
		}
	}
	if match < 0 {
		a.findCount.Set("无匹配")
		return
	}
	// The document counts selections in runes; the query matched bytes.
	start := utf8.RuneCountInString(text[:match])
	length := utf8.RuneCountInString(text[match : match+len(query)])
	n.doc.SetSelection(start, start+length)
	before := strings.Count(lower[:match], query) + 1
	a.findCount.Set(itoa(before) + "/" + itoa(total))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

// openFind shows the bar and puts the focus in its field.
func (a *notebookApp) openFind() {
	if a.current == nil || a.current.Peek() == nil || a.presentingNote() || a.previewOnly() {
		return
	}
	a.findOpen.Set(true)
	a.findPending.Set(true)
}

func (a *notebookApp) closeFind() {
	a.findOpen.Set(false)
	a.findCount.Set("")
}

// findBar is the bar under the editor title.
func (a *notebookApp) findBar() {
	ui.Row().Label("查找栏").Style(s.Width(s.Fill), s.Height(38), s.NoShrink(true), s.Gap(8), s.Align(s.Center), s.Padding(5, 32)).Children(func() {
		ui.TextInput(a.findQuery).OnSubmit(func() { a.findNext(true) }).Placeholder("查找").Label("查找文字").Ref(&a.findInput).Style(
			s.Width(220), s.Height(26), s.Radius(6), s.FontSize(13),
			s.Background(findFieldBg), s.BorderWidth(0), s.Padding(3, 8),
		)
		ui.Text(a.findCount).Style(s.FontSize(12), s.TextColor(settingsNoteColor), s.MinWidth(48))
		iconButton("chevron", "上一个匹配", func() { a.findNext(false) })
		iconButton("disclosure-right", "下一个匹配", func() { a.findNext(true) })
		ui.Button("完成").Style(settingsButton).OnClick(a.closeFind)
	})
	ui.Effect(func() {
		if a.findPending.Get() {
			a.findPending.Set(false)
			a.findInput.Focus()
		}
	})
}
