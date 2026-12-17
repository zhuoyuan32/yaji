package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Recovery data is private application data, never written into a note library.
// Each editing session gets its own random ID; another process cannot replace
// its checkpoint merely by opening the same library and relative note path.
type draftRecord struct {
	Version      int       `json:"version"`
	ID           string    `json:"id"`
	Library      string    `json:"library"`
	Path         string    `json:"path"`
	BaseRevision string    `json:"baseRevision"`
	Body         string    `json:"body"`
	BodyDigest   string    `json:"bodyDigest"`
	Updated      time.Time `json:"updated"`
	Anchor       int       `json:"anchor"`
	Caret        int       `json:"caret"`
	Checksum     string    `json:"checksum"`
}

type draftStore struct {
	root string
	mu   sync.Mutex
}

func newDraftID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(id[:]), nil
}
func validDraftID(id string) bool {
	if len(id) != 32 || id != strings.ToLower(id) {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}
func validDraftPath(path string) bool {
	if path == "" || filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	parts := strings.Split(path, string(os.PathSeparator))
	for i, part := range parts {
		if strings.HasPrefix(part, ".") || (i < len(parts)-1 && (part == "i" || part == "assets")) {
			return false
		}
	}
	return isNotePath(path)
}
func (r draftRecord) checksum() string {
	r.Checksum = ""
	b, _ := json.Marshal(r)
	return digest(b)
}
func (r draftRecord) validate() error {
	if r.Version != 1 || !validDraftID(r.ID) || !filepath.IsAbs(r.Library) || filepath.Clean(r.Library) != r.Library || !validDraftPath(r.Path) || !validHistoryRevision(r.BaseRevision) || !utf8.ValidString(r.Body) || r.Updated.IsZero() || r.Anchor < 0 || r.Caret < 0 {
		return errors.New("草稿格式或路径无效，已保留原文件")
	}
	if r.BodyDigest != digest([]byte(r.Body)) || r.Checksum != r.checksum() {
		return errors.New("草稿校验失败，已保留原文件")
	}
	return nil
}

func (s *draftStore) directory(create bool) error {
	if s.root == "" {
		return errors.New("草稿目录不可用")
	}
	if create {
		if err := os.MkdirAll(s.root, 0700); err != nil {
			return err
		}
	}
	return requireFolder(s.root)
}
func (s *draftStore) readLocked(id string) (draftRecord, error) {
	if !validDraftID(id) {
		return draftRecord{}, errors.New("无效的草稿标识")
	}
	if err := s.directory(false); err != nil {
		return draftRecord{}, err
	}
	b, _, err := readRegularNote(filepath.Join(s.root, id+".json"))
	if err != nil {
		return draftRecord{}, err
	}
	var r draftRecord
	if err := json.Unmarshal(b, &r); err != nil {
		return r, err
	}
	if r.ID != id {
		return r, errors.New("草稿标识不匹配")
	}
	return r, r.validate()
}
func (s *draftStore) read(id, expected string) (draftRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.readLocked(id)
	if err == nil && expected != "" && r.Checksum != expected {
		err = errors.New("草稿已变化，请刷新草稿列表后重试")
	}
	return r, err
}
func (s *draftStore) write(r draftRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := r.validate(); err != nil {
		return err
	}
	if err := s.directory(true); err != nil {
		return err
	}
	guard, err := lockDraftDirectory(s.root)
	if err != nil {
		return err
	}
	defer guard.Close()
	path := filepath.Join(s.root, r.ID+".json")
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("草稿目标不是普通文件")
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(s.root, ".draft-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

// A successful older save may only remove the exact body it persisted. A
// newer checkpoint with different content must survive that save's callback.
func (s *draftStore) remove(id, bodyDigest, checksum string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.directory(false); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	guard, err := lockDraftDirectory(s.root)
	if err != nil {
		return err
	}
	defer guard.Close()
	r, err := s.readLocked(id)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if bodyDigest != "" && r.BodyDigest != bodyDigest {
		return nil
	}
	if checksum != "" && r.Checksum != checksum {
		return errors.New("草稿已变化，未删除")
	}
	return os.Remove(filepath.Join(s.root, id+".json"))
}
func (s *draftStore) list() ([]draftRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := []draftRecord{}
	if err := s.directory(false); err != nil {
		if os.IsNotExist(err) {
			return result, nil
		}
		return result, err
	}
	files, err := os.ReadDir(s.root)
	if err != nil {
		return result, err
	}
	invalid := 0
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(f.Name(), ".json")
		r, err := s.readLocked(id)
		if err != nil {
			invalid++
			continue
		}
		result = append(result, r)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Updated.Equal(result[j].Updated) {
			return result[i].ID < result[j].ID
		}
		return result[i].Updated.After(result[j].Updated)
	})
	if invalid > 0 {
		return result, fmt.Errorf("%d 份草稿无法校验，原文件已保留", invalid)
	}
	return result, nil
}
