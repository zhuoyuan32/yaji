//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd && !dragonfly

package main

import (
	"errors"
	"os"
)

func lockDraftDirectory(root string) (*os.File, error) {
	return nil, errors.New("此平台尚未启用跨进程草稿锁；请保存原文或另存副本")
}
