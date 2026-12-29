// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package httpview

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"hexone/ui/kit"
)

func (st *View) layoutCollections(th *material.Theme, gtx layout.Context) layout.Dimensions {
	rows := st.collectionRows()
	st.ensureRequestClicks(len(rows))
	st.ensureGroupClicks(len(rows))
	environmentName := "no environment"
	if st.file != nil && len(st.file.Environments) > 0 {
		if st.environment < 0 || st.environment >= len(st.file.Environments) {
			st.environment = 0
		}
		environmentName = st.file.Environments[st.environment].Name
	}
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return kit.Fill(gtx, kit.Tool().Panel, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.FixedHeight(gtx, st.host.LayoutStripHeight(gtx), func(gtx layout.Context) layout.Dimensions {
							return st.layoutEnvironmentLine(th, gtx, st.host.Face, environmentName)
						})
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						style := material.List(th, &st.collectionList)
						style.Track.Color = kit.Tool().ScrollTrack
						style.Track.MajorPadding = unit.Dp(1)
						style.Track.MinorPadding = unit.Dp(1)
						style.Indicator.Color = kit.Tool().ScrollThumb
						style.Indicator.HoverColor = kit.Tool().Accent
						style.Indicator.MajorMinLen = unit.Dp(18)
						style.Indicator.MinorWidth = unit.Dp(4)
						style.Indicator.CornerRadius = 0
						return layoutCollectionTree(gtx, style, len(rows), func(gtx layout.Context, index int) layout.Dimensions {
							row := rows[index]
							if row.kind == "request" {
								return st.layoutRequestRow(th, gtx, row, &st.requestClicks[index])
							}
							return st.layoutGroupRow(th, gtx, row, &st.groupClicks[index])
						})
					}),
				)
			})
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if !st.envMenuOpen || st.file == nil || len(st.file.Environments) == 0 {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			labels := make([]string, len(st.file.Environments))
			for index := range st.file.Environments {
				labels[index] = st.file.Environments[index].Name
			}
			menuWidth := min(gtx.Dp(unit.Dp(170)), gtx.Constraints.Max.X)
			menuGTX := gtx
			menuGTX.Constraints.Min = image.Pt(menuWidth, 0)
			menuGTX.Constraints.Max = image.Pt(menuWidth, max(0, gtx.Constraints.Max.Y-st.host.LayoutStripHeight(gtx)))
			offset := op.Offset(image.Pt(gtx.Dp(unit.Dp(19)), st.host.LayoutStripHeight(gtx))).Push(gtx.Ops)
			dimensions := st.layoutChoiceMenu(th, menuGTX, labels, st.environment, st.envMenuClicks)
			registerMenuSurface(menuGTX, st, dimensions.Size)
			offset.Pop()
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if !st.treeMenuOpen {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			itemCount := 2
			if st.treeMenuRow.kind == "request" && st.file != nil {
				itemCount += len(st.file.Environments)
			}
			itemHeight := max(gtx.Dp(unit.Dp(24)), gtx.Sp(kit.ThemeSp(th, 10))+gtx.Dp(unit.Dp(8)))
			menuWidth := min(gtx.Dp(unit.Dp(190)), gtx.Constraints.Max.X)
			menuHeight := min(itemCount*itemHeight, gtx.Constraints.Max.Y)
			y := st.host.LayoutStripHeight(gtx) + st.treeMenuRowIndex*itemHeight
			y = max(0, min(max(0, gtx.Constraints.Max.Y-menuHeight), y))
			x := min(gtx.Dp(unit.Dp(42)), max(0, gtx.Constraints.Max.X-menuWidth))
			menuGTX := gtx
			menuGTX.Constraints.Min = image.Pt(menuWidth, 0)
			menuGTX.Constraints.Max = image.Pt(menuWidth, max(0, gtx.Constraints.Max.Y-y))
			offset := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			dimensions := st.layoutTreeContextMenu(th, menuGTX)
			registerMenuSurface(menuGTX, st, dimensions.Size)
			offset.Pop()
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}),
	)
}

