package main

import (
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The AI page follows the original's AIPrefsViewController: the two switches
// and the image model first, then the providers (each with its models, its key
// state and its buttons), then which model answers, then a real connection test.

// aiKeyPresence remembers, per provider, whether a key is on file. Reading the
// keychain costs a process launch, so it happens when the window opens, after a
// key is saved and after a fetch, never per frame.
func (a *notebookApp) refreshAIKeys() {
	known := map[string]bool{}
	for _, provider := range a.workspace.prefs.Peek().AIProviders {
		if !provider.NeedsKey {
			continue
		}
		if _, err := keychainPassword(aiKeychainService, provider.keyAccount()); err == nil {
			known[provider.ID] = true
		}
	}
	a.aiKeys = known
}

// aiKeyState is the badge a provider carries: whether a key is needed and
// whether one is on file.
func (a *notebookApp) aiKeyState(provider aiProvider) string {
	if !provider.NeedsKey {
		return tr("无需密钥")
	}
	if a.aiKeys[provider.ID] {
		return tr("已保存密钥")
	}
	return tr("未保存密钥")
}

// aiStatusOf is what the AI page shows before anything is typed: the active
// pair, or that nothing is chosen.
func aiStatusOf(p preferences) string {
	if len(p.AIProviders) == 0 {
		return tr("尚未添加服务商")
	}
	return aiTitle(p.AIProviders, p.AICurrentProvider, p.AICurrentModel)
}

// updateAIPrefs saves a change to the AI settings and republishes them.
func (a *notebookApp) updateAIPrefs(fn func(p *preferences)) {
	w := a.workspace
	p := w.prefs.Peek()
	fn(&p)
	if err := savePreferences(w.prefsPath, p); err != nil {
		a.report(err)
		return
	}
	w.prefs.Set(p)
}

// aiSelected returns the provider and model the requests would use.
func (a *notebookApp) aiSelected() (aiProvider, aiModelInfo, bool) {
	p := a.workspace.prefs.Peek()
	provider, ok := aiActiveProvider(p.AIProviders, p.AICurrentProvider)
	if !ok {
		return aiProvider{}, aiModelInfo{}, false
	}
	model, hasModel := aiActiveModel(provider, p.AICurrentModel)
	return provider, model, hasModel
}

// aiSelectProvider makes a provider (and its first model) the current pair.
func (a *notebookApp) aiSelectProvider(id string) {
	a.updateAIPrefs(func(p *preferences) {
		provider, ok := aiFindProvider(p.AIProviders, id)
		if !ok {
			return
		}
		p.AICurrentProvider = provider.ID
		if _, hasModel := aiActiveModel(provider, p.AICurrentModel); !hasModel {
			p.AICurrentModel = ""
		}
		if len(provider.Models) > 0 && p.AICurrentModel == "" {
			p.AICurrentModel = provider.Models[0].ID
		}
	})
}

// aiAddPreset adds one of the six templates, or selects it when it is there.
func (a *notebookApp) aiAddPreset(id string) {
	preset, ok := aiPresetByID(id)
	if !ok {
		return
	}
	a.updateAIPrefs(func(p *preferences) {
		list, provider := aiAddProvider(p.AIProviders, providerFromPreset(preset))
		p.AIProviders = list
		p.AICurrentProvider = provider.ID
		if len(provider.Models) > 0 {
			p.AICurrentModel = provider.Models[0].ID
		}
	})
	a.workspace.aiStatus.Set(trf("已添加 %s", preset.Label))
}

// aiRemoveActive drops the selected provider, as the original's delete does.
func (a *notebookApp) aiRemoveActive() {
	a.updateAIPrefs(func(p *preferences) {
		if p.AICurrentProvider == "" {
			return
		}
		list, current, model := aiRemoveProvider(p.AIProviders, p.AICurrentProvider, p.AICurrentProvider, p.AICurrentModel)
		p.AIProviders, p.AICurrentProvider, p.AICurrentModel = list, current, model
	})
	a.workspace.aiStatus.Set("已删除服务商")
}

// aiSetModel records the "Provider · model" choice the popup offers.
func (a *notebookApp) aiSetModel(choice string) {
	providerID, modelID, ok := strings.Cut(choice, "\x00")
	if !ok {
		return
	}
	a.updateAIPrefs(func(p *preferences) {
		p.AICurrentProvider = providerID
		p.AICurrentModel = modelID
	})
}

// aiModelChoices lists every provider/model pair for the chat model popup. The
// value carries both ids, separated by a NUL, so one string signal is enough.
func aiModelChoices(p preferences) ([]string, map[string]string) {
	options := make([]string, 0, len(p.AIProviders))
	values := map[string]string{}
	for _, provider := range p.AIProviders {
		for _, model := range provider.Models {
			label := provider.Name + " · " + model.display()
			options = append(options, label)
			values[label] = provider.ID + "\x00" + model.ID
		}
	}
	if len(options) == 0 {
		options = append(options, "尚未配置服务商")
	}
	return options, values
}

// aiChoiceLabel is the label the popup should show for the saved pair.
func aiChoiceLabel(p preferences) string {
	provider, ok := aiActiveProvider(p.AIProviders, p.AICurrentProvider)
	if !ok {
		return "尚未配置服务商"
	}
	model, hasModel := aiActiveModel(provider, p.AICurrentModel)
	if !hasModel {
		return "尚未配置服务商"
	}
	return provider.Name + " · " + model.display()
}

// aiSaveKey writes the typed key to the login keychain, never to the settings
// file, and clears the field.
func (a *notebookApp) aiSaveKey() {
	w := a.workspace
	provider, _, ok := a.aiSelected()
	if !ok {
		w.aiStatus.Set("先选一家服务商")
		return
	}
	key := strings.TrimSpace(w.aiKeyDraft.Peek())
	if key == "" {
		w.aiStatus.Set("先填写密钥")
		return
	}
	if err := setKeychainPassword(aiKeychainService, provider.keyAccount(), key); err != nil {
		w.aiStatus.Set(err.Error())
		return
	}
	w.aiKeyDraft.Set("")
	if a.aiKeys == nil {
		a.aiKeys = map[string]bool{}
	}
	a.aiKeys[provider.ID] = true
	w.aiStatus.Set(trf("已保存 %s 的密钥（只在钥匙串）", provider.Name))
}

// aiFetchModels asks the service for its model list and stores it.
func (a *notebookApp) aiFetchModels() {
	w := a.workspace
	provider, _, ok := a.aiSelected()
	if !ok {
		w.aiStatus.Set("先选一家服务商")
		return
	}
	if strings.TrimSpace(provider.BaseURL) == "" {
		w.aiStatus.Set("先填写服务地址")
		return
	}
	w.aiStatus.Set("正在取模型…")
	ctx, account, base := a.ctx, provider.keyAccount(), provider.BaseURL
	needsKey, id := provider.NeedsKey, provider.ID
	go func() {
		key := ""
		if needsKey {
			stored, err := keychainPassword(aiKeychainService, account)
			if err == nil {
				key = stored
			}
		}
		list, err := aiListModels(context.Background(), base, key)
		var models []aiModelInfo
		message := ""
		if err != nil {
			message = err.Error()
		} else {
			for _, modelID := range list {
				models = append(models, aiModelInfo{ID: modelID})
			}
			message = trf("取到 %d 个模型", len(models))
		}
		post := func() {
			if len(models) > 0 {
				a.updateAIPrefs(func(p *preferences) {
					p.AIProviders = aiWithModels(p.AIProviders, id, models)
					if current, ok := aiFindProvider(p.AIProviders, id); ok {
						if _, hasModel := aiActiveModel(current, p.AICurrentModel); !hasModel {
							p.AICurrentModel = models[0].ID
						}
					}
				})
			}
			w.aiStatus.Set(message)
		}
		if ctx != nil {
			ctx.Post(post)
			return
		}
		post()
	}()
}

// aiTest sends one very short message, as the original's testConnection does.
func (a *notebookApp) aiTest() {
	w := a.workspace
	provider, model, ok := a.aiSelected()
	if !ok {
		w.aiStatus.Set("先选一家服务商")
		return
	}
	if strings.TrimSpace(provider.BaseURL) == "" {
		w.aiStatus.Set("先填写服务地址")
		return
	}
	if strings.TrimSpace(model.ID) == "" {
		w.aiStatus.Set("先选择对话模型")
		return
	}
	w.aiStatus.Set("正在测试…")
	ctx, base, account, needsKey := a.ctx, provider.BaseURL, provider.keyAccount(), provider.NeedsKey
	modelID := model.ID
	instructions, _ := aiActionInstructions("polish")
	go func() {
		key := ""
		if needsKey {
			if stored, err := keychainPassword(aiKeychainService, account); err == nil {
				key = stored
			}
		}
		if needsKey && key == "" {
			message := "先保存这把密钥（只在钥匙串）"
			if ctx != nil {
				ctx.Post(func() { w.aiStatus.Set(message) })
				return
			}
			w.aiStatus.Set(message)
			return
		}
		var reply strings.Builder
		err := aiChatStream(context.Background(), base, key, modelID, instructions, "ping", 0.2, func(delta string) {
			reply.WriteString(delta)
		})
		message := trf("已连接，回了一句 %d 个字", len([]rune(reply.String())))
		if reply.Len() == 0 {
			message = "已连接，但回复是空的"
		}
		if err != nil {
			message = err.Error()
		}
		if ctx != nil {
			ctx.Post(func() { w.aiStatus.Set(message) })
			return
		}
		w.aiStatus.Set(message)
	}()
}

// aiProviderRow draws one provider: its badge and address on the left (the
// whole area selects it), then its key state and the original's two buttons.
func (a *notebookApp) aiProviderRow(provider aiProvider) ui.Element {
	w := a.workspace
	active := func() bool { return w.prefs.Peek().AICurrentProvider == provider.ID }
	badge := provider.Name
	if runes := []rune(badge); len(runes) > 0 {
		badge = string(runes[0])
	}
	label := provider.Name
	if active() {
		label += " · " + tr("当前")
	}
	return ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.ButtonBase().Label(provider.Name).OnClick(func() { a.aiSelectProvider(provider.ID) }).Style(
			quietButton, s.Grow(1), s.MinWidth(0), s.Padding(6, 8), s.Height(40),
			s.When(func() bool { return active() }, s.Background(settingsFillColor)),
		).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Text(badge).Style(s.Width(24), s.Height(24), s.Radius(12), s.Background(settingsFillColor),
					s.TextColor(settingsTitleInk), s.FontSize(12), s.FontWeight(s.Semibold), s.NoShrink(true))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(settingsTitleInk))
					ui.Text(provider.BaseURL).Style(s.FontSize(11), s.TextColor(settingsNoteColor), s.MaxLines(1))
				})
			})
		})
		ui.Text(a.aiKeyState(provider)).Style(s.FontSize(11), s.TextColor(settingsNoteColor), s.NoShrink(true))
		settingsPill(tr("取模型"), a.aiFetchModels)
		settingsPill(tr("删除"), func() {
			a.aiSelectProvider(provider.ID)
			a.aiRemoveActive()
		})
	})
}

