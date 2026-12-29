// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"hexone/ui/highlight"
	"image/color"
	"math"
	"testing"

	"hexone/fm"
	"hexone/ui/kit"
)

// forEachTheme runs check with the default colours of each theme.
func forEachTheme(t *testing.T, check func(t *testing.T, ui *UI)) {
	t.Helper()
	t.Cleanup(func() { kit.Use(kit.Dark) })
	for _, name := range kit.Names() {
		cfg := fm.DefaultConfig()
		cfg.SetTheme(name)
		ui := NewUI(cfg)
		ui.syncTheme()
		t.Run(name, func(t *testing.T) { check(t, ui) })
	}
}

func wantContrast(t *testing.T, what string, ink, surface color.NRGBA, minimum float64) {
	t.Helper()
	if got := kit.Contrast(kit.Over(surface, ink), surface); got < minimum {
		t.Errorf("%s has contrast %.2f, want at least %.1f", what, got, minimum)
	}
}

func TestFilePaneMarksAreReadableInEveryTheme(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		palette := filePanePaletteFromConfig(ui.fmCfg)
		model := &filePaneModel{}
		for _, name := range []string{"a.go", "a.md", "a.png", "a.mp4", "a.zip", "a.exe", "a.unknown"} {
			wantContrast(t, "the icon of "+name, model.fileIconColor(name), palette.PaneBg, 3)
		}
		wantContrast(t, "a broken file", kit.Colors().Error, palette.PaneBg, 4.5)
		wantContrast(t, "the target of a link", kit.Colors().TextHint, palette.PaneBg, 4.5)
		wantContrast(t, "an inactive tab", tabStripInactiveColor(), palette.PaneBg, 4.5)
		wantContrast(t, "the marks in the path", filePanePathIndicatorColor(palette), palette.CurrentDirBg, 3)
		wantContrast(t, "quiet text in the path", filePanePathMutedColor(palette), palette.CurrentDirBg, 4.5)
	})
}

func TestPopupsAreReadableInEveryTheme(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		theme := ui.filePanePopupTheme()
		surface := kit.Over(filePanePaletteFromConfig(ui.fmCfg).PaneBg, theme.Bg)
		wantContrast(t, "text", theme.Text, surface, 7)
		wantContrast(t, "quiet text", theme.Muted, surface, 4.5)
		wantContrast(t, "the title", theme.Title, surface, 4.5)
		wantContrast(t, "a disabled item", theme.DisabledText, surface, 3)
		wantContrast(t, "the item under the pointer", theme.HoverText, kit.Over(surface, theme.HoverBg), 4.5)
		wantContrast(t, "the chosen item", theme.ActiveText, kit.Over(surface, theme.ActiveBg), 4.5)
	})
}

// Nothing but its colour and a thin line marks the edge of a popup.
func TestPopupsStandOutFromAColouredPane(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		pane := filePanePaletteFromConfig(ui.fmCfg).PaneBg
		if step := math.Abs(kit.Lightness(ui.filePanePopupTheme().Bg) - kit.Lightness(pane)); kit.Lightness(pane) > 20 && step < 5 {
			t.Errorf("the lightness of a popup is only %.1f away from the pane's", step)
		}
	})
}

func TestHelpIsReadableInEveryTheme(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		colors := ui.helpModalColors()
		wantContrast(t, "a key", colors.chipText, kit.Over(colors.popup.Bg, colors.chipBg), 7)
		wantContrast(t, "code", colors.codeText, colors.popup.Bg, 7)
		wantContrast(t, "a heading", colors.headingText, colors.popup.Bg, 7)
		wantContrast(t, "a list mark", colors.bulletText, colors.popup.Bg, 4.5)
	})
}

// The text of the file list must not show through what floats above it.
func TestFloatingSurfacesAreSolidInEveryTheme(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		popup := ui.filePanePopupTheme()
		for what, surface := range map[string]color.NRGBA{
			"a popup": popup.Bg, "the item under the pointer": popup.HoverBg, "the chosen item": popup.ActiveBg,
			"a button in a popup": popup.ButtonBg, "a tooltip": ui.fileViewerTheme().TooltipBg,
			"a find bar": findBarBg(ui.fileViewerTheme()), "a find preview": findPreviewBg(ui.fileViewerTheme()),
		} {
			if surface.A != 255 {
				t.Errorf("%s is see-through: alpha %d", what, surface.A)
			}
		}
	})
}

