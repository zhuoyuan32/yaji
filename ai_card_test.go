package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// aiTestService is a streaming OpenAI compatible endpoint for the card tests.
type aiTestService struct {
	reply   string
	status  int
	body    string
	gotSys  string
	gotUsr  string
	gotNote string // the 【当前笔记：…】 system message the chat pane sends
	calls   int
}

func newAITestService(t *testing.T, svc *aiTestService) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		svc.calls++
		switch r.URL.Path {
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "test-model"}}})
		case "/v1/chat/completions":
			if svc.status != 0 && svc.status != 200 {
				w.WriteHeader(svc.status)
				w.Write([]byte(svc.body))
				return
			}
			var body struct {
				Messages []struct {
					Role    string `json:"role"`
					Content string `json:"content"`
				} `json:"messages"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			for _, message := range body.Messages {
				if message.Role == "system" {
					if strings.HasPrefix(message.Content, "【当前笔记：") {
						svc.gotNote = message.Content
					} else {
						svc.gotSys = message.Content
					}
				}
				if message.Role == "user" {
					svc.gotUsr = message.Content
				}
			}
			w.Header().Set("Content-Type", "text/event-stream")
			for _, r := range []rune(svc.reply) {
				chunk, _ := json.Marshal(map[string]any{
					"choices": []map[string]any{{"delta": map[string]string{"content": string(r)}}},
				})
				fmt.Fprintf(w, "data: %s\n\n", chunk)
			}
			fmt.Fprint(w, "data: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// prepareAI points the app at the test service and selects the text between
// anchor and caret of the only note.
func prepareAI(t *testing.T, reply string, anchor, caret int) (*notebookApp, *apiTestHarness, *aiTestService) {
	t.Helper()
	a, tt := newUITest(t)
	svc := &aiTestService{reply: reply}
	server := newAITestService(t, svc)
	provider := aiProvider{
		ID: "test", Name: "测试服务", BaseURL: server.URL + "/v1",
		Models: []aiModelInfo{{ID: "test-model"}}, NeedsKey: false,
	}
	a.updateAIPrefs(func(p *preferences) {
		p.AIEnabled = true
		p.AIProviders = []aiProvider{provider}
		p.AICurrentProvider = "test"
		p.AICurrentModel = "test-model"
	})
	n := a.current.Peek()
	if caret < 0 {
		caret = n.doc.Text().Len()
	}
	n.doc.SetSelection(anchor, caret)
	h := &apiTestHarness{tt: tt, n: n}
	a.aiPost = h.post
	// The chat pane writes history; tests must not touch the real file.
	previous := aiChatHistoryOverride
	aiChatHistoryOverride = filepath.Join(t.TempDir(), "history.json")
	t.Cleanup(func() { aiChatHistoryOverride = previous })
	return a, h, svc
}

// apiTestHarness keeps the pieces a card test needs together.
type apiTestHarness struct {
	tt   *ui.Tester
	n    *editorSession
	mu   sync.Mutex
	work []func()
}

// post stands in for the window's context: the request leaves work here and the
// test runs it, the way the UI thread would.
func (h *apiTestHarness) post(fn func()) {
	h.mu.Lock()
	h.work = append(h.work, fn)
	h.mu.Unlock()
}

// drain runs the queued work on this goroutine.
func (h *apiTestHarness) drain() int {
	h.mu.Lock()
	work := h.work
	h.work = nil
	h.mu.Unlock()
	for _, fn := range work {
		fn()
	}
	return len(work)
}

// waitCard drains the request's UI work until the card reports a final state.
func waitCard(t *testing.T, a *notebookApp, h *apiTestHarness) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		h.drain()
		h.tt.Frame()
		if a.aiOpen.Peek() && a.aiNote.Peek() != aiInFlightNote {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the request never finished; note = %q", a.aiNote.Peek())
}

func TestAICardStreamsAndReplacesSelection(t *testing.T) {
	a, h, svc := prepareAI(t, "改好的句子。", 0, -1)
	before := h.n.doc.Text().PlainText()
	a.aiRunAction("polish")
	waitCard(t, a, h)
	if server := a.aiNote.Peek(); strings.Contains(server, "失败") {
		t.Fatalf("note = %q", server)
	}
	if a.aiText.Peek() != "改好的句子。" {
		t.Fatalf("streamed text = %q", a.aiText.Peek())
	}
	if !strings.Contains(svc.gotSys, "文字编辑") {
		t.Fatalf("system prompt = %q", svc.gotSys)
	}
	if svc.gotUsr != before {
		t.Fatalf("user text = %q, want the selection only", svc.gotUsr)
	}
	if a.aiTitle.Peek() != "润色" {
		t.Fatalf("title = %q", a.aiTitle.Peek())
	}

	a.aiApply(true)
	after := h.n.doc.Text().PlainText()
	if after != "改好的句子。" {
		t.Fatalf("replace produced %q (before %q)", after, before)
	}
	if !h.n.dirty {
		t.Fatal("replace should mark the note dirty")
	}
	// The edit is a step of the editor's own undo stack.
	h.n.doc.Undo()
	if got := h.n.doc.Text().PlainText(); got != before {
		t.Fatalf("undo produced %q, want %q", got, before)
	}
	if a.aiOpen.Peek() {
		t.Fatal("the card should close after applying")
	}
}

func TestAICardInsertsWithoutReplacing(t *testing.T) {
	a, h, _ := prepareAI(t, "续上的一句。", 0, 2)
	before := h.n.doc.Text().PlainText()
	a.aiRunAction("expand")
	waitCard(t, a, h)
	a.aiApply(false)
	after := h.n.doc.Text().PlainText()
	// 插入 lands right after the selection, and the selection stays.
	head := []rune(before)[:2]
	want := string(head) + "续上的一句。" + string([]rune(before)[2:])
	if after != want {
		t.Fatalf("insert produced %q, want %q", after, want)
	}
}

func TestAICardCancelKeepsDocumentIntact(t *testing.T) {
	a, h, _ := prepareAI(t, "不该写进去的字。", 0, 3)
	before := h.n.doc.Text().PlainText()
	a.aiRunAction("summarize")
	if !a.aiOpen.Peek() {
		t.Fatal("card did not open")
	}
	a.aiClose()
	if a.aiOpen.Peek() {
		t.Fatal("card stayed open after close")
	}
	a.aiApply(true)
	if got := h.n.doc.Text().PlainText(); got != before {
		t.Fatalf("closing still wrote text: %q", got)
	}
}

func TestAICardGuards(t *testing.T) {
	a, tt := newUITest(t)
	n := a.current.Peek()
	// AI switched off: the action refuses with a plain sentence.
	a.aiRunAction("polish")
	if !strings.Contains(a.status.Peek(), "打开 AI") {
		t.Fatalf("status = %q", a.status.Peek())
	}
	// Switched on but nothing selected.
	a.updateAIPrefs(func(p *preferences) { p.AIEnabled = true })
	n.doc.SetSelection(2, 2)
	a.aiRunAction("polish")
	if !strings.Contains(a.status.Peek(), "选中") {
		t.Fatalf("status = %q", a.status.Peek())
	}
	// Selected, but no provider: the page's wording comes back.
	a.updateAIPrefs(func(p *preferences) { p.AIProviders = nil })
	n.doc.SetSelection(0, 3)
	a.aiRunAction("polish")
	if !strings.Contains(a.status.Peek(), "服务商") {
		t.Fatalf("status = %q", a.status.Peek())
	}
	if a.aiOpen.Peek() {
		t.Fatal("no card should open when nothing is configured")
	}
	_ = tt
}

func TestAICardReportsServiceErrors(t *testing.T) {
	a, h, _ := prepareAI(t, "", 0, 3)
	// Point the same provider at a service that answers 401.
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		w.Write([]byte(`{"error":{"message":"密钥无效"}}`))
	}))
	defer failing.Close()
	a.updateAIPrefs(func(p *preferences) {
		p.AIProviders[0].BaseURL = failing.URL + "/v1"
	})
	a.aiRunAction("translate")
	waitCard(t, a, h)
	if !strings.Contains(a.aiNote.Peek(), "密钥无效") {
		t.Fatalf("note = %q", a.aiNote.Peek())
	}
	// A failed request never touches the document.
	before := h.n.doc.Text().PlainText()
	a.aiApply(true)
	if got := h.n.doc.Text().PlainText(); got != before {
		t.Fatalf("failed request wrote text: %q", got)
	}
}

func TestAIMenuOffersFiveActions(t *testing.T) {
	a, _ := newUITest(t)
	a.updateAIPrefs(func(p *preferences) { p.AIEnabled = true })
	menu := a.nativeMenu()
	edit := findMenuItem(menu.Items(), "编辑")
	if edit == nil {
		t.Fatal("missing 编辑 menu")
	}
	ai := findMenuItem(edit.Submenu, "AI")
	if ai == nil {
		t.Fatal("找不到 编辑 ▸ AI")
	}
	want := map[string]string{"润色": "CmdOrCtrl+Alt+1", "总结": "CmdOrCtrl+Alt+2", "翻译": "CmdOrCtrl+Alt+3", "续写": "CmdOrCtrl+Alt+4", "逐句修订": "CmdOrCtrl+Alt+5"}
	if len(ai.Submenu) != len(want) {
		t.Fatalf("AI submenu has %d items", len(ai.Submenu))
	}
	for _, item := range ai.Submenu {
		accelerator, ok := want[item.Label]
		if !ok {
			t.Fatalf("unexpected AI item %q", item.Label)
		}
		if item.Accelerator != accelerator {
			t.Fatalf("%s accelerator = %q, want %q", item.Label, item.Accelerator, accelerator)
		}
		if item.Disabled || item.Click == nil {
			t.Fatalf("%s should be enabled with AI on", item.Label)
		}
	}
	// With AI off the whole submenu grays out.
	a.updateAIPrefs(func(p *preferences) { p.AIEnabled = false })
	ai = findMenuItem(findMenuItem(a.nativeMenu().Items(), "编辑").Submenu, "AI")
	for _, item := range ai.Submenu {
		if !item.Disabled {
			t.Fatalf("%s should be disabled with AI off", item.Label)
		}
	}
}
