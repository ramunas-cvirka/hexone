// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func TestPopupSlidesInOnce(t *testing.T) {
	opened := time.Unix(100, 0)
	if shown, drop, moving := Opening(opened, time.Time{}); shown != 1 || drop != 0 || moving {
		t.Errorf("a popup without an opening time is at %v %d %v, want it in place", shown, drop, moving)
	}
	half, drop, moving := Opening(opened.Add(PulseDuration/2), opened)
	if half <= 0 || half >= 1 || drop <= 0 || !moving {
		t.Errorf("halfway it is at %v %d %v, want it partly shown and moving", half, drop, moving)
	}
	if shown, drop, moving := Opening(opened.Add(time.Second), opened); shown != 1 || drop != 0 || moving {
		t.Errorf("a second later it is at %v %d %v, want it in place", shown, drop, moving)
	}
}

func TestThemeSpFollowsTheTextSize(t *testing.T) {
	th := material.NewTheme()
	th.TextSize = DefaultTextSize
	if got := ThemeSp(th, 11); got != 11 {
		t.Errorf("at the default size 11 becomes %v", got)
	}
	th.TextSize = 2 * DefaultTextSize
	if got := ThemeSp(th, 11); got != 22 {
		t.Errorf("at twice the size 11 becomes %v, want 22", got)
	}
	if got := ThemeSp(nil, 11); got != 11 {
		t.Errorf("without a theme 11 becomes %v", got)
	}
}

func TestHostWithoutAMenuStillShowsTheField(t *testing.T) {
	drawn := false
	Host{}.LayoutEditor(layout.Context{}, "id", new(widget.Editor), true, func(layout.Context) layout.Dimensions {
		drawn = true
		return layout.Dimensions{}
	})
	if !drawn {
		t.Error("the field is missing")
	}
}
