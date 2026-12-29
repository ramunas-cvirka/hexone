// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"image/color"
	"testing"

	"hexone/ui/kit"

	headlessterm "github.com/danielgatis/go-headless-term"
)

func TestTerminalProgramColorsAreReadableInEveryTheme(t *testing.T) {
	t.Cleanup(func() { kit.Use(kit.Dark) })
	for _, name := range kit.Names() {
		kit.Use(name)
		inks := newTerminalInks()
		for i := range 256 {
			cell := terminalCellFromHeadless(headlessterm.Cell{Char: 'x', Fg: &headlessterm.IndexedColor{Index: i}})
			if cell.FG == cell.BG {
				continue // black on black is hidden on purpose
			}
			shown := inks.shown(cell)
			if shown.BG != kit.Colors().Terminal.Background {
				t.Fatalf("%s: the default background is drawn as %v", name, shown.BG)
			}
			if got := kit.Contrast(shown.FG, shown.BG); got < 4.5 {
				t.Errorf("%s: colour %d has contrast %.2f", name, i, got)
			}
		}
	}
}

func TestTerminalKeepsColorsThatAreReadable(t *testing.T) {
	inks := newTerminalInks()
	white, blue := color.NRGBA{R: 255, G: 255, B: 255, A: 255}, color.NRGBA{B: 160, A: 255}
	cell := TerminalCell{Rune: 'x', FG: white, BG: blue}
	if got := inks.shown(cell); got != cell {
		t.Fatalf("a readable cell changed from %+v to %+v", cell, got)
	}
}

func TestTerminalHiddenTextStaysHidden(t *testing.T) {
	t.Cleanup(func() { kit.Use(kit.Dark) })
	for _, name := range kit.Names() {
		kit.Use(name)
		hidden := headlessterm.Cell{Char: 'x'}
		hidden.SetFlag(headlessterm.CellFlagHidden)
		if got := newTerminalInks().shown(terminalCellFromHeadless(hidden)); got.FG != got.BG {
			t.Fatalf("%s: hidden text is drawn in %v on %v", name, got.FG, got.BG)
		}
	}
}

func TestTerminalShapesKeepTheColorOfTheCellsTheyJoin(t *testing.T) {
	inks := newTerminalInks()
	for _, r := range []rune{'\ue0b0', '█', '─'} {
		cell := TerminalCell{Rune: r, FG: color.NRGBA{B: 90, A: 255}, BG: color.NRGBA{R: 1, A: 255}}
		if got := inks.shown(cell); got.FG != cell.FG {
			t.Errorf("%q changed from %v to %v", r, cell.FG, got.FG)
		}
	}
}
