// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"image"
	"image/color"

	"hexone/ui/kit"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func listStyle(th *material.Theme, list *widget.List) material.ListStyle {
	style := material.List(th, list)
	style.AnchorStrategy = material.Overlay
	style.Track.MajorPadding = unit.Dp(1)
	style.Track.MinorPadding = unit.Dp(1)
	style.Track.Color = kit.Tool().ScrollTrack
	style.Indicator.MajorMinLen = unit.Dp(24)
	style.Indicator.MinorWidth = unit.Dp(6)
	style.Indicator.CornerRadius = 0
	style.Indicator.Color = kit.Tool().ScrollThumb
	style.Indicator.HoverColor = kit.Tool().Accent
	return style
}

func fillSurface(gtx layout.Context, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	fullW := gtx.Constraints.Max.X
	if fullW < dims.Size.X {
		fullW = dims.Size.X
	}
	if fullW < 1 {
		fullW = 1
	}
	fullH := dims.Size.Y
	if fullH < 1 {
		fullH = 1
	}
	rect := image.Rect(0, 0, fullW, fullH)
	paint.FillShape(gtx.Ops, kit.Tool().Surface, clip.Rect(rect).Op())
	drawRectBorder(gtx, image.Pt(fullW, fullH), kit.Tool().Rule, 1)
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(fullW, fullH)}
}

func fillBody(gtx layout.Context, bg color.NRGBA, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	fullW := gtx.Constraints.Max.X
	if fullW < dims.Size.X {
		fullW = dims.Size.X
	}
	if fullW < 1 {
		fullW = 1
	}
	if dims.Size.Y < 1 {
		dims.Size.Y = 1
	}
	paint.FillShape(gtx.Ops, bg, clip.Rect{Max: image.Pt(fullW, dims.Size.Y)}.Op())
	paint.FillShape(gtx.Ops, kit.Tool().Accent, clip.Rect{Max: image.Pt(1, dims.Size.Y)}.Op())
	paint.FillShape(gtx.Ops, kit.Tool().Rule, clip.Rect{Min: image.Pt(fullW-1, 0), Max: image.Pt(fullW, dims.Size.Y)}.Op())
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(fullW, dims.Size.Y)}
}

func sectionHeader(th *material.Theme, gtx layout.Context, typeface font.Typeface, title, rightText string, right layout.Widget) layout.Dimensions {
	titleLabel := material.Body2(th, "[ "+title+" ]")
	titleLabel.Font.Typeface = typeface
	titleLabel.Font.Weight = font.SemiBold
	titleLabel.TextSize = kit.ThemeSp(th, 11)
	titleLabel.Color = kit.Tool().Accent
	titleLabel.MaxLines = 1

	var rightWidget layout.Widget
	if right != nil {
		rightWidget = right
	} else if rightText != "" {
		rightWidget = func(gtx layout.Context) layout.Dimensions {
			lbl := material.Body2(th, "[ "+rightText+" ]")
			lbl.Font.Typeface = typeface
			lbl.Font.Weight = font.Medium
			lbl.TextSize = kit.ThemeSp(th, 10)
			lbl.Color = kit.Tool().Hint
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}
	}

	mask := func(w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return kit.Fill(gtx, kit.Tool().Surface, w)
		}
	}

	return fillHeader(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7), Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(mask(titleLabel.Layout)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					w := gtx.Constraints.Max.X
					if w < 1 {
						w = 1
					}
					return layout.Dimensions{Size: image.Pt(w, 1)}
				}),
			}
			if rightWidget != nil {
				children = append(children, layout.Rigid(mask(rightWidget)))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func fillHeader(gtx layout.Context, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	fullW := gtx.Constraints.Max.X
	if fullW < dims.Size.X {
		fullW = dims.Size.X
	}
	if fullW < 1 {
		fullW = 1
	}
	minH := gtx.Dp(unit.Dp(23))
	if dims.Size.Y < minH {
		dims.Size.Y = minH
	}
	paint.FillShape(gtx.Ops, kit.Tool().Surface, clip.Rect{Max: image.Pt(fullW, dims.Size.Y)}.Op())
	lineY := dims.Size.Y / 2
	paint.FillShape(gtx.Ops, kit.Tool().Rule, clip.Rect{Min: image.Pt(0, lineY), Max: image.Pt(fullW, lineY+1)}.Op())
	paint.FillShape(gtx.Ops, kit.Tool().Rule, clip.Rect{Min: image.Pt(fullW-1, 0), Max: image.Pt(fullW, dims.Size.Y)}.Op())
	paint.FillShape(gtx.Ops, kit.Tool().Accent, clip.Rect{Max: image.Pt(1, dims.Size.Y)}.Op())
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(fullW, dims.Size.Y)}
}

func minHeight(gtx layout.Context, h int, wid layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	d := wid(gtx)
	call := m.Stop()
	if d.Size.Y < h {
		d.Size.Y = h
	}
	call.Add(gtx.Ops)
	return d
}

func drawRectBorder(gtx layout.Context, sz image.Point, c color.NRGBA, wPx int) {
	if sz.X <= 0 || sz.Y <= 0 {
		return
	}
	r := image.Rect(0, 0, sz.X, sz.Y)
	paint.FillShape(gtx.Ops, c, clip.Rect{Min: r.Min, Max: image.Pt(r.Max.X, r.Min.Y+wPx)}.Op())
	paint.FillShape(gtx.Ops, c, clip.Rect{Min: image.Pt(r.Min.X, r.Max.Y-wPx), Max: r.Max}.Op())
	paint.FillShape(gtx.Ops, c, clip.Rect{Min: r.Min, Max: image.Pt(r.Min.X+wPx, r.Max.Y)}.Op())
	paint.FillShape(gtx.Ops, c, clip.Rect{Min: image.Pt(r.Max.X-wPx, r.Min.Y), Max: r.Max}.Op())
}

func drawDottedBorder(gtx layout.Context, sz image.Point, c color.NRGBA) {
	if sz.X <= 0 || sz.Y <= 0 {
		return
	}
	dot := 2
	gap := 4
	w := 1

	for x := 0; x < sz.X; x += dot + gap {
		x2 := x + dot
		if x2 > sz.X {
			x2 = sz.X
		}
		paint.FillShape(gtx.Ops, c, clip.Rect{Min: image.Pt(x, 0), Max: image.Pt(x2, w)}.Op())
		paint.FillShape(gtx.Ops, c, clip.Rect{Min: image.Pt(x, sz.Y-w), Max: image.Pt(x2, sz.Y)}.Op())
	}
	for y := 0; y < sz.Y; y += dot + gap {
		y2 := y + dot
		if y2 > sz.Y {
			y2 = sz.Y
		}
		paint.FillShape(gtx.Ops, c, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(w, y2)}.Op())
		paint.FillShape(gtx.Ops, c, clip.Rect{Min: image.Pt(sz.X-w, y), Max: image.Pt(sz.X, y2)}.Op())
	}
}
