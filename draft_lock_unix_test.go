//go:build darwin || linux || freebsd || openbsd || netbsd || dragonfly

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestDraftStoreCrossProcessMutationLock(t *testing.T) {
	if root := os.Getenv("YAJI_DRAFT_LOCK_TEST"); root != "" {
		f, err := os.Open(root)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(root, "ready"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 1000; i++ {
			if _, err := os.Stat(filepath.Join(root, "release")); err == nil {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("parent did not release lock")
	}
	for _, op := range []string{"write", "remove"} {
		t.Run(op, func(t *testing.T) {
			s := &draftStore{root: t.TempDir()}
			lib := testLibrary(t)
			r := makeDraft(t, lib, "工作/乙.md", "original", "checkpoint")
			if err := s.write(r); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestDraftStoreCrossProcessMutationLock$", "-test.count=1")
			cmd.Env = append(os.Environ(), "YAJI_DRAFT_LOCK_TEST="+s.root)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.WriteFile(filepath.Join(s.root, "release"), nil, 0600); cmd.Wait() })
			deadline := time.Now().Add(5 * time.Second)
			for {
				if _, err := os.Stat(filepath.Join(s.root, "ready")); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("child lock not ready")
				}
				time.Sleep(10 * time.Millisecond)
			}
			done := make(chan error, 1)
			go func() {
				if op == "write" {
					done <- s.write(r)
				} else {
					done <- s.remove(r.ID, "", r.Checksum)
				}
			}()
			select {
			case err := <-done:
				t.Fatalf("%s bypassed another process's mutation lock: %v", op, err)
			case <-time.After(100 * time.Millisecond):
			}
			if err := os.WriteFile(filepath.Join(s.root, "release"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("lock did not release")
			}
		})
	}
}
