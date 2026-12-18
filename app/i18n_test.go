package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Every language the settings offer carries the same words: a key missing in
// one of them would show Chinese in the middle of an English window.
func TestLanguageCatalogsCoverTheSameWords(t *testing.T) {
	if len(languages) != 4 {
		t.Fatalf("languages = %v, want the original's four", languages)
	}
	want := len(catalog["English"])
	if want < 60 {
		t.Fatalf("the shell catalog has %d words, too few for the shell and menus", want)
	}
	for _, name := range languages[1:] {
		table := catalog[name]
		if len(table) != want {
			t.Fatalf("%s has %d words, English has %d", name, len(table), want)
		}
		for key := range catalog["English"] {
			if table[key] == "" {
				t.Fatalf("%s is missing %q", name, key)
			}
		}
	}
}

// t() falls back to the simplified Chinese key, so a word the catalog lacks
// never shows as blank or as an identifier.
func TestTranslationFallsBackToTheKey(t *testing.T) {
	setLanguage("简体中文")
	t.Cleanup(func() { setLanguage("简体中文") })
	if got := tr("新建笔记"); got != "新建笔记" {
		t.Fatalf("简体中文 新建笔记 = %q", got)
	}
	setLanguage("English")
	if got := tr("新建笔记"); got != "New Note" {
		t.Fatalf("English 新建笔记 = %q, want New Note", got)
	}
	if got := tr("这句没有翻译"); got != "这句没有翻译" {
		t.Fatalf("a missing word = %q, want the key back", got)
	}
	setLanguage("日本語")
	if got := tr("视图"); got != "表示" {
		t.Fatalf("日本語 视图 = %q, want 表示", got)
	}
	setLanguage("繁體中文")
	if got := tr("废纸篓"); got != "垃圾桶" {
		t.Fatalf("繁體中文 废纸篓 = %q, want 垃圾桶", got)
	}
}

