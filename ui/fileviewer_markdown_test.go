// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"hexone/fm"
)

func TestMarkdownInitialModeOverridesViewerCommandRule(t *testing.T) {
	cfg := fm.DefaultConfig()
	cfg.Viewer.CommandRules = []fm.ViewerCommandRule{{Pattern: `.*`, Command: `cat {path}`}}
	ui := NewUI(cfg)
	mode, _ := ui.viewerInitialModeAndCommand("/tmp/README.md", nil, cfg.Viewer.Command)
	if mode != "file" {
		t.Fatalf("Markdown initial mode=%q want native file preview", mode)
	}
}

func TestMarkdownF4EditF3PreviewF3CloseLifecycle(t *testing.T) {
	const original = "# Original\n"
	st := &fileViewerState{
		mode:             "file",
		path:             "/tmp/README.md",
		name:             "README.md",
		content:          original,
		editableContent:  original,
		editBaselineText: original,
	}
	st.stream.SetContent(original)
	st.markdown.SetSource(st.path, original)
	ui := NewUI(fm.DefaultConfig())
	ui.Tabs = widget.Enum{Value: "tab0"}
	ui.fileViewer = st

	if !viewerMarkdownPreviewActive(st) {
		t.Fatal("Markdown should begin in preview mode")
	}
	if specs := ui.viewerFunctionBarButtonSpecs(); specs[2].label != "Close" || specs[3].label != "Edit" {
		t.Fatalf("preview labels F3=%q F4=%q", specs[2].label, specs[3].label)
	}
	if !ui.performFunctionBarAction(functionBarActionOpen, time.Now()) || !st.editMode {
		t.Fatalf("F4 should enter raw Markdown edit mode: %q", st.status)
	}
	if specs := ui.viewerFunctionBarButtonSpecs(); specs[2].label != "Preview" {
		t.Fatalf("edit label F3=%q want Preview", specs[2].label)
	}

	typeOverViewerText(t, ui, "# Changed\n\nNew paragraph.\n")
	if !st.editDirty {
		t.Fatal("raw Markdown edit should be dirty")
	}
	if !ui.performFunctionBarAction(functionBarActionView, time.Now()) {
		t.Fatal("first F3 should return to Markdown preview")
	}
	if ui.fileViewer != st || st.editMode || !st.editDirty {
		t.Fatalf("preview return viewer=%p edit=%v dirty=%v", ui.fileViewer, st.editMode, st.editDirty)
	}
	if got := st.markdown.Source; !strings.Contains(got, "# Changed") {
		t.Fatalf("preview source=%q want unsaved edited Markdown", got)
	}

	if !ui.performFunctionBarAction(functionBarActionView, time.Now()) {
		t.Fatal("second F3 should close Markdown preview")
	}
	if ui.fileViewer != nil {
		t.Fatal("second F3 should close the viewer")
	}
}

func TestMarkdownPreviewSelectionCopiesOriginalSource(t *testing.T) {
	oldWriteNow := writeFileViewerClipboardNow
	writeFileViewerClipboardNow = func(string) error { return nil }
	t.Cleanup(func() { writeFileViewerClipboardNow = oldWriteNow })

	ui := NewUI(fm.DefaultConfig())
	st := &fileViewerState{mode: "file", path: "README.md", name: "README.md"}
	st.markdown.SetSource(st.path, "# Heading\n\nCopy **selected** words.\n")
	ui.fileViewer = st
	st.markdown.SelectAll()

	router := new(input.Router)
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Source:      router.Source(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(640, 480)),
		Now:         time.Now(),
	}
	if !ui.copyFileViewerText(gtx, false) {
		t.Fatalf("copy selected Markdown failed: %s", st.status)
	}
	router.Frame(&ops)
	_, copied, ok := router.WriteClipboard()
	if want := "# Heading\n\nCopy **selected** words.\n"; !ok || string(copied) != want {
		t.Fatalf("clipboard=(%v,%q) want %q", ok, copied, want)
	}
}

func TestMarkdownPreviewSelectAllAndContextMenuUseOriginalMarkdown(t *testing.T) {
	st := &fileViewerState{mode: "file", path: "README.md"}
	source := "# Heading\n\n- first\n- second\n"
	st.markdown.SetSource(st.path, source)
	st.markdown.SelectAll()
	if got := st.markdown.SelectedText(); got != source {
		t.Fatalf("selected Markdown source=%q", got)
	}
	rows := fileViewerContextMenuRows(st)
	if len(rows) != 1 || rows[0].item.Label != "Copy" {
		t.Fatalf("Markdown context rows=%#v want Copy only", rows)
	}
}
