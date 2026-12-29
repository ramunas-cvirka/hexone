// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import "testing"

func TestStripKeepsItsPlaceWhenATabCloses(t *testing.T) {
	s := Strip{}
	s.Show(4)
	if s.Scroll != 4 {
		t.Fatalf("shows from %d, want 4", s.Scroll)
	}
	s.Closed(1, 5)
	if s.Scroll != 3 {
		t.Errorf("after closing a tab before it, shows from %d, want 3", s.Scroll)
	}
	s.Closed(4, 4)
	if s.Scroll != 3 {
		t.Errorf("after closing a tab behind it, shows from %d, want 3", s.Scroll)
	}
	s.Closed(3, 2)
	if s.Scroll != 1 {
		t.Errorf("with two tabs left it shows from %d, want 1", s.Scroll)
	}
	s.Closed(0, 0)
	if s.Scroll != 0 {
		t.Errorf("without tabs it shows from %d", s.Scroll)
	}
}

func TestWrapIndex(t *testing.T) {
	for _, c := range []struct{ current, count, step, want int }{
		{0, 3, 1, 1}, {2, 3, 1, 0}, {0, 3, -1, 2}, {1, 3, -5, 2},
		{-1, 3, 1, 0}, {-1, 3, -1, 2}, {7, 3, 1, 0}, {0, 0, 1, 0},
	} {
		if got := WrapIndex(c.current, c.count, c.step); got != c.want {
			t.Errorf("%d of %d, step %d: %d, want %d", c.current, c.count, c.step, got, c.want)
		}
	}
}