// Choosing English in the panel turns the shell's own labels English: the
// sidebar's rows, the note list's search field and the menu bar.
func TestLanguageSwitchTranslatesTheShell(t *testing.T) {
	a, tt := newUITest(t)
	path := filepath.Join(t.TempDir(), "preferences.json")
	a.workspace.prefsPath = path
	if err := savePreferences(path, a.workspace.prefs.Peek()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("全部"); !ok {
		t.Fatal("简体中文 lost the sidebar's 全部")
	}

	// Changing it in the panel is what saves it; the main window then redraws
	// with the new words.
	settings := ui.NewTester(a.settingsWindowView, 568, 520)
	settings.Frame()
	a.workspace.language.Set("English")
	settings.Frame()
	tt.Frame()
	if _, ok := tt.Find("All Notes"); !ok {
		t.Fatal("English did not translate the sidebar's 全部")
	}
	if _, ok := tt.Find("Trash"); !ok {
		t.Fatal("English did not translate 废纸篓")
	}
	if _, ok := tt.Find("搜索笔记"); ok {
		t.Fatal("the search field kept its Chinese label")
	}
	items := a.nativeMenu().Items()
	if findMenuItem(items, "View") == nil {
		t.Fatal("the 视图 menu is not View in English")
	}
	saved, err := loadPreferences(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if saved.Language != "English" {
		t.Fatalf("language = %q after choosing English", saved.Language)
	}

	// Back to Chinese, and a file with an unknown language keeps it.
	a.workspace.language.Set("简体中文")
	tt.Frame()
	if _, ok := tt.Find("全部"); !ok {
		t.Fatal("switching back did not restore 全部")
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := savePreferences(bad, preferences{FontSize: 16, LineHeight: 1.3, Language: "Klingon"}); err != nil {
		t.Fatalf("save bad: %v", err)
	}
	if p, err := loadPreferences(bad); err != nil || p.Language != "简体中文" {
		t.Fatalf("unknown language came back as %q, %v", p.Language, err)
	}
}

// The settings page offers exactly the original's four languages.
func TestSettingsOfferFourLanguages(t *testing.T) {
	a, _ := newUITest(t)
	tt := ui.NewTester(a.settingsWindowView, 568, 520)
	tt.Frame()
	if _, ok := tt.Find("语言"); !ok {
		t.Fatal("the settings page has no 语言 row")
	}
	// The select is built from the same list the catalog is keyed by.
	for _, name := range languages {
		if name != "简体中文" && catalog[name] == nil {
			t.Fatalf("语言 offers %q without a catalog", name)
		}
	}
}

// The settings panel follows the interface language while preferences.json
// keeps the original's words: the popup reads Light, the file keeps 浅色.
func TestSettingsPanelFollowsTheLanguageButKeepsStoredWords(t *testing.T) {
	a, _ := newUITest(t)
	a.workspace.prefsPath = filepath.Join(t.TempDir(), "preferences.json")
	setLanguage("English")
	t.Cleanup(func() { setLanguage("简体中文") })
	tt := ui.NewTester(a.settingsWindowView, 568, 520)
	tt.Frame()
	for _, label := range []string{"General", "Appearance", "Language", "Paper", "Settings section"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("the English panel has no %q", label)
		}
	}
	for _, zh := range []string{"外观", "皮肤"} {
		if _, ok := tt.Find(zh); ok {
			t.Fatalf("the English panel still shows %q", zh)
		}
	}
	// Opening the panel must not rewrite a stored word into its label.
	if got := a.workspace.appearance.Peek(); got != "跟随系统" && got != "浅色" && got != "深色" {
		t.Fatalf("appearance became %q", got)
	}
	if got := a.workspace.skin.Peek(); got != "纸色" && got != "磨砂" {
		t.Fatalf("skin became %q", got)
	}
}

// A stored word shows translated, an unknown value shows as it is, and the
// popup never writes a label back into preferences.
func TestStoredOptionWordsMapBothWays(t *testing.T) {
	t.Cleanup(func() { setLanguage("简体中文") })
	opts := []string{"跟随系统", "浅色", "深色"}
	setLanguage("简体中文")
	if got := wordsOf("浅色", opts); got != "浅色" {
		t.Fatalf("简体中文 浅色 = %q", got)
	}
	setLanguage("English")
	if got := wordsOf("浅色", opts); got != "Light" {
		t.Fatalf("English 浅色 = %q, want Light", got)
	}
	setLanguage("日本語")
	if got := wordsOf("深色", opts); got != "ダーク" {
		t.Fatalf("日本語 深色 = %q", got)
	}
	// A value the popup does not offer keeps its own text, so the effect above
	// can never match it back to an option.
	if got := wordsOf("900px", []string{"800px", "1000px"}); got != "900px" {
		t.Fatalf("unknown value = %q", got)
	}
	setLanguage("English")
	for _, o := range opts {
		if tr(o) == o {
			t.Fatalf("English left %q untranslated", o)
		}
	}
}

// A status line follows the language whether it is one fixed sentence or a
// sentence in front of a path, a count or an error; anything else — a path, an
// error's own words — is left alone.
func TestStatusLinesFollowTheLanguage(t *testing.T) {
	setLanguage("English")
	t.Cleanup(func() { setLanguage("简体中文") })
	cases := map[string]string{
		"正在保存…":                  "Saving…",
		"已保存 · 12:03":            "Saved · 12:03",
		"已导出：/tmp/x.md":          "Exported: /tmp/x.md",
		"操作失败：permission denied": "Failed: permission denied",
		"已固定：工作/甲.md":            "Pinned: 工作/甲.md",
		"这条不是我们的":                "这条不是我们的",
		"":                       "",
	}
	for zh, want := range cases {
		if got := trStatus(zh); got != want {
			t.Fatalf("trStatus(%q) = %q, want %q", zh, got, want)
		}
	}
	if got := trf("取到 %d 个模型", 3); got != "Fetched 3 models" {
		t.Fatalf("trf = %q", got)
	}
	// Chinese keeps every line as it is.
	setLanguage("简体中文")
	if got := trStatus("已保存 · 12:03"); got != "已保存 · 12:03" {
		t.Fatalf("简体中文 rewrote %q", got)
	}
	if got := trf("已连接，回了一句 %d 个字", 7); got != "已连接，回了一句 7 个字" {
		t.Fatalf("简体中文 trf = %q", got)
	}
}

// The AI page, the chat drawer and the result card show their own words in the
// chosen language.
func TestAIPanelsFollowTheLanguage(t *testing.T) {
	a, _ := newUITest(t)
	setLanguage("English")
	t.Cleanup(func() { setLanguage("简体中文") })
	a.workspace.settingsTab.Set(3)
	tt := ui.NewTester(a.settingsWindowView, 568, 560)
	tt.Frame()
	for _, label := range []string{"Enable AI actions", "Continue as you write", "Image model", "Providers and models", "Add provider", "Chat model", "Test"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("the English AI page has no %q", label)
		}
	}
}

// The chat drawer and the result card read in the chosen language too.
func TestAIChatDrawerFollowsTheLanguage(t *testing.T) {
	a, _ := newUITest(t)
	setLanguage("English")
	t.Cleanup(func() { setLanguage("简体中文") })
	// The pane is a window of its own beside the note window: its body is what
	// reads the language, not the note window's columns.
	tt := ui.NewTester(a.aiChatWindowView, aiChatWidth+aiPaneOverlap+2*aiPaneFrame, 700+2*aiPaneFrame)
	tt.Frame()
	for _, label := range []string{"AI chat panel", "AI conversation", "New chat", "Send", "AI input", "What can I do for you", "Summarize this note", "Continue writing", "Make it tighter", "Only this note is sent to your model"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("the English drawer has no %q", label)
		}
	}
	if _, ok := tt.Find("发送"); ok {
		t.Fatal("the English drawer still shows 发送")
	}
	// The empty hint and the status line come from the same catalog.
	if got := trStatus("正在回答…"); got != "Answering…" {
		t.Fatalf("drawer status = %q", got)
	}
}
