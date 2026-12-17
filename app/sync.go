package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// WebDAV two-way sync, following the original's YajiDAVEngine: plain files at
// the DAV root, no remote metadata, no tombstones. Deletions and renames are
// never propagated. A local baseline of hashes tells which side changed, so an
// unchanged survivor of a one-sided deletion stays put while real edits sync.
// Two edits of the same note keep both copies (<name>.conflict-<hash>.md).

// davItem is one resource a listing returns, as a slash separated path
// relative to the DAV root.
type davItem struct {
	Path string
	Dir  bool
}

// davRemote is the transport the merge needs. The engine never deletes.
type davRemote interface {
	list(folder string) ([]davItem, error)
	get(path string) ([]byte, string, bool, error) // body, strong ETag, found, error
	put(path string, data []byte, ifMatch string) (int, error)
	mkcol(folder string) error
}

type syncReport struct {
	Uploads, Downloads int
}

func (r syncReport) String() string {
	return fmt.Sprintf("同步完成：上传 %d，下载 %d（不传播删除）", r.Uploads, r.Downloads)
}

const (
	syncBudget        = 128 << 20 // bytes per run, as the original's budget
	syncMaxFile       = 50 << 20
	syncStateDirName  = ".yaji-webdav"
	syncBaselineName  = "baseline.json"
	syncConflictInfix = ".conflict-"
)

// syncPaths walks the local library and returns the files the original syncs:
// Markdown notes and the attachments under an "i" directory. Hidden paths,
// trash and symlinks never participate.
func syncLocalSnapshot(root string) (map[string][]byte, error) {
	files := map[string][]byte{}
	legacyObjects := false
	if _, err := os.Lstat(filepath.Join(root, ".yaji-sync.json")); err == nil {
		legacyObjects = true
	}
	consumed := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.Type()&os.ModeSymlink != 0 || !syncAllowed(rel) || (legacyObjects && rel == "objects") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !syncIsFile(rel) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > syncMaxFile {
			return fmt.Errorf("文件过大或类型无效：%s", rel)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		consumed += len(body)
		if consumed > syncBudget {
			return errors.New("单次同步超过 128 MB")
		}
		files[rel] = body
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

// syncRemotePaths lists the collection recursively into slash separated paths.
func syncRemotePaths(rem davRemote) (map[string]bool, error) {
	files := map[string]bool{}
	pending := []string{""}
	visited := map[string]bool{}
	legacyObjects := false
	for len(pending) > 0 {
		folder := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if visited[folder] {
			continue
		}
		visited[folder] = true
		if len(visited)+len(files) > 10000 {
			return nil, errors.New("WebDAV 文件数量过多")
		}
		items, err := rem.list(folder)
		if err != nil {
			return nil, err
		}
		if folder == "" {
			for _, item := range items {
				if item.Path == ".yaji-sync.json" {
					legacyObjects = true
				}
			}
		}
		for _, item := range items {
			rel := item.Path
			if rel == "" || !syncAllowed(rel) || (legacyObjects && rel == "objects") {
				continue
			}
			if parent := syncParent(rel); parent != folder {
				return nil, fmt.Errorf("WebDAV Depth 1 返回非直接子项：%s", rel)
			}
			if item.Dir {
				pending = append(pending, rel)
			} else if syncIsFile(rel) {
				files[rel] = true
			}
		}
	}
	return files, nil
}

func syncParent(rel string) string {
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		return rel[:i]
	}
	return ""
}

func syncAllowed(path string) bool {
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return false
	}
	for _, part := range parts {
		if part == "" || strings.HasPrefix(part, ".") || part == "Trash" ||
			strings.ContainsAny(part, "\\\x00") {
			return false
		}
	}
	return true
}

func syncIsFile(path string) bool {
	if strings.HasSuffix(strings.ToLower(path), ".md") {
		return true
	}
	parts := strings.Split(path, "/")
	for _, part := range parts[:len(parts)-1] {
		if part == "i" {
			return true
		}
	}
	return false
}

