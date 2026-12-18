package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type preferences struct {
	Font        string  `json:"font"`
	FontSize    float64 `json:"fontSize"`
	LineHeight  float64 `json:"lineHeight"`
	NoteList    bool    `json:"noteList"`
	LastLibrary string  `json:"lastLibrary,omitempty"`
	// SingleModePath is the file or folder opened on its own (文件 ▸ 独立编辑
	// 模式). Empty means the library; the original keeps the same fact in
	// UserDefaultsManagement.singleModeURL beside storageUrl.
	SingleModePath string `json:"singleModePath,omitempty"`
	// The rows of the original's General and Editor pages that this version
	// can back with real behaviour.
	Appearance       string  `json:"appearance,omitempty"`       // 跟随系统 / 浅色 / 深色
	ButtonDisplay    string  `json:"buttonDisplay,omitempty"`    // 始终 / 悬停时（原版 buttonShow）
	AlwaysOnTop      bool    `json:"alwaysOnTop,omitempty"`      // 窗口置顶
	Skin             string  `json:"skin,omitempty"`             // 纸色 / 磨砂（原版 interfaceSkin）
	ActivateShortcut string  `json:"activateShortcut,omitempty"` // 全局唤起快捷键，accelerator 形式（原版 activateWindow）
	SortBy           string  `json:"sortBy,omitempty"`           // 创建时间 / 修改时间 / 标题（原版 SortBy）
	SortDescending   bool    `json:"sortDescending"`             // 降序（原版 sortDirection true）
	Language         string  `json:"language,omitempty"`         // 简体中文 / English / 日本語 / 繁體中文（原版 LanguageType）
	DefaultMode      string  `json:"defaultMode,omitempty"`      // 编辑 / 分栏
	PreviewWidth     int     `json:"previewWidth,omitempty"`     // 预览宽度，像素
	SlideSize        int     `json:"slideSize,omitempty"`        // 演示字号
	CodeFont         string  `json:"codeFont,omitempty"`         // 跟随正文 / 字体名
	PreviewFont      string  `json:"previewFont,omitempty"`      // 预览与导出
	PreviewSize      float64 `json:"previewSize,omitempty"`
	WindowFont       string  `json:"windowFont,omitempty"` // 侧栏与笔记列表
	WebDAVURL        string  `json:"webdavURL,omitempty"`  // 同步地址
	WebDAVUser       string  `json:"webdavUser,omitempty"` // 同步用户名
	WebDAVOn         bool    `json:"webdavEnabled,omitempty"`
	// The original's AI page: providers are the first-class thing, each holding
	// its models, with one current pair. Keys never live here.
	// The widths the two dividers leave, as the original keeps its sidebar and
	// note list sizes; 0 means "the default".
	SidebarWidth  int `json:"sidebarWidth,omitempty"`
	NoteListWidth int `json:"noteListWidth,omitempty"`
	// AIPaneWidth is the AI pane's width when its divider was dragged; 0 is the
	// default of 360.
	AIPaneWidth       int          `json:"aiPaneWidth,omitempty"`
	AIEnabled         bool         `json:"aiEnabled,omitempty"`
	AIGhost           bool         `json:"aiGhost,omitempty"`
	AIImageModel      string       `json:"aiImageModel,omitempty"`
	AIProviders       []aiProvider `json:"aiProviders,omitempty"`
	AICurrentProvider string       `json:"aiCurrentProvider,omitempty"`
	AICurrentModel    string       `json:"aiCurrentModel,omitempty"`
}

// The original's defaults: the system face (FontConfiguration.fallbackFont
// resolves to the system font), 16pt text and 1.3 line height
// (UserDefaultsManagement.DefaultFontSize / editorLineHeight). An empty Font
// means "system face", as the original stores PingFang's name and draws the
// system's. The rest come from PrefsModel's own defaults: light appearance,
// editing alone, a 1000px preview and 24pt slides.
// defaultAISettings is the original's "都还没配过" state: one provider that can
// be filled in (DeepSeek), selected with its suggested model, so the AI page is
// never empty.
func defaultAIProviders() ([]aiProvider, string, string) {
	preset, _ := aiPresetByID("deepseek")
	provider := providerFromPreset(preset)
	model := ""
	if len(provider.Models) > 0 {
		model = provider.Models[0].ID
	}
	return []aiProvider{provider}, provider.ID, model
}

