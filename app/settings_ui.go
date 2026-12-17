package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The settings window follows the original's Preferences panel: a centred
// pill tab bar over rows of a title and a note, with the control trailing,
// separated by hairlines.
const (
	settingsRowMinHeight float32 = 56
	settingsTextSize     float64 = 15
	settingsNoteSize     float64 = 12
)

var (
	// The settings window's four tokens are theme.go's pairs, so the window
	// follows the appearance as the shell does.
	settingsNoteColor = inkQuiet
	settingsFillColor = settingsFillLight
	settingsRuleColor = settingsRule
	settingsTitleInk  = settingsInkStrong
)

// settingsRow lays out one row: the title and its note on the left, control
// on the right.
func settingsRow(title, note string, control func()) {
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(settingsRowMinHeight), s.Gap(16), s.Align(s.Center), s.Padding(10, 0)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(settingsTextSize), s.FontWeight(s.Semibold), s.TextColor(settingsTitleInk))
			if note != "" {
				// Two lines hold the Chinese notes; the other languages wrap
				// to three, and a cut-off explanation is worse than a taller row.
				ui.Text(note).Style(s.FontSize(settingsNoteSize), s.TextColor(settingsNoteColor), s.MaxLines(3))
			}
		})
		control()
	})
}

func settingsDivider() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(settingsRuleColor), s.NoShrink(true))
}

// settingsPill is the original's light pill button, as "更改" or "测试".
func settingsPill(label string, fn func()) ui.Element {
	return ui.Button(label).OnClick(fn).Style(
		s.Radius(15), s.MinHeight(30), s.Padding(5, 14), s.FontSize(13), s.NoShrink(true),
		s.Background(settingsFillColor), s.BorderWidth(0), s.TextColor(ink),
		s.Hover(s.Background(s.Hex("#E6E4DC"))), s.Pressed(s.Background(selection)),
	)
}

// settingsSelect is a drop-down in the original's pill look.
func settingsSelect(label string, value *ui.Signal[string], options ...string) ui.Element {
	return ui.Select(value, options).Label(label).Style(
		s.Radius(15), s.MinHeight(30), s.Padding(5, 12), s.FontSize(13), s.NoShrink(true),
		s.Background(settingsFillColor), s.BorderWidth(0), s.TextColor(ink),
		s.Hover(s.Background(pressFill)),
	)
}

// settingsSelectWords is settingsSelect for a drop-down whose options are
// stored words from preferences.json: the popup shows them translated while the
// signal keeps the original Chinese, so switching the interface language never
// rewrites what is saved.
func settingsSelectWords(label string, value *ui.Signal[string], options ...string) ui.Element {
	shown := ui.NewSignal(wordsOf(value.Peek(), options))
	labels := make([]string, len(options))
	for i, o := range options {
		labels[i] = tr(o)
	}
	el := ui.Select(shown, labels).Label(label).Style(
		s.Radius(15), s.MinHeight(30), s.Padding(5, 12), s.FontSize(13), s.NoShrink(true),
		s.Background(settingsFillColor), s.BorderWidth(0), s.TextColor(ink),
		s.Hover(s.Background(pressFill)),
	)
	// A change from elsewhere (the file, another page, the menu bar) moves the
	// popup; a choice in the popup writes the word back.
	ui.Effect(func() {
		if want := wordsOf(value.Get(), options); shown.Peek() != want {
			shown.Set(want)
		}
	})
	ui.Effect(func() {
		word := shown.Get()
		for _, o := range options {
			if tr(o) == word && o != value.Peek() {
				value.Set(o)
				return
			}
		}
	})
	return el
}

// wordsOf is the label a stored word shows as in the settings panel.
func wordsOf(word string, options []string) string {
	for _, o := range options {
		if o == word {
			return tr(o)
		}
	}
	return word
}

// settingsSwitch draws a switch on ui.SwitchBase: a pill track that turns
// green, with a white knob at the on end.
func settingsSwitch(label string, on *ui.Signal[bool]) ui.Element {
	el := ui.SwitchBase(on).Label(label).Style(s.Width(46), s.Height(26), s.NoShrink(true))
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		track := s.Hex("#E3E2DC")
		if on.Peek() {
			track = green
		}
		p.Fill(r, track, r.H/2)
		k := float32(20)
		x := r.X + 3
		if on.Peek() {
			x = r.X + r.W - k - 3
		}
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-k)/2, W: k, H: k}, white, k/2)
	})
	ui.Effect(func() {
		on.Get()
		el.Repaint()
	})
	return el
}

