// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package httpview

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"hexone/ui/kit"
)

func (st *View) layoutWorkbench(th *material.Theme, gtx layout.Context) layout.Dimensions {
	requestRatio := st.requestRatio
	if requestRatio <= 0 {
		requestRatio = 0.42
	}
	requestRatio = max(float32(0.18), min(float32(0.75), requestRatio))
	st.requestRatio = requestRatio
	requestHeight := 0
	responseHeight := 0
	splitY := 0
	requestHeaderHeight := 0
	responseLineOffset := 0
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			dimensions := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dimensions := st.layoutRequestTabs(th, gtx)
					requestHeaderHeight += dimensions.Size.Y
					return dimensions
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dimensions := st.layoutRequestTabConnector(gtx)
					requestHeaderHeight += dimensions.Size.Y
					return dimensions
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dimensions := st.layoutRequestLine(th, gtx)
					requestHeaderHeight += dimensions.Size.Y
					return dimensions
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dimensions := st.layoutDetailTabs(th, gtx)
					requestHeaderHeight += dimensions.Size.Y
					return dimensions
				}),
				layout.Flexed(requestRatio, func(gtx layout.Context) layout.Dimensions {
					dimensions := st.layoutDetailEditor(th, gtx)
					requestHeight = dimensions.Size.Y
					return dimensions
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dimensions := st.layoutResponseHeader(th, gtx, &responseLineOffset)
					return dimensions
				}),
				layout.Flexed(1-requestRatio, func(gtx layout.Context) layout.Dimensions {
					dimensions := st.layoutResponseEditor(th, gtx)
					responseHeight = dimensions.Size.Y
					return dimensions
				}),
			)
			if extent := requestHeight + responseHeight; extent > 0 {
				st.requestExtent = float32(extent)
			}
			splitY = requestHeaderHeight + requestHeight + responseLineOffset
			st.requestSplitY = splitY
			return dimensions
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Max
			startY := st.host.LayoutStripHeight(gtx)
			if size.X > 0 && size.Y > startY {
				paint.FillShape(gtx.Ops, kit.Tool().Rule, clip.Rect(image.Rect(size.X-1, startY, size.X, size.Y)).Op())
			}
			return layout.Dimensions{Size: size}
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if splitY > 0 {
				halfHit := max(4, gtx.Dp(unit.Dp(6)))
				minX := max(0, min(gtx.Constraints.Max.X, st.requestSplitMinX))
				maxX := max(minX, min(gtx.Constraints.Max.X, st.requestSplitMaxX))
				hit := image.Rect(minX, splitY-halfHit, maxX, splitY+halfHit+1)
				extent := st.requestExtent
				if extent <= 0 {
					extent = float32(gtx.Constraints.Max.Y)
				}
				layoutSplitOverlay(gtx, &st.requestSplit, layout.Vertical, hit, &st.requestRatio, extent, 0.18, 0.75)
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if !st.methodMenuOpen {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			menuWidth := min(gtx.Dp(unit.Dp(106)), gtx.Constraints.Max.X)
			menuY := st.host.LayoutStripHeight(gtx) + max(3, gtx.Dp(kit.StripConnector)) + editableFieldHeight(th, gtx)
			menuGTX := gtx
			menuGTX.Constraints.Min = image.Pt(menuWidth, 0)
			menuGTX.Constraints.Max = image.Pt(menuWidth, max(0, gtx.Constraints.Max.Y-menuY))
			offset := op.Offset(image.Pt(0, menuY)).Push(gtx.Ops)
			dimensions := st.layoutChoiceMenu(th, menuGTX, methods, choiceIndex(methods, st.method), st.methodMenuClicks)
			registerMenuSurface(menuGTX, st, dimensions.Size)
			offset.Pop()
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}),
	)
}

