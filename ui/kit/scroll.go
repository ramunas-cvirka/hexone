// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

const (
	// GlideTick is the time between two frames while a view glides.
	GlideTick = 16 * time.Millisecond

	// ThumbMin is the shortest thumb, long enough to take with the mouse.
	ThumbMin = 22

	glideTime    = 28 * time.Millisecond  // covers about two thirds of the way
	glidePause   = 120 * time.Millisecond // without a frame for longer: jump
	glideArrival = 0.02
)

// Glide is the scroll position that is on the screen. It follows the position
// that was asked for a little behind, which makes scrolling smooth. The unit
// is the caller's: lines or pixels.
type Glide struct {
	Pos   float64
	Ready bool // false until there is a position to follow from
	at    time.Time
}

// JumpTo shows target at once.
func (g *Glide) JumpTo(target float64) {
	*g = Glide{Pos: target, Ready: true}
}

// Limit keeps the position between 0 and end, after the content became shorter.
func (g *Glide) Limit(end float64) {
	g.Pos = min(max(g.Pos, 0), max(end, 0))
}

// Shown returns the position to draw. That is target until the first frame.
func (g *Glide) Shown(target, end float64) float64 {
	if g.Ready {
		target = g.Pos
	}
	return min(max(target, 0), max(end, 0))
}

// Follow moves towards target for the time since the last frame and reports
// whether it still has some way to go. It jumps when target is further away
// than reach, so a reach of 0 turns the movement off.
func (g *Glide) Follow(target float64, now time.Time, reach float64) (moving bool) {
	passed := GlideTick // the first frame after a jump
	if !g.at.IsZero() {
		passed = max(now.Sub(g.at), 0)
	}
	if passed == 0 {
		passed = GlideTick
	}
	away := math.Abs(target - g.Pos)
	jump := !g.Ready || away > reach || passed > glidePause
	g.Ready, g.at = true, now
	if !jump {
		g.Pos += (target - g.Pos) * (1 - math.Exp(-float64(passed)/float64(glideTime)))
		away = math.Abs(target - g.Pos)
	}
	if jump || away < glideArrival {
		g.Pos = target
		return false
	}
	return true
}

// Wheel collects the small turns of a wheel or trackpad into whole steps.
type Wheel struct {
	rest float32
}

// Steps adds a turn and returns the whole steps it completes.
func (w *Wheel) Steps(turn float32) int {
	if turn*w.rest < 0 {
		w.rest = 0
	}
	w.rest += turn
	steps := int(w.rest)
	w.rest -= float32(steps)
	return steps
}

// Rows returns the rows to draw when pos, in rows, is at the top of a view:
// the first one, how far above the view it starts, and how many there are.
func Rows(pos float64, rowHeight, visible int, total int64) (top int64, offset, count int) {
	if total <= 0 {
		return 0, 0, 0
	}
	visible = max(visible, 1)
	end := max(total-int64(visible), 0)
	pos = min(max(pos, 0), float64(end))
	top = int64(pos)
	offset = -int(math.Round((pos - float64(top)) * float64(rowHeight)))
	if offset < 0 && offset <= -rowHeight {
		top, offset = top+1, 0
	}
	rows := int64(visible)
	if offset < 0 {
		rows++
	}
	return top, offset, int(min(rows, total-top))
}

func alongAxis(axis layout.Axis, r image.Rectangle) (from, to int) {
	return axis.Convert(r.Min).X, axis.Convert(r.Max).X
}

// Thumb returns the thumb of a scrollbar when pos of total is at the start of
// a view that shows visible.
func Thumb(track image.Rectangle, axis layout.Axis, visible, total int64, pos float64) image.Rectangle {
	return ThumbOfLeast(ThumbMin, track, axis, visible, total, pos)
}

// ThumbOfLeast is Thumb with a shortest length of the caller's own.
func ThumbOfLeast(least int, track image.Rectangle, axis layout.Axis, visible, total int64, pos float64) image.Rectangle {
	from, to := alongAxis(axis, track)
	if track.Empty() || visible <= 0 || total <= 0 {
		return image.Rectangle{}
	}
	visible = min(visible, total)
	room := to - from
	length := min(max(int(float64(room)*float64(visible)/float64(total)), least), room)
	if end := float64(total - visible); end > 0 {
		from += int(math.Round(min(max(pos, 0), end) / end * float64(room-length)))
	}
	across := axis.Convert(track.Size()).Y
	pad := max(across/4, 1)
	if pad*2 >= across {
		pad = 0
	}
	low, high := axis.Convert(track.Min).Y+pad, axis.Convert(track.Max).Y-pad
	return image.Rectangle{Min: axis.Convert(image.Pt(from, low)), Max: axis.Convert(image.Pt(from+length, high))}
}

// ThumbGrab returns how far from its start the pointer takes the thumb. A
// press on the track beside it takes the middle.
func ThumbGrab(thumb image.Rectangle, axis layout.Axis, at image.Point) int {
	from, to := alongAxis(axis, thumb)
	if at.In(thumb) {
		return axis.Convert(at).X - from
	}
	return (to - from) / 2
}

// ThumbDrag returns where a dragged thumb is, from 0 at the start of its track
// to 1 at the end. It reports false when there is nothing to scroll.
func ThumbDrag(track, thumb image.Rectangle, axis layout.Axis, at image.Point, grab int) (float64, bool) {
	from, to := alongAxis(axis, track)
	thumbFrom, thumbTo := alongAxis(axis, thumb)
	travel := (to - from) - (thumbTo - thumbFrom)
	if thumb.Empty() || travel <= 0 {
		return 0, false
	}
	moved := axis.Convert(at).X - from - grab
	return float64(min(max(moved, 0), travel)) / float64(travel), true
}

// FillPill paints r with round ends, as scrollbars have.
func FillPill(gtx layout.Context, r image.Rectangle, fill color.NRGBA) {
	if fill.A == 0 || r.Empty() {
		return
	}
	radius := max(min(r.Dx(), r.Dy())/2, 1)
	paint.FillShape(gtx.Ops, fill, clip.UniformRRect(r, radius).Op(gtx.Ops))
}
