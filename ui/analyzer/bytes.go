// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"image"
	"sort"

	"hexone/protocols"
	"hexone/ui/kit"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

type spanOwner struct {
	key string
	sp  *protocols.Span
}

type segment struct {
	start, end int
	owner      spanOwner
	txt        string
	widthPx    int
}

func byteMap(th *material.Theme, gtx layout.Context, st *View) layout.Dimensions {
	return fillBody(gtx, kit.Tool().Surface, func(gtx layout.Context) layout.Dimensions {
		return minHeight(gtx, gtx.Dp(unit.Dp(38)), func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(11), Right: unit.Dp(11), Top: unit.Dp(5), Bottom: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				lines := hexLines(th, gtx, st)
				if len(lines) == 0 {
					lbl := material.Body1(th, "│  ··· waiting for bytes ···")
					lbl.Font.Typeface = st.host.Face
					lbl.TextSize = kit.ThemeSp(th, 12)
					lbl.Color = kit.Tool().Hint
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				}
				children := make([]layout.FlexChild, len(lines))
				for i, ln := range lines {
					line := ln
					children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, line...)
					})
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		})
	})
}

func hexLines(th *material.Theme, gtx layout.Context, st *View) [][]layout.FlexChild {
	b := st.lastBytes
	if len(b) == 0 {
		return nil
	}

	const byteSp = 16

	// measure "00 " cell width
	token := material.Body1(th, "00 ")
	token.TextSize = kit.ThemeSp(th, byteSp)
	token.Font.Typeface = st.host.Face
	token.Font.Weight = font.Medium
	token.Color = kit.Tool().Text
	token.MaxLines = 1
	tokenW := kit.MeasureLabel(gtx, token).Size.X
	if tokenW <= 0 {
		tokenW = 14
	}

	maxW := gtx.Constraints.Max.X
	if maxW <= 0 {
		maxW = 1
	}

	bytesPerLine := maxW / tokenW
	if bytesPerLine < 1 {
		bytesPerLine = 1
	}

	// Build per-byte owners from leaf spans (no decoded children).
	// Leaf spans correspond 1:1 with the fields list rows.
	allFlat := flattenAllWithKeys(st.lastRes.Spans)

	// Collect leaves sorted by start.
	var leafSpans []*protocols.Span
	for _, f := range allFlat {
		if f.Span == nil || len(f.Span.Children) > 0 {
			continue
		}
		if f.Span.Start < 0 || f.Span.End > len(b) || f.Span.End <= f.Span.Start {
			continue
		}
		leafSpans = append(leafSpans, f.Span)
	}
	sort.Slice(leafSpans, func(i, j int) bool {
		if leafSpans[i].Start == leafSpans[j].Start {
			return leafSpans[i].End < leafSpans[j].End
		}
		return leafSpans[i].Start < leafSpans[j].Start
	})

	// Deduplicate / remove contained-within spans (keep outermost if same start).
	{
		deduped := leafSpans[:0:0]
		prev := 0
		for _, sp := range leafSpans {
			if sp.Start < prev {
				continue // contained in previous span, skip
			}
			deduped = append(deduped, sp)
			prev = sp.End
		}
		leafSpans = deduped
	}

	// Fill gaps between leaf spans so every byte has an owner.
	var top []*protocols.Span
	if len(leafSpans) == 0 {
		top = []*protocols.Span{{Name: "data", Start: 0, End: len(b), ColorKey: "meta"}}
	} else {
		top = fillGapsWithMeta(leafSpans, len(b))
	}

	owners := make([]spanOwner, len(b))
	for i := range owners {
		owners[i] = spanOwner{}
	}
	for _, sp := range top {
		k := rangeKey(sp.Start, sp.End)
		for i := sp.Start; i < sp.End && i < len(b); i++ {
			owners[i] = spanOwner{key: k, sp: sp}
		}
	}

	// Build line segments
	var lines [][]segment
	for lineStart := 0; lineStart < len(b); lineStart += bytesPerLine {
		lineEnd := lineStart + bytesPerLine
		if lineEnd > len(b) {
			lineEnd = len(b)
		}

		var segs []segment
		cur := owners[lineStart]
		segStart := lineStart

		flush := func(end int) {
			if end <= segStart {
				return
			}
			n := end - segStart
			segs = append(segs, segment{
				start:   segStart,
				end:     end,
				owner:   cur,
				txt:     protocols.HexText(b[segStart:end]),
				widthPx: n * tokenW,
			})
		}

		for i := lineStart + 1; i < lineEnd; i++ {
			if owners[i].key != cur.key {
				flush(i)
				cur = owners[i]
				segStart = i
			}
		}
		flush(lineEnd)
		lines = append(lines, segs)
	}

	// Render lines
	out := make([][]layout.FlexChild, 0, len(lines))
	for _, segs := range lines {
		line := make([]layout.FlexChild, 0, len(segs))

		for _, s := range segs {
			seg := s
			click := st.click("row2:" + rangeKey(seg.start, seg.end))

			line = append(line, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				cellW := seg.widthPx

				return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					// Process events inside click.Layout.
					rowID := ""
					if seg.owner.key != "" {
						for _, f := range flattenAllWithKeys(st.lastRes.Spans) {
							if rangeKey(f.Span.Start, f.Span.End) == seg.owner.key {
								rowID = f.Key
								break
							}
						}
					}
					st.handleSelectTogglePress("row2:"+rangeKey(seg.start, seg.end), click, seg.owner.key, rowID, seg.owner.sp)
					if click.Hovered() && seg.owner.sp != nil {
						st.hoverSpanKey = seg.owner.key
						st.hoverSpan = seg.owner.sp
						st.hoverFromBytes = true
						// Sync list hover.
						if st.hoverRowID == "" {
							for _, f := range flattenAllWithKeys(st.lastRes.Spans) {
								if rangeKey(f.Span.Start, f.Span.End) == seg.owner.key {
									st.hoverRowID = f.Key
									break
								}
							}
						}
					}

					isSel := seg.owner.key != "" && st.selectedSpanKey == seg.owner.key
					isHover := seg.owner.key != "" && st.hoverSpanKey == seg.owner.key
					bg := colorForSpan(seg.owner.sp, isSel, isHover, st.lastRes.Spans)

					// Build label style (no layout yet).
					lbl := material.Body1(th, seg.txt)
					lbl.TextSize = kit.ThemeSp(th, byteSp)
					lbl.Font.Typeface = st.host.Face
					lbl.MaxLines = 1
					lbl.Color = kit.Tool().Text
					lbl.Font.Weight = font.Medium
					if seg.owner.sp != nil && seg.owner.sp.IsError {
						lbl.Color = kit.Tool().Error
					}

					// Every segment shares the same left-aligned token grid.
					// Centering individual spans shifts bytes at color boundaries
					// because the final token intentionally reserves trailing space.
					txtDims := kit.MeasureLabel(gtx, lbl)
					vPad := gtx.Dp(unit.Dp(2))
					cellH := txtDims.Size.Y + vPad*2

					// Paint bg FIRST — self-contained shape, no clip stack interaction.
					if bg.A != 0 {
						paint.FillShape(gtx.Ops, bg,
							clip.Rect{Max: image.Pt(cellW, cellH)}.Op())
					}

					// Paint text on top — into real ops.
					textOff := op.Offset(image.Pt(0, vPad)).Push(gtx.Ops)
					gtx2 := gtx
					gtx2.Constraints.Min = image.Point{}
					gtx2.Constraints.Max = image.Pt(cellW, txtDims.Size.Y)
					lbl.Layout(gtx2)
					textOff.Pop()

					// Border on top.
					sz := image.Pt(cellW, cellH)
					if isSel {
						ulH := gtx.Dp(unit.Dp(2))
						if ulH < 1 {
							ulH = 1
						}
						ulY := cellH - ulH
						if ulY < 0 {
							ulY = 0
						}
						paint.FillShape(gtx.Ops, kit.WithAlpha(kit.Tool().Text, 200),
							clip.Rect{Min: image.Pt(0, ulY), Max: image.Pt(cellW, ulY+ulH)}.Op())
						drawDottedBorder(gtx, sz, kit.WithAlpha(kit.Tool().Text, 190))
					} else if isHover {
						drawRectBorder(gtx, sz, kit.WithAlpha(kit.Tool().Text, 90), 1)
					}
					return layout.Dimensions{Size: sz}
				})
			}))
		}

		out = append(out, line)
	}

	return out
}