// syncStateDir is the per-endpoint local directory holding the baseline and
// the backups of anything the merge overwrote. It lives inside the library but
// stays hidden, so neither the note list nor the sync itself sees it.
func syncStateDir(root, endpoint string) (string, error) {
	state := filepath.Join(root, syncStateDirName, digest([]byte(endpoint)))
	for _, dir := range []string{filepath.Join(root, syncStateDirName), state} {
		if info, err := os.Lstat(dir); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("本地状态路径包含符号链接")
		}
	}
	if err := os.MkdirAll(state, 0700); err != nil {
		return "", err
	}
	return state, nil
}

func loadBaseline(path string) map[string]string {
	baseline := map[string]string{}
	raw, err := os.ReadFile(path)
	if err != nil {
		return baseline
	}
	_ = json.Unmarshal(raw, &baseline)
	if baseline == nil {
		baseline = map[string]string{}
	}
	return baseline
}

func saveBaseline(path string, baseline map[string]string) error {
	body, err := json.Marshal(baseline)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".baseline-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(body); err == nil {
		err = f.Sync()
	} else {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// syncLocalBody reads a note from disk for the pre-write check.
func syncLocalBody(lib *library, rel string) ([]byte, bool, error) {
	path, err := lib.path(rel)
	if err != nil {
		return nil, false, err
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() || info.Size() > syncMaxFile {
		return nil, false, fmt.Errorf("文件过大或类型无效：%s", rel)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	return body, true, nil
}

func syncWriteAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".sync-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err == nil {
		err = f.Sync()
	} else {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// syncApply writes one file into the library: a new file appears exclusively,
// an overwrite keeps the replaced bytes under the state directory first.
func syncApply(lib *library, state, rel string, data []byte, expected []byte, hadExpected bool) error {
	path, err := lib.path(rel)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(rel); dir != "." {
		if err := syncMkdirLocal(lib, dir); err != nil {
			return err
		}
	}
	if hadExpected {
		stamp := time.Now().Format("20060102-150405")
		backup := filepath.Join(state, "backups", stamp, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(backup), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(backup, expected, 0600); err != nil {
			return err
		}
		return syncWriteAtomic(path, data)
	}
	return writeExclusive(path, data, 0644)
}

// syncMkdirLocal creates the folders of a relative path one by one, refusing to
// walk through a symlink.
func syncMkdirLocal(lib *library, dir string) error {
	current := lib.root
	for _, part := range strings.Split(dir, "/") {
		if part == "" || strings.HasPrefix(part, ".") {
			return errors.New("本地路径无效")
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return errors.New("本地路径包含符号链接")
			}
			continue
		}
		if !os.IsNotExist(err) {
			return err
		}
		if err := os.Mkdir(current, 0755); err != nil && !os.IsExist(err) {
			return err
		}
	}
	return nil
}

// syncLibrary runs one merge pass. It returns how many files it uploaded and
// downloaded; the caller reports the counts as the original does.
func syncLibrary(rem davRemote, lib *library, endpoint string) (syncReport, error) {
	var report syncReport
	state, err := syncStateDir(lib.root, endpoint)
	if err != nil {
		return report, err
	}
	baselinePath := filepath.Join(state, syncBaselineName)
	baseline := loadBaseline(baselinePath)
	local, err := syncLocalSnapshot(lib.root)
	if err != nil {
		return report, err
	}
	remote, err := syncRemotePaths(rem)
	if err != nil {
		return report, err
	}
	paths := make([]string, 0, len(local)+len(remote))
	seen := map[string]bool{}
	for path := range local {
		paths = append(paths, path)
		seen[path] = true
	}
	for path := range remote {
		if !seen[path] {
			paths = append(paths, path)
		}
	}
	// Attachments precede Markdown so a downloaded note never leads its images.
	sort.Slice(paths, func(i, j int) bool {
		a, b := strings.HasSuffix(strings.ToLower(paths[i]), ".md"), strings.HasSuffix(strings.ToLower(paths[j]), ".md")
		if a == b {
			return paths[i] < paths[j]
		}
		return !a
	})
	consumed := 0
	for _, path := range paths {
		body, hasLocal := local[path]
		var stored []byte
		var etag string
		hasRemote := remote[path]
		if hasRemote {
			data, tag, found, err := rem.get(path)
			if err != nil {
				return report, err
			}
			if !found {
				hasRemote = false
			} else {
				stored, etag = data, tag
				consumed += len(data)
			}
		}
		if consumed > syncBudget {
			return report, errors.New("单次同步超过 128 MB")
		}
		// The library may have changed while the merge was running.
		disk, diskHas, err := syncLocalBody(lib, path)
		if err != nil {
			return report, err
		}
		if diskHas != hasLocal || (hasLocal && digest(disk) != digest(body)) {
			return report, fmt.Errorf("本地文件已有修改，请重试：%s", path)
		}
		if hasLocal == hasRemote && (!hasLocal || digest(body) == digest(stored)) {
			if hasLocal {
				baseline[path] = digest(body)
			}
			continue
		}
		old, hasOld := baseline[path]
		// A deletion alone must neither erase nor resurrect unchanged content.
		if hasLocal != hasRemote && hasOld {
			survivor, survivorLocal := body, hasLocal
			if !survivorLocal {
				survivor = stored
			}
			if digest(survivor) == old {
				continue
			}
		}
		switch {
		case hasLocal && (!hasRemote || (hasOld && digest(stored) == old)):
			if hasRemote && !strongETag(etag) {
				return report, fmt.Errorf("服务器未提供强 ETag，拒绝覆盖：%s", path)
			}
			status, err := rem.put(path, body, etag)
			if err != nil {
				return report, err
			}
			if status != 200 && status != 201 && status != 204 {
				return report, fmt.Errorf("条件上传失败 HTTP %d，请重试：%s", status, path)
			}
			baseline[path] = digest(body)
			report.Uploads++
		case hasRemote && (!hasLocal || (hasOld && digest(body) == old)):
			if err := syncApply(lib, state, path, stored, body, hasLocal); err != nil {
				return report, err
			}
			baseline[path] = digest(stored)
			report.Downloads++
		case hasLocal && hasRemote:
			if !strings.HasSuffix(strings.ToLower(path), ".md") || strings.Contains(path, "i/") {
				return report, fmt.Errorf("同名附件冲突，两端均已保留，请手动处理：%s", path)
			}
			copyPath := strings.TrimSuffix(path, ".md") + syncConflictInfix + digest(body) + ".md"
			existing, existingHas, err := syncLocalBody(lib, copyPath)
			if err != nil {
				return report, err
			}
			if existingHas && digest(existing) != digest(body) {
				return report, fmt.Errorf("冲突副本路径已占用：%s", copyPath)
			}
			if !existingHas {
				if err := syncApply(lib, state, copyPath, body, nil, false); err != nil {
					return report, err
				}
			}
			remoteCopy, _, found, err := rem.get(copyPath)
			if err != nil {
				return report, err
			}
			if !found {
				if _, err := rem.put(copyPath, body, ""); err != nil {
					return report, err
				}
			} else if digest(remoteCopy) != digest(body) {
				return report, fmt.Errorf("远程冲突副本路径已占用：%s", copyPath)
			}
			if err := syncApply(lib, state, path, stored, body, true); err != nil {
				return report, err
			}
			baseline[copyPath] = digest(body)
			baseline[path] = digest(stored)
			report.Uploads++
			report.Downloads++
		}
		if err := saveBaseline(baselinePath, baseline); err != nil {
			return report, err
		}
	}
	return report, saveBaseline(baselinePath, baseline)
}

// strongETag accepts only the strong validators the original trusts.
func strongETag(value string) bool {
	if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return false
	}
	for _, r := range value[1 : len(value)-1] {
		if r == 0x21 || (r >= 0x23 && r <= 0x7E) || (r >= 0x80 && r <= 0xFF) {
			continue
		}
		return false
	}
	return true
}

// httpRemote is the real transport: plain WebDAV over the configured address.
type httpRemote struct {
	base     string // endpoint with a trailing slash
	user     string
	password string
}

func newHTTPRemote(rawURL, user, password string) (*httpRemote, error) {
	endpoint, err := webdavEndpoint(rawURL)
	if err != nil {
		return nil, err
	}
	return &httpRemote{base: endpoint.String(), user: user, password: password}, nil
}

func (r *httpRemote) href(rel string) (string, error) {
	if rel == "" {
		return r.base, nil
	}
	parts := strings.Split(rel, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\\\x00") {
			return "", errors.New("路径无效")
		}
	}
	return r.base + escapePath(rel), nil
}

func (r *httpRemote) do(method, href string, body []byte, headers map[string]string) (int, []byte, string, error) {
	req, err := newDAVRequest(method, href, body, r.user, r.password)
	if err != nil {
		return 0, nil, "", err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	client := davClient()
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, "", fmt.Errorf("%s 失败：%v", method, err)
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if readErr != nil {
		return resp.StatusCode, nil, "", readErr
	}
	if resp.StatusCode == 301 || resp.StatusCode == 302 || resp.StatusCode == 307 || resp.StatusCode == 308 {
		return resp.StatusCode, raw, "", errors.New("不允许重定向")
	}
	return resp.StatusCode, raw, resp.Header.Get("ETag"), nil
}

func (r *httpRemote) list(folder string) ([]davItem, error) {
	href, err := r.href(folder)
	if err != nil {
		return nil, err
	}
	body := `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/></d:prop></d:propfind>`
	status, raw, _, err := r.do("PROPFIND", href, []byte(body), map[string]string{
		"Depth": "1", "Content-Type": "application/xml; charset=utf-8",
	})
	if err != nil {
		return nil, err
	}
	if status == 401 {
		return nil, errors.New("WebDAV 登录被拒绝（401）：请核对用户名/密码，以及地址路径的大小写是否与服务端完全一致")
	}
	if status != 207 {
		return nil, fmt.Errorf("读取 WebDAV 目录失败 HTTP %d", status)
	}
	entries, err := davListEntries(raw)
	if err != nil {
		return nil, err
	}
	items := make([]davItem, 0, len(entries))
	for _, entry := range entries {
		rel, ok := r.relative(entry.Href)
		if !ok {
			return nil, errors.New("WebDAV 返回越界地址")
		}
		if rel == folder {
			continue
		}
		items = append(items, davItem{Path: rel, Dir: entry.Dir})
	}
	return items, nil
}

// relative maps a listed href onto a slash separated path below the endpoint,
// rejecting anything that escapes it.
func (r *httpRemote) relative(href string) (string, bool) {
	base, err := parseEndpoint(r.base)
	if err != nil {
		return "", false
	}
	u, err := base.Parse(href)
	if err != nil || u.Scheme != base.Scheme || u.Host != base.Host || u.User != nil {
		return "", false
	}
	prefix := strings.TrimSuffix(base.Path, "/") + "/"
	if !strings.HasPrefix(u.Path, prefix) {
		return "", false
	}
	return strings.Trim(u.Path[len(prefix):], "/"), true
}

func (r *httpRemote) get(path string) ([]byte, string, bool, error) {
	href, err := r.href(path)
	if err != nil {
		return nil, "", false, err
	}
	status, raw, etag, err := r.do("GET", href, nil, nil)
	if err != nil {
		return nil, "", false, err
	}
	switch {
	case status == 200:
		return raw, etag, true, nil
	case status == 404:
		return nil, "", false, nil
	case status == 401 || status == 403:
		return nil, "", false, errors.New("用户名或密码不正确")
	case status >= 300 && status < 400:
		return nil, "", false, errors.New("不允许重定向")
	default:
		return nil, "", false, fmt.Errorf("下载失败 HTTP %d，请重试：%s", status, path)
	}
}

func (r *httpRemote) put(path string, data []byte, ifMatch string) (int, error) {
	href, err := r.href(path)
	if err != nil {
		return 0, err
	}
	headers := map[string]string{"Content-Type": "application/octet-stream"}
	if ifMatch != "" {
		headers["If-Match"] = ifMatch
	} else {
		headers["If-None-Match"] = "*"
	}
	status, _, _, err := r.do("PUT", href, data, headers)
	if err != nil {
		return 0, err
	}
	if status == 409 || status == 412 {
		return status, nil // reported by the caller as a retry needed
	}
	if status < 200 || status >= 300 {
		return status, fmt.Errorf("上传失败 HTTP %d：%s", status, path)
	}
	return status, nil
}

func (r *httpRemote) mkcol(folder string) error {
	href, err := r.href(folder)
	if err != nil {
		return err
	}
	status, _, _, err := r.do("MKCOL", href, nil, nil)
	if err != nil {
		return err
	}
	if status == 201 || status == 405 {
		return nil
	}
	return fmt.Errorf("创建目录失败 HTTP %d", status)
}
