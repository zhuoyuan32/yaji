package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

// writeTestPNG makes a small picture the tests serve and expect back.
func writeTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	for y := 0; y < 6; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 20, G: 120, B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode: %v", err)
	}
	return buf.Bytes()
}

// withRemoteImageCache points the disk cache at a temporary folder and forgets
// what earlier tests fetched.
func withRemoteImageCache(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	remoteImageCacheDir = dir
	remoteImagesMu.Lock()
	remoteImages = map[string]previewImage{}
	remoteImagesMu.Unlock()
	t.Cleanup(func() {
		remoteImageCacheDir = ""
		remoteImagesMu.Lock()
		remoteImages = map[string]previewImage{}
		remoteImagesMu.Unlock()
	})
	return dir
}

// The original's webview loads the pictures a note links to; so does the
// reading view, and it keeps what it fetched instead of asking again.
func TestRemoteImageIsFetchedOnceAndCached(t *testing.T) {
	withRemoteImageCache(t)
	pngBytes := writeTestPNG(t)
	var hits int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer server.Close()

	loaded := loadRemoteImage(server.URL + "/i/pic.png")
	if loaded.bitmap == nil {
		t.Fatalf("no picture: %q", loaded.err)
	}
	if loaded.width != 8 || loaded.height != 6 {
		t.Fatalf("got %dx%d, want 8x6", loaded.width, loaded.height)
	}
	// Served once: the second ask comes from memory.
	if again := loadRemoteImage(server.URL + "/i/pic.png"); again.bitmap == nil {
		t.Fatalf("second load failed: %q", again.err)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("server asked %d times, want 1", got)
	}
	// The file is on disk, so a later launch shows it without the network.
	if path := remoteImageCachePath(server.URL + "/i/pic.png"); path == "" {
		t.Fatal("no cache path")
	} else if _, err := os.Stat(path); err != nil {
		t.Fatalf("cache file missing: %v", err)
	}
}

// A picture already on disk is read from there, without touching the network.
func TestRemoteImageReadsTheDiskCache(t *testing.T) {
	dir := withRemoteImageCache(t)
	pngBytes := writeTestPNG(t)
	url := "https://example.invalid/only-cached.png"
	path := remoteImageCachePath(url)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	loaded := loadRemoteImage(url)
	if loaded.bitmap == nil {
		t.Fatalf("no picture from %s: %q", dir, loaded.err)
	}
	if loaded.width != 8 || loaded.height != 6 {
		t.Fatalf("got %dx%d, want 8x6", loaded.width, loaded.height)
	}
}

// A URL that answers with something else is reported, not drawn as a picture.
func TestRemoteImageReportsAFailedFetch(t *testing.T) {
	withRemoteImageCache(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	}))
	defer server.Close()
	loaded := loadRemoteImage(server.URL + "/i/missing.png")
	if loaded.bitmap != nil {
		t.Fatal("a 404 drew a picture")
	}
	if loaded.err == "" {
		t.Fatal("no error message")
	}
}

// Only http and https are pictures on the network; a library path is not.
func TestRemoteImageRefOnlyNamesHTTP(t *testing.T) {
	for _, ref := range []string{"https://a.example/x.png", "HTTP://A.EXAMPLE/y.jpg"} {
		if !isRemoteImageRef(ref) {
			t.Fatalf("%q should read as a network picture", ref)
		}
	}
	for _, ref := range []string{"/i/x.png", "i/x.png", "file:///x.png", "ftp://a/x.png", ""} {
		if isRemoteImageRef(ref) {
			t.Fatalf("%q should not read as a network picture", ref)
		}
	}
}
