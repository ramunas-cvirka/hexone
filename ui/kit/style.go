// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image/color"

	"gioui.org/font"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// Text sizes at the default interface font size.
const (
	TitleSize   unit.Sp = 12
	BodySize    unit.Sp = 10
	CaptionSize unit.Sp = 9
)

// Style carries what the kit needs to know about the user's font settings.
type Style struct {
	Theme *material.Theme
	Face  font.Typeface
	Scale float32 // of the interface font size to its default; 0 means 1
}

func (s Style) scale() float32 {
	if s.Scale <= 0 {
		return 1
	}
	return s.Scale
}

// Sp scales a text size by the interface font size.
func (s Style) Sp(size unit.Sp) unit.Sp {
	return max(unit.Sp(float32(size)*s.scale()), 1)
}

// Dp scales a width that has to grow with the text in it.
func (s Style) Dp(size unit.Dp) unit.Dp {
	return unit.Dp(float32(size) * s.scale())
}

// Label is text in the interface font.
func (s Style) Label(text string, size unit.Sp, ink color.NRGBA) material.LabelStyle {
	label := material.Label(s.Theme, s.Sp(size), text)
	label.Font.Typeface = s.Face
	label.Color = ink
	return label
}

// OneLine is a Label that is cut with an ellipsis instead of wrapping.
func (s Style) OneLine(text string, size unit.Sp, ink color.NRGBA) material.LabelStyle {
	label := s.Label(text, size, ink)
	label.MaxLines = 1
	label.Truncator = "…"
	return label
}

// Title is the heading of a dialog.
func (s Style) Title(text string) material.LabelStyle {
	label := s.OneLine(text, TitleSize, Colors().TextStrong)
	label.Font.Weight = font.Bold
	return label
}

// Caption is the small text above a field or below a control.
func (s Style) Caption(text string) material.LabelStyle {
	return s.Label(text, CaptionSize, Colors().TextHint)
}

// Error is the message under the fields of a dialog.
func (s Style) Error(text string) material.LabelStyle {
	label := s.Label(text, CaptionSize, Colors().Error)
	label.MaxLines = 2
	return label
}
