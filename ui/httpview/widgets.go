// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package httpview

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"hexone/ui/kit"
	uitheme "hexone/ui/theme"
)

func commandUnderlineColor() color.NRGBA {
	return kit.Tool().Line
}

func choiceIndex(values []string, selected string) int {
	for index := range values {
		if values[index] == selected {
			return index
		}
	}
	return -1
}

func constrainRecordedSize(gtx layout.Context, size image.Point) image.Point {
	if size.X < gtx.Constraints.Min.X {
		size.X = gtx.Constraints.Min.X
	}
	if size.Y < gtx.Constraints.Min.Y {
		size.Y = gtx.Constraints.Min.Y
	}
	if size.X > gtx.Constraints.Max.X {
		size.X = gtx.Constraints.Max.X
	}
	if size.Y > gtx.Constraints.Max.Y {
		size.Y = gtx.Constraints.Max.Y
	}
	return size
}

func layoutWireGap(gtx layout.Context, width unit.Dp) layout.Dimensions {
	return layout.Dimensions{Size: image.Pt(gtx.Dp(width), 1)}
}

func drawKeyboardFocusIndicator(gtx layout.Context, size image.Point) {
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	height := max(1, gtx.Dp(unit.Dp(2)))
	pad := gtx.Dp(unit.Dp(4))
	if pad*2 >= size.X {
		pad = 0
	}
	top := max(0, size.Y-height)
	paint.FillShape(gtx.Ops, kit.Tool().Accent, clip.Rect(image.Rect(pad, top, size.X-pad, size.Y)).Op())
}

func (st *View) commandKeyboardFocused(gtx layout.Context, id string) bool {
	if st == nil || !gtx.Focused(&st.treeKeyTag) {
		return false
	}
	switch id {
	case "method":
		return st.keyboardTarget.kind == keyMethod
	case "send":
		return st.keyboardTarget == (httpKeyboardTarget{kind: keyCommandGroup, index: 0})
	case "save":
		return st.keyboardTarget == (httpKeyboardTarget{kind: keyCommandGroup, index: 1})
	case "env-editor-cancel":
		return st.keyboardTarget == (httpKeyboardTarget{kind: keyEnvActions, index: 0})
	case "env-editor-save":
		return st.keyboardTarget == (httpKeyboardTarget{kind: keyEnvActions, index: 1})
	default:
		return false
	}
}

func (st *View) layoutFlatCommandButton(th *material.Theme, gtx layout.Context, id string, click *widget.Clickable, text string, width unit.Dp, textColor color.NRGBA, primary bool) layout.Dimensions {
	return kit.FixedWidth(gtx, gtx.Dp(width), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			pointer.CursorPointer.Add(gtx.Ops)
			hover := hoverFill(gtx, st, id)
			bg := kit.Tool().Button
			target := kit.Tool().ButtonHover
			if primary {
				bg = kit.Tool().Selected
				target = kit.Mix(kit.Tool().Selected, kit.Tool().Accent, 0.14)
			}
			bg = kit.Mix(bg, target, hover)
			dimensions := kit.Fill(gtx, bg, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7), Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					label := material.Body2(th, text)
					label.Font.Typeface = st.host.Face
					label.Font.Weight = font.Medium
					label.TextSize = kit.ThemeSp(th, 10)
					label.Color = textColor
					label.MaxLines = 1
					return layout.Center.Layout(gtx, label.Layout)
				})
			})
			if st.commandKeyboardFocused(gtx, id) {
				drawKeyboardFocusIndicator(gtx, dimensions.Size)
			}
			return dimensions
		})
	})
}

func layoutCommandSeparator(gtx layout.Context) layout.Dimensions {
	return kit.FixedWidth(gtx, 1, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		if size.X < 1 || size.Y < 1 {
			return layout.Dimensions{Size: size}
		}
		paint.FillShape(gtx.Ops, kit.Tool().Rule, clip.Rect(image.Rect(0, 0, 1, size.Y)).Op())
		return layout.Dimensions{Size: size}
	})
}

