// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"
	"hexone/ui/highlight"
	"testing"
	"unicode/utf8"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"hexone/fm"
)

func TestViewerShouldBuildSyntaxAllowsCommandMode(t *testing.T) {
	if !viewerShouldBuildSyntax("command", viewerReadInfo{}, "INFO: ready") {
		t.Fatal("expected command mode to allow syntax highlighting")
	}
}

func TestPumpFileViewerStateAppliesSyntaxInCommandMode(t *testing.T) {
	doc := highlight.Build(context.Background(), "main.go", "package main\n\nfunc main() {}\n")
	if !doc.Ready() {
		t.Fatal("expected syntax document for command mode test")
	}

	ui := NewUI(fm.DefaultConfig())
	st := &fileViewerState{
		mode:     "command",
		path:     "/tmp/app.log",
		resultCh: make(chan fileViewerResult, 1),
		seq:      1,
	}
	ui.fileViewer = st
	st.resultCh <- fileViewerResult{
		seq:         1,
		syntax:      doc,
		syntaxReady: true,
	}

	gtx := layout.Context{
		Ops:    new(op.Ops),
		Source: new(input.Router).Source(),
	}
	ui.pumpFileViewerState(gtx)

	if !st.stream.syntax.Ready() {
		t.Fatal("expected command mode to accept syntax results")
	}
	if spans, ok := st.stream.syntax.Line(2); !ok || len(spans) < 2 {
		t.Fatalf("applied syntax document colours line 3 as %+v", spans)
	}
}

func TestStreamOutputViewSetContentClearsSyntax(t *testing.T) {
	v := streamOutputView{}
	v.syntax = highlight.Document{
		Lines: []highlight.Line{{Spans: []highlight.Span{{
			Role:      highlight.Keyword,
			ByteStart: 0,
			ByteEnd:   4,
			ColStart:  0,
			ColEnd:    4,
		}}}},
	}
	v.SetContent("alpha")
	if v.syntax.Ready() {
		t.Fatal("SetContent should clear stale syntax spans")
	}
}

func TestViewerSyntaxSpansFitLineRejectsStaleOffsets(t *testing.T) {
	line := "\t\"auths\": {}"
	if viewerSyntaxSpansFitLine(line, []highlight.Span{{ByteStart: 1, ByteEnd: 16, ColStart: 1, ColEnd: 16}}) {
		t.Fatal("span extending beyond the raw tab-indented line should be rejected")
	}
	if !viewerSyntaxSpansFitLine(line, []highlight.Span{{ByteStart: 1, ByteEnd: len(line), ColStart: 1, ColEnd: utf8.RuneCountInString(line)}}) {
		t.Fatal("valid raw-line span should be accepted")
	}
}

func TestFileViewerClearSyntaxStateClearsCurrentAndPending(t *testing.T) {
	doc := highlight.Document{
		Lines: []highlight.Line{{Spans: []highlight.Span{{
			Role:      highlight.Keyword,
			ByteStart: 0,
			ByteEnd:   4,
			ColStart:  0,
			ColEnd:    4,
		}}}},
	}
	st := fileViewerState{
		pendingSyntax:      doc,
		pendingSyntaxReady: true,
	}
	st.stream.syntax = doc
	st.clearSyntaxState()
	if st.stream.syntax.Ready() {
		t.Fatal("clearSyntaxState should clear visible syntax spans")
	}
	if st.pendingSyntax.Ready() || st.pendingSyntaxReady {
		t.Fatal("clearSyntaxState should clear pending syntax state")
	}
}
