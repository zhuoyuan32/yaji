package main

import (
	"html"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/richtext"
)

func exportBody(raw string, plain bool) string {
	if !plain {
		return raw
	}
	_, body := splitFrontmatter(raw)
	return richtext.ParseMarkdown(body).PlainText() + "\n"
}
func exportFile(path, body string) error { return writeExclusive(path, []byte(body), 0644) }

func (a *notebookApp) exportNote(plain bool) {
	if a.busy.Peek() || !a.flush() {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	ext, title := "md", "导出 Markdown"
	if plain {
		ext, title = "txt", "导出纯文本"
	}
	body := exportBody(n.body(), plain)
	name := strings.TrimSuffix(filepath.Base(n.path), filepath.Ext(n.path)) + "-导出." + ext
	a.runIO(func() (func(), error) {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, Title: title, DefaultPath: name, Message: "请选择新文件名；导出不会覆盖已有文件。", CreateDirectories: true, Filters: []mygo.FileFilter{{Name: title, Extensions: []string{ext}}}})
		if err != nil || path == "" {
			return nil, err
		}
		if err = exportFile(path, body); err != nil {
			return nil, err
		}
		return func() { a.status.Set("已导出：" + path) }, nil
	})
}

// exportHTMLDocument wraps a note's Markdown in a standalone HTML page: no
// script, no external file, the same typography the preview reads with. The
// original prints its webview's HTML; this version builds the page from the
// Markdown itself, so it works without a renderer.
func exportHTMLDocument(title, raw string) string {
	_, body := splitFrontmatter(raw)
	// The renderer leads with its own charset meta; the page's head has one.
	rendered := strings.TrimPrefix(richtext.ParseMarkdown(body).HTML(), `<meta charset="utf-8">`)
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"zh\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>" + html.EscapeString(title) + "</title>\n<style>\n")
	b.WriteString(exportHTMLStyle)
	b.WriteString("</style>\n</head>\n<body>\n<article>\n")
	b.WriteString(rendered)
	b.WriteString("\n</article>\n</body>\n</html>\n")
	return b.String()
}

// exportHTMLStyle is the page's looks, following the preview: the brand green
// for links and markers, the reading measure the app uses, and a light and a
// dark palette behind prefers-color-scheme.
const exportHTMLStyle = `:root{--ink:#363433;--quiet:#82827F;--page:#FFFFFF;--green:#28785A;--rule:#E3E2DC}
@media (prefers-color-scheme:dark){:root{--ink:#F2F0EA;--quiet:#A8A6A0;--page:#1E1D1B;--green:#54C59F;--rule:#302F2D}}
html{background:var(--page)}
body{margin:0;padding:56px 24px 96px;color:var(--ink);
  font-family:"TsangerJinKai02","Songti SC",-apple-system,"PingFang SC",serif;
  font-size:16px;line-height:1.6;-webkit-font-smoothing:antialiased}
article{max-width:760px;margin:0 auto}
h1,h2,h3,h4,h5,h6{line-height:1.3;margin:1.6em 0 .6em}
h1{font-size:2em}h2{font-size:1.6em}h3{font-size:1.3em}
p{margin:.85em 0}
a{color:var(--green)}
blockquote{margin:1em 0;padding:.2em 0 .2em 1em;border-left:3px solid var(--rule);color:var(--quiet)}
code{font-family:"SF Mono",Menlo,monospace;font-size:.92em;background:rgba(127,127,127,.12);
  padding:.15em .35em;border-radius:4px}
pre{background:rgba(127,127,127,.12);padding:12px 14px;border-radius:8px;overflow:auto}
pre code{background:none;padding:0}
ul,ol{padding-left:1.4em;margin:.85em 0}
li{margin:.3em 0}
hr{border:0;border-top:1px solid var(--rule);margin:2em 0}
table{border-collapse:collapse;margin:1em 0}
th,td{border:1px solid var(--rule);padding:6px 10px}
img{max-width:100%}
input[type=checkbox]{margin-right:.5em}
`

// exportNoteHTML is File ▸ Export ▸ HTML.
func (a *notebookApp) exportNoteHTML() {
	if a.busy.Peek() || !a.flush() {
		return
	}
	n := a.current.Peek()
	if n == nil {
		return
	}
	title := noteTitleOf(n.path)
	page := exportHTMLDocument(title, n.body())
	name := title + "-导出.html"
	a.runIO(func() (func(), error) {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: a.win, Title: tr("导出 HTML"), DefaultPath: name,
			Message: tr("请选择新文件名；导出不会覆盖已有文件。"), CreateDirectories: true,
			Filters: []mygo.FileFilter{{Name: "HTML", Extensions: []string{"html"}}},
		})
		if err != nil || path == "" {
			return nil, err
		}
		if err = exportFile(path, page); err != nil {
			return nil, err
		}
		return func() { a.status.Set("已导出：" + path) }, nil
	})
}
