package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The original's chat pane (AIChatPaneView): a pill in the editor's corner opens
// a window of its own beside the note window, 360pt wide and as tall as the
// note's window, with a themed hairline along its left edge — the note's layout
// does not move — where you ask about the note you are writing. The conversation
// is kept per note in Application Support (AIChatHistory.swift), never in the
// library.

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
	a.showAIChatWindow()
}

// closeAIChat puts the pane away and cancels a request in flight.
func (a *notebookApp) closeAIChat() {
	if a.aiChatCancel != nil {
		a.aiChatCancel()
		a.aiChatCancel = nil
	}
	a.aiChatOpen.Set(false)
	a.aiChatBusy.Set(false)
	a.hideAIChatWindow()
}

// showAIChatWindow shows the pane's own window, making it the first time: it
// stands against the note window's right edge, as tall as the note window and
// 360pt wide, as the original's AIChatPaneView stands beside the editor.
func (a *notebookApp) showAIChatWindow() {
	if a.win == nil || a.win.IsDestroyed() || a.presenting.Peek() {
		return
	}
	if w := a.aiWin; w != nil && !w.IsDestroyed() {
		// The window outlives a language switch, so its title follows here.
		if want := tr(aiChatPaneTitle); w.Title() != want {
			w.SetTitle(want)
		}
		a.placeAIChatWindow()
		w.Show()
		return
	}
	x, y, width, height := a.aiChatWindowFrame()
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: tr(aiChatPaneTitle), Width: width, Height: height,
		Position: &mygo.Point{X: x, Y: y},
		// The pane keeps the note window's height: it is a column of that
		// window, not a window whose size is its own to keep.
		MinWidth: width, MaxWidth: width,
		DisableResize: true, DisableMove: true,
		DisableMinimize: true, DisableMaximize: true, DisableFullScreen: true,
		// Above the note window it belongs to, and shown and hidden with it.
		Parent: a.win,
		// The pane draws its own header with its own close button: no traffic
		// lights over it, as the settings window hides them too.
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
		BackgroundColor:   a.aiChatWindowBackground(),
		Content:           ui.View(func() { a.aiChatWindowView() }),
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		// A quit, or the window going away with the note window, closes it.
		if a.appQuitting || a.aiWin != win {
			return
		}
		// Closing the pane's window puts the pane away, as its close button
		// does; the next question shows the same window again.
		e.PreventDefault()
		a.closeAIChat()
	})
	a.aiWin = win
	win.Show()
}

// hideAIChatWindow puts the pane window out of sight without throwing it away.
func (a *notebookApp) hideAIChatWindow() {
	if w := a.aiWin; w != nil && !w.IsDestroyed() && w.IsVisible() {
		w.Hide()
	}
}

// destroyAIChatWindow is the pane window going away for good, as the note
// window it belongs to closes.
func (a *notebookApp) destroyAIChatWindow() {
	if a.aiChatCancel != nil {
		a.aiChatCancel()
		a.aiChatCancel = nil
	}
	a.aiChatOpen.Set(false)
	a.aiChatBusy.Set(false)
	w := a.aiWin
	a.aiWin = nil
	if w != nil && !w.IsDestroyed() {
		w.Close()
	}
}

// aiChatWindowBackground is the colour the pane window is made with, before
// its body paints: the pane's own surface, so the window never flashes another.
func (a *notebookApp) aiChatWindowBackground() string {
	if a.frosted() {
		// aiPaneFill's light and dark.
		return "light-dark(#D8DBE1, #28282B)"
	}
	// paper's light and dark.
	return "light-dark(#FFFFFF, #1E1D1B)"
}

// aiChatWindowFrame is where the pane window goes: against the note window's
// right edge, the same top and height, and pulled back inside the display when
// the note window reaches the display's right edge, as the original's pane
// gives up width when the window has not room for it.
func (a *notebookApp) aiChatWindowFrame() (x, y, width, height int) {
	width, height = aiChatWidth, 800
	main := a.win
	if main == nil || main.IsDestroyed() {
		return 0, 0, width, height
	}
	b := main.Bounds()
	height = b.Height
	x, y = b.X+b.Width, b.Y
	if wa, ok := workAreaOf(b); ok {
		if x+width > wa.X+wa.Width {
			x = wa.X + wa.Width - width
		}
		if x < wa.X {
			x = wa.X
		}
	}
	return x, y, width, height
}

