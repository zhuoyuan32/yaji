package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
)

func revealPathInFileManager(path string) error {
	if path == "" {
		return errors.New("没有可在文件管理器中显示的路径")
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("/usr/bin/open", "-R", absPath)
	case "windows":
		cmd = exec.Command("explorer.exe", "/select,", absPath)
	default:
		cmd = exec.Command("xdg-open", filepath.Dir(absPath))
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func (a *notebookApp) revealSelectionInFinder() {
	path := a.lib.root
	if n := a.current.Peek(); n != nil {
		path = filepath.Join(a.lib.root, n.path)
	} else if folder := a.folder.Peek(); folder != "" && folder != "*" && folder != "@trash" {
		path = filepath.Join(a.lib.root, folder)
	}
	if err := revealPathInFileManager(path); err != nil {
		a.report(err)
	}
}