func defaultPreferences() preferences {
	providers, currentProvider, currentModel := defaultAIProviders()
	return preferences{
		Font: "", FontSize: 16, LineHeight: 1.3, NoteList: true,
		// The original's AppearanceType.System is the default (Types.swift).
		Appearance: "跟随系统", ButtonDisplay: "始终", Skin: "纸色", SortBy: sortCreation, SortDescending: true, Language: "简体中文", DefaultMode: "编辑", PreviewWidth: 1000, SlideSize: 24, CodeFont: "跟随正文",
		PreviewFont: "", PreviewSize: 16, WindowFont: "",
		AIProviders: providers, AICurrentProvider: currentProvider, AICurrentModel: currentModel,
	}
}
func (p preferences) validate() error {
	if math.IsNaN(p.FontSize) || math.IsInf(p.FontSize, 0) || p.FontSize < 12 || p.FontSize > 32 || math.IsNaN(p.LineHeight) || math.IsInf(p.LineHeight, 0) || p.LineHeight < 1.2 || p.LineHeight > 2.4 {
		return fmt.Errorf("字号须为 12–32，行距须为 1.2–2.4")
	}
	if p.PreviewWidth != 0 && (p.PreviewWidth < 600 || p.PreviewWidth > 1600) {
		return fmt.Errorf("预览宽度须为 600–1600")
	}
	if p.PreviewSize != 0 && (p.PreviewSize < 12 || p.PreviewSize > 40) {
		return fmt.Errorf("预览字号须为 12–40")
	}
	if p.SlideSize != 0 && (p.SlideSize < 12 || p.SlideSize > 48) {
		return fmt.Errorf("演示字号须为 12–48")
	}
	if p.SidebarWidth != 0 && (p.SidebarWidth < 100 || p.SidebarWidth > 400) {
		return fmt.Errorf("侧栏宽度须为 100–400")
	}
	if p.NoteListWidth != 0 && (p.NoteListWidth < 180 || p.NoteListWidth > 600) {
		return fmt.Errorf("笔记列表宽度须为 180–600")
	}
	return nil
}
func loadPreferences(path string) (preferences, error) {
	p := defaultPreferences()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(data, &p); err != nil {
		return defaultPreferences(), err
	}
	if err = p.validate(); err != nil {
		return defaultPreferences(), err
	}
	// A file from an older version, or an unknown value, shows the buttons the
	// original shows by default (buttonShow "Always").
	if p.ButtonDisplay != "悬停时" {
		p.ButtonDisplay = "始终"
	}
	// The same for the skin: anything but 磨砂 is the paper look the original
	// ships (InterfaceSkin.paper).
	if p.Skin != "磨砂" {
		p.Skin = "纸色"
	}
	p.SortBy = normalizeSortKey(p.SortBy)
	// A language this build does not carry falls back to 简体中文, the words in
	// the code.
	if !knownLanguage(p.Language) {
		p.Language = languages[0]
	}
	// The original binds nothing until the user records a shortcut
	// (KeyboardShortcuts has no default for .activateWindow), and a value the
	// recorder could not have written is no shortcut either.
	if p.ActivateShortcut != "" {
		if _, err := ui.ParseKeyShortcut(p.ActivateShortcut); err != nil {
			p.ActivateShortcut = ""
		}
	}
	// 0.8.1 wrote this app's then-defaults, not a choice of the user's: the
	// original draws the system face at 16pt and 1.3, and shows the note list.
	// Move those exact values onto the original defaults and keep the rest.
	if p.Font == appFont && p.FontSize == 17 && p.LineHeight == 1.7 {
		p.Font, p.FontSize, p.LineHeight, p.NoteList = "", 16, 1.3, true
		if err = savePreferences(path, p); err != nil {
			return p, err
		}
	}
	return p, nil
}
func savePreferences(path string, p preferences) error {
	if err := p.validate(); err != nil {
		return err
	}
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".preferences-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

type workspaceState struct {
	prefs                      *ui.Signal[preferences]
	prefsPath                  string
	previewOnly                *ui.Signal[bool]
	settings, folderOpen       *ui.Signal[bool]
	settingsTab                *ui.Signal[int]
	font                       *ui.Signal[string]
	fontSize, lineHeight       *ui.Signal[float64]
	noteList                   *ui.Signal[bool]
	appearance, defaultMode    *ui.Signal[string]
	buttonDisplay              *ui.Signal[string]
	autoHideButtons            *ui.Signal[bool]
	skin                       *ui.Signal[string]
	activateShortcut           *ui.Signal[ui.KeyShortcut]
	language                   *ui.Signal[string]
	previewFont, windowFont    *ui.Signal[string]
	previewSize                *ui.Signal[float64]
	webdavURL, webdavUser      *ui.Signal[string]
	webdavPassword             *ui.Signal[string]
	webdavStatus               *ui.Signal[string]
	alwaysOnTop                *ui.Signal[bool]
	previewWidth               *ui.Signal[string]
	slideSize                  *ui.Signal[string]
	codeFont                   *ui.Signal[string]
	folderName, folderError    *ui.Signal[string]
	folderAction, folderTarget string
	folderDestination          *ui.Signal[string]
	folderLib                  *library
	folderIdentity             os.FileInfo
	aiEnabled, aiGhost         *ui.Signal[bool]
	aiImageModel               *ui.Signal[string]
	aiKeyDraft                 *ui.Signal[string]
	aiProviderChoice           *ui.Signal[string]
	aiModelChoice              *ui.Signal[string]
	aiStatus                   *ui.Signal[string]
}

// samePreferences compares two settings values: the AI provider list is a
// slice, so the settings signal needs its own equality instead of ==.
func samePreferences(a, b preferences) bool {
	left, errLeft := json.Marshal(a)
	right, errRight := json.Marshal(b)
	if errLeft != nil || errRight != nil {
		return false
	}
	return string(left) == string(right)
}

func newWorkspaceState() *workspaceState {
	p := defaultPreferences()
	return &workspaceState{
		previewOnly: ui.NewSignal(false), prefs: ui.NewSignalFunc(p, samePreferences),
		settings: ui.NewSignal(false), settingsTab: ui.NewSignal(0),
		folderOpen: ui.NewSignal(false), font: ui.NewSignal(p.Font), fontSize: ui.NewSignal(p.FontSize),
		lineHeight: ui.NewSignal(p.LineHeight), noteList: ui.NewSignal(p.NoteList),
		appearance: ui.NewSignal(p.Appearance), buttonDisplay: ui.NewSignal(p.ButtonDisplay), autoHideButtons: ui.NewSignal(p.ButtonDisplay == "悬停时"),
		skin:             ui.NewSignal(p.Skin),
		activateShortcut: ui.NewSignal(keyShortcutOf(p.ActivateShortcut)), language: ui.NewSignal(p.Language),
		defaultMode: ui.NewSignal(p.DefaultMode),
		alwaysOnTop: ui.NewSignal(p.AlwaysOnTop), previewWidth: ui.NewSignal(fmt.Sprintf("%dpx", p.PreviewWidth)),
		slideSize: ui.NewSignal(fmt.Sprintf("%d", p.SlideSize)), codeFont: ui.NewSignal(p.CodeFont),
		previewFont: ui.NewSignal(p.PreviewFont), windowFont: ui.NewSignal(p.WindowFont),
		previewSize: ui.NewSignal(func() float64 {
			if p.PreviewSize <= 0 {
				return 16
			}
			return p.PreviewSize
		}()),
		webdavURL: ui.NewSignal(p.WebDAVURL), webdavUser: ui.NewSignal(p.WebDAVUser),
		webdavPassword: ui.NewSignal(""), webdavStatus: ui.NewSignal(""),
		aiEnabled: ui.NewSignal(p.AIEnabled), aiGhost: ui.NewSignal(p.AIGhost),
		aiImageModel: ui.NewSignal(p.AIImageModel), aiKeyDraft: ui.NewSignal(""),
		aiStatus:   ui.NewSignal(""),
		folderName: ui.NewSignal(""), folderError: ui.NewSignal(""), folderDestination: ui.NewSignal("/"),
	}
}

// syncSettingsDrafts copies the saved settings into the signals the settings
// window edits.
func (a *notebookApp) syncSettingsDrafts(p preferences) {
	w := a.workspace
	a.settingsSyncing = true
	defer func() { a.settingsSyncing = false }()
	w.font.Set(p.Font)
	w.fontSize.Set(p.FontSize)
	w.lineHeight.Set(p.LineHeight)
	w.noteList.Set(p.NoteList)
	w.appearance.Set(p.Appearance)
	w.buttonDisplay.Set(p.ButtonDisplay)
	w.autoHideButtons.Set(p.ButtonDisplay == "悬停时")
	w.skin.Set(p.Skin)
	w.activateShortcut.Set(keyShortcutOf(p.ActivateShortcut))
	w.language.Set(p.Language)
	w.defaultMode.Set(p.DefaultMode)
	w.alwaysOnTop.Set(p.AlwaysOnTop)
	w.previewWidth.Set(fmt.Sprintf("%dpx", p.PreviewWidth))
	w.slideSize.Set(fmt.Sprintf("%d", p.SlideSize))
	w.codeFont.Set(p.CodeFont)
	w.previewFont.Set(p.PreviewFont)
	w.windowFont.Set(p.WindowFont)
	if p.PreviewSize > 0 {
		w.previewSize.Set(p.PreviewSize)
	} else {
		w.previewSize.Set(16)
	}
	w.webdavURL.Set(p.WebDAVURL)
	w.webdavUser.Set(p.WebDAVUser)
	// The password is never shown: it stays in the login keychain, the field
	// shows its placeholder, and a blank field keeps the saved one.
	w.webdavPassword.Set("")
	if p.WebDAVURL != "" && p.WebDAVUser != "" {
		w.webdavStatus.Set("已保存")
	} else {
		w.webdavStatus.Set("未配置")
	}
	w.aiEnabled.Set(p.AIEnabled)
	w.aiGhost.Set(p.AIGhost)
	w.aiImageModel.Set(p.AIImageModel)
	// A key is never shown: the field stays empty and keeps the saved one.
	w.aiKeyDraft.Set("")
	w.aiStatus.Set(aiStatusOf(p))
}

func (a *notebookApp) openSettings() {
	w := a.workspace
	a.syncSettingsDrafts(w.prefs.Peek())
	// Which providers have a key on file is read once here instead of on every
	// frame: it costs a keychain lookup per provider.
	a.refreshAIKeys()
	w.settingsTab.Set(0)
	// With the main window up this is the original's own Preferences window;
	// without one (the unit tests render the view alone) the same content
	// still opens as an in-window dialog.
	if a.win != nil {
		a.showSettingsWindow()
		return
	}
	w.settings.Set(true)
}

// applySettingsLive saves and applies the settings as the window changes them,
// as the original's Preferences panel does: there is no Apply or Cancel.
func (a *notebookApp) applySettingsLive() {
	if a.settingsSyncing {
		return
	}
	w := a.workspace
	p := w.prefs.Peek()
	p.Font, p.FontSize, p.LineHeight, p.NoteList = w.font.Peek(), w.fontSize.Peek(), w.lineHeight.Peek(), w.noteList.Peek()
	p.Appearance, p.DefaultMode = w.appearance.Peek(), w.defaultMode.Peek()
	p.ButtonDisplay = w.buttonDisplay.Peek()
	p.Skin = w.skin.Peek()
	p.ActivateShortcut = w.activateShortcut.Peek().Accelerator()
	p.Language = w.language.Peek()
	p.AlwaysOnTop = w.alwaysOnTop.Peek()
	p.CodeFont = w.codeFont.Peek()
	p.PreviewWidth = leadingInt(w.previewWidth.Peek(), p.PreviewWidth)
	p.SlideSize = leadingInt(w.slideSize.Peek(), p.SlideSize)
	p.PreviewFont, p.WindowFont = w.previewFont.Peek(), w.windowFont.Peek()
	p.PreviewSize = w.previewSize.Peek()
	p.WebDAVURL, p.WebDAVUser = w.webdavURL.Peek(), w.webdavUser.Peek()
	p.WebDAVOn = p.WebDAVURL != "" && p.WebDAVUser != ""
	p.AIEnabled, p.AIGhost = w.aiEnabled.Peek(), w.aiGhost.Peek()
	p.AIImageModel = strings.TrimSpace(w.aiImageModel.Peek())
	if err := savePreferences(w.prefsPath, p); err != nil {
		a.report(err)
		return
	}
	w.prefs.Set(p)
	if a.win != nil {
		a.win.SetAlwaysOnTop(p.AlwaysOnTop)
	}
	a.reflowFormulas()
	a.epoch.Update(func(v int) int { return v + 1 })
	a.previewEpoch.Update(func(v int) int { return v + 1 })
}

func (a *notebookApp) applyPreferences() {
	w := a.workspace
	p := w.prefs.Peek()
	p.Font, p.FontSize, p.LineHeight, p.NoteList = w.font.Peek(), w.fontSize.Peek(), w.lineHeight.Peek(), w.noteList.Peek()
	p.Appearance, p.DefaultMode = w.appearance.Peek(), w.defaultMode.Peek()
	p.ButtonDisplay = w.buttonDisplay.Peek()
	p.Skin = w.skin.Peek()
	p.ActivateShortcut = w.activateShortcut.Peek().Accelerator()
	p.Language = w.language.Peek()
	p.AlwaysOnTop = w.alwaysOnTop.Peek()
	p.CodeFont = w.codeFont.Peek()
	p.PreviewWidth = leadingInt(w.previewWidth.Peek(), p.PreviewWidth)
	p.SlideSize = leadingInt(w.slideSize.Peek(), p.SlideSize)
	p.PreviewFont, p.WindowFont = w.previewFont.Peek(), w.windowFont.Peek()
	p.PreviewSize = w.previewSize.Peek()
	p.WebDAVURL, p.WebDAVUser = w.webdavURL.Peek(), w.webdavUser.Peek()
	p.WebDAVOn = p.WebDAVURL != "" && p.WebDAVUser != ""
	p.AIEnabled, p.AIGhost = w.aiEnabled.Peek(), w.aiGhost.Peek()
	p.AIImageModel = strings.TrimSpace(w.aiImageModel.Peek())
	if err := savePreferences(w.prefsPath, p); err != nil {
		a.report(err)
		return
	}
	w.prefs.Set(p)
	w.settings.Set(false)
	a.hideSettingsWindow()
	if a.win != nil {
		a.win.SetAlwaysOnTop(p.AlwaysOnTop)
	}
	a.reflowFormulas()
	a.epoch.Update(func(v int) int { return v + 1 })
	a.previewEpoch.Update(func(v int) int { return v + 1 })
	a.status.Set("设置已保存")
}

// leadingInt reads "1000px" or "24" as its leading number, keeping fallback
// when there is none.
func leadingInt(s string, fallback int) int {
	n, digits := 0, 0
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
		digits++
		if digits > 6 {
			break
		}
	}
	if digits == 0 {
		return fallback
	}
	return n
}

