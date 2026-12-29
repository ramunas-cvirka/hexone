// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

type boxLine uint8

const (
	boxNone boxLine = iota
	boxSingle
	boxDouble
)

type boxRuneSpec struct {
	left  boxLine
	right boxLine
	up    boxLine
	down  boxLine
}

func boxSpec(r rune) (boxRuneSpec, bool) {
	s := boxSingle
	d := boxDouble
	switch r {
	case '─':
		return boxRuneSpec{left: s, right: s}, true
	case '│':
		return boxRuneSpec{up: s, down: s}, true
	case '┌':
		return boxRuneSpec{right: s, down: s}, true
	case '┐':
		return boxRuneSpec{left: s, down: s}, true
	case '└':
		return boxRuneSpec{right: s, up: s}, true
	case '┘':
		return boxRuneSpec{left: s, up: s}, true
	case '├':
		return boxRuneSpec{right: s, up: s, down: s}, true
	case '┤':
		return boxRuneSpec{left: s, up: s, down: s}, true
	case '┬':
		return boxRuneSpec{left: s, right: s, down: s}, true
	case '┴':
		return boxRuneSpec{left: s, right: s, up: s}, true
	case '┼':
		return boxRuneSpec{left: s, right: s, up: s, down: s}, true
	case '═':
		return boxRuneSpec{left: d, right: d}, true
	case '║':
		return boxRuneSpec{up: d, down: d}, true
	case '╔':
		return boxRuneSpec{right: d, down: d}, true
	case '╗':
		return boxRuneSpec{left: d, down: d}, true
	case '╚':
		return boxRuneSpec{right: d, up: d}, true
	case '╝':
		return boxRuneSpec{left: d, up: d}, true
	case '╠':
		return boxRuneSpec{right: d, up: d, down: d}, true
	case '╣':
		return boxRuneSpec{left: d, up: d, down: d}, true
	case '╦':
		return boxRuneSpec{left: d, right: d, down: d}, true
	case '╩':
		return boxRuneSpec{left: d, right: d, up: d}, true
	case '╬':
		return boxRuneSpec{left: d, right: d, up: d, down: d}, true
	case '╟':
		return boxRuneSpec{right: s, up: d, down: d}, true
	case '╢':
		return boxRuneSpec{left: s, up: d, down: d}, true
	case '╞':
		return boxRuneSpec{right: d, up: s, down: s}, true
	case '╡':
		return boxRuneSpec{left: d, up: s, down: s}, true
	case '╤':
		return boxRuneSpec{left: d, right: d, down: s}, true
	case '╧':
		return boxRuneSpec{left: d, right: d, up: s}, true
	case '╪':
		return boxRuneSpec{left: d, right: d, up: s, down: s}, true
	case '╥':
		return boxRuneSpec{left: s, right: s, down: d}, true
	case '╨':
		return boxRuneSpec{left: s, right: s, up: d}, true
	case '╫':
		return boxRuneSpec{left: s, right: s, up: d, down: d}, true
	default:
		return boxRuneSpec{}, false
	}
}

// DrawBox draws a line-drawing character so that it joins its neighbours. It
// returns false for any other character.
func DrawBox(gtx layout.Context, pos image.Point, cellW, cellH int, r rune, fg color.NRGBA) bool {
	spec, ok := boxSpec(r)
	if !ok || cellW <= 0 || cellH <= 0 {
		return ok
	}
	cx := pos.X + cellW/2
	cy := pos.Y + cellH/2
	stroke := boxStrokePx(cellW, cellH)
	gap := boxDoubleGapPx(cellW, cellH, stroke)
	drawHorizontal(gtx, pos.X, cx, cy, stroke, gap, spec.left, fg)
	drawHorizontal(gtx, cx, pos.X+cellW, cy, stroke, gap, spec.right, fg)
	drawVertical(gtx, pos.Y, cy, cx, stroke, gap, spec.up, fg)
	drawVertical(gtx, cy, pos.Y+cellH, cx, stroke, gap, spec.down, fg)
	return true
}

func boxStrokePx(cellW, cellH int) int {
	stroke := min(cellW, cellH) / 10
	if stroke < 1 {
		stroke = 1
	}
	if stroke > 2 {
		stroke = 2
	}
	return stroke
}

func boxDoubleGapPx(cellW, cellH, stroke int) int {
	gap := min(cellW, cellH) / 4
	if gap < stroke+2 {
		gap = stroke + 2
	}
	if gap%2 == 0 {
		gap++
	}
	return gap
}

func drawHorizontal(gtx layout.Context, x0, x1, cy, stroke, gap int, style boxLine, fg color.NRGBA) {
	if style == boxNone || x1 <= x0 {
		return
	}
	if style == boxDouble {
		drawRect(gtx, image.Rect(x0, cy-gap/2-stroke/2, x1, cy-gap/2-stroke/2+stroke), fg)
		drawRect(gtx, image.Rect(x0, cy+gap/2-stroke/2, x1, cy+gap/2-stroke/2+stroke), fg)
		return
	}
	drawRect(gtx, image.Rect(x0, cy-stroke/2, x1, cy-stroke/2+stroke), fg)
}

func drawVertical(gtx layout.Context, y0, y1, cx, stroke, gap int, style boxLine, fg color.NRGBA) {
	if style == boxNone || y1 <= y0 {
		return
	}
	if style == boxDouble {
		drawRect(gtx, image.Rect(cx-gap/2-stroke/2, y0, cx-gap/2-stroke/2+stroke, y1), fg)
		drawRect(gtx, image.Rect(cx+gap/2-stroke/2, y0, cx+gap/2-stroke/2+stroke, y1), fg)
		return
	}
	drawRect(gtx, image.Rect(cx-stroke/2, y0, cx-stroke/2+stroke, y1), fg)
}

func drawRect(gtx layout.Context, rect image.Rectangle, fg color.NRGBA) {
	if rect.Empty() {
		return
	}
	paint.FillShape(gtx.Ops, fg, clip.Rect(rect).Op())
}
