package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The original's chat pane (AIChatPanel): a pill in the editor's corner opens a
// fixed 360pt column over the note — the note's layout does not move — where you
// ask about the note you are writing. The conversation is kept per note in
// Application Support (AIChatHistory.swift), never in the library.

const (
	aiChatWidth       = 360
	aiChatContextSize = 6000 // runes of the note sent as context
	aiChatHistoryMax  = 12   // turns sent with a request
	aiChatPaneTitle   = "AI 问答"
)

// aiChatTurn is one line of the conversation.
type aiChatTurn struct {
	IsUser bool   `json:"isUser"`
	Text   string `json:"text"`
}

// aiChatConversation is what the history file keeps per note.
type aiChatConversation struct {
	ID        string       `json:"id"`
	NotePath  string       `json:"notePath"`
	NoteTitle string       `json:"noteTitle"`
	UpdatedAt int64        `json:"updatedAt"`
	Turns     []aiChatTurn `json:"turns"`
}

// aiChatSystemPrompt is the original's chatSystemPrompt.
const aiChatSystemPrompt = `你是用户笔记应用里的助手，用户正在写下面这篇笔记。请围绕这篇笔记回答问题、提建议或继续写：
- 只依据笔记内容和用户的要求，不要编造笔记里没有的事实
- 用户没要求时，不要大段复述原文
- 回答简洁，必要时用短列表；用用户提问的语言回答`

// aiChatHistoryOverride keeps the tests' conversations out of the user's
// Application Support.
var aiChatHistoryOverride string

// aiChatHistoryPath is where the conversations live: the original writes
// ~/Library/Application Support/com.zhuozhirong.yaji/AIChat/history.json.
func aiChatHistoryPath() string {
	if aiChatHistoryOverride != "" {
		return aiChatHistoryOverride
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "com.zhuozhirong.yaji", "AIChat", "history.json")
}

func loadAIChatHistory(path string) []aiChatConversation {
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var list []aiChatConversation
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil
	}
	return list
}

func saveAIChatHistory(path string, list []aiChatConversation) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// aiChatTurnsOf returns how the conversation continues for this note.
func aiChatTurnsOf(list []aiChatConversation, notePath string) []aiChatTurn {
	for _, conversation := range list {
		if conversation.NotePath == notePath {
			return conversation.Turns
		}
	}
	return nil
}

// recordAIChat writes the conversation for a note back into the list, keeping
// the original's limit per note.
func recordAIChat(list []aiChatConversation, notePath, noteTitle string, turns []aiChatTurn, now time.Time) []aiChatConversation {
	out := make([]aiChatConversation, 0, len(list)+1)
	for _, conversation := range list {
		if conversation.NotePath != notePath {
			out = append(out, conversation)
		}
	}
	if len(turns) == 0 {
		return out
	}
	id := "chat-" + notePath + "-" + now.Format("20060102-150405")
	out = append([]aiChatConversation{{
		ID: id, NotePath: notePath, NoteTitle: noteTitle,
		UpdatedAt: now.Unix(), Turns: turns,
	}}, out...)
	// One per note is what this version keeps; the file does not grow with
	// every question.
	seen := map[string]bool{}
	kept := out[:0]
	for _, conversation := range out {
		if seen[conversation.NotePath] {
			continue
		}
		seen[conversation.NotePath] = true
		kept = append(kept, conversation)
	}
	return kept
}

// toggleAIChat opens or closes the pane for the current note.
func (a *notebookApp) toggleAIChat() {
	if a.aiChatOpen.Peek() {
		a.closeAIChat()
		return
	}
	n := a.current.Peek()
	if n == nil || a.presenting.Peek() {
		a.status.Set("先打开一篇笔记")
		return
	}
	if !a.workspace.prefs.Peek().AIEnabled {
		a.status.Set("先在设置里打开 AI 动作")
		return
	}
	if _, _, missing := a.aiConfigured(); missing != "" {
		a.status.Set(missing)
		return
	}
	a.aiChatPath = n.path
	turns := aiChatTurnsOf(loadAIChatHistory(aiChatHistoryPath()), n.path)
	a.aiChatTurns.Set(turns)
	a.aiChatNote.Set("")
	a.aiChatOpen.Set(true)
}

