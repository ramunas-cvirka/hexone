// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"errors"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"hexone/fm"
)

func TestHTTPClientToolActivationUsesTab3(t *testing.T) {
	ui := NewUI(fm.DefaultConfig())
	ui.activateFunctionBarTool("http", time.Now())
	if ui.Tabs.Value != "tab3" {
		t.Fatalf("active tab=%q want tab3", ui.Tabs.Value)
	}
}

func TestHTTPClientTabRoundTripsThroughSession(t *testing.T) {
	source := NewUI(fm.DefaultConfig())
	source.Tabs.Value = "tab3"
	session := source.SnapshotSession()
	if session.ActiveTab != "tab3" {
		t.Fatalf("snapshot active tab=%q want tab3", session.ActiveTab)
	}

	target := NewUI(fm.DefaultConfig())
	target.ApplySession(session)
	if target.Tabs.Value != "tab3" {
		t.Fatalf("restored active tab=%q want tab3", target.Tabs.Value)
	}
}

func TestHTTPClientDoesNotConsumeTerminalFocusedKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hexone-http.yaml")
	ui := &UI{httpCollectionsPath: path, terminal: newTerminalSession(nil)}
	ui.Tabs.Value = "tab3"
	ui.terminal.setActive(true)
	router := new(input.Router)

	frame := func(focusTerminal bool) bool {
		var ops op.Ops
		gtx := layout.Context{
			Ops:         &ops,
			Source:      router.Source(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(640, 80)),
			Now:         time.Now(),
		}
		event.Op(gtx.Ops, &ui.terminal.keyTag)
		if focusTerminal {
			gtx.Execute(key.FocusCmd{Tag: &ui.terminal.keyTag})
		}
		ui.handleHTTPClientKeys(gtx)
		eventValue, received := gtx.Event(
			key.FocusFilter{Target: &ui.terminal.keyTag},
			key.Filter{Focus: &ui.terminal.keyTag, Name: key.NameTab},
			key.Filter{Focus: &ui.terminal.keyTag, Name: "s", Required: key.ModCtrl, Optional: ^key.Modifiers(0)},
		)
		if received {
			_, received = eventValue.(key.Event)
		}
		router.Frame(&ops)
		return received
	}

	frame(true)
	router.Queue(key.Event{Name: key.NameTab, State: key.Press})
	if !frame(false) {
		t.Fatal("terminal-focused Tab was consumed by the HTTP Client")
	}
	router.Queue(key.Event{Name: "s", Modifiers: key.ModCtrl, State: key.Press})
	if !frame(false) {
		t.Fatal("terminal-focused Ctrl+S was consumed by the HTTP Client")
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("HTTP Client saved while the terminal owned Ctrl+S (%v)", err)
	}
}
