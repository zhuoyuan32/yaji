package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The pane opens over the note, sends the note as context, streams the answer
// into a bubble and keeps the conversation per note.
func TestAIChatPaneAsksAboutTheNote(t *testing.T) {
	a, h, svc := prepareAI(t, "这是摘要。", 0, 0)
	n := a.current.Peek()
	svc.reply = "这是摘要。"
	a.toggleAIChat()
	if !a.aiChatOpen.Peek() {
		t.Fatalf("the pane did not open: %q", a.status.Peek())
	}
	if a.aiChatPath != n.path {
		t.Fatalf("pane bound to %q, want %q", a.aiChatPath, n.path)
	}
	a.aiChatDraft.Set("总结一下")
	a.sendAIChat()
	waitChat(t, a, h)
	if got := a.aiChatNote.Peek(); got != "完成" {
		t.Fatalf("note = %q", got)
	}
	turns := a.aiChatTurns.Peek()
	if len(turns) != 2 || !turns[0].IsUser || turns[0].Text != "总结一下" {
		t.Fatalf("turns = %+v", turns)
	}
	if turns[1].Text != "这是摘要。" {
		t.Fatalf("answer = %q", turns[1].Text)
	}
	// The note itself goes along as a system message.
	if !strings.Contains(svc.gotNote, "【当前笔记：") || !strings.Contains(svc.gotNote, "甲") {
		t.Fatalf("context = %q", svc.gotNote)
	}
	// The answer is kept for the next visit.
	saved := aiChatTurnsOf(loadAIChatHistory(filepath.Join(t.TempDir(), "none.json")), n.path)
	if len(saved) != 0 {
		t.Fatal("a missing history file should read as empty")
	}
	a.closeAIChat()
	if a.aiChatOpen.Peek() {
		t.Fatal("the pane stayed open")
	}
}

// waitChat drains the request's UI work until the pane reports an answer.
func waitChat(t *testing.T, a *notebookApp, h *apiTestHarness) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		h.drain()
		if !a.aiChatBusy.Peek() && a.aiChatNote.Peek() != "正在回答…" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the answer never arrived; note = %q", a.aiChatNote.Peek())
}

func TestAIChatHistoryKeepsOneConversationPerNote(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	now := time.Unix(1_800_000_000, 0)
	first := recordAIChat(nil, "工作/甲.md", "甲", []aiChatTurn{{IsUser: true, Text: "问一"}, {Text: "答一"}}, now)
	second := recordAIChat(first, "工作/甲.md", "甲", []aiChatTurn{{IsUser: true, Text: "问二"}, {Text: "答二"}}, now.Add(time.Minute))
	both := recordAIChat(second, "乙.md", "乙", []aiChatTurn{{IsUser: true, Text: "乙问"}}, now.Add(2*time.Minute))
	if len(both) != 2 {
		t.Fatalf("kept %d conversations, want one per note", len(both))
	}
	if err := saveAIChatHistory(path, both); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded := loadAIChatHistory(path)
	if got := aiChatTurnsOf(loaded, "工作/甲.md"); len(got) != 2 || got[0].Text != "问二" {
		t.Fatalf("甲's turns = %+v", got)
	}
	if got := aiChatTurnsOf(loaded, "乙.md"); len(got) != 1 || got[0].Text != "乙问" {
		t.Fatalf("乙's turns = %+v", got)
	}
	if got := aiChatTurnsOf(loaded, "没有.md"); got != nil {
		t.Fatalf("unknown note = %+v", got)
	}
}

func TestAIChatRefusesWithoutSelectionOrNote(t *testing.T) {
	a, _ := newUITest(t)
	// AI off: the pane says so instead of opening.
	a.toggleAIChat()
	if a.aiChatOpen.Peek() || !strings.Contains(a.status.Peek(), "AI") {
		t.Fatalf("status = %q, open = %v", a.status.Peek(), a.aiChatOpen.Peek())
	}
	// On, but no provider configured.
	a.updateAIPrefs(func(p *preferences) { p.AIEnabled = true; p.AIProviders = nil })
	a.toggleAIChat()
	if a.aiChatOpen.Peek() || !strings.Contains(a.status.Peek(), "服务商") {
		t.Fatalf("status = %q", a.status.Peek())
	}
	// A note switched under an open pane refuses the send.
	a.updateAIPrefs(func(p *preferences) {
		p.AIProviders = []aiProvider{{ID: "t", Name: "测试", BaseURL: "http://127.0.0.1:1/v1", Models: []aiModelInfo{{ID: "m"}}}}
		p.AICurrentProvider, p.AICurrentModel = "t", "m"
	})
	a.toggleAIChat()
	if !a.aiChatOpen.Peek() {
		t.Fatalf("the pane did not open: %q", a.status.Peek())
	}
	a.aiChatPath = "另一篇.md"
	a.aiChatDraft.Set("问")
	a.sendAIChat()
	if !strings.Contains(a.aiChatNote.Peek(), "切换") {
		t.Fatalf("note = %q", a.aiChatNote.Peek())
	}
}
