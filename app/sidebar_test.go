package main

import "testing"

// The two creation buttons ride the sidebar's top row, to the right of the
// window buttons (the user's call, 2026-12-08), and fall back to the note
// list's header when the sidebar is too narrow to hold them clear of the
// traffic lights.
func TestCreateButtonsSitBesideTheTrafficLights(t *testing.T) {
	a, tt := newUITest(t)
	a.sidebarW.Set(208)
	tt.Frame()

	r, ok := tt.Find("新建文件夹")
	if !ok {
		t.Fatal("a 208pt sidebar has no 新建文件夹 button")
	}
	if r.X < trafficLightsRoom {
		t.Fatalf("新建文件夹 at x=%.1f sits under the window buttons (they need %.0f)", r.X, float64(trafficLightsRoom))
	}
	if r.X+r.W > 208 {
		t.Fatalf("新建文件夹 ends at x=%.1f, past the 208pt sidebar", r.X+r.W)
	}
	if _, ok := tt.Find("新建笔记"); !ok {
		t.Fatal("a 208pt sidebar has no 新建笔记 button")
	}
	// The note list's header starts at the sidebar's edge, so the search field
	// must now be the row's first control.
	if search, ok := tt.Find("搜索笔记"); ok && search.X < 190 {
		t.Fatalf("搜索笔记 at x=%.1f is still in the note list's first slot", search.X)
	}
	if err := tt.Click("新建文件夹"); err != nil {
		t.Fatalf("press 新建文件夹: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("文件夹名称"); !ok {
		t.Fatal("the sidebar's 新建文件夹 did not open the new-folder dialog")
	}
}

// A sidebar too narrow for both the window buttons and the two buttons keeps
// them in the note list's header rather than dropping them.
func TestCreateButtonsFallBackToTheNoteList(t *testing.T) {
	a, tt := newUITest(t)
	a.sidebarW.Set(sidebarWidth)
	tt.Frame()
	if a.sidebarCreateButtons() {
		t.Fatal("the default sidebar width claims room for the buttons")
	}
	r, ok := tt.Find("新建文件夹")
	if !ok {
		t.Fatal("a narrow sidebar dropped 新建文件夹 instead of leaving it in the note list header")
	}
	if r.X < 208 {
		t.Fatalf("新建文件夹 at x=%.1f is not in the note list's header", r.X)
	}
	if _, ok := tt.Find("新建笔记"); !ok {
		t.Fatal("a narrow sidebar dropped 新建笔记 instead of leaving it in the note list header")
	}
}
