// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"image/color"
	"strconv"

	"hexone/protocols"
	"hexone/ui/kit"
)

type flatSpan struct {
	Span  *protocols.Span
	Depth int
	Key   string
}

func flattenAllWithKeys(spans []*protocols.Span) []flatSpan {
	var out []flatSpan
	var walk func(list []*protocols.Span, depth int, path string)
	walk = func(list []*protocols.Span, depth int, path string) {
		for i, sp := range list {
			if sp == nil {
				continue
			}
			k := path + strconv.Itoa(i) + "/" + sp.Name + ":" + rangeKey(sp.Start, sp.End)
			out = append(out, flatSpan{Span: sp, Depth: depth, Key: k})
			if len(sp.Children) > 0 {
				walk(sp.Children, depth+1, k+"/")
			}
		}
	}
	walk(spans, 0, "")
	return out
}

func fillGapsWithMeta(spans []*protocols.Span, total int) []*protocols.Span {
	var out []*protocols.Span
	prev := 0
	for _, sp := range spans {
		if sp.Start > prev {
			out = append(out, &protocols.Span{
				Name:     "gap",
				Start:    prev,
				End:      sp.Start,
				ColorKey: "meta",
				Desc:     "unparsed bytes",
			})
		}
		out = append(out, sp)
		if sp.End > prev {
			prev = sp.End
		}
	}
	if prev < total {
		out = append(out, &protocols.Span{
			Name:     "gap",
			Start:    prev,
			End:      total,
			ColorKey: "meta",
			Desc:     "unparsed bytes",
		})
	}
	return out
}

func findSpanByKey(spans []*protocols.Span, key string) *protocols.Span {
	var walk func(list []*protocols.Span) *protocols.Span
	walk = func(list []*protocols.Span) *protocols.Span {
		for _, sp := range list {
			if sp == nil {
				continue
			}
			if rangeKey(sp.Start, sp.End) == key {
				return sp
			}
			if len(sp.Children) > 0 {
				if got := walk(sp.Children); got != nil {
					return got
				}
			}
		}
		return nil
	}
	return walk(spans)
}

func rangeKey(s, e int) string { return strconv.Itoa(s) + ":" + strconv.Itoa(e) }

func formatRange(s, e int) string { return "[" + strconv.Itoa(s) + ".." + strconv.Itoa(e) + "]" }

func formatListOffset(v int) string {
	return "[" + strconv.Itoa(v) + "]"
}

// spanPalette: a set of distinct colors, each with a see-through fill for the
// bytes and a text color. colorForSpanText fits the text to the surface.
var spanPaletteBg = []color.NRGBA{
	{R: 74, G: 114, B: 191, A: 84},  // 0 cobalt    (header)
	{R: 186, G: 150, B: 68, A: 90},  // 1 amber     (len)
	{R: 118, G: 148, B: 48, A: 92},  // 2 lime      (id)
	{R: 170, G: 82, B: 136, A: 92},  // 3 rose      (crc)
	{R: 110, G: 88, B: 170, A: 92},  // 4 violet    (tail)
	{R: 166, G: 108, B: 58, A: 94},  // 5 copper    (serial)
	{R: 72, G: 136, B: 156, A: 82},  // 6 teal
	{R: 124, G: 148, B: 72, A: 82},  // 7 olive
	{R: 226, G: 92, B: 92, A: 92},   // 8 red       (error)
	{R: 86, G: 158, B: 176, A: 82},  // 9 aqua
	{R: 194, G: 128, B: 88, A: 82},  // 10 clay
	{R: 108, G: 140, B: 194, A: 82}, // 11 steel
	{R: 170, G: 136, B: 74, A: 82},  // 12 brass
	{R: 76, G: 150, B: 126, A: 82},  // 13 sea
	{R: 156, G: 102, B: 138, A: 82}, // 14 mauve
	{R: 132, G: 138, B: 150, A: 52}, // 15 slate    (meta/gap)
}

