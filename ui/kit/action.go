// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

// Action is a button at the bottom of a dialog.
type Action struct {
	Key      string // names the button in the dialog's Anim
	Label    string
	Click    *widget.Clickable
	Disabled bool
	Focused  bool // has the keyboard
	Default  bool // is what Enter presses
}

// Actions lays out the buttons of a dialog side by side.
func (s Style) Actions(anim *Anim, actions ...Action) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		hovered := ""
		for _, action := range actions {
			if !action.Disabled && action.Click.Hovered() {
				hovered = action.Key
			}
		}
		anim.SetHover(hovered, gtx.Now)
		widths, height := s.actionWidths(gtx, actions)
		children := make([]layout.FlexChild, 0, 2*len(actions))
		for i, action := range actions {
			hover, hoverMoves := anim.Hover(gtx.Now, action.Key)
			pulse, pulseMoves := anim.Pulse(gtx.Now, action.Key)
			if hoverMoves || pulseMoves {
				gtx.Execute(op.InvalidateCmd{})
			}
			if i > 0 {
				children = append(children, layout.Rigid(layout.Spacer{Width: SpaceS}.Layout))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(widths[i], height))
				return s.action(gtx, action, hover, pulse)
			}))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

func (s Style) actionWidths(gtx layout.Context, actions []Action) (widths []int, height int) {
	height = gtx.Dp(22)
	total := gtx.Dp(SpaceS) * (len(actions) - 1)
	for _, action := range actions {
		label := s.OneLine(action.Label, BodySize, color.NRGBA{})
		label.Font.Weight = font.Medium
		size := MeasureLabel(gtx, label).Size
		width := max(size.X+gtx.Dp(22), gtx.Dp(64))
		widths = append(widths, width)
		height = max(height, size.Y+gtx.Dp(6))
		total += width
	}
	if room := gtx.Constraints.Max.X; room > 0 && total > room {
		each := (room - gtx.Dp(SpaceS)*(len(actions)-1)) / max(len(actions), 1)
		for i := range widths {
			widths[i] = max(each, gtx.Dp(52))
		}
	}
	return widths, height
}

func actionColors(action Action, hover, pulse float32) (fill, line color.NRGBA, lineHeight int, ink color.NRGBA) {
	colors := Colors()
	if action.Disabled {
		if action.Focused {
			line, lineHeight = Fade(colors.Focus, 0.5), 2
		}
		return color.NRGBA{}, line, lineHeight, colors.TextDisabled
	}
	lineHeight = 1
	ink = Mix(colors.Text, colors.TextStrong, hover)
	if action.Default {
		fill, line = colors.ButtonDefault, Fade(colors.Focus, 0.7)
		ink = colors.TextStrong
	}
	if action.Focused {
		fill, line, lineHeight = colors.ButtonFocused, colors.Focus, 2
		ink = colors.TextFocus
	}
	fill = Mix(fill, colors.ButtonHover, hover*0.6)
	fill = Mix(fill, colors.Segment, pulse*0.35)
	if line.A == 0 {
		line = Fade(colors.BorderStrong, hover)
	}
	return fill, line, lineHeight, ink
}

func (s Style) action(gtx layout.Context, action Action, hover, pulse float32) layout.Dimensions {
	size := gtx.Constraints.Max
	return action.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		if !action.Disabled {
			pointer.CursorPointer.Add(gtx.Ops)
			if action.Click.Pressed() {
				pulse = max(pulse, 0.5)
			}
		}
		fill, line, lineHeight, ink := actionColors(action, hover, pulse)
		if fill.A != 0 {
			paint.Fill(gtx.Ops, fill)
		}
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			label := s.OneLine(action.Label, BodySize, ink)
			label.Font.Weight = font.Medium
			return label.Layout(gtx)
		})
		if line.A != 0 {
			paint.FillShape(gtx.Ops, line, clip.Rect(image.Rect(0, size.Y-lineHeight, size.X, size.Y)).Op())
		}
		return layout.Dimensions{Size: size}
	})
}

// CloseButton is the cross at the end of a title row.
func CloseButton(gtx layout.Context, click *widget.Clickable, disabled, focused bool) layout.Dimensions {
	size := image.Pt(max(gtx.Dp(20), 16), max(gtx.Dp(18), 16))
	gtx.Constraints = layout.Exact(size)
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		colors := Colors()
		fill, ink, line := colors.Button, colors.TextMuted, color.NRGBA{}
		switch {
		case disabled:
			ink = colors.TextDisabled
		case click.Pressed():
			fill, ink, line = colors.DangerPressed, colors.OnDanger, colors.DangerLine
		case click.Hovered():
			fill, ink, line = colors.Danger, colors.OnDanger, colors.DangerLine
		case focused:
			line = colors.Focus
		}
		if !disabled {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		paint.Fill(gtx.Ops, fill)
		if line.A != 0 {
			height := max(gtx.Dp(1), 1)
			if focused {
				height = max(gtx.Dp(2), 1)
			}
			paint.FillShape(gtx.Ops, line, clip.Rect(image.Rect(0, size.Y-height, size.X, size.Y)).Op())
		}
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			side := max(gtx.Dp(9), 7)
			Cross(gtx, side, ink)
			return layout.Dimensions{Size: image.Pt(side, side)}
		})
		return layout.Dimensions{Size: size}
	})
}

// Cross draws the two strokes of a close button in a square of side pixels.
func Cross(gtx layout.Context, side int, ink color.NRGBA) {
	if side < 1 || ink.A == 0 {
		return
	}
	near := float32(side) * 0.24
	far := float32(side) - near
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(f32.Pt(near, near))
	path.LineTo(f32.Pt(far, far))
	path.MoveTo(f32.Pt(far, near))
	path.LineTo(f32.Pt(near, far))
	paint.FillShape(gtx.Ops, ink, clip.Stroke{Path: path.End(), Width: max(float32(gtx.Dp(unit.Dp(1))), 1)}.Op())
}
