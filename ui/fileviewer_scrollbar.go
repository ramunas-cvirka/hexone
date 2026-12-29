// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"hexone/ui/kit"
	"image"

	"gioui.org/layout"
	"gioui.org/unit"
)

const (
	fileViewerScrollbarWidthDp = 10
	fileViewerScrollbarMinPx   = 6
)

func viewerScrollbarThickness(gtx layout.Context, minor int) int {
	if minor < fileViewerScrollbarMinPx {
		return 0
	}
	w := gtx.Dp(unit.Dp(fileViewerScrollbarWidthDp))
	if w < fileViewerScrollbarMinPx {
		w = fileViewerScrollbarMinPx
	}
	if w >= minor {
		w = minor - 1
	}
	if w < 1 {
		return 0
	}
	return w
}

// glideReach is how far a view scrolls smoothly: most of its own size. It is
// nothing when smooth scrolling is off or the pointer moves the content.
func glideReach(smooth bool, least float64, view int) float64 {
	if !smooth {
		return 0
	}
	return max(least, 0.75*float64(view))
}

func paintViewerScrollbar(gtx layout.Context, theme fileViewerTheme, track, thumb image.Rectangle, hoverTrack, hoverThumb, dragging bool) {
	if track.Dx() <= 0 || track.Dy() <= 0 {
		return
	}
	trackColor := theme.ScrollTrack
	thumbColor := theme.ScrollThumb
	if hoverTrack || hoverThumb || dragging {
		trackColor = theme.ScrollTrackHover
		thumbColor = theme.ScrollThumbHover
	}
	if dragging {
		thumbColor = theme.ScrollThumbDrag
	}
	kit.FillPill(gtx, track, trackColor)
	kit.FillPill(gtx, thumb, thumbColor)
}