func (a *notebookApp) toggleNoteList() {
	w := a.workspace
	p := w.prefs.Peek()
	p.NoteList = !p.NoteList
	if err := savePreferences(w.prefsPath, p); err != nil {
		a.report(err)
		return
	}
	w.prefs.Set(p)
}

// settingsBody is the content of the settings, shared by the separate window
// the original uses and by the in-window dialog the tests render.
func (a *notebookApp) settingsBody() {
	settingsTabs(a.workspace.settingsTab)
	a.settingsPages()
	a.settingsApplyBar()
}

func (a *notebookApp) settingsDialog() {
	w := a.workspace
	ui.Dialog(w.settings, func(panel ui.Element) {
		panel.Label("设置面板").Style(s.Width(560), s.Padding(22, 30), s.Gap(14), s.Background(white), s.TextColor(ink))
		a.settingsBody()
	})
}

// settingsWindowHeights are the content heights of the original's pages; the
// window resizes as the tab changes, as the Preferences panel does.
var settingsWindowHeights = []int{516, 472, 430, 582, 412}

// showSettingsWindow opens the original's separate, fixed-width Preferences
// window (568pt, PrefsMetrics.windowWidth) and reuses it afterwards.
func (a *notebookApp) showSettingsWindow() {
	if w := a.settingsWin; w != nil && !w.IsDestroyed() {
		// The window outlives a language switch, so its title follows here.
		if want := tr("设置"); w.Title() != want {
			w.SetTitle(want)
		}
		w.Show()
		w.Focus()
		a.resizeSettingsWindow()
		return
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: tr("设置"), Width: 568, Height: a.settingsWindowHeight(), UseContentSize: true,
		// The original's panel carries one button, the red close one: no
		// minimise, no zoom, no full screen.
		MinWidth: 568, MaxWidth: 568, MinHeight: 380, DisableResize: true,
		// The original's panel carries one button, the red close one. MyGo can
		// hide the traffic lights together, not two of three, so all three go
		// and the panel draws its own close dot (settingsWindowView).
		HideWindowButtons: true,
		DisableMinimize:   true, DisableMaximize: true, DisableFullScreen: true,
		BackgroundColor: "light-dark(#FFFFFF, #1E1D1B)", TitleBarStyle: mygo.TitleBarHiddenInset,
		TrafficLightPosition: &mygo.Point{X: 14, Y: 16}, Content: ui.View(func() { a.settingsWindowView() }),
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		if a.appQuitting {
			return
		}
		e.PreventDefault()
		win.Hide()
		a.workspace.settings.Set(false)
	})
	a.settingsWin = win
	win.Show()
	win.Focus()
}

