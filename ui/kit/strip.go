// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"gioui.org/unit"
	"gioui.org/widget"
)

// StripConnector is the height of the edge that joins the active tab of a
// strip to what is below it.
const StripConnector unit.Dp = 5

// StripTab is one tab that can be closed.
type StripTab struct {
	Title   string
	Active  bool
	Focused bool // by the keyboard
}

// StripPress is what was clicked in a strip. An index is -1 for no tab.
type StripPress struct {
	Select int
	Close  int
	Add    bool
}

// Strip is the state of a strip of tabs that can be closed.
type Strip struct {
	Scroll          int // the first tab in view when they do not all fit
	Tabs            []widget.Clickable
	Closes          []widget.Clickable
	Prev, Next, Add widget.Clickable

	// Where the active tab was drawn, in pixels from the left.
	ActiveFrom, ActiveTo int
	ActiveVisible        bool
}

// Show scrolls to a tab.
func (s *Strip) Show(tab int) {
	s.Scroll = max(tab, 0)
}

// Closed keeps the view in place after a tab was closed and count are left.
func (s *Strip) Closed(tab, count int) {
	if tab >= 0 && s.Scroll > tab {
		s.Scroll--
	}
	s.Scroll = max(min(s.Scroll, count-1), 0)
}

// WrapIndex moves by step through count items and goes round at the ends. From
// outside the items it starts at the end that step points away from.
func WrapIndex(current, count, step int) int {
	switch {
	case count <= 0:
		return 0
	case current >= 0 && current < count:
		return ((current+step)%count + count) % count
	case step < 0:
		return count - 1
	}
	return 0
}
