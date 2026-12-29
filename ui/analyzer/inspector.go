// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"image/color"
	"io"
	"strconv"
	"strings"
	"time"

	"hexone/protocols"
	"hexone/ui/kit"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

func inspector(th *material.Theme, gtx layout.Context, st *View, sp *protocols.Span) layout.Dimensions {
	copyBtn := st.click("hint:copy")
	for copyBtn.Clicked(gtx) {
		text := clipboardText(sp)
		if text != "" {
			gtx.Execute(clipboard.WriteCmd{
				Type: "application/text",
				Data: io.NopCloser(strings.NewReader(text)),
			})
			st.copiedAt = gtx.Now
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	copyWidget := func(gtx layout.Context) layout.Dimensions {
		const pulseDur = 220 * time.Millisecond
		pulseAge := gtx.Now.Sub(st.copiedAt)
		pulseActive := pulseAge >= 0 && pulseAge < pulseDur
		if pulseActive {
			gtx.Execute(op.InvalidateCmd{At: st.copiedAt.Add(pulseDur)})
		}
		return copyBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			bg := color.NRGBA{A: 0}
			fg := kit.Tool().Hint
			if sp != nil {
				fg = kit.Tool().Text
			}
			if copyBtn.Hovered() {
				bg = kit.Tool().ButtonHover
				fg = kit.Tool().Accent
			}
			if copyBtn.Pressed() || pulseActive {
				bg = kit.Tool().Selected
				fg = kit.Tool().Text
			}
			return kit.Fill(gtx, bg, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7), Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body2(th, "[ COPY ]")
					lbl.Font.Typeface = st.host.Face
					lbl.Font.Weight = font.SemiBold
					lbl.TextSize = kit.ThemeSp(th, 10)
					lbl.Color = fg
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				})
			})
		})
	}

	title := "NO FIELD SELECTED"
	meta := "│  hover the byte map or decode tree to inspect a field"
	desc := "└─ click a field to lock the inspector"
	titleColor := kit.Tool().Hint
	if sp != nil {
		title = strings.ToUpper(sp.Name)
		length := sp.End - sp.Start
		meta = "│  OFFSET 0x" + strings.ToUpper(strconv.FormatInt(int64(sp.Start), 16)) +
			"  ·  LENGTH " + strconv.Itoa(length) + " " + byteWord(length)
		if sp.Value != "" {
			meta += "  ·  VALUE " + sp.Value
		}
		desc = "└─ " + sp.Desc
		if sp.Desc == "" {
			desc = "└─ decoded field"
		}
		titleColor = colorForSpanText(sp, st.lastRes.Spans, kit.Tool().Surface)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return sectionHeader(th, gtx, st.host.Face, "FIELD INSPECTOR · "+title, "", copyWidget)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return fillBody(gtx, kit.Tool().Surface, func(gtx layout.Context) layout.Dimensions {
				return minHeight(gtx, gtx.Dp(unit.Dp(42)), func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: unit.Dp(11), Right: unit.Dp(11), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						metaLabel := material.Body2(th, meta)
						metaLabel.Font.Typeface = st.host.Face
						metaLabel.TextSize = kit.ThemeSp(th, 11)
						metaLabel.Color = titleColor
						metaLabel.MaxLines = 1

						descLabel := material.Caption(th, desc)
						descLabel.Font.Typeface = st.host.Face
						descLabel.TextSize = kit.ThemeSp(th, 10)
						descLabel.Color = kit.Tool().Hint
						descLabel.MaxLines = 2
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(metaLabel.Layout),
							layout.Rigid(descLabel.Layout),
						)
					})
				})
			})
		}),
	)
}

func byteWord(n int) string {
	if n == 1 {
		return "BYTE"
	}
	return "BYTES"
}

func shownSpan(st *View) *protocols.Span {
	if st == nil {
		return nil
	}
	if st.hoverFromBytes && st.hoverSpan != nil {
		return st.hoverSpan
	}
	if st.selectedSpanKey != "" {
		if sp := findSpanByKey(st.lastRes.Spans, st.selectedSpanKey); sp != nil {
			return sp
		}
	}
	if st.selectedHint != nil {
		return st.selectedHint
	}
	if st.hoverSpan != nil {
		return st.hoverSpan
	}
	return nil
}

func clipboardText(sp *protocols.Span) string {
	if sp == nil {
		return ""
	}
	line2 := formatRange(sp.Start, sp.End)
	if sp.Value != "" {
		line2 += "   " + sp.Value
	}
	if sp.Desc == "" {
		return sp.Name + "\n" + line2
	}
	return sp.Name + "\n" + line2 + "\n" + sp.Desc
}
