// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

const (
	DialogInset  unit.Dp = 10 // between the frame and the content
	DialogMargin unit.Dp = 8  // between the frame and its area

	runningDialogRedraw = 33 * time.Millisecond
)

// Dialog is the frame that every dialog shares: a dimmed window, and a box in
// the middle of Area.
type Dialog struct {
	Area     image.Rectangle // what to centre in; empty means the whole window
	Width    unit.Dp
	MinWidth unit.Dp // kept even when Area is narrower, but not the window
	Height   int     // pixels; 0 follows the content
	Running  bool    // work is in progress, so keep drawing
}

type dialogPlace struct {
	rect image.Rectangle
	dims layout.Dimensions
	call op.CallOp
}

func (d Dialog) place(gtx layout.Context, body layout.Widget) dialogPlace {
	area := d.Area
	if area.Empty() {
		area = image.Rectangle{Max: gtx.Constraints.Max}
	}
	width := min(gtx.Dp(d.Width), area.Dx()-2*gtx.Dp(DialogMargin))
	width = max(min(max(width, gtx.Dp(d.MinWidth)), gtx.Constraints.Max.X), 1)

	m := op.Record(gtx.Ops)
	inner := gtx
	inner.Constraints.Min.Y = 0
	if d.Height > 0 {
		inner.Constraints.Min.Y, inner.Constraints.Max.Y = d.Height, d.Height
	}
	colors := Colors()
	dims := FixedWidth(inner, width, func(gtx layout.Context) layout.Dimensions {
		return FillRounded(gtx, gtx.Dp(CornerDialog), colors.Dialog, colors.Border, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(DialogInset).Layout(gtx, body)
		})
	})
	call := m.Stop()
	at := area.Min.Add(area.Size().Sub(dims.Size).Div(2))
	at = image.Pt(max(at.X, 0), max(at.Y, 0))
	return dialogPlace{rect: image.Rectangle{Min: at, Max: at.Add(dims.Size)}, dims: dims, call: call}
}

// Layout draws the dialog over the whole window. The backdrop takes every
// click beside the dialog, so that none reaches what is behind it.
func (d Dialog) Layout(gtx layout.Context, backdrop *widget.Clickable, body layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	return backdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, Colors().Scrim)
		pointer.CursorDefault.Add(gtx.Ops)
		place := d.place(gtx, body)
		offset := op.Offset(place.rect.Min).Push(gtx.Ops)
		place.call.Add(gtx.Ops)
		offset.Pop()
		if d.Running {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(runningDialogRedraw)})
		}
		return layout.Dimensions{Size: size, Baseline: place.dims.Baseline}
	})
}

// Column stacks a dialog's title row, content and buttons, with a line below
// the title and one above the buttons. closeClick may be nil for a dialog that
// has to be answered, and actions for one without buttons.
func (s Style) Column(gtx layout.Context, title string, closeClick *widget.Clickable, actions layout.Widget, content ...layout.FlexChild) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(content)+8)
	children = append(children, s.header(title, closeClick)...)
	children = append(children, content...)
	if actions != nil {
		children = append(children, footer(actions)...)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (s Style) header(title string, closeClick *widget.Clickable) []layout.FlexChild {
	return []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.titleRow(gtx, title, closeClick)
		}),
		Gap(SpaceM),
		layout.Rigid(Divider),
		Gap(SpaceL),
	}
}

// titleRow is the title of a dialog with its close button.
func (s Style) titleRow(gtx layout.Context, title string, closeClick *widget.Clickable) layout.Dimensions {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, s.Title(title).Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if closeClick == nil {
				return layout.Dimensions{}
			}
			return CloseButton(gtx, closeClick, false, false)
		}),
	)
}

// footer is the line above the buttons of a dialog, and the buttons at its end.
func footer(actions layout.Widget) []layout.FlexChild {
	return []layout.FlexChild{
		Gap(SpaceL),
		layout.Rigid(Divider),
		Gap(SpaceL),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return actions(gtx)
			})
		}),
	}
}

// When is a row that takes no space, gap included, unless it is shown.
func When(show bool, gap unit.Dp, row layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if !show {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: gap}.Layout(gtx, row)
	})
}
