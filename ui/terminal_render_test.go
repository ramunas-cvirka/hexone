// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
)

func TestTerminalRenderCacheRejectsStaleRaster(t *testing.T) {
	var ops op.Ops
	ctx := layout.Context{Ops: &ops}
	old := terminalRenderKey{size: image.Pt(100, 50), revision: 1}
	next := old
	next.revision++
	done := make(chan terminalRaster, 1)
	cache := terminalRenderCache{key: old, pending: done}
	done <- terminalRaster{key: old, pixels: paint.NewImageOp(image.NewRGBA(image.Rectangle{Max: old.size}))}
	draws := 0
	draw := func(layout.Context) int { draws++; return 1 }
	cache.draw(ctx, next, draw)
	if draws != 1 || cache.pixels.Size().X != 0 || cache.pending != nil {
		t.Fatal("did not discard obsolete image")
	}
	cache.draw(ctx, next, draw)
	cache.draw(ctx, next, draw)
	if draws != 2 {
		t.Fatalf("expected direct draw, recording, replay: %d draws", draws)
	}
	// A driver failure keeps the recording usable.
	done <- terminalRaster{key: next}
	cache.pending = done
	cache.draw(ctx, next, draw)
	if !cache.disabled || draws != 2 {
		t.Fatal("lost drawing commands after offscreen render failure")
	}
}

func TestTerminalRasterBudget(t *testing.T) {
	c := terminalRenderCache{repeats: 20, draws: 1000}
	c.key.size = image.Pt(2880, 720)
	if !c.shouldRasterize() {
		t.Fatal("dense stable terminal should use a raster")
	}
	c.key.size = image.Pt(3840, 1800)
	if c.shouldRasterize() {
		t.Fatal("raster exceeds byte budget")
	}
	c.key.size = image.Pt(2880, 720)
	c.draws = 50
	if c.shouldRasterize() {
		t.Fatal("sparse grid should keep its drawing commands")
	}
}