func (st *View) layoutTreeContextMenu(th *material.Theme, gtx layout.Context) layout.Dimensions {
	return layoutCommandFrame(gtx, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return st.layoutChoiceMenuItemFocused(th, gtx, &st.treeMenuRenameClick, "Rename", false, st.keyboardTargetFocused(gtx, keyTreeMenu, 0))
			}),
		}
		if st.treeMenuRow.kind == "request" && st.file != nil {
			for index := range st.file.Environments {
				index := index
				if index >= len(st.treeMenuRunClicks) {
					break
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return st.layoutChoiceMenuItemFocused(th, gtx, &st.treeMenuRunClicks[index], "Run with "+st.file.Environments[index].Name, false, st.keyboardTargetFocused(gtx, keyTreeMenu, index+1))
				}))
			}
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return st.layoutChoiceMenuItemFocused(th, gtx, &st.treeMenuDeleteClick, "Delete", false, st.keyboardTargetFocused(gtx, keyTreeMenu, st.treeMenuActionCount()-1))
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func layoutCollectionWirePanel(gtx layout.Context, bg, rule color.NRGBA, continueAbove bool, lineY int, content layout.Widget) layout.Dimensions {
	recording := op.Record(gtx.Ops)
	dimensions := content(gtx)
	call := recording.Stop()
	size := constrainRecordedSize(gtx, dimensions.Size)
	if size.X < 1 || size.Y < 1 {
		call.Add(gtx.Ops)
		return dimensions
	}
	if lineY < 0 || lineY >= size.Y {
		lineY = wireLineY(gtx, size.Y)
	}
	spineX := min(size.X-1, collectionSpineX(gtx))
	paint.FillShape(gtx.Ops, bg, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, rule, clip.Rect(image.Rect(spineX, lineY, size.X, lineY+1)).Op())
	spineTop := lineY
	if continueAbove {
		spineTop = 0
	}
	paint.FillShape(gtx.Ops, rule, clip.Rect(image.Rect(spineX, spineTop, spineX+1, size.Y)).Op())
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	call.Add(gtx.Ops)
	stack.Pop()
	return layout.Dimensions{Size: size}
}

func collectionSpineX(gtx layout.Context) int {
	return max(1, gtx.Dp(unit.Dp(10)))
}

func layoutCollectionTree(gtx layout.Context, style material.ListStyle, length int, element layout.ListElement) layout.Dimensions {
	recording := op.Record(gtx.Ops)
	dimensions := style.Layout(gtx, length, element)
	call := recording.Stop()
	size := constrainRecordedSize(gtx, dimensions.Size)
	if size.X < 1 || size.Y < 1 {
		call.Add(gtx.Ops)
		return dimensions
	}
	spineX := min(size.X-1, collectionSpineX(gtx))
	spineBottom := min(size.Y, gtx.Dp(unit.Dp(11)))
	paint.FillShape(gtx.Ops, kit.Tool().Rule, clip.Rect(image.Rect(spineX, 0, spineX+1, spineBottom)).Op())
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: size}
}

func (st *View) layoutGroupRow(th *material.Theme, gtx layout.Context, row httpCollectionRow, click *widget.Clickable) layout.Dimensions {
	selected := st.hasTreeSelected && st.treeSelected.kind == row.kind && st.treeSelected.ref.collection == row.ref.collection && st.treeSelected.ref.folder == row.ref.folder
	bg := color.NRGBA{}
	if selected {
		bg = kit.Tool().Selected
	} else if click.Hovered() {
		bg = kit.Tool().Hover
	}
	layoutRow := func(gtx layout.Context) layout.Dimensions {
		return kit.Fill(gtx, bg, func(gtx layout.Context) layout.Dimensions {
			return layoutTreeRow(gtx, row, unit.Dp(2), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !row.hasChildren {
							return layout.Dimensions{}
						}
						glyph := "▶"
						if row.expanded {
							glyph = "▼"
						}
						label := material.Body2(th, glyph)
						label.Font.Typeface = st.host.Face
						label.Font.Weight = font.Bold
						label.TextSize = kit.ThemeSp(th, 11)
						label.Color = kit.Tool().Accent
						return kit.FixedWidth(gtx, gtx.Dp(unit.Dp(15)), func(gtx layout.Context) layout.Dimensions {
							return layout.Center.Layout(gtx, label.Layout)
						})
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if st.treeRenameMatches(row) {
							return st.layoutTreeRenameEditor(th, gtx)
						}
						label := material.Body2(th, row.label)
						label.Font.Typeface = st.host.Face
						label.Font.Weight = font.Medium
						label.TextSize = kit.ThemeSp(th, 11)
						label.Color = kit.Tool().Accent
						label.MaxLines = 1
						return label.Layout(gtx)
					}),
				)
			})
		})
	}
	if st.treeRenameMatches(row) {
		return layoutRow(gtx)
	}
	return click.Layout(gtx, layoutRow)
}