func (st *View) layoutFlatSaveButton(gtx layout.Context, id string, click *widget.Clickable, dirty bool) layout.Dimensions {
	width := gtx.Dp(unit.Dp(30))
	return kit.FixedWidth(gtx, width, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			pointer.CursorPointer.Add(gtx.Ops)
			hover := hoverFill(gtx, st, id)
			bg := kit.Mix(requestLineBackground(), kit.Tool().ButtonHover, hover)
			paint.FillShape(gtx.Ops, bg, clip.Rect{Max: gtx.Constraints.Max}.Op())
			if dirty {
				dot := max(2, gtx.Dp(unit.Dp(2)))
				paint.FillShape(gtx.Ops, kit.Tool().Accent, clip.Rect(image.Rect(gtx.Constraints.Max.X-dot-2, 2, gtx.Constraints.Max.X-2, 2+dot)).Op())
			}
			dimensions := layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				size := max(11, gtx.Dp(unit.Dp(14)))
				iconGTX := gtx
				iconGTX.Constraints = layout.Exact(image.Pt(size, size))
				uitheme.SaveIcon().Layout(iconGTX, kit.Tool().Text)
				return layout.Dimensions{Size: image.Pt(size, size)}
			})
			if st.commandKeyboardFocused(gtx, id) {
				drawKeyboardFocusIndicator(gtx, gtx.Constraints.Max)
			}
			return dimensions
		})
	})
}

func layoutRequestURLSegment(th *material.Theme, gtx layout.Context, st *View, editor *widget.Editor) layout.Dimensions {
	gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
	return layoutURLField(gtx, gtx.Focused(editor), func(gtx layout.Context) layout.Dimensions {
		return layoutSingleLineEditor(th, gtx, st, "http-url", editor, "https://api.example.test/v1/resource")
	})
}

func layoutURLField(gtx layout.Context, focused bool, content layout.Widget) layout.Dimensions {
	recording := op.Record(gtx.Ops)
	dimensions := content(gtx)
	call := recording.Stop()
	size := constrainRecordedSize(gtx, dimensions.Size)
	bg := kit.Tool().Field
	underline := commandUnderlineColor()
	underlineH := 1
	if focused {
		bg = kit.Tool().FieldFocused
		underline = kit.Tool().Accent
		underlineH = max(1, gtx.Dp(unit.Dp(2)))
	}
	paint.FillShape(gtx.Ops, bg, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, kit.WithAlpha(kit.Tool().Line, 70), clip.Rect(image.Rect(0, 0, size.X, 1)).Op())
	paint.FillShape(gtx.Ops, underline, clip.Rect(image.Rect(0, size.Y-underlineH, size.X, size.Y)).Op())
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: size}
}

