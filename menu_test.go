package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// findMenuItem finds an item by its label, at any depth: a command may sit in
// a submenu of the menu it is under, as 导出's do.
func findMenuItem(items []*mygo.MenuItem, label string) *mygo.MenuItem {
	for _, item := range items {
		if item.Label == label {
			return item
		}
		if len(item.Submenu) > 0 {
			if found := findMenuItem(item.Submenu, label); found != nil {
				return found
			}
		}
	}
	return nil
}

func TestNativeMenuMatchesCoreMacCommands(t *testing.T) {
	menu := (&notebookApp{}).nativeMenu()
	items := menu.Items()
	for _, label := range []string{"文件", "文件夹", "视图", "格式"} {
		if findMenuItem(items, label) == nil {
			t.Fatalf("missing top-level menu %q", label)
		}
	}

	cases := []struct {
		menu, label, accelerator string
	}{
		{"文件", "新建笔记", "CmdOrCtrl+N"},
		{"文件", "搜索笔记…", "CmdOrCtrl+/"},
		{"文件", "重命名笔记", "CmdOrCtrl+R"},
		{"文件", "在文件管理器中显示", "CmdOrCtrl+Alt+R"},
		{"文件", "重新载入当前笔记", "CmdOrCtrl+Shift+R"},
		{"文件", "导入 Markdown…", ""},
		{"文件", "导入文件夹…", ""},
		{"文件", "导出 HTML…", ""},
		{"文件", "导出图片…", "Ctrl+CmdOrCtrl+I"},
		{"文件", "导出 PDF…", "Ctrl+CmdOrCtrl+P"},
		{"文件", "导出雅记 PPT PDF…", ""},
		{"文件", "移入废纸篓", ""},
		{"文件夹", "新建文件夹…", "CmdOrCtrl+Shift+N"},
		{"视图", "显示或隐藏侧栏", "CmdOrCtrl+1"},
		{"视图", "显示或隐藏笔记列表", "CmdOrCtrl+2"},
		{"视图", "切换所见即所得 / 源码", "CmdOrCtrl+3"},
		{"视图", "演示", "CmdOrCtrl+4"},
		{"视图", "分栏预览", "CmdOrCtrl+\\"},
		{"视图", "大纲目录", "CmdOrCtrl+5"},
		{"视图", "放大", "CmdOrCtrl+Plus"},
		{"视图", "缩小", "CmdOrCtrl+-"},
		{"视图", "实际大小", "CmdOrCtrl+0"},
		{"格式", "加粗", "CmdOrCtrl+B"},
	}
	for _, tc := range cases {
		top := findMenuItem(items, tc.menu)
		if top == nil {
			t.Fatalf("missing %q menu", tc.menu)
		}
		item := findMenuItem(top.Submenu, tc.label)
		if item == nil {
			t.Fatalf("missing %q in %q", tc.label, tc.menu)
		}
		if item.Accelerator != tc.accelerator {
			t.Errorf("%s accelerator = %q, want %q", tc.label, item.Accelerator, tc.accelerator)
		}
		if item.Click == nil {
			t.Errorf("%s has no action", tc.label)
		}
	}
}

