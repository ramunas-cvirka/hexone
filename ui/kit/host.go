// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// DefaultTextSize is the font size that the sizes in the code are meant for.
const DefaultTextSize unit.Sp = 14

// PopupColors are the colours of menus and tooltips. They follow the colours
// of the file panes.
type PopupColors struct {
	Bg           color.NRGBA
	Border       color.NRGBA
	Text         color.NRGBA
	Muted        color.NRGBA
	Title        color.NRGBA
	HoverBg      color.NRGBA
	HoverText    color.NRGBA
	ActiveBg     color.NRGBA
	ActiveText   color.NRGBA
	DisabledText color.NRGBA
	Divider      color.NRGBA
	ButtonBg     color.NRGBA
	ButtonBorder color.NRGBA
}

// Host is what a tool in a package of its own gets from the application.
type Host struct {
	Face  font.Typeface
	Popup PopupColors

	// Editor lays out a text field with the application's right-click menu.
	Editor func(gtx layout.Context, id string, editor *widget.Editor, enabled bool, field layout.Widget) layout.Dimensions

	// Strip lays out tabs that can be closed, StripHeight pixels high.
	Strip       func(th *material.Theme, gtx layout.Context, strip *Strip, tabs []StripTab, active, focus color.NRGBA) (StripPress, layout.Dimensions)
	StripHeight func(gtx layout.Context) int
}

// LayoutEditor calls Editor, or just lays out the field when there is none.
func (h Host) LayoutEditor(gtx layout.Context, id string, editor *widget.Editor, enabled bool, field layout.Widget) layout.Dimensions {
	if h.Editor == nil {
		return field(gtx)
	}
	return h.Editor(gtx, id, editor, enabled, field)
}

// LayoutStrip calls Strip, or leaves room for one when there is none.
func (h Host) LayoutStrip(th *material.Theme, gtx layout.Context, strip *Strip, tabs []StripTab, active, focus color.NRGBA) (StripPress, layout.Dimensions) {
	if h.Strip == nil {
		return StripPress{Select: -1, Close: -1}, layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h.LayoutStripHeight(gtx))}
	}
	return h.Strip(th, gtx, strip, tabs, active, focus)
}

// LayoutStripHeight calls StripHeight, or returns a usual height.
func (h Host) LayoutStripHeight(gtx layout.Context) int {
	if h.StripHeight == nil {
		return gtx.Dp(22)
	}
	return h.StripHeight(gtx)
}

// ThemeSp scales a text size by the font size of the theme.
func ThemeSp(th *material.Theme, size unit.Sp) unit.Sp {
	if th == nil || th.TextSize <= 0 {
		return max(size, 1)
	}
	return max(size*th.TextSize/DefaultTextSize, 1)
}

// Ease turns an even movement from 0 to 1 into one that starts and ends slowly.
func Ease(t float32) float32 {
	t = min(max(t, 0), 1)
	return t * t * (3 - 2*t)
}

// Opening returns how a popup that opened at openedAt looks now: how visible
// it is, how many pixels it still has to drop, and whether it is moving.
func Opening(now, openedAt time.Time) (shown float32, drop int, moving bool) {
	elapsed := now.Sub(openedAt)
	if openedAt.IsZero() || elapsed >= PulseDuration {
		return 1, 0, false
	}
	shown = Ease(float32(elapsed) / float32(PulseDuration))
	return shown, int((1 - shown) * 6), true
}
