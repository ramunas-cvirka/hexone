// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image"
	"image/color"
	"slices"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
)

// Choice moves the highlight of a control that has one of several values. The
// value itself stays with the caller. Its zero value is ready to use.
type Choice struct {
	Anim
	previous string
	moving   bool
	since    time.Time
}

// Option is one value of a Choice.
type Option struct {
	Key      string
	Label    string
	Face     font.Typeface // empty means the interface font
	Click    *widget.Clickable
	Disabled bool
}

// Set changes *current to next and starts the movement.
func (c *Choice) Set(current *string, next string, now time.Time) {
	if c == nil || current == nil || *current == next {
		return
	}
	c.From(*current, now)
	*current = next
}

// From starts the movement away from a value that has already changed.
func (c *Choice) From(previous string, now time.Time) {
	c.previous, c.moving, c.since = previous, true, now
}

// progress returns how far the movement from the previous value has come.
func (c *Choice) progress(now time.Time, current string) (float32, bool) {
	if c == nil || !c.moving {
		return 1, false
	}
	elapsed := now.Sub(c.since)
	if elapsed >= SlideDuration || c.previous == current {
		c.previous, c.moving = "", false
		return 1, false
	}
	t := min(max(float32(elapsed)/float32(SlideDuration), 0), 1)
	return t * t * (3 - 2*t), true
}

// Fill returns how strongly to mark key as chosen, from 0 to 1, and whether
// that is still changing.
func (c *Choice) Fill(now time.Time, current, key string) (float32, bool) {
	t, moving := c.progress(now, current)
	switch {
	case key == current:
		return t, moving
	case moving && key == c.previous:
		return 1 - t, true
	}
	return 0, moving
}

// Position returns where the highlight stands, counted in keys.
func (c *Choice) Position(now time.Time, current string, keys []string) (float32, bool) {
	to := float32(max(slices.Index(keys, current), 0))
	t, moving := c.progress(now, current)
	if !moving {
		return to, false
	}
	from := float32(max(slices.Index(keys, c.previous), 0))
	return from + (to-from)*t, true
}

// tabs reads the state of the options for this frame, and asks for another
// frame while something moves.
func (c *Choice) tabs(gtx layout.Context, current string, focused bool, options []Option) (tabs []Tab, slider float32) {
	hovered := ""
	keys := make([]string, len(options))
	for i, option := range options {
		keys[i] = option.Key
		if !option.Disabled && gtx.Enabled() && option.Click.Hovered() {
			hovered = option.Key
		}
	}
	var anim *Anim
	if c != nil {
		anim = &c.Anim
		anim.SetHover(hovered, gtx.Now)
	}
	slider, moving := c.Position(gtx.Now, current, keys)
	tabs = make([]Tab, len(options))
	for i, option := range options {
		tab := Tab{Label: option.Label, Face: option.Face, Click: option.Click, Disabled: option.Disabled || !gtx.Enabled()}
		var hovers, pulses bool
		tab.Active, _ = c.Fill(gtx.Now, current, option.Key)
		tab.Hover, hovers = anim.Hover(gtx.Now, option.Key)
		tab.Pulse, pulses = anim.Pulse(gtx.Now, option.Key)
		if focused && option.Key == current {
			tab.Focus = 1
		}
		moving = moving || hovers || pulses
		tabs[i] = tab
	}
	if moving {
		gtx.Execute(op.InvalidateCmd{})
	}
	return tabs, slider
}

// Choose draws the options side by side with the chosen one highlighted.
func (s Style) Choose(gtx layout.Context, choice *Choice, height unit.Dp, size unit.Sp, current string, focused bool, options []Option) layout.Dimensions {
	tabs, slider := choice.tabs(gtx, current, focused, options)
	return s.Tabs(gtx, gtx.Dp(height), slider, size, tabs)
}

// NavRowHeight is the height of a row in Nav.
const NavRowHeight unit.Dp = 30

// Nav draws the options below each other, to choose a page of a dialog.
func (s Style) Nav(gtx layout.Context, choice *Choice, current string, focused bool, options []Option) layout.Dimensions {
	tabs, slider := choice.tabs(gtx, current, focused, options)
	row, line := max(gtx.Dp(NavRowHeight), 1), max(gtx.Dp(1), 1)
	total := row*len(tabs) + line*max(len(tabs)-1, 0)
	colors := Colors()
	return Fill(gtx, colors.Panel, func(gtx layout.Context) layout.Dimensions {
		return FixedHeight(gtx, total, func(gtx layout.Context) layout.Dimensions {
			width := max(gtx.Constraints.Max.X, 1)
			defer clip.Rect{Max: image.Pt(width, total)}.Push(gtx.Ops).Pop()
			top := min(max(int(float32(row+line)*slider), 0), max(total-row, 0))
			paint.FillShape(gtx.Ops, colors.Segment, clip.Rect(image.Rect(0, top, width, top+row)).Op())
			children := make([]layout.FlexChild, 0, 2*len(tabs))
			for i, tab := range tabs {
				if i > 0 {
					children = append(children, layout.Rigid(NavSeparator))
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return s.NavRow(gtx, row, tab)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

// NavSeparator is the line between two rows of a list.
func NavSeparator(gtx layout.Context) layout.Dimensions {
	size := image.Pt(max(gtx.Constraints.Max.X, 1), max(gtx.Dp(1), 1))
	paint.FillShape(gtx.Ops, Colors().Border, clip.Rect{Max: size}.Op())
	return layout.Dimensions{Size: size}
}

// NavRow is one row of a list of which one is chosen. The caller draws the
// highlight behind it. height is in pixels.
func (s Style) NavRow(gtx layout.Context, height int, tab Tab) layout.Dimensions {
	return FixedHeight(gtx, height, func(gtx layout.Context) layout.Dimensions {
		return tab.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if tab.Click.Pressed() {
				tab.Pulse = max(tab.Pulse, 0.5)
			}
			if !tab.Disabled {
				defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
				pointer.CursorPointer.Add(gtx.Ops)
			}
			fill, ink := tabColors(tab, tab.Active)
			dims := Fill(gtx, fill, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: DialogInset, Right: DialogInset}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					label := s.Label(tab.Label, BodySize, ink)
					label.Font.Weight = font.Medium
					label.MaxLines = 1
					label.Alignment = text.Middle
					return CenteredLabel(gtx, label)
				})
			})
			if tab.Focus > 0 {
				mark(gtx, image.Rect(0, 0, max(gtx.Dp(2), 1), dims.Size.Y), Fade(Colors().Focus, tab.Focus))
			}
			return dims
		})
	})
}

func mark(gtx layout.Context, at image.Rectangle, ink color.NRGBA) {
	paint.FillShape(gtx.Ops, ink, clip.Rect(at).Op())
}
