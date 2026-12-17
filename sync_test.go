package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// davFixture is a tiny WebDAV collection on disk: PROPFIND Depth 1, GET, PUT
// and MKCOL with strong ETags. It is the server the sync tests talk to, so the
// merge exercises the real HTTP transport instead of a stub.
type davFixture struct {
	t    *testing.T
	root string
	mu   sync.Mutex
	puts int
	gets int
}

func newDAVFixture(t *testing.T) (*davFixture, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	f := &davFixture{t: t, root: dir}
	server := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(server.Close)
	return f, server
}

func (f *davFixture) rel(r *http.Request) (string, bool) {
	rest := strings.TrimPrefix(r.URL.Path, "/dav/")
	if rest == r.URL.Path {
		return "", false
	}
	return strings.Trim(rest, "/"), true
}

func (f *davFixture) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rel, ok := f.rel(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	target := filepath.Join(f.root, filepath.FromSlash(rel))
	if !strings.HasPrefix(target, f.root) {
		http.Error(w, "outside", http.StatusForbidden)
		return
	}
	switch r.Method {
	case "PROPFIND":
		info, err := os.Stat(target)
		if err != nil || !info.IsDir() {
			http.NotFound(w, r)
			return
		}
		f.writeMultistatus(w, r, rel, target)
	case "MKCOL":
		if err := os.Mkdir(target, 0755); err != nil {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusCreated)
	case "GET":
		body, err := os.ReadFile(target)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		f.gets++
		w.Header().Set("ETag", etagOf(body))
		w.Write(body)
	case "PUT":
		existing, readErr := os.ReadFile(target)
		if match := r.Header.Get("If-Match"); match != "" {
			if readErr != nil || etagOf(existing) != match {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
		}
		if r.Header.Get("If-None-Match") == "*" && readErr == nil {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		buf := new(strings.Builder)
		if _, err := copyAll(buf, r); err != nil {
			http.Error(w, "read", http.StatusBadRequest)
			return
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			http.Error(w, "mkdir", http.StatusConflict)
			return
		}
		if err := os.WriteFile(target, []byte(buf.String()), 0644); err != nil {
			http.Error(w, "write", http.StatusInternalServerError)
			return
		}
		f.puts++
		if readErr == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusCreated)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func copyAll(buf *strings.Builder, r *http.Request) (int, error) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return 0, err
	}
	buf.Write(raw)
	return len(raw), nil
}

func etagOf(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

type multiStatus struct {
	XMLName   xml.Name       `xml:"d:multistatus"`
	Namespace string         `xml:"xmlns:d,attr"`
	Responses []davResponseX `xml:"d:response"`
}

type davResponseX struct {
	Href     string    `xml:"d:href"`
	Propstat propstatX `xml:"d:propstat"`
}

type propstatX struct {
	Prop   propX  `xml:"d:prop"`
	Status string `xml:"d:status"`
}

type propX struct {
	ResourceType resourceTypeX `xml:"d:resourcetype"`
	Length       int64         `xml:"d:getcontentlength"`
	LastModified string        `xml:"d:getlastmodified"`
}

type resourceTypeX struct {
	Collection *struct{} `xml:"d:collection,omitempty"`
}

func (f *davFixture) writeMultistatus(w http.ResponseWriter, r *http.Request, rel, dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		http.Error(w, "read", http.StatusInternalServerError)
		return
	}
	status := "HTTP/1.1 200 OK"
	doc := multiStatus{Namespace: "DAV:"}
	add := func(path string, isDir bool, size int64, modified time.Time) {
		prop := propX{Length: size, LastModified: modified.UTC().Format(http.TimeFormat)}
		if isDir {
			prop = propX{ResourceType: resourceTypeX{Collection: &struct{}{}}, LastModified: modified.UTC().Format(http.TimeFormat)}
		}
		doc.Responses = append(doc.Responses, davResponseX{
			Href:     (&httpURL{path: "/dav/" + path}).String(),
			Propstat: propstatX{Prop: prop, Status: status},
		})
	}
	self := rel
	if self != "" {
		self += "/"
	}
	if info, err := os.Stat(dir); err == nil {
		add(self, true, 0, info.ModTime())
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		childRel := entry.Name()
		if rel != "" {
			childRel = rel + "/" + entry.Name()
		}
		add(childRel, info.IsDir(), info.Size(), info.ModTime())
	}
	body, err := xml.Marshal(doc)
	if err != nil {
		http.Error(w, "marshal", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(207)
	w.Write([]byte(xml.Header))
	w.Write(body)
}

// httpURL renders the href the way a real DAV server does: escaped, absolute
// path only.
type httpURL struct{ path string }

func (u *httpURL) String() string {
	parts := strings.Split(u.path, "/")
	for i, part := range parts {
		parts[i] = strings.ReplaceAll(part, " ", "%20")
	}
	return strings.Join(parts, "/")
}

func newTestLibrary(t *testing.T) *library {
	t.Helper()
	dir := t.TempDir()
	lib, err := openLibrary(dir)
	if err != nil {
		t.Fatalf("openLibrary: %v", err)
	}
	return lib
}

func writeLib(t *testing.T, lib *library, rel, body string) {
	t.Helper()
	path := filepath.Join(lib.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func readLib(t *testing.T, lib *library, rel string) (string, bool) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(lib.root, filepath.FromSlash(rel)))
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(body), true
}

func fixtureRemote(t *testing.T, server *httptest.Server) *httpRemote {
	t.Helper()
	rem, err := newHTTPRemote(server.URL+"/dav/", "", "")
	if err != nil {
		t.Fatalf("newHTTPRemote: %v", err)
	}
	return rem
}

func TestSyncUploadsLocalNotes(t *testing.T) {
	f, server := newDAVFixture(t)
	lib := newTestLibrary(t)
	writeLib(t, lib, "工作/计划.md", "# 计划\n\n本周\n")
	writeLib(t, lib, "日记.md", "今天\n")

	report, err := syncLibrary(fixtureRemote(t, server), lib, server.URL+"/dav/")
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if report.Uploads != 2 || report.Downloads != 0 {
		t.Fatalf("report = %+v, want 2 uploads 0 downloads", report)
	}
	for _, rel := range []string{"工作/计划.md", "日记.md"} {
		if _, err := os.Stat(filepath.Join(f.root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("remote missing %s: %v", rel, err)
		}
	}
	if got, _ := readLib(t, lib, "工作/计划.md"); got != "# 计划\n\n本周\n" {
		t.Fatalf("local content changed: %q", got)
	}
	if report.String() != "同步完成：上传 2，下载 0（不传播删除）" {
		t.Fatalf("report string = %q", report.String())
	}
}

func TestSyncDownloadsRemoteNotes(t *testing.T) {
	f, server := newDAVFixture(t)
	lib := newTestLibrary(t)
	if err := os.MkdirAll(filepath.Join(f.root, "工作"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.root, "工作", "远端.md"), []byte("远端正文\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// A hidden local file never takes part, and must stay where it is.
	if err := os.WriteFile(filepath.Join(lib.root, ".隐藏.md"), []byte("不参与\n"), 0644); err != nil {
		t.Fatal(err)
	}

	report, err := syncLibrary(fixtureRemote(t, server), lib, server.URL+"/dav/")
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if report.Downloads != 1 || report.Uploads != 0 {
		t.Fatalf("report = %+v, want 0 uploads 1 download", report)
	}
	body, ok := readLib(t, lib, "工作/远端.md")
	if !ok || body != "远端正文\n" {
		t.Fatalf("downloaded body = %q, present %v", body, ok)
	}
	if body, err := os.ReadFile(filepath.Join(lib.root, ".隐藏.md")); err != nil || string(body) != "不参与\n" {
		t.Fatalf("hidden local file was touched: %q err %v", string(body), err)
	}
}

func TestSyncSkipsIdenticalContent(t *testing.T) {
	f, server := newDAVFixture(t)
	lib := newTestLibrary(t)
	writeLib(t, lib, "相同.md", "一样\n")
	if err := os.WriteFile(filepath.Join(f.root, "相同.md"), []byte("一样\n"), 0644); err != nil {
		t.Fatal(err)
	}
	rem := fixtureRemote(t, server)
	report, err := syncLibrary(rem, lib, server.URL+"/dav/")
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if report.Uploads != 0 || report.Downloads != 0 {
		t.Fatalf("report = %+v, want nothing transferred", report)
	}
	if f.puts != 0 {
		t.Fatalf("server got %d PUTs, want 0", f.puts)
	}
	// A second pass is equally quiet.
	again, err := syncLibrary(rem, lib, server.URL+"/dav/")
	if err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if again.Uploads != 0 || again.Downloads != 0 {
		t.Fatalf("second report = %+v", again)
	}
}

func TestSyncKeepsBothOnConflict(t *testing.T) {
	f, server := newDAVFixture(t)
	lib := newTestLibrary(t)
	writeLib(t, lib, "冲突.md", "本地版本\n")
	if err := os.WriteFile(filepath.Join(f.root, "冲突.md"), []byte("远端版本\n"), 0644); err != nil {
		t.Fatal(err)
	}
	report, err := syncLibrary(fixtureRemote(t, server), lib, server.URL+"/dav/")
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if report.Uploads != 1 || report.Downloads != 1 {
		t.Fatalf("report = %+v, want one upload and one download", report)
	}
	remoteBody, _ := readLib(t, lib, "冲突.md")
	if remoteBody != "远端版本\n" {
		t.Fatalf("merge should take the remote body, got %q", remoteBody)
	}
	copyRel := "冲突.conflict-" + digest([]byte("本地版本\n")) + ".md"
	copyBody, ok := readLib(t, lib, copyRel)
	if !ok || copyBody != "本地版本\n" {
		t.Fatalf("conflict copy = %q present %v", copyBody, ok)
	}
	if body, err := os.ReadFile(filepath.Join(f.root, copyRel)); err != nil || string(body) != "本地版本\n" {
		t.Fatalf("remote conflict copy = %q err %v", string(body), err)
	}
	// Local backup of the replaced bytes is kept under the state directory.
	backups, _ := filepath.Glob(filepath.Join(lib.root, syncStateDirName, "*", "backups", "*", "冲突.md"))
	if len(backups) != 1 {
		t.Fatalf("backups = %v, want one", backups)
	}
	if body, err := os.ReadFile(backups[0]); err != nil || string(body) != "本地版本\n" {
		t.Fatalf("backup body = %q err %v", string(body), err)
	}
}

func TestSyncNeverPropagatesDeletes(t *testing.T) {
	f, server := newDAVFixture(t)
	lib := newTestLibrary(t)
	writeLib(t, lib, "保留.md", "内容\n")
	rem := fixtureRemote(t, server)
	if _, err := syncLibrary(rem, lib, server.URL+"/dav/"); err != nil {
		t.Fatalf("first sync: %v", err)
	}
	// The remote copy disappears; the local file must survive and stay quiet.
	if err := os.Remove(filepath.Join(f.root, "保留.md")); err != nil {
		t.Fatal(err)
	}
	report, err := syncLibrary(rem, lib, server.URL+"/dav/")
	if err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if report.Uploads != 0 || report.Downloads != 0 {
		t.Fatalf("report = %+v, want nothing", report)
	}
	if body, ok := readLib(t, lib, "保留.md"); !ok || body != "内容\n" {
		t.Fatalf("local note removed by sync: %q present %v", body, ok)
	}
	// An edited survivor uploads again.
	writeLib(t, lib, "保留.md", "内容改\n")
	report, err = syncLibrary(rem, lib, server.URL+"/dav/")
	if err != nil {
		t.Fatalf("third sync: %v", err)
	}
	if report.Uploads != 1 {
		t.Fatalf("report = %+v, want 1 upload", report)
	}
	if body, err := os.ReadFile(filepath.Join(f.root, "保留.md")); err != nil || string(body) != "内容改\n" {
		t.Fatalf("remote body = %q err %v", string(body), err)
	}
}

func TestSyncPushesLocalEditsAndPullsRemoteEdits(t *testing.T) {
	f, server := newDAVFixture(t)
	lib := newTestLibrary(t)
	writeLib(t, lib, "两边.md", "第一版\n")
	rem := fixtureRemote(t, server)
	if _, err := syncLibrary(rem, lib, server.URL+"/dav/"); err != nil {
		t.Fatalf("first sync: %v", err)
	}
	// Local edit only.
	writeLib(t, lib, "两边.md", "本地改\n")
	report, err := syncLibrary(rem, lib, server.URL+"/dav/")
	if err != nil {
		t.Fatalf("upload pass: %v", err)
	}
	if report.Uploads != 1 || report.Downloads != 0 {
		t.Fatalf("report = %+v, want 1 upload", report)
	}
	if body, _ := os.ReadFile(filepath.Join(f.root, "两边.md")); string(body) != "本地改\n" {
		t.Fatalf("remote body = %q", string(body))
	}
	// Remote edit only.
	if err := os.WriteFile(filepath.Join(f.root, "两边.md"), []byte("远端改\n"), 0644); err != nil {
		t.Fatal(err)
	}
	report, err = syncLibrary(rem, lib, server.URL+"/dav/")
	if err != nil {
		t.Fatalf("download pass: %v", err)
	}
	if report.Uploads != 0 || report.Downloads != 1 {
		t.Fatalf("report = %+v, want 1 download", report)
	}
	if body, _ := readLib(t, lib, "两边.md"); body != "远端改\n" {
		t.Fatalf("local body = %q", body)
	}
}

func TestSyncRefusesUploadWithoutStrongETag(t *testing.T) {
	lib := newTestLibrary(t)
	// A previous run recorded this base version, then the local note was
	// edited: the merge wants to upload and needs the remote validator.
	state, err := syncStateDir(lib.root, "https://dav.example/dav/")
	if err != nil {
		t.Fatalf("state dir: %v", err)
	}
	if err := saveBaseline(filepath.Join(state, syncBaselineName), map[string]string{
		"无标签.md": digest([]byte("旧内容\n")),
	}); err != nil {
		t.Fatalf("baseline: %v", err)
	}
	writeLib(t, lib, "无标签.md", "本地新内容\n")
	stub := &etaglessRemote{body: []byte("旧内容\n")}
	if _, err := syncLibrary(stub, lib, "https://dav.example/dav/"); err == nil ||
		!strings.Contains(err.Error(), "强 ETag") {
		t.Fatalf("err = %v, want a strong ETag refusal", err)
	}
	if stub.puts != 0 {
		t.Fatalf("uploads = %d, want 0", stub.puts)
	}
}

// etaglessRemote answers a listing and a GET without any ETag.
type etaglessRemote struct {
	body []byte
	puts int
}

func (r *etaglessRemote) list(folder string) ([]davItem, error) {
	if folder != "" {
		return nil, nil
	}
	return []davItem{{Path: "无标签.md"}}, nil
}

func (r *etaglessRemote) get(string) ([]byte, string, bool, error) {
	return r.body, "", true, nil
}

func (r *etaglessRemote) put(string, []byte, string) (int, error) {
	r.puts++
	return 200, nil
}

func (r *etaglessRemote) mkcol(string) error { return nil }

func TestSyncPathGuards(t *testing.T) {
	allowed := []string{"a.md", "工作/计划.md", "i/图.png"}
	for _, path := range allowed {
		if !syncAllowed(path) {
			t.Fatalf("%q should be allowed", path)
		}
	}
	rejected := []string{"", ".git/config", "a//b", "Trash/x.md", "工作/./a.md", "a\\b.md"}
	for _, path := range rejected {
		if syncAllowed(path) {
			t.Fatalf("%q should be rejected", path)
		}
	}
	if !syncIsFile("i/a.png") || !syncIsFile("a.MD") || syncIsFile("assets/a.png") {
		t.Fatal("syncIsFile classification is wrong")
	}
	if strongETag(`W/"abc"`) || strongETag(`abc`) || !strongETag(`"abc"`) {
		t.Fatal("strongETag should only accept quoted validators")
	}
}

func TestSyncStateDirIsHiddenAndEscapesNothing(t *testing.T) {
	lib := newTestLibrary(t)
	state, err := syncStateDir(lib.root, "https://dav.example/dav/")
	if err != nil {
		t.Fatalf("syncStateDir: %v", err)
	}
	if !strings.HasPrefix(state, lib.root+string(os.PathSeparator)) {
		t.Fatalf("state dir escapes the library: %s", state)
	}
	if !strings.Contains(state, syncStateDirName) {
		t.Fatalf("state dir = %s", state)
	}
	// The note list never shows the state directory.
	writeLib(t, lib, "笔记.md", "正文\n")
	notes, folders, err := lib.scan()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(notes) != 1 || notes[0].Path != "笔记.md" {
		t.Fatalf("notes = %v", notes)
	}
	for _, folder := range folders {
		if strings.Contains(folder, syncStateDirName) {
			t.Fatalf("folder list shows the state dir: %v", folders)
		}
	}
}

// mutatingRemote changes a local file while the merge is listing, which is the
// case the pre-write check exists for.
type mutatingRemote struct {
	davRemote
	touch func()
}

func (r *mutatingRemote) list(folder string) ([]davItem, error) {
	items, err := r.davRemote.list(folder)
	if folder == "" && r.touch != nil {
		r.touch()
		r.touch = nil
	}
	return items, err
}

func TestSyncRefusesWhenLocalChangedMidRun(t *testing.T) {
	_, server := newDAVFixture(t)
	lib := newTestLibrary(t)
	writeLib(t, lib, "移动.md", "初始\n")
	rem := &mutatingRemote{davRemote: fixtureRemote(t, server)}
	rem.touch = func() { writeLib(t, lib, "移动.md", "同步中被改\n") }
	_, err := syncLibrary(rem, lib, server.URL+"/dav/")
	if err == nil || !strings.Contains(err.Error(), "本地文件已有修改") {
		t.Fatalf("err = %v, want the pre-write refusal", err)
	}
	if body, _ := readLib(t, lib, "移动.md"); body != "同步中被改\n" {
		t.Fatalf("local edit was overwritten: %q", body)
	}
}
