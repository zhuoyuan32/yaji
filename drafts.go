package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

type draftTask struct {
	done chan struct{}
	err  error
}
type draftState struct {
	store                 *draftStore
	open, confirmDiscard  *ui.Signal[bool]
	records               *ui.Signal[[]draftRecord]
	selected              *ui.Signal[*draftRecord]
	message, backupStatus *ui.Signal[string]
	last                  *draftTask
	tasks                 []*draftTask
	quit                  bool
}

func newDraftState() *draftState {
	return &draftState{open: ui.NewSignal(false), confirmDiscard: ui.NewSignal(false), records: ui.NewSignalFunc([]draftRecord{}, nil), selected: ui.NewSignal[*draftRecord](nil), message: ui.NewSignal(tr("选择草稿预览；恢复不会自动覆盖原文件")), backupStatus: ui.NewSignal(tr("仅备份已提交到正文的编辑"))}
}
func (a *notebookApp) initDraftStore(settings string) {
	if settings == "" {
		return
	}
	abs, err := filepath.Abs(settings)
	if err != nil {
		a.report(err)
		return
	}
	d := a.drafts
	d.store = &draftStore{root: abs + ".drafts"}
	records, err := d.store.list()
	d.records.Set(records)
	if len(records) > 0 {
		d.open.Set(true)
		a.status.Set(trf("发现 %d 份本地恢复草稿；请选择恢复方式", len(records)))
	}
	if err != nil {
		d.message.Set(err.Error())
		a.report(err)
	}
}

// Queue immutable snapshots on one ordered worker chain. The UI never waits
// for filesystem sync during typing; explicit save/exit boundaries may wait.
func (a *notebookApp) queueDraftTask(work func() error) *draftTask {
	d, ctx := a.drafts, a.ctx
	if d.store == nil {
		return nil
	}
	previous := d.last
	job := &draftTask{done: make(chan struct{})}
	d.last = job
	d.tasks = append(d.tasks, job)
	go func() {
		if previous != nil {
			<-previous.done
		}
		job.err = work()
		close(job.done)
		if ctx != nil {
			ctx.Post(a.finishDraftTasks)
		}
	}()
	return job
}
func (a *notebookApp) finishDraftTasks() {
	d := a.drafts
	for len(d.tasks) > 0 {
		job := d.tasks[0]
		select {
		case <-job.done:
		default:
			return
		}
		d.tasks = d.tasks[1:]
		if job.err != nil {
			d.backupStatus.Set("草稿备份或清理失败：" + job.err.Error())
			a.status.Set(d.backupStatus.Peek() + "；请保存原文或另存副本")
		}
	}
}
func (a *notebookApp) waitDrafts() {
	if job := a.drafts.last; job != nil {
		<-job.done
	}
	a.finishDraftTasks()
}
func (a *notebookApp) journal(n *editorSession) *draftTask {
	d := a.drafts
	if d.store == nil || !n.dirty || a.sessions[n.path] != n {
		return nil
	}
	if n.draftID == "" {
		id, err := newDraftID()
		if err != nil {
			a.report(err)
			return nil
		}
		n.draftID = id
	}
	anchor, caret := 0, 0
	if n.source {
		anchor, caret = n.doc.Selection()
	}
	body := n.body()
	r := draftRecord{Version: 1, ID: n.draftID, Library: a.lib.root, Path: n.path, BaseRevision: n.revision, Body: body, BodyDigest: digest([]byte(body)), Updated: time.Now().UTC(), Anchor: anchor, Caret: caret}
	r.Checksum = r.checksum()
	store := d.store
	return a.queueDraftTask(func() error { return store.write(r) })
}
func (a *notebookApp) clearSavedDraft(n *editorSession, body string) {
	if a.drafts.store == nil {
		return
	}
	store, id, bodyHash := a.drafts.store, n.draftID, digest([]byte(body))
	if id != "" {
		a.queueDraftTask(func() error { return store.remove(id, bodyHash, "") })
	}
	if origin := n.recoveredDraft; origin != nil {
		r := *origin
		a.queueDraftTask(func() error { return store.remove(r.ID, "", r.Checksum) })
		n.recoveredDraft = nil
	}
}