// workAreaOf is the work area of the display the frame stands in: without the
// menu bar and the Dock.
func workAreaOf(r mygo.Rectangle) (mygo.Rectangle, bool) {
	for _, d := range mygo.Screen.Displays() {
		wa := d.WorkArea
		if wa.Width <= 0 || wa.Height <= 0 {
			continue
		}
		if r.X < wa.X || r.X >= wa.X+wa.Width || r.Y < wa.Y || r.Y >= wa.Y+wa.Height {
			continue
		}
		return wa, true
	}
	return mygo.Rectangle{}, false
}

// placeAIChatWindow keeps the pane against the note window's right edge as the
// note window is moved, resized or zoomed.
func (a *notebookApp) placeAIChatWindow() {
	w := a.aiWin
	if w == nil || w.IsDestroyed() {
		return
	}
	x, y, width, height := a.aiChatWindowFrame()
	b := w.Bounds()
	if b.Height != height {
		w.SetSize(width, height)
	}
	if b.X != x || b.Y != y {
		w.SetPosition(x, y)
	}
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
	a.aiChatDraft.Set("")
	a.aiChatAsk(text, text)
}

// aiChatAsk sends prompt to the model. shown is the user bubble's text; an
// empty shown keeps the prompt out of the conversation, as a quick action or
// a skill does when it sends a prepared prompt.
func (a *notebookApp) aiChatAsk(prompt, shown string) {
	if strings.TrimSpace(prompt) == "" || a.aiChatBusy.Peek() {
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

	previous := append([]aiChatTurn{}, a.aiChatTurns.Peek()...)
	turns := append([]aiChatTurn{}, previous...)
	if shown != "" {
		turns = append(turns, aiChatTurn{IsUser: true, Text: shown})
	}
	a.aiChatTurns.Set(turns)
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
	history := previous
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
	messages = append(messages, aiMessage{Role: "user", Content: prompt})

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

// stopAIChat cancels the request in flight.
func (a *notebookApp) stopAIChat() {
	if a.aiChatCancel != nil {
		a.aiChatCancel()
		a.aiChatCancel = nil
	}
	a.aiChatBusy.Set(false)
	a.aiChatNote.Set("已停止")
}

// aiChatPill is the original's "AI" pill in the editor's corner.
func (a *notebookApp) aiChatPill() ui.Element {
	return ui.Button("AI").OnClick(a.toggleAIChat).Tooltip(tr("问问这篇笔记")).Style(
		s.MinWidth(34), s.MinHeight(24), s.Radius(12), s.Padding(2, 10), s.FontSize(12), s.NoShrink(true),
		s.Background(func() s.Color { return a.pageFill() }), s.BorderWidth(1), s.BorderColor(green), s.TextColor(green),
		s.When(func() bool { return a.aiChatOpen.Peek() }, s.Background(green), s.TextColor(white)),
	)
}

// aiPaneSurface is the AI pane's own background: the frosted sidebar's
// fallback surface under the frosted skin, the page itself under paper.
func (a *notebookApp) aiPaneSurface() s.Color {
	if a.frosted() {
		return aiPaneFill
	}
	return a.pageFill()
}

// aiCardSurface is the input box's raised surface, as the original's
// aiPanelSurfaceColor: white in light, a raised charcoal in dark.
func (a *notebookApp) aiCardSurface() s.Color {
	if a.frosted() {
		return aiPaneCardFill
	}
	return aiPaneCardPaper
}

// aiPaneBackdrop draws the pane's left hairline: the original's vertical
// gradient in the frosted skin, a quiet rule under paper.
func (a *notebookApp) aiPaneBackdrop(p *ui.Painter, r ui.Rect) {
	line := ui.Rect{X: r.X, Y: r.Y, W: 1, H: r.H}
	if !a.frosted() {
		p.Fill(line, aiPaneHairline, 0)
		return
	}
	stops := []ui.GradientStop{
		{Color: s.Hex("#E7E9EF").Alpha(.18), At: 0},
		{Color: s.Hex("#E7E9EF").Alpha(0), At: .40},
		{Color: s.Hex("#CDBFCC").Alpha(.015), At: .72},
		{Color: s.Hex("#C2C9D5").Alpha(.09), At: 1},
	}
	if a.pageIsDark() {
		stops = []ui.GradientStop{
			{Color: s.Hex("#D8D8DC").Alpha(.06), At: 0},
			{Color: s.Hex("#D8D8DC").Alpha(0), At: .40},
			{Color: s.Hex("#C8C8CE").Alpha(.03), At: .72},
			{Color: s.Hex("#C8C8CE").Alpha(.06), At: 1},
		}
	}
	p.FillGradient(line, ui.LinearGradient{Angle: 180, Stops: stops}, 0)
}

// aiChatWindowView is the body of the pane's own window: the pane on its own
// surface, with the themed hairline down its left edge standing as the divider
// between the note's window and the pane's, as the original's AIChatPaneView
// draws it.
func (a *notebookApp) aiChatWindowView() {
	// A window carries its own theme, so the pane asks for the same appearance
	// the shell does (跟随系统 / 浅色 / 深色).
	ctx := ui.Current()
	a.aiTheme.apply(ctx, a.workspace.appearance.Peek())
	ui.Effect(func() {
		a.aiTheme.apply(ctx, a.workspace.appearance.Get())
	})
	ui.Shortcut(0, ui.KeyEscape, func() { a.closeAIChat() })
	ui.Column().Label(tr("AI 问答面板")).Draw(a.aiPaneBackdrop).Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(func() s.Color { return a.aiPaneSurface() }), s.TextColor(ink),
		s.Font(windowFontOf(a.workspace.prefs.Peek())),
	).Children(func() {
		a.aiChatPane()
	})
}

// aiChatPane is the pane's column: the header, the conversation or the quick
// actions, and the input card, as the original's AIChatPaneView lays them out.
// The pane fills the window it is given, whatever size that window has.
func (a *notebookApp) aiChatPane() {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Padding(14, 12, 0, 14), s.Gap(0),
	).Children(func() {
		a.aiChatHeader()
		ui.Box().Style(s.Width(s.Fill), s.Height(11), s.NoShrink(true))
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(aiPaneHairline))
		ui.ScrollView().Label(tr("AI 对话")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(10, 2)).Children(func() {
			ui.Dynamic(func() {
				turns := a.aiChatTurns.Get()
				if len(turns) == 0 {
					a.aiChatQuickActions()
					return
				}
				for _, turn := range turns {
					a.aiChatBubble(turn)
				}
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(aiPaneHairline))
		ui.Box().Style(s.Width(s.Fill), s.Height(10), s.NoShrink(true))
		ui.Column().Style(s.Width(s.Fill), s.Height(78), s.NoShrink(true), s.Radius(11),
			s.Background(func() s.Color { return a.aiCardSurface() }), s.BorderWidth(1), s.BorderColor(aiPaneHairline),
			s.Padding(10, 12, 8, 12), s.Gap(4)).Children(func() {
			ui.TextInput(a.aiChatDraft).OnSubmit(a.sendAIChat).Placeholder(tr("问点什么，或输入 / 使用技能")).Label(tr("AI 输入")).Disabled(a.aiChatBusy).Style(
				s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.FontSize(12.5),
				s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0))
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				a.aiChatModelChip()
				a.aiChatSlashChip()
				ui.Box().Style(s.Grow(1))
				a.aiChatSendButton()
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(12), s.NoShrink(true))
	})
}

// aiChatHeader is the pane's top row: the brand badge, AI and the note's
// title, and the history, new-conversation, settings and close buttons.
func (a *notebookApp) aiChatHeader() {
	ui.Row().Style(s.Width(s.Fill), s.Height(30), s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(22), s.Height(22), s.NoShrink(true), s.Radius(11), s.Background(green.Alpha(.13)),
			s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text("✦").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(green))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(0)).Children(func() {
			ui.Text("AI").Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(ink))
			ui.Text(func() string {
				n := a.current.Get()
				if n == nil {
					return ""
				}
				return "《" + noteTitleOf(n.path) + "》"
			}).Style(s.FontSize(10.5), s.TextColor(settingsNoteColor), s.MaxLines(1))
		})
		a.aiChatHistoryButton()
		a.aiChatIconButton("edit", tr("新对话"), a.newAIChat)
		a.aiChatIconButton("gear", tr("AI 设置"), a.openAISettingsTab)
		a.aiChatIconButton("close", tr("关闭"), a.closeAIChat)
	})
}