// settingsNoteRow is a paragraph of text, for what a page says it does not
// do yet.
func settingsNoteRow(text string) {
	ui.Text(text).Style(s.FontSize(settingsNoteSize), s.TextColor(settingsNoteColor), s.Width(s.Fill), s.Padding(2, 0))
}

// settingsTabs is the original's centred pill tab bar.
func settingsTabs(sel *ui.Signal[int]) {
	labels := []string{tr("通用"), tr("编辑器"), tr("字体"), "AI", tr("同步")}
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
		tabs := ui.Segmented(sel, labels...)
		tabs.Label(tr("设置分类"))
		tabs.Style(s.Background(s.Transparent), s.BorderWidth(0), s.Gap(4), s.Padding(0))
		for i := range labels {
			tabs.Choice(i).Style(
				s.Radius(16), s.Padding(7, 16), s.FontSize(14), s.NoShrink(true),
				s.Background(s.Transparent), s.TextColor(s.Hex("#4A4946")),
				s.Hover(s.Background(s.Hex("#F4F3EF"))),
				s.Checked(s.Background(selection), s.TextColor(settingsTitleInk), s.FontWeight(s.Semibold)),
			)
		}
	})
}

// settingsFontChoices lists the faces the settings offer: the app's own first —
// the face the note is set in — then every family the system has, as
// ui.FontFamilies names them. A font installed after the app started shows
// after it starts again, which is when the system's list is read.
func settingsFontChoices(current string) []string {
	choices := []string{"系统字体"}
	seen := map[string]bool{"": true}
	for _, f := range ui.FontFamilies() {
		if f.Name == "" || seen[f.Name] {
			continue
		}
		seen[f.Name] = true
		choices = append(choices, f.Name)
	}
	if !seen[current] {
		// The note is set in a face the system no longer lists: keep it
		// choosable, or opening the settings would change the note's type.
		choices = append(choices, current)
	}
	return choices
}

// fontNameOf is the family a choice sets: the system's own when none is named.
func fontNameOf(choice string) string {
	if choice == "系统字体" {
		return ""
	}
	return choice
}

// fontChoiceOf is the choice that shows a family already set.
func fontChoiceOf(name string) string {
	if name == "" {
		return "系统字体"
	}
	return name
}

func sizeChoices(lo, hi int) []string {
	out := make([]string, 0, hi-lo+1)
	for n := lo; n <= hi; n++ {
		out = append(out, fmt.Sprintf("%d", n))
	}
	return out
}

// settingsFontAndSize is the pair of popups the original puts on a font row.
func settingsFontAndSize(font *ui.Signal[string], size *ui.Signal[float64], note string) {
	fontChoice := ui.NewSignal(fontChoiceOf(font.Peek()))
	ui.Select(fontChoice, settingsFontChoices(font.Peek())).Label(note).Style(
		s.Radius(15), s.MinHeight(30), s.Padding(5, 12), s.FontSize(13), s.NoShrink(true),
		s.Background(settingsFillColor), s.BorderWidth(0), s.TextColor(ink),
		s.Hover(s.Background(s.Hex("#E6E4DC"))),
	)
	sizeChoice := ui.NewSignal(fmt.Sprintf("%.0f", size.Peek()))
	ui.Select(sizeChoice, sizeChoices(12, 28)).Label(note+tr("字号")).Style(
		s.Radius(15), s.MinHeight(30), s.Padding(5, 12), s.FontSize(13), s.NoShrink(true),
		s.Background(settingsFillColor), s.BorderWidth(0), s.TextColor(ink),
		s.Hover(s.Background(s.Hex("#E6E4DC"))),
	)
	// The popups hold labels; the document keeps the stored values.
	ui.Effect(func() {
		chosen := fontNameOf(fontChoice.Get())
		if font.Peek() != chosen {
			font.Set(chosen)
		}
	})
	ui.Effect(func() {
		n := leadingInt(sizeChoice.Get(), int(size.Peek()))
		if n >= 12 && n <= 32 && int(size.Peek()) != n {
			size.Set(float64(n))
		}
	})
}

