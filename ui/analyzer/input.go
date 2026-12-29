// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"image"
	"image/color"
	"strconv"

	"hexone/ui/kit"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

func (st *View) inputRow(th *material.Theme, gtx layout.Context) layout.Dimensions {
	var (
		btnW    int
		headerH int
	)

	// Consume option clicks before backdrop clicks, so item selection wins.
	if st.menuOpen {
		opts := options(st)
		for _, opt := range opts {
			click := st.click("proto:" + opt.Name)
			for click.Clicked(gtx) {
				st.protocol = opt.Name
				st.CloseMenu()
			}
		}
		if st.menuOpen {
			back := st.click("proto:backdrop")
			for back.Clicked(gtx) {
				st.CloseMenu()
			}
		}
	}

	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d := sectionHeader(th, gtx, st.host.Face, "INPUT · HEX STREAM", "", func(gtx layout.Context) layout.Dimensions {
				btnDims := st.menuButton(th, gtx)
				btnW = btnDims.Size.X
				return btnDims
			})
			headerH = d.Size.Y
			return d
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return fillBody(gtx, kit.Tool().Surface, func(gtx layout.Context) layout.Dimensions {
				return minHeight(gtx, gtx.Dp(unit.Dp(36)), func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return hexField(th, gtx, st)
					})
				})
			})
		}),
	)

	if st.menuOpen {
		m := op.Record(gtx.Ops)

		back := st.click("proto:backdrop")
		_ = back.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})

		popupX := dims.Size.X - gtx.Dp(unit.Dp(7)) - btnW
		if popupX < 0 {
			popupX = 0
		}
		popupY := headerH
		offset := op.Offset(image.Pt(popupX, popupY))
		offset.Add(gtx.Ops)
		st.menuPopup(th, gtx, btnW)

		popupCall := m.Stop()
		op.Defer(gtx.Ops, popupCall)
	}

	return dims
}

func hexField(th *material.Theme, gtx layout.Context, st *View) layout.Dimensions {
	focused := gtx.Focused(&st.hexEd)
	prompt := material.Body2(th, "HEX >")
	prompt.Font.Typeface = st.host.Face
	prompt.Font.Weight = font.SemiBold
	prompt.TextSize = kit.ThemeSp(th, 11)
	prompt.Color = kit.Tool().Accent
	prompt.MaxLines = 1

	return inputStrip(gtx, focused, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(prompt.Layout),
			layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ed := material.Editor(th, &st.hexEd, "78 78 0D 01 …  ·  paste hex here")
				ed.TextSize = kit.ThemeSp(th, 13)
				ed.Font.Typeface = st.host.Face
				ed.Font.Weight = font.Medium
				ed.Color = kit.Tool().Text
				ed.HintColor = kit.Tool().Hint
				return st.host.LayoutEditor(gtx, "tab2-hex", &st.hexEd, true, ed.Layout)
			}),
		)
	})
}

func inputStrip(gtx layout.Context, focused bool, inner layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(gtx, inner)
	call := m.Stop()

	fullW := gtx.Constraints.Max.X
	if fullW < dims.Size.X {
		fullW = dims.Size.X
	}
	if fullW < 1 {
		fullW = 1
	}
	if dims.Size.Y < 1 {
		dims.Size.Y = 1
	}
	bg := kit.Tool().Field
	border := kit.Tool().Rule
	underline := kit.Tool().Rule
	underlineH := 1
	if focused {
		bg = kit.Tool().FieldFocused
		border = kit.WithAlpha(kit.Tool().Accent, 145)
		underline = kit.Tool().Accent
		underlineH = 2
	}

	rect := image.Rect(0, 0, fullW, dims.Size.Y)
	paint.FillShape(gtx.Ops, bg, clip.Rect(rect).Op())
	drawRectBorder(gtx, image.Pt(fullW, dims.Size.Y), border, 1)
	paint.FillShape(gtx.Ops, underline, clip.Rect{Min: image.Pt(0, dims.Size.Y-underlineH), Max: image.Pt(fullW, dims.Size.Y)}.Op())
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(fullW, dims.Size.Y)}
}

func statusRow(th *material.Theme, gtx layout.Context, st *View) layout.Dimensions {
	msg, status, statusColor := status(st)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return sectionHeader(th, gtx, st.host.Face, "ERROR / STATUS", "", func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body2(th, "[ "+status+" ]")
				lbl.Font.Typeface = st.host.Face
				lbl.Font.Weight = font.SemiBold
				lbl.TextSize = kit.ThemeSp(th, 10)
				lbl.Color = statusColor
				lbl.MaxLines = 1
				return lbl.Layout(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return fillBody(gtx, kit.Tool().Surface, func(gtx layout.Context) layout.Dimensions {
				return minHeight(gtx, gtx.Dp(unit.Dp(30)), func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: unit.Dp(11), Right: unit.Dp(11), Top: unit.Dp(5), Bottom: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body2(th, msg)
						lbl.Font.Typeface = st.host.Face
						lbl.TextSize = kit.ThemeSp(th, 11)
						lbl.Color = statusColor
						lbl.MaxLines = 2
						return lbl.Layout(gtx)
					})
				})
			})
		}),
	)
}

func status(st *View) (msg, status string, statusColor color.NRGBA) {
	if st == nil {
		return "Analyzer state unavailable.", "× OFFLINE", kit.Tool().Error
	}
	msg = st.lastErr
	if msg == "" && len(st.lastRes.Errors) > 0 {
		msg = st.lastRes.Errors[0]
	}
	if msg != "" {
		return "×  " + msg, "× PARSE FAIL", kit.Tool().Error
	}
	if len(st.lastBytes) == 0 {
		return "·  Waiting for a hex stream.", "○ IDLE", kit.Tool().Hint
	}
	return "✓  Frame decoded. Hover or select a byte range to inspect its field.", "✓ DECODE OK", kit.Tool().Success
}

func byteCount(st *View) string {
	if st == nil || len(st.lastBytes) == 0 {
		return "NO BYTES"
	}
	if len(st.lastBytes) == 1 {
		return "1 BYTE"
	}
	return strconv.Itoa(len(st.lastBytes)) + " BYTES"
}