// aiChatIconButton is one of the header's quiet icon buttons: no border,
// tertiary tint, a hover plate behind it.
func (a *notebookApp) aiChatIconButton(icon, tip string, fn func()) ui.Element {
	return ui.ButtonBase().Label(tip).Tooltip(tip).OnClick(fn).Style(
		s.Width(22), s.Height(22), s.NoShrink(true), s.Padding(0), s.Radius(6),
		s.Background(s.Transparent), s.BorderWidth(0), s.Hover(s.Background(hoverFill)),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Icon(icons[icon]).Style(s.Width(13), s.Height(13), s.TextColor(settingsNoteColor))
	})
}

// aiChatQuickActions is the empty state: three common asks and the privacy
// note, as the original's showQuickActions lays them out.
func (a *notebookApp) aiChatQuickActions() {
	ui.Text(tr("我能帮你做什么")).Style(s.FontSize(10.5), s.FontWeight(s.Medium), s.TextColor(settingsNoteColor), s.Width(s.Fill))
	ui.Box().Style(s.Height(2))
	for _, action := range aiChatQuickActionList() {
		action := action
		a.aiChatQuickRow(action.icon, tr(action.title), func() {
			if a.aiChatBusy.Peek() {
				return
			}
			a.aiChatAsk(action.prompt, action.title)
		})
		ui.Box().Style(s.Height(3))
	}
	ui.Box().Style(s.Height(3))
	ui.Text(tr("只有这篇笔记会发给模型")).Style(s.FontSize(10), s.TextColor(settingsNoteColor), s.Width(s.Fill), s.MaxLines(1))
}

