package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// The original renders notes in a web view: its own page, scripts and styles
// (web/miaoyan is a copy of Resources/DownView.bundle, MIT, with the licences of
// KaTeX, Mermaid, highlight.js and the other libraries it bundles). This app
// feeds that page instead of drawing README-shaped HTML of its own, which is
// what makes the reading view look like the original's. The page is embedded in
// the binary and unpacked to the cache directory, since a web view loads files,
// not embedded data.
//
//go:embed all:web/miaoyan
var renderAssets embed.FS

// renderStamp identifies the embedded copy: a new build unpacks its own
// directory instead of reusing an older one's files.
func renderStamp() (string, error) {
	h := sha256.New()
	err := fs.WalkDir(renderAssets, "web/miaoyan", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := renderAssets.ReadFile(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", path, len(data))
		h.Write(data)
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// renderDir unpacks the embedded page under dir and returns the directory
// holding it. An already unpacked copy of the same build is kept as it is.
func renderDir(dir string) (string, error) {
	stamp, err := renderStamp()
	if err != nil {
		return "", err
	}
	root := filepath.Join(dir, "render-"+stamp)
	if _, err := os.Stat(filepath.Join(root, "index.html")); err == nil {
		return root, nil
	}
	tmp := root + ".tmp"
	if err := os.RemoveAll(tmp); err != nil {
		return "", err
	}
	err = fs.WalkDir(renderAssets, "web/miaoyan", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel("web/miaoyan", path)
		if err != nil {
			return err
		}
		target := filepath.Join(tmp, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := renderAssets.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	if err := os.RemoveAll(root); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, root); err != nil {
		return "", err
	}
	return root, nil
}

// renderPagePath is where render.html sits once unpacked, for a web view to
// load. It is empty when the page cannot be unpacked, which leaves the notes
// drawn by this app alone (see preview_markdown.go).
func renderPagePath() string { return renderPageNamed("index.html") }

// renderPageNamed is where one of the bundle's pages sits once unpacked: the
// reading page (index.html) or the original's editor (wysiwyg.html).
func renderPageNamed(name string) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	root, err := renderDir(filepath.Join(dir, "yaji-native"))
	if err != nil {
		return ""
	}
	return filepath.Join(root, name)
}
