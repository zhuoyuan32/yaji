package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// fakeAI is an OpenAI compatible service: /v1/models and a streaming
// /v1/chat/completions, plus the error shapes the client has to recognise.
type fakeAI struct {
	models   []string
	chunks   []string
	status   int
	body     string
	lastAuth string
	requests int
}

func newFakeAI(t *testing.T, f *fakeAI) (*fakeAI, *httptest.Server) {
	t.Helper()
	if f.models == nil {
		f.models = []string{"b-model", "a-model"}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests++
		f.lastAuth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/v1/models":
			if f.status != 0 && f.status != 200 {
				w.WriteHeader(f.status)
				w.Write([]byte(f.body))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			entries := make([]map[string]string, 0, len(f.models))
			for _, id := range f.models {
				entries = append(entries, map[string]string{"id": id})
			}
			json.NewEncoder(w).Encode(map[string]any{"data": entries})
		case "/v1/chat/completions":
			if f.status != 0 && f.status != 200 {
				w.WriteHeader(f.status)
				w.Write([]byte(f.body))
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			for _, chunk := range f.chunks {
				fmt.Fprintf(w, "data: %s\n\n", chunk)
				if flusher != nil {
					flusher.Flush()
				}
			}
			fmt.Fprint(w, "data: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return f, server
}

func TestAIEndpointURL(t *testing.T) {
	cases := []struct {
		base, path, want string
	}{
		{"https://api.openai.com/v1", "chat/completions", "https://api.openai.com/v1/chat/completions"},
		{"https://api.openai.com", "models", "https://api.openai.com/v1/models"},
		{"https://api.openai.com/", "models", "https://api.openai.com/v1/models"},
		{"http://localhost:11434/v1/", "chat/completions", "http://localhost:11434/v1/chat/completions"},
		{"https://open.bigmodel.cn/api/paas/v4", "models", "https://open.bigmodel.cn/api/paas/v4/models"},
	}
	for _, c := range cases {
		got, err := aiEndpointURL(c.base, c.path)
		if err != nil || got.String() != c.want {
			t.Fatalf("aiEndpointURL(%q, %q) = %v, %v; want %s", c.base, c.path, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "api.openai.com/v1", "ftp://host/v1", "https:///v1"} {
		if _, err := aiEndpointURL(bad, "models"); err == nil {
			t.Fatalf("%q should be rejected", bad)
		}
	}
}

func TestAIChatStreamCollectsDeltas(t *testing.T) {
	fake, server := newFakeAI(t, &fakeAI{chunks: []string{
		`{"choices":[{"delta":{"content":"你"}}]}`,
		`{"choices":[{"delta":{"content":"好"}}]}`,
		`{"choices":[{"delta":{}}]}`,
	}})
	var reply strings.Builder
	err := aiChatStream(context.Background(), server.URL+"/v1", "sk-test", "a-model", "系统", "ping", 0.2, func(d string) {
		reply.WriteString(d)
	})
	if err != nil {
		t.Fatalf("aiChatStream: %v", err)
	}
	if reply.String() != "你好" {
		t.Fatalf("reply = %q, want 你好", reply.String())
	}
	if fake.lastAuth != "Bearer sk-test" {
		t.Fatalf("authorization = %q", fake.lastAuth)
	}
}

func TestAIChatStreamReportsServiceErrors(t *testing.T) {
	_, server := newFakeAI(t, &fakeAI{status: 401, body: `{"error":{"message":"密钥不对"}}`})
	err := aiChatStream(context.Background(), server.URL+"/v1", "bad", "a-model", "sys", "ping", 0.2, func(string) {})
	if err == nil || err.Error() != "密钥不对" {
		t.Fatalf("err = %v, want the service message", err)
	}
	// A 200 with an error object inside is an error too.
	_, second := newFakeAI(t, &fakeAI{chunks: []string{`{"error":{"message":"额度不足"}}`}})
	err = aiChatStream(context.Background(), second.URL+"/v1", "k", "a-model", "sys", "ping", 0.2, func(string) {})
	if err == nil || err.Error() != "额度不足" {
		t.Fatalf("err = %v, want 额度不足", err)
	}
	// No model chosen never reaches the network.
	if err := aiChatStream(context.Background(), server.URL+"/v1", "k", " ", "sys", "ping", 0.2, func(string) {}); err == nil {
		t.Fatal("an empty model should be refused")
	}
}

func TestAIListModels(t *testing.T) {
	fake, server := newFakeAI(t, &fakeAI{models: []string{"m-2", "m-1", "m-3"}})
	models, err := aiListModels(context.Background(), server.URL+"/v1", "sk-test")
	if err != nil {
		t.Fatalf("aiListModels: %v", err)
	}
	if strings.Join(models, ",") != "m-1,m-2,m-3" {
		t.Fatalf("models = %v, want sorted", models)
	}
	if fake.lastAuth != "Bearer sk-test" {
		t.Fatalf("authorization = %q", fake.lastAuth)
	}

	_, missing := newFakeAI(t, &fakeAI{status: 404, body: "nope"})
	if _, err := aiListModels(context.Background(), missing.URL+"/v1", "k"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("err = %v, want a 404 message", err)
	}
	_, unauthorized := newFakeAI(t, &fakeAI{status: 401, body: "no"})
	if _, err := aiListModels(context.Background(), unauthorized.URL+"/v1", "k"); err == nil || !strings.Contains(err.Error(), "密钥") {
		t.Fatalf("err = %v, want a key message", err)
	}
}

func TestAIProvidersAndSelection(t *testing.T) {
	preset, ok := aiPresetByID("ollama")
	if !ok || preset.NeedsKey || preset.SuggestedModel != "llama3.2" {
		t.Fatalf("ollama preset = %+v", preset)
	}
	ollama := providerFromPreset(preset)
	if ollama.BaseURL != "http://localhost:11434/v1" || len(ollama.Models) != 1 {
		t.Fatalf("provider = %+v", ollama)
	}

	list := []aiProvider{}
	var added aiProvider
	list, added = aiAddProvider(list, ollama)
	if len(list) != 1 || added.ID != "ollama" {
		t.Fatalf("list = %+v", list)
	}
	// Adding the same address again returns the existing provider.
	again := providerFromPreset(preset)
	again.ID = "other"
	list, existing := aiAddProvider(list, again)
	if len(list) != 1 || existing.ID != "ollama" {
		t.Fatalf("duplicate add = %+v, existing %+v", list, existing)
	}

	provider, ok := aiActiveProvider(list, "missing")
	if !ok || provider.ID != "ollama" {
		t.Fatalf("active provider = %+v", provider)
	}
	model, ok := aiActiveModel(provider, "nope")
	if !ok || model.ID != "llama3.2" {
		t.Fatalf("active model = %+v", model)
	}
	if aiTitle(list, "ollama", "llama3.2") != "Ollama（本地） · llama3.2" {
		t.Fatalf("title = %q", aiTitle(list, "ollama", "llama3.2"))
	}

	list = aiWithModels(list, "ollama", []aiModelInfo{{ID: "qwen2.5"}, {ID: "llama3.2"}})
	if got, _ := aiFindProvider(list, "ollama"); len(got.Models) != 2 {
		t.Fatalf("models = %+v", got.Models)
	}

	remaining, current, modelID := aiRemoveProvider(list, "ollama", "ollama", "qwen2.5")
	if len(remaining) != 0 || current != "" || modelID != "" {
		t.Fatalf("remove = %+v %q %q", remaining, current, modelID)
	}
}

func TestAIModelChoices(t *testing.T) {
	deepseek := providerFromPreset(aiPreset{ID: "deepseek", Label: "DeepSeek", BaseURL: "https://api.deepseek.com/v1", SuggestedModel: "deepseek-chat", NeedsKey: true})
	ollama := providerFromPreset(aiPreset{ID: "ollama", Label: "Ollama（本地）", BaseURL: "http://localhost:11434/v1", SuggestedModel: "llama3.2"})
	p := preferences{AIProviders: []aiProvider{deepseek, ollama}, AICurrentProvider: "ollama", AICurrentModel: "llama3.2"}
	options, values := aiModelChoices(p)
	if len(options) != 2 || options[0] != "DeepSeek · deepseek-chat" || options[1] != "Ollama（本地） · llama3.2" {
		t.Fatalf("options = %v", options)
	}
	if values["Ollama（本地） · llama3.2"] != "ollama\x00llama3.2" {
		t.Fatalf("value = %q", values["Ollama（本地） · llama3.2"])
	}
	if label := aiChoiceLabel(p); label != "Ollama（本地） · llama3.2" {
		t.Fatalf("label = %q", label)
	}
	empty := preferences{}
	if options, _ := aiModelChoices(empty); len(options) != 1 || options[0] != "尚未配置服务商" {
		t.Fatalf("empty options = %v", options)
	}
}

func TestAIActionPromptsExist(t *testing.T) {
	actions := []string{"polish", "summarize", "translate", "expand", "proofread", "tighten", "casual", "outline", "revise"}
	for _, action := range actions {
		text, ok := aiActionInstructions(action)
		if !ok || !strings.Contains(text, "直接输出") && action != "revise" {
			t.Fatalf("%s: %q %v", action, text, ok)
		}
	}
	if _, ok := aiActionInstructions("unknown"); ok {
		t.Fatal("unknown action should have no prompt")
	}
	if aiTemperature("polish") != 0.2 || aiTemperature("summarize") != 0.5 {
		t.Fatal("temperature per action is wrong")
	}
}

func TestAISettingsRoundTrip(t *testing.T) {
	path := t.TempDir() + "/preferences.json"
	p := defaultPreferences()
	if len(p.AIProviders) != 1 || p.AIProviders[0].ID != "deepseek" || p.AICurrentModel != "deepseek-chat" {
		t.Fatalf("defaults = %+v", p.AIProviders)
	}
	p.AIEnabled = true
	p.AIGhost = true
	p.AIImageModel = "gpt-image-1"
	p.AIProviders, p.AICurrentProvider, p.AICurrentModel = aiRemoveProvider(p.AIProviders, "deepseek", "deepseek", "")
	ollama := providerFromPreset(aiPreset{ID: "ollama", Label: "Ollama（本地）", BaseURL: "http://localhost:11434/v1", SuggestedModel: "llama3.2"})
	p.AIProviders = append(p.AIProviders, ollama)
	p.AICurrentProvider, p.AICurrentModel = "ollama", "llama3.2"
	if err := savePreferences(path, p); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !samePreferences(got, p) {
		t.Fatalf("round trip differs: %+v vs %+v", got, p)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sk-") {
		t.Fatalf("settings file must not carry keys: %s", raw)
	}
	if !strings.Contains(string(raw), "localhost:11434") {
		t.Fatalf("provider address missing from settings: %s", raw)
	}
}
