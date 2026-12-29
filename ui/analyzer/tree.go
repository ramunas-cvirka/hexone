// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"image/color"
	"sort"
	"strconv"
	"strings"

	"hexone/protocols"
	"hexone/ui/kit"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

func leafRows(st *View) []flatSpan {
	if st == nil {
		return nil
	}
	flat := flattenAllWithKeys(st.lastRes.Spans)
	sort.Slice(flat, func(i, j int) bool {
		if flat[i].Span.Start == flat[j].Span.Start {
			if flat[i].Span.End == flat[j].Span.End {
				return flat[i].Key < flat[j].Key
			}
			return flat[i].Span.End < flat[j].Span.End
		}
		return flat[i].Span.Start < flat[j].Span.Start
	})
	filtered := flat[:0:0]
	for _, f := range flat {
		if f.Span != nil && len(f.Span.Children) == 0 {
			filtered = append(filtered, f)
		}
	}
	return filtered
}

type treeRow struct {
	Span         *protocols.Span
	Key          string
	Last         bool
	AncestorLast []bool
	Container    bool
}

func treeRows(st *View) []treeRow {
	if st == nil {
		return nil
	}
	var rows []treeRow
	var walk func(spans []*protocols.Span, path string, ancestorLast []bool)
	walk = func(spans []*protocols.Span, path string, ancestorLast []bool) {
		for i, sp := range spans {
			if sp == nil {
				continue
			}
			last := true
			for j := i + 1; j < len(spans); j++ {
				if spans[j] != nil {
					last = false
					break
				}
			}
			key := path + strconv.Itoa(i) + "/" + sp.Name + ":" + rangeKey(sp.Start, sp.End)
			rows = append(rows, treeRow{
				Span:         sp,
				Key:          key,
				Last:         last,
				AncestorLast: append([]bool(nil), ancestorLast...),
				Container:    len(sp.Children) > 0,
			})
			if len(sp.Children) > 0 {
				nextAncestors := append(append([]bool(nil), ancestorLast...), last)
				walk(sp.Children, key+"/", nextAncestors)
			}
		}
	}
	walk(st.lastRes.Spans, "", nil)
	return rows
}

func fieldCount(st *View) string {
	n := len(leafRows(st))
	if n == 1 {
		return "1 FIELD"
	}
	return strconv.Itoa(n) + " FIELDS"
}

func emptyTree(th *material.Theme, gtx layout.Context, st *View) layout.Dimensions {
	return fillBody(gtx, kit.Tool().Surface, func(gtx layout.Context) layout.Dimensions {
		return minHeight(gtx, gtx.Dp(unit.Dp(34)), func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body1(th, "│\n└─── no decoded fields yet")
				lbl.Font.Typeface = st.host.Face
				lbl.TextSize = kit.ThemeSp(th, 11)
				lbl.Color = kit.Tool().Hint
				lbl.MaxLines = 2
				return lbl.Layout(gtx)
			})
		})
	})
}

func layoutTreeRow(th *material.Theme, gtx layout.Context, st *View, it treeRow) layout.Dimensions {
	rowID := it.Key
	spanKey := rangeKey(it.Span.Start, it.Span.End)

	return fillBody(gtx, kit.Tool().Surface, func(gtx layout.Context) layout.Dimensions {
		render := func(gtx layout.Context) layout.Dimensions {
			click := st.click("row3:" + rowID)
			if !it.Container {
				st.handleSelectTogglePress("row3:"+rowID, click, spanKey, rowID, it.Span)
				if click.Hovered() {
					st.hoverRowID = rowID
					st.hoverSpanKey = spanKey
					st.hoverSpan = it.Span
					st.hoverFromBytes = false
				}
			}

			isSel := st.selectedRowID != "" && rowID == st.selectedRowID
			isHover := st.hoverRowID != "" && rowID == st.hoverRowID
			bg := color.NRGBA{A: 0}
			if isSel {
				bg = kit.Tool().Selected
			} else if isHover {
				bg = kit.Tool().Hover
			}

			var connector strings.Builder
			for _, ancestorLast := range it.AncestorLast {
				if ancestorLast {
					connector.WriteString("   ")
				} else {
					connector.WriteString("│  ")
				}
			}
			if it.Last {
				connector.WriteString("└")
			} else {
				connector.WriteString("├")
			}
			switch {
			case it.Container:
				connector.WriteString("──┬─")
			case it.Span.IsError:
				connector.WriteString("──×─")
			default:
				connector.WriteString("────")
			}

			line := connector.String() + formatListOffset(it.Span.Start)
			if it.Span.Value != "" {
				line += "  " + it.Span.Value
			}
			line += "  " + it.Span.Name

			return kit.Fill(gtx, bg, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(13), Right: unit.Dp(10), Top: unit.Dp(1), Bottom: unit.Dp(1)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body2(th, line)
					lbl.Font.Typeface = st.host.Face
					lbl.TextSize = kit.ThemeSp(th, 11)
					lbl.Color = colorForSpanText(it.Span, st.lastRes.Spans, kit.Over(kit.Tool().Surface, bg))
					if it.Container && !it.Span.IsError {
						lbl.Color = kit.Tool().Accent
					}
					lbl.MaxLines = 1
					lbl.Font.Weight = font.Medium
					if it.Container {
						lbl.Font.Weight = font.SemiBold
					}
					return lbl.Layout(gtx)
				})
			})
		}
		if it.Container {
			return render(gtx)
		}
		return st.click("row3:"+rowID).Layout(gtx, render)
	})
}
