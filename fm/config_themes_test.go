// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package fm

import (
	"image/color"
	"math"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestDarkThemeIsTheDefault(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Colors.Theme != "" {
		t.Errorf("default theme is stored as %q", cfg.Colors.Theme)
	}
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "theme:") {
		t.Error("a config with the default theme mentions it")
	}
	want := *cfg
	cfg.ResetThemeColors()
	if got := cfg.themeColors(); len(got) != len(want.themeColors()) {
		t.Fatal("themes have different colours")
	}
	for i, slot := range cfg.themeColors() {
		if *slot != *want.themeColors()[i] {
			t.Errorf("colour %d is %q after a reset, %q by default", i, *slot, *want.themeColors()[i])
		}
	}
}

func TestUnknownThemeIsDark(t *testing.T) {
	for _, raw := range []string{"", "dark", " Dark ", "solarized"} {
		if got := NormalizeTheme(raw); got != "" {
			t.Errorf("NormalizeTheme(%q) = %q", raw, got)
		}
	}
	if got := NormalizeTheme(" Medium"); got != ThemeMedium {
		t.Errorf("NormalizeTheme(Medium) = %q", got)
	}
	if got := NormalizeTheme("LIGHT"); got != ThemeLight {
		t.Errorf("NormalizeTheme(LIGHT) = %q", got)
	}
}

func TestSetThemeReplacesOnlyColoursTheUserLeftAlone(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Colors.CurrentDirBg = "#123456"
	cfg.Viewer.Text = "#ABCDEF"
	cfg.SetTheme(ThemeMedium)

	medium := DefaultConfig()
	medium.Colors.Theme = ThemeMedium
	medium.ResetThemeColors()
	if cfg.Colors.FilePaneBackground != medium.Colors.FilePaneBackground || cfg.Viewer.Background != medium.Viewer.Background {
		t.Errorf("default colours did not follow the theme: pane %s, viewer %s", cfg.Colors.FilePaneBackground, cfg.Viewer.Background)
	}
	if cfg.Colors.CurrentDirBg != "#123456" || cfg.Viewer.Text != "#ABCDEF" {
		t.Errorf("own colours were replaced: %s, %s", cfg.Colors.CurrentDirBg, cfg.Viewer.Text)
	}
	if !cfg.HasOwnColors() {
		t.Error("own colours are not reported")
	}

	cfg.SetTheme(ThemeDark)
	want := DefaultConfig()
	want.Colors.CurrentDirBg = "#123456"
	want.Viewer.Text = "#ABCDEF"
	for i, slot := range cfg.themeColors() {
		if *slot != *want.themeColors()[i] {
			t.Errorf("colour %d is %s after going back, want %s", i, *slot, *want.themeColors()[i])
		}
	}
	cfg.ResetThemeColors()
	if cfg.HasOwnColors() {
		t.Error("own colours are left after a reset")
	}
}

func TestRecentFilesStandOutInTheThemeAndOwnRulesStay(t *testing.T) {
	cfg := DefaultConfig()
	dark := cfg.Colors.Filenames.AgeRules[0].Text
	cfg.Colors.Filenames.AgeRules = append(cfg.Colors.Filenames.AgeRules, FilenameAgeRule{MaxAge: "7d", Text: "#40C080"})
	before := cfg.Colors.Filenames.AgeRules
	cfg.SetTheme(ThemeLight)
	rules := cfg.Colors.Filenames.AgeRules
	if rules[0].Text == dark || rules[0].MaxAge != "1d" {
		t.Errorf("recent files are %+v in the light theme", rules[0])
	}
	if rules[1].Text != "#40C080" {
		t.Errorf("the user's own rule became %+v", rules[1])
	}
	if before[0].Text != dark {
		t.Error("the rules of another copy of the config changed")
	}
	cfg.SetTheme(ThemeDark)
	if got := cfg.Colors.Filenames.AgeRules[0].Text; got != dark {
		t.Errorf("recent files are %s after going back, want %s", got, dark)
	}
}

