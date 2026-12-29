// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image/color"
	"testing"
)

func forEachPalette(t *testing.T, check func(t *testing.T, p *Palette, dialog color.NRGBA)) {
	t.Helper()
	t.Cleanup(func() { Use(Dark) })
	for _, name := range Names() {
		Use(name)
		p := Colors()
		t.Run(name, func(t *testing.T) { check(t, p, Over(p.Window, p.Dialog)) })
	}
}

func TestControlsAreReadableInEveryState(t *testing.T) {
	forEachPalette(t, func(t *testing.T, _ *Palette, dialog color.NRGBA) {
		for bits := range 16 {
			state := Control{Hovered: bits&1 != 0, Focused: bits&2 != 0, On: bits&4 != 0, Danger: bits&8 != 0}
			fill, line, ink := state.Colors()
			surface := Over(dialog, fill)
			if got := Contrast(ink, surface); got < quietText {
				t.Errorf("%+v: text has contrast %.2f", state, got)
			}
			if got := Contrast(Over(surface, line), surface); state.Focused && got < controlEdge {
				t.Errorf("%+v: the focus line has contrast %.2f", state, got)
			}
		}
	})
}

func TestRowsAreReadableAndTellTheirStatesApart(t *testing.T) {
	forEachPalette(t, func(t *testing.T, p *Palette, dialog color.NRGBA) {
		panel := Over(dialog, p.Panel)
		seen := map[color.NRGBA]string{panel: "plain"}
		for name, fill := range map[string]color.NRGBA{
			"hovered":              RowFill(false, true, false),
			"focused":              RowFill(false, false, true),
			"selected":             RowFill(true, false, false),
			"selected and focused": RowFill(true, false, true),
		} {
			surface := Over(panel, fill)
			if got := Contrast(p.Text, surface); got < readableText {
				t.Errorf("%s: text has contrast %.2f", name, got)
			}
			if got := Contrast(p.TextMuted, surface); got < quietText {
				t.Errorf("%s: muted text has contrast %.2f", name, got)
			}
			if other, ok := seen[surface]; ok {
				t.Errorf("a %s row looks like a %s one", name, other)
			}
			seen[surface] = name
		}
		if RowFill(false, false, false).A != 0 {
			t.Error("a plain row is painted")
		}
	})
}

func TestRemoveButtonStandsOut(t *testing.T) {
	forEachPalette(t, func(t *testing.T, p *Palette, dialog color.NRGBA) {
		panel := Over(dialog, p.Panel)
		for name, state := range map[string][3]bool{"plain": {}, "hovered": {true}, "pressed": {true, true}, "focused": {false, false, true}} {
			hover := float32(0)
			if state[0] {
				hover = 1
			}
			fill, ink := RemoveColors(hover, state[1], state[2])
			surface := Over(panel, fill)
			if got := Contrast(Over(surface, ink), surface); got < controlEdge {
				t.Errorf("%s: the cross has contrast %.2f", name, got)
			}
		}
	})
}

func TestQuietTextStaysReadable(t *testing.T) {
	black, white := color.NRGBA{A: 255}, color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	slate := color.NRGBA{R: 0x38, G: 0x3F, B: 0x49, A: 255}
	for _, c := range []struct{ text, surface color.NRGBA }{{white, black}, {black, white}, {white, slate}} {
		for _, amount := range []float32{0, 0.4, 0.6, 0.9} {
			if got := Contrast(Quiet(c.text, c.surface, amount), c.surface); got < quietText {
				t.Errorf("%v on %v by %.1f has contrast %.2f", c.text, c.surface, amount, got)
			}
		}
	}
	if got, want := Quiet(white, black, 0.3), Mix(white, black, 0.3); got != want {
		t.Errorf("readable text became %v, want %v", got, want)
	}
	faint := color.NRGBA{R: 40, G: 40, B: 40, A: 255}
	if got := Quiet(faint, black, 0.5); got != faint {
		t.Errorf("text that starts too faint became %v, want it unchanged", got)
	}
}
