// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	resources "hexone"
	"hexone/fm"
	"reflect"
	"testing"

	"gioui.org/font"
	"gioui.org/text"
	"golang.org/x/image/math/fixed"
)

func TestBundledFontsLoadOnDemand(t *testing.T) {
	cfg := fm.DefaultConfig()
	cfg.CurrentDir.Typeface = resources.BundledFontFamilyJetBrainsMonoNerdFontMono
	cfg.Terminal.Typeface = resources.BundledFontFamilyHackNerdFontMono
	ui := NewUI(cfg)
	defer ui.Close()
	th := ui.NewTheme()
	f := ui.fonts
	if len(f.faces) != 5 {
		t.Fatalf("startup loaded %d faces, want 5", len(f.faces))
	}
	fallback := bold(resources.BundledFontFamilyIosevkaNerdFontMono)
	for _, face := range []font.Font{regular(ui.mainTypeface()), bold(ui.mainTypeface()), regular(ui.tabStripTypeface()), regular(ui.currentDirTypeface()), fallback} {
		if f.faces[face].data == nil {
			t.Fatalf("missing startup face %v", face)
		}
	}
	original := th.Shaper
	first := f.faces[regular(ui.mainTypeface())]
	ui.syncThemeRuntime(th)
	if th.Shaper != original {
		t.Fatal("unchanged frame rebuilt the shaper")
	}
	preview := f.previewShaper()
	if preview == th.Shaper || len(f.faces) != 5 {
		t.Fatal("preview modified the main collection")
	}
	for _, family := range resources.BundledFontFamilies() {
		preview.LayoutString(text.Parameters{Font: regular(font.Typeface(family.Name)), PxPerEm: fixed.I(16), MaxWidth: 128}, family.Label)
		glyph, ok := preview.NextGlyph()
		if !ok || glyph.ID == 0 {
			t.Fatalf("missing preview glyph for %s", family.Name)
		}
	}
	f.ensure(th, regular(ui.terminalBaseTypeface()), bold(ui.terminalBaseTypeface()))
	if len(f.faces) != 7 || th.Shaper == original || first != f.faces[regular(ui.mainTypeface())] {
		t.Fatal("adding the terminal should reuse the parsed pane font")
	}
	previous := th.Shaper
	cfg.General.Typeface = cfg.Terminal.Typeface
	ui.typeface = font.Typeface(cfg.General.Typeface)
	cfg.Interface.Typeface = cfg.General.Typeface
	ui.syncThemeRuntime(th)
	if th.Shaper == previous || th.Face != font.Typeface(cfg.General.Typeface) || len(f.faces) != 5 {
		t.Fatal("runtime font selection did not replace obsolete faces")
	}
}

func TestTerminalFontFallbackCoverage(t *testing.T) {
	cfg := fm.DefaultConfig()
	cfg.Tabs.Typeface = cfg.General.Typeface
	cfg.CurrentDir.Typeface = cfg.General.Typeface
	ui := NewUI(cfg)
	defer ui.Close()
	th := ui.NewTheme()
	initial := th.Shaper
	f := ui.fonts
	f.ensureTerminalFallbacks(th, []TerminalCell{{Rune: 'A'}, {Rune: '\ue0b0'}, {Rune: 'λ', Bold: true}})
	if th.Shaper != initial || len(f.faces) != 4 {
		t.Fatal("ordinary prompt should not parse additional faces")
	}
	// Georgian letter On is present in Hack, but absent from the bundled FiraCode.
	f.ensureTerminalFallbacks(th, []TerminalCell{{Rune: 'ო'}, {Rune: 'ო', Bold: true}})
	for _, key := range []font.Font{regular(resources.BundledFontFamilyHackNerdFontMono), bold(resources.BundledFontFamilyHackNerdFontMono)} {
		face := f.faces[key].data
		if face == nil {
			t.Fatalf("missing fallback %v", key)
		}
		if _, ok := face.Cmap.Lookup('ო'); !ok {
			t.Fatal("loaded fallback does not cover requested symbol")
		}
	}
	if len(f.faces) != 6 {
		t.Fatalf("parsed unrelated families: %v", f.faces)
	}
	next := th.Shaper
	f.ensureTerminalFallbacks(th, []TerminalCell{{Rune: 'ო'}, {Rune: 'ო', Bold: true}})
	if th.Shaper != next {
		t.Fatal("repeat fallback rebuilt the font collection")
	}
}

func BenchmarkStartupFonts(b *testing.B) {
	for _, mode := range []string{"Default", "Single", "All"} {
		b.Run(mode, func(b *testing.B) {
			cfg := fm.DefaultConfig()
			if mode == "Single" {
				cfg.CurrentDir.Typeface = cfg.General.Typeface
				cfg.Tabs.Typeface = cfg.General.Typeface
			}
			ui := NewUI(cfg)
			defer ui.Close()
			b.ReportAllocs()
			for b.Loop() {
				if mode == "All" {
					f := bundledFonts{faces: make(map[font.Font]bundledFace)}
					for _, family := range resources.BundledFontFamilies() {
						name := font.Typeface(family.Name)
						f.add(regular(name), bold(name))
					}
					f.shaper()
				} else {
					ui.NewTheme()
				}
			}
		})
	}
}

// Loading a second tab face just for the viewer markers adds tens of MB
// for Iosevka. Verify that font updates keep the regular outlines equivalent.
func TestViewerTabMarkerWeights(t *testing.T) {
	for _, family := range resources.BundledFontFamilies() {
		normal := parseBundledFace(family.RegularPath).Face()
		heavy := parseBundledFace(family.BoldPath).Face()
		for _, r := range "░█" {
			a, okA := normal.NominalGlyph(r)
			b, okB := heavy.NominalGlyph(r)
			if !okA || !okB || normal.HorizontalAdvance(a) != heavy.HorizontalAdvance(b) || !reflect.DeepEqual(normal.GlyphData(a), heavy.GlyphData(b)) {
				t.Fatalf("%s: different regular and bold markers for %q", family.Name, r)
			}
		}
	}
}
