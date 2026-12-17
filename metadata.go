package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

func previewLines(raw, title string) []string {
	_, raw = splitFrontmatter(raw)
	lines := []string{}
	fenced := false
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fenced = !fenced
			continue
		}
		if line == "" {
			continue
		}
		if !fenced {
			line = strings.TrimLeft(line, "#> ")
			line = strings.ReplaceAll(line, "**", "")
			line = strings.ReplaceAll(line, "`", "")
		}
		if len(lines) == 0 && line == title {
			continue
		}
		runes := []rune(line)
		if len(runes) > 160 {
			line = string(runes[:160])
		}
		lines = append(lines, line)
		if len(lines) >= 22 {
			break
		}
	}
	return lines
}

func readPreview(path, title string) ([]string, string) {
	date := ""
	if info, err := os.Stat(path); err == nil {
		date = info.ModTime().Format("2006/01/02 15:04")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, date
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 64*1024))
	if err != nil {
		return nil, date
	}
	for len(data) > 0 && !utf8.Valid(data) {
		data = data[:len(data)-1]
		if len(data) < 64*1024-4 {
			return nil, date
		}
	}
	return previewLines(string(data), title), date
}

type trashItem struct {
	ID, Path, Title, Date string
	Lines                 []string
}

func (l *library) trashList() ([]trashItem, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	dir := filepath.Join(l.root, ".yaji-trash")
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("废纸篓不是普通目录")
	}
	boxes, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	result := []trashItem{}
	for _, box := range boxes {
		if !box.IsDir() || box.Type()&os.ModeSymlink != 0 {
			continue
		}
		path := filepath.Join(dir, box.Name(), "note.md")
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		meta := filepath.Join(dir, box.Name(), "original-path")
		info, err = os.Lstat(meta)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		f, err := os.Open(meta)
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(f, 4096))
		f.Close()
		if err != nil {
			continue
		}
		rel := string(raw)
		if _, err = l.path(rel); err != nil {
			continue
		}
		title := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
		lines, date := readPreview(path, title)
		result = append(result, trashItem{ID: box.Name(), Path: rel, Title: title, Lines: lines, Date: date})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID > result[j].ID })
	return result, nil
}
