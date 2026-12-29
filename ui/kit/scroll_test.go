// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
)

func TestGlideArrivesAndThenRests(t *testing.T) {
	var g Glide
	now := time.Unix(100, 0)
	if g.Follow(3, now, 10) || g.Pos != 3 {
		t.Fatalf("the first position is %v, want 3 at once", g.Pos)
	}
	last := g.Pos
	if !g.Follow(8, now.Add(GlideTick), 10) || g.Pos <= last || g.Pos >= 8 {
		t.Fatalf("one frame after a scroll to 8 the position is %v", g.Pos)
	}
	for frame := 2; ; frame++ {
		if frame > 60 {
			t.Fatalf("still moving after a second, at %v", g.Pos)
		}
		last = g.Pos
		moving := g.Follow(8, now.Add(time.Duration(frame)*GlideTick), 10)
		if g.Pos < last {
			t.Fatalf("went back from %v to %v", last, g.Pos)
		}
		if !moving {
			break
		}
	}
	if g.Pos != 8 {
		t.Fatalf("rests at %v, want 8", g.Pos)
	}
}

func TestGlideJumps(t *testing.T) {
	now := time.Unix(100, 0)
	for name, c := range map[string]struct {
		target, reach float64
		after         time.Duration
	}{
		"further than its reach":          {target: 50, reach: 10, after: GlideTick},
		"when it is off":                  {target: 2, reach: 0, after: GlideTick},
		"after a pause without any frame": {target: 2, reach: 10, after: time.Second},
	} {
		var g Glide
		g.Follow(0, now, 10)
		if g.Follow(c.target, now.Add(c.after), c.reach) || g.Pos != c.target {
			t.Errorf("%s: at %v, want %v at once", name, g.Pos, c.target)
		}
	}
}

func TestGlideStartsWithTheFirstFrameAfterAJump(t *testing.T) {
	var g Glide
	g.JumpTo(4)
	if !g.Follow(6, time.Unix(100, 0), 10) || g.Pos <= 4 || g.Pos >= 6 {
		t.Fatalf("at %v, want between 4 and 6", g.Pos)
	}
}

func TestGlideShowsOnlyWhatExists(t *testing.T) {
	var g Glide
	if got := g.Shown(7, 5); got != 5 {
		t.Errorf("before the first frame it shows %v, want the end, 5", got)
	}
	g.JumpTo(-2)
	if got := g.Shown(7, 5); got != 0 {
		t.Errorf("shows %v, want 0", got)
	}
	g.JumpTo(9)
	g.Limit(5)
	if g.Pos != 5 {
		t.Errorf("limited to %v, want 5", g.Pos)
	}
}

func TestWheelAddsUpSmallTurns(t *testing.T) {
	var w Wheel
	total := 0
	for range 10 {
		total += w.Steps(0.25)
	}
	if total != 2 {
		t.Errorf("ten quarters scroll %d lines, want 2", total)
	}
	if got := w.Steps(-0.6); got != 0 {
		t.Errorf("turning back starts with %d, want 0", got)
	}
	if got := w.Steps(-0.6); got != -1 {
		t.Errorf("turning back scrolls %d, want -1: the rest of the other direction must be gone", got)
	}
}

func TestRowsCoverTheView(t *testing.T) {
	for _, c := range []struct {
		name          string
		pos           float64
		visible       int
		total         int64
		top           int64
		offset, count int
	}{
		{"at a whole line", 3, 10, 100, 3, 0, 10},
		{"between two lines", 3.5, 10, 100, 3, -10, 11},
		{"at the end", 90, 10, 100, 90, 0, 10},
		{"past the end", 99, 10, 100, 90, 0, 10},
		{"before the start", -4, 10, 100, 0, 0, 10},
		{"less than a view", 0, 10, 4, 0, 0, 4},
		{"almost the next line", 3.99, 10, 100, 4, 0, 10},
		{"nothing", 0, 10, 0, 0, 0, 0},
	} {
		top, offset, count := Rows(c.pos, 20, c.visible, c.total)
		if top != c.top || offset != c.offset || count != c.count {
			t.Errorf("%s: %d %d %d, want %d %d %d", c.name, top, offset, count, c.top, c.offset, c.count)
		}
	}
}

func TestDraggingTheThumbReachesBothEnds(t *testing.T) {
	for _, axis := range []layout.Axis{layout.Vertical, layout.Horizontal} {
		track := image.Rect(5, 5, 15, 205)
		at := func(major int) image.Point { return image.Pt(10, major) }
		if axis == layout.Horizontal {
			track = image.Rect(5, 5, 205, 15)
			at = func(major int) image.Point { return image.Pt(major, 10) }
		}
		thumb := Thumb(track, axis, 25, 100, 0)
		if thumb.Empty() || !thumb.In(track) {
			t.Fatalf("%v: the thumb %v is not in its track %v", axis, thumb, track)
		}
		if across := axis.Convert(thumb.Size()).Y; across >= 10 {
			t.Errorf("%v: the thumb is %d wide, as wide as its track", axis, across)
		}
		if long := Thumb(track, axis, 1, 100000, 0); axis.Convert(long.Size()).X != ThumbMin {
			t.Errorf("%v: in a long text the thumb is %v, want a length of %d", axis, long, ThumbMin)
		}
		grab := ThumbGrab(thumb, axis, at(10))
		for major, want := range map[int]float64{10: 0, -500: 0, 900: 1} {
			got, ok := ThumbDrag(track, thumb, axis, at(major), grab)
			if !ok || got != want {
				t.Errorf("%v: dragged to %d it is at %v %v, want %v", axis, major, got, ok, want)
			}
		}
		end := Thumb(track, axis, 25, 100, 75)
		if got, _ := ThumbDrag(track, end, axis, at(180), ThumbGrab(end, axis, at(180))); got != 1 {
			t.Errorf("%v: taking the thumb at the end moves it to %v", axis, got)
		}
		if got := ThumbGrab(end, axis, at(8)); got != max(end.Dx(), end.Dy())/2 {
			t.Errorf("%v: a click on the track takes the thumb at %d, want its middle", axis, got)
		}
	}
	full := image.Rect(0, 0, 10, 50)
	if _, ok := ThumbDrag(full, Thumb(full, layout.Vertical, 9, 9, 0), layout.Vertical, image.Pt(5, 40), 0); ok {
		t.Error("a thumb as long as its track can be dragged")
	}
}