type aiChatQuickAction struct {
	icon, title, prompt string
}

// aiChatQuickActionList are the original's three quick actions, verbatim.
func aiChatQuickActionList() []aiChatQuickAction {
	return []aiChatQuickAction{
		{"text-lines", "总结这篇笔记", "用 3-5 条要点总结这篇笔记，不要复述原文，用笔记本身的语言。"},
		{"edit", "接着往下写", "接着这篇笔记的最后一段往下写一到两句，语气和详略与上文保持一致。"},
		{"scissors", "改得更简洁", "把这篇笔记改得更简洁：删掉重复和空话，保留全部信息，只输出改写后的正文。"},
	}
}

// aiChatQuickRow is one quick action: icon, label and a chevron, with a hover
// plate, 34pt tall.
func (a *notebookApp) aiChatQuickRow(icon, title string, fn func()) {
	ui.ButtonBase().Label(title).OnClick(fn).Style(
		s.Width(s.Fill), s.Height(34), s.NoShrink(true), s.Padding(0, 11), s.Radius(8),
		s.Background(s.Transparent), s.BorderWidth(0), s.Hover(s.Background(hoverFill)),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(icons[icon]).Style(s.Width(14), s.Height(14), s.TextColor(inkSoft))
			ui.Text(title).Style(s.FontSize(12.5), s.TextColor(ink), s.Grow(1), s.MaxLines(1))
			ui.Icon(icons["disclosure-right"]).Style(s.Width(9), s.Height(9), s.TextColor(settingsNoteColor))
		})
	})
}