func (a *notebookApp) checkpointDrafts() bool {
	if a.busy.Peek() {
		return false
	}
	if a.cancelSave != nil {
		a.cancelSave()
		a.cancelSave = nil
	}
	for _, n := range a.sessions {
		if job := n.pending; job != nil {
			<-job.done
			a.applySave(n, job)
		}
	}
	// applySave may schedule another autosave for edits made during its job.
	if a.cancelSave != nil {
		a.cancelSave()
		a.cancelSave = nil
	}
	var jobs []*draftTask
	for _, n := range a.sessions {
		n.observe()
		if !n.dirty {
			continue
		}
		job := a.journal(n)
		if job == nil {
			a.status.Set("草稿存储不可用，已取消退出；请保存或另存副本")
			return false
		}
		jobs = append(jobs, job)
	}
	a.waitDrafts()
	for _, job := range jobs {
		if job.err != nil {
			return false
		}
	}
	return true
}
func (a *notebookApp) keepDraftsAndQuit() {
	if !a.checkpointDrafts() {
		return
	}
	a.drafts.quit = true
	mygo.App.Quit()
}

func (a *notebookApp) showDrafts() {
	if a.busy.Peek() {
		return
	}
	d := a.drafts
	if d.store == nil {
		a.status.Set("草稿存储尚未启用")
		return
	}
	store, pending := d.store, d.last
	a.runIO(func() (func(), error) {
		if pending != nil {
			<-pending.done
		}
		records, err := store.list()
		return func() {
			d.records.Set(records)
			d.selected.Set(nil)
			d.confirmDiscard.Set(false)
			d.message.Set("选择草稿预览；原文件已变化或失联时，请另存副本")
			if err != nil {
				d.message.Set(err.Error())
			}
			d.open.Set(true)
		}, nil
	})
}
func (a *notebookApp) selectDraft(r draftRecord) {
	a.drafts.selected.Set(&r)
	a.drafts.confirmDiscard.Set(false)
	a.drafts.message.Set("载入仅限当前库且原版本未变化；另存副本可恢复其他库或失联笔记")
}
func (a *notebookApp) draftFailure(err error) {
	if err != nil {
		a.drafts.message.Set(err.Error())
		a.report(err)
	}
}
func (a *notebookApp) loadDraft() {
	d := a.drafts
	selected := d.selected.Peek()
	if a.busy.Peek() || selected == nil || !d.open.Peek() {
		return
	}
	if selected.Library != a.lib.root {
		a.draftFailure(fmt.Errorf("此草稿属于其他笔记库，请另存副本到当前库"))
		return
	}
	if !a.flush() {
		d.message.Set("请先保存或另存当前本地编辑，再载入草稿")
		return
	}
	store, lib, chosen := d.store, a.lib, *selected
	a.runIO(func() (func(), error) {
		r, err := store.read(chosen.ID, chosen.Checksum)
		if err != nil {
			return func() { a.draftFailure(err) }, nil
		}
		snap, err := lib.read(r.Path)
		if err != nil || snap.Revision != r.BaseRevision {
			return func() {
				a.draftFailure(fmt.Errorf("原文件已变化或不可用；草稿未覆盖原文，请另存副本"))
			}, nil
		}
		return func() {
			a.resetReading()
			n := newSession(r.Path, snap)
			n.doc = richtext.NewDocument(richtext.NewText(r.Body))
			sourceColor(n.doc)
			n.doc.SetSelection(r.Anchor, r.Caret)
			n.source, n.dirty, n.generation, n.observed = true, true, 1, n.doc.Version()
			n.plain = r.Body
			n.recoveredDraft = &r
			a.sessions[r.Path] = n
			a.current.Set(n)
			a.title.Set(strings.TrimSuffix(filepath.Base(r.Path), filepath.Ext(r.Path)))
			d.open.Set(false)
			a.status.Set("草稿已载入安全源码模式 · 尚未保存；按 ⌘S 保存或另存副本")
		}, nil
	})
}
func (a *notebookApp) copyDraft() {
	d := a.drafts
	selected := d.selected.Peek()
	if a.busy.Peek() || selected == nil || !d.open.Peek() {
		return
	}
	store, lib, chosen, pending := d.store, a.lib, *selected, d.last
	a.runIO(func() (func(), error) {
		if pending != nil {
			<-pending.done
		}
		r, err := store.read(chosen.ID, chosen.Checksum)
		if err != nil {
			return func() { a.draftFailure(err) }, nil
		}
		title := "恢复草稿 " + time.Now().Format("0102-150405.000")
		path, err := lib.create("", title, r.Body)
		if err != nil {
			return func() { a.draftFailure(err) }, nil
		}
		// Only remove a recovery record after verifying the independent file.
		snap, err := lib.read(path)
		if err != nil || snap.Body != r.Body {
			return func() { a.draftFailure(fmt.Errorf("副本已创建但无法验证，草稿已保留：%s", path)) }, nil
		}
		cleanupErr := store.remove(r.ID, "", r.Checksum)
		notes, folders, scanErr := lib.scan()
		records, listErr := store.list()
		return func() {
			if scanErr == nil {
				a.notes.Set(notes)
				a.folders.Set(folders)
			}
			d.records.Set(records)
			d.selected.Set(nil)
			d.confirmDiscard.Set(false)
			message := "草稿已另存为：" + path + "；原文件未改动"
			for _, e := range []error{cleanupErr, scanErr, listErr} {
				if e != nil {
					message += " · " + e.Error()
				}
			}
			d.message.Set(message)
			a.status.Set(message)
		}, nil
	})
}
func (a *notebookApp) discardDraft() {
	d := a.drafts
	selected := d.selected.Peek()
	if a.busy.Peek() || selected == nil || !d.open.Peek() || !d.confirmDiscard.Peek() {
		return
	}
	for _, n := range a.sessions {
		n.observe()
		if n.dirty && (n.draftID == selected.ID || n.recoveredDraft != nil && n.recoveredDraft.ID == selected.ID) {
			a.draftFailure(fmt.Errorf("草稿仍在当前编辑会话中，请先保存或另存副本"))
			return
		}
	}
	store, chosen, pending := d.store, *selected, d.last
	a.runIO(func() (func(), error) {
		if pending != nil {
			<-pending.done
		}
		if err := store.remove(chosen.ID, "", chosen.Checksum); err != nil {
			return func() { a.draftFailure(err) }, nil
		}
		records, err := store.list()
		return func() {
			d.records.Set(records)
			d.selected.Set(nil)
			d.confirmDiscard.Set(false)
			d.message.Set("所选恢复草稿已丢弃；笔记文件未改动")
			if err != nil {
				a.draftFailure(err)
			}
		}, nil
	})
}

