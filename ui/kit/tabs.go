// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// Tab is one choice in a strip of which exactly one is on.
type Tab struct {
	Label    string
	Face     font.Typeface // empty means the interface font
	Click    *widget.Clickable
	Active   float32 // 1 when chosen, between 0 and 1 while that changes
	Hover    float32
	Pulse    float32
	Focus    float32
	Disabled bool
}

func (s Style) tabLabel(tab Tab, size unit.Sp, ink color.NRGBA) material.LabelStyle {
	label := s.Label(tab.Label, size, ink)
	if tab.Face != "" {
		label.Font.Typeface = tab.Face
	}
	label.Font.Weight = font.Medium
	label.MaxLines = 1
	label.Alignment = text.Middle
	return label
}

// tabWidths follows the labels, and shares the room when they do not fit.
func (s Style) tabWidths(gtx layout.Context, size unit.Sp, tabs []Tab) []int {
	widths := make([]int, len(tabs))
	total := 0
	for i, tab := range tabs {
		text := MeasureLabel(gtx, s.tabLabel(tab, size, color.NRGBA{})).Size.X
		widths[i] = max(text+2*gtx.Dp(10), gtx.Dp(30))
		total += widths[i]
	}
	room := gtx.Constraints.Max.X
	if room <= 0 || total <= room {
		return widths
	}
	used := 0
	for i := range widths {
		widths[i] = max(widths[i]*room/total, 1)
		used += widths[i]
	}
	for i := len(widths) - 1; i >= 0 && used < room; i-- {
		widths[i]++
		used++
	}
	return widths
}

// SegmentText is the colour of a label that lies on Segment by the amount
// active, from 0 to 1.
func SegmentText(active, hover, pulse float32) color.NRGBA {
	colors := Colors()
	return Mix(colors.Text, colors.TextStrong, max(active, hover*0.7+pulse*0.25))
}

func tabColors(tab Tab, active float32) (fill, ink color.NRGBA) {
	colors := Colors()
	if tab.Disabled {
		return color.NRGBA{}, colors.TextDisabled
	}
	fill = Fade(colors.RowHover, max(tab.Hover*(1-active)*0.8, tab.Pulse*0.6))
	ink = SegmentText(active, tab.Hover, tab.Pulse)
	return fill, Mix(ink, colors.TextFocus, tab.Focus)
}

// Tabs draws a strip of tabs. slider is where the highlight stands, counted in
// tabs, so that it can glide from one to the next. height is in pixels.
func (s Style) Tabs(gtx layout.Context, height int, slider float32, size unit.Sp, tabs []Tab) layout.Dimensions {
	if len(tabs) == 0 {
		return layout.Dimensions{}
	}
	height = max(height, 1)
	last := len(tabs) - 1
	slider = min(max(slider, 0), float32(last))
	widths := s.tabWidths(gtx, size, tabs)
	starts := make([]int, len(widths))
	total := 0
	for i, width := range widths {
		starts[i] = total
		total += width
	}
	colors := Colors()
	return FixedWidth(gtx, total, func(gtx layout.Context) layout.Dimensions {
		return FillRounded(gtx, gtx.Dp(CornerControl), colors.Panel, colors.Border, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(1).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return FixedHeight(gtx, height, func(gtx layout.Context) layout.Dimensions {
					radius := max(gtx.Dp(CornerControl-1), 1)
					from := min(int(slider), last)
					to := min(from+1, last)
					part := slider - float32(from)
					between := func(values []int) int {
						return int(float32(values[from]) + float32(values[to]-values[from])*part)
					}
					left, width := between(starts), max(between(widths), 1)

					defer clip.UniformRRect(image.Rect(0, 0, total, height), radius).Push(gtx.Ops).Pop()
					highlight := image.Rect(left, 0, left+width, height)
					paint.FillShape(gtx.Ops, colors.Segment, clip.UniformRRect(highlight, radius).Op(gtx.Ops))

					children := make([]layout.FlexChild, len(tabs))
					for i, tab := range tabs {
						near := max(1-max(float32(i)-slider, slider-float32(i)), 0)
						children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(widths[i], height))
							return s.tab(gtx, size, tab, min(tab.Active*0.8+near*0.45, 1))
						})
					}
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
				})
			})
		})
	})
}

func (s Style) tab(gtx layout.Context, size unit.Sp, tab Tab, active float32) layout.Dimensions {
	area := gtx.Constraints.Max
	return tab.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: area}.Push(gtx.Ops).Pop()
		if tab.Click.Pressed() {
			tab.Pulse = max(tab.Pulse, 0.5)
		}
		if !tab.Disabled {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		fill, ink := tabColors(tab, active)
		if fill.A != 0 {
			paint.Fill(gtx.Ops, fill)
		}
		dims := CenteredLabel(gtx, s.tabLabel(tab, size, ink))
		if tab.Focus > 0 {
			pad := gtx.Dp(5)
			if 2*pad >= area.X {
				pad = 0
			}
			line := max(gtx.Dp(2), 1)
			paint.FillShape(gtx.Ops, Fade(Colors().Focus, tab.Focus), clip.UniformRRect(image.Rect(pad, area.Y-line, area.X-pad, area.Y), line).Op(gtx.Ops))
		}
		return dims
	})
}