// closeAIChat puts the pane away and cancels a request in flight.
func (a *notebookApp) closeAIChat() {
	if a.aiChatCancel != nil {
		a.aiChatCancel()
		a.aiChatCancel = nil
	}
	a.aiChatOpen.Set(false)
	a.aiChatBusy.Set(false)
}

// newAIChat clears the conversation shown for this note.
func (a *notebookApp) newAIChat() {
	if a.aiChatBusy.Peek() {
		return
	}
	a.aiChatTurns.Set(nil)
	a.aiChatNote.Set("")
}

// sendAIChat asks about the note with what the field holds.
func (a *notebookApp) sendAIChat() {
	text := strings.TrimSpace(a.aiChatDraft.Peek())
	if text == "" || a.aiChatBusy.Peek() {
		return
	}
	n := a.current.Peek()
	if n == nil || n.path != a.aiChatPath {
		a.aiChatNote.Set("笔记已切换，重新打开 AI 面板再问")
		return
	}
	provider, model, missing := a.aiConfigured()
	if missing != "" {
		a.aiChatNote.Set(missing)
		return
	}

	turns := append([]aiChatTurn{}, a.aiChatTurns.Peek()...)
	turns = append(turns, aiChatTurn{IsUser: true, Text: text})
	a.aiChatTurns.Set(turns)
	a.aiChatDraft.Set("")
	a.aiChatNote.Set("正在回答…")
	a.aiChatBusy.Set(true)

	// The note is the context: its title and the first runes of its body.
	body := n.doc.Text().PlainText()
	if runes := []rune(body); len(runes) > aiChatContextSize {
		body = string(runes[:aiChatContextSize])
	}
	messages := []aiMessage{
		{Role: "system", Content: aiChatSystemPrompt},
		{Role: "system", Content: "【当前笔记：" + noteTitleOf(n.path) + "】\n" + body},
	}
	history := turns[:len(turns)-1]
	if len(history) > aiChatHistoryMax {
		history = history[len(history)-aiChatHistoryMax:]
	}
	for _, turn := range history {
		role := "assistant"
		if turn.IsUser {
			role = "user"
		}
		messages = append(messages, aiMessage{Role: role, Content: turn.Text})
	}
	messages = append(messages, aiMessage{Role: "user", Content: text})

	request, cancel := context.WithCancel(context.Background())
	a.aiChatCancel = cancel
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
			post(func() {
				a.aiChatBusy.Set(false)
				a.aiChatNote.Set("先保存这家服务商的密钥（设置 → AI → 密钥）")
			})
			return
		}
		var answer strings.Builder
		last := time.Time{}
		err := aiChatMessages(request, base, key, modelID, messages, 0.3, func(delta string) {
			answer.WriteString(delta)
			if time.Since(last) < 30*time.Millisecond {
				return
			}
			last = time.Now()
			snapshot := answer.String()
			post(func() {
				shown := append([]aiChatTurn{}, a.aiChatTurns.Peek()...)
				if len(shown) > 0 && !shown[len(shown)-1].IsUser {
					shown[len(shown)-1].Text = snapshot
				} else {
					shown = append(shown, aiChatTurn{Text: snapshot})
				}
				a.aiChatTurns.Set(shown)
			})
		})
		reply := answer.String()
		post(func() {
			a.aiChatBusy.Set(false)
			if request.Err() != nil {
				return
			}
			shown := append([]aiChatTurn{}, a.aiChatTurns.Peek()...)
			switch {
			case err != nil:
				a.aiChatNote.Set(err.Error())
				if len(shown) > 0 && !shown[len(shown)-1].IsUser && strings.TrimSpace(shown[len(shown)-1].Text) == "" {
					shown = shown[:len(shown)-1]
					a.aiChatTurns.Set(shown)
				}
				return
			case strings.TrimSpace(reply) == "":
				a.aiChatNote.Set("已连接，但回复是空的")
				return
			}
			a.aiChatNote.Set("完成")
			if len(shown) > 0 && !shown[len(shown)-1].IsUser {
				shown[len(shown)-1].Text = reply
			} else {
				shown = append(shown, aiChatTurn{Text: reply})
			}
			a.aiChatTurns.Set(shown)
			// Keep it for the next time this note is opened.
			path := aiChatHistoryPath()
			list := recordAIChat(loadAIChatHistory(path), n.path, noteTitleOf(n.path), shown, time.Now())
			if err := saveAIChatHistory(path, list); err != nil {
				a.aiChatNote.Set("回复已显示，但没有存下历史：" + err.Error())
			}
		})
	}()
}

