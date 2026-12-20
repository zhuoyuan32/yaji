package main

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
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
	// aiChatMinWidth is the narrowest the pane gets when the display has little
	// room beside the note window.
	aiChatMinWidth = 260
	// aiPaneOverlap is how far the pane's window reaches over the note window:
	// the window system rounds the note window's right corners on a continuous
	// curve that starts turning about twenty-four points before the edge, so
	// the pane's window reaches that far over to cover every part the note
	// window gives up there, and carries the note window's own panel on.
	aiPaneOverlap = 25
	// aiPaneInsetLeft is where the pane's panel begins inside its window: the
	// window's first points stand over the note window only to cover the
	// corners the system rounds on it, so the panel starts five points inside
	// the note window — the note's own card keeps its right corners, and the
	// gap between that card and the pane's card falls there.
	aiPaneInsetLeft = 20
	// aiPaneCorner is the radius of the pane's right corners: the note window's
	// own corners, and the frosted skin's card radius inside them.
	aiPaneCorner float32 = 16
	// aiPaneFrame is the clear margin the pane's window keeps round its panel on
	// the top, right and bottom. The window system rounds every window's
	// corners at aiPaneCorner, so the window stands that far out for its own
	// rounded corners to fall outside the note window, and the margin also
	// holds the shadow the pane casts in place of the note window's.
	aiPaneFrame = 32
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
	if aiPaneDocked {
		// The pane is a column of the note window (aiChatPaneColumn): the
		// layout draws it as aiChatOpen says, and there is no window to place.
		return
	}
	if w := a.aiWin; w != nil && !w.IsDestroyed() {
		// The window outlives a language switch, so its title follows here.
		if want := tr(aiChatPaneTitle); w.Title() != want {
			w.SetTitle(want)
		}
		a.placeAIChatWindow()
		w.Show()
		a.attachAIPane()
		a.setPaneInputRegion()
		return
	}
	x, y, width, height := a.aiChatWindowFrame()
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: tr(aiChatPaneTitle), Width: width, Height: height,
		Position: &mygo.Point{X: x, Y: y},
		// The pane keeps the note window's height, and its width is the display's
		// to give: it narrows when the note window stands near the display's edge.
		MinWidth:      aiChatMinWidth + aiPaneInsetLeft + aiPaneFrame,
		MaxWidth:      aiChatMaxWidth + aiPaneInsetLeft + aiPaneFrame,
		DisableResize: true, DisableMove: true,
		DisableMinimize: true, DisableMaximize: true, DisableFullScreen: true,
		// Above the note window it belongs to, and shown and hidden with it.
		Parent: a.win,
		// A clear, frameless, square window: the pane reaches over the note
		// window's right corners and rounds only its own right ones, so the
		// two windows read as one panel. The pane casts no shadow of its own:
		// the window server's shadow would fall across the note window at
		// the seam.
		Frameless: true, Transparent: true, DisableShadow: true,
		BackgroundColor: "transparent",
		Content:         ui.View(func() { a.aiChatWindowView() }),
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
	a.attachAIPane()
	a.setPaneInputRegion()
}

// hideAIChatWindow puts the pane window out of sight without throwing it away.
func (a *notebookApp) hideAIChatWindow() {
	if aiPaneDocked {
		return
	}
	a.detachAIPane()
	if w := a.aiWin; w != nil && !w.IsDestroyed() && w.IsVisible() {
		w.Hide()
	}
}

// destroyAIChatWindow is the pane window going away for good, as the note
// window it belongs to closes.
func (a *notebookApp) destroyAIChatWindow() {
	a.detachAIPane()
	if a.aiChatCancel != nil {
		a.aiChatCancel()
		a.aiChatCancel = nil
	}
	a.aiChatOpen.Set(false)
	a.aiChatBusy.Set(false)
	if aiPaneDocked {
		return
	}
	w := a.aiWin
	a.aiWin = nil
	if w != nil && !w.IsDestroyed() {
		w.Close()
	}
}

// aiPaneDocked says the pane is a column of the note window rather than a window
// of its own. On macOS the pane is the note window's child window, so the window
// server moves the two as one and they read as a single panel. Windows and Linux
// keep no child windows: a window of its own there stands beside the note as a
// second window, with a frame of its own, a shadow of its own and a place of its
// own in the task switcher. There the pane is drawn inside the note window
// instead, as its rightmost column (aiChatPaneColumn).
var aiPaneDocked = runtime.GOOS != "darwin"

