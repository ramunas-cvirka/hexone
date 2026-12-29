// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"testing"

	"gioui.org/font"
	"gioui.org/text"
	"golang.org/x/image/math/fixed"

	resources "hexone"
	"hexone/fm"
)

// Folder names and many labels are bold. A symbol that the chosen font lacks
// must come from another bundled font in either weight, not show as a box.
func TestSymbolsAreDrawnInEveryFontAndWeight(t *testing.T) {
	const symbols = "▾▴▼▲▸⇱⇲⇞⇟⏎★☆⚠➜◦▧✓•›●○→←↑↓…·"
	for _, family := range resources.BundledFontFamilies() {
		cfg := fm.DefaultConfig()
		cfg.Interface.Typeface, cfg.General.Typeface = family.Name, family.Name
		cfg.CurrentDir.Typeface, cfg.Tabs.Typeface = family.Name, family.Name
		ui := NewUI(cfg)
		th := ui.NewTheme()
		for _, face := range []font.Font{regular(ui.interfaceTypeface()), bold(ui.interfaceTypeface()), regular(ui.mainTypeface()), bold(ui.mainTypeface())} {
			missing := ""
			for _, symbol := range symbols {
				th.Shaper.LayoutString(text.Parameters{Font: face, PxPerEm: fixed.I(14), MaxWidth: 1000}, string(symbol))
				if glyph, ok := th.Shaper.NextGlyph(); !ok || uint32(glyph.ID) == 0 {
					missing += string(symbol)
				}
			}
			if missing != "" {
				t.Errorf("%s, weight %v: not drawn: %s", face.Typeface, face.Weight, missing)
			}
		}
	}
}
