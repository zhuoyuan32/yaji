//go:build darwin

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

func folderMoveAvailability() error { return nil }

func renameDirectoryExclusive(src, dst string) error {
	if err := unix.RenamexNp(src, dst, unix.RENAME_EXCL); err != nil {
		return &os.LinkError{Op: "move directory exclusively", Old: src, New: dst, Err: err}
	}
	return nil
}