func (st *View) layoutChoiceMenu(th *material.Theme, gtx layout.Context, labels []string, active int, clicks []widget.Clickable) layout.Dimensions {
	return layoutCommandFrame(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(labels))
		for index := range labels {
			index := index
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if index >= len(clicks) {
					return layout.Dimensions{}
				}
				return st.layoutChoiceMenuItem(th, gtx, &clicks[index], labels[index], index == active)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (st *View) layoutChoiceMenuItem(th *material.Theme, gtx layout.Context, click *widget.Clickable, label string, active bool) layout.Dimensions {
	return st.layoutChoiceMenuItemFocused(th, gtx, click, label, active, false)
}

func (st *View) layoutChoiceMenuItemFocused(th *material.Theme, gtx layout.Context, click *widget.Clickable, label string, active, focused bool) layout.Dimensions {
	return kit.FixedHeight(gtx, max(gtx.Dp(unit.Dp(24)), gtx.Sp(kit.ThemeSp(th, 10))+gtx.Dp(unit.Dp(8))), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			pointer.CursorPointer.Add(gtx.Ops)
			bg := choiceMenuBackground()
			textColor := kit.Tool().Text
			if active {
				bg = kit.Tool().Selected
				textColor = kit.Tool().Accent
			} else if click.Hovered() {
				bg = kit.Tool().Hover
			}
			if focused {
				textColor = kit.Tool().Accent
			}
			dimensions := kit.Fill(gtx, bg, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							marker := " "
							if active {
								marker = "*"
							}
							markerLabel := material.Body2(th, marker)
							markerLabel.Font.Typeface = st.host.Face
							markerLabel.TextSize = kit.ThemeSp(th, 10)
							markerLabel.Color = kit.Tool().Accent
							return kit.FixedWidth(gtx, gtx.Dp(unit.Dp(13)), func(gtx layout.Context) layout.Dimensions {
								return kit.CenteredLabel(gtx, markerLabel)
							})
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							textLabel := material.Body2(th, label)
							textLabel.Font.Typeface = st.host.Face
							textLabel.Font.Weight = font.Medium
							textLabel.TextSize = kit.ThemeSp(th, 10)
							textLabel.Color = textColor
							textLabel.MaxLines = 1
							textLabel.Truncator = "…"
							return kit.CenteredLabel(gtx, textLabel)
						}),
					)
				})
			})
			if focused {
				drawKeyboardFocusIndicator(gtx, dimensions.Size)
			}
			return dimensions
		})
	})
}

func layoutCommandFrame(gtx layout.Context, content layout.Widget) layout.Dimensions {
	recording := op.Record(gtx.Ops)
	dimensions := content(gtx)
	call := recording.Stop()
	size := dimensions.Size
	if size.X < gtx.Constraints.Min.X {
		size.X = gtx.Constraints.Min.X
	}
	if size.Y < gtx.Constraints.Min.Y {
		size.Y = gtx.Constraints.Min.Y
	}
	if size.X > gtx.Constraints.Max.X {
		size.X = gtx.Constraints.Max.X
	}
	if size.Y > gtx.Constraints.Max.Y {
		size.Y = gtx.Constraints.Max.Y
	}
	if size.X < 1 || size.Y < 1 {
		call.Add(gtx.Ops)
		return dimensions
	}
	paint.FillShape(gtx.Ops, choiceMenuBackground(), clip.Rect{Max: size}.Op())
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	call.Add(gtx.Ops)
	stack.Pop()
	popupBorder := kit.Tool().Line
	paint.FillShape(gtx.Ops, popupBorder, clip.Stroke{Path: rectangularPath(gtx.Ops, size), Width: 1}.Op())
	if size.X > 2 && size.Y > 2 {
		inner := kit.Tool().ButtonHover
		paint.FillShape(gtx.Ops, inner, clip.Rect(image.Rect(1, 1, size.X-1, 2)).Op())
		paint.FillShape(gtx.Ops, inner, clip.Rect(image.Rect(1, 1, 2, size.Y-1)).Op())
	}
	return layout.Dimensions{Size: size}
}

func choiceMenuBackground() color.NRGBA {
	return kit.Tool().Panel
}

func rectangularPath(ops *op.Ops, size image.Point) clip.PathSpec {
	var path clip.Path
	path.Begin(ops)
	path.MoveTo(f32.Pt(0.5, 0.5))
	path.LineTo(f32.Pt(float32(size.X)-0.5, 0.5))
	path.LineTo(f32.Pt(float32(size.X)-0.5, float32(size.Y)-0.5))
	path.LineTo(f32.Pt(0.5, float32(size.Y)-0.5))
	path.Close()
	return path.End()
}

func layoutConnectedRow(gtx layout.Context, bg, border color.NRGBA, content layout.Widget) layout.Dimensions {
	recording := op.Record(gtx.Ops)
	dimensions := content(gtx)
	call := recording.Stop()
	size := dimensions.Size
	if size.X < gtx.Constraints.Min.X {
		size.X = gtx.Constraints.Min.X
	}
	if size.X > gtx.Constraints.Max.X {
		size.X = gtx.Constraints.Max.X
	}
	if size.X < 1 || size.Y < 1 {
		call.Add(gtx.Ops)
		return dimensions
	}
	paint.FillShape(gtx.Ops, bg, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, border, clip.Rect(image.Rect(0, size.Y-1, size.X, size.Y)).Op())
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: size}
}