// The file holds every colour, so writing another theme into it by hand has to
// bring the colours of that theme along.
func TestThemeWrittenIntoTheFileBringsItsColours(t *testing.T) {
	for _, from := range []string{ThemeDark, ThemeMedium, ThemeLight} {
		for _, to := range []string{ThemeDark, ThemeMedium, ThemeLight} {
			saved := DefaultConfig()
			saved.SetTheme(from)
			saved.Colors.Hover = "#010203"
			saved.Colors.Theme = to
			data, err := yaml.Marshal(saved)
			if err != nil {
				t.Fatal(err)
			}
			got, err := DecodeConfig(data)
			if err != nil {
				t.Fatal(err)
			}
			want := DefaultConfig()
			want.SetTheme(to)
			want.Colors.Hover = "#010203"
			for i, slot := range got.themeColors() {
				if *slot != *want.themeColors()[i] {
					t.Errorf("%s to %s: colour %d is %s, want %s", from, to, i, *slot, *want.themeColors()[i])
				}
			}
			if a, b := got.Colors.Filenames.AgeRules, want.Colors.Filenames.AgeRules; got.Colors.Theme != want.Colors.Theme || a[0] != b[0] {
				t.Errorf("%s to %s: theme %q with recent files %v", from, to, got.Colors.Theme, a)
			}
		}
	}
}

func TestSetThemeAcceptsColoursInAnySpelling(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Colors.FilePaneText = strings.ToLower(DefaultFilePaneTextHex)
	cfg.SetTheme(ThemeMedium)
	if strings.EqualFold(cfg.Colors.FilePaneText, DefaultFilePaneTextHex) {
		t.Error("a default written in lower case was taken for the user's own")
	}
}

func TestMissingColoursComeFromTheChosenTheme(t *testing.T) {
	cfg, err := DecodeConfig([]byte("colors:\n  theme: medium\n  hover: \"#010203\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Colors.Theme != ThemeMedium {
		t.Errorf("theme is %q", cfg.Colors.Theme)
	}
	want := DefaultConfig()
	want.SetTheme(ThemeMedium)
	want.Colors.Hover = "#010203"
	// Without a text colour of their own, chosen files keep the one they have.
	want.Colors.SelectedFilesText = TransparentColor
	want.Colors.FocusedSelectedText = TransparentColor
	for i, slot := range cfg.themeColors() {
		if *slot != *want.themeColors()[i] {
			t.Errorf("colour %d is %q, want %q", i, *slot, *want.themeColors()[i])
		}
	}
}

func hexContrast(t *testing.T, a, b string) float64 {
	t.Helper()
	luminance := func(raw string) float64 {
		c, ok := ParseHexColor(raw)
		if !ok {
			t.Fatalf("%q is not a colour", raw)
		}
		linear := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return luminanceOf(c, linear)
	}
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

func luminanceOf(c color.NRGBA, linear func(uint8) float64) float64 {
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

func TestThemeRowsAreReadable(t *testing.T) {
	for _, theme := range []string{ThemeMedium, ThemeLight} {
		t.Run(theme, func(t *testing.T) { checkThemeRows(t, theme) })
	}
}

func checkThemeRows(t *testing.T, theme string) {
	cfg := DefaultConfig()
	cfg.SetTheme(theme)
	colors := cfg.Colors
	for _, pair := range []struct {
		name, back, text string
		least            float64
	}{
		{"file names", colors.FilePaneBackground, colors.FilePaneText, 7},
		{"names under the pointer", colors.Hover, colors.FilePaneText, 4.5},
		{"names in the current row", colors.Selection, colors.FilePaneText, 4.5},
		{"recent files", colors.FilePaneBackground, colors.Filenames.AgeRules[0].Text, 9},
		{"popup rows", colors.PopupHover, colors.PopupHoverText, 4.5},
		{"selected files", colors.SelectedFiles, colors.SelectedFilesText, 4.5},
		{"selected file in the current row", colors.FocusedSelected, colors.FocusedSelectedText, 4.5},
		{"path", colors.CurrentDirBg, colors.CurrentDirText, 4.5},
		{"viewer", cfg.Viewer.Background, cfg.Viewer.Text, 7},
		{"viewer selection", cfg.Viewer.Selection, cfg.Viewer.Text, 4.5},
	} {
		if got := hexContrast(t, pair.back, pair.text); got < pair.least {
			t.Errorf("%s: contrast %.2f, want %.1f", pair.name, got, pair.least)
		}
	}
	dark := DefaultConfig()
	if hexContrast(t, "#000000", colors.FilePaneBackground) <= hexContrast(t, "#000000", dark.Colors.FilePaneBackground) {
		t.Error("the pane is not lighter than the dark one")
	}
}
