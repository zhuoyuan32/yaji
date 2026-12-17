//go:build darwin || linux || freebsd || openbsd || netbsd || dragonfly

package main

import (
	"os"
	"syscall"
)

// Lock the directory inode, which is stable while individual JSON files are
// atomically replaced. Closing the descriptor also releases a crashed owner's
// kernel lock; no stale lock file can disable future recovery.
func lockDraftDirectory(root string) (*os.File, error) {
	f, err := os.Open(root)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
