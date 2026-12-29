// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	resources "hexone"
	"hexone/protocols"
	"hexone/ui/kit"
)

const gt06Location = "78 78 1F 12 0B 08 1D 11 2E 10 CC 02 7A C7 EB 0C 46 58 49 00 14 8F 01 CC 00 28 7D 00 1F B8 00 03 80 81 0D 0A"

type window struct {
	view   *View
	theme  *material.Theme
	router input.Router
	now    time.Time
	size   image.Point
}

func newWindow() *window {
	return &window{view: New(resources.ProtocolsYAML()), theme: material.NewTheme(), now: time.Unix(100, 0), size: image.Pt(900, 700)}
}

func (w *window) frame() {
	w.now = w.now.Add(50 * time.Millisecond)
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(w.size), Now: w.now, Source: w.router.Source()}
	w.view.Layout(w.theme, gtx, kit.Host{})
	w.view.CloseMenuOnPress(gtx)
	w.router.Frame(ops)
}

func (w *window) pointer(kind pointer.Kind, at image.Point) {
	ev := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: f32.Pt(float32(at.X), float32(at.Y))}
	if kind == pointer.Press {
		ev.Buttons = pointer.ButtonPrimary
	}
	w.router.Queue(ev)
	w.frame()
}

func TestAPacketIsDecoded(t *testing.T) {
	w := newWindow()
	w.view.SetHex(gt06Location)
	w.frame()
	if msg, state, _ := status(w.view); state != "✓ DECODE OK" {
		t.Fatalf("the packet is not decoded: %s", msg)
	}
	if !w.view.SelectField("serial") || shownSpan(w.view).Name != "serial" {
		t.Error("the field serial cannot be selected")
	}
	if w.view.SelectField("no such field") {
		t.Error("a field that does not exist is selected")
	}
	w.view.SetHex("78 7")
	w.frame()
	if _, state, _ := status(w.view); state != "× PARSE FAIL" {
		t.Errorf("half a byte gives %s", state)
	}
}

func TestABadProtocolFileIsReported(t *testing.T) {
	v := New([]byte("protocols: 5"))
	v.SetHex("78")
	v.decode()
	if msg, state, _ := status(v); state != "× PARSE FAIL" || len(msg) < 5 {
		t.Errorf("got %s %q", state, msg)
	}
}

func TestAClickOutsideClosesTheMenu(t *testing.T) {
	for where, at := range map[string]image.Point{
		"in the analyzer": image.Pt(20, 600),
		"around it":       image.Pt(2, 2),
	} {
		w := newWindow()
		w.frame()
		w.view.OpenMenu(w.now.Add(-time.Second))
		w.frame()
		w.pointer(pointer.Move, at)
		if !w.view.MenuOpen() {
			t.Fatalf("%s: moving the pointer closed the menu", where)
		}
		w.pointer(pointer.Press, at)
		w.pointer(pointer.Release, at)
		if w.view.MenuOpen() {
			t.Errorf("%s: the menu is still open after a click", where)
		}
	}
}

func TestTheCopyButtonDrawsNoFramesAtRest(t *testing.T) {
	w := newWindow()
	w.view.SetHex(gt06Location)
	w.frame()
	button := w.view.click("hint:copy")
	for y := 0; !button.Hovered(); y += 4 {
		if y > w.size.Y {
			t.Fatal("the copy button was not found")
		}
		w.pointer(pointer.Move, image.Pt(w.size.X-40, y))
	}
	for range 5 {
		w.frame()
	}
	if at, ok := w.router.WakeupTime(); ok {
		t.Errorf("with the pointer resting on the button the next frame is due at %v", at)
	}
}

func TestFieldsAreReadableInEveryTheme(t *testing.T) {
	t.Cleanup(func() { kit.Use(kit.Dark) })
	want := func(t *testing.T, what string, ink, surface color.NRGBA) {
		t.Helper()
		if got := kit.Contrast(ink, surface); got < 4.5 {
			t.Errorf("%s has contrast %.2f, want at least 4.5", what, got)
		}
	}
	var spans []*protocols.Span
	for _, key := range []string{"header", "len", "id", "crc", "tail", "serial", "meta"} {
		spans = append(spans, &protocols.Span{ColorKey: key, Name: key})
	}
	for start := range 9 {
		spans = append(spans, &protocols.Span{ColorKey: "field", Name: "field", Start: start, End: start + 1})
	}
	for _, name := range kit.Names() {
		kit.Use(name)
		t.Run(name, func(t *testing.T) {
			surface := kit.Tool().Surface
			for _, sp := range spans {
				for _, row := range []color.NRGBA{surface, kit.Tool().Hover, kit.Tool().Selected} {
					want(t, "the field "+sp.ColorKey, colorForSpanText(sp, nil, row), row)
				}
				for _, selected := range []bool{false, true} {
					want(t, "a byte of "+sp.ColorKey, kit.Tool().Text, kit.Over(surface, colorForSpan(sp, selected, false, nil)))
				}
			}
		})
	}
}
