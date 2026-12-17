package main

import (
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// The three panels the app menu opens, as the original's 关于妙言, 开源许可 and
// 检查更新 do: what this app is, the notices of the software it carries, and
// where an update would come from.

// appVersion is the version the two panels name: the one the build stamped
// in, or 开发构建 for a bare `go build`, which has none.
func appVersion() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return tr("开发构建")
}

// licensesText is assets/licenses.md: the notices of the Go modules the
// program links and of the pages of web/miaoyan it shows, read once.
var licensesText = sync.OnceValue(func() string {
	b, err := artwork.ReadFile("assets/licenses.md")
	if err != nil {
		return ""
	}
	return string(b)
})

func (a *notebookApp) showAbout() {
	a.aboutOpen.Set(true)
}

func (a *notebookApp) showLicenses() {
	a.licensesOpen.Set(true)
}

// checkForUpdates names the version this build is. There is no update server
// to ask: a build is replaced by installing the newer one, and the panel says
// so rather than claiming to have looked.
func (a *notebookApp) checkForUpdates() {
	a.updatesOpen.Set(true)
}

func (a *notebookApp) aboutDialog() {
	if a.aboutOpen == nil {
		return
	}
	ui.Dialog(a.aboutOpen, func(panel ui.Element) {
		panel.Label("关于雅记面板").Style(
			s.Width(320), s.Padding(28), s.Gap(8), s.Align(s.Center),
			s.Background(white), s.TextColor(ink), s.Font(windowFontOf(a.workspace.prefs.Get())),
		)
		ui.Image(appIcon).Style(s.Width(96), s.Height(96))
		ui.Text("雅记 Native").Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text(tr("版本") + " " + appVersion()).Style(muted)
		ui.Text(tr("本地优先的 Markdown 笔记")).Style(muted)
		ui.Button(tr("关闭")).OnClick(func() { a.aboutOpen.Set(false) }).Style(
			s.MinWidth(88), s.MinHeight(32), s.Radius(8), s.FontSize(13), s.Margin(4, 0, 0, 0),
			s.Background(settingsFillLight), s.BorderWidth(0), s.TextColor(ink))
	})
}

func (a *notebookApp) licensesDialog() {
	if a.licensesOpen == nil {
		return
	}
	ui.Dialog(a.licensesOpen, func(panel ui.Element) {
		panel.Label("开源许可面板").Style(
			s.Width(680), s.Height(600), s.Padding(22), s.Gap(12),
			s.Background(white), s.TextColor(ink), s.Font(windowFontOf(a.workspace.prefs.Get())),
		)
		ui.Text(tr("开源许可")).Style(s.FontSize(20), s.FontWeight(s.Bold))
		doc := richtext.NewDocument(richtext.ParseMarkdown(licensesText()))
		richtext.EditorBase(doc, richtext.EditorOptions{
			Label: "开源许可正文", ReadOnly: true, Font: appFont, FontSize: 13, LineHeight: 1.45,
			Theme: textTheme(richtext.Theme{Text: bodyInk, Link: linkInk, Checkbox: green, Highlight: markFill, ParagraphSpacing: .5}),
		}).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(white), s.TextColor(bodyInk))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			ui.Button(tr("关闭")).OnClick(func() { a.licensesOpen.Set(false) }).Style(
				s.MinWidth(88), s.MinHeight(32), s.Radius(8), s.FontSize(13),
				s.Background(settingsFillLight), s.BorderWidth(0), s.TextColor(ink))
		})
	})
}

func (a *notebookApp) updatesDialog() {
	if a.updatesOpen == nil {
		return
	}
	ui.Dialog(a.updatesOpen, func(panel ui.Element) {
		panel.Label("检查更新面板").Style(
			s.Width(440), s.Padding(24), s.Gap(14),
			s.Background(white), s.TextColor(ink), s.Font(windowFontOf(a.workspace.prefs.Get())),
		)
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Image(appIcon).Style(s.Width(48), s.Height(48))
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text("雅记 Native").Style(s.FontSize(17), s.FontWeight(s.Bold))
				ui.Text(tr("版本") + " " + appVersion()).Style(muted)
			})
		})
		ui.Text(tr("此构建不连接更新服务器；要更新，请用新构建替换「应用程序」里的雅记 Native。")).
			Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(bodyInk))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			ui.Button(tr("关闭")).OnClick(func() { a.updatesOpen.Set(false) }).Style(
				s.MinWidth(88), s.MinHeight(32), s.Radius(8), s.FontSize(13),
				s.Background(settingsFillLight), s.BorderWidth(0), s.TextColor(ink))
		})
	})
}
