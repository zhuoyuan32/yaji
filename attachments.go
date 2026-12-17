package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/egoist/mygo"
)

// File ▸ Clean Unused Attachments, as the original's storage.findOrphanAttachments:
// the files under a folder's i/ and files/ that no note in the library refers to.
// A trashed note keeps what it points at by file name, so restoring it brings the
// picture back with it.

// attachmentRefs matches a Markdown link or image target, which is how a note
// names an attachment.
var attachmentRefs = regexp.MustCompile(`!?\[[^\]]*\]\(\s*<?([^)>]+)>?\s*\)`)

// trashDirName is the library's own trash, where notes go before they are gone.
const trashDirName = ".yaji-trash"

// attachmentDirNames are the folders a note keeps its files in.
var attachmentDirNames = map[string]bool{"i": true, "files": true}

// orphanAttachments lists the attachment files nothing refers to, as paths from
// the library root.
func (l *library) orphanAttachments() ([]string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var notes, trashNotes, attachments []string
	err := filepath.WalkDir(l.root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == l.root {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			// The library's own trash is read; its history and the rest of the
			// hidden folders are not.
			if name == trashDirName && d.IsDir() {
				return nil
			}
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(l.root, path)
		if err != nil {
			return err
		}
		switch {
		case isNoteFile(name):
			if isTrashedRel(rel) {
				trashNotes = append(trashNotes, path)
			} else {
				notes = append(notes, path)
			}
		case isAttachmentRel(rel):
			attachments = append(attachments, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	referenced := map[string]bool{}
	for _, note := range notes {
		body, err := os.ReadFile(note)
		if err != nil {
			return nil, err
		}
		for _, ref := range attachmentRefKeys(string(body), note) {
			referenced[ref] = true
		}
	}
	// What the Trash holds is kept by name: the note's own `/i/` resolves
	// against the Trash folder, while a restore puts it back where the
	// attachment lives.
	trashNames := map[string]bool{}
	for _, note := range trashNotes {
		body, err := os.ReadFile(note)
		if err != nil {
			continue
		}
		for _, ref := range attachmentRefs.FindAllStringSubmatch(string(body), -1) {
			trashNames[filepath.Base(strings.TrimSpace(ref[1]))] = true
		}
	}

	var orphans []string
	for _, path := range attachments {
		rel, err := filepath.Rel(l.root, path)
		if err != nil {
			return nil, err
		}
		if referenced[path] || trashNames[filepath.Base(path)] {
			continue
		}
		// A reference may name the real path where the walk found the link
		// path, or the other way round: compare both spellings.
		if resolved, err := filepath.EvalSymlinks(path); err == nil && referenced[resolved] {
			continue
		}
		orphans = append(orphans, rel)
	}
	sort.Strings(orphans)
	return orphans, nil
}

// attachmentRefKeys is every attachment path a note body names: the reference
// resolved against the note's folder first, then against the library root, as
// the preview resolves it. Both the path as walked and its real path count, so a
// library reached through a symlink does not make everything look unused.
func attachmentRefKeys(body, notePath string) []string {
	var keys []string
	add := func(path string) {
		if path == "" {
			return
		}
		keys = append(keys, path)
		if resolved, err := filepath.EvalSymlinks(path); err == nil && resolved != path {
			keys = append(keys, resolved)
		}
	}
	dir := filepath.Dir(notePath)
	for _, match := range attachmentRefs.FindAllStringSubmatch(body, -1) {
		ref := strings.TrimSpace(match[1])
		if ref == "" || strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
			continue
		}
		add(filepath.Clean(filepath.Join(dir, ref)))
		add(filepath.Clean(filepath.Join(dir, strings.TrimPrefix(ref, "/"))))
	}
	return keys
}

// isNoteFile says whether name is a note, matching the extension in any case.
func isNoteFile(name string) bool { return isNoteExt(filepath.Ext(name)) }

// isAttachmentRel says whether rel sits under one of the attachment folders.
func isAttachmentRel(rel string) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for _, part := range parts[:len(parts)-1] {
		if attachmentDirNames[part] {
			return true
		}
	}
	return false
}

// isTrashedRel says whether rel is inside the library's Trash.
func isTrashedRel(rel string) bool {
	return strings.HasPrefix(filepath.ToSlash(rel), trashDirName+"/")
}

// cleanUnusedAttachments is File ▸ Clean Unused Attachments: find, confirm, and
// move to the Trash.
func (a *notebookApp) cleanUnusedAttachments() {
	if a.busy.Peek() {
		return
	}
	lib := a.lib
	a.runIO(func() (func(), error) {
		orphans, err := lib.orphanAttachments()
		if err != nil {
			return nil, err
		}
		if len(orphans) == 0 {
			return func() { a.status.Set(tr("没有未使用的附件")) }, nil
		}
		answer, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:             a.win,
			Type:               mygo.MessageQuestion,
			Title:              tr("清理未使用的附件"),
			Message:            trf("把 %d 个未使用的附件移入废纸篓？", len(orphans)),
			Detail:             tr("它们没有被任何笔记引用；移入废纸篓后仍可找回。"),
			Buttons:            []string{tr("移入废纸篓"), tr("取消")},
			DefaultButton:      0,
			CancelButton:       1,
			DestructiveButtons: []int{0},
		})
		if err != nil || answer.Button != 0 {
			return nil, err
		}
		moved, failures := lib.removeAttachments(orphans)
		return func() {
			if moved > 0 {
				a.status.Set(trf("已把 %d 个未使用附件移入废纸篓", moved))
			}
			if failures > 0 {
				a.status.Set(trf("%d 个附件没能移走", failures))
			}
		}, nil
	})
}

// removeAttachments moves the given attachments to the Trash and says how many
// went and how many stayed.
func (l *library) removeAttachments(rels []string) (int, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	moved, failed := 0, 0
	for _, rel := range rels {
		path, err := l.path(rel)
		if err != nil {
			failed++
			continue
		}
		if err := moveToSystemTrash(path); err != nil {
			failed++
			continue
		}
		moved++
	}
	return moved, failed
}
