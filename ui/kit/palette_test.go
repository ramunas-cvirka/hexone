// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image/color"
	"testing"
)

const (
	readableText = 7.0 // body text, WCAG AAA
	quietText    = 4.5 // secondary text, hints and status colours, WCAG AA
	disabledText = 3.0 // disabled text only has to stay visible
	controlEdge  = 3.0 // marks that show focus or the active item
)

type contrastPair struct {
	name    string
	text    color.NRGBA
	surface color.NRGBA
	minimum float64
}

func palettePairs(p *Palette) []contrastPair {
	dialog := Over(p.Window, p.Dialog)
	surfaces := map[string]color.NRGBA{
		"dialog":  dialog,
		"panel":   Over(dialog, p.Panel),
		"field":   Over(dialog, p.Field),
		"hover":   Over(Over(dialog, p.Panel), p.RowHover),
		"chosen":  Over(Over(dialog, p.Panel), p.RowSelected),
		"segment": Over(dialog, p.Segment),
	}
	var pairs []contrastPair
	for name, surface := range surfaces {
		pairs = append(pairs,
			contrastPair{"text on " + name, p.Text, surface, readableText},
			contrastPair{"strong text on " + name, p.TextStrong, surface, readableText},
			contrastPair{"muted text on " + name, p.TextMuted, surface, quietText},
		)
	}
	for _, name := range []string{"dialog", "panel", "field"} {
		surface := surfaces[name]
		pairs = append(pairs,
			contrastPair{"hint on " + name, p.TextHint, surface, quietText},
			contrastPair{"disabled text on " + name, p.TextDisabled, surface, disabledText},
			contrastPair{"error on " + name, p.Error, surface, quietText},
			contrastPair{"warning on " + name, p.Warning, surface, quietText},
			contrastPair{"success on " + name, p.Success, surface, quietText},
			contrastPair{"info on " + name, p.Info, surface, quietText},
			contrastPair{"key name on " + name, p.KeyName, surface, quietText},
		)
	}
	fieldFocused := Over(dialog, p.FieldFocused)
	button := Over(dialog, p.Button)
	buttonHover := Over(dialog, p.ButtonHover)
	primary := Over(dialog, p.Primary)
	danger := Over(dialog, p.Danger)
	toolPanel := Over(p.Tool.Surface, p.Tool.Panel)
	pairs = append(pairs,
		contrastPair{"text on focused field", p.Text, fieldFocused, readableText},
		contrastPair{"hint on focused field", p.TextHint, fieldFocused, quietText},
		contrastPair{"focus mark on focused field", Over(fieldFocused, p.Focus), fieldFocused, controlEdge},
		contrastPair{"focus mark on dialog", Over(dialog, p.Focus), dialog, controlEdge},
		contrastPair{"text on button", p.Text, button, readableText},
		contrastPair{"text on hovered button", p.TextStrong, buttonHover, readableText},
		contrastPair{"text on main button", p.OnPrimary, primary, quietText},
		contrastPair{"text on danger button", p.OnDanger, danger, quietText},
		contrastPair{"tool text on surface", p.Tool.Text, p.Tool.Surface, readableText},
		contrastPair{"tool text on panel", p.Tool.Text, toolPanel, readableText},
		contrastPair{"tool text on field", p.Tool.Text, p.Tool.Field, readableText},
		contrastPair{"tool text on focused field", p.Tool.Text, p.Tool.FieldFocused, readableText},
		contrastPair{"tool text on hover", p.Tool.Text, p.Tool.Hover, readableText},
		contrastPair{"tool text on selection", p.Tool.Text, p.Tool.Selected, readableText},
		contrastPair{"tool hint on surface", p.Tool.Hint, p.Tool.Surface, quietText},
		contrastPair{"tool hint on panel", p.Tool.Hint, toolPanel, quietText},
		contrastPair{"tool hint on field", p.Tool.Hint, p.Tool.Field, quietText},
		contrastPair{"tool hint on focused field", p.Tool.Hint, p.Tool.FieldFocused, quietText},
		contrastPair{"tool accent on surface", p.Tool.Accent, p.Tool.Surface, quietText},
		contrastPair{"tool accent on panel", p.Tool.Accent, toolPanel, quietText},
		contrastPair{"tool accent on selection", p.Tool.Accent, p.Tool.Selected, quietText},
		contrastPair{"tool success on surface", p.Tool.Success, p.Tool.Surface, quietText},
		contrastPair{"tool warning on panel", p.Tool.Warning, toolPanel, quietText},
		contrastPair{"tool warning on selection", p.Tool.Warning, p.Tool.Selected, quietText},
		contrastPair{"tool error on surface", p.Tool.Error, p.Tool.Surface, quietText},
	)
	return pairs
}

func TestEveryPaletteIsReadable(t *testing.T) {
	for _, name := range Names() {
		t.Run(name, func(t *testing.T) {
			for _, pair := range palettePairs(Named(name)) {
				if got := Contrast(pair.surface, pair.text); got < pair.minimum {
					t.Errorf("%s: contrast %.2f, want at least %.1f (%v on %v)", pair.name, got, pair.minimum, pair.text, pair.surface)
				}
			}
		})
	}
}

