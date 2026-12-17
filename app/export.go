package main

import (
	"encoding/base64"
	"html"
	"path/filepath"
	"regexp"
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

// exportHTMLDocument wraps a note's Markdown in a standalone HTML page. The
// body is the reading page's own document model (real tables, code blocks,
// Mermaid fences and TeX source), and the scripts the page needs — KaTeX for
// formulas and Mermaid for diagrams — are inlined from the embedded bundle, so
// the file needs no server or network.
func exportHTMLDocument(title, raw string) string {
	_, body := splitFrontmatter(raw)
	content := markdownPage(body)
	needMath := exportMathRef.MatchString(body)
	needMermaid := strings.Contains(content, `class="language-mermaid"`)
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"zh\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>" + html.EscapeString(title) + "</title>\n<style>\n")
	b.WriteString(exportHTMLStyle)
	if needMath {
		b.WriteString(inlineKaTeXCSS())
	}
	b.WriteString("</style>\n</head>\n<body>\n<article>\n")
	b.WriteString(content)
	b.WriteString("\n</article>\n")
	if needMath || needMermaid {
		b.WriteString("<script>\n")
		if needMath {
			b.WriteString(inlineRenderScript("katex.min.js"))
			b.WriteString(inlineRenderScript("mhchem.min.js"))
			b.WriteString(inlineRenderScript("auto-render.min.js"))
		}
		if needMermaid {
			b.WriteString(inlineRenderScript("mermaid.min.js"))
		}
		b.WriteString("</script>\n<script>\n")
		b.WriteString(exportRenderScript)
		b.WriteString("\n</script>\n")
	}
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

// exportMathRef matches a TeX formula in Markdown source: $$…$$ or $…$.
var exportMathRef = regexp.MustCompile(`(?s)\$\$.*?\$\$|\$[^$\n]+\$`)

// exportFontURL matches a KaTeX CSS font reference.
var exportFontURL = regexp.MustCompile(`url\(fonts/([^)]+)\)`)

// exportFontFallbacks strips the woff and ttf fallbacks KaTeX lists after its
// woff2 files: only the woff2 files ship with the app.
var exportFontFallbacks = regexp.MustCompile(`,url\(fonts/[^)]+\) format\("[^"]*"\)`)

// inlineKaTeXCSS returns KaTeX's stylesheet with its woff2 fonts as data URIs.
func inlineKaTeXCSS() string {
	b, err := renderAssets.ReadFile("web/miaoyan/css/katex.min.css")
	if err != nil {
		return ""
	}
	css := exportFontFallbacks.ReplaceAllString(string(b), "")
	css = exportFontURL.ReplaceAllStringFunc(css, func(m string) string {
		name := exportFontURL.FindStringSubmatch(m)[1]
		if !strings.HasSuffix(name, ".woff2") {
			return m
		}
		font, err := renderAssets.ReadFile("web/miaoyan/css/fonts/" + name)
		if err != nil {
			return m
		}
		return "url(data:font/woff2;base64," + base64.StdEncoding.EncodeToString(font) + ")"
	})
	return "/* KaTeX */\n" + css + "\n"
}

// inlineRenderScript reads one of the embedded page scripts, escaped so the
// closing script tag inside a string cannot end the exported page's script.
func inlineRenderScript(name string) string {
	b, err := renderAssets.ReadFile("web/miaoyan/js/" + name)
	if err != nil {
		return ""
	}
	return strings.ReplaceAll(string(b), "</script", `\x3c/script`) + "\n"
}

// exportRenderScript draws the exported note's Mermaid diagrams and TeX
// formulas once the page has loaded.
const exportRenderScript = `document.addEventListener('DOMContentLoaded', function () {
  if (window.mermaid) {
    var blocks = Array.prototype.slice.call(document.querySelectorAll('pre code.language-mermaid'));
    blocks.forEach(function (code) {
      var pre = code.parentElement;
      var box = document.createElement('div');
      box.className = 'mermaid';
      box.textContent = code.textContent;
      pre.parentNode.replaceChild(box, pre);
    });
    if (blocks.length) {
      mermaid.initialize({
        startOnLoad: false,
        securityLevel: 'loose',
        theme: window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'default'
      });
      mermaid.run({ nodes: document.querySelectorAll('.mermaid') });
    }
  }
  if (window.renderMathInElement) {
    renderMathInElement(document.body, {
      delimiters: [
        { left: '$$', right: '$$', display: true },
        { left: '\\[', right: '\\]', display: true },
        { left: '$', right: '$', display: false },
        { left: '\\(', right: '\\)', display: false }
      ],
      throwOnError: false
    });
  }
});`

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
pre code{white-space:pre}
.mermaid{display:flex;justify-content:center;margin:1.2em 0;overflow-x:auto}
.katex-display{overflow-x:auto;overflow-y:hidden;margin:1em 0}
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