func (a *notebookApp) draftDialog() {
	d := a.drafts
	ui.Dialog(d.open, func(panel ui.Element) {
		panel.Label("恢复草稿面板").Style(s.Width(850), s.MaxWidth(850), s.Height(570), s.Padding(24), s.Gap(12), s.Background(white), s.TextColor(ink), s.Font(windowFontOf(a.workspace.prefs.Get())))
		ui.Text(tr("恢复本地草稿")).Style(s.FontSize(22))
		ui.Text(tr("先预览，再载入或另存副本。原笔记不会在打开面板时被改写。")).Style(muted)
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(18)).Children(func() {
			ui.ScrollView().Label(tr("恢复草稿列表")).Style(s.Width(260), s.Height(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
				ui.Dynamic(func() {
					items, selected := d.records.Get(), d.selected.Get()
					if len(items) == 0 {
						ui.Text(tr("没有可恢复的本地草稿")).Style(muted, s.Width(s.Fill))
					}
					for _, r := range items {
						ui.ButtonBase().Label(tr("恢复草稿：")+r.ID).OnClick(func() { a.selectDraft(r) }).Disabled(a.busy).Style(quietButton, s.Width(s.Fill), s.Padding(10), s.When(selected != nil && selected.ID == r.ID, s.Background(selection))).Children(func() {
							ui.Column().Style(s.Gap(5), s.Width(s.Fill)).Children(func() {
								ui.Text(r.Path).Style(s.FontSize(14), s.Width(s.Fill))
								ui.Text(r.Updated.Local().Format("2006/01/02 15:04:05")).Style(muted)
								ui.Text(filepath.Base(r.Library)).Style(muted, s.Width(s.Fill))
							})
						})
					}
				})
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					r := d.selected.Get()
					raw := ""
					if r != nil {
						raw = r.Body
					}
					doc := richtext.NewDocument(sourceText(raw))
					richtext.EditorBase(doc, richtext.EditorOptions{Label: tr("恢复草稿原文"), ReadOnly: true, NoMarkdown: true, Font: appFont, FontSize: 14, LineHeight: 1.4}).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(white), s.TextColor(ink))
				})
			})
		})
		ui.Text(d.message).Label("恢复草稿状态").Style(muted, s.Width(s.Fill))
		ui.Checkbox(d.confirmDiscard, tr("确认永久丢弃所选草稿")).Disabled(func() bool { return a.busy.Get() || d.selected.Get() == nil })
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Button(tr("关闭草稿恢复")).OnClick(func() { d.open.Set(false) }).Disabled(a.busy)
			ui.Button(tr("刷新草稿列表")).OnClick(a.showDrafts).Disabled(a.busy)
			ui.Button(tr("载入所选草稿")).OnClick(a.loadDraft).Disabled(func() bool { return a.busy.Get() || d.selected.Get() == nil })
			ui.Button(tr("草稿另存副本")).OnClick(a.copyDraft).Disabled(func() bool { return a.busy.Get() || d.selected.Get() == nil })
			ui.Button(tr("丢弃所选草稿")).OnClick(a.discardDraft).Disabled(func() bool { return a.busy.Get() || d.selected.Get() == nil || !d.confirmDiscard.Get() })
		})
	})
}
