package main

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// The shell's colors, following the window's appearance the way the original's
// Theme.swift does: every token is a pair, painted light or dark as the window
// shows. The values are the original's `dynamic(light, dark)` calls, and the
// surfaces pair up with mainBackground.colorset (white / #1E1D1B).
var (
	// paper is the page every column sits on (Theme.paper), and ink its text
	// in the three of Kami's warm greys (Theme.Ink).
	paper     = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#1E1D1B"))
	ink       = s.LightDark(s.Hex("#363433"), s.Hex("#F2F0EA"))
	inkSoft   = s.LightDark(s.Hex("#504E49"), s.Hex("#B5B1A7"))
	inkQuiet  = s.LightDark(s.Hex("#6B6A64"), s.Hex("#8E8B83"))
	brandInk  = s.LightDark(s.Hex("#28785A"), s.Hex("#54C59F"))
	paperEdge = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#2A2926"))
)

// The column divider, the selection plate and the hover plates: the original's
// columnHairline, sand and the paper's hover tone.
var (
	selection = s.LightDark(s.Hex("#E8E6DC"), s.Hex("#302F2D"))
	lineColor = s.LightDark(s.Hex("#1F1E1C").Alpha(.16), s.Hex("#FFFFFF").Alpha(.14))
	hoverFill = s.LightDark(s.Hex("#F2F1ED"), s.Hex("#FFFFFF").Alpha(.07))
	pressFill = s.LightDark(s.Hex("#E6E4DC"), s.Hex("#FFFFFF").Alpha(.10))
	// markFill is behind a note's `==highlight==`. The reading page's dark plate
	// is rgba(218,174,118,.25) over the dark page, and the editor's wants to be
	// the same: its own default is a light yellow at .85 in both appearances,
	// which puts the dark appearance's light ink on a light plate.
	markFill = s.LightDark(s.Hex("#F7E7B6").Alpha(.85), s.Hex("#DAAE76").Alpha(.25))
)

func init() {
	// MyGo paints a split's divider with the palette's border, and the app never
	// chooses one: the default is a rule dark enough to read as a line between
	// the columns. The columns are white on white, so the divider is the only
	// thing that tells them apart — it wants to be a hairline you have to look
	// for, not a rule (the palette's default reads about 16 levels darker than
	// the paper it sits on).
	s.Palette.Border = s.LightDark(s.Hex("#1F1E1C").Alpha(.035), s.Hex("#FFFFFF").Alpha(.04))
}

// The colours the text itself carries, the original editor's palette: Kaku's
// purple for a title, teal for a link, gold for bold and code within a line,
// and the quiet warm grey for the punctuation, the markers of a list and the
// bar along a quotation (Theme.swift's title/link/html/list assets, and
// NotesTextProcessor's syntaxColor). The reading page's CSS carries the same
// ones (--title-ink, --link-ink, --gold-ink, --marker-color, --quote-bar).
var (
	titleInk    = s.LightDark(s.Hex("#5E3DB3"), s.Hex("#8E6AD9"))
	linkInk     = s.LightDark(s.Hex("#24837B"), s.Hex("#58D8AD"))
	goldInk     = s.LightDark(s.Hex("#9A7400"), s.Hex("#DAAE76"))
	markerInk   = s.LightDark(s.Hex("#7A7872"), s.Hex("#8E8B83"))
	quoteBarInk = s.LightDark(s.Hex("#DDD9CD"), s.Hex("#4A4843"))
)

// textTheme gives a body text theme the colours above: a heading in the title
// purple, the markers of a list and the bar along a quotation in the quiet
// grey, and code within a line in gold, so that the editor, the reading page
// and a deck read alike.
func textTheme(th richtext.Theme) *richtext.Theme {
	for i := range th.Headings {
		th.Headings[i].Color = titleInk
	}
	th.Marker = markerInk
	th.Code = goldInk
	th.QuoteBar = quoteBarInk
	if !th.Link.IsSet() {
		th.Link = linkInk
	}
	if !th.QuoteText.IsSet() {
		th.QuoteText = inkQuiet
	}
	return &th
}

