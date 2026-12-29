// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"hexone/ui/kit"
	"image/color"
)

// kit.PopupColors returns the colours of menus over the file panes.
func (ui *UI) filePanePopupTheme() kit.PopupColors {
	palette := filePanePaletteFromConfig(nil)
	if ui != nil {
		palette = filePanePaletteFromConfig(ui.fmCfg)
	}

	bg := kit.Mix(palette.PaneBg, palette.CurrentDirBg, 0.16)
	switch {
	case kit.Luminance(palette.PaneBg) > kit.Luminance(palette.PaneFg):
		// What lies above a light pane is lighter still.
		bg = kit.Mix(palette.PaneBg, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 0.3)
	case kit.Lightness(palette.PaneBg) > 20:
		// Above a pane of medium darkness it is darker, as the dialogs are.
		bg = kit.Mix(palette.PaneBg, color.NRGBA{A: 255}, 0.3)
	}
	bg.A = 255
	border := filePaneActiveBorderColor(bg)
	border.A = 76
	text := bestContrastColor(bg, palette.PaneFg, palette.CurrentDirFg, palette.HoverFg, palette.SelectedFg)
	muted := kit.Quiet(text, bg, 0.44)
	title := kit.Quiet(text, bg, 0.52)
	hoverBg := palette.PopupHoverBg
	hoverBg.A = 255
	hoverText := palette.PopupHoverFg
	activeBg := kit.Mix(bg, palette.SelectedBg, 0.72)
	activeBg.A = 255
	activeText := bestContrastColor(activeBg, palette.SelectedFg, palette.HoverFg, text)
	disabledText := kit.Readable(kit.WithAlpha(kit.Mix(text, bg, 0.5), 255), bg, 3)
	divider := kit.Mix(border, bg, 0.35)
	divider.A = 60
	buttonBg := kit.Mix(bg, palette.CurrentDirBg, 0.22)
	buttonBg.A = 255
	buttonBorder := kit.Mix(border, palette.CurrentDirFg, 0.26)
	buttonBorder.A = 78

	return kit.PopupColors{
		Bg:           bg,
		Border:       border,
		Text:         text,
		Muted:        muted,
		Title:        title,
		HoverBg:      hoverBg,
		HoverText:    hoverText,
		ActiveBg:     activeBg,
		ActiveText:   activeText,
		DisabledText: disabledText,
		Divider:      divider,
		ButtonBg:     buttonBg,
		ButtonBorder: buttonBorder,
	}
}