func layoutWireLinePanel(gtx layout.Context, bg, rule color.NRGBA, content layout.Widget) (layout.Dimensions, int) {
	recording := op.Record(gtx.Ops)
	dimensions := content(gtx)
	call := recording.Stop()
	size := dimensions.Size
	if size.X < gtx.Constraints.Min.X {
		size.X = gtx.Constraints.Min.X
	}
	if size.Y < gtx.Constraints.Min.Y {
		size.Y = gtx.Constraints.Min.Y
	}
	if size.X > gtx.Constraints.Max.X {
		size.X = gtx.Constraints.Max.X
	}
	if size.Y > gtx.Constraints.Max.Y {
		size.Y = gtx.Constraints.Max.Y
	}
	lineY := wireLineY(gtx, size.Y)
	if size.X > 0 && size.Y > 0 {
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: size}.Op())
		paint.FillShape(gtx.Ops, rule, clip.Rect(image.Rect(0, lineY, size.X, lineY+1)).Op())
		stack := clip.Rect{Max: size}.Push(gtx.Ops)
		call.Add(gtx.Ops)
		stack.Pop()
	} else {
		call.Add(gtx.Ops)
	}
	return layout.Dimensions{Size: size}, lineY
}

func wireLineY(_ layout.Context, height int) int {
	return max(0, (height-1)/2)
}

func layoutWireLabelTight(th *material.Theme, gtx layout.Context, typeface font.Typeface, text string, textColor, bg color.NRGBA) layout.Dimensions {
	trimmed := strings.TrimSpace(text)
	bracketed := strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")
	if bracketed {
		trimmed = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(trimmed, "["), "]"))
	}
	content := func(gtx layout.Context) layout.Dimensions {
		label := material.Body2(th, trimmed)
		label.Font.Typeface = typeface
		label.Font.Weight = font.Medium
		label.TextSize = kit.ThemeSp(th, 10)
		label.Color = textColor
		label.MaxLines = 1
		label.Truncator = "…"
		if bracketed {
			return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, label.Layout)
		}
		return label.Layout(gtx)
	}
	if bracketed {
		return layoutWireBrackets(gtx, bg, textColor, content)
	}
	return kit.Fill(gtx, bg, content)
}

func layoutWireBrackets(gtx layout.Context, bg, fg color.NRGBA, content layout.Widget) layout.Dimensions {
	contentGTX := gtx
	contentGTX.Constraints.Min.Y = 0
	recording := op.Record(gtx.Ops)
	dimensions := content(contentGTX)
	call := recording.Stop()
	size := dimensions.Size
	if size.X < contentGTX.Constraints.Min.X {
		size.X = contentGTX.Constraints.Min.X
	}
	if size.X > contentGTX.Constraints.Max.X {
		size.X = contentGTX.Constraints.Max.X
	}
	if size.Y < contentGTX.Constraints.Min.Y {
		size.Y = contentGTX.Constraints.Min.Y
	}
	if size.Y > contentGTX.Constraints.Max.Y {
		size.Y = contentGTX.Constraints.Max.Y
	}
	if size.X < 2 || size.Y < 3 {
		call.Add(gtx.Ops)
		return dimensions
	}

	paint.FillShape(gtx.Ops, bg, clip.Rect{Max: size}.Op())
	top := 0
	bottom := size.Y - 1
	arm := min(size.X, max(2, gtx.Dp(unit.Dp(3))))
	paint.FillShape(gtx.Ops, fg, clip.Rect(image.Rect(0, top, 1, bottom+1)).Op())
	paint.FillShape(gtx.Ops, fg, clip.Rect(image.Rect(0, top, arm, top+1)).Op())
	paint.FillShape(gtx.Ops, fg, clip.Rect(image.Rect(0, bottom, arm, bottom+1)).Op())
	paint.FillShape(gtx.Ops, fg, clip.Rect(image.Rect(size.X-1, top, size.X, bottom+1)).Op())
	paint.FillShape(gtx.Ops, fg, clip.Rect(image.Rect(size.X-arm, top, size.X, top+1)).Op())
	paint.FillShape(gtx.Ops, fg, clip.Rect(image.Rect(size.X-arm, bottom, size.X, bottom+1)).Op())
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	contentOffset := op.Offset(image.Pt(0, max(0, (size.Y-dimensions.Size.Y)/2))).Push(gtx.Ops)
	call.Add(gtx.Ops)
	contentOffset.Pop()
	stack.Pop()
	return layout.Dimensions{Size: size, Baseline: dimensions.Baseline}
}

