package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// The original's WebDAV settings: address and user name in the preferences,
// the password in the login keychain under service com.zhuozhirong.yaji.webdav
// and account "password" (WebDAVSyncManager). Native reads the same key, so one
// saved password serves both apps.

const (
	webdavKeychainService = "com.zhuozhirong.yaji.webdav"
	webdavKeychainAccount = "password"
)

// webdavEndpoint validates the address and returns it with a trailing slash, as
// a WebDAV collection.
func webdavEndpoint(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("先填写 WebDAV 地址")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return nil, errors.New("WebDAV 地址无效")
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, errors.New("WebDAV 地址须以 https:// 或 http:// 开头")
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	return u, nil
}

// davResources counts the responses a PROPFIND returns, which is what the
// original asks of a connection test: a 207 with the collection listed.
func davResources(body []byte) (int, error) {
	decoder := xml.NewDecoder(strings.NewReader(string(body)))
	count := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return count, nil
		}
		if err != nil {
			return count, err
		}
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == "response" {
			count++
		}
	}
}

// testWebDAV asks the collection for its children and reports what came back,
// as WebDAVSyncManager.testConnection does (PROPFIND, Depth 1, 207).
func testWebDAV(rawURL, user, password string) (int, error) {
	endpoint, err := webdavEndpoint(rawURL)
	if err != nil {
		return 0, err
	}
	body := `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/></d:prop></d:propfind>`
	req, err := http.NewRequest("PROPFIND", endpoint.String(), strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	if user != "" || password != "" {
		req.SetBasicAuth(user, password)
	}
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("连接失败：%v", err)
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	switch resp.StatusCode {
	case 207:
		count, err := davResources(raw)
		if err != nil {
			return 0, fmt.Errorf("目录内容无法解析：%v", err)
		}
		return count, nil
	case 401, 403:
		return 0, errors.New("用户名或密码不正确")
	case 404:
		return 0, errors.New("服务器上没有这个目录")
	default:
		if readErr != nil {
			return 0, fmt.Errorf("读取 WebDAV 目录失败 HTTP %d", resp.StatusCode)
		}
		return 0, fmt.Errorf("读取 WebDAV 目录失败 HTTP %d", resp.StatusCode)
	}
}

// saveWebDAVSettings writes the address and user name to the preferences and
// the password to the login keychain, as the original's save does.
func (a *notebookApp) saveWebDAVSettings() {
	w := a.workspace
	if endpoint, err := webdavEndpoint(w.webdavURL.Peek()); err != nil {
		w.webdavStatus.Set(err.Error())
		return
	} else {
		w.webdavURL.Set(endpoint.String())
	}
	password := w.webdavPassword.Peek()
	if password != "" {
		if err := setKeychainPassword(webdavKeychainService, webdavKeychainAccount, password); err != nil {
			w.webdavStatus.Set(err.Error())
			return
		}
	}
	a.applySettingsLive()
	if w.prefsPath == "" {
		w.webdavStatus.Set("已保存（设置文件不可写）")
		return
	}
	w.webdavStatus.Set("已保存设置")
}

// davSyncRunning keeps one merge at a time: a second click while a run is in
// flight would interleave two listings.
var davSyncRunning atomic.Bool

// syncWebDAV runs the merge the original's WebDAVSyncManager runs: pending
// saves first, only from the card wall, then upload/download/conflict copies.
func (a *notebookApp) syncWebDAV() {
	w := a.workspace
	// Single mode browses one folder, not the library: syncing it would push
	// whatever sits beside the open file. The original skips the run too.
	if a.singleModeActive() {
		w.webdavStatus.Set(tr("独立编辑模式下不同步"))
		return
	}
	if !a.flush() {
		w.webdavStatus.Set("本地保存失败，未同步")
		return
	}
	if !a.galleryMode.Peek() {
		w.webdavStatus.Set("请先返回笔记卡片列表，再同步")
		return
	}
	endpoint, err := webdavEndpoint(w.webdavURL.Peek())
	if err != nil {
		w.webdavStatus.Set(err.Error())
		return
	}
	password := w.webdavPassword.Peek()
	if password == "" {
		if stored, err := keychainPassword(webdavKeychainService, webdavKeychainAccount); err == nil {
			password = stored
		}
	}
	rem, err := newHTTPRemote(endpoint.String(), w.webdavUser.Peek(), password)
	if err != nil {
		w.webdavStatus.Set(err.Error())
		return
	}
	if !davSyncRunning.CompareAndSwap(false, true) {
		w.webdavStatus.Set("正在同步…")
		return
	}
	w.webdavStatus.Set("正在同步…")
	lib, ctx, container := a.lib, a.ctx, endpoint.String()
	go func() {
		defer davSyncRunning.Store(false)
		report, err := syncLibrary(rem, lib, container)
		message := report.String()
		if err != nil {
			message = err.Error()
		}
		// The result lands on the UI thread, as every other signal write does.
		if ctx != nil {
			ctx.Post(func() { w.webdavStatus.Set(message) })
			return
		}
		w.webdavStatus.Set(message)
	}()
}

// testWebDAVConnection runs the read-only PROPFIND on the saved settings and
// reports how many entries came back.
func (a *notebookApp) testWebDAVConnection() {
	w := a.workspace
	raw, user := w.webdavURL.Peek(), w.webdavUser.Peek()
	password := w.webdavPassword.Peek()
	if password == "" {
		if stored, err := keychainPassword(webdavKeychainService, webdavKeychainAccount); err == nil {
			password = stored
		}
	}
	if _, err := webdavEndpoint(raw); err != nil {
		w.webdavStatus.Set(err.Error())
		return
	}
	w.webdavStatus.Set("正在连接…")
	ctx := a.ctx
	go func() {
		count, err := testWebDAV(raw, user, password)
		message := "连接成功，目录里有 " + itoa(count) + " 项"
		if err != nil {
			message = err.Error()
		}
		// The result lands on the UI thread, as every other signal write does.
		if ctx != nil {
			ctx.Post(func() { w.webdavStatus.Set(message) })
			return
		}
		w.webdavStatus.Set(message)
	}()
}

// davEntry is one resource a PROPFIND lists.
type davEntry struct {
	Href     string
	Modified time.Time
	Size     int64
	Dir      bool
}

type davMultistatus struct {
	Responses []struct {
		Href     string `xml:"href"`
		Propstat []struct {
			Prop struct {
				Length       string `xml:"getcontentlength"`
				LastModified string `xml:"getlastmodified"`
				ResourceType struct {
					Collection *struct{} `xml:"collection"`
				} `xml:"resourcetype"`
			} `xml:"prop"`
		} `xml:"propstat"`
	} `xml:"response"`
}

// davList reads a collection's children, as the sync compares them with the
// library.
func davList(rawURL, user, password string) ([]davEntry, error) {
	endpoint, err := webdavEndpoint(rawURL)
	if err != nil {
		return nil, err
	}
	body := `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/><d:getcontentlength/><d:getlastmodified/></d:prop></d:propfind>`
	req, err := http.NewRequest("PROPFIND", endpoint.String(), strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	if user != "" || password != "" {
		req.SetBasicAuth(user, password)
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("连接失败：%v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return nil, errors.New("用户名或密码不正确")
	}
	if resp.StatusCode != 207 {
		return nil, fmt.Errorf("读取 WebDAV 目录失败 HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	return davListEntries(raw)
}

func davRequest(method, rawURL, user, password string, body []byte) ([]byte, error) {
	req, err := http.NewRequest(method, rawURL, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	if user != "" || password != "" {
		req.SetBasicAuth(user, password)
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s 失败：%v", method, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return raw, fmt.Errorf("%s 失败 HTTP %d", method, resp.StatusCode)
	}
	return raw, nil
}

// parseEndpoint is the small wrapper sync.go needs to compare a listing's own
// address with the configured one.
func parseEndpoint(raw string) (*url.URL, error) { return url.Parse(raw) }

// escapePath escapes one slash separated DAV path, keeping the separators.
func escapePath(rel string) string {
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

// newDAVRequest builds one authenticated DAV request.
func newDAVRequest(method, href string, body []byte, user, password string) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(string(body))
	}
	req, err := http.NewRequest(method, href, reader)
	if err != nil {
		return nil, err
	}
	if user != "" || password != "" {
		req.SetBasicAuth(user, password)
	}
	return req, nil
}

// davClient refuses redirects, as the original does: a DAV answer may only
// come from the configured address.
func davClient() *http.Client {
	return &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("不允许重定向")
		},
	}
}

// davListEntries parses a multistatus body into the entries the sync compares.
func davListEntries(raw []byte) ([]davEntry, error) {
	var parsed davMultistatus
	if err := xml.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("目录内容无法解析：%v", err)
	}
	entries := make([]davEntry, 0, len(parsed.Responses))
	for _, r := range parsed.Responses {
		href := strings.TrimSpace(r.Href)
		if unescaped, err := url.PathUnescape(href); err == nil {
			href = unescaped
		}
		entry := davEntry{Href: href}
		if len(r.Propstat) > 0 {
			prop := r.Propstat[0].Prop
			entry.Dir = prop.ResourceType.Collection != nil
			entry.Size = int64(leadingInt(prop.Length, 0))
			if prop.LastModified != "" {
				if t, err := http.ParseTime(prop.LastModified); err == nil {
					entry.Modified = t
				}
			}
		}
		entries = append(entries, entry)
	}
	return entries, nil
}