func (a *notebookApp) settingsAIPage() {
	w := a.workspace
	settingsRow(tr("启用 AI 动作"), tr("选中一段文字，就能润色、总结、翻译或续写"), func() {
		settingsSwitch(tr("启用 AI 动作"), w.aiEnabled)
	})
	settingsDivider()
	settingsRow(tr("边写边续"), tr("停顿片刻后，光标后浮出一句灰字，按 Tab 接受。只发送光标前的一段文字"), func() {
		settingsSwitch(tr("边写边续"), w.aiGhost)
	})
	settingsDivider()
	settingsRow(tr("图片模型"), tr("用于 AI 插图；这家服务不支持就留空"), func() {
		ui.TextInput(w.aiImageModel).Placeholder("dall-e-3").Label(tr("图片模型")).Style(
			s.Width(220), s.Radius(8), s.Padding(5, 10), s.BorderWidth(1), s.BorderColor(settingsRuleColor), s.Background(white), s.FontSize(13))
	})
	settingsDivider()
	settingsRow(tr("服务商与模型"), tr("一家服务商可以挂多个模型；密钥只进系统钥匙串"), func() {
		choice := ui.NewSignal(tr("选择预设…"))
		labels := []string{tr("选择预设…")}
		presets := aiPresets
		ids := map[string]string{}
		for _, preset := range presets {
			// A preset's own name is a product name; only "custom" is ours.
			name := preset.Label
			if preset.ID == "custom" {
				name = tr("自定义…")
			}
			labels = append(labels, name)
			ids[name] = preset.ID
		}
		settingsSelect(tr("添加提供商"), choice, labels...)
		ui.Effect(func() {
			label := choice.Get()
			if label == "" || label == tr("选择预设…") {
				return
			}
			if id, ok := ids[label]; ok {
				choice.Set(tr("选择预设…"))
				a.aiAddPreset(id)
			}
		})
	})
	ui.Dynamic(func() {
		providers := w.prefs.Get().AIProviders
		if len(providers) == 0 {
			settingsNoteRow(tr("还没有服务商：用上面的「添加提供商」挑一家。"))
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(2, 0)).Children(func() {
			for _, provider := range providers {
				a.aiProviderRow(provider)
			}
		})
	})
	settingsDivider()
	settingsRow(tr("密钥"), tr("只写入 macOS 钥匙串，之后不回显；留空表示沿用已保存的"), func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(w.aiKeyDraft).Placeholder("sk-…").Label(tr("密钥")).Style(
				s.Width(200), s.Height(28), s.Radius(8), s.Padding(4, 10), s.FontSize(13),
				s.BorderWidth(1), s.BorderColor(settingsRuleColor), s.Background(white))
			settingsPill(tr("保存密钥"), a.aiSaveKey)
		})
	})
	settingsDivider()
	settingsRow(tr("对话模型"), tr("用哪一家的哪个模型来回答"), func() {
		options, values := aiModelChoices(w.prefs.Peek())
		choice := w.aiModelChoice
		if choice == nil {
			choice = ui.NewSignal(aiChoiceLabel(w.prefs.Peek()))
			w.aiModelChoice = choice
		}
		ui.Effect(func() {
			current := aiChoiceLabel(w.prefs.Peek())
			if choice.Peek() != current {
				choice.Set(current)
			}
		})
		settingsSelect(tr("对话模型"), choice, options...)
		ui.Effect(func() {
			picked := choice.Get()
			if mapped, ok := values[picked]; ok && picked != aiChoiceLabel(w.prefs.Peek()) {
				a.aiSetModel(mapped)
			}
		})
	})
	settingsDivider()
	settingsRow(tr("检查连接"), tr("只发一条很短的测试消息"), func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			settingsPill(tr("测试"), a.aiTest)
			ui.Text(func() string { return trStatus(w.aiStatus.Get()) }).Style(s.FontSize(12), s.TextColor(settingsNoteColor), s.MaxLines(2), s.MaxWidth(230))
		})
	})
	settingsDivider()
	settingsNoteRow(tr("AI 已接入真实的 OpenAI 兼容服务：服务商与模型、钥匙串密钥、取模型（GET /models）、测试连接（一次流式 chat/completions）都会真的发请求。编辑器里选中文字后可用「编辑 → AI」的润色/总结/翻译/续写/逐句修订（⌘⌥1–5），结果卡在正文下方，替换或插入都走编辑器的撤销栈；边写边续的灰字尚未实现，那个开关只保存偏好；不发图、不发嵌入。"))
}

// aiTestTimeout keeps the settings page responsive when a service hangs.
const aiTestTimeout = 60 * time.Second