// aiPaneDockedOpen says the pane shows as the note window's rightmost column.
func (a *notebookApp) aiPaneDockedOpen() bool {
	return aiPaneDocked && a.aiChatOpen.Get() && !a.presenting.Get()
}

// aiChatWindowFrame is where the pane window goes: its left edge aiPaneOverlap
// points inside the note window's right edge, its panel stands aiPaneFrame
// points inside the window's own top, right and bottom, and the window is as
// tall as the note window plus that frame above and below, so that the corners
// the system rounds on the window fall outside the note window and the margin
// holds the shadow the pane casts. The panel narrows when the display has not
// room for its full width beside the note window, as the original's pane gives
// up width there, so that it always stands against the note window rather than
// over it.
func (a *notebookApp) aiChatWindowFrame() (x, y, width, height int) {
	panel := a.aiPanePanelWidth()
	width, height = panel+aiPaneInsetLeft+aiPaneFrame, 800+2*aiPaneFrame
	main := a.win
	if main == nil || main.IsDestroyed() {
		return 0, 0, width, height
	}
	b := main.Bounds()
	height = b.Height + 2*aiPaneFrame
	x, y = b.X+b.Width-aiPaneOverlap, b.Y-aiPaneFrame
	wa, onDisplay := workAreaOf(b)
	if onDisplay {
		// The pane's window holds its panel and the clear margins around it:
		// aiPaneInsetLeft stands left of the panel and aiPaneFrame right of it.
		// Only what is left past both can be the panel's width; a wider window
		// would not fit the display, and the window system would shove it back
		// over the note window, hiding the note's corner and the buttons beside
		// its title.
		if room := wa.X + wa.Width - x - (aiPaneInsetLeft + aiPaneFrame); room < panel {
			panel = max(room, aiChatMinWidth)
		}
		if y < wa.Y-aiPaneFrame {
			y = wa.Y - aiPaneFrame
		}
		if y+height > wa.Y+wa.Height+aiPaneFrame {
			y = wa.Y + wa.Height + aiPaneFrame - height
		}
	}
	width = panel + aiPaneInsetLeft + aiPaneFrame
	if onDisplay {
		// Even the narrowest pane may not fit beside a note window at the
		// display's edge: the pane then gives up its place and stands over the
		// note window's edge instead of being placed by the window system.
		if right := wa.X + wa.Width; x+width > right {
			x = right - width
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

// note window is moved, resized or zoomed.
func (a *notebookApp) placeAIChatWindow() {
	w := a.aiWin
	if w == nil || w.IsDestroyed() {
		return
	}
	x, y, width, height := a.aiChatWindowFrame()
	b := w.Bounds()
	if b.Width != width || b.Height != height {
		w.SetSize(width, height)
		a.setPaneInputRegion()
	}
	if b.X != x || b.Y != y {
		w.SetPosition(x, y)
	}
}

// setPaneInputRegion limits the pane's window to taking the mouse over its
// panel: the frame round the panel is clear, and a press there belongs to what
// lies behind — the note window's edge, another window, the desktop.
func (a *notebookApp) setPaneInputRegion() {
	w := a.aiWin
	if w == nil || w.IsDestroyed() {
		return
	}
	_, _, width, height := a.aiChatWindowFrame()
	w.SetInputRegion([]mygo.Rectangle{{
		X: aiPaneInsetLeft, Y: aiPaneFrame,
		Width: width - aiPaneInsetLeft - aiPaneFrame, Height: height - 2*aiPaneFrame,
	}})
}

// attachAIPane hooks the pane window to the note window, so that the window
// system carries the pane with the note window as it is dragged (on macOS the
// pane becomes the note window's child window; see ai_chat_darwin.go). Where it
// cannot, the move callbacks place the pane instead.
func (a *notebookApp) attachAIPane() {
	a.aiChild = attachPaneToNoteWindow(a.win, a.aiWin)
}

// detachAIPane lets the pane window go its own way again as it hides.
func (a *notebookApp) detachAIPane() {
	if a.aiChild {
		detachPaneFromNoteWindow(a.win, a.aiWin)
		a.aiChild = false
	}
}

// aiPlaceDelay is how long after the note window's last move the pane is placed
// against it again: longer than the wait between the moves a drag sends, so
// that the pane is placed once, after the drag has ended.
const aiPlaceDelay = 240 * time.Millisecond

// paneMovedNoteWindow runs as the note window is moved. A pane the window
// system carries with the note window (aiChild) needs no placing during the
// drag: its frame is the note window's, moved as one, while AppKit's own frame
// for the note window — where aiChatWindowFrame reads it — is only updated
// about ten times a second, so placing the pane mid-drag would put it where
// the window was. Once the moves stop, the pane is placed again: that is what
// keeps it as far over the note window as the display has room for.
func (a *notebookApp) paneMovedNoteWindow() {
	if !a.aiChild {
		a.placeAIChatWindow()
		return
	}
	a.aiPlaceGen++
	gen := a.aiPlaceGen
	time.AfterFunc(aiPlaceDelay, func() {
		if a.ctx == nil {
			return
		}
		a.ctx.Post(func() {
			if a.aiPlaceGen != gen {
				return
			}
			if w := a.aiWin; w != nil && !w.IsDestroyed() && w.IsVisible() {
				a.placeAIChatWindow()
			}
		})
	})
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

// aiChatPill is the original's AI button in the editor's corner: a round icon
// button with the sparkle in the brand ink, on a hairline over the page, filled
// with the brand while the pane shows or the pointer is on it.
func (a *notebookApp) aiChatPill() ui.Element {
	open := func() bool { return a.aiChatOpen.Get() }
	return ui.Button("✦").Label(tr("问问这篇笔记")).Tooltip(tr("问问这篇笔记")).OnClick(a.toggleAIChat).Style(
		s.Width(26), s.Height(26), s.NoShrink(true), s.Padding(0), s.Radius(13),
		s.FontSize(12.5), s.Align(s.Center), s.Justify(s.Center),
		s.Background(func() s.Color {
			if open() {
				return green
			}
			return a.pageFill()
		}),
		s.BorderWidth(1),
		s.BorderColor(func() s.Color {
			if open() {
				return green
			}
			return settingsRuleDeep
		}),
		s.TextColor(func() s.Color {
			if open() {
				return white
			}
			return green
		}),
		s.Hover(s.Background(green), s.BorderColor(green), s.TextColor(white)),
		s.Pressed(s.Scale(.96)),
	)
}

// aiCardSurface is the input box's raised surface, as the original's
// aiPanelSurfaceColor: white in light, a raised charcoal in dark.
func (a *notebookApp) aiCardSurface() s.Color {
	if a.frosted() {
		return aiPaneCardFill
	}
	return aiPaneCardPaper
}

// aiPaneRule is the pane's quiet rule: the original's panelHairlineColor — the
// frosted skin's cool hairline, or under paper the column hairline, which is
// dark enough to outline the input box on the white page. The conversation's
// top and bottom rules and the input box's border use it.
func (a *notebookApp) aiPaneRule() s.Color {
	if a.frosted() {
		return aiPaneHairline
	}
	return lineColor
}

// aiPaneBackdrop draws the pane's left hairline: the original's vertical
// gradient in the frosted skin, a quiet rule under paper.
func (a *notebookApp) aiPaneBackdrop(p *ui.Painter, r ui.Rect) {
	line := ui.Rect{X: r.X, Y: r.Y, W: 1, H: r.H}
	if !a.frosted() {
		p.Fill(line, a.aiPaneRule(), 0)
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

// aiPaneShadow casts round the pane's outer edges the shadow the note window's
// own window shadow would cast there, as the window server casts it only round
// the note window's rectangle. Two shadows fitted to the alpha the note window
// shows along its top, right and bottom: a soft one falling mostly below, and
// the close dark edge along the border. It is clipped to the note window's
// right edge, where the note window casts its own shadow already.
func (a *notebookApp) aiPaneShadow(p *ui.Painter, r ui.Rect) {
	cut := r.X
	var side ui.Path
	side.MoveTo(cut, r.Y-3*aiPaneFrame).
		LineTo(r.X+r.W+3*aiPaneFrame, r.Y-3*aiPaneFrame).
		LineTo(r.X+r.W+3*aiPaneFrame, r.Y+r.H+3*aiPaneFrame).
		LineTo(cut, r.Y+r.H+3*aiPaneFrame).
		Close()
	p.ClipPath(&side, func() {
		p.Shadow(r, aiPaneCorner, 0, 7.3, 5.8, 3.6, s.RGBA(0, 0, 0, 0.31))
		p.Shadow(r, aiPaneCorner, 0, .3, 1.1, 0, s.RGBA(0, 0, 0, 0.79))
	})
}

// aiPaneChrome draws what the pane's window shows outside its panel before the
// panel itself: the shadow it casts, and the two corners the note window gives
// away at the seam. The window system rounds a window's corners on a
// continuous curve, which turns in about aiPaneCorner points from each edge
// and reaches further than the circular arc of that radius; the note window's
// right corners are cut just where the pane's backdrop ends, so the desktop
// would show through a crescent between the note's card and the pane's, and
// through the band the curve's long tail leaves faint along the top and bottom
// rows. The pane paints its backdrop — the skin's gradient, or the page — in
// both, with the note window's rim along the top and bottom, so the seam has no
// gap and the note's card keeps its rounded corner whole.
func (a *notebookApp) aiPaneChrome(p *ui.Painter, r ui.Rect) {
	a.aiPaneShadow(p, r)
	rim := s.RGBA(255, 255, 255, 0.08)
	// The backdrop is painted over the panel; what stands left of it needs the
	// same backdrop, so it is asked for over a rect that holds both.
	under := ui.Rect{X: 0, Y: r.Y, W: r.W + r.X, H: r.H}
	backdrop := func() {
		if a.frosted() {
			a.drawShellBackdrop(p, under)
		} else {
			p.Fill(under, a.pageFill(), 0)
		}
	}
	// cornerTail is how far down from the top, and up from the bottom, the
	// window system's corner curve fades the note window's own rows out: under
	// a point at two pixels a point it is the first row or two only, and it
	// stops well short of the card, which stands frostedCardInset points in.
	const cornerTail float32 = 3
	for _, top := range []bool{true, false} {
		// The tail: the note window's top or bottom rows, from the pane's own
		// left edge to the panel, where the curve has already faded the note
		// window a little and a smear of the desktop shows through.
		tail := ui.Rect{X: 0, Y: r.Y, W: r.X, H: cornerTail}
		if !top {
			tail.Y = r.Y + r.H - cornerTail
		}
		// The rim runs to where the crescent below takes it over.
		tailRim := ui.Rect{X: 0, Y: tail.Y, W: float32(aiPaneOverlap - aiPaneCorner), H: 1}
		if !top {
			tailRim.Y = r.Y + r.H - 1
		}
		p.Clip(tail, 0, func() {
			backdrop()
			p.Fill(tailRim, rim, 0)
		})
		sliver := aiPaneCornerSliver(r, top)
		if sliver == nil {
			continue
		}
		p.ClipPath(sliver, func() {
			backdrop()
			line := ui.Rect{X: 0, Y: r.Y + r.H - 1, W: float32(aiPaneInsetLeft), H: 1}
			if top {
				line.Y = r.Y
			}
			p.Fill(line, rim, 0)
		})
	}
}

// aiPaneCornerSliver is the crescent the note window's own rounded corner cuts
// away at the seam: the part of the pane's window left of its panel that lies
// outside the note window's corner arc. It is nil when the panel starts where
// the arc does.
func aiPaneCornerSliver(r ui.Rect, top bool) *ui.Path {
	// The sliver reaches a point past the window's corner arc, into the note
	// window's own backdrop, and a point into the panel: the two anti-aliased
	// edges of the arc would otherwise meet exactly, leaving a hairline of the
	// desktop showing along it.
	const overlap = 1
	cx := float32(aiPaneOverlap - aiPaneCorner)
	radius := float32(aiPaneCorner - overlap)
	x1 := r.X + overlap
	dx := x1 - cx
	if dx < 0 {
		dx = 0
	}
	if dx >= radius {
		return nil
	}
	cy := r.Y + aiPaneCorner
	edge := float32(-1)
	if !top {
		cy = r.Y + r.H - aiPaneCorner
		edge = 1
	}
	h := float32(math.Sqrt(float64(radius*radius - dx*dx)))
	var path ui.Path
	path.MoveTo(cx, cy+edge*radius)
	path.LineTo(cx, cy+edge*aiPaneCorner)
	path.LineTo(x1, cy+edge*aiPaneCorner)
	path.LineTo(x1, cy+edge*h)
	from := math.Atan2(float64(edge*h), float64(dx))
	to := math.Pi / 2 * float64(edge)
	const steps = 8
	for i := 1; i <= steps; i++ {
		ang := from + (to-from)*float64(i)/steps
		path.LineTo(cx+radius*float32(math.Cos(ang)), cy+radius*float32(math.Sin(ang)))
	}
	path.Close()
	return &path
}

// aiPaneRim draws the one-point light rim the note window carries round its
// edge, along the top, right and bottom the pane shows and round its right
// corners. The left stands over the note window, where a rim would draw a
// line down the seam.
func (a *notebookApp) aiPaneRim(p *ui.Painter, r ui.Rect) {
	// Measured off the note window: an eighth of white over the backdrop, in
	// both skins and both appearances.
	rim := s.RGBA(255, 255, 255, 0.08)
	// The rim is the ring between the panel's outline and the same outline a
	// point inside: the left side is not inset, so it is no edge at all.
	var ring ui.Path
	addRoundRect(&ring, r, [4]float32{0, aiPaneCorner, aiPaneCorner, 0})
	addRoundRect(&ring, ui.Rect{X: r.X, Y: r.Y + 1, W: r.W - 1, H: r.H - 2},
		[4]float32{0, aiPaneCorner - 1, aiPaneCorner - 1, 0})
	ring.FillRule(ui.EvenOdd)
	p.FillPath(&ring, rim)
}

// arcK is the control point distance of a quarter circle as a cubic Bézier:
// 4/3·(√2−1).
const arcK = .5522848

// addRoundRect adds a rounded rectangle to path: each corner turned by its
// radius, from the top left clockwise (Rect, radii).
func addRoundRect(path *ui.Path, r ui.Rect, radii [4]float32) {
	x0, y0 := r.X, r.Y
	x1, y1 := r.X+r.W, r.Y+r.H
	tl, tr, br, bl := radii[0], radii[1], radii[2], radii[3]
	path.MoveTo(x0+tl, y0)
	path.LineTo(x1-tr, y0)
	if tr > 0 {
		path.CubeTo(x1-tr+tr*arcK, y0, x1, y0+tr-tr*arcK, x1, y0+tr)
	}
	path.LineTo(x1, y1-br)
	if br > 0 {
		path.CubeTo(x1, y1-br+br*arcK, x1-br+br*arcK, y1, x1-br, y1)
	}
	path.LineTo(x0+bl, y1)
	if bl > 0 {
		path.CubeTo(x0+bl-bl*arcK, y1, x0, y1-bl+bl*arcK, x0, y1-bl)
	}
	path.LineTo(x0, y0+tl)
	if tl > 0 {
		path.CubeTo(x0, y0+tl-tl*arcK, x0+tl-tl*arcK, y0, x0+tl, y0)
	}
	path.Close()
}

// aiPaneShell draws the frosted pane window's backdrop: the skin's gradient
// with the note window's rim round it.
func (a *notebookApp) aiPaneShell(p *ui.Painter, r ui.Rect) {
	a.drawShellBackdrop(p, r)
	a.aiPaneRim(p, r)
}

// aiPanePaper draws the paper pane window: the rim, and the hairline that
// separates the pane from the note beside it.
func (a *notebookApp) aiPanePaper(p *ui.Painter, r ui.Rect) {
	a.aiPaneRim(p, r)
	a.aiPaneBackdrop(p, r)
}

// aiChatMaxWidth is the widest the pane grows when its divider is dragged out.
const aiChatMaxWidth = 560

// aiNoteMinWidth is the narrowest the note window gets while the divider is
// dragged: the window's own minimum width (main.go).
const aiNoteMinWidth = 960

// aiDividerGrab is how wide the grab strip on the pane's divider is, in points.
const aiDividerGrab = 10

// aiPanePanelWidth is the pane's panel width: 360 unless its divider was dragged.
func (a *notebookApp) aiPanePanelWidth() int {
	if a.aiPaneWidth >= aiChatMinWidth && a.aiPaneWidth <= aiChatMaxWidth {
		return a.aiPaneWidth
	}
	return aiChatWidth
}

// aiDividerDrag is the press dragging the divider between the note and the pane.
type aiDividerDrag struct {
	active                bool
	atX                   float32
	panelWidth, noteWidth int
	noteHeight            int
}

// aiDividerHandle is the grab strip where the divider between the note and the
// pane stands: dragging it moves the divider, giving the width to the pane or
// to the note window, as the original's AI pane divider does.
func (a *notebookApp) aiDividerHandle() {
	ui.Box().Label(tr("调整 AI 面板宽度")).Style(
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(aiDividerGrab),
		s.Cursor(s.CursorResizeColumn),
	).OnPointer(a.aiDividerPointer)
}

// aiEdgeDrag is the press dragging the pane's outer edge.
type aiEdgeDrag struct {
	active     bool
	atX        float32
	panelWidth int
}

// aiEdgeHandle is the grab strip on the pane's outer edge: dragging it widens or
// narrows the pane, as dragging the edge of a window does.
func (a *notebookApp) aiEdgeHandle() {
	ui.Box().Label(tr("调整 AI 面板宽度")).Style(
		s.Position(s.Absolute), s.Right(0), s.Top(0), s.Bottom(0), s.Width(aiDividerGrab),
		s.Cursor(s.CursorResizeColumn),
	).OnPointer(a.aiEdgePointer)
}

// aiEdgePointer drags the pane's outer edge: the pane takes or gives width there,
// up to the display's edge.
func (a *notebookApp) aiEdgePointer(ev ui.PointerEvent) {
	note, pane := a.win, a.aiWin
	if note == nil || pane == nil || note.IsDestroyed() || pane.IsDestroyed() {
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		a.aiEdgeDrag = aiEdgeDrag{active: true, atX: float32(pane.Bounds().X) + ev.Window.X, panelWidth: a.aiPanePanelWidth()}
	case ui.PointerMove:
		d := a.aiEdgeDrag
		if !d.active {
			return
		}
		dx := int(math.Round(float64(float32(pane.Bounds().X) + ev.Window.X - d.atX)))
		panel := min(max(d.panelWidth+dx, aiChatMinWidth), aiChatMaxWidth)
		// The pane's outer edge cannot go past the display's edge.
		pb := pane.Bounds()
		if wa, ok := workAreaOf(mygo.Rectangle{X: pb.X + aiPaneInsetLeft, Y: pb.Y + aiPaneFrame, Width: panel, Height: pb.Height}); ok {
			if room := wa.X + wa.Width - (pb.X + aiPaneInsetLeft); panel > room {
				panel = max(room, aiChatMinWidth)
			}
		}
		if panel == a.aiPanePanelWidth() {
			return
		}
		a.aiPaneWidth = panel
		a.placeAIChatWindow()
	case ui.PointerRelease, ui.PointerCancel:
		if a.aiEdgeDrag.active {
			a.aiEdgeDrag.active = false
			a.saveAIPaneWidth()
		}
	}
}

// aiDividerPointer drags the pane's divider.
func (a *notebookApp) aiDividerPointer(ev ui.PointerEvent) {
	note, pane := a.win, a.aiWin
	if note == nil || pane == nil || note.IsDestroyed() || pane.IsDestroyed() {
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		nb := note.Bounds()
		a.aiDividerDrag = aiDividerDrag{
			active: true, atX: float32(pane.Bounds().X) + ev.Window.X,
			panelWidth: a.aiPanePanelWidth(), noteWidth: nb.Width, noteHeight: nb.Height,
		}
	case ui.PointerMove:
		d := a.aiDividerDrag
		if !d.active {
			return
		}
		dx := int(math.Round(float64(float32(pane.Bounds().X) + ev.Window.X - d.atX)))
		panel := min(max(d.panelWidth-dx, aiChatMinWidth), aiChatMaxWidth)
		noteWidth := d.noteWidth + (d.panelWidth - panel)
		if noteWidth < aiNoteMinWidth {
			noteWidth = aiNoteMinWidth
			panel = d.panelWidth - (noteWidth - d.noteWidth)
		}
		if panel == a.aiPanePanelWidth() && noteWidth == d.noteWidth {
			return
		}
		a.aiPaneWidth = panel
		note.SetSize(noteWidth, d.noteHeight)
		a.placeAIChatWindow()
	case ui.PointerRelease, ui.PointerCancel:
		if a.aiDividerDrag.active {
			a.aiDividerDrag.active = false
			a.saveAIPaneWidth()
		}
	}
}

// saveAIPaneWidth writes the pane's width to the settings file once the drag has
// settled.
func (a *notebookApp) saveAIPaneWidth() {
	width := a.aiPanePanelWidth()
	time.AfterFunc(300*time.Millisecond, func() {
		save := func() {
			if a.aiPanePanelWidth() != width {
				return
			}
			p := a.workspace.prefs.Peek()
			p.AIPaneWidth = width
			if err := savePreferences(a.workspace.prefsPath, p); err != nil {
				a.report(err)
				return
			}
			a.workspace.prefs.Set(p)
		}
		if ctx := a.ctx; ctx != nil {
			ctx.Post(save)
			return
		}
		save()
	})
}

// aiPaneHeaderPress is the press dragging the pane by its header.
type aiPaneHeaderPress struct {
	active       bool
	atX, atY     float32
	noteX, noteY int
}

// aiChatHeaderPointer drags the pane by its header, which moves the note window:
// the pane is the note window's child window, so the note window carries it
// along, and the whole of it moves as one.
func (a *notebookApp) aiChatHeaderPointer(ev ui.PointerEvent) {
	note, pane := a.win, a.aiWin
	if note == nil || pane == nil || note.IsDestroyed() || pane.IsDestroyed() {
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 || ev.Clicks > 1 {
			return
		}
		nb, pb := note.Bounds(), pane.Bounds()
		a.aiHeaderDrag = aiPaneHeaderPress{
			active: true, atX: float32(pb.X) + ev.Window.X, atY: float32(pb.Y) + ev.Window.Y,
			noteX: nb.X, noteY: nb.Y,
		}
	case ui.PointerMove:
		d := a.aiHeaderDrag
		if !d.active {
			return
		}
		pb := pane.Bounds()
		dx := int(math.Round(float64(float32(pb.X) + ev.Window.X - d.atX)))
		dy := int(math.Round(float64(float32(pb.Y) + ev.Window.Y - d.atY)))
		note.SetPosition(d.noteX+dx, d.noteY+dy)
	case ui.PointerRelease, ui.PointerCancel:
		a.aiHeaderDrag.active = false
	}
}

// aiPaneFrame points above and below the note window, so the corners the
// system rounds on it fall outside the note window's rectangle: the panel
// drawn here is square on the left where it stands over the note window, and
// carries the note window's own rounded corners on the right. What it draws is
// the note window's own panel carried on — in the frosted skin the backdrop
// with the pane's own card inside it, five points in on every side as the note
// list is, so the gap between the two cards shows the sidebar's gradient; in
// paper the page whole.
func (a *notebookApp) aiChatWindowView() {
	// A window carries its own theme, so the pane asks for the same appearance
	// the shell does (跟随系统 / 浅色 / 深色).
	ctx := ui.Current()
	a.aiTheme.apply(ctx, a.workspace.appearance.Peek())
	ui.Effect(func() {
		a.aiTheme.apply(ctx, a.workspace.appearance.Get())
	})
	ui.Shortcut(0, ui.KeyEscape, func() { a.closeAIChat() })
	// The window is clear, so what the pane casts its shadow on is what lies
	// behind it: the root's theme background would fill the frame round the
	// panel with a colour of its own.
	ctx.Root().Style(s.Background(s.Transparent))
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent),
		s.Padding(aiPaneFrame, aiPaneFrame, aiPaneFrame, aiPaneInsetLeft),
	).Children(func() {
		// The panel's outline: square on the left, the note window's own
		// corner radius on the right. It casts the note window's shadow round
		// its outer edges, and its children paint inside the outline, which
		// is why the backdrop below is a child and not the outline's own
		// drawing.
		panel := func(child func()) {
			ui.Column().Draw(a.aiPaneChrome).Style(
				s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(0),
				s.Radius(0, aiPaneCorner, aiPaneCorner, 0), s.Overflow(s.Clip),
			).Children(func() {
				child()
				a.aiDividerHandle()
				a.aiEdgeHandle()
			})
		}
		ui.DynamicOn(func() bool { return a.frosted() }, func(frosted bool) {
			if !frosted {
				panel(func() {
					ui.Column().Label(tr("AI 问答面板")).Draw(a.aiPanePaper).Style(
						s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
						s.Background(func() s.Color { return a.pageFill() }),
						s.TextColor(ink), s.Font(windowFontOf(a.workspace.prefs.Peek())),
					).Children(func() { a.aiChatPane() })
				})
				return
			}
			panel(func() {
				ui.Column().Draw(a.aiPaneShell).Style(
					s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(0),
				).Children(func() {
					// The card, five points inside the backdrop on every side, as
					// the note list's card stands in the note window: the pane
					// keeps its own card, with the same rounded corners and the
					// same hairline, and the gradient shows in the gap between it
					// and the note.
					ui.Column().Style(
						s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
						s.Padding(frostedCardInset, frostedCardInset, frostedCardInset, frostedCardInset),
					).Children(func() {
						ui.Column().Label(tr("AI 问答面板")).Style(
							s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
							s.Background(func() s.Color { return a.pageFill() }),
							s.Radius(frostedCardRadius), s.Overflow(s.Clip),
							s.BorderWidth(.5), s.BorderColor(frostedCardEdge),
							s.TextColor(ink), s.Font(windowFontOf(a.workspace.prefs.Peek())),
						).Children(func() { a.aiChatPane() })
					})
				})
			})
		})
	})
}

// aiChatPaneColumn draws the pane where it is a column of the note window
// (aiPaneDocked): the note list's and the note's own card, five points inside
// the window on every side, standing against the note's right edge with the same
// gradient gap between the two cards, and a divider on its left to give it
// width.
func (a *notebookApp) aiChatPaneColumn() {
	// Read so that a divider drag lays the column out again.
	a.aiPaneWidthTick.Get()
	panel := float32(a.aiPanePanelWidth())
	font := s.Font(windowFontOf(a.workspace.prefs.Peek()))
	divider := func() {
		ui.Box().Label(tr("调整 AI 面板宽度")).Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(aiDividerGrab),
			s.Cursor(s.CursorResizeColumn),
		).OnPointer(a.aiPaneColumnPointer)
	}
	if !a.frosted() {
		ui.Column().Label(tr("AI 问答面板")).Style(
			s.Width(panel), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.NoShrink(true),
			s.Background(func() s.Color { return a.pageFill() }),
			s.BorderWidth(0, 0, 0, 1), s.BorderColor(lineColor),
			s.TextColor(ink), font,
		).Children(func() {
			divider()
			a.aiChatPane()
		})
		return
	}
	ui.Column().Label(tr("AI 问答面板")).Style(
		s.Width(panel+2*frostedCardInset), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.NoShrink(true),
		s.Padding(frostedCardInset, frostedCardInset, frostedCardInset, frostedCardInset),
	).Children(func() {
		divider()
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(0),
			s.Background(func() s.Color { return a.pageFill() }),
			s.Radius(frostedCardRadius), s.Overflow(s.Clip),
			s.BorderWidth(.5), s.BorderColor(frostedCardEdge),
			s.TextColor(ink), font,
		).Children(func() { a.aiChatPane() })
	})
}

// aiPaneColumnDrag is the press dragging the divider between the note and the
// pane where the pane is a column of the note window.
type aiPaneColumnDrag struct {
	active     bool
	atX        float32
	panelWidth int
}

// aiPaneColumnPointer drags the divider between the note and the pane: the pane
// takes or gives width there, and the note keeps what is left of the window,
// down to its own minimum.
func (a *notebookApp) aiPaneColumnPointer(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		a.aiPaneColumnPress = aiPaneColumnDrag{active: true, atX: ev.Window.X, panelWidth: a.aiPanePanelWidth()}
	case ui.PointerMove:
		d := a.aiPaneColumnPress
		if !d.active {
			return
		}
		dx := int(math.Round(float64(ev.Window.X - d.atX)))
		panel := min(max(d.panelWidth-dx, aiChatMinWidth), aiChatMaxWidth)
		// The note keeps aiNoteMinWidth: the pane takes no more than the
		// window has left to give it.
		if w := a.win; w != nil && !w.IsDestroyed() {
			if room := w.Bounds().Width - aiNoteMinWidth; panel > room {
				panel = max(room, aiChatMinWidth)
			}
		}
		if panel == a.aiPanePanelWidth() {
			return
		}
		a.aiPaneWidth = panel
		a.aiPaneWidthTick.Set(panel)
	case ui.PointerRelease, ui.PointerCancel:
		if a.aiPaneColumnPress.active {
			a.aiPaneColumnPress.active = false
			a.saveAIPaneWidth()
		}
	}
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
		// The original draws the header's rule with rowHairline in both skins.
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(settingsRule))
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
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(func() s.Color { return a.aiPaneRule() }))
		ui.Box().Style(s.Width(s.Fill), s.Height(10), s.NoShrink(true))
		ui.Column().Style(s.Width(s.Fill), s.Height(78), s.NoShrink(true), s.Radius(11),
			s.Background(func() s.Color { return a.aiCardSurface() }), s.BorderWidth(1), s.BorderColor(func() s.Color { return a.aiPaneRule() }),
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
	ui.Row().OnPointer(a.aiChatHeaderPointer).Style(s.Width(s.Fill), s.Height(30), s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(func() {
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
