// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

// Package httpview is the HTTP client: collections of requests, an editor for
// them, and the answers.
package httpview

import (
	"image"
	"strconv"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"hexone/ui/kit"
)

// Layout draws the HTTP client.
func (st *View) Layout(th *material.Theme, gtx layout.Context, host kit.Host) layout.Dimensions {
	st.host = host
	st.pollResult()
	st.handleURLSubmit(gtx)
	st.handleTreeRename(gtx)
	st.handleEnvironmentEditor(gtx)
	st.handleClientClicks(gtx)
	st.updateDirty()
	updateHoverAnimation(gtx, st)

	return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7), Top: unit.Dp(5), Bottom: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layoutOuterSurface(gtx, kit.Tool().Surface, kit.Tool().Rule, func(gtx layout.Context) layout.Dimensions {
			totalWidth := gtx.Constraints.Max.X
			collectionWidth := collectionSplitWidth(gtx, totalWidth, st.collectionWidth)
			st.collectionWidth = collectionWidth
			return layout.Stack{}.Layout(gtx,
				layout.Expanded(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = collectionWidth
							gtx.Constraints.Max.X = collectionWidth
							return st.layoutCollections(th, gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return st.layoutWorkbenchDivider(gtx)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if st.envEditorOpen {
								return st.layoutEnvironmentEditor(th, gtx)
							}
							return st.layoutWorkbench(th, gtx)
						}),
					)
				}),
				layout.Expanded(func(gtx layout.Context) layout.Dimensions {
					halfHit := max(3, gtx.Dp(unit.Dp(4)))
					hit := image.Rect(collectionWidth-halfHit, 0, collectionWidth+halfHit+1, gtx.Constraints.Max.Y)
					minWidth, maxWidth := collectionSplitLimits(gtx, totalWidth)
					layoutSplitPixelsOverlay(gtx, &st.collectionSplit, layout.Horizontal, hit, &st.collectionWidth, minWidth, maxWidth)
					return layout.Dimensions{Size: gtx.Constraints.Max}
				}),
				layout.Expanded(func(gtx layout.Context) layout.Dimensions {
					registerMenuDismissGlobal(gtx, st)
					return layout.Dimensions{Size: gtx.Constraints.Max}
				}),
			)
		})
	})
}

func updateHoverAnimation(gtx layout.Context, st *View) {
	if st == nil {
		return
	}
	hoverID := ""
	candidates := []struct {
		id    string
		click *widget.Clickable
	}{
		{"environment", &st.envClick}, {"environment-add", &st.addEnvironmentClick}, {"collection-add", &st.addCollectionClick},
		{"request-add", &st.addRequestClick},
		{"method", &st.methodClick}, {"send", &st.sendClick}, {"save", &st.saveClick},
		{"detail-add", &st.detailAddClick},
		{"env-editor-cancel", &st.envEditorCancelClick}, {"env-editor-save", &st.envEditorSaveClick},
	}
	for index := range st.detailClicks {
		candidates = append(candidates, struct {
			id    string
			click *widget.Clickable
		}{"detail-" + strconv.Itoa(index), &st.detailClicks[index]})
	}
	for index := range st.responseClicks {
		candidates = append(candidates, struct {
			id    string
			click *widget.Clickable
		}{"response-" + strconv.Itoa(index), &st.responseClicks[index]})
	}
	for _, candidate := range candidates {
		if candidate.click.Hovered() {
			hoverID = candidate.id
			break
		}
	}
	if hoverID != st.hoverID {
		st.hoverID = hoverID
		st.hoverAnim.SetHover(hoverID, gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
	}
}

func hoverFill(gtx layout.Context, st *View, id string) float32 {
	fill, animating := st.hoverAnim.Hover(gtx.Now, id)
	if animating {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(16 * time.Millisecond)})
	}
	return fill
}

func (st *View) layoutWorkbenchDivider(gtx layout.Context) layout.Dimensions {
	w := max(1, gtx.Dp(unit.Dp(1)))
	h := gtx.Constraints.Max.Y
	lineX := (w - 1) / 2
	startY := wireLineY(gtx, st.host.LayoutStripHeight(gtx))
	if startY < h {
		paint.FillShape(gtx.Ops, kit.Tool().Rule, clip.Rect(image.Rect(0, startY, w, startY+1)).Op())
	}
	verticalStart := startY + 1
	if h > verticalStart {
		paint.FillShape(gtx.Ops, kit.Tool().Rule, clip.Rect(image.Rect(lineX, verticalStart, lineX+1, h)).Op())
	}
	return layout.Dimensions{Size: image.Pt(w, h)}
}

func (st *View) handleURLSubmit(gtx layout.Context) {
	if st == nil {
		return
	}
	for {
		ev, ok := st.urlEd.Update(gtx)
		if !ok {
			return
		}
		if submit, ok := ev.(widget.SubmitEvent); ok {
			st.urlEd.SetText(submit.Text)
			st.startRequest()
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func collectionSplitLimits(gtx layout.Context, total int) (int, int) {
	minWidth := gtx.Dp(unit.Dp(160))
	maxWidth := min(int(float32(total)*0.55), total-gtx.Dp(unit.Dp(360)))
	if maxWidth < minWidth {
		maxWidth = max(1, total/2)
		minWidth = min(minWidth, maxWidth)
	}
	return minWidth, maxWidth
}

func collectionSplitWidth(gtx layout.Context, total, requested int) int {
	if total <= 1 {
		return 0
	}
	if requested <= 0 {
		requested = total * 23 / 100
		requested = max(gtx.Dp(unit.Dp(220)), min(gtx.Dp(unit.Dp(300)), requested))
	}
	minWidth, maxWidth := collectionSplitLimits(gtx, total)
	return max(minWidth, min(maxWidth, requested))
}
