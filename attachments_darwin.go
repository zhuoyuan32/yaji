//go:build darwin

package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// trashDir is where "move to Trash" puts things: the user's ~/.Trash, as the
// Finder does. It is a variable so tests can point it at a temporary directory
// instead of the real Trash.
var trashDir = func() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".Trash"), nil
}

// moveToSystemTrash moves path into ~/.Trash, as the Finder's Move to Trash
// does, under a name of its own where that one is taken.
func moveToSystemTrash(path string) error {
	dir, err := trashDir()
	if err != nil {
		return err
	}
	return moveIntoTrash(path, dir)
}

// moveIntoTrash renames path into dir. Where the name is taken it asks for
// "name_i.ext" counting from 0, which is how the original's Storage.trashItem
// picks a free name (its "%@_%d.%@"), so a folder and a note collide the same
// way they do in the original.
func moveIntoTrash(path, dir string) error {
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return errors.New("找不到废纸篓")
	}
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	target := filepath.Join(dir, base)
	for n := 0; ; n++ {
		if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
			break
		}
		name := stem + "_" + itoa(n) + ext
		if ext == "" {
			// A folder has no extension: "名字_0", not "名字_0.".
			name = stem + "_" + itoa(n)
		}
		target = filepath.Join(dir, name)
	}
	if err := os.Rename(path, target); err != nil {
		// A library on another volume cannot be renamed into ~/.Trash — a USB
		// disk, a folder outside the startup disk — and the Finder copies
		// across and deletes instead. So does this.
		if !errors.Is(err, syscall.EXDEV) {
			return err
		}
		if err := copyTree(path, target); err != nil {
			_ = os.RemoveAll(target)
			return err
		}
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	}
	return nil
}

// copyTree copies a file, a symbolic link or a whole directory to dst, keeping
// what each entry is: the move to the Trash across volumes keeps the folder and
// everything in it.
func copyTree(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		link, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(link, dst)
	case info.IsDir():
		if err := os.MkdirAll(dst, info.Mode().Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyTree(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
