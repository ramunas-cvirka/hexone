// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"hexone/ui/highlight"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/widget/material"
)

func newViewerWakeTestUI(t *testing.T) (*UI, *fileViewerState, chan struct{}) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "watched.log")
	if err := os.WriteFile(path, []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := &fileViewerState{path: path, mode: "file", resultCh: make(chan fileViewerResult, 4), hex: newHexViewerState()}
	st.captureWatchState()
	ui := &UI{fileViewer: st}
	wakes := make(chan struct{}, 64)
	ui.SetInvalidateFunc(func() { wakes <- struct{}{} })
	t.Cleanup(ui.Close)
	return ui, st, wakes
}

// viewerWatchFrame runs the watch part of one viewer frame and reports whether
// it asked for another frame at a set time.
func viewerWatchFrame(ui *UI) (scheduled bool) {
	var router input.Router
	gtx := testPathLayoutContext()
	gtx.Source = router.Source()
	gtx.Now = time.Now()
	ui.pumpFileViewerState(gtx)
	ui.scheduleFileViewerWatch(gtx)
	router.Frame(gtx.Ops)
	_, scheduled = router.WakeupTime()
	return scheduled
}

// An open file used to redraw the window four times a second just to see
// whether it had changed on disk.
func TestIdleViewerDrawsNoFrames(t *testing.T) {
	ui, _, wakes := newViewerWakeTestUI(t)
	if viewerWatchFrame(ui) {
		t.Fatal("an unchanged file scheduled another frame")
	}
	select {
	case <-wakes:
		t.Fatal("an unchanged file woke the window")
	case <-time.After(1300 * time.Millisecond):
	}
}

func TestViewedFileChangeWakesIdleWindow(t *testing.T) {
	changes := map[string]func(path string) error{
		"grows":   func(path string) error { return os.WriteFile(path, []byte("one\ntwo\n"), 0o644) },
		"removed": os.Remove,
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ui, st, wakes := newViewerWakeTestUI(t)
			viewerWatchFrame(ui)
			seq := st.seq
			if err := change(st.path); err != nil {
				t.Fatal(err)
			}
			timeout := time.After(5 * time.Second)
			for st.seq == seq {
				select {
				case <-wakes:
					viewerWatchFrame(ui)
				case <-timeout:
					t.Fatal("the change did not reload the file")
				}
			}
			if st.loadCancel != nil { // The load may have ended within the last frame.
				st.loadCancel()
			}
		})
	}
}

func TestClosedViewerIsNotWatched(t *testing.T) {
	ui, st, wakes := newViewerWakeTestUI(t)
	viewerWatchFrame(ui)
	ui.closeFileViewer()
	if err := os.WriteFile(st.path, []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-wakes:
		t.Fatal("a closed viewer woke the window")
	case <-time.After(800 * time.Millisecond):
	}
}

// Syntax colours are worked out after the text is on screen. Nothing else may
// draw a frame by then, so the worker has to ask for one.
func TestSyntaxColoursWakeIdleWindow(t *testing.T) {
	source := "package p\n" + strings.Repeat("func f() string { return \"text\" }\n", 5_000)
	wakes := make(chan struct{}, 64)
	ui := openLocalViewerWaking(t, "big.go", []byte(source), func() {
		select {
		case wakes <- struct{}{}:
		default: // A full channel wakes the window already.
		}
	})
	st := ui.fileViewer
	timeout := time.After(20 * time.Second)
	pumpUntil := func(what string, next <-chan struct{}, done func() bool) {
		for !done() {
			select {
			case <-next:
				viewerWatchFrame(ui)
			case <-timeout:
				t.Fatalf("timed out waiting for %s", what)
			}
		}
	}
	ticks := make(chan struct{})
	close(ticks)
	coloured := func() bool { return st.stream.syntax.Ready() }
	pumpUntil("the first colours", ticks, coloured)

	for len(wakes) > 0 {
		<-wakes
	}
	ui.startFileViewerLoad(time.Now())
	pumpUntil("the text", ticks, func() bool { return !st.loading })
	st.stream.syntax = highlight.Document{}
	pumpUntil("the colours to wake the window", wakes, coloured)
}

// An update that arrives while the user scrolls is applied when they stop.
func TestHeldBackUpdateSchedulesFrame(t *testing.T) {
	ui, st, _ := newViewerWakeTestUI(t)
	st.pendingUpdate, st.pendingContent = true, "new"
	st.markUserBrowsing(time.Now())
	if !viewerWatchFrame(ui) {
		t.Fatal("nothing will apply the update once the user stops scrolling")
	}
	st.userBrowseUntil = time.Now()
	viewerWatchFrame(ui)
	if st.pendingUpdate || st.content != "new" {
		t.Fatalf("pending = %v, content = %q", st.pendingUpdate, st.content)
	}
}

func TestPaneNoticeSchedulesItsFadeOut(t *testing.T) {
	var router input.Router
	ui, now := NewUI(nil), time.Now()
	pane := newFilePaneState(t.TempDir(), nil)
	pane.setNotice("copied", now)
	gtx := testPathLayoutContext()
	gtx.Source = router.Source()
	gtx.Now = now.Add(filePaneNoticeVisibleDur / 2)
	ui.layoutFilePaneNotice(material.NewTheme(), gtx, pane)
	router.Frame(gtx.Ops)
	if at, ok := router.WakeupTime(); !ok || at.After(pane.noticeUntil) {
		t.Fatalf("next frame at %v (%v), want the start of the fade-out at %v", at, ok, pane.noticeUntil)
	}
}