// 雅记 ▸ the items the original's apple menu has, in its order, with its
// shortcuts: 关于, 开源许可, 检查更新, 设置…, 全局唤起, the three hide commands,
// 清理未使用的附件 on ⌥⇧⌘⌫, and 退出.
func TestAppMenuMatchesTheOriginalsItems(t *testing.T) {
	a, tt := newUITest(t)
	tt.Frame()
	menu := a.nativeMenu()
	if len(menu.Items()) == 0 {
		t.Fatal("the menu is empty")
	}
	app := menu.Items()[0]
	if app.Role != mygo.RoleAppMenu {
		t.Fatalf("first menu role = %q, want the app menu", app.Role)
	}
	var labels []string
	for _, it := range app.Submenu {
		if it.Type == mygo.MenuItemSeparator {
			continue
		}
		labels = append(labels, it.Label)
	}
	want := []string{"关于雅记", "开源许可", "检查更新", "设置…", "全局唤起雅记", "隐藏雅记", "隐藏其他", "显示全部", "清理未使用的附件", "退出雅记"}
	if strings.Join(labels, "|") != strings.Join(want, "|") {
		t.Fatalf("app menu = %v, want %v", labels, want)
	}
	// The separators stand where the original has them: after 检查更新, after
	// 设置…, after 显示全部.
	var seps []int
	for i, it := range app.Submenu {
		if it.Type == mygo.MenuItemSeparator {
			seps = append(seps, i)
		}
	}
	if len(seps) != 3 || seps[0] != 3 || seps[1] != 5 || seps[2] != 10 {
		t.Fatalf("separators at %v, want 3, 5 and 10", seps)
	}
	for _, tc := range []struct{ label, accel string }{
		{"关于雅记", ""},
		{"开源许可", ""},
		{"检查更新", ""},
		{"设置…", "CmdOrCtrl+,"},
		{"隐藏雅记", "Cmd+H"},
		{"隐藏其他", "Alt+Cmd+H"},
		{"显示全部", ""},
		{"清理未使用的附件", "Alt+Shift+CmdOrCtrl+Backspace"},
		{"退出雅记", "Cmd+Q"},
	} {
		it := findMenuItem(app.Submenu, tc.label)
		if it == nil {
			t.Fatalf("missing %q in the app menu", tc.label)
		}
		if it.Accelerator != tc.accel {
			t.Errorf("%s accelerator = %q, want %q", tc.label, it.Accelerator, tc.accel)
		}
	}
	// What the app itself runs has an action; the hiding and quitting are the
	// system's own commands.
	for _, label := range []string{"关于雅记", "开源许可", "检查更新", "设置…", "全局唤起雅记", "清理未使用的附件"} {
		if it := findMenuItem(app.Submenu, label); it.Click == nil {
			t.Errorf("%s has no action", label)
		}
	}
	// 全局唤起雅记 asks for a key before the setting names one.
	if it := findMenuItem(app.Submenu, "全局唤起雅记"); it.Accelerator != "" {
		t.Errorf("全局唤起雅记 accelerator = %q with no shortcut recorded", it.Accelerator)
	}
	recorded := ui.KeyShortcut{Mods: ui.Alt | ui.Super, Key: ui.KeyM}
	a.workspace.activateShortcut.Set(recorded)
	app = a.nativeMenu().Items()[0]
	if it := findMenuItem(app.Submenu, "全局唤起雅记"); it.Accelerator != recorded.Accelerator() {
		t.Errorf("全局唤起雅记 accelerator = %q, want the recorded %q", it.Accelerator, recorded.Accelerator())
	}
	// 设置… and 清理未使用的附件 left 文件 for the app menu, as the original's
	// have them there only.
	file := findMenuItem(a.nativeMenu().Items(), "文件")
	if findMenuItem(file.Submenu, "设置…") != nil || findMenuItem(file.Submenu, "清理未使用附件…") != nil {
		t.Error("文件 kept a command the app menu now carries")
	}
}

// The three panels the app menu opens: 关于雅记 names the app, 开源许可 lists
// what it carries, 检查更新 names the version.
func TestAppMenuPanelsOpen(t *testing.T) {
	a, tt := newUITest(t)
	tt.Frame()
	a.showAbout()
	tt.Frame()
	if _, ok := tt.Find("雅记 Native"); !ok {
		t.Fatal("关于雅记 shows no name")
	}
	if _, ok := tt.Find("本地优先的 Markdown 笔记"); !ok {
		t.Fatal("关于雅记 shows no description")
	}
	tt.Find("关闭") // the button is there; Escape closes the dialog too
	a.aboutOpen.Set(false)
	tt.Frame()

	a.showLicenses()
	tt.Frame()
	if _, ok := tt.Find("开源许可正文"); !ok {
		t.Fatal("开源许可 shows no text")
	}
	if !strings.Contains(licensesText(), "KaTeX") || !strings.Contains(licensesText(), "MyGo") {
		t.Fatal("the notices miss what the app carries")
	}
	a.licensesOpen.Set(false)
	tt.Frame()

	a.checkForUpdates()
	tt.Frame()
	if _, ok := tt.Find("版本 " + appVersion()); !ok {
		t.Fatal("检查更新 names no version")
	}
	a.updatesOpen.Set(false)
}

