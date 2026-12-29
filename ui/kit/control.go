// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import "image/color"

// Control is the state of a small control: a stepper, a drop-down button, a
// toggle in a toolbar, a button inside a dialog.
type Control struct {
	Hovered bool
	Focused bool
	On      bool // the mode is on, the menu is open, or it is the main action
	Danger  bool // removes something, which shows once it is about to happen
}

// Colors returns the background, the border or underline, and the text.
func (c Control) Colors() (fill, line, ink color.NRGBA) {
	colors := Colors()
	fill, line, ink = colors.Button, colors.Border, colors.Text
	switch {
	case c.Danger && (c.Hovered || c.Focused):
		fill, line, ink = colors.Danger, colors.DangerLine, colors.OnDanger
	case c.On:
		fill, line, ink = colors.Primary, colors.PrimaryLine, colors.OnPrimary
	case c.Focused:
		fill, ink = colors.ButtonFocused, colors.TextFocus
	case c.Hovered:
		fill, line, ink = colors.ButtonHover, colors.BorderStrong, colors.TextStrong
	}
	if c.Focused {
		line = Readable(colors.Focus, Over(Over(colors.Window, colors.Dialog), fill), markContrast)
	}
	return fill, line, ink
}

// RowFill is the background of a row in a list.
func RowFill(selected, hovered, focused bool) color.NRGBA {
	chosen := Colors().RowSelected
	switch {
	case selected && focused:
		return chosen
	case selected:
		return Fade(chosen, 0.75)
	case focused:
		return Fade(chosen, 0.5)
	case hovered:
		return Colors().RowHover
	}
	return color.NRGBA{}
}

// RemoveColors are those of a cross that removes the row it is in.
func RemoveColors(hover float32, pressed, focused bool) (fill, ink color.NRGBA) {
	colors := Colors()
	ink = colors.TextMuted
	if focused {
		fill, ink = colors.ButtonFocused, colors.TextFocus
	}
	if pressed {
		return colors.DangerPressed, colors.OnDanger
	}
	return Mix(fill, colors.Danger, hover), Mix(ink, colors.OnDanger, hover)
}
