package main

import (
	"embed"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/*
var artwork embed.FS

// The original's default project sidebar width
// (UserDefaultsManagement.realSidebarSize) and its brand and folder row
// heights (SidebarProjectView.brandRowHeight / defaultRowHeight).
const (
	sidebarWidth     float32 = 138
	chromeHeight     float32 = 52
	brandRowHeight   float32 = 52
	noteListWidth    float32 = 280
	sidebarRowHeight float32 = 32
	cardMinimum      float32 = 222
	cardGap          float32 = 14
	cardInset        float32 = 22
	cardRatio        float32 = 1.28
	appFont                  = "TsangerJinKai02"
	// The creation buttons ride the sidebar's top row, to the right of the
	// window buttons (TrafficLightPosition 14 plus three 12pt buttons about
	// 20pt apart): trafficLightsRoom keeps them clear of it, and
	// sidebarCreateButtonsWidth is the narrowest sidebar that still holds the
	// reserve, the 4pt gaps and the two 30pt buttons between its 10pt paddings.
	trafficLightsRoom         float32 = 72
	sidebarCreateButtonsWidth float32 = 168
)

var (
	// The original's default body color (UserDefaultsManagement.DefaultFontColor)
	// and its icon grey, both as pairs so the editor and the icons follow the
	// appearance; selection, lineColor and the plates come from theme.go.
	// The note's own ink: near black on paper, as the original's page sets it —
	// #616161 read as gray beside it, which a reader of the light theme sees as
	// "the text looks faded".
	bodyInk   = s.LightDark(s.Hex("#1A1A1A"), s.Hex("#C7C4BE"))
	iconColor = s.LightDark(s.Hex("#82827F"), s.Hex("#8E8B83"))
	icons     = loadIcons()
	brand     = loadBrand()
	// brandWhite is the same mark in white, tinted with the brand green where
	// it is drawn (the editor's placeholder).
	brandWhite  = loadBrandWhite()
	appIcon     = loadAppIcon()
	quietButton = s.Of(s.Padding(0), s.MinWidth(30), s.MinHeight(30), s.Radius(6), s.Background(s.Transparent), s.BorderWidth(0), s.TextColor(ink), s.Hover(s.Background(hoverFill)), s.Pressed(s.Background(selection), s.Scale(.97)))
	// The settings buttons are the original's plain controls; without a style
	// of their own a window's buttons take the theme's default fill.
	settingsButton = s.Of(s.Radius(6), s.MinHeight(28), s.Padding(6, 12), s.FontSize(13), s.Background(white), s.BorderWidth(1), s.BorderColor(lineColor), s.TextColor(ink), s.Hover(s.Background(hoverFill)), s.Pressed(s.Background(selection)))
)

func loadIcons() map[string]*ui.SVG {
	result := map[string]*ui.SVG{}
	for _, name := range []string{"all-notes", "folder", "trash", "sidebar", "list", "format", "split", "preview", "presentation", "new-note", "new-folder", "pin"} {
		data, err := artwork.ReadFile("assets/" + name + ".svg")
		if err != nil {
			panic(err)
		}
		result[name] = ui.MustParseSVG(data)
	}
	for name, path := range map[string]string{
		"chevron": "M8 5l7 7-7 7", "disclosure-right": "M9 5l7 7-7 7", "disclosure-down": "M5 9l7 7 7-7", "back": "M15 5l-7 7 7 7", "plus": "M12 5v14M5 12h14", "more": "M5 12h.01M12 12h.01M19 12h.01", "search": "M21 21l-5-5M18 10a8 8 0 1 1-16 0 8 8 0 0 1 16 0", "document": "M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8zM14 2v6h6M8 13h8M8 17h6",
		"clock":      "M12 7v5l3 2M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0",
		"edit":       "M12 20h9M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z",
		"gear":       "M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z",
		"close":      "M18 6 6 18M6 6l12 12",
		"arrow-up":   "M12 19V5M5 12l7-7 7 7",
		"scissors":   "M6 9a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM6 21a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM20 4 8.12 15.88M14.47 14.48 20 20M8.12 8.12 12 12",
		"text-lines": "M4 6h16M4 12h10M4 18h7",
	} {
		result[name] = ui.MustParseSVG([]byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="%s"/></svg>`, path)))
	}
	return result
}

// loadAppIcon is the application's own icon, for the dialogs the original
// illustrates.
func loadAppIcon() *ui.Bitmap {
	b, err := artwork.ReadFile("assets/app-icon.png")
	if err != nil {
		panic(err)
	}
	bitmap, err := ui.DecodeBitmap(b)
	if err != nil {
		panic(err)
	}
	return bitmap
}

func loadBrand() *ui.Bitmap {
	b, err := artwork.ReadFile("assets/brand.png")
	if err != nil {
		panic(err)
	}
	img, err := ui.DecodeBitmap(b)
	if err != nil {
		panic(err)
	}
	return img
}

// loadBrandWhite reads the brand mark as a white silhouette, so the placeholder
// can tint it with the appearance's brand green (Tint multiplies the source).
func loadBrandWhite() *ui.Bitmap {
	b, err := artwork.ReadFile("assets/brand-white.png")
	if err != nil {
		panic(err)
	}
	img, err := ui.DecodeBitmap(b)
	if err != nil {
		panic(err)
	}
	return img
}
func iconButton(name, label string, action func()) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).OnClick(action).Style(quietButton).Children(func() { ui.Icon(icons[name]).Style(s.Width(20), s.Height(20), s.TextColor(iconColor)) })
}

func galleryColumns(width float32) int {
	return max(1, int(math.Floor(float64((width-2*cardInset+cardGap)/(cardMinimum+cardGap)))))
}

func drawText(p *ui.Painter, text string, r ui.Rect, size float32, bold bool, color s.Color) {
	weight := s.Regular
	if bold {
		weight = s.Bold
	}
	layout := p.ShapeText(text, s.Of(s.Font(appFont), s.FontSize(size), s.FontWeight(weight)), 0)
	p.Clip(r, 0, func() { p.Text(layout, r.X, r.Y, color) })
}

// folderShape is the original folder silhouette expressed in top-down Go
// coordinates. The tab and pocket use the same left/right edges.
// roundedPathAbout is roundedPath turned about a given point, which is how a
// sheet of paper leaves a folder: it swings up out of the pocket about the fold
// rather than turning about its own middle.
func roundedPathAbout(r ui.Rect, radius, angle, px, py float32) ui.Path {
	rad := min(radius, min(r.W, r.H)/2)
	cx, cy := px, py
	a := float64(angle) * math.Pi / 180
	cos, sin := float32(math.Cos(a)), float32(math.Sin(a))
	at := func(x, y float32) (float32, float32) {
		dx, dy := x-cx, y-cy
		return cx + dx*cos - dy*sin, cy + dx*sin + dy*cos
	}
	k := 0.5522847 * rad
	var path ui.Path
	x0, y0 := at(r.X+rad, r.Y)
	path.MoveTo(x0, y0)
	// corner draws the straight edge up to the arc's start, then the quarter
	// arc itself. edgeX/edgeY is where the straight edge ends, arcX/arcY where
	// the arc ends: the two must differ, or the step from the edge to the next
	// side is left as a straight line across the corner.
	corner := func(edgeX, edgeY, arcX, arcY, c1x, c1y, c2x, c2y float32) {
		ax, ay := at(edgeX, edgeY)
		path.LineTo(ax, ay)
		bx, by := at(c1x, c1y)
		cx2, cy2 := at(c2x, c2y)
		dx, dy := at(arcX, arcY)
		path.CubeTo(bx, by, cx2, cy2, dx, dy)
	}
	// Top edge then the top-right corner, right edge then bottom-right, bottom
	// edge then bottom-left, and left edge then top-left, back to the start.
	corner(r.X+r.W-rad, r.Y, r.X+r.W, r.Y+rad, r.X+r.W-rad+k, r.Y, r.X+r.W, r.Y+rad-k)
	corner(r.X+r.W, r.Y+r.H-rad, r.X+r.W-rad, r.Y+r.H, r.X+r.W, r.Y+r.H-rad+k, r.X+r.W-rad+k, r.Y+r.H)
	corner(r.X+rad, r.Y+r.H, r.X, r.Y+r.H-rad, r.X+rad-k, r.Y+r.H, r.X, r.Y+r.H-rad+k)
	corner(r.X, r.Y+rad, r.X+rad, r.Y, r.X, r.Y+rad-k, r.X+rad-k, r.Y)
	path.Close()
	return path
}

// roundedPath is a rounded rectangle turned about its own middle, as a sheet of
// paper fanned out of a folder is: the corners are quarter arcs, each moved by
// the turn.
func roundedPath(r ui.Rect, radius, angle float32) ui.Path {
	return roundedPathAbout(r, radius, angle, r.X+r.W/2, r.Y+r.H/2)
}

// folderShape is the original folder silhouette expressed in top-down Go
// coordinates. The tab and the pocket use the same left/right edges, and both
// carry the tab: that is what the front panel looked like before 0.10.42, and
// it is the look the card keeps.
func folderShape(r ui.Rect, pocket bool) ui.Path {
	w := r.W
	rad := w * .060
	left, right, top, bottom := r.X, r.X+w, r.Y, r.Y+r.H
	center, shoulder, drop := left+w*.385, w*.061, w*.075
	if pocket {
		center, shoulder, drop = left+w*.47, w*.058, w*.064
	}
	tl := w * .026
	tr := rad
	if pocket {
		tr = w * .060
	}
	var path ui.Path
	path.MoveTo(left, top+tl).CubeTo(left, top+tl*.45, left+tl*.45, top, left+tl, top).
		LineTo(center-shoulder, top).CubeTo(center, top, center, top+drop, center+shoulder, top+drop).
		LineTo(right-tr, top+drop).CubeTo(right-tr*.55, top+drop, right, top+drop+tr*.45, right, top+drop+tr).
		LineTo(right, bottom-rad).CubeTo(right, bottom-rad*.45, right-rad*.45, bottom, right-rad, bottom).
		LineTo(left+rad, bottom).CubeTo(left+rad*.45, bottom, left, bottom-rad*.45, left, bottom-rad).Close()
	return path
}

type galleryItem struct {
	Key, Path, Title, Date string
	Lines                  []string
	Folder                 bool
	Count                  int
}

func folderLabel(path string) string {
	if path == "@trash" {
		return "废纸篓"
	}
	return filepath.Base(path)
}

func buildGallery(notes []entry, folders []string, folder, query string, trash []trashItem) []galleryItem {
	items := []galleryItem{}
	q := strings.ToLower(strings.TrimSpace(query))
	if folder == "@trash" {
		for _, n := range trash {
			if q == "" || strings.Contains(strings.ToLower(n.Title), q) {
				items = append(items, galleryItem{Key: "trash:" + n.ID, Path: n.ID, Title: n.Title, Lines: n.Lines, Date: n.Date})
			}
		}
		return items
	}
	parent := folder
	if parent == "*" {
		parent = ""
	}
	if q == "" {
		for _, f := range folders {
			if f == "" {
				continue
			}
			p := filepath.Dir(f)
			if p == "." {
				p = ""
			}
			if p != parent {
				continue
			}
			count := 0
			var preview []string
			for _, child := range folders {
				if child != "" && filepath.Dir(child) == f {
					count++
				}
			}
			for _, n := range notes {
				if n.Folder == f {
					count++
				}
				if preview == nil && (n.Folder == f || strings.HasPrefix(n.Folder, f+string(filepath.Separator))) {
					preview = append([]string{n.Title}, n.Lines...)
				}
			}
			items = append(items, galleryItem{Key: "folder:" + f, Path: f, Title: folderLabel(f), Folder: true, Count: count, Lines: preview})
		}
		if folder == "*" {
			items = append(items, galleryItem{Key: "folder:@trash", Path: "@trash", Title: "废纸篓", Folder: true, Count: len(trash), Lines: trashPreview(trash)})
		}
	}
	for _, n := range notes {
		if !inSearchFolder(n, folder, q != "") {
			continue
		}
		if !matchesNote(n, q) {
			continue
		}
		items = append(items, galleryItem{Key: "note:" + n.Path, Path: n.Path, Title: n.Title, Date: n.Date, Lines: searchPreview(n, q)})
	}
	return items
}

func trashPreview(trash []trashItem) []string {
	if len(trash) == 0 {
		return nil
	}
	return append([]string{trash[0].Title}, trash[0].Lines...)
}

// drawGalleryCard paints one card of the wall. spread runs 0 to 1 as a folder is
// pointed at, opening the pile; open runs 0 to 1 as it is taken, dropping the
// mouth of the folder and lifting the papers out of it.
func drawGalleryCard(p *ui.Painter, r ui.Rect, item galleryItem, hovered bool, spread, open float32) {
	// All metrics match NoteGalleryView.swift, including the thin paper rule.
	// The colors are theme.go's pairs, so the wall follows the appearance.
	if !item.Folder {
		card := ui.Rect{X: r.X + 5, Y: r.Y + 3, W: r.W - 10, H: r.H - 6}
		if hovered {
			// Pointed at: the sheet is a little higher, and its shadow spreads
			// under it instead of sitting on the paper.
			p.Shadow(card, 11, 0, 7, 22, 1, s.RGBA(0, 0, 0, .10))
		} else {
			p.Shadow(card, 11, 0, 3, 10, 0, s.RGBA(0, 0, 0, .055))
		}
		p.Fill(card, cardFace, 11)
		p.Border(card, cardEdge, .7, 11)
		x, y, width := r.X+37, r.Y+30, r.W-74
		drawText(p, item.Title, ui.Rect{X: x, Y: y, W: width, H: 22}, 11, true, cardTitle)
		y += 31
		p.Line(x, y, x+width*.48, y, .8, trashLine)
		y += 14
		for _, line := range item.Lines {
			if y > r.Y+r.H-40 {
				break
			}
			drawText(p, line, ui.Rect{X: x, Y: y, W: width, H: 14}, 7.2, false, cardTitle)
			y += 14
		}
		drawText(p, item.Date, ui.Rect{X: x, Y: r.Y + r.H - 35, W: width, H: 12}, 6.5, false, cardMeta)
		return
	}
	bounds := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
	path := folderShape(bounds, false)
	if hovered {
		p.Shadow(bounds, 12, 0, 8, 26, 1, s.RGBA(0, 0, 0, .12))
	} else {
		p.Shadow(bounds, 12, 0, 3, 12, 0, s.RGBA(0, 0, 0, .075))
	}
	p.FillPathGradient(&path, ui.LinearGradient{From: folderTop, To: folderBottom, Angle: 180})
	p.StrokePath(&path, .65, folderEdge)
	// Opening the folder lowers the pocket's mouth, so more of the papers shows
	// above it before the contents take the wall. Pointing at it pulls the mouth
	// down a little as well, which is what makes the pile read as opening.
	fold := r.Y + r.W*(.72+.03*spread+.10*open)
	sheet := ui.Rect{X: r.X + r.W*.10, Y: r.Y + r.W*.19, W: r.W * .80, H: r.W * .76}
	colors := []s.Color{sheetBack, sheetMid, sheetFront}
	sheets := 1
	if item.Count > 0 {
		sheets = 2
	}
	if item.Count > 1 {
		sheets = 3
	}
	// The papers lie in the folder as a pile of stock: each one behind is the
	// same sheet raised a step, and pointed at they swing out of the pocket
	// about the fold, so the pile fans open a little, the way a folder's does
	// when its mouth is pulled down. The front sheet runs on under the pocket
	// and shows through the film; a turned sheet hangs past the fold and is
	// drawn above it only, so it cannot open a wedge of background there.
	lift := r.W * (.026 + spread*.036 + open*.16)
	side := r.W * spread * .002
	mouth := ui.Rect{X: bounds.X, Y: bounds.Y, W: bounds.W, H: fold - bounds.Y}
	for i := 3 - sheets; i < 3; i++ {
		step := float32(2 - i) // 0 is the front sheet
		rect := sheet
		angle := float32(0)
		if step > 0 {
			// The same sheet, only higher, a hair to its own side and turned
			// out of the pocket: it keeps the front one's width and corner
			// radius, so its edges stay parallel and nothing crosses.
			sign := float32(1)
			if int(step)%2 == 1 {
				sign = -1
			}
			rect.Y -= step * lift
			rect.X += sign * side * step
			rect.H = fold - rect.Y + r.W*.45
			angle = sign * spread * 3
		}
		// The papers are thick stock: their corners are round enough to read
		// as paper at a glance, not as a rectangle laid in the folder.
		radius := rect.W * .11
		path := roundedPathAbout(rect, radius, angle, sheet.X+sheet.W/2, fold)
		paint := func() {
			if step == 0 {
				// The paper is told by its fill and the shade under it: no
				// outline, so there is no line of any kind across the card.
				blur, dy, ink := float32(6), float32(2), float32(.06)
				if hovered {
					blur, dy, ink = 9, 3, .09
				}
				p.Shadow(rect, radius, 0, dy, blur, 0, s.RGBA(0, 0, 0, ink))
			}
			p.FillPathGradient(&path, ui.LinearGradient{From: colors[i], To: sheetTuck, Angle: 180})
		}
		// A turned sheet hangs past the fold; the front one runs on under the
		// pocket, so the film still shows it, washed out, as it did before.
		if step > 0 {
			p.Clip(mouth, 0, paint)
		} else {
			paint()
		}
	}
	margin := sheet.W * .075
	x, y, width := sheet.X+margin, sheet.Y+sheet.W*.10, sheet.W-2*margin
	// The preview stops at the mouth of the pocket: a row straddling it would
	// be washed out by the film halfway through, which reads as a line struck
	// through the text.
	floor := fold - 6
	if len(item.Lines) > 0 {
		drawText(p, item.Lines[0], ui.Rect{X: x, Y: y, W: width, H: 22}, 12, true, cardInk)
	}
	y += 30
	for i, line := range item.Lines[min(1, len(item.Lines)):] {
		if y > floor-10 {
			break
		}
		size, height := float32(6.4), float32(11)
		if i == 0 {
			size, height = 8.4, 13
		}
		drawText(p, line, ui.Rect{X: x, Y: y, W: width, H: height}, size, i == 0, cardBodyInk)
		y += height
	}
	// The pocket is the folder's own front, folded up over the papers: a thin
	// frosted film, so what lies under it still shows, washed out. The fold
	// carries no line of its own -- the papers' own edge and the wash of the
	// film are all it takes to read, and a line there was only a line.
	pocket := ui.Rect{X: bounds.X, Y: fold, W: bounds.W, H: bounds.Y + bounds.H - fold}
	flap := folderShape(pocket, true)
	p.FillPathGradient(&flap, ui.LinearGradient{From: flapTop, To: flapBottom, Angle: 180})
	// The film dims the folder's own outline, so it is inked again over the
	// pocket: the silhouette keeps its rounded corners.
	p.StrokePath(&path, .65, folderEdge)
	drawText(p, item.Title, ui.Rect{X: r.X + 16, Y: r.Y + r.H - 55, W: r.W - 32, H: 23}, 16, false, cardInk)
	count := fmt.Sprintf("%d 个项目", item.Count)
	if item.Count == 1 {
		count = "1 项"
	}
	drawText(p, count, ui.Rect{X: r.X + 16, Y: r.Y + r.H - 31, W: r.W - 32, H: 18}, 12, false, cardTitle)
	if item.Path != "@trash" && spread > .01 {
		// They come with the pile: the same value that lifts the papers swells
		// the buttons in and settles them out again.
		drawCardButtons(p, r, spread)
	}
}

// cardButtons tells where a folder card's two round buttons sit, in the card's
// own box: the one that puts a note inside, and the one that opens the folder's
// menu. They show while the card is pointed at, at the end of the pocket.
func cardButtons(r ui.Rect) (plus, more ui.Rect) {
	size := r.W * .105
	inset := r.W * .05
	top := r.Y + r.H - r.W*.052 - size
	more = ui.Rect{X: r.X + r.W - inset - size, Y: top, W: size, H: size}
	plus = ui.Rect{X: more.X - size - r.W*.028, Y: top, W: size, H: size}
	return plus, more
}

// drawCardButtons draws those two buttons: a plus and an ellipsis, white discs
// on the pocket with a small shadow, as the original's folder shows. growth runs
// 0 to 1 as the card is pointed at, so they swell and fade in with the pile.
func drawCardButtons(p *ui.Painter, r ui.Rect, growth float32) {
	if growth <= 0 {
		return
	}
	ink := cardInk.Alpha(min(1, growth*1.25))
	plus, more := cardButtons(r)
	shrink := func(box ui.Rect) ui.Rect {
		dw, dh := box.W*(1-growth)/2, box.H*(1-growth)/2
		return ui.Rect{X: box.X + dw, Y: box.Y + dh, W: box.W - 2*dw, H: box.H - 2*dh}
	}
	for _, box := range []ui.Rect{plus, more} {
		disc := shrink(box)
		p.Shadow(disc, disc.W/2, 0, 1.5, 5, 0, s.RGBA(0, 0, 0, .16*growth))
		p.Fill(disc, s.Hex("#FFFFFF").Alpha(min(1, growth*1.4)), disc.W/2)
	}
	cx, cy := plus.X+plus.W/2, plus.Y+plus.H/2
	arm := plus.W * .17 * growth
	p.Line(cx-arm, cy, cx+arm, cy, 1.4, ink)
	p.Line(cx, cy-arm, cx, cy+arm, 1.4, ink)
	d := more.W * .13 * growth
	for i := float32(-1); i <= 1; i++ {
		p.Fill(ui.Rect{X: more.X + more.W/2 + i*more.W*.21 - d/2, Y: cy - d/2, W: d, H: d}, ink, d/2)
	}
}
