// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

//go:build uiverify

package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font/gofont"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"hexone/fm"
)

// Use a fixed framebuffer so resize measures layout and drawing, not GPU setup.
// The terminal is populated but never starts a shell.
func BenchmarkTerminalFrames(b *testing.B) {
	for _, mode := range []string{"Grid", "Pointer", "Output", "Resize", "Intermittent", "Log", "Color"} {
		b.Run(mode, func(b *testing.B) {
			size := image.Pt(2880, 1800)
			if mode == "Grid" {
				size = image.Pt(2400, 720)
			}
			win, err := headless.NewWindow(size.X, size.Y)
			if err != nil {
				b.Fatal(err)
			}
			defer win.Release()
			cfg := fm.DefaultConfig()
			cfg.Terminal.HeightRows = 30
			ui := NewUI(cfg)
			defer ui.Close()
			s := benchmarkTerminalSession()
			var lines [300][]byte
			if mode == "Log" {
				for i := range lines {
					lines[i] = []byte(fmt.Sprintf("\x1b[32m%04d\x1b[0m  %08x /source/tests/package-%d/fixture-%08x.go  %d files checked in %d ms\r\n", i, i*12731, i%33, i*7547, i*7, i%500))
					if i < 40 {
						s.writeOutput(lines[i])
					}
				}
			}
			if mode == "Color" {
				line := strings.Repeat("\x1b[32mab\x1b[34mcd\x1b[36mef\x1b[0m", 16) + "\r\n"
				s.writeOutput([]byte(strings.Repeat(line, 40)))
			}
			s.setActive(true)
			s.startAttempted = true
			ui.terminal = s
			th := material.NewTheme()
			th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
			var ops op.Ops
			var router input.Router
			frame := func(i int) {
				ops.Reset()
				bounds := size
				if mode == "Resize" {
					bounds.X -= 32 * (i % 8)
				}
				gtx := layout.Context{Ops: &ops, Source: router.Source(), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(bounds)}
				if mode == "Grid" {
					ui.drawTerminalGrid(th, gtx, s, 12, 24, true)
				} else {
					if mode == "Pointer" || mode == "Intermittent" || mode == "Color" {
						router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(100+i%300), 180)})
					}
					if mode == "Output" || mode == "Intermittent" && i%60 == 0 {
						s.writeOutput([]byte(terminalBenchLine))
					}
					if mode == "Log" {
						s.writeOutput(lines[(i+40)%len(lines)])
					}
					ui.Layout(th, gtx)
					router.Frame(&ops)
				}
				if err := win.Frame(&ops); err != nil {
					b.Fatal(err)
				}
			}
			for i := range 20 {
				frame(i)
			}
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				frame(i)
				i++
			}
		})
	}
}