// Settings' fills and rules (Theme.Settings).
var (
	settingsFillLight = s.LightDark(s.Hex("#EFEEE9"), s.Hex("#FFFFFF").Alpha(.07))
	settingsRule      = s.LightDark(s.Hex("#141413").Alpha(.065), s.Hex("#F2F0EA").Alpha(.065))
	settingsRuleDeep  = s.LightDark(s.Hex("#141413").Alpha(.12), s.Hex("#F2F0EA").Alpha(.12))
	settingsInkStrong = s.LightDark(s.Hex("#2B2A28"), s.Hex("#F2F0EA"))
	settingsBlue      = s.LightDark(s.Hex("#0A7AFF"), s.Hex("#4C9AFF"))
	settingsBluePress = s.LightDark(s.Hex("#0A6BE0"), s.Hex("#3B86E6"))
	switchOffFill     = s.LightDark(s.Hex("#E3E2DC"), s.Hex("#FFFFFF").Alpha(.16))
	rowHover          = s.LightDark(s.Hex("#F4F3EF"), s.Hex("#FFFFFF").Alpha(.06))
)

// The card wall and the floating panels: cards are the lightest surface in
// light and the raised one in dark, as the original's gallery cards are.
var (
	cardFace   = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#262523"))
	cardEdge   = s.LightDark(s.Hex("#E1E1E1").Alpha(.8), s.Hex("#FFFFFF").Alpha(.09))
	cardShadow = s.LightDark(s.Hex("#000000").Alpha(.06), s.Hex("#000000").Alpha(.30))
	cardTitle  = s.LightDark(s.Hex("#55534F"), s.Hex("#D8D5CE"))
	cardMeta   = s.LightDark(s.Hex("#77766F"), s.Hex("#96938B"))
	cardInk    = s.LightDark(s.Hex("#2B2D2F"), s.Hex("#EDEBE5"))
	trashPaper = s.LightDark(s.Hex("#F6F6F6"), s.Hex("#232220"))
	trashEdge  = s.LightDark(s.Hex("#D9D9D9").Alpha(.9), s.Hex("#FFFFFF").Alpha(.10))
	trashLine  = s.LightDark(s.Hex("#B9B6AF").Alpha(.35), s.Hex("#FFFFFF").Alpha(.14))
	panelFill  = s.LightDark(s.Hex("#FBFAF6"), s.Hex("#252422"))
	toastFill  = s.LightDark(s.Hex("#2B2A28").Alpha(.95), s.Hex("#EDEBE5").Alpha(.95))
	toastInk   = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#1E1D1B"))
	chatFill   = s.LightDark(s.Hex("#F4F3EE"), s.Hex("#2A2926"))
	chatUser   = s.LightDark(s.Hex("#E3EFE8"), s.Hex("#27423A"))
	// The folder card's paper stack: a gradient body and up to three sheets.
	folderTop    = s.LightDark(s.Hex("#E5E5E5"), s.Hex("#2C2B28"))
	folderBottom = s.LightDark(s.Hex("#E8E8E8"), s.Hex("#302F2C"))
	folderEdge   = s.LightDark(s.Hex("#E0E0E0").Alpha(.65), s.Hex("#FFFFFF").Alpha(.10))
	// The pocket is a thin frosted film folded up in front of the papers: the
	// folder's own body shows through it, which is what makes it read as a
	// pocket rather than a second card laid on top.
	flapTop    = s.LightDark(s.Hex("#FBFBFB").Alpha(.52), s.Hex("#3B3A36").Alpha(.58))
	flapBottom = s.LightDark(s.Hex("#F6F6F6").Alpha(.68), s.Hex("#42413D").Alpha(.72))
	flapGlint  = s.LightDark(s.Hex("#FFFFFF").Alpha(.70), s.Hex("#FFFFFF").Alpha(.10))
	sheetShade = s.LightDark(s.Hex("#EFEFEF"), s.Hex("#2F2E2B"))
	// The front paper's lower end, the part that tucks in under the pocket: it
	// stays white so its edge and rounded corners show through the film.
	sheetTuck   = s.LightDark(s.Hex("#FCFCFC"), s.Hex("#43423E"))
	flapEdge    = s.LightDark(s.Hex("#E5E5E5").Alpha(.75), s.Hex("#FFFFFF").Alpha(.10))
	cardBodyInk = s.LightDark(s.Hex("#4C4E50"), s.Hex("#C4C1BB"))
	// sheets are the three folder sheets, back to front.
	sheetBack   = s.LightDark(s.Hex("#F1F1F1"), s.Hex("#33322F"))
	sheetMid    = s.LightDark(s.Hex("#F6F6F6"), s.Hex("#383734"))
	sheetFront  = s.LightDark(s.Hex("#FAFAFA"), s.Hex("#3C3B37"))
	findFieldBg = s.LightDark(s.Hex("#EFEEE9"), s.Hex("#FFFFFF").Alpha(.07))
)

