package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// AI settings and requests, following the original's AISettings and AIClient:
// a provider is the first-class thing, each holds a list of models, one of them
// is the current chat model, and the key for a provider lives in the login
// keychain under service com.zhuozhirong.yaji.ai, account api-key.<provider id>
// — the same place the original writes it, so one saved key serves both apps.

const (
	aiKeychainService = "com.zhuozhirong.yaji.ai"
	aiKeyAccountTitle = "api-key."
	aiDefaultBaseURL  = "https://api.openai.com/v1"
	aiDefaultModel    = "gpt-4o-mini"
)

// aiModelInfo is one model a provider offers. The id is what the service knows;
// name is what the list shows.
type aiModelInfo struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

func (m aiModelInfo) display() string {
	if m.Name != "" {
		return m.Name
	}
	return m.ID
}

// aiProvider is one service: an address, its models, and whether it needs a key.
type aiProvider struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	BaseURL  string        `json:"baseURL"`
	Models   []aiModelInfo `json:"models"`
	Builtin  bool          `json:"builtin,omitempty"`
	NeedsKey bool          `json:"needsKey"`
}

func (p aiProvider) keyAccount() string { return aiKeyAccountTitle + p.ID }

// aiPreset is one of the original's six built-in templates.
type aiPreset struct {
	ID             string
	Label          string
	BaseURL        string
	SuggestedModel string
	NeedsKey       bool
}

var aiPresets = []aiPreset{
	{ID: "openai", Label: "OpenAI", BaseURL: "https://api.openai.com/v1", SuggestedModel: aiDefaultModel, NeedsKey: true},
	{ID: "deepseek", Label: "DeepSeek", BaseURL: "https://api.deepseek.com/v1", SuggestedModel: "deepseek-chat", NeedsKey: true},
	{ID: "ollama", Label: "Ollama（本地）", BaseURL: "http://localhost:11434/v1", SuggestedModel: "llama3.2", NeedsKey: false},
	{ID: "moonshot", Label: "Moonshot", BaseURL: "https://api.moonshot.cn/v1", SuggestedModel: "moonshot-v1-8k", NeedsKey: true},
	{ID: "zhipu", Label: "智谱 GLM", BaseURL: "https://open.bigmodel.cn/api/paas/v4", SuggestedModel: "glm-4-flash", NeedsKey: true},
	{ID: "custom", Label: "Custom", BaseURL: "", SuggestedModel: "", NeedsKey: true},
}

func aiPresetByID(id string) (aiPreset, bool) {
	for _, p := range aiPresets {
		if p.ID == id {
			return p, true
		}
	}
	return aiPreset{}, false
}

// providerFromPreset builds a usable provider, as Provider.profile() does.
func providerFromPreset(p aiPreset) aiProvider {
	provider := aiProvider{ID: p.ID, Name: p.Label, BaseURL: p.BaseURL, Builtin: true, NeedsKey: p.NeedsKey}
	if p.SuggestedModel != "" {
		provider.Models = []aiModelInfo{{ID: p.SuggestedModel}}
	}
	return provider
}

// aiActiveProvider returns the provider the requests use: the selected one, or
// the first one when the selection is empty or stale.
func aiActiveProvider(list []aiProvider, current string) (aiProvider, bool) {
	if len(list) == 0 {
		return aiProvider{}, false
	}
	for _, p := range list {
		if p.ID == current {
			return p, true
		}
	}
	return list[0], true
}

// aiActiveModel returns the model the requests use, falling back to the
// provider's first model.
func aiActiveModel(p aiProvider, current string) (aiModelInfo, bool) {
	if len(p.Models) == 0 {
		return aiModelInfo{}, false
	}
	for _, m := range p.Models {
		if m.ID == current {
			return m, true
		}
	}
	return p.Models[0], true
}

// aiEndpointURL joins a base address with a path, appending /v1 when the base
// carries no path of its own — the original's endpointURL.
func aiEndpointURL(base, path string) (*url.URL, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(base), "/")
	if trimmed == "" {
		return nil, errors.New("先填写服务地址")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("服务地址无效，需要 http:// 或 https:// 开头")
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/v1"
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" {
			continue
		}
		u.Path = strings.TrimSuffix(u.Path, "/") + "/" + part
	}
	return u, nil
}