func paletteSurfaces(p *Palette) map[string]color.NRGBA {
	dialog := Over(p.Window, p.Dialog)
	return map[string]color.NRGBA{"window": p.Window, "dialog": dialog, "panel": Over(dialog, p.Panel), "tool surface": p.Tool.Surface}
}

// The themes are steps from dark to light, and each step has to be seen. A
// lighter grey is not a theme of its own: the two after dark have a colour.
func TestThemesGoFromDarkToLight(t *testing.T) {
	dark, medium, light := paletteSurfaces(Named(Dark)), paletteSurfaces(Named(Medium)), paletteSurfaces(Named(Light))
	for name := range dark {
		d, m, l := Lightness(dark[name]), Lightness(medium[name]), Lightness(light[name])
		if m < d+8 || m > 50 {
			t.Errorf("medium %s: lightness %.0f, want %.0f to 50", name, m, d+8)
		}
		if l < 60 || l > 88 {
			t.Errorf("light %s: lightness %.0f, want 60 to 88", name, l)
		}
		for theme, surface := range map[string]color.NRGBA{Medium: medium[name], Light: light[name]} {
			if surface.R <= surface.G || surface.G <= surface.B || int(surface.R)-int(surface.B) < 24 {
				t.Errorf("%s %s: %v is not warm", theme, name, surface)
			}
		}
	}
	if Lightness(light["window"]) >= Lightness(light["dialog"]) {
		t.Error("a light dialog does not stand out from the window behind it")
	}
}

func TestUnknownPaletteNameFallsBackToDark(t *testing.T) {
	for _, name := range []string{"", "nonsense", Dark} {
		if Named(name) != Named(Dark) {
			t.Errorf("Named(%q) is not the dark palette", name)
		}
	}
	seen := map[*Palette]string{}
	for _, name := range Names() {
		if other, ok := seen[Named(name)]; ok {
			t.Errorf("%s and %s are the same palette", name, other)
		}
		seen[Named(name)] = name
	}
	if len(seen) != 3 {
		t.Errorf("there are %d themes, want 3", len(seen))
	}
}

func TestUseSwitchesTheCurrentPalette(t *testing.T) {
	defer Use(Dark)
	if !Use(Medium) || Colors() != Named(Medium) {
		t.Fatal("Use(Medium) did not switch the palette")
	}
	if Use(Medium) {
		t.Error("choosing the palette in use reported a change")
	}
	if !Use("") || Colors() != Named(Dark) {
		t.Error("an empty name did not return to dark")
	}
}

func TestReadableChangesAColourOnlyAsFarAsNeeded(t *testing.T) {
	paper, night := rgb(0xE0CA90), rgb(0x12161E)
	blue := rgb(0x90BCFF)
	if got := Readable(blue, night, quietText); got != blue {
		t.Errorf("a readable colour became %v", got)
	}
	got := Readable(blue, paper, quietText)
	if c := Contrast(got, paper); c < quietText || c > quietText+0.8 {
		t.Errorf("%v on paper has contrast %.2f, want just over %.1f", got, c, quietText)
	}
	if got.B < got.R+60 {
		t.Errorf("%v is not blue any more", got)
	}
	if got := Readable(rgb(0x202830), night, quietText); Contrast(got, night) < quietText {
		t.Errorf("%v on night has contrast %.2f", got, Contrast(got, night))
	}
	mark := Readable(rgba(0x90BCFF, 235), paper, controlEdge)
	if mark.A != 235 || Contrast(Over(paper, mark), paper) < controlEdge {
		t.Errorf("a see-through mark became %v", mark)
	}
	if got := Readable(blue, rgb(0x777777), 21); got.A != 255 {
		t.Errorf("an impossible contrast gave %v", got)
	}
}

func TestMixingWithASeeThroughColourOnlyFades(t *testing.T) {
	paper := rgb(0xF2E4BE)
	want := color.NRGBA{R: 0xF2, G: 0xE4, B: 0xBE, A: 127}
	if got := Mix(color.NRGBA{}, paper, 0.5); got != want {
		t.Errorf("half way from nothing is %v, want %v", got, want)
	}
	if got := Mix(paper, color.NRGBA{}, 0.5); got != want {
		t.Errorf("half way to nothing is %v, want %v", got, want)
	}
}

func TestContrastMatchesKnownValues(t *testing.T) {
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	black := color.NRGBA{A: 255}
	if got := Contrast(white, black); got < 20.99 || got > 21.01 {
		t.Errorf("white on black = %.2f, want 21", got)
	}
	if got := Contrast(white, white); got != 1 {
		t.Errorf("white on white = %.2f, want 1", got)
	}
	half := Over(black, color.NRGBA{R: 255, G: 255, B: 255, A: 128})
	if half.R != 128 || half.A != 255 {
		t.Errorf("half white over black = %v", half)
	}
}