// The frosted skin's numbers: in light a soft cool-grey stack with a faint warm
// blush low down; in dark the neutral charcoal surfaces sampled from the
// reference window — a near-black page, a slightly lighter sidebar and a
// mid-grey selection.
var (
	frostedPage = s.LightDark(s.Hex("#FAFBFD"), s.Hex("#111113"))
	// frostedNoteListPage is the separate note-list panel in the frosted skin:
	// slightly lighter than the content page in dark, slightly cooler in light.
	frostedNoteListPage = s.LightDark(s.Hex("#F4F5F8"), s.Hex("#18181A"))
	// frostedSand is the frosted skin's selection plate: light is
	// sidebarSelectionBackgroundColor, dark a neutral translucent grey.
	frostedSand = s.LightDark(s.Hex("#8993A4").Alpha(.20), s.Hex("#FFFFFF").Alpha(.07))
	// The AI chat pane follows the original: in the frosted skin it takes the
	// sidebar's fallback surface and a vertical gradient hairline on its left
	// edge; in the paper skin it is the page itself.
	aiPaneFill      = s.LightDark(s.Hex("#D8DBE1"), s.Hex("#28282B"))
	aiPaneCardFill  = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#36383F"))
	aiPaneCardPaper = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#2B2A26"))
	aiPaneHairline  = s.LightDark(s.Hex("#26303F").Alpha(.08), s.Hex("#E4E8F0").Alpha(.08))
	aiChipFill      = s.LightDark(s.Hex("#141413").Alpha(.07), s.Hex("#FFFFFF").Alpha(.09))
	aiChipHover     = s.LightDark(s.Hex("#141413").Alpha(.13), s.Hex("#FFFFFF").Alpha(.14))
	aiUserBubble    = s.LightDark(s.Hex("#E8E6DC"), s.Hex("#FFFFFF").Alpha(.08))
	chatPaneFill    = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#2B2A26"))
	chatPaneEdge    = s.LightDark(s.Hex("#000000").Alpha(.10), s.Hex("#FFFFFF").Alpha(.12))
	chatPaneShadow  = s.LightDark(s.Hex("#000000").Alpha(.14), s.Hex("#000000").Alpha(.40))
)

// frostedLightStops is the light frosted sidebar's vertical gradient: cool
// grey-blue at the top, a soft ink-green glow around three quarters down, then
// cooling toward the bottom.
var frostedLightStops = []ui.GradientStop{
	{Color: s.Hex("#E7EAEF"), At: 0},
	{Color: s.Hex("#EAECF0"), At: .11},
	{Color: s.Hex("#ECEDF0"), At: .25},
	{Color: s.Hex("#EDEEEF"), At: .38},
	{Color: s.Hex("#EDF0EE"), At: .55},
	{Color: s.Hex("#E8F0EB"), At: .66},
	{Color: s.Hex("#E1EFE8"), At: .74},
	{Color: s.Hex("#E7F0EB"), At: .82},
	{Color: s.Hex("#EAEDEC"), At: .90},
	{Color: s.Hex("#E4E6EC"), At: 1},
}

// frostedDarkStops is the dark frosted sidebar's vertical gradient: cool grey
// at the top, blending into the brand ink-green (#28785A) around three quarters
// down, then darkening toward the bottom.
var frostedDarkStops = []ui.GradientStop{
	{Color: s.Hex("#1F2229"), At: 0},
	{Color: s.Hex("#22242A"), At: .11},
	{Color: s.Hex("#24262A"), At: .25},
	{Color: s.Hex("#26282B"), At: .38},
	{Color: s.Hex("#272A2C"), At: .55},
	{Color: s.Hex("#27332F"), At: .66},
	{Color: s.Hex("#273A33"), At: .74},
	{Color: s.Hex("#26332F"), At: .82},
	{Color: s.Hex("#232A2B"), At: .90},
	{Color: s.Hex("#1D2026"), At: 1},
}