func (a *notebookApp) settingsGeneralPage() {
	w := a.workspace
	// The switch and the stored 始终/悬停时 word move together, so existing
	// preferences and the header buttons stay in step.
	ui.Effect(func() {
		want := w.autoHideButtons.Get()
		have := w.buttonDisplay.Peek() == "悬停时"
		if want != have {
			if want {
				w.buttonDisplay.Set("悬停时")
			} else {
				w.buttonDisplay.Set("始终")
			}
		}
	})
	ui.Effect(func() {
		have := w.buttonDisplay.Get() == "悬停时"
		if w.autoHideButtons.Peek() != have {
			w.autoHideButtons.Set(have)
		}
	})
	settingsRow(tr("笔记位置"), a.lib.root, func() {
		settingsPill(tr("更改"), a.chooseLibrary)
	})
	settingsDivider()
	settingsRow(tr("外观"), tr("跟随系统，或固定浅色、深色"), func() {
		settingsSelectWords(tr("外观"), w.appearance, "跟随系统", "浅色", "深色")
	})
	settingsDivider()
	settingsRow(tr("皮肤"), tr("柔和的侧栏，实心的页面"), func() {
		settingsSelectWords(tr("皮肤"), w.skin, "纸色", "磨砂")
	})
	settingsDivider()
	settingsRow(tr("语言"), tr("界面文字；本版覆盖主窗口外壳、菜单栏与对话框"), func() {
		// The language names stay in their own script, as macOS shows them.
		settingsSelect(tr("语言"), w.language, languages...)
	})
	settingsDivider()
	settingsRow(tr("自动隐藏顶部按钮"), tr("鼠标移到标题栏右侧按钮区域时才显示"), func() {
		settingsSwitch(tr("自动隐藏顶部按钮"), w.autoHideButtons)
	})
	settingsDivider()
	settingsRow(tr("窗口置顶"), tr("窗口始终显示在其他应用上方"), func() {
		settingsSwitch(tr("窗口置顶"), w.alwaysOnTop)
	})
	settingsDivider()
	settingsRow(tr("唤起快捷键"), "Bring MiaoYan to the front from any app", func() {
		// The original records the shortcut here (KeyboardShortcuts' recorder):
		// click, press the keys, and the system-wide hot key rebinds at once.
		ui.ShortcutRecorder(w.activateShortcut).Label(tr("唤起快捷键")).Style(
			s.Radius(8), s.MinHeight(30), s.Padding(5, 10), s.FontSize(13), s.NoShrink(true),
		)
	})
	settingsDivider()
	settingsNoteRow(tr("语言已覆盖主窗口外壳、菜单栏与全部对话框；设置页、AI、同步与状态消息仍为中文。"))
}

func (a *notebookApp) settingsEditorPage() {
	w := a.workspace
	settingsRow(tr("默认模式"), tr("只显示编辑区，或在旁边并排预览"), func() {
		settingsSelectWords(tr("默认模式"), w.defaultMode, "编辑", "分栏")
	})
	settingsDivider()
	settingsRow(tr("笔记列表"), tr("侧栏旁边是否显示笔记列表"), func() {
		settingsSwitch(tr("笔记列表"), w.noteList)
	})
	settingsDivider()
	settingsRow(tr("换行方式"), tr("预览中每次换行都会另起一行"), func() {
		settingsSelectWords(tr("换行方式"), ui.NewSignal("每次换行"), "每次换行", "仅空行")
	})
	settingsDivider()
	settingsRow(tr("预览宽度"), tr("预览中正文的最大宽度"), func() {
		settingsSelectWords(tr("预览宽度"), w.previewWidth, "800px", "1000px", "1200px")
	})
	settingsDivider()
	settingsNoteRow(tr("图片上传、换行方式与预览打开位置尚未实现：切换不会改变现有行为，仍是每次换行、从当前位置打开。"))
}

func (a *notebookApp) settingsFontPage() {
	w := a.workspace
	settingsRow(tr("编辑字体"), tr("用于编辑区"), func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.End)).Children(func() {
			settingsFontAndSize(w.font, w.fontSize, tr("编辑字体"))
		})
	})
	settingsDivider()
	settingsRow(tr("预览字体"), tr("用于预览和导出"), func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.End)).Children(func() {
			settingsFontAndSize(w.previewFont, w.previewSize, tr("预览字体"))
		})
	})
	settingsDivider()
	settingsRow(tr("代码字体"), tr("用于代码块"), func() {
		settingsSelectWords(tr("代码字体"), w.codeFont, "跟随正文")
	})
	settingsDivider()
	settingsRow(tr("界面字体"), tr("用于侧栏和笔记列表"), func() {
		face := ui.NewSignal(fontChoiceOf(w.windowFont.Peek()))
		ui.Select(face, settingsFontChoices(w.windowFont.Peek())).Label(tr("界面字体")).Style(
			s.Radius(15), s.MinHeight(30), s.Padding(5, 12), s.FontSize(13), s.NoShrink(true),
			s.Background(settingsFillColor), s.BorderWidth(0), s.TextColor(ink),
			s.Hover(s.Background(s.Hex("#E6E4DC"))),
		)
		ui.Effect(func() {
			chosen := fontNameOf(face.Get())
			if w.windowFont.Peek() != chosen {
				w.windowFont.Set(chosen)
			}
		})
	})
	settingsDivider()
	settingsRow(tr("演示字号"), "Used for MiaoYan PPT slides", func() {
		settingsSelect(tr("演示字号"), w.slideSize, sizeChoices(16, 40)...)
	})
}

