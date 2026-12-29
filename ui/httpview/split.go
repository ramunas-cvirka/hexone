// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package httpview

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

type splitHandle struct {
	tag         struct{}
	dragging    bool
	hovering    bool
	pointerID   pointer.ID
	start       float32
	startRatio  float32
	startPixels int
}

func (h *splitHandle) update(gtx layout.Context, axis layout.Axis, ratio *float32, extent, minRatio, maxRatio float32) bool {
	if h == nil || ratio == nil || extent <= 0 {
		return false
	}
	changed := false
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &h.tag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Leave,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		position := pe.Position.X
		if axis == layout.Vertical {
			position = pe.Position.Y
		}
		switch pe.Kind {
		case pointer.Enter:
			h.hovering = true
		case pointer.Leave:
			h.hovering = false
		case pointer.Press:
			if pe.Buttons.Contain(pointer.ButtonPrimary) {
				h.dragging = true
				h.pointerID = pe.PointerID
				h.start = position
				h.startRatio = *ratio
				gtx.Execute(pointer.GrabCmd{Tag: &h.tag, ID: pe.PointerID})
			}
		case pointer.Drag:
			if h.dragging && h.pointerID == pe.PointerID {
				next := h.startRatio + (position-h.start)/extent
				next = max(minRatio, min(maxRatio, next))
				if next != *ratio {
					*ratio = next
					changed = true
				}
			}
		case pointer.Release, pointer.Cancel:
			if h.dragging && h.pointerID == pe.PointerID {
				h.dragging = false
			}
		}
	}
	if changed {
		gtx.Execute(op.InvalidateCmd{})
	}
	return changed
}

func (h *splitHandle) updatePixels(gtx layout.Context, axis layout.Axis, value *int, minValue, maxValue int) bool {
	if h == nil || value == nil || maxValue < minValue {
		return false
	}
	changed := false
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &h.tag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		position := pe.Position.X
		if axis == layout.Vertical {
			position = pe.Position.Y
		}
		switch pe.Kind {
		case pointer.Press:
			if pe.Buttons.Contain(pointer.ButtonPrimary) {
				h.dragging = true
				h.pointerID = pe.PointerID
				h.start = position
				h.startPixels = *value
				gtx.Execute(pointer.GrabCmd{Tag: &h.tag, ID: pe.PointerID})
			}
		case pointer.Drag:
			if h.dragging && h.pointerID == pe.PointerID {
				next := h.startPixels + int(position-h.start)
				next = max(minValue, min(maxValue, next))
				if next != *value {
					*value = next
					changed = true
				}
			}
		case pointer.Release, pointer.Cancel:
			if h.dragging && h.pointerID == pe.PointerID {
				h.dragging = false
			}
		}
	}
	if changed {
		gtx.Execute(op.InvalidateCmd{})
	}
	return changed
}

func layoutSplitOverlay(gtx layout.Context, handle *splitHandle, axis layout.Axis, hit image.Rectangle, ratio *float32, extent, minRatio, maxRatio float32) {
	if handle == nil || hit.Empty() {
		return
	}
	handle.update(gtx, axis, ratio, extent, minRatio, maxRatio)
	if handle.dragging {
		if axis == layout.Horizontal {
			pointer.CursorColResize.Add(gtx.Ops)
		} else {
			pointer.CursorRowResize.Add(gtx.Ops)
		}
	}
	stack := clip.Rect(hit).Push(gtx.Ops)
	event.Op(gtx.Ops, &handle.tag)
	if axis == layout.Horizontal {
		pointer.CursorColResize.Add(gtx.Ops)
	} else {
		pointer.CursorRowResize.Add(gtx.Ops)
	}
	stack.Pop()
}

func layoutSplitPixelsOverlay(gtx layout.Context, handle *splitHandle, axis layout.Axis, hit image.Rectangle, value *int, minValue, maxValue int) {
	if handle == nil || hit.Empty() {
		return
	}
	handle.updatePixels(gtx, axis, value, minValue, maxValue)
	if handle.dragging {
		if axis == layout.Horizontal {
			pointer.CursorColResize.Add(gtx.Ops)
		} else {
			pointer.CursorRowResize.Add(gtx.Ops)
		}
	}
	stack := clip.Rect(hit).Push(gtx.Ops)
	event.Op(gtx.Ops, &handle.tag)
	if axis == layout.Horizontal {
		pointer.CursorColResize.Add(gtx.Ops)
	} else {
		pointer.CursorRowResize.Add(gtx.Ops)
	}
	stack.Pop()
}