func (a *notebookApp) settingsWindowHeight() int {
	tab := a.workspace.settingsTab.Peek()
	if tab < 0 || tab >= len(settingsWindowHeights) {
		return settingsWindowHeights[0]
	}
	h := settingsWindowHeights[tab]
	// The pages are the original's fixed heights, tuned for Chinese: the sync
	// page's long footnote runs to more lines in the other languages, so it
	// gets the room it needs rather than being cut off.
	if a.workspace.language.Peek() != "简体中文" {
		switch tab {
		case 3:
			// The AI page's rows carry long descriptions that wrap in the
			// other languages.
			h += 64
		case 4:
			h += 76
		}
	}
	return h
}

func (a *notebookApp) resizeSettingsWindow() {
	w := a.settingsWin
	if w == nil || w.IsDestroyed() {
		return
	}
	w.SetContentSize(568, a.settingsWindowHeight())
}

func (a *notebookApp) hideSettingsWindow() {
	if w := a.settingsWin; w != nil && !w.IsDestroyed() {
		w.Hide()
	}
}

func (a *notebookApp) settingsWindowView() {
	// A window carries its own theme, so the panel asks for the same
	// appearance the shell does (跟随系统 / 浅色 / 深色).
	ctx := ui.Current()
	a.settingsTheme.apply(ctx, a.workspace.appearance.Peek())
	ui.Effect(func() {
		a.settingsTheme.apply(ctx, a.workspace.appearance.Get())
	})
	// The window follows the tab: the original's panel is as tall as its page.
	ui.Effect(func() {
		a.workspace.settingsTab.Get()
		ui.Untrack(func() struct{} { a.resizeSettingsWindow(); return struct{}{} })
	})
	// The original's panel has no OK or Cancel: every change applies at once,
	// and Escape or the close button puts the panel away.
	ui.Shortcut(0, ui.KeyEscape, func() {
		a.workspace.settings.Set(false)
		a.hideSettingsWindow()
	})
	ui.Effect(func() {
		a.settingsDraftVersion()
		a.applySettingsLive()
	})
	// The panel's only window button: a red close dot where the traffic lights
	// would be, as the original's Preferences window shows. It sits level with
	// the tab bar, as the original's dot does with its segmented control.
	ui.Overlay(func() {
		ui.ButtonBase().Label("关闭设置").Tooltip("关闭").OnClick(func() {
			a.workspace.settings.Set(false)
			a.hideSettingsWindow()
		}).Style(
			s.Position(s.Absolute), s.Top(19), s.Left(19), s.Width(13), s.Height(13), s.Radius(6.5),
			s.Background(s.Hex("#FF5F57")), s.BorderWidth(1), s.BorderColor(s.Hex("#E0443E")),
			s.Hover(s.Background(s.Hex("#F4514A"))),
		)
	})
	// The top strip is the window's title bar: the tab bar sits in it, level
	// with the close dot at 11pt from the top as the original's does, and the
	// strip around the tabs is what drags the window.
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(white), s.TextColor(ink), s.Padding(0, 32, 18, 32), s.Gap(16)).Children(func() {
		ui.Row().Label("设置窗口拖动区").DragWindow().Style(s.Width(s.Fill), s.Height(44), s.Padding(11, 0, 0, 0), s.Align(s.Start), s.NoShrink(true)).Children(func() {
			settingsTabs(a.workspace.settingsTab)
		})
		a.settingsPages()
	})
}

