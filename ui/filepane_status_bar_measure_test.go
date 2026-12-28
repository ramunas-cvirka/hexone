// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	resources "hexone"
	"runtime"
	"testing"
	"time"

	"hexone/filesys"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/text"
	"gioui.org/widget/material"
)

// Text layout costs about 100 KB of garbage per name. Laying out every name of
// two 3,000-file panes made up 70% of what the app allocated while starting.
func TestStatusBarMeasuresLargeListingCheaply(t *testing.T) {
	ui := NewUI(nil)
	th := ui.NewTheme()
	gtx := statusBarTestContext(time.Unix(1700000000, 0))
	entries := make([]filesys.Entry, 5000)
	for i := range entries {
		entries[i] = filesys.Entry{Name: fmt.Sprintf("file_%05d.go", i), Kind: filesys.EntryFile}
	}
	ui.filePaneStatusBarMeasure(th, gtx, testStatusPane(entries[:1], 0)) // load the font

	pane := testStatusPane(entries, 0)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	state := ui.filePaneStatusBarMeasure(th, gtx, pane)
	runtime.ReadMemStats(&after)

	if want := ui.measureFilePaneStatusBarTextWidth(th, gtx, entries[0].Name); state.widths.namePx != want {
		t.Fatalf("namePx = %d, want %d", state.widths.namePx, want)
	}
	if got := after.TotalAlloc - before.TotalAlloc; got > 8<<20 {
		t.Fatalf("measuring 5,000 names allocated %d MB, want at most 8 MB", got>>20)
	}
}

func TestBriefModeMeasuresLargeListingCheaply(t *testing.T) {
	ui := NewUI(nil)
	th := ui.NewTheme()
	gtx := statusBarTestContext(time.Unix(1700000000, 0))
	entries := make([]filesys.Entry, 5000)
	for i := range entries {
		name := fmt.Sprintf("file_%05d.go", i)
		entries[i] = filesys.Entry{Name: name, DisplayName: name, Kind: filesys.EntryFile}
	}
	style := filePaneTextMeasureKey{typeface: ui.mainTypeface(), textSize: 13, pxPerDp: 1, pxPerSp: 1}
	filePaneTableTextMeasure(th, gtx, style)("load the font")

	model := testStatusPane(entries, 0).model
	model.setTextMeasurerForStyle(style, filePaneTableTextMeasure(th, gtx, style))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	width := model.BriefColumnTextWidthPx()
	runtime.ReadMemStats(&after)
	if want := filePaneTableTextMeasure(th, gtx, style)(entries[0].Name); width != want {
		t.Fatalf("column width = %d, want %d", width, want)
	}
	if got := after.TotalAlloc - before.TotalAlloc; got > 8<<20 {
		t.Fatalf("measuring 5,000 names allocated %d MB, want at most 8 MB", got>>20)
	}
}

// The shortcut must agree with real layout for every bundled font, including
// ligatures, and leave anything it cannot be sure of to real layout.
func TestStatusBarNameWidthsMatchLayout(t *testing.T) {
	names := []string{
		"a", "file.txt", "www.->==!=fi.ffl", "a b  c.txt", "trailing ", " leading",
		"ąžuolas.txt", "a\u0328z\u030c.txt", "日本語ファイル.txt", "👩‍👩‍👧 family.png",
		"\uf07b folder", "tab\there", "zero\u200bwidth", "~!@#$%^&()_+`-={}[];',.",
	}
	for _, family := range resources.BundledFontFamilies() {
		t.Run(family.Name, func(t *testing.T) {
			ui := NewUI(nil)
			ui.typeface = font.Typeface(family.Name)
			th := ui.NewTheme()
			for _, scale := range []float32{1, 1.25, 2} {
				gtx := statusBarTestContext(time.Unix(1700000000, 0))
				gtx.Metric.PxPerDp, gtx.Metric.PxPerSp = scale, scale
				measure := ui.filePaneStatusBarNameMeasure(th, gtx)
				for _, name := range names {
					if got, want := measure(name), ui.measureFilePaneStatusBarTextWidth(th, gtx, name); got != want {
						t.Errorf("scale %v: width of %q = %d, want %d", scale, name, got, want)
					}
				}
				style := filePaneTextMeasureKey{typeface: ui.typeface, textSize: 13, pxPerDp: scale, pxPerSp: scale}
				measure = filePaneTableTextMeasure(th, gtx, style)
				for _, name := range names {
					// A fresh measurer has no width to reuse yet.
					if got, want := measure(name), filePaneTableTextMeasure(th, gtx, style)(name); got != want {
						t.Errorf("scale %v: brief width of %q = %d, want %d", scale, name, got, want)
					}
				}
			}
		})
	}
}

// A theme without the bundled fonts falls back to whatever the system has,
// which on Linux is often proportional.
func TestNameWidthsMatchLayoutWithoutBundledFonts(t *testing.T) {
	ui := NewUI(nil)
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Regular()))
	gtx := statusBarTestContext(time.Unix(1700000000, 0))
	style := filePaneTextMeasureKey{typeface: ui.mainTypeface(), textSize: 13, pxPerDp: 1, pxPerSp: 1}
	bar := ui.filePaneStatusBarNameMeasure(th, gtx)
	brief := filePaneTableTextMeasure(th, gtx, style)
	for _, name := range []string{"illicit.li", "WWWWWW.MMM", "photos.rar"} {
		if got, want := bar(name), ui.measureFilePaneStatusBarTextWidth(th, gtx, name); got != want {
			t.Errorf("status bar width of %q = %d, want %d", name, got, want)
		}
		if got, want := brief(name), filePaneTableTextMeasure(th, gtx, style)(name); got != want {
			t.Errorf("brief width of %q = %d, want %d", name, got, want)
		}
	}
}
