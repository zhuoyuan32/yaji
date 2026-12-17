package main

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// The original's "select text, then polish/summarize/translate/continue": the
// document itself is never touched until the user presses 替换 or 插入, and both
// go through the editor's own edit step, so ⌘Z undoes them and the note saves
// the usual way. The original anchors a floating panel at the selection; this
// version docks the same card under the editor and says so in the docs.

// aiTextLimit is how much of a selection a request may carry (the original's
// aiTextLimit).
const (
	aiTextLimit = 12000
	// aiInFlightNote is the card note while a request runs.
	aiInFlightNote = "正在请求…"
)

// aiActionTitles are the menu titles of the actions the editor offers, in the
// original's order.
var aiActionTitles = []struct {
	ID    string
	Title string
	Key   string
}{
	{"polish", "润色", "CmdOrCtrl+Alt+1"},
	{"summarize", "总结", "CmdOrCtrl+Alt+2"},
	{"translate", "翻译", "CmdOrCtrl+Alt+3"},
	{"expand", "续写", "CmdOrCtrl+Alt+4"},
	{"revise", "逐句修订", "CmdOrCtrl+Alt+5"},
}

// aiActionTitle is the card's title for an action id.
func aiActionTitle(id string) string {
	for _, action := range aiActionTitles {
		if action.ID == id {
			return action.Title
		}
	}
	return id
}

// aiReady reports whether an AI action could run at all: switched on, and an
// editor showing a note.
func (a *notebookApp) aiReady() bool {
	// The menu is also built against an empty app in the tests.
	if a.workspace == nil || a.current == nil || a.presenting == nil {
		return false
	}
	return a.workspace.prefs.Peek().AIEnabled && a.current.Peek() != nil && !a.presenting.Peek()
}

// aiConfigured checks the parts a request needs and reports what is missing.
func (a *notebookApp) aiConfigured() (aiProvider, aiModelInfo, string) {
	provider, model, ok := a.aiSelected()
	if !ok {
		return aiProvider{}, aiModelInfo{}, "先在设置里添加一家服务商"
	}
	if strings.TrimSpace(provider.BaseURL) == "" {
		return provider, model, "先在设置里填好服务地址"
	}
	if strings.TrimSpace(model.ID) == "" {
		return provider, model, "先在设置里选择对话模型"
	}
	return provider, model, ""
}

// aiRunAction starts an action on the editor's selection.
func (a *notebookApp) aiRunAction(action string) {
	instructions, ok := aiActionInstructions(action)
	if !ok {
		return
	}
	if !a.workspace.prefs.Peek().AIEnabled {
		a.status.Set("先在设置里打开 AI 动作")
		return
	}
	n := a.current.Peek()
	if n == nil || a.presenting.Peek() {
		a.status.Set("先选中一段文字")
		return
	}
	anchor, caret := n.doc.Selection()
	if anchor > caret {
		anchor, caret = caret, anchor
	}
	if anchor == caret {
		a.status.Set("先选中一段文字")
		return
	}
	selected := n.doc.Text().Slice(anchor, caret).String()
	if strings.TrimSpace(selected) == "" {
		a.status.Set("先选中一段文字")
		return
	}
	provider, model, missing := a.aiConfigured()
	if missing != "" {
		a.status.Set(missing)
		return
	}
	body := []rune(selected)
	if len(body) > aiTextLimit {
		body = body[:aiTextLimit]
	}
	text := string(body)

	a.aiClose()
	request, cancel := context.WithCancel(context.Background())
	a.aiCancel = cancel
	a.aiTarget, a.aiAnchor, a.aiCaret = n, anchor, caret
	a.aiTitle.Set(aiActionTitle(action))
	a.aiText.Set("")
	a.aiNote.Set(aiInFlightNote)
	a.aiOpen.Set(true)

	account, base, needsKey := provider.keyAccount(), provider.BaseURL, provider.NeedsKey
	modelID := model.ID
	post := a.aiPoster()
	go func() {
		key := ""
		if needsKey {
			if stored, err := keychainPassword(aiKeychainService, account); err == nil {
				key = stored
			}
		}
		if needsKey && key == "" {
			post(func() { a.aiNote.Set("先保存这家服务商的密钥（设置 → AI → 密钥）") })
			return
		}
		// Deltas are collected here and published in runs: setting a signal for
		// every character would repaint faster than anyone can read.
		var reply strings.Builder
		last := time.Time{}
		err := aiChatStream(request, base, key, modelID, instructions, text, aiTemperature(action), func(delta string) {
			reply.WriteString(delta)
			if time.Since(last) < 30*time.Millisecond {
				return
			}
			last = time.Now()
			snapshot := reply.String()
			post(func() { a.aiText.Set(snapshot) })
		})
		current, message := reply.String(), ""
		if err != nil {
			message = err.Error()
		}
		post(func() {
			a.aiText.Set(current)
			switch {
			case request.Err() != nil:
				// Cancelled by the user; the card is already closing.
			case message != "":
				a.aiNote.Set(message)
			case strings.TrimSpace(current) == "":
				a.aiNote.Set("已连接，但回复是空的")
			default:
				a.aiNote.Set("完成 · 替换或插入后仍可 ⌘Z 撤销")
			}
		})
	}()
}

