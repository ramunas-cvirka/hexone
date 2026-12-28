// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"image/color"
	"math/rand"
	"reflect"
	"runtime"
	"strings"
	"testing"

	headlessterm "github.com/danielgatis/go-headless-term"
)

func TestTerminalScrollbackMemory(t *testing.T) {
	const cols, lines = 200, terminalScrollbackLines + 100
	for _, tc := range []struct {
		name  string
		limit int64
		line  func(i int) string
	}{
		{"log", 4 << 20, func(i int) string {
			return fmt.Sprintf("\x1b[32mPASS\x1b[0m %06d %s\r\n", i, strings.Repeat("tests finished ", 12))
		}},
		{"every cell a new colour", 20 << 20, func(i int) string {
			var b strings.Builder
			for x := range cols - 1 {
				fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm%c", x, i%256, i/256, 'a'+x%26)
			}
			return b.String() + "\x1b[0m\r\n"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTerminalSession(nil)
			s.resize(30, cols)
			before := liveHeap()
			for i := range lines {
				s.writeOutput([]byte(tc.line(i)))
			}
			if got := s.term.ScrollbackLen(); got != terminalScrollbackLines {
				t.Fatalf("scrollback holds %d lines, want %d", got, terminalScrollbackLines)
			}
			if got := liveHeap() - before; got > tc.limit {
				t.Fatalf("scrollback holds %.1f MB, want at most %d MB", float64(got)/(1<<20), tc.limit>>20)
			}
			runtime.KeepAlive(s)
		})
	}
}

// randomTerminalLine mixes runs of equal cells with single odd ones, using
// every kind of colour and attachment a cell can carry.
func randomTerminalLine(r *rand.Rand) []headlessterm.Cell {
	colors := []func() color.Color{
		func() color.Color { return nil },
		func() color.Color { return &headlessterm.NamedColor{Name: r.Intn(269)} },
		func() color.Color { return &headlessterm.IndexedColor{Index: r.Intn(256)} },
		func() color.Color {
			return color.RGBA{R: uint8(r.Intn(256)), G: uint8(r.Intn(256)), B: uint8(r.Intn(256)), A: 255}
		},
	}
	runes := []rune{0, ' ', 'x', 'Ž', '界', '🙂', '\ue0b0'}
	line := make([]headlessterm.Cell, 0, 240)
	for range r.Intn(12) {
		cell := headlessterm.NewCell()
		if r.Intn(4) > 0 {
			cell.Fg = colors[r.Intn(len(colors))]()
			cell.Bg = colors[r.Intn(len(colors))]()
			cell.UnderlineColor = colors[r.Intn(len(colors))]()
			cell.Flags = headlessterm.CellFlags(r.Intn(1 << 16))
		}
		if r.Intn(5) == 0 {
			cell.Hyperlink = &headlessterm.Hyperlink{ID: "id", URI: "https://example.com"}
		}
		if r.Intn(9) == 0 {
			cell.Image = &headlessterm.CellImage{ImageID: 7}
		}
		for range 1 + r.Intn(20) {
			cell.Char = runes[r.Intn(len(runes))]
			line = append(line, cell)
		}
	}
	return line
}

// requireSameTerminalLine compares everything but the dirty flag, which only
// tracks repaints of the live screen.
func requireSameTerminalLine(t *testing.T, what string, got, want []headlessterm.Cell) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d cells, want %d", what, len(got), len(want))
	}
	for i := range want {
		g, w := got[i], want[i]
		g.ClearDirty()
		w.ClearDirty()
		if g.Hyperlink != w.Hyperlink || g.Image != w.Image || !reflect.DeepEqual(g, w) {
			t.Fatalf("%s: cell %d = %+v, want %+v", what, i, g, w)
		}
	}
}

func TestTerminalScrollbackMatchesLibraryStore(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	want := headlessterm.NewMemoryScrollback(50)
	got := newTerminalScrollback(50)
	for step := range 6000 {
		what := fmt.Sprintf("step %d", step)
		switch op := r.Intn(1000); {
		case op < 700:
			line := randomTerminalLine(r)
			want.Push(line)
			got.Push(line)
			clear(line) // the terminal may reuse the slice
		case op < 980:
			requireSameTerminalLine(t, what+" pop", got.Pop(), want.Pop())
		case op < 995:
			limit := 1 + r.Intn(150)
			want.SetMaxLines(limit)
			got.SetMaxLines(limit)
		default:
			want.Clear()
			got.Clear()
		}
		if got.Len() != want.Len() || got.MaxLines() != want.MaxLines() {
			t.Fatalf("%s: len/max %d/%d, want %d/%d", what, got.Len(), got.MaxLines(), want.Len(), want.MaxLines())
		}
		for _, i := range []int{-1, 0, want.Len() / 2, want.Len() - 1, want.Len()} {
			requireSameTerminalLine(t, fmt.Sprintf("%s line %d", what, i), got.Line(i), want.Line(i))
		}
	}
}

// Growing the window pulls lines back out of scrollback onto the live screen.
func TestTerminalResizeRestoresScrollbackColours(t *testing.T) {
	s := newTerminalSession(nil)
	s.resize(5, 40)
	for i := range 20 {
		s.writeOutput([]byte(fmt.Sprintf("\x1b[1;38;2;%d;2;3mline %d\x1b[0m\r\n", i, i)))
	}
	s.resize(12, 40)
	s.parserMu.Lock()
	defer s.parserMu.Unlock()
	scrollback := s.term.ScrollbackLen()
	if scrollback != 9 {
		t.Fatalf("scrollback=%d want 9", scrollback)
	}
	for row := range 20 {
		if got, want := s.virtualLineText(row, 0, 39, scrollback, false), fmt.Sprintf("line %d", row); got != want {
			t.Fatalf("row %d = %q want %q", row, got, want)
		}
		cell := s.virtualRow(row, 40, scrollback, false)[0]
		if want := (color.RGBA{R: uint8(row), G: 2, B: 3, A: 255}); cell.Fg != want || !cell.HasFlag(headlessterm.CellFlagBold) {
			t.Fatalf("row %d style = %+v, want bold %v", row, cell, want)
		}
	}
}
