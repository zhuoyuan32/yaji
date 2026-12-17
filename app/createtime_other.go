//go:build !darwin

package main

import (
	"os"
	"time"
)

// createdTime has no birth time to read off these platforms, so the file's
// modification time stands in for it.
func createdTime(info os.FileInfo) time.Time { return info.ModTime() }