func aiChatURL(base string) (*url.URL, error)   { return aiEndpointURL(base, "chat/completions") }
func aiModelsURL(base string) (*url.URL, error) { return aiEndpointURL(base, "models") }

// aiActionInstructions are the original's prompts, verbatim: each asks only for
// the requested change, keeps the input's language and Markdown.
func aiActionInstructions(action string) (string, bool) {
	switch action {
	case "polish":
		return `你是文字编辑。把用户给出的文字改得更通顺、更准确：
- 只修语病、错别字、标点、冗余，不增加新信息，不改原意与语气
- 保持原文语言（中文就还是中文，英文就还是英文）
- 保持原有的 Markdown 语法（标题、列表、链接、代码块、公式）不变
- 直接输出改好的正文，不要任何解释、不要用代码块包裹`, true
	case "summarize":
		return `你是笔记助手。为用户给出的文字写一份摘要：
- 3 到 5 条要点，每条一行，用半角连字符加空格开头
- 只总结原文有的内容，绝不编造
- 使用原文的语言
- 直接输出要点，不要前言、不要解释`, true
	case "translate":
		return `你是译者。把用户给出的文字翻译成另一种语言：
- 中文译成自然地道的英文，英文译成自然地道的中文，其它语言译成中文
- 保留 Markdown 语法与专有名词，不添加解释
- 直接输出译文`, true
	case "expand":
		return `你是协作者。顺着用户给出的文字再往下写一到两句：
- 语气、人称、详略与上文一致
- 不重复上文，不写总结句，不加标题
- 使用原文的语言，直接输出续写的文字`, true
	case "proofread":
		return `你是校对。只找出错别字、标点误用、语法错误、前后不一致的说法，
逐条改掉；不要改写风格，不要润色措辞，不要删减内容。
- 保持原文语言与 Markdown 语法
- 直接输出改好的正文，不要解释改了什么`, true
	case "tighten":
		return `你是编辑。把用户给出的文字压紧：
- 删掉重复、空话、可有可无的修饰，保留全部事实与判断
- 句子更短，别改原意，别加新内容
- 保持原文语言与 Markdown 语法，直接输出改好的正文`, true
	case "casual":
		return `你是把书面稿改成口语的人。用户给出的文字改成日常说话的样子：
- 用短句、常见词，去掉公文腔与套话
- 保留原意与事实，不要添加语气词堆砌
- 保持原文语言，直接输出改好的正文`, true
	case "outline":
		return `你是整理结构的人。把用户给出的文字整理成一份大纲：
- 用 Markdown 的多级列表，一层到两层，每条不超过一行
- 只提炼原文已有的内容，不编造、不补充
- 直接输出大纲，不要前言`, true
	case "revise":
		return `你是编辑，逐句修订用户给出的文字。只输出一个 JSON 数组，不要任何其它文字：
[{"before":"原句","after":"改后","why":"为什么改，不超过二十个字"}]
规则：
- 只列真的需要改的句子；不需要改的不要列
- before 必须是原文里一字不差的连续片段（能用来定位）
- after 保持原意与语言，保留 Markdown 语法
- why 说清理由：语病、啰嗦、指代不清、语气不一致……
- 数组最多八条；一句都不需要改就输出 []`, true
	}
	return "", false
}

func aiTemperature(action string) float64 {
	if action == "polish" {
		return 0.2
	}
	return 0.5
}

// aiHTTPError turns a status the service answered into the original's wording.
func aiHTTPError(status int) string {
	switch status {
	case 401, 403:
		return "服务拒绝了这把密钥（" + itoa(status) + "）"
	case 404:
		return "地址或模型不存在（404）"
	case 429:
		return "请求太频繁，稍后再试（429）"
	}
	return "服务返回 HTTP " + itoa(status)
}

func aiRequest(ctx context.Context, method string, target *url.URL, key string, body []byte) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "text/event-stream, application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := &http.Client{Timeout: 60 * time.Second}
	return client.Do(req)
}

// aiChatStream sends one chat completion and reports each delta as it arrives.
// It follows the original's SSE reading: lines starting with "data:", a JSON
// object per line, `[DONE]` to end, and error objects that arrive with 200.
// aiMessage is one turn of a chat request.
type aiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// aiChatStream sends one chat completion built from a system and a user
// message, as the editor's actions do.
func aiChatStream(ctx context.Context, base, key, model, system, user string, temperature float64, onDelta func(string)) error {
	return aiChatMessages(ctx, base, key, model, []aiMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}, temperature, onDelta)
}

