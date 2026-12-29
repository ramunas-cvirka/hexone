// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"gioui.org/widget/material"

	"hexone/ui/kit"
)

// dialogStyle gives the shared controls the interface font the user chose.
func (ui *UI) dialogStyle(th *material.Theme) kit.Style {
	return kit.Style{
		Theme: th,
		Face:  ui.interfaceTypeface(),
		Scale: float32(ui.interfaceBaseTextSize()) / float32(defaultUIFontSp),
	}
}

// settingsStyle is dialogStyle with the slightly larger text of Settings.
func (ui *UI) settingsStyle(th *material.Theme) kit.Style {
	style := ui.dialogStyle(th)
	style.Scale *= modalFontScale
	return style
}
