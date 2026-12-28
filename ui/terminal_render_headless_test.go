// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

//go:build uiverify

package ui

import (
	"bytes"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/font/gofont"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"hexone/fm"
)

func TestHeadlessTerminalRenderCache(t *testing.T) {
	size := image.Pt(900, 480)
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Fatal(err)
	}
	defer win.Release()
	cfg := fm.DefaultConfig()
	ui := NewUI(cfg)
	s := newTerminalSession(nil)
	s.resize(20, 90)
	s.setActive(true)
	defer s.Close()
	line := strings.Repeat("\x1b[31mxy\x1b[32mab\x1b[0m", 18) + "\r\n"
	s.writeOutput([]byte(strings.Repeat(line, 25) + "\x1b[1mHello\x1b[0m ─┐ λ 界 | $ "))
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	var ops op.Ops
	focused := true
	render := func() []byte {
		t.Helper()
		ops.Reset()
		ctx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(size)}
		ui.drawTerminalGrid(th, ctx, s, 10, 24, focused)
		if err := win.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: size})
		if err := win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		return img.Pix
	}
	first := render()
	for range 9 {
		if !bytes.Equal(first, render()) {
			t.Fatal("command replay changed pixels")
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	for s.render.pending != nil && time.Now().Before(deadline) {
		if !bytes.Equal(first, render()) {
			t.Fatal("offscreen rendering changed pixels")
		}
	}
	if s.render.pixels.Size() != size {
		t.Fatal("did not cache rendered grid")
	}
	focused = false
	if bytes.Equal(first, render()) || s.render.pixels.Size() != size {
		t.Fatal("focus must update cursor over cached grid")
	}
	focused = true
	if !bytes.Equal(first, render()) {
		t.Fatal("focus did not restore original cursor")
	}
	s.setError("test error")
	if bytes.Equal(first, render()) {
		t.Fatal("error not rendered")
	}
	s.setError("")
	previous := first
	check := func(name string) {
		t.Helper()
		got := render()
		if bytes.Equal(previous, got) || s.render.pixels.Size().X != 0 {
			t.Fatalf("%s left old grid visible", name)
		}
		if !bytes.Equal(got, render()) || !bytes.Equal(got, render()) {
			t.Fatalf("%s replay mismatch", name)
		}
		previous = got
	}
	s.writeOutput([]byte("\rchanged!"))
	check("output")
	s.selectAll()
	check("selection")
	s.clearSelection()
	check("deselection")
	s.scrollByLines(2)
	check("scroll")
	cfg.Terminal.FontSizeSp = 18
	check("font size")
	s.resize(20, 50)
	check("resize")
	s.setActive(false)
	if s.render.cells != nil || s.render.commands != (op.CallOp{}) || s.render.pending != nil {
		t.Fatal("hidden tab retained cache")
	}
}
