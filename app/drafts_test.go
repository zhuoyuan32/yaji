package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func enableDrafts(t *testing.T, a *notebookApp) string {
	t.Helper()
	settings := filepath.Join(t.TempDir(), "preferences.json")
	a.initDraftStore(settings)
	t.Cleanup(a.waitDrafts)
	return settings
}
func draftItems(t *testing.T, a *notebookApp) []draftRecord {
	t.Helper()
	a.waitDrafts()
	items, err := a.drafts.store.list()
	if err != nil {
		t.Fatal(err)
	}
	return items
}
func restartDraftApp(t *testing.T, lib *library, settings string) (*notebookApp, *ui.Tester) {
	t.Helper()
	notes, folders, err := lib.scan()
	if err != nil {
		t.Fatal(err)
	}
	a := newNotebook(lib, notes, folders)
	a.initDraftStore(settings)
	tt := ui.NewTester(a.view, 1200, 800)
	t.Cleanup(a.waitDrafts)
	return a, tt
}

func TestDraftJournalConflictSurvivesRestartWithoutOverwrite(t *testing.T) {
	a, _ := newUITest(t)
	settings := enableDrafts(t, a)
	n := a.current.Peek()
	original := n.original
	n.doc.InsertText("跨重启本地草稿💚")
	a.edited(n)
	body := n.body()
	externalWrite(t, a, n.path, "外部版本不能覆盖")
	if a.flush() {
		t.Fatal("save should conflict")
	}
	items := draftItems(t, a)
	if len(items) != 1 || items[0].Body != body || items[0].BaseRevision != digest([]byte(original)) {
		t.Fatal(items)
	}
	b, tt := restartDraftApp(t, a.lib, settings)
	if !b.drafts.open.Peek() || len(b.drafts.records.Peek()) != 1 || b.current.Peek() != nil {
		t.Fatal("startup did not offer non-destructive recovery")
	}
	b.selectDraft(items[0])
	b.loadDraft()
	settleIO(t, b, tt)
	if b.current.Peek() != nil || !strings.Contains(b.drafts.message.Peek(), "原文件已变化") {
		t.Fatal("conflicted draft loaded unsafely")
	}
	if read(t, b.lib, n.path).Body != "外部版本不能覆盖" {
		t.Fatal("disk overwritten")
	}
	b.copyDraft()
	settleIO(t, b, tt)
	if len(draftItems(t, b)) != 0 {
		t.Fatal("verified copy did not clean source checkpoint")
	}
	found := false
	for _, e := range b.notes.Peek() {
		if strings.HasPrefix(e.Title, "恢复草稿 ") {
			found = read(t, b.lib, e.Path).Body == body
		}
	}
	if !found || read(t, b.lib, n.path).Body != "外部版本不能覆盖" {
		t.Fatal("recovered copy incorrect")
	}
}

func TestDraftLoadRemainsUnsavedAndExplicitSaveCleansCheckpoints(t *testing.T) {
	a, _ := newUITest(t)
	settings := enableDrafts(t, a)
	n := a.current.Peek()
	original := n.body()
	n.toggleMode()
	n.doc.SetSelection(n.doc.Text().Len(), n.doc.Text().Len())
	n.doc.InsertText("\n恢复后再保存🚀")
	a.edited(n)
	if !a.checkpointDrafts() {
		t.Fatal(a.status.Peek())
	}
	r := draftItems(t, a)[0]
	b, tt := restartDraftApp(t, a.lib, settings)
	b.selectDraft(r)
	b.loadDraft()
	settleIO(t, b, tt)
	recovered := b.current.Peek()
	if recovered == nil || !recovered.source || !recovered.dirty || recovered.body() != r.Body || recovered.draftID != "" {
		t.Fatal("recovery state incorrect")
	}
	if read(t, b.lib, n.path).Body != original || len(draftItems(t, b)) != 1 {
		t.Fatal("load saved or removed recovery")
	}
	tt.Advance(2 * autoRefreshInterval)
	if read(t, b.lib, n.path).Body != original {
		t.Fatal("loading started autosave")
	}
	if !b.flush() {
		t.Fatal(b.status.Peek())
	}
	if read(t, b.lib, n.path).Body != r.Body || len(draftItems(t, b)) != 0 {
		t.Fatal("explicit save failed or checkpoints remain")
	}
}

