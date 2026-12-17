package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// The original previews a note in a WKWebView, so `<img src="https://…">` and
// `![](https://…)` show the picture the site serves. Native draws no web view,
// but it reads the same pictures: a reference that names http or https is
// fetched once, kept on disk under Application Support, and drawn like a local
// one. Nothing else about a note leaves the machine.
//
// A fetch is bounded: 16 MB at most, a dozen seconds, no cookies, and only the
// schemes http and https. A reference that fails shows its alternative text,
// as a missing local file does.

// maxRemoteImageBytes is the most one picture may be; a bigger answer is
// refused rather than held in memory.
const maxRemoteImageBytes = 16 << 20

// remoteImageTimeout bounds one fetch, so a hung server cannot hold the
// reading view.
const remoteImageTimeout = 12 * time.Second

// remoteImageCacheDir overrides where fetched pictures are kept, so tests do
// not write into the user's Application Support.
var remoteImageCacheDir string

// remoteImages keeps what has been fetched between frames: the drawing runs
// while the view asks, and asking again for the same URL must not fetch again.
var (
	remoteImagesMu sync.Mutex
	remoteImages   = map[string]previewImage{}
)

// isRemoteImageRef reports whether an image reference names a picture on the
// network rather than a file in the library.
func isRemoteImageRef(ref string) bool {
	lower := strings.ToLower(strings.TrimSpace(ref))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// remoteImageCachePath is the file a URL's picture is kept in.
func remoteImageCachePath(url string) string {
	dir := remoteImageCacheDir
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(base, "com.zhuozhirong.yaji", "ImageCache")
	}
	sum := sha256.Sum256([]byte(url))
	return filepath.Join(dir, hex.EncodeToString(sum[:16])+".img")
}

// loadRemoteImage returns the picture a URL names, from memory, from the disk
// cache, or from the network, in that order. It is safe to call from the
// goroutine the reading view asks on.
func loadRemoteImage(url string) previewImage {
	url = strings.TrimSpace(url)
	if !isRemoteImageRef(url) {
		return previewImage{err: "不是网络图片：" + url}
	}
	remoteImagesMu.Lock()
	cached, ok := remoteImages[url]
	remoteImagesMu.Unlock()
	if ok {
		return cached
	}
	var loaded previewImage
	if path := remoteImageCachePath(url); path != "" {
		if _, err := os.Stat(path); err == nil {
			loaded = decodePreviewImage(path)
			loaded.err = remoteImageError(loaded.err)
		}
	}
	if loaded.bitmap == nil {
		loaded = fetchRemoteImage(url)
		if loaded.bitmap != nil {
			if path := remoteImageCachePath(url); path != "" {
				saveRemoteImage(path, loaded.bytes)
			}
		}
	}
	remoteImagesMu.Lock()
	remoteImages[url] = loaded
	remoteImagesMu.Unlock()
	return loaded
}

// remoteImageError names the picture a cached file no longer decodes as, so the
// note says something useful rather than a cache path.
func remoteImageError(err string) string {
	if err == "" {
		return ""
	}
	return "无法读取网络图片"
}

// fetchRemoteImage reads and decodes one picture from its URL.
func fetchRemoteImage(url string) previewImage {
	client := &http.Client{Timeout: remoteImageTimeout}
	resp, err := client.Get(url)
	if err != nil {
		return previewImage{err: "无法加载网络图片：" + shortHost(url)}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return previewImage{err: "网络图片返回 " + resp.Status + "：" + shortHost(url)}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRemoteImageBytes+1))
	if err != nil {
		return previewImage{err: "无法加载网络图片：" + shortHost(url)}
	}
	if len(body) > maxRemoteImageBytes {
		return previewImage{err: "网络图片太大（超过 16 MB）：" + shortHost(url)}
	}
	img, _, decodeErr := image.Decode(bytes.NewReader(body))
	if decodeErr != nil {
		return previewImage{err: "无法识别的网络图片：" + shortHost(url)}
	}
	return previewImage{
		bitmap: ui.NewBitmap(img),
		width:  img.Bounds().Dx(),
		height: img.Bounds().Dy(),
		bytes:  body,
	}
}

// saveRemoteImage keeps a fetched picture for the next launch. A cache that
// cannot be written is not an error: the picture already shows.
func saveRemoteImage(path string, data []byte) {
	if len(data) == 0 {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return
	}
}

// shortHost names where a picture came from, for a message about it.
func shortHost(url string) string {
	trimmed := strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://")
	if slash := strings.IndexByte(trimmed, '/'); slash >= 0 {
		return trimmed[:slash]
	}
	return trimmed
}

// errNoRemoteImage is what a view is told when a URL's picture cannot be had.
var errNoRemoteImage = errors.New("无法加载网络图片")
