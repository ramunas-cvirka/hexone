// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package httpview

import (
	"image"
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"hexone/ui/kit"
)

func (st *View) layoutResponseHeader(th *material.Theme, gtx layout.Context, lineOffset *int) layout.Dimensions {
	right := "not sent"
	rightColor := kit.Tool().Hint
	if st.sending {
		right = "sending…"
		rightColor = kit.Tool().Accent
	} else if st.response.Err != nil {
		right = "ERROR"
		rightColor = kit.Tool().Error
	} else if st.response.StatusCode > 0 {
		right = st.response.Status + " │ " + formatDuration(st.response.Duration) + " │ " + formatBytes(st.response.Size)
		if st.response.StatusCode >= 400 {
			rightColor = kit.Tool().Error
		} else {
			rightColor = kit.Tool().Success
		}
	}
	rule := kit.Tool().Rule
	if st.requestSplit.dragging || st.requestSplit.hovering {
		rule = kit.Tool().Accent
	}
	leftWidth := 0
	rightWidth := 0
	horizontalInset := gtx.Dp(unit.Dp(7))
	dimensions, lineY := layoutWireLinePanel(gtx, kit.Tool().Surface, rule, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dimensions := layoutWireLabelTight(th, gtx, st.host.Face, "[ RESPONSE ]", kit.Tool().Accent, kit.Tool().Surface)
					leftWidth += dimensions.Size.X
					return dimensions
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dimensions := layoutWireGap(gtx, unit.Dp(6))
					leftWidth += dimensions.Size.X
					return dimensions
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dimensions := st.layoutResponseTabsInline(th, gtx)
					leftWidth += dimensions.Size.X
					return dimensions
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 1)}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dimensions := layoutWireLabelTight(th, gtx, st.host.Face, "[ "+right+" ]", rightColor, kit.Tool().Surface)
					rightWidth = dimensions.Size.X
					return dimensions
				}),
			)
		})
	})
	if lineOffset != nil {
		*lineOffset = lineY
	}
	if st != nil {
		padding := max(2, gtx.Dp(unit.Dp(3)))
		st.requestSplitMinX = min(dimensions.Size.X, horizontalInset+leftWidth+padding)
		st.requestSplitMaxX = max(st.requestSplitMinX, dimensions.Size.X-horizontalInset-rightWidth-padding)
	}
	return dimensions
}

func (st *View) layoutResponseTabsInline(th *material.Theme, gtx layout.Context) layout.Dimensions {
	labels := []string{"Pretty", "Raw", "Headers (" + strconv.Itoa(len(st.response.Headers)) + ")"}
	modes := []string{responsePretty, responseRaw, responseHeaders}
	height := inlineTabHeight(th, gtx)
	return kit.FixedHeight(gtx, height, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(labels)*2)
		for index := range labels {
			index := index
			if index > 0 {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
					return layoutCommandSeparator(gtx)
				}))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return st.layoutAuthChoiceFocused(th, gtx, &st.responseClicks[index], labels[index], modes[index] == st.responseMode, st.keyboardTargetFocused(gtx, keyResponseTab, index))
			}))
		}
		return layoutConnectedRow(gtx, kit.Tool().Surface, kit.Tool().Rule, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func (st *View) layoutResponseEditor(th *material.Theme, gtx layout.Context) layout.Dimensions {
	hint := "Send a request to inspect the response."
	return layoutMultilineEditor(th, gtx, st, "http-response", &st.responseEd, &st.responseScrollbar, hint, true)
}