// previewWidthOf is the reading column's cap, as the settings choose it; zero
// or a nonsense value falls back to 1000, the original's default.
func previewWidthOf(p preferences) float32 {
	if p.PreviewWidth < 600 || p.PreviewWidth > 1600 {
		return 1000
	}
	return float32(p.PreviewWidth)
}

// previewFontOf and previewSizeOf fall back to the editor's face and size, as
// the original's preview follows them until another is chosen.
func previewFontOf(p preferences) string {
	if p.PreviewFont != "" {
		return p.PreviewFont
	}
	return p.Font
}

func previewSizeOf(p preferences) float32 {
	if p.PreviewSize > 0 {
		return float32(p.PreviewSize)
	}
	return float32(p.FontSize)
}

// windowFontOf is the interface face: empty means the system font.
func windowFontOf(p preferences) string { return p.WindowFont }

// paneWidth is a saved pane width, or the default when nothing worthwhile was
// stored.
func paneWidth(saved int, fallback float32) float32 {
	if saved < 100 || saved > 600 {
		return fallback
	}
	return float32(saved)
}

// loadPaneWidths puts the saved divider positions back, after the settings are
// read or restored.
func (a *notebookApp) loadPaneWidths(p preferences) {
	a.sidebarW.Set(paneWidth(p.SidebarWidth, sidebarWidth))
	a.noteListW.Set(paneWidth(p.NoteListWidth, noteListWidth))
	a.aiPaneWidth = p.AIPaneWidth
}

// savePaneWidths stores the two divider positions once the user stops dragging.
// The effect runs on every drag pixel, so the write waits a moment.
func (a *notebookApp) savePaneWidths() {
	sidebar, list := a.sidebarW.Get(), a.noteListW.Get()
	if a.settingsSyncing {
		return
	}
	time.AfterFunc(300*time.Millisecond, func() {
		save := func() {
			if a.sidebarW.Peek() != sidebar || a.noteListW.Peek() != list {
				return // another drag is under way
			}
			a.persistPaneWidths(sidebar, list)
		}
		if ctx := a.ctx; ctx != nil {
			ctx.Post(save)
			return
		}
		save()
	})
}

// persistPaneWidths writes the divider positions to the settings file.
func (a *notebookApp) persistPaneWidths(sidebar, list float32) {
	p := a.workspace.prefs.Peek()
	p.SidebarWidth, p.NoteListWidth = int(sidebar), int(list)
	if err := savePreferences(a.workspace.prefsPath, p); err != nil {
		a.report(err)
		return
	}
	a.workspace.prefs.Set(p)
}
