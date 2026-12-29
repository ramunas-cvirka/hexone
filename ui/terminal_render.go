// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"hexone/ui/kit"
	"image"

	"gioui.org/font"
	"gioui.org/gpu/headless"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"
)

// The revision covers parser changes. Smooth scrolling, selection and font
// changes can all happen independently. Cursor and errors are painted on top.
type terminalRenderKey struct {
	revision                            uint64
	size, cell                          image.Point
	top, offset, rows, cols, scrollback int
	alternate                           bool
	start, end                          terminalPoint
	selected                            bool
	face                                font.Typeface
	fontSize                            unit.Sp
	metric                              unit.Metric
	locale                              system.Locale
	shaper                              *text.Shaper
	palette                             *kit.Palette
}

type terminalRenderCache struct {
	inks     *terminalInks
	cells    []TerminalCell
	key      terminalRenderKey
	repeats  int
	commands op.CallOp
	draws    int
	pixels   paint.ImageOp
	pending  <-chan terminalRaster
	disabled bool
}

type terminalRaster struct {
	key    terminalRenderKey
	pixels paint.ImageOp
}

// Streams and live resizes draw directly. On a repeat, record immutable
// commands so the UI can replay them without touching the parser or shaper.
// Only rasterize a dense, stable grid. A second GPU context is temporary,
// and the retained RGBA image is limited to 16 MiB per visible terminal.
func (c *terminalRenderCache) draw(gtx layout.Context, key terminalRenderKey, draw func(layout.Context) int) {
	if c.key != key {
		c.key = key
		c.repeats = 0
		c.commands = op.CallOp{}
		c.pixels = paint.ImageOp{}
	}
	select {
	case result := <-c.pending:
		c.pending = nil
		if result.pixels.Size().X == 0 {
			c.disabled = true
		} else if result.key == key {
			c.pixels = result.pixels
			c.commands = op.CallOp{}
		}
	default:
	}
	if c.pixels.Size().X > 0 {
		c.pixels.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		return
	}
	c.repeats++
	if c.repeats == 1 {
		draw(gtx)
		return
	}
	if c.commands == (op.CallOp{}) {
		ctx := gtx
		ctx.Ops = new(op.Ops)
		rec := op.Record(ctx.Ops)
		c.draws = draw(ctx)
		c.commands = rec.Stop()
	}
	c.commands.Add(gtx.Ops)
	if c.shouldRasterize() {
		done := make(chan terminalRaster, 1)
		c.pending = done
		// The worker only reads the immutable recording. No extra wake-up is
		// needed: the next frame can use the result if the grid still matches.
		go func(commands op.CallOp) {
			done <- terminalRaster{key: key, pixels: rasterTerminal(key.size, commands)}
		}(c.commands)
	}
}

// A typical ASCII grid needs only a few calls per row after batching.
// Keep the cheaper command cache for those. Promote expensive, stable
// grids (e.g. many colour changes) after several consecutive replays.
func (c *terminalRenderCache) shouldRasterize() bool {
	size := c.key.size
	return c.repeats >= 10 && c.draws >= 320 && c.pending == nil && !c.disabled &&
		size.X <= 4096 && size.Y <= 4096 && size.X*size.Y <= 4<<20
}

// Headless rendering is optional. If the driver cannot provide it, continue
// replaying the normal Gio drawing commands.
func rasterTerminal(size image.Point, commands op.CallOp) paint.ImageOp {
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		return paint.ImageOp{}
	}
	defer win.Release()
	var ops op.Ops
	commands.Add(&ops)
	if err := win.Frame(&ops); err != nil {
		return paint.ImageOp{}
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		return paint.ImageOp{}
	}
	return paint.NewImageOp(img)
}

// Shape each ASCII character separately so ligatures and proportional
// advances cannot move the terminal's fixed columns. Submit a short run
// as one outline rather than painting a separate clip for every glyph.
type terminalASCII struct {
	params text.Parameters
	yOff   int
	glyphs [2][128]text.Glyph
}

func (a *terminalASCII) drawRun(shaper *text.Shaper, gtx layout.Context, row []TerminalCell, pos image.Point, cellW int) int {
	var buf [24]text.Glyph
	run := buf[:0]
	consumed := 0
	first := row[0]
	style := 0
	a.params.Font.Weight = font.Normal
	if first.Bold {
		style = 1
		a.params.Font.Weight = font.Bold
	}
	for i, cell := range row {
		if i == len(buf) || cell.Rune < ' ' || cell.Rune >= 127 ||
			cell.FG != first.FG || cell.BG != first.BG || cell.Bold != first.Bold ||
			terminalGlyphCellWidth(row, i, len(row)) != 1 {
			break
		}
		if cell.Rune == ' ' {
			continue
		}
		g := a.glyphs[style][cell.Rune]
		if g.ID == 0 {
			shaper.LayoutString(a.params, string(cell.Rune))
			var ok bool
			g, ok = shaper.NextGlyph()
			if !ok || g.Flags&text.FlagParagraphBreak != 0 {
				break
			}
			if _, more := shaper.NextGlyph(); more {
				break
			}
			a.glyphs[style][cell.Rune] = g
		}
		if len(run) > 0 && g.Y != run[0].Y {
			break
		}
		g.X += fixed.I(i * cellW)
		run = append(run, g)
		consumed = i + 1
	}
	if len(run) == 0 {
		return 0
	}
	drawTerminalGlyphs(gtx, shaper, run, pos, a.yOff, first.FG)
	return consumed
}