func TestSettingsCardsAreReadableInEveryTheme(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		for _, kind := range []string{"p1", "p2", "p3", ""} {
			card := viewerSettingsSectionStyleFor(kind)
			wantContrast(t, "the badge of card "+kind, card.BadgeText, card.BadgeFill, 7)
			wantContrast(t, "text on card "+kind, kit.Colors().Text, card.Fill, 7)
			wantContrast(t, "a hint on card "+kind, kit.Colors().TextHint, card.Fill, 4.5)
		}
	})
}

func TestColourPreviewIsReadableInEveryTheme(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		p := filePanePaletteFromConfig(ui.fmCfg)
		for name, row := range map[string]color.NRGBA{
			"normal": p.PaneBg, "hover": p.HoverBg, "popup hover": p.PopupHoverBg,
			"focused": p.SelectedBg, "selected": p.MarkedBg, "focused and selected": p.MarkedSelBg,
		} {
			wantContrast(t, "the label "+name, settingsColorPreviewStateColor(row), row, 4.5)
		}
	})
}

func TestCheckboxesAreReadableInEveryTheme(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		colors := kit.Colors()
		dialog := kit.Over(colors.Window, colors.Dialog)
		for bits := range 8 {
			checked, hovered, focused := bits&1 != 0, bits&2 != 0, bits&4 != 0
			box, _, mark, label, frame, _ := ui.themeCheckboxColors(checked, hovered, focused, true)
			surface := kit.Over(dialog, frame)
			wantContrast(t, "a checkbox label", label, surface, 7)
			if checked {
				wantContrast(t, "a check mark", mark, kit.Over(surface, box), 4.5)
			}
		}
	})
}

func TestViewerTextIsReadableInEveryTheme(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		theme := fileViewerThemeFromConfig(ui.fmCfg)
		for role := highlight.Text; role <= highlight.Error; role++ {
			wantContrast(t, "a syntax colour", highlight.ColorOf(theme.syntaxColors(), role), theme.PanelBg, 4.5)
		}
		wantContrast(t, "an error", theme.Error, theme.PanelBg, 4.5)
		wantContrast(t, "a hint", theme.Hint, theme.PanelBg, 4.5)
		wantContrast(t, "an offset", theme.OffsetText, theme.PanelBg, 4.5)
		wantContrast(t, "the hint of a command", theme.CommandHint, theme.CommandBg, 4.5)
		wantContrast(t, "quiet text", theme.Muted, theme.PanelBg, 4.5)
		wantContrast(t, "quiet history", theme.HistoryMuted, theme.HistoryBg, 4.5)
		wantContrast(t, "a changed byte", theme.ModifiedText, theme.PanelBg, 4.5)
		wantContrast(t, "a warning", theme.StatusWarn, theme.PanelBg, 4.5)
		wantContrast(t, "a failure", theme.StatusError, theme.PanelBg, 4.5)
		wantContrast(t, "a status", theme.StatusAccent, theme.PanelBg, 4.5)
		match, current := fileViewerFindHighlightColors(theme)
		wantContrast(t, "text in a match", theme.Text, kit.Over(theme.PanelBg, match), 4.5)
		wantContrast(t, "text in the current match", theme.Text, kit.Over(theme.PanelBg, current), 4.5)
		if kit.Over(theme.PanelBg, match) == kit.Over(theme.PanelBg, current) {
			t.Error("the current match looks like the others")
		}
	})
}

// Colours that only differ in name do not tell the parts of a program apart.
func TestSyntaxColoursDifferInEveryTheme(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		colors := fileViewerThemeFromConfig(ui.fmCfg).syntaxColors()
		roles := []highlight.Role{highlight.Text, highlight.Comment, highlight.Keyword, highlight.String, highlight.Number, highlight.Function, highlight.Builtin}
		for i, a := range roles {
			for _, b := range roles[i+1:] {
				if d := colorDistance(highlight.ColorOf(colors, a), highlight.ColorOf(colors, b)); d < 30 {
					t.Errorf("roles %d and %d look alike: distance %.0f", a, b, d)
				}
			}
		}
	})
}

