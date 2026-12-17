package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func makeDraft(t *testing.T, lib *library, path, base, body string) draftRecord {
	t.Helper()
	id, err := newDraftID()
	if err != nil {
		t.Fatal(err)
	}
	r := draftRecord{Version: 1, ID: id, Library: lib.root, Path: path, BaseRevision: digest([]byte(base)), Body: body, BodyDigest: digest([]byte(body)), Updated: time.Now().UTC(), Anchor: 1, Caret: 2}
	r.Checksum = r.checksum()
	return r
}
func TestDraftStoreRoundTripPrivateAndIndependent(t *testing.T) {
	lib := testLibrary(t)
	store := &draftStore{root: filepath.Join(t.TempDir(), "preferences.json.drafts")}
	if got, err := store.list(); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	if _, err := os.Stat(store.root); !os.IsNotExist(err) {
		t.Fatal("listing created directory")
	}
	body := "---\r\ntitle: 草稿\r\n---\r\n<table>保留 😀</table>\r\n"
	r := makeDraft(t, lib, "工作/笔记.md", "原文", body)
	if err := store.write(r); err != nil {
		t.Fatal(err)
	}
	got, err := store.read(r.ID, r.Checksum)
	if err != nil || got != r {
		t.Fatal(got, err)
	}
	for _, path := range []string{store.root, filepath.Join(store.root, r.ID+".json")} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatal("not private", info, err)
		}
	}
	other := makeDraft(t, lib, r.Path, "原文", "另一进程独立草稿")
	secondProcess := &draftStore{root: store.root}
	if err := secondProcess.write(other); err != nil {
		t.Fatal(err)
	}
	items, err := store.list()
	if err != nil || len(items) != 2 || items[0].ID != other.ID {
		t.Fatal(items, err)
	}
	if _, err := store.read(r.ID, r.Checksum); err != nil {
		t.Fatal("other session replaced draft", err)
	}
	files, _ := os.ReadDir(store.root)
	for _, f := range files {
		if strings.HasPrefix(f.Name(), ".draft-") {
			t.Fatal("temporary file leaked")
		}
	}
}

func TestDraftStoreRejectsInvalidAndCorruptRecords(t *testing.T) {
	lib := testLibrary(t)
	for _, kind := range []string{"absolute", "traversal", "hidden", "attachment", "extension", "library", "version", "id", "revision", "body-hash", "checksum", "selection"} {
		t.Run(kind, func(t *testing.T) {
			store := &draftStore{root: filepath.Join(t.TempDir(), "drafts")}
			r := makeDraft(t, lib, "笔记.md", "原文", "草稿")
			switch kind {
			case "absolute":
				r.Path = "/outside.md"
			case "traversal":
				r.Path = "../outside.md"
			case "hidden":
				r.Path = ".hidden/secret.md"
			case "attachment":
				r.Path = "assets/image.md"
			case "extension":
				r.Path = "notes.rtf"
			case "library":
				r.Library = "relative"
			case "version":
				r.Version = 2
			case "id":
				r.ID = "../../outside"
			case "revision":
				r.BaseRevision = "invalid"
			case "body-hash":
				r.Body += "changed"
			case "selection":
				r.Caret = -1
			}
			r.Checksum = r.checksum()
			if kind == "checksum" {
				r.Checksum = strings.Repeat("0", 64)
			}
			if err := store.write(r); err == nil {
				t.Fatal("invalid draft accepted")
			}
		})
	}
	store := &draftStore{root: filepath.Join(t.TempDir(), "drafts")}
	r := makeDraft(t, lib, "笔记.md", "原文", "完整草稿")
	if err := store.write(r); err != nil {
		t.Fatal(err)
	}
	badID, _ := newDraftID()
	badPath := filepath.Join(store.root, badID+".json")
	bad := []byte("{\"version\":1,\"body\":\"truncated")
	if err := os.WriteFile(badPath, bad, 0600); err != nil {
		t.Fatal(err)
	}
	items, err := store.list()
	if err == nil || len(items) != 1 || items[0].ID != r.ID {
		t.Fatal("corrupt entry hid good recovery", items, err)
	}
	if data, _ := os.ReadFile(badPath); string(data) != string(bad) {
		t.Fatal("corrupt entry deleted or changed")
	}
}

func TestDraftStoreStaleCleanupAndSymlinkProtection(t *testing.T) {
	lib := testLibrary(t)
	store := &draftStore{root: filepath.Join(t.TempDir(), "drafts")}
	old := makeDraft(t, lib, "笔记.md", "原文", "旧草稿")
	if err := store.write(old); err != nil {
		t.Fatal(err)
	}
	newer := old
	newer.Body = "更新的本地编辑"
	newer.BodyDigest = digest([]byte(newer.Body))
	newer.Updated = newer.Updated.Add(time.Second)
	newer.Checksum = newer.checksum()
	if err := store.write(newer); err != nil {
		t.Fatal(err)
	}
	if err := store.remove(old.ID, old.BodyDigest, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := store.read(newer.ID, newer.Checksum); err != nil {
		t.Fatal("old save removed newer checkpoint", err)
	}
	if err := store.remove(old.ID, "", old.Checksum); err == nil {
		t.Fatal("stale discard accepted")
	}
	if _, err := store.read(old.ID, old.Checksum); err == nil {
		t.Fatal("stale preview accepted")
	}
	if err := store.remove(newer.ID, "", newer.Checksum); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.json")
	b, _ := json.Marshal(newer)
	if err := os.WriteFile(outside, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(store.root, newer.ID+".json")); err != nil {
		t.Fatal(err)
	}
	if err := store.write(newer); err == nil {
		t.Fatal("write through symlink")
	}
	if _, err := store.read(newer.ID, ""); err == nil {
		t.Fatal("read through symlink")
	}
	if err := store.remove(newer.ID, "", newer.Checksum); err == nil {
		t.Fatal("removed symlink target")
	}
	if got, _ := os.ReadFile(outside); string(got) != string(b) {
		t.Fatal("outside target changed")
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(store.root, alias); err != nil {
		t.Fatal(err)
	}
	if err := (&draftStore{root: alias}).write(old); err == nil {
		t.Fatal("symlink root accepted")
	}
}