var spanPaletteTxt = []color.NRGBA{
	{R: 144, G: 188, B: 255, A: 255}, // 0 cobalt
	{R: 244, G: 214, B: 132, A: 255}, // 1 amber
	{R: 214, G: 238, B: 136, A: 255}, // 2 lime
	{R: 246, G: 164, B: 214, A: 255}, // 3 rose
	{R: 194, G: 176, B: 255, A: 255}, // 4 violet
	{R: 247, G: 196, B: 138, A: 255}, // 5 copper
	{R: 154, G: 220, B: 236, A: 255}, // 6 teal
	{R: 208, G: 226, B: 144, A: 255}, // 7 olive
	{R: 255, G: 132, B: 132, A: 255}, // 8 red
	{R: 164, G: 230, B: 244, A: 255}, // 9 aqua
	{R: 244, G: 194, B: 156, A: 255}, // 10 clay
	{R: 176, G: 206, B: 255, A: 255}, // 11 steel
	{R: 232, G: 202, B: 132, A: 255}, // 12 brass
	{R: 150, G: 222, B: 192, A: 255}, // 13 sea
	{R: 228, G: 178, B: 216, A: 255}, // 14 mauve
	{R: 168, G: 214, B: 236, A: 255}, // 15 slate
}

// payloadShade*: two alternating accents for generic payload/meta fields.
var payloadShadeBg = []color.NRGBA{
	{R: 52, G: 82, B: 126, A: 78},
	{R: 66, G: 112, B: 94, A: 78},
}

var payloadShadeTxt = []color.NRGBA{
	{R: 164, G: 208, B: 255, A: 255},
	{R: 176, G: 236, B: 204, A: 255},
}

// paletteIndexForSpan returns a stable palette index for a span.
func paletteIndexForSpan(sp *protocols.Span) int {
	if sp == nil {
		return 15
	}
	switch sp.ColorKey {
	case "header":
		return 0
	case "len":
		return 1
	case "id":
		return 2
	case "crc":
		return 3
	case "tail":
		return 4
	case "serial":
		return 5
	case "error":
		return 8
	case "meta":
		if isNeutralMetaSpan(sp) {
			return 15
		}
	}
	// Hash fields into slots 6..14 (avoid 0-5 reserved, 15=meta).
	// Use start+end to distinguish adjacent single-byte fields.
	h := (sp.Start*11 + sp.End*7) % 9
	return 6 + h
}

func isNeutralMetaSpan(sp *protocols.Span) bool {
	if sp == nil {
		return true
	}
	switch sp.Name {
	case "gap", "data", "align":
		return true
	}
	return sp.Desc == "unparsed bytes"
}

func payloadShadeIndex(sp *protocols.Span, roots []*protocols.Span) int {
	if sp == nil || len(payloadShadeBg) == 0 {
		return 0
	}
	if len(payloadShadeBg) == 1 {
		return 0
	}

	idx := 0
	for _, item := range flattenAllWithKeys(roots) {
		cur := item.Span
		if cur == nil || len(cur.Children) > 0 {
			continue
		}
		if cur.ColorKey != "meta" || isNeutralMetaSpan(cur) {
			continue
		}
		if cur.Start == sp.Start && cur.End == sp.End && cur.Name == sp.Name {
			return idx % len(payloadShadeBg)
		}
		idx++
	}

	return 0
}

func colorForSpan(sp *protocols.Span, selected, hovered bool, roots []*protocols.Span) color.NRGBA {
	if sp != nil && sp.IsError {
		c := kit.WithAlpha(kit.Tool().Error, 90)
		if hovered {
			c.A = uint8(min(int(c.A)+25, 255))
		}
		if selected {
			c.A = uint8(min(int(c.A)+45, 255))
		}
		return c
	}
	var base color.NRGBA
	if sp != nil && sp.ColorKey == "meta" && !isNeutralMetaSpan(sp) {
		base = payloadShadeBg[payloadShadeIndex(sp, roots)]
	} else {
		idx := paletteIndexForSpan(sp)
		base = spanPaletteBg[idx]
	}
	if hovered {
		base.A = uint8(min(int(base.A)+25, 255))
	}
	if selected {
		base.A = uint8(min(int(base.A)+45, 255))
	}
	return base
}

// colorForSpanText returns the text color for a span on the given surface.
func colorForSpanText(sp *protocols.Span, roots []*protocols.Span, surface color.NRGBA) color.NRGBA {
	ink := kit.Tool().Text
	switch {
	case sp == nil:
	case sp.IsError:
		ink = kit.Tool().Error
	case sp.ColorKey == "meta" && !isNeutralMetaSpan(sp):
		ink = payloadShadeTxt[payloadShadeIndex(sp, roots)]
	default:
		ink = spanPaletteTxt[paletteIndexForSpan(sp)]
	}
	return kit.Readable(ink, surface, 4.5)
}
