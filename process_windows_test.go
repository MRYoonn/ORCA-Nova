package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestWindowsBackendDeathKillsOnlyOwnedTree(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	launch := func(mode string) (*exec.Cmd, string) {
		dir := t.TempDir()
		cmd := exec.Command(exe, mode)
		cmd.Env = append(os.Environ(), "ORCA_NOVA_TREE_DIR="+dir)
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if cmd.ProcessState == nil {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			}
		})
		return cmd, filepath.Join(dir, "heartbeat")
	}
	owner, owned := launch("mock-tree-owner")
	_, separate := launch("mock-tree-leaf")
	for _, file := range []string{owned, separate} {
		deadline := time.Now().Add(8 * time.Second)
		for {
			if info, err := os.Stat(file); err == nil && info.Size() != 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("heartbeat missing: %s", file)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	if err := owner.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = owner.Wait()
	time.Sleep(200 * time.Millisecond)
	read := func(file string) string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	ownedBefore, separateBefore := read(owned), read(separate)
	time.Sleep(300 * time.Millisecond)
	if read(owned) != ownedBefore {
		t.Fatal("owned MPI fixture survived backend death")
	}
	if read(separate) == separateBefore {
		t.Fatal("separate process was stopped")
	}
}
