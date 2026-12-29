// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"image/color"

	"hexone/ui/kit"
)

const (
	terminalTextContrast = 4.5 // WCAG AA
	terminalDimContrast  = 3.0 // a program asked for this text to be faint
)

// terminalInks fits the colours that programs choose to the theme. Those are
// meant for a black screen: the default background becomes that of the theme,
// and text that is hard to read on its background is made lighter or darker.
type terminalInks struct {
	palette *kit.Palette
	black   color.NRGBA // the default background, as the terminal reports it
	known   map[terminalInkKey]color.NRGBA
}

type terminalInkKey struct {
	fg, bg color.NRGBA
	dim    bool
}

func newTerminalInks() *terminalInks {
	return &terminalInks{palette: kit.Colors(), black: terminalColor(nil, false), known: map[terminalInkKey]color.NRGBA{}}
}

// shown returns the cell with the colours to draw it in.
func (inks *terminalInks) shown(cell TerminalCell) TerminalCell {
	hidden := cell.FG == cell.BG
	if cell.BG == inks.black {
		cell.BG = inks.palette.Terminal.Background
	}
	switch {
	case hidden:
		cell.FG = cell.BG
	case cell.Rune > ' ' && !terminalShapeRune(cell.Rune):
		cell.FG = inks.readable(terminalInkKey{fg: cell.FG, bg: cell.BG, dim: cell.Dim})
	}
	return cell
}

func (inks *terminalInks) readable(key terminalInkKey) color.NRGBA {
	if ink, ok := inks.known[key]; ok {
		return ink
	}
	if len(inks.known) >= 4096 {
		clear(inks.known) // a program that draws pictures uses any number
	}
	minimum := terminalTextContrast
	if key.dim {
		minimum = terminalDimContrast
	}
	target := contrastTextColor(key.bg)
	ink := key.fg
	for step := float32(0.1); step <= 1 && kit.Contrast(ink, key.bg) < minimum; step += 0.1 {
		ink = kit.Mix(key.fg, target, step)
	}
	inks.known[key] = ink
	return ink
}

// terminalShapeRune reports whether r is a line, a block or a separator that
// has to match the colour of the cells it joins.
func terminalShapeRune(r rune) bool {
	return r >= 0x2500 && r <= 0x259F || r >= 0xE0B0 && r <= 0xE0D7
}