func (st *View) layoutRequestTabs(th *material.Theme, gtx layout.Context) layout.Dimensions {
	items := make([]kit.StripTab, len(st.openTabs))
	for index, ref := range st.openTabs {
		title := "Missing request"
		if request := st.requestAt(ref); request != nil {
			title = request.Name
		}
		items[index] = kit.StripTab{
			Title:   title,
			Active:  index == st.activeTab,
			Focused: st.keyboardTargetFocused(gtx, keyRequestTab, index),
		}
	}
	actions, dimensions := st.host.LayoutStrip(th, gtx, &st.strip, items, requestLineBackground(), kit.Tool().Accent)
	if actions.Select >= 0 {
		if st.activateRequestTab(actions.Select) {
			gtx.Execute(op.InvalidateCmd{})
		}
		st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyRequestTab, index: actions.Select})
	}
	if actions.Close >= 0 && st.closeRequestTab(actions.Close) {
		gtx.Execute(op.InvalidateCmd{})
	}
	if actions.Add && st.addScratchRequest() {
		gtx.Execute(op.InvalidateCmd{})
	}
	return dimensions
}

func (st *View) layoutRequestTabConnector(gtx layout.Context) layout.Dimensions {
	h := gtx.Dp(kit.StripConnector)
	if h < 3 {
		h = 3
	}
	w := gtx.Constraints.Max.X
	if w < 1 {
		return layout.Dimensions{Size: image.Pt(0, h)}
	}
	paint.FillShape(gtx.Ops, requestLineBackground(), clip.Rect(image.Rect(0, 0, w, h)).Op())

	activeMin := max(0, min(w, st.strip.ActiveFrom))
	activeMax := max(activeMin, min(w, st.strip.ActiveTo))
	stroke := float32(max(1, gtx.Dp(unit.Dp(1))))
	inset := stroke / 2
	railY := inset
	stemTop := -float32(gtx.Dp(unit.Dp(4)))
	leftX := inset
	rightX := float32(w-1) - inset

	var rail clip.Path
	rail.Begin(gtx.Ops)
	if st.strip.ActiveVisible && activeMax > activeMin {
		leftNotch := float32(activeMin)
		rightNotch := float32(activeMax)
		if activeMin > 0 {
			rail.MoveTo(f32.Pt(leftX, railY))
			rail.LineTo(f32.Pt(leftNotch, railY))
			rail.LineTo(f32.Pt(leftNotch, stemTop))
		}
		rail.MoveTo(f32.Pt(rightNotch, stemTop))
		rail.LineTo(f32.Pt(rightNotch, railY))
		rail.LineTo(f32.Pt(rightX, railY))
	} else {
		rail.MoveTo(f32.Pt(leftX, railY))
		rail.LineTo(f32.Pt(rightX, railY))
	}
	paint.FillShape(gtx.Ops, kit.Tool().Rule, clip.Stroke{Path: rail.End(), Width: stroke}.Op())
	return layout.Dimensions{Size: image.Pt(w, h)}
}

func requestLineBackground() color.NRGBA {
	return kit.Tool().Panel
}

func inlineTabHeight(th *material.Theme, gtx layout.Context) int {
	return max(gtx.Dp(unit.Dp(24)), gtx.Sp(kit.ThemeSp(th, 10))+gtx.Dp(unit.Dp(10)))
}

func editableFieldHeight(th *material.Theme, gtx layout.Context) int {
	return inlineTabHeight(th, gtx)
}

func (st *View) layoutRequestLine(th *material.Theme, gtx layout.Context) layout.Dimensions {
	return kit.FixedHeight(gtx, editableFieldHeight(th, gtx), func(gtx layout.Context) layout.Dimensions {
		return layoutRequestWirePanel(gtx, requestLineBackground(), true, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return st.layoutFlatCommandButton(th, gtx, "method", &st.methodClick, st.method+" ▾", unit.Dp(methodControlWidthDp), httpMethodColor(st.method), false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layoutCommandSeparator(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layoutRequestURLSegment(th, gtx, st, &st.urlEd)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layoutCommandSeparator(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label := "SEND"
					if st.sending {
						label = "SENDING…"
					}
					return st.layoutFlatCommandButton(th, gtx, "send", &st.sendClick, label, unit.Dp(68), kit.Tool().Accent, true)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layoutCommandSeparator(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return st.layoutFlatSaveButton(gtx, "save", &st.saveClick, st.dirty)
				}),
			)
		})
	})
}