func (st *View) layoutRequestRow(th *material.Theme, gtx layout.Context, row httpCollectionRow, click *widget.Clickable) layout.Dimensions {
	request := st.requestAt(row.ref)
	if request == nil {
		return layout.Dimensions{}
	}
	selected := st.hasSelected && st.selected == row.ref
	bg := color.NRGBA{}
	if selected {
		bg = kit.Tool().Selected
	} else if click.Hovered() {
		bg = kit.Tool().Hover
	}
	methodColor := httpMethodColor(request.Method)
	layoutRow := func(gtx layout.Context) layout.Dimensions {
		return kit.Fill(gtx, bg, func(gtx layout.Context) layout.Dimensions {
			return layoutTreeRow(gtx, row, unit.Dp(3), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if st.treeRenameMatches(row) {
							return st.layoutTreeRenameEditor(th, gtx)
						}
						label := material.Body2(th, row.label)
						label.Font.Typeface = st.host.Face
						label.TextSize = kit.ThemeSp(th, 11)
						label.Color = kit.Tool().Text
						label.MaxLines = 1
						return label.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						label := material.Body2(th, compactMethod(request.Method))
						label.Font.Typeface = st.host.Face
						label.Font.Weight = font.Medium
						label.TextSize = kit.ThemeSp(th, 10)
						label.Color = methodColor
						return layout.Inset{Left: unit.Dp(6)}.Layout(gtx, label.Layout)
					}),
				)
			})
		})
	}
	if st.treeRenameMatches(row) {
		return layoutRow(gtx)
	}
	return click.Layout(gtx, layoutRow)
}

func (st *View) layoutTreeRenameEditor(th *material.Theme, gtx layout.Context) layout.Dimensions {
	if st.treeRenameFocus {
		st.treeRenameFocus = false
		gtx.Execute(key.FocusCmd{Tag: &st.treeRenameEd})
	}
	style := material.Editor(th, &st.treeRenameEd, "Name")
	style.Font.Typeface = st.host.Face
	style.Font.Weight = font.Medium
	style.TextSize = kit.ThemeSp(th, 11)
	style.Color = kit.Tool().Text
	style.HintColor = kit.Tool().Hint
	style.SelectionColor = kit.WithAlpha(kit.Tool().Accent, 80)
	return layout.Inset{Right: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layoutURLField(gtx, true, style.Layout)
	})
}

const (
	treeStepDp           = 22
	treeArmDp            = 32
	treeLabelGapDp       = 6
	methodControlWidthDp = 82
)

func layoutTreeRow(gtx layout.Context, row httpCollectionRow, bottom unit.Dp, content layout.Widget) layout.Dimensions {
	textLeft := unit.Dp(10 + row.depth*treeStepDp + treeArmDp + treeLabelGapDp)
	recording := op.Record(gtx.Ops)
	dimensions := layout.Inset{Left: textLeft, Right: unit.Dp(6), Top: unit.Dp(3), Bottom: bottom}.Layout(gtx, content)
	call := recording.Stop()
	size := constrainRecordedSize(gtx, dimensions.Size)
	if size.X < 1 || size.Y < 1 {
		call.Add(gtx.Ops)
		return dimensions
	}
	drawTreeBranches(gtx, row, size)
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	call.Add(gtx.Ops)
	stack.Pop()
	return layout.Dimensions{Size: size}
}

func drawTreeBranches(gtx layout.Context, row httpCollectionRow, size image.Point) {
	baseX := collectionSpineX(gtx)
	step := max(1, gtx.Dp(unit.Dp(treeStepDp)))
	arm := max(1, gtx.Dp(unit.Dp(treeArmDp)))
	middle := max(0, (size.Y-1)/2)
	rule := kit.Tool().Rule

	for depth, continues := range row.ancestorContinues {
		if !continues || depth >= row.depth {
			continue
		}
		x := baseX + depth*step
		if x >= 0 && x < size.X {
			paint.FillShape(gtx.Ops, rule, clip.Rect(image.Rect(x, 0, x+1, size.Y)).Op())
		}
	}

	currentX := baseX + row.depth*step
	if currentX < 0 || currentX >= size.X {
		return
	}
	verticalBottom := size.Y
	if row.last {
		verticalBottom = middle + 1
	}
	paint.FillShape(gtx.Ops, rule, clip.Rect(image.Rect(currentX, 0, currentX+1, verticalBottom)).Op())
	armEnd := min(size.X, currentX+arm+1)
	paint.FillShape(gtx.Ops, rule, clip.Rect(image.Rect(currentX, middle, armEnd, middle+1)).Op())
	if row.hasChildren && row.expanded {
		childX := min(size.X-1, currentX+step)
		paint.FillShape(gtx.Ops, rule, clip.Rect(image.Rect(childX, middle, childX+1, size.Y)).Op())
	}
}

func compactMethod(method string) string {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "DELETE" {
		return "DEL"
	}
	if method == "OPTIONS" {
		return "OPT"
	}
	return method
}

func httpMethodColor(method string) color.NRGBA {
	switch strings.ToUpper(method) {
	case "GET", "HEAD":
		return kit.Tool().Success
	case "POST", "PUT", "PATCH":
		return kit.Tool().Warning
	case "DELETE":
		return kit.Tool().Error
	default:
		return kit.Tool().Accent
	}
}
