// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

//go:build (darwin && !ios) || linux

package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The terminal tab asks for the shell's folder on every frame, so the lookup
// must not depend on another program: starting lsof took 80% of a core and
// held resizing to 12 frames a second.
func TestTerminalProcessWorkingDirStartsNoProgram(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(dir, "with space ąž")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	shell := exec.Command("/bin/sh", "-c", "read line")
	shell.Dir = dir
	stdin, err := shell.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := shell.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = shell.Wait()
	})
	t.Setenv("PATH", t.TempDir())

	got, ok := terminalProcessWorkingDir(shell.Process.Pid)
	if !ok || got != dir {
		t.Fatalf("terminalProcessWorkingDir = %q, %v; want %q", got, ok, dir)
	}
}

func TestTerminalProcessWorkingDirOfEndedProcess(t *testing.T) {
	ended := exec.Command("/bin/sh", "-c", "exit 0")
	if err := ended.Run(); err != nil {
		t.Fatal(err)
	}
	if got, ok := terminalProcessWorkingDir(ended.Process.Pid); ok {
		t.Fatalf("terminalProcessWorkingDir of an ended process = %q, want none", got)
	}
}
