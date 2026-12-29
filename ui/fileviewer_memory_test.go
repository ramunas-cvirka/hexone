// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"hexone/filesys"
	"hexone/fm"
)

// viewerMemoryFactor bounds the live heap an open text file may hold, as a
// multiple of its size: the raw and sanitized text, the line index and the
// syntax document. Shaping the whole file in a widget.Editor costs about 150.
const viewerMemoryFactor = 20

func liveHeap() int64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc)
}

func openLocalTextViewer(t *testing.T, data []byte) *UI {
	t.Helper()
	return openLocalViewer(t, "big.log", data)
}

func openLocalViewer(t *testing.T, name string, data []byte) *UI {
	t.Helper()
	return openLocalViewerWaking(t, name, data, nil)
}

// openLocalViewerWaking also says what wakes the window. Like the app, it does
// so before any work starts.
func openLocalViewerWaking(t *testing.T, name string, data []byte, wake func()) *UI {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	listing, err := filesys.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := fm.DefaultConfig()
	cfg.Viewer.MaxReadMB = float32(1 + len(data)>>20)
	ui := NewUI(cfg)
	if wake != nil {
		ui.SetInvalidateFunc(wake)
		t.Cleanup(ui.Close)
	}
	pane := newFilePaneState(dir, cfg)
	pane.applyListing(listing, path, "", 0)
	ui.filePanes = []*filePaneState{pane}
	ui.filePaneTabs = []filePaneTabSet{{tabs: []*filePaneState{pane}}}
	gtx := layout.Context{
		Ops:         new(op.Ops),
		Source:      new(input.Router).Source(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(800, 600)),
		Now:         time.Now(),
	}
	ui.startFileViewer(0, gtx.Now)
	deadline := time.Now().Add(20 * time.Second)
	for ui.fileViewer == nil || ui.fileViewer.loading || (ui.fileViewer.content == "" && ui.fileViewer.imagePreview == nil) {
		if time.Now().After(deadline) {
			t.Fatal("viewer did not finish loading")
		}
		gtx.Now = time.Now()
		ui.pumpFileViewerOpen(gtx)
		ui.pumpFileViewerState(gtx)
		time.Sleep(time.Millisecond)
	}
	return ui
}

func TestTextViewerMemoryStaysProportionalToFile(t *testing.T) {
	var data bytes.Buffer
	for i := 0; data.Len() < 1<<20; i++ {
		fmt.Fprintf(&data, "2026-01-02T10:00:%02d INFO worker=%d message=lorem ipsum value=%d\n", i%60, i%16, i)
	}
	limit := int64(viewerMemoryFactor * data.Len())
	before := liveHeap()
	ui := openLocalTextViewer(t, data.Bytes())
	if got := liveHeap() - before; got > limit {
		t.Fatalf("opening a %d MB file holds %d MB, want at most %d MB", data.Len()>>20, got>>20, limit>>20)
	}
	if !ui.startFileViewerEdit(time.Now()) {
		t.Fatalf("start edit: %s", ui.fileViewer.status)
	}
	if got := liveHeap() - before; got > limit {
		t.Fatalf("editing a %d MB file holds %d MB, want at most %d MB", data.Len()>>20, got>>20, limit>>20)
	}
	if got := ui.fileViewer.virtualEditText(); got != data.String() {
		t.Fatalf("editor text is %d bytes, want the file's %d", len(got), data.Len())
	}
	runtime.KeepAlive(ui)
}

// Images and PDFs have no size limit and keep the file's bytes, so opening one
// must not go through several copies. It used to allocate over four times the file.
func TestViewerReadsPreviewFileOnce(t *testing.T) {
	const size = 64 << 20
	var file bytes.Buffer
	if err := png.Encode(&file, image.NewGray(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	file.Write(make([]byte, size-file.Len()))
	data := file.Bytes()

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	ui := openLocalViewer(t, "big.png", data)
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got > size+size/2 {
		t.Fatalf("opening a %d MB image allocated %d MB", size>>20, got>>20)
	}
	if !bytes.Equal(ui.fileViewer.imagePreviewData, data) {
		t.Fatal("the viewer does not hold the file's bytes")
	}
}

func TestReadAllSizedIgnoresWrongSize(t *testing.T) {
	want := bytes.Repeat([]byte("0123456789"), 1000)
	for _, size := range []int64{-1, 0, 1, int64(len(want)) - 1, int64(len(want)), int64(len(want)) + 1, 1 << 62} {
		got, err := readAllSized(bytes.NewReader(want), size)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("size %d: read %d bytes, %v; want %d", size, len(got), err, len(want))
		}
	}
}