func TestDraftNewerGenerationSurvivesOlderSave(t *testing.T) {
	a, tt := newUITest(t)
	enableDrafts(t, a)
	n := a.current.Peek()
	n.doc.InsertText("第一次编辑")
	a.edited(n)
	a.startSave(n)
	job := n.pending
	<-job.done
	n.doc.InsertText("保存期间新增")
	a.edited(n)
	latest := n.body()
	a.applySave(n, job)
	a.waitDrafts()
	tt.Frame()
	r := draftItems(t, a)
	if len(r) != 1 || r[0].Body != latest || r[0].BaseRevision != job.result.Revision || !n.dirty {
		t.Fatal("older save removed or rebased newer text incorrectly", r)
	}
	if !a.flush() || len(draftItems(t, a)) != 0 || read(t, a.lib, n.path).Body != latest {
		t.Fatal("final save incomplete")
	}
}

func TestDraftDeletedOfflineAndDifferentLibraryCopy(t *testing.T) {
	for _, kind := range []string{"deleted", "offline", "different-library"} {
		t.Run(kind, func(t *testing.T) {
			a, _ := newUITest(t)
			settings := enableDrafts(t, a)
			n := a.current.Peek()
			n.doc.InsertText("必须可恢复🪴")
			a.edited(n)
			if !a.checkpointDrafts() {
				t.Fatal(a.status.Peek())
			}
			r := draftItems(t, a)[0]
			target := a.lib
			if kind == "deleted" {
				if err := os.Remove(filepath.Join(a.lib.root, n.path)); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "offline" {
				root := a.lib.root
				if err := os.Rename(root, root+"-offline"); err != nil {
					t.Fatal(err)
				}
				defer os.Rename(root+"-offline", root)
				target = testLibrary(t)
			}
			if kind == "different-library" {
				target = testLibrary(t)
			}
			b, tt := restartDraftApp(t, target, settings)
			b.selectDraft(r)
			b.loadDraft()
			settleIO(t, b, tt)
			if b.current.Peek() != nil {
				t.Fatal("missing or other-library original loaded")
			}
			b.copyDraft()
			settleIO(t, b, tt)
			if len(draftItems(t, b)) != 0 {
				t.Fatal("copy left checkpoint")
			}
			found := false
			for _, e := range b.notes.Peek() {
				if strings.HasPrefix(e.Title, "恢复草稿 ") {
					found = read(t, b.lib, e.Path).Body == r.Body
				}
			}
			if !found {
				t.Fatal("copy content lost")
			}
			if kind == "offline" {
				if _, err := os.Stat(r.Library); !os.IsNotExist(err) {
					t.Fatal("offline library recreated")
				}
			}
			if kind == "deleted" {
				if _, err := os.Stat(filepath.Join(r.Library, r.Path)); !os.IsNotExist(err) {
					t.Fatal("deleted original recreated")
				}
			}
		})
	}
}

func TestDraftDiscardConfirmationStaleSelectionAndReadOnlyPreview(t *testing.T) {
	a, tt := newUITest(t)
	enableDrafts(t, a)
	r := makeDraft(t, a.lib, "工作/乙.md", read(t, a.lib, "工作/乙.md").Body, "只读原文 <table>💚</table>")
	if err := a.drafts.store.write(r); err != nil {
		t.Fatal(err)
	}
	a.showDrafts()
	settleIO(t, a, tt)
	a.selectDraft(r)
	tt.Frame()
	for _, size := range [][2]float32{{960, 640}, {1200, 800}} {
		tt.Resize(size[0], size[1])
		panel, ok := tt.Find("恢复草稿面板")
		if !ok || panel.W < 849 {
			t.Fatal("recovery panel was clamped by default dialog max-width", panel)
		}
		for _, label := range []string{"恢复草稿面板", "载入所选草稿", "草稿另存副本", "丢弃所选草稿"} {
			bounds, ok := tt.Find(label)
			if !ok || bounds.X < 0 || bounds.Y < 0 || bounds.X+bounds.W > size[0] || bounds.Y+bounds.H > size[1] {
				t.Fatal(label, bounds, size)
			}
			if bounds.X < panel.X || bounds.Y < panel.Y || bounds.X+bounds.W > panel.X+panel.W || bounds.Y+bounds.H > panel.Y+panel.H {
				t.Fatal("recovery control overflows panel", label, bounds, panel)
			}
		}
	}
	if err := tt.Focus("恢复草稿原文"); err != nil {
		t.Fatal(err)
	}
	tt.Type("不得编辑")
	if a.drafts.selected.Peek().Body != r.Body || a.current.Peek().dirty {
		t.Fatal("preview edited content")
	}
	a.discardDraft()
	settleIO(t, a, tt)
	if len(draftItems(t, a)) != 1 {
		t.Fatal("discard without confirmation")
	}
	newer := r
	newer.Body += "更新"
	newer.BodyDigest = digest([]byte(newer.Body))
	newer.Checksum = newer.checksum()
	if err := a.drafts.store.write(newer); err != nil {
		t.Fatal(err)
	}
	a.drafts.confirmDiscard.Set(true)
	a.discardDraft()
	settleIO(t, a, tt)
	if len(draftItems(t, a)) != 1 || !strings.Contains(a.drafts.message.Peek(), "草稿已变化") {
		t.Fatal("stale discard deleted new content")
	}
	a.showDrafts()
	settleIO(t, a, tt)
	a.selectDraft(newer)
	if a.drafts.confirmDiscard.Peek() {
		t.Fatal("confirmation leaked across selection")
	}
	a.drafts.confirmDiscard.Set(true)
	a.discardDraft()
	settleIO(t, a, tt)
	if len(draftItems(t, a)) != 0 {
		t.Fatal("confirmed discard failed")
	}
}

func TestDraftCheckpointFailurePreventsExitAndOriginalSaveStillWorks(t *testing.T) {
	a, _ := newUITest(t)
	enableDrafts(t, a)
	if err := os.WriteFile(a.drafts.store.root, []byte("blocked directory"), 0600); err != nil {
		t.Fatal(err)
	}
	n := a.current.Peek()
	n.doc.InsertText("草稿目录故障仍须保留正文")
	a.edited(n)
	if a.checkpointDrafts() || a.drafts.quit {
		t.Fatal("exit allowed without checkpoint")
	}
	if !strings.Contains(a.status.Peek(), "草稿") || !n.dirty {
		t.Fatal("failure not surfaced")
	}
	body := n.body()
	if !a.flush() || read(t, a.lib, n.path).Body != body {
		t.Fatal("journal failure prevented regular safe save")
	}
}

func TestDraftNormalCopyCleansConflictAndActiveDiscardIsBlocked(t *testing.T) {
	a, tt := newUITest(t)
	enableDrafts(t, a)
	n := a.current.Peek()
	n.doc.InsertText("冲突本地副本")
	a.edited(n)
	externalWrite(t, a, n.path, "外部正文")
	if a.flush() {
		t.Fatal("expected conflict")
	}
	r := draftItems(t, a)[0]
	a.showDrafts()
	settleIO(t, a, tt)
	a.selectDraft(r)
	a.drafts.confirmDiscard.Set(true)
	a.discardDraft()
	settleIO(t, a, tt)
	if len(draftItems(t, a)) != 1 || !strings.Contains(a.drafts.message.Peek(), "编辑会话") {
		t.Fatal("active draft discarded")
	}
	a.drafts.open.Set(false)
	a.create(true)
	settleIO(t, a, tt)
	a.waitDrafts()
	if len(draftItems(t, a)) != 0 || !strings.Contains(a.current.Peek().body(), "冲突本地副本") || read(t, a.lib, n.path).Body != "外部正文" {
		t.Fatal("normal copy cleanup incorrect")
	}
}

func TestDraftSettingsAndSessionsStayIsolated(t *testing.T) {
	a, _ := newUITest(t)
	settings := enableDrafts(t, a)
	n := a.current.Peek()
	n.doc.InsertText("隔离正文")
	a.edited(n)
	a.waitDrafts()
	b, _ := restartDraftApp(t, a.lib, settings+"-other")
	if b.drafts.open.Peek() || len(b.drafts.records.Peek()) != 0 {
		t.Fatal("settings stores mixed")
	}
	if filepath.Dir(a.drafts.store.root) == a.lib.root {
		t.Fatal("drafts stored in library")
	}
	if n.draftID == "" {
		t.Fatal("missing session identity")
	}
	if _, err := os.Stat(settings); !os.IsNotExist(err) {
		t.Fatal("journaling wrote preferences")
	}
}

func TestDraftCopyPendingSaveNeverReschedulesOriginal(t *testing.T) {
	a, tt := newUITest(t)
	enableDrafts(t, a)
	n := a.current.Peek()
	n.doc.InsertText("已提交版本A")
	a.edited(n)
	a.startSave(n)
	job := n.pending
	<-job.done
	n.doc.InsertText("仅副本版本B")
	a.edited(n)
	latest, saved, path := n.body(), job.result.Body, n.path
	a.create(true)
	settleIO(t, a, tt)
	tt.Advance(2 * autoRefreshInterval)
	if n.pending != nil {
		<-n.pending.done
		tt.Frame()
	}
	if read(t, a.lib, path).Body != saved {
		t.Fatal("copy rescheduled autosave into original")
	}
	if a.current.Peek().body() != latest || len(draftItems(t, a)) != 0 {
		t.Fatal("independent copy or checkpoint cleanup incorrect")
	}
	// A late timer must not be able to save a detached session either.
	a.startSave(n)
	if n.pending != nil {
		<-n.pending.done
		t.Fatal("detached editor session started a save")
	}
}
