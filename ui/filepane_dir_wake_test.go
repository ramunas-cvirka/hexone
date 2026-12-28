// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"hexone/filesys"

	"gioui.org/io/input"
)

func newDirWakeTestUI(t *testing.T) (*UI, *filePaneState, chan struct{}) {
	t.Helper()
	dir := t.TempDir()
	selected := filepath.Join(dir, "alpha.txt")
	if err := os.WriteFile(selected, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	listing, err := filesys.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	pane := newFilePaneState(dir, nil)
	pane.applyListing(listing, selected, "", 0)
	ui := &UI{filePanes: []*filePaneState{pane}}
	wakes := make(chan struct{}, 16)
	ui.SetInvalidateFunc(func() { wakes <- struct{}{} })
	t.Cleanup(ui.Close)
	return ui, pane, wakes
}

// pumpDirWatchFrame runs the folder check as one frame does and reports whether
// it asked for another frame at a set time.
func pumpDirWatchFrame(ui *UI) (scheduled bool) {
	var router input.Router
	gtx := testPathLayoutContext()
	gtx.Source = router.Source()
	gtx.Now = time.Now()
	ui.pumpFilePaneLocalRefresh(gtx)
	router.Frame(gtx.Ops)
	_, scheduled = router.WakeupTime()
	return scheduled
}

// Drawing a frame a second just to look at a folder kept the idle window at 1%
// CPU and stopped macOS from taking back 170 MB of graphics memory.
func TestIdleFolderWatchDrawsNoFrames(t *testing.T) {
	ui, _, wakes := newDirWakeTestUI(t)
	if pumpDirWatchFrame(ui) {
		t.Fatal("an unchanged folder scheduled another frame")
	}
	select {
	case <-wakes:
		t.Fatal("an unchanged folder woke the window")
	case <-time.After(2*filePaneDirWatchPoll + 200*time.Millisecond):
	}
}

func TestFolderChangeWakesIdleWindow(t *testing.T) {
	changes := map[string]func(dir string) error{
		"new file": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "new.txt"), nil, 0o644)
		},
		"selected file grows": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "alpha.txt"), []byte("longer"), 0o644)
		},
		"folder removed": os.RemoveAll,
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ui, pane, wakes := newDirWakeTestUI(t)
			pumpDirWatchFrame(ui)
			if err := change(pane.dir); err != nil {
				t.Fatal(err)
			}
			select {
			case <-wakes:
			case <-time.After(5 * time.Second):
				t.Fatal("the change did not wake the window")
			}
			pumpDirWatchFrame(ui)
			if !pane.loading {
				t.Fatal("the frame after the wake did not reload the folder")
			}
		})
	}
}