func layoutRequestWirePanel(gtx layout.Context, bg color.NRGBA, bottomBorder bool, content layout.Widget) layout.Dimensions {
	recording := op.Record(gtx.Ops)
	dimensions := content(gtx)
	call := recording.Stop()
	size := constrainRecordedSize(gtx, dimensions.Size)
	if size.X < 1 || size.Y < 1 {
		call.Add(gtx.Ops)
		return dimensions
	}

	paint.FillShape(gtx.Ops, bg, clip.Rect{Max: size}.Op())
	if bottomBorder {
	}
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	call.Add(gtx.Ops)
	stack.Pop()
	if bottomBorder {
		paint.FillShape(gtx.Ops, commandUnderlineColor(), clip.Rect(image.Rect(0, size.Y-1, size.X, size.Y)).Op())
	}
	return layout.Dimensions{Size: size}
}

func (st *View) layoutDetailTabs(th *material.Theme, gtx layout.Context) layout.Dimensions {
	labels := []string{
		"Params (" + strconv.Itoa(len(parseKeyValueLines(st.queryEd.Text(), "="))) + ")",
		"Headers (" + strconv.Itoa(len(parseKeyValueLines(st.headersEd.Text(), ":"))) + ")",
		"Auth",
		"Body",
	}
	modes := []string{detailParams, detailHeaders, detailAuth, detailBody}
	height := inlineTabHeight(th, gtx)
	return kit.FixedHeight(gtx, height, func(gtx layout.Context) layout.Dimensions {
		dimensions, _ := layoutWireLinePanel(gtx, kit.Tool().Surface, kit.Tool().Rule, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layoutWireLabelTight(th, gtx, st.host.Face, "[ REQUEST ]", kit.Tool().Accent, kit.Tool().Surface)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layoutWireGap(gtx, unit.Dp(6))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return st.layoutDetailTabsInline(th, gtx, labels, modes)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 1)}
					}),
				)
			})
		})
		return dimensions
	})
}

func (st *View) layoutDetailTabsInline(th *material.Theme, gtx layout.Context, labels, modes []string) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(labels)*2+2)
	for index := range labels {
		index := index
		if index > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
				return layoutCommandSeparator(gtx)
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if index >= len(st.detailClicks) {
				return layout.Dimensions{}
			}
			return st.layoutAuthChoiceFocused(th, gtx, &st.detailClicks[index], labels[index], index < len(modes) && modes[index] == st.detailMode, st.keyboardTargetFocused(gtx, keyDetailTab, index))
		}))
	}
	if st.detailMode == detailParams || st.detailMode == detailHeaders {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
				return layoutCommandSeparator(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return st.layoutAuthChoice(th, gtx, &st.detailAddClick, "+", false)
			}),
		)
	}
	return layoutConnectedRow(gtx, kit.Tool().Surface, kit.Tool().Rule, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func (st *View) layoutDetailEditor(th *material.Theme, gtx layout.Context) layout.Dimensions {
	editor := &st.bodyEd
	menuID := "http-body"
	hint := "{\n  \"field\": \"value\"\n}"
	switch st.detailMode {
	case detailParams:
		editor = &st.queryEd
		menuID = "http-query"
		hint = "page=1\nlimit=20\n# disabled=value"
	case detailHeaders:
		editor = &st.headersEd
		menuID = "http-headers"
		hint = "Accept: application/json\nAuthorization: Bearer {{token}}"
	case detailAuth:
		environmentName := "environment"
		if st.file != nil && st.environment >= 0 && st.environment < len(st.file.Environments) {
			environmentName = st.file.Environments[st.environment].Name
		}
		return st.layoutAuthEditor(th, gtx, &st.requestAuth, true, environmentName, "request-auth")
	}
	return layoutMultilineEditor(th, gtx, st, menuID, editor, &st.detailScrollbar, hint, false)
}