// aiChatMessages sends a whole conversation, as the chat pane does.
func aiChatMessages(ctx context.Context, base, key, model string, messages []aiMessage, temperature float64, onDelta func(string)) error {
	if strings.TrimSpace(model) == "" {
		return errors.New("先选择对话模型")
	}
	target, err := aiChatURL(base)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"model":       model,
		"stream":      true,
		"temperature": temperature,
		"messages":    messages,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	resp, err := aiRequest(ctx, http.MethodPost, target, key, body)
	if err != nil {
		return fmt.Errorf("连接失败：%v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
		if message := aiErrorMessage(raw); message != "" {
			return errors.New(message)
		}
		return errors.New(aiHTTPError(resp.StatusCode))
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			return nil
		}
		var chunk struct {
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return errors.New(chunk.Error.Message)
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.Content != "" {
				onDelta(choice.Delta.Content)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("读取回复失败：%v", err)
	}
	return nil
}

func aiErrorMessage(raw []byte) string {
	var parsed struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &parsed); err == nil && parsed.Error.Message != "" {
		return parsed.Error.Message
	}
	return ""
}

// aiListModels asks the service for its models, as the original's
// fetchModels(baseURL:keyAccount:) does.
func aiListModels(ctx context.Context, base, key string) ([]string, error) {
	target, err := aiModelsURL(base)
	if err != nil {
		return nil, err
	}
	resp, err := aiRequest(ctx, http.MethodGet, target, key, nil)
	if err != nil {
		return nil, fmt.Errorf("连接失败：%v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		if message := aiErrorMessage(raw); message != "" {
			return nil, errors.New(message)
		}
		if resp.StatusCode == 404 {
			return nil, errors.New("这家服务不提供模型列表（404）")
		}
		return nil, errors.New(aiHTTPError(resp.StatusCode))
	}
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, errors.New("这家服务不提供模型列表")
	}
	ids := make([]string, 0, len(parsed.Data))
	for _, entry := range parsed.Data {
		if strings.TrimSpace(entry.ID) != "" {
			ids = append(ids, entry.ID)
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("服务没有返回任何模型")
	}
	sort.Strings(ids)
	return ids, nil
}

// aiAddProvider appends a provider, returning the existing one when the name or
// address is already there (as addProvider does).
func aiAddProvider(list []aiProvider, provider aiProvider) ([]aiProvider, aiProvider) {
	url := strings.TrimSpace(provider.BaseURL)
	name := strings.TrimSpace(provider.Name)
	for _, existing := range list {
		if (url != "" && existing.BaseURL == url) || (name != "" && existing.Name == name) {
			return list, existing
		}
	}
	if name == "" {
		name = "Provider"
	}
	provider.Name = name
	provider.BaseURL = url
	return append(list, provider), provider
}

// aiRemoveProvider drops one provider and reports the selection to fall back to.
func aiRemoveProvider(list []aiProvider, id, currentID, currentModel string) ([]aiProvider, string, string) {
	out := make([]aiProvider, 0, len(list))
	for _, p := range list {
		if p.ID != id {
			out = append(out, p)
		}
	}
	if id != currentID {
		return out, currentID, currentModel
	}
	if len(out) == 0 {
		return out, "", ""
	}
	first := out[0]
	model := ""
	if len(first.Models) > 0 {
		model = first.Models[0].ID
	}
	return out, first.ID, model
}

// aiWithModels replaces a provider's model list, keeping the selection valid.
func aiWithModels(list []aiProvider, id string, models []aiModelInfo) []aiProvider {
	out := make([]aiProvider, len(list))
	copy(out, list)
	for i := range out {
		if out[i].ID == id {
			out[i].Models = models
		}
	}
	return out
}

func aiFindProvider(list []aiProvider, id string) (aiProvider, bool) {
	for _, p := range list {
		if p.ID == id {
			return p, true
		}
	}
	return aiProvider{}, false
}

// aiTitle is what the panel's capsule shows: "DeepSeek · deepseek-chat".
func aiTitle(list []aiProvider, providerID, modelID string) string {
	provider, ok := aiActiveProvider(list, providerID)
	if !ok {
		return "未配置服务商"
	}
	model, hasModel := aiActiveModel(provider, modelID)
	if !hasModel {
		return provider.Name
	}
	return provider.Name + " · " + model.display()
}