func colorDistance(a, b color.NRGBA) float64 {
	dr, dg, db := float64(a.R)-float64(b.R), float64(a.G)-float64(b.G), float64(a.B)-float64(b.B)
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

// The terminal is dark in every theme, and so are its tabs.
func TestTerminalFrameIsReadableInEveryTheme(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		surface := kit.Colors().Terminal.Background
		inks := ui.terminalTabStripInks()
		_, active := ui.tabStripColors(inks, true, false, 0)
		_, idle := ui.tabStripColors(inks, false, false, 0)
		_, button := ui.tabStripButtonColors(inks, true, false)
		hoverBg, hover := ui.tabStripColors(inks, false, true, 0)
		wantContrast(t, "the open terminal's tab", active, surface, 7)
		wantContrast(t, "another terminal's tab", idle, surface, 4.5)
		wantContrast(t, "a tab under the pointer", hover, kit.Over(surface, hoverBg), 4.5)
		wantContrast(t, "a button beside the tabs", button, surface, 3)
		wantContrast(t, "the scrollbar", ui.terminalScrollbarTheme().ScrollThumb, surface, 3)
	})
}

func TestTabsAreReadableInEveryTheme(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		inks := ui.tabStripInks()
		_, active := ui.tabStripColors(inks, true, false, 0)
		hoverBg, hover := ui.tabStripColors(inks, false, true, 0)
		wantContrast(t, "the open tab", active, inks.PaneBg, 7)
		wantContrast(t, "a tab under the pointer", hover, kit.Over(inks.PaneBg, hoverBg), 4.5)
		for _, host := range []string{"alpha", "beta", "gamma", "delta", "web-1", "web-2", "db", "backup", "mail", "build", "edge", "lab"} {
			wantContrast(t, "the mark of "+host, ui.remoteHostAccent(host), inks.PaneBg, 3)
		}
	})
}

func TestFunctionBarIsReadableInEveryTheme(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		colors := kit.Colors()
		bar := kit.Over(colors.Window, colors.Panel)
		label := functionBarLabelColor(true, 0, 0, 0)
		wantContrast(t, "a label", label, bar, 7)
		wantContrast(t, "a key", functionBarKeyTextColor(label), bar, 4.5)
		off := functionBarLabelColor(false, 0, 0, 0)
		wantContrast(t, "a disabled label", off, bar, 3)
		wantContrast(t, "a disabled key", functionBarKeyTextColor(off), bar, 3)
		if kit.Contrast(kit.Over(bar, off), bar) >= kit.Contrast(label, bar)*0.7 {
			t.Error("a disabled label looks like one that works")
		}
	})
}

// A rule for names may have been written while the pane was dark.
func TestColouredNamesAreReadableInEveryTheme(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		palette := filePanePaletteFromConfig(ui.fmCfg)
		for _, hex := range []string{"#FFFFFF", "#90BCFF", "#A8E2AC", "#F0D37C", "#FF9A9A"} {
			visual := parseFilePaneFilenameVisual(hex, "", palette)
			wantContrast(t, "a name in "+hex, visual.color, palette.PaneBg, 4.5)
			if want := parseConfigColorHexFallback(hex, ""); kit.Colors() == kit.Named(kit.Dark) && visual.color != want {
				t.Errorf("%s is drawn as %v", hex, visual.color)
			}
		}
	})
}

// The pane that is not in use is dimmed. A light one is not drained of its
// colour by that, and a darker one does not become the livelier of the two.
func TestInactivePaneIsDimmed(t *testing.T) {
	forEachTheme(t, func(t *testing.T, ui *UI) {
		ui.fmCfg.General.DimInactivePanes = true
		palette := filePanePaletteFromConfig(ui.fmCfg)
		shade := filePaneInactiveShadeColor(ui.fmCfg, palette.PaneBg)
		bg, ink := kit.Over(palette.PaneBg, shade), kit.Over(palette.PaneFg, shade)
		wantContrast(t, "a file name", ink, bg, 4.5)
		was, is := int(palette.PaneBg.R)-int(palette.PaneBg.B), int(bg.R)-int(bg.B)
		if is > was || (kit.Colors() == kit.Named(kit.Light) && is < was*3/4) {
			t.Errorf("the pane goes from %v to %v", palette.PaneBg, bg)
		}
	})
}
