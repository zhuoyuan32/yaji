//go:build !darwin

package main

import "errors"

// moveToSystemTrash needs the macOS Trash; other platforms report it rather
// than deleting the files outright.
func moveToSystemTrash(path string) error {
	return errors.New("此平台没有系统废纸篓；未移动该附件")
}
