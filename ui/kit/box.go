// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// Space between things. Use these steps instead of a new number, so that
// dialogs line up with each other.
const (
	SpaceXS unit.Dp = 2 // a label and its field
	SpaceS  unit.Dp = 4 // things that belong together
	SpaceM  unit.Dp = 6 // rows
	SpaceL  unit.Dp = 8 // groups, and above and below a divider
	SpaceXL unit.Dp = 12
)

// Corner sizes.
const (
	CornerSmall   unit.Dp = 4
	CornerControl unit.Dp = 6
	CornerDialog  unit.Dp = 6
	CornerPane    unit.Dp = 8
)

// Fill paints bg behind w.
func Fill(gtx layout.Context, bg color.NRGBA, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	if bg.A != 0 {
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: dims.Size}.Op())
	}
	call.Add(gtx.Ops)
	return dims
}

// FillRounded paints a rounded box with a border behind w.
func FillRounded(gtx layout.Context, radius int, bg, border color.NRGBA, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	shape := clip.UniformRRect(image.Rectangle{Max: dims.Size}, radius)
	paint.FillShape(gtx.Ops, bg, shape.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, border, clip.Stroke{Path: shape.Path(gtx.Ops), Width: 1}.Op())
	call.Add(gtx.Ops)
	return dims
}

// FillRoundedClip is FillRounded for content that would cover the corners.
func FillRoundedClip(gtx layout.Context, radius int, bg, border color.NRGBA, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		call.Add(gtx.Ops)
		return dims
	}
	shape := clip.UniformRRect(image.Rectangle{Max: dims.Size}, radius)
	paint.FillShape(gtx.Ops, bg, shape.Op(gtx.Ops))
	defer shape.Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	paint.FillShape(gtx.Ops, border, clip.Stroke{Path: shape.Path(gtx.Ops), Width: 1}.Op())
	return dims
}

// FillFlat paints a box with square corners and a border behind w.
func FillFlat(gtx layout.Context, bg, border color.NRGBA, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	if dims.Size.X > 0 && dims.Size.Y > 0 {
		if bg.A != 0 {
			paint.FillShape(gtx.Ops, bg, clip.Rect{Max: dims.Size}.Op())
		}
		FlatBorder(gtx, dims.Size, border)
	}
	call.Add(gtx.Ops)
	return dims
}

// FlatBorder draws a border of one pixel inside size.
func FlatBorder(gtx layout.Context, size image.Point, border color.NRGBA) {
	if border.A == 0 || size.X <= 0 || size.Y <= 0 {
		return
	}
	for _, side := range [...]image.Rectangle{
		image.Rect(0, 0, size.X, 1),
		image.Rect(0, size.Y-1, size.X, size.Y),
		image.Rect(0, 0, 1, size.Y),
		image.Rect(size.X-1, 0, size.X, size.Y),
	} {
		paint.FillShape(gtx.Ops, border, clip.Rect(side).Op())
	}
}

// FixedWidth lays w out exactly width pixels wide.
func FixedWidth(gtx layout.Context, width int, w layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	dims.Size.X = max(dims.Size.X, width)
	call.Add(gtx.Ops)
	return dims
}

// FixedHeight lays w out exactly height pixels high.
func FixedHeight(gtx layout.Context, height int, w layout.Widget) layout.Dimensions {
	height = max(height, 1)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = height, height
	return w(gtx)
}

// MeasureLabel returns the size of a label that has all the room it needs.
func MeasureLabel(gtx layout.Context, label material.LabelStyle) layout.Dimensions {
	gtx.Ops = new(op.Ops)
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<30, 1<<30)}
	return label.Layout(gtx)
}

// Divider draws a line across the width of a dialog.
func Divider(gtx layout.Context) layout.Dimensions {
	size := image.Pt(max(gtx.Constraints.Max.X, 1), max(gtx.Dp(1), 1))
	paint.FillShape(gtx.Ops, Colors().Divider, clip.Rect{Max: size}.Op())
	return layout.Dimensions{Size: size}
}

// VerticalDivider draws a line down the height of a dialog.
func VerticalDivider(gtx layout.Context) layout.Dimensions {
	size := image.Pt(max(gtx.Dp(1), 1), max(gtx.Constraints.Max.Y, 1))
	paint.FillShape(gtx.Ops, Colors().Divider, clip.Rect{Max: size}.Op())
	return layout.Dimensions{Size: size}
}

// Gap is empty vertical space in a column.
func Gap(height unit.Dp) layout.FlexChild {
	return layout.Rigid(layout.Spacer{Height: height}.Layout)
}