// aiChatBubble draws one line of the conversation: the user's is a sand
// bubble on the right with its bottom-right corner squared; the assistant's
// is plain full-width text.
func (a *notebookApp) aiChatBubble(turn aiChatTurn) {
	text := turn.Text
	if strings.TrimSpace(text) == "" {
		text = "…"
	}
	if !turn.IsUser {
		ui.Text(text).Style(s.Width(s.Fill), s.FontSize(13), s.LineHeight(1.55), s.TextColor(ink))
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
		ui.Text(text).Style(
			s.MaxWidth(aiChatWidth-56), s.Padding(8, 12), s.Radius(12, 12, 0, 12), s.FontSize(12.5),
			s.TextColor(ink), s.Background(aiUserBubble),
		)
	})
}

// aiChatModelChip is the input's model chip: it names the provider and model
// this conversation uses and opens a menu to switch them.
func (a *notebookApp) aiChatModelChip() {
	ui.Dynamic(func() {
		p := a.workspace.prefs.Get()
		title := aiTitle(p.AIProviders, p.AICurrentProvider, p.AICurrentModel)
		ui.Button(title).Tooltip(tr("模型")).PopoverMenuButton(func(m *ui.Menu) {
			curProvider, curModel := p.AICurrentProvider, p.AICurrentModel
			for _, provider := range p.AIProviders {
				provider := provider
				m.Submenu(provider.Name, func(sub *ui.Menu) {
					if len(provider.Models) == 0 {
						sub.Item(tr("还没有模型")).Disabled(true)
					}
					for _, model := range provider.Models {
						model := model
						sub.Item(model.display()).Checked(provider.ID == curProvider && model.ID == curModel).OnClick(func() {
							a.updateAIPrefs(func(pp *preferences) {
								pp.AICurrentProvider = provider.ID
								pp.AICurrentModel = model.ID
							})
						})
					}
					sub.Separator()
					sub.Item(tr("在设置里修改…")).OnClick(a.openAISettingsTab)
				})
			}
			if len(p.AIProviders) == 0 {
				m.Item(tr("先在设置里添加服务商")).Disabled(true)
			}
			m.Separator()
			m.Item(tr("在设置里更换模型…")).OnClick(a.openAISettingsTab)
		}).Style(
			s.Height(22), s.NoShrink(true), s.Radius(11), s.Padding(0, 10), s.FontSize(11), s.FontWeight(s.Medium),
			s.TextColor(inkSoft), s.Background(aiChipFill), s.Hover(s.Background(aiChipHover)), s.BorderWidth(0),
		)
	})
}

// aiChatSlashChip is the "/" chip: it lists the AI actions and runs one on
// the selection (or the note's start) with the answer landing in the chat.
func (a *notebookApp) aiChatSlashChip() {
	ui.Button("/").Tooltip(tr("技能")).PopoverMenuButton(func(m *ui.Menu) {
		for _, action := range aiActionTitles {
			action := action
			m.Item(tr(action.Title)).OnClick(func() { a.aiChatRunSkill(action.ID) })
		}
	}).Style(
		s.Width(26), s.Height(22), s.NoShrink(true), s.Radius(11), s.Padding(0), s.FontSize(11), s.FontWeight(s.Medium),
		s.TextColor(inkSoft), s.Background(aiChipFill), s.Hover(s.Background(aiChipHover)), s.BorderWidth(0),
		s.Align(s.Center), s.Justify(s.Center),
	)
}

