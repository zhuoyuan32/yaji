//go:build !darwin

package main

import "errors"

func folderMoveAvailability() error {
	return errors.New("此平台尚未启用无覆盖文件夹移动；源目录已保留")
}

func renameDirectoryExclusive(src, dst string) error {
	return folderMoveAvailability()
}