// aiPoster is how a request hands work back to the UI thread: the window's
// context in the app, a queue the tests drain when there is none.
func (a *notebookApp) aiPoster() func(func()) {
	if a.aiPost != nil {
		return a.aiPost
	}
	if a.ctx != nil {
		return a.ctx.Post
	}
	return func(fn func()) { fn() }
}

// aiApply writes the card's text into the editor: 替换 covers the selection,
// 插入 lands after it.
func (a *notebookApp) aiApply(replace bool) {
	result := strings.TrimSpace(a.aiText.Peek())
	if result == "" {
		a.aiNote.Set("还没有结果")
		return
	}
	n := a.aiTarget
	if n == nil || n != a.current.Peek() {
		a.status.Set("笔记已切换，结果没有写入")
		a.aiClose()
		return
	}
	anchor, caret := a.aiAnchor, a.aiCaret
	if replace {
		n.doc.SetSelection(anchor, caret)
	} else {
		n.doc.SetSelection(caret, caret)
	}
	n.doc.InsertText(result)
	a.edited(n)
	a.aiClose()
	verb := "已插入"
	if replace {
		verb = "已替换"
	}
	a.status.Set(trf("%s："+verb, aiActionTitle(a.aiTitle.Peek())))
}

// aiCopy puts the card's text on the clipboard, as the original's 复制 does.
func (a *notebookApp) aiCopy() {
	text := strings.TrimSpace(a.aiText.Peek())
	if text == "" {
		a.aiNote.Set("还没有结果")
		return
	}
	if err := mygo.Clipboard.Write(transfer.TextData(text)); err != nil {
		a.aiNote.Set(err.Error())
		return
	}
	a.aiNote.Set("已复制")
}

// aiClose cancels a running request and hides the card.
func (a *notebookApp) aiClose() {
	if a.aiCancel != nil {
		a.aiCancel()
		a.aiCancel = nil
	}
	a.aiTarget = nil
	a.aiOpen.Set(false)
}

// aiResultCard is the card under the editor: title, streamed text, and the four
// buttons the original's panel offers.
func (a *notebookApp) aiResultCard() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10, 12), s.Radius(10),
		s.BorderWidth(1), s.BorderColor(settingsRuleColor), s.Background(panelFill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return tr(a.aiTitle.Get()) }).Label(tr("AI 动作")).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(settingsTitleInk))
			ui.Text(func() string { return trStatus(a.aiNote.Get()) }).Label(tr("AI 状态")).Style(s.FontSize(12), s.TextColor(settingsNoteColor), s.Grow(1), s.MaxLines(2))
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(140), s.MinHeight(40)).Children(func() {
			ui.Text(a.aiText).Label(tr("AI 结果")).Style(s.FontSize(13), s.TextColor(bodyInk), s.Width(s.Fill))
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			settingsPill(tr("替换"), func() { a.aiApply(true) })
			settingsPill(tr("插入"), func() { a.aiApply(false) })
			settingsPill(tr("复制"), a.aiCopy)
			settingsPill(tr("关闭"), a.aiClose)
		})
	})
}