func layoutWireAction(th *material.Theme, gtx layout.Context, typeface font.Typeface, click *widget.Clickable, text string, active bool) layout.Dimensions {
	bg := kit.Tool().Panel
	textColor := kit.Tool().Text
	if active {
		bg = kit.Tool().Selected
		textColor = kit.Tool().Accent
	} else if click.Hovered() {
		bg = kit.Tool().Hover
		textColor = kit.Tool().Accent
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layoutWireLabelTight(th, gtx, typeface, text, textColor, bg)
	})
}

func (st *View) layoutWireActionTooltip(th *material.Theme, gtx layout.Context, typeface font.Typeface, click *widget.Clickable, text, tip string) layout.Dimensions {
	return st.layoutWireActionTooltipFocused(th, gtx, typeface, click, text, tip, false)
}

func (st *View) layoutWireActionTooltipFocused(th *material.Theme, gtx layout.Context, typeface font.Typeface, click *widget.Clickable, text, tip string, focused bool) layout.Dimensions {
	dimensions := layoutWireAction(th, gtx, typeface, click, text, false)
	if focused {
		drawKeyboardFocusIndicator(gtx, dimensions.Size)
	}
	if click.Hovered() && strings.TrimSpace(tip) != "" {
		st.deferActionTooltip(th, gtx, dimensions.Size, tip)
	}
	return dimensions
}

func (st *View) deferActionTooltip(th *material.Theme, gtx layout.Context, actionSize image.Point, tip string) {
	tipGTX := gtx
	tipGTX.Constraints.Min = image.Point{}
	tipGTX.Constraints.Max = image.Pt(gtx.Dp(unit.Dp(140)), gtx.Dp(unit.Dp(30)))
	tipRecord := op.Record(gtx.Ops)
	tipDimensions := st.layoutActionTooltip(th, tipGTX, tip)
	tipCall := tipRecord.Stop()

	deferred := op.Record(gtx.Ops)
	x := actionSize.X - tipDimensions.Size.X
	y := actionSize.Y + gtx.Dp(unit.Dp(3))
	offset := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	tipCall.Add(gtx.Ops)
	offset.Pop()
	op.Defer(gtx.Ops, deferred.Stop())
}

func (st *View) layoutActionTooltip(th *material.Theme, gtx layout.Context, tip string) layout.Dimensions {
	theme := st.host.Popup
	return kit.FillRounded(gtx, gtx.Dp(unit.Dp(2)), theme.Bg, theme.Border, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(6), Right: unit.Dp(6), Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			label := material.Caption(th, tip)
			label.Font.Typeface = st.host.Face
			label.TextSize = kit.ThemeSp(th, 9)
			label.Color = theme.Text
			label.MaxLines = 1
			return label.Layout(gtx)
		})
	})
}

func layoutSingleLineEditor(th *material.Theme, gtx layout.Context, st *View, menuID string, editor *widget.Editor, hint string) layout.Dimensions {
	style := material.Editor(th, editor, hint)
	style.Font.Typeface = st.host.Face
	style.TextSize = kit.ThemeSp(th, 11)
	style.Color = kit.Tool().Text
	style.HintColor = kit.Tool().Hint
	return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7), Top: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return st.host.LayoutEditor(gtx, menuID, editor, true, style.Layout)
	})
}

