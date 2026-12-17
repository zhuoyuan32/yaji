//go:build darwin

package main

import (
	"os"
	"syscall"
	"time"
)

// createdTime is a file's birth time, which the original sorts by
// (Storage.sortQuery's .creationDate). macOS keeps it in Stat_t.
func createdTime(info os.FileInfo) time.Time {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return time.Unix(st.Birthtimespec.Sec, st.Birthtimespec.Nsec)
	}
	return info.ModTime()
}