func (a *notebookApp) settingsSyncPage() {
	w := a.workspace
	field := func(label string, sig *ui.Signal[string], placeholder string, secret bool) ui.Element {
		in := ui.TextInput(sig).Placeholder(placeholder).Label(label).Style(
			s.Width(300), s.Height(28), s.Radius(8), s.Padding(4, 10), s.FontSize(13),
			s.BorderWidth(1), s.BorderColor(settingsRuleColor), s.Background(white),
		)
		_ = secret
		return in
	}
	settingsRow(tr("WebDAV 地址"), tr("使用 HTTPS；两端共享 Markdown 和附件"), func() {
		field(tr("WebDAV 地址"), w.webdavURL, "https://", false)
	})
	settingsDivider()
	settingsRow(tr("用户名"), tr("仅用于 WebDAV 登录"), func() {
		field(tr("用户名"), w.webdavUser, "", false)
	})
	settingsDivider()
	settingsRow(tr("密码"), tr("密码只存储在 macOS 钥匙串"), func() {
		field(tr("密码"), w.webdavPassword, tr("密码"), true)
	})
	settingsDivider()
	settingsRow(tr("同步"), tr("冲突保留两份；暂不传播删除或重命名"), func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			settingsPill(tr("保存"), a.saveWebDAVSettings)
			settingsPill(tr("同步"), a.syncWebDAV)
		})
	})
	settingsDivider()
	settingsRow(tr("连接"), tr("先保存，再测试；仅读取目录，不写入文件"), func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			settingsPill(tr("测试连接"), a.testWebDAVConnection)
			// Status lines are Chinese in the workspace; the ones the panel
			// shows by itself are in the catalog, the rest fall back as they are.
			ui.Text(func() string { return tr(w.webdavStatus.Get()) }).Style(s.FontSize(13), s.TextColor(settingsNoteColor))
		})
	})
	settingsDivider()
	settingsNoteRow(tr("WebDAV 地址、用户名与钥匙串密码已接入。测试连接只发一次 PROPFIND；同步会双向合并库里的 Markdown 与 i/ 附件：只在一端的新文件会补到另一端，两端都改过的笔记保留两份（<名称>.conflict-<hash>.md），删除与重命名不传播。同步请先回到笔记卡片列表再点。iCloud 同步未实现。"))
}

func (a *notebookApp) settingsPages() {
	ui.TabPanels(a.workspace.settingsTab,
		a.settingsGeneralPage,
		a.settingsEditorPage,
		a.settingsFontPage,
		a.settingsAIPage,
		a.settingsSyncPage,
	)
}

// settingsApplyBar is the row of window buttons under the pages.
func (a *notebookApp) settingsApplyBar() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Padding(6, 0)).Children(func() {
		ui.Button(tr("恢复默认设置")).Style(settingsButton).OnClick(func() {
			a.syncSettingsDrafts(defaultPreferences())
		})
		ui.Button(tr("取消设置")).Style(settingsButton).OnClick(func() {
			a.workspace.settings.Set(false)
			a.hideSettingsWindow()
		})
		ui.Button(tr("应用设置")).Style(settingsButton).OnClick(a.applyPreferences)
	})
}

// fontDraftName is kept for the tests: the stored face for a popup choice.
func fontDraftName(choice string) string { return fontNameOf(strings.TrimSpace(choice)) }

// settingsDraftVersion reads every draft the settings window edits, so the
// live-apply effect runs when any of them changes.
func (a *notebookApp) settingsDraftVersion() {
	w := a.workspace
	w.font.Get()
	w.fontSize.Get()
	w.lineHeight.Get()
	w.noteList.Get()
	w.appearance.Get()
	w.defaultMode.Get()
	w.alwaysOnTop.Get()
	w.buttonDisplay.Get()
	w.autoHideButtons.Get()
	w.skin.Get()
	w.activateShortcut.Get()
	w.language.Get()
	w.previewWidth.Get()
	w.slideSize.Get()
	w.codeFont.Get()
	// Every other control the pages edit must be read here too, or its change
	// never reaches applySettingsLive and is lost on reopen.
	w.previewFont.Get()
	w.previewSize.Get()
	w.windowFont.Get()
	w.webdavURL.Get()
	w.webdavUser.Get()
	w.webdavPassword.Get()
	w.aiEnabled.Get()
	w.aiGhost.Get()
	w.aiImageModel.Get()
}