// aiChatRunSkill runs an AI action with its answer in the conversation, as
// the original's runChatSkill: the selection, else the note's first 2000
// runes, goes with the action's instructions.
func (a *notebookApp) aiChatRunSkill(action string) {
	if a.aiChatBusy.Peek() {
		return
	}
	instructions, ok := aiActionInstructions(action)
	if !ok {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	text := ""
	if anchor, caret := n.doc.Selection(); anchor != caret {
		if anchor > caret {
			anchor, caret = caret, anchor
		}
		text = n.doc.Text().Slice(anchor, caret).String()
	}
	if strings.TrimSpace(text) == "" {
		text = n.doc.Text().PlainText()
	}
	runes := []rune(text)
	if len(runes) > 2000 {
		text = string(runes[:2000])
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		a.aiChatNote.Set("先打开一篇笔记")
		return
	}
	preview := []rune(trimmed)
	shown := aiActionTitle(action) + "："
	if len(preview) > 24 {
		shown += string(preview[:24]) + "…"
	} else {
		shown += string(preview)
	}
	a.aiChatAsk(instructions+"\n\n【文字】\n"+trimmed, shown)
}

// aiChatSendButton is the round send button, or the stop button while a
// request is in flight.
func (a *notebookApp) aiChatSendButton() {
	ui.Dynamic(func() {
		if a.aiChatBusy.Get() {
			ui.Button("■").Label(tr("停止")).Tooltip(tr("停止")).OnClick(a.stopAIChat).Style(
				s.Width(26), s.Height(26), s.NoShrink(true), s.Radius(13), s.Padding(0), s.FontSize(9),
				s.Background(settingsNoteColor), s.TextColor(white), s.BorderWidth(0),
				s.Align(s.Center), s.Justify(s.Center),
			)
			return
		}
		ui.Button("↑").Label(tr("发送")).Tooltip(tr("发送")).OnClick(a.sendAIChat).Style(
			s.Width(26), s.Height(26), s.NoShrink(true), s.Radius(13), s.Padding(0), s.FontSize(13), s.FontWeight(s.Semibold),
			s.Background(green), s.TextColor(white), s.BorderWidth(0),
			s.Align(s.Center), s.Justify(s.Center),
		)
	})
}

// aiChatHistoryButton is the header's clock button: it lists the saved
// conversations for this note, and an item restores it into the pane.
func (a *notebookApp) aiChatHistoryButton() {
	n := a.current.Peek()
	ui.ButtonBase().Label(tr("历史对话")).Tooltip(tr("历史对话")).PopoverMenuButton(func(m *ui.Menu) {
		if n == nil {
			m.Item(tr("先打开一篇笔记")).Disabled(true)
			return
		}
		list := loadAIChatHistory(aiChatHistoryPath())
		var mine []aiChatConversation
		for _, c := range list {
			if c.NotePath == n.path {
				mine = append(mine, c)
			}
		}
		if len(mine) == 0 {
			m.Item(tr("这篇笔记还没有对话历史")).Disabled(true)
		}
		for _, c := range mine {
			c := c
			preview := ""
			for _, turn := range c.Turns {
				if turn.IsUser {
					preview = turn.Text
					break
				}
			}
			runes := []rune(preview)
			if len(runes) > 24 {
				preview = string(runes[:24]) + "…"
			}
			if preview == "" {
				preview = tr("未命名")
			}
			m.Item(preview).OnClick(func() { a.aiChatRestore(c) })
		}
		if len(mine) > 0 {
			m.Separator()
			m.Item(tr("清除这篇笔记的历史")).OnClick(func() {
				path := aiChatHistoryPath()
				kept := make([]aiChatConversation, 0, len(list))
				for _, c := range list {
					if c.NotePath != n.path {
						kept = append(kept, c)
					}
				}
				if err := saveAIChatHistory(path, kept); err != nil {
					a.report(err)
				}
			})
		}
	}).Style(
		s.Width(22), s.Height(22), s.NoShrink(true), s.Padding(0), s.Radius(6),
		s.Background(s.Transparent), s.BorderWidth(0), s.Hover(s.Background(hoverFill)),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Icon(icons["clock"]).Style(s.Width(13), s.Height(13), s.TextColor(settingsNoteColor))
	})
}

// aiChatRestore puts a saved conversation back into the pane.
func (a *notebookApp) aiChatRestore(c aiChatConversation) {
	if a.aiChatBusy.Peek() {
		return
	}
	a.aiChatTurns.Set(append([]aiChatTurn{}, c.Turns...))
	a.aiChatNote.Set("")
}

// openAISettingsTab opens the settings window on its AI page.
func (a *notebookApp) openAISettingsTab() {
	a.syncSettingsDrafts(a.workspace.prefs.Peek())
	a.refreshAIKeys()
	a.workspace.settingsTab.Set(3)
	if a.win != nil {
		a.showSettingsWindow()
		return
	}
	a.workspace.settings.Set(true)
}
