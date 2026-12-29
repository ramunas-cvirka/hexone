// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// Field is the box around a text field: a line along the bottom, which is
// thicker and brighter while the field has the keyboard.
func Field(gtx layout.Context, focused, enabled bool, inner layout.Widget) layout.Dimensions {
	return field(gtx, focused, enabled, layout.Inset{Left: 6, Right: 6, Top: 3, Bottom: 3}, inner)
}

// CompactField is Field for a narrow control, such as a number.
func CompactField(gtx layout.Context, focused, enabled bool, inner layout.Widget) layout.Dimensions {
	side := unit.Dp(4)
	return field(gtx, focused, enabled, layout.Inset{Left: side, Right: side, Top: 1, Bottom: 1}, inner)
}

func field(gtx layout.Context, focused, enabled bool, inset layout.Inset, inner layout.Widget) layout.Dimensions {
	colors := Colors()
	fill, border, line, lineHeight := colors.Field, colors.Border, colors.FieldLine, 1
	switch {
	case !enabled:
		fill, border, line = colors.FieldDisabled, Fade(colors.Border, 0.5), colors.FieldLineDisabled
	case focused:
		fill, border, line, lineHeight = colors.FieldFocused, colors.BorderStrong, colors.FieldLineFocused, 2
	}
	m := op.Record(gtx.Ops)
	dims := inset.Layout(gtx, inner)
	call := m.Stop()
	shape := clip.UniformRRect(image.Rectangle{Max: dims.Size}, 0)
	paint.FillShape(gtx.Ops, fill, shape.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, border, clip.Stroke{Path: shape.Path(gtx.Ops), Width: 1}.Op())
	if dims.Size.Y >= lineHeight {
		paint.FillShape(gtx.Ops, line, clip.Rect(image.Rect(0, dims.Size.Y-lineHeight, dims.Size.X, dims.Size.Y)).Op())
	}
	call.Add(gtx.Ops)
	return dims
}