// frostedCard* describe the frosted content pane: the rounded panel to the
// right of the sidebar, inset from the window's top, right and bottom edges,
// with the sidebar gradient showing in the gap around it.
var (
	frostedCardEdge           = s.LightDark(s.Hex("#DADDE4"), s.Hex("#272A2D"))
	frostedCardRadius float32 = 10
	frostedCardInset  float32 = 5
)

// drawShellBackdrop paints the frosted sidebar gradient behind the whole
// window: the sidebar shows it directly, and it fills the gap around the inset
// content pane, in both appearances.
func (a *notebookApp) drawShellBackdrop(p *ui.Painter, r ui.Rect) {
	if !a.frosted() {
		return
	}
	stops := frostedDarkStops
	if !a.pageIsDark() {
		stops = frostedLightStops
	}
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: stops}, 0)
}

// frosted reports whether the settings ask for the frosted glass skin.
func (a *notebookApp) frosted() bool { return a.workspace.skin.Get() == "磨砂" }

// pageFill is Paper's page, or the frosted skin's slightly grey one; the window
// itself is transparent under it so the sidebar's material shows through.
func (a *notebookApp) pageFill() s.Color {
	if a.frosted() {
		return frostedPage
	}
	return paper
}

// shellFill is what the window paints behind its columns: nothing when frosted,
// so the material shows through the sidebar.
func (a *notebookApp) shellFill() s.Color {
	if a.frosted() {
		return s.Transparent
	}
	return paper
}

// sidebarFill is the sidebar's own background: transparent when frosted, where
// the window backdrop shows the sidebar gradient instead.
func (a *notebookApp) sidebarFill() s.Color {
	if a.frosted() {
		return s.Transparent
	}
	return paper
}

// noteListFill is the note-list column's background: the frosted skin's own
// raised tint when it stands as its own panel, paper otherwise.
func (a *notebookApp) noteListFill() s.Color {
	if a.frosted() {
		return frostedNoteListPage
	}
	return paper
}

// selectionFill is a row's selection plate: the paper skin's sand, or the
// frosted skin's translucent grey-blue plate over the material.
func (a *notebookApp) selectionFill() s.Color {
	if a.frosted() {
		return frostedSand
	}
	return selection
}

// applySkin gives the window the look the skin asks for: Paper is opaque paper
// everywhere, 磨砂 puts the sidebar's material behind a transparent window, as
// the original's NSVisualEffectView sidebar does.
func (a *notebookApp) applySkin() {
	if a.win == nil {
		return
	}
	if a.frosted() {
		a.win.SetVibrancy(mygo.VibrancySidebar)
		_ = a.win.SetBackgroundColor("transparent")
		return
	}
	a.win.SetVibrancy("")
	_ = a.win.SetBackgroundColor("light-dark(#FFFFFF, #1E1D1B)")
}

// appearanceTheme returns the theme an appearance setting asks for: the light
// or the dark theme, or both so that the window follows the system's.
func appearanceTheme(setting string) (light, dark *ui.Theme, follow bool) {
	return ui.LightTheme(), ui.DarkTheme(), setting != "浅色" && setting != "深色"
}

// applyAppearance gives the window the theme the appearance setting asks for.
// The original's 跟随系统 follows macOS, 浅色 and 深色 pin one side.
func applyAppearance(ctx *ui.Context, setting string) {
	light, dark, follow := appearanceTheme(setting)
	switch {
	case follow:
		ctx.SetThemes(light, dark)
	case setting == "深色":
		ctx.SetTheme(dark)
	default:
		ctx.SetTheme(light)
	}
}

// appliedTheme remembers the appearance a window already shows, so that a body
// painting again does not set its theme again: every SetTheme marks the whole
// window dirty mid-frame, which leaves text drawn in fragments.
type appliedTheme struct {
	ctx   *ui.Context
	last  string
	valid bool
}

// apply gives the window the theme the appearance setting asks for, once.
func (t *appliedTheme) apply(ctx *ui.Context, setting string) {
	if t.valid && t.ctx == ctx && t.last == setting {
		return
	}
	*t = appliedTheme{ctx: ctx, last: setting, valid: true}
	applyAppearance(ctx, setting)
}