func layoutMultilineEditor(th *material.Theme, gtx layout.Context, st *View, menuID string, editor *widget.Editor, scrollbar *widget.Scrollbar, hint string, readOnly bool) layout.Dimensions {
	editor.ReadOnly = readOnly
	style := material.Editor(th, editor, hint)
	style.Font.Typeface = st.host.Face
	style.TextSize = kit.ThemeSp(th, 11)
	style.Color = kit.Tool().Text
	style.HintColor = kit.Tool().Hint
	return kit.Fill(gtx, kit.Tool().Field, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Max
			if size.X <= 0 || size.Y <= 0 {
				return layout.Dimensions{Size: size}
			}
			barStyle := editorScrollbarStyle(th, scrollbar)
			barWidth := gtx.Dp(barStyle.Width())
			if barWidth < 1 {
				barWidth = 1
			}
			editorWidth := max(1, size.X-barWidth)
			editorGTX := gtx
			editorGTX.Constraints = layout.Exact(image.Pt(editorWidth, size.Y))
			st.host.LayoutEditor(editorGTX, menuID, editor, true, style.Layout)

			metrics, scrollable := kit.EditorScroll(editor)
			if scrollable && scrollbar != nil {
				start := max(min(float32(metrics.Offset)/float32(metrics.Content), 1), 0)
				end := min(float32(metrics.Offset+metrics.Viewport)/float32(metrics.Content), 1)
				barGTX := gtx
				barGTX.Constraints = layout.Exact(image.Pt(barWidth, size.Y))
				offset := op.Offset(image.Pt(size.X-barWidth, 0)).Push(gtx.Ops)
				barStyle.Layout(barGTX, layout.Vertical, start, end)
				offset.Pop()
				if delta := scrollbar.ScrollDistance(); delta != 0 {
					kit.ScrollEditorTo(editor, metrics.Offset+int(delta*float32(metrics.Content)))
					gtx.Execute(op.InvalidateCmd{})
				}
			}
			return layout.Dimensions{Size: size}
		})
	})
}

func editorScrollbarStyle(th *material.Theme, scrollbar *widget.Scrollbar) material.ScrollbarStyle {
	style := material.Scrollbar(th, scrollbar)
	style.Track.Color = kit.Tool().ScrollTrack
	style.Track.MajorPadding = unit.Dp(1)
	style.Track.MinorPadding = unit.Dp(1)
	style.Indicator.Color = kit.Tool().ScrollThumb
	style.Indicator.HoverColor = kit.Tool().Accent
	style.Indicator.MajorMinLen = unit.Dp(18)
	style.Indicator.MinorWidth = unit.Dp(4)
	style.Indicator.CornerRadius = 0
	return style
}

func layoutOuterSurface(gtx layout.Context, bg, border color.NRGBA, content layout.Widget) layout.Dimensions {
	recording := op.Record(gtx.Ops)
	dimensions := content(gtx)
	call := recording.Stop()
	size := dimensions.Size
	if size.X < gtx.Constraints.Min.X {
		size.X = gtx.Constraints.Min.X
	}
	if size.Y < gtx.Constraints.Min.Y {
		size.Y = gtx.Constraints.Min.Y
	}
	if size.X > gtx.Constraints.Max.X {
		size.X = gtx.Constraints.Max.X
	}
	if size.Y > gtx.Constraints.Max.Y {
		size.Y = gtx.Constraints.Max.Y
	}
	if size.X < 1 {
		size.X = 1
	}
	if size.Y < 1 {
		size.Y = 1
	}
	paint.FillShape(gtx.Ops, bg, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, border, clip.Rect(image.Rect(0, size.Y-1, size.X, size.Y)).Op())
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	call.Add(gtx.Ops)
	stack.Pop()
	return layout.Dimensions{Size: size}
}
