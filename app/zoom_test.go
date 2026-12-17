package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Zoom In and Zoom Out step the editor's and the preview's font size together,
// inside 12…28, and Actual Size puts both back to 16 — as the original's
// adjustFontSize does — and the file keeps the new sizes.
func TestZoomStepsAndResetsBothSizes(t *testing.T) {
	a, tt := newUITest(t)
	path := filepath.Join(t.TempDir(), "preferences.json")
	a.workspace.prefsPath = path
	tt.Frame()

	start := a.workspace.prefs.Peek()
	a.zoomFont(1)
	tt.Frame()
	if p := a.workspace.prefs.Peek(); p.FontSize != start.FontSize+1 || p.PreviewSize != start.PreviewSize+1 {
		t.Fatalf("zoom in: editor %v preview %v", p.FontSize, p.PreviewSize)
	}
	a.zoomFont(-1)
	tt.Frame()
	if p := a.workspace.prefs.Peek(); p.FontSize != start.FontSize || p.PreviewSize != start.PreviewSize {
		t.Fatalf("zoom out did not come back: editor %v preview %v", p.FontSize, p.PreviewSize)
	}
	// The step clamps at the ends of the original's range.
	setSizes(a, 28, 28)
	a.zoomFont(1)
	tt.Frame()
	if p := a.workspace.prefs.Peek(); p.FontSize != 28 {
		t.Fatalf("zoom went past the maximum: %v", p.FontSize)
	}
	setSizes(a, 12, 12)
	a.zoomFont(-1)
	tt.Frame()
	if p := a.workspace.prefs.Peek(); p.FontSize != 12 {
		t.Fatalf("zoom went below the minimum: %v", p.FontSize)
	}
	// Actual Size restores the original's default pair and saves it.
	a.zoomFont(0)
	tt.Frame()
	saved, err := loadPreferences(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.FontSize != 16 || saved.PreviewSize != 16 {
		t.Fatalf("actual size saved editor %v preview %v", saved.FontSize, saved.PreviewSize)
	}
	if got := a.status.Peek(); got != "字号：16" {
		t.Fatalf("status = %q", got)
	}
	// The settings page's own controls read the same pair.
	if a.workspace.fontSize.Peek() != 16 || a.workspace.previewSize.Peek() != 16 {
		t.Fatal("the settings pair did not follow the zoom")
	}
}

// setSizes puts both sizes into the saved preferences, as the settings page does.
func setSizes(a *notebookApp, editor, preview float64) {
	p := a.workspace.prefs.Peek()
	p.FontSize, p.PreviewSize = editor, preview
	a.workspace.prefs.Set(p)
}

// The preview draws at whatever size the zoom left, so a zoom really is visible.
func TestZoomChangesTheRenderedPreviewSize(t *testing.T) {
	a, tt := newUITest(t)
	tt.Frame()
	before := previewSizeOf(a.workspace.prefs.Peek())
	a.zoomFont(2)
	tt.Frame()
	if after := previewSizeOf(a.workspace.prefs.Peek()); after != before+2 {
		t.Fatalf("preview size went %v → %v", before, after)
	}
}

// A fresh workspace has the two popups the settings page draws; building them
// after a zoom keeps the panel in step.
func TestSettingsPanelShowsTheZoomedSizes(t *testing.T) {
	a, _ := newUITest(t)
	a.workspace.prefsPath = filepath.Join(t.TempDir(), "preferences.json")
	a.zoomFont(3)
	size := int(a.workspace.prefs.Peek().FontSize + 0.5)
	tt := ui.NewTester(a.settingsWindowView, 568, 520)
	a.workspace.settingsTab.Set(2)
	tt.Frame()
	if _, ok := tt.Find(itoa(size)); !ok {
		t.Fatalf("the font page does not show the zoomed size %d", size)
	}
}