// aiChatPill is the original's "AI" pill in the editor's corner.
func (a *notebookApp) aiChatPill() ui.Element {
	return ui.Button("AI").OnClick(a.toggleAIChat).Tooltip(tr("问问这篇笔记")).Style(
		s.MinWidth(34), s.MinHeight(24), s.Radius(12), s.Padding(2, 10), s.FontSize(12), s.NoShrink(true),
		s.Background(func() s.Color { return a.pageFill() }), s.BorderWidth(1), s.BorderColor(green), s.TextColor(green),
		s.When(func() bool { return a.aiChatOpen.Peek() }, s.Background(green), s.TextColor(white)),
	)
}

// aiChatPane is the 360pt floating panel over the note's right edge: inset
// from the editor's edges with its own rounded corners, border and shadow, so
// it reads as a card over the page in either skin.
func (a *notebookApp) aiChatPane() {
	ui.Column().Label(tr("AI 问答面板")).Style(
		s.Position(s.Absolute), s.Top(8), s.Bottom(8), s.Right(8), s.Width(aiChatWidth), s.ZIndex(10),
		s.Background(chatPaneFill), s.Radius(10), s.Overflow(s.Clip),
		s.BorderWidth(1), s.BorderColor(chatPaneEdge),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 24, Color: chatPaneShadow}),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(44), s.NoShrink(true), s.Gap(8), s.Align(s.Center), s.Padding(0, 12)).Children(func() {
			ui.Text(tr(aiChatPaneTitle)).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(ink))
			ui.Text(aiTitle(a.workspace.prefs.Peek().AIProviders, a.workspace.prefs.Peek().AICurrentProvider, a.workspace.prefs.Peek().AICurrentModel)).
				Style(s.FontSize(11), s.TextColor(settingsNoteColor), s.Grow(1), s.MaxLines(1))
			settingsPill(tr("新对话"), a.newAIChat)
			settingsPill(tr("关闭"), a.closeAIChat)
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(lineColor), s.NoShrink(true))
		ui.ScrollView().Label(tr("AI 对话")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(10), s.Gap(8)).Children(func() {
			ui.Dynamic(func() {
				turns := a.aiChatTurns.Get()
				if len(turns) == 0 {
					ui.Text(tr("问点什么：总结这篇笔记、解释一段、接着往下写…")).Style(s.FontSize(12), s.TextColor(settingsNoteColor), s.Width(s.Fill))
					return
				}
				for _, turn := range turns {
					a.aiChatBubble(turn)
				}
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(lineColor), s.NoShrink(true))
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 12)).Children(func() {
			ui.TextInput(a.aiChatDraft).OnSubmit(a.sendAIChat).Placeholder(tr("问这篇笔记…")).Label(tr("AI 输入")).Disabled(a.aiChatBusy).Style(
				s.Width(s.Fill), s.Height(30), s.Radius(7), s.Padding(5, 10), s.FontSize(13),
				s.BorderWidth(1), s.BorderColor(lineColor), s.Background(settingsFillLight))
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return trStatus(a.aiChatNote.Get()) }).Label(tr("AI 状态")).Style(s.FontSize(11), s.TextColor(settingsNoteColor), s.Grow(1), s.MaxLines(2))
				settingsPill(tr("发送"), a.sendAIChat)
			})
		})
	})
}

// aiChatBubble draws one line of the conversation.
func (a *notebookApp) aiChatBubble(turn aiChatTurn) {
	align := s.Align(s.Start)
	background := chatFill
	if turn.IsUser {
		align = s.Align(s.End)
		background = chatUser
	}
	text := turn.Text
	if strings.TrimSpace(text) == "" {
		text = "…"
	}
	ui.Row().Style(s.Width(s.Fill), s.Justify(func() s.Alignment {
		if turn.IsUser {
			return s.End
		}
		return s.Start
	}())).Children(func() {
		ui.Text(text).Style(
			s.MaxWidth(aiChatWidth-44), s.Padding(8, 10), s.Radius(9), s.FontSize(12.5),
			s.TextColor(bodyInk), s.Background(background), align,
		)
	})
}