func TestNativeMenuDoesNotStealSystemHideShortcut(t *testing.T) {
	menu := (&notebookApp{}).nativeMenu()
	file := findMenuItem(menu.Items(), "文件")
	history := findMenuItem(file.Submenu, "笔记历史…")
	if history == nil || history.Accelerator != "" {
		t.Fatalf("history must not claim macOS's application-hide shortcut: %+v", history)
	}
}

func TestRevealPathInFileManagerRejectsEmptyPath(t *testing.T) {
	err := revealPathInFileManager("")
	if err == nil || !strings.Contains(err.Error(), "没有可在文件管理器中显示的路径") {
		t.Fatalf("empty path error = %v", err)
	}
}

// The menu bar must follow the window: gray out what has nothing to act on,
// and check the view switches that are on.
func TestNativeMenuReflectsWindowState(t *testing.T) {
	a, tt := newUITest(t)
	if !a.flush() {
		t.Fatal(a.status.Peek())
	}
	menu := a.nativeMenu()
	file, view, folders := findMenuItem(menu.Items(), "文件"), findMenuItem(menu.Items(), "视图"), findMenuItem(menu.Items(), "文件夹")
	if file == nil || view == nil || folders == nil {
		t.Fatal("missing top-level menus")
	}
	item := func(top *mygo.MenuItem, label string) *mygo.MenuItem {
		it := findMenuItem(top.Submenu, label)
		if it == nil {
			t.Fatalf("missing %q", label)
		}
		return it
	}
	// A note is open: its commands work, and the rich-text view is checked.
	if item(file, "保存").Disabled {
		t.Error("保存 disabled with a note open")
	}
	if it := item(view, "显示或隐藏侧栏"); it.Type != mygo.MenuItemCheckbox || !it.Checked {
		t.Errorf("sidebar item = %+v, want a checked checkbox", it)
	}
	if it := item(view, "切换所见即所得 / 源码"); !it.Checked || it.Disabled {
		t.Errorf("wysiwyg item = %+v, want checked and enabled", it)
	}
	// The library root is not a folder the folder commands may act on.
	if !item(folders, "重命名文件夹…").Disabled {
		t.Error("folder rename enabled on the library root")
	}

	a.workspace.prefs.Set(preferences{NoteList: false})
	a.current.Set(nil)
	a.sidebarVisible.Set(false)
	menu = a.nativeMenu()
	file, view = findMenuItem(menu.Items(), "文件"), findMenuItem(menu.Items(), "视图")
	_ = tt
	if !item(file, "保存").Disabled || !item(file, "移入废纸篓").Disabled {
		t.Error("note commands stay enabled with no note open")
	}
	if it := item(view, "显示或隐藏侧栏"); it.Checked {
		t.Error("sidebar item checked while the sidebar is hidden")
	}
	if it := item(view, "显示或隐藏笔记列表"); it.Checked {
		t.Error("note list item checked while the list is hidden")
	}
	if it := item(view, "切换所见即所得 / 源码"); !it.Disabled {
		t.Error("wysiwyg item enabled with no note open")
	}
	if it := item(view, "演示"); it.Type != mygo.MenuItemCheckbox {
		t.Errorf("presentation item = %+v, want a checkbox", it)
	}
}
