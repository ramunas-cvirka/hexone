// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

// Package kit holds what every dialog and screen is drawn with: the named
// colours of each theme, the spacing and corner sizes, and the boxes, frames
// and scrolling that would otherwise be written again in each file. It knows
// nothing about the application, so any screen can use it.
package kit

import (
	"image/color"
	"sync/atomic"
)

// The names of the palettes, as they are stored in the configuration.
const (
	Dark   = "dark"
	Medium = "medium"
	Light  = "light"
)

// Palette names every colour that is not the user's own choice by what it is
// for. The file panes and the viewer take their colours from the configuration
// instead, whose defaults also follow the theme.
//
// palette_test.go calculates the contrast of each pair that is drawn together:
// add the pair there when a colour is used in a new place.
type Palette struct {
	// Surfaces, from the back to the front.
	Window   color.NRGBA // behind everything
	Scrim    color.NRGBA // dims the window behind a dialog
	Dialog   color.NRGBA
	Panel    color.NRGBA // a box or strip inside a dialog
	Segment  color.NRGBA // the chosen tab of a strip
	Note     color.NRGBA // a message or tooltip that floats over a screen
	RowHover color.NRGBA

	RowSelected color.NRGBA

	// Lines.
	Border       color.NRGBA
	BorderStrong color.NRGBA
	Divider      color.NRGBA
	Focus        color.NRGBA // marks what has the keyboard

	// Text.
	Text         color.NRGBA
	TextStrong   color.NRGBA // headings, and text on Segment or a hovered button
	TextMuted    color.NRGBA
	TextHint     color.NRGBA
	TextDisabled color.NRGBA
	TextFocus    color.NRGBA // text of a control that has the keyboard
	KeyName      color.NRGBA // names of keys, such as F5

	// Meaning.
	Error   color.NRGBA
	Warning color.NRGBA
	Success color.NRGBA
	Info    color.NRGBA

	// Text fields.
	Field             color.NRGBA
	FieldLine         color.NRGBA
	FieldFocused      color.NRGBA
	FieldLineFocused  color.NRGBA
	FieldDisabled     color.NRGBA
	FieldLineDisabled color.NRGBA

	// Buttons.
	Button        color.NRGBA
	ButtonHover   color.NRGBA
	ButtonFocused color.NRGBA
	ButtonDefault color.NRGBA // the button that Enter presses
	Primary       color.NRGBA // a mode that is on, or the main action
	PrimaryLine   color.NRGBA
	OnPrimary     color.NRGBA
	Danger        color.NRGBA
	DangerPressed color.NRGBA
	DangerLine    color.NRGBA
	OnDanger      color.NRGBA

	// Scrollbars outside the panes and the viewer.
	ScrollTrack      color.NRGBA
	ScrollThumb      color.NRGBA
	ScrollThumbHover color.NRGBA

	Hue      Hues
	Tool     ToolPalette
	Terminal TerminalPalette
}

// Hues tell kinds of things apart: file types, links, headings of cards.
type Hues struct {
	Red, Orange, Amber, Green, Teal, Cyan, Blue, Violet, Grey color.NRGBA
}

// ToolPalette is for the protocol analyzer and the HTTP client, whose cooler
// surfaces set them apart from the file panes.
type ToolPalette struct {
	Surface      color.NRGBA
	Panel        color.NRGBA
	Header       color.NRGBA
	Field        color.NRGBA
	FieldFocused color.NRGBA
	Hover        color.NRGBA
	Selected     color.NRGBA
	Button       color.NRGBA
	ButtonHover  color.NRGBA
	Rule         color.NRGBA
	Line         color.NRGBA // underlines and the borders of popups
	Text         color.NRGBA
	Hint         color.NRGBA
	Accent       color.NRGBA
	Success      color.NRGBA
	Warning      color.NRGBA
	Error        color.NRGBA
	ScrollTrack  color.NRGBA
	ScrollThumb  color.NRGBA
}

// TerminalPalette is for the terminal drawer. Programs choose colours for a
// dark screen, so its background stays dark in every theme.
type TerminalPalette struct {
	Background color.NRGBA
	Text       color.NRGBA
	Border     color.NRGBA
	Cursor     color.NRGBA
	Selection  color.NRGBA
	Error      color.NRGBA
	ErrorBar   color.NRGBA
	FocusLine  color.NRGBA
}

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 255}
}

func rgba(hex uint32, alpha uint8) color.NRGBA {
	return WithAlpha(rgb(hex), alpha)
}

var darkPalette = Palette{
	Window:   rgb(0x202020),
	Scrim:    rgba(0x000000, 130),
	Dialog:   rgba(0x141414, 252),
	Panel:    rgb(0x181818),
	Segment:  rgb(0x363636),
	Note:     rgba(0x181A1E, 252),
	RowHover: rgba(0xFFFFFF, 12),

	RowSelected: rgba(0x5C84E4, 62),

	Border:       rgba(0xFFFFFF, 22),
	BorderStrong: rgba(0xFFFFFF, 46),
	Divider:      rgba(0xFFFFFF, 30),
	Focus:        rgba(0xD6C6A6, 225),

	Text:         rgb(0xD2D2D2),
	TextStrong:   rgb(0xF0F0F0),
	TextMuted:    rgb(0xBEBEBE),
	TextHint:     rgb(0x989898),
	TextDisabled: rgb(0x747474),
	TextFocus:    rgb(0xF8F2E4),
	KeyName:      rgb(0x5CD6FF),

	Error:   rgb(0xF09C9C),
	Warning: rgb(0xDEBE7A),
	Success: rgb(0x98CD98),
	Info:    rgb(0xAEBED6),

	Field:             rgb(0x222222),
	FieldLine:         rgba(0x7A7262, 185),
	FieldFocused:      rgb(0x303030),
	FieldLineFocused:  rgba(0xA0947A, 230),
	FieldDisabled:     rgb(0x181818),
	FieldLineDisabled: rgba(0x686258, 132),

	Button:        rgb(0x1E1E1E),
	ButtonHover:   rgb(0x2E2E2E),
	ButtonFocused: rgba(0x484236, 230),
	ButtonDefault: rgba(0x3C362C, 210),
	Primary:       rgb(0x384E92),
	PrimaryLine:   rgba(0x82A6EB, 190),
	OnPrimary:     rgb(0xF0F6FF),
	Danger:        rgba(0x702834, 238),
	DangerPressed: rgb(0x882C3C),
	DangerLine:    rgba(0xFF8094, 220),
	OnDanger:      rgb(0xFFAAB6),

	ScrollTrack:      rgba(0xFFFFFF, 10),
	ScrollThumb:      rgba(0x8895AA, 168),
	ScrollThumbHover: rgba(0xB6C6E1, 232),

	Hue: Hues{
		Red:    rgb(0xF07070),
		Orange: rgb(0xEB965C),
		Amber:  rgb(0xD6BA60),
		Green:  rgb(0x82D2AA),
		Teal:   rgb(0x5CD2BE),
		Cyan:   rgb(0x78CAD6),
		Blue:   rgb(0x5CA8FF),
		Violet: rgb(0xBE8AFF),
		Grey:   rgb(0xAAB0BE),
	},
	Tool: ToolPalette{
		Surface:      rgb(0x0D1117),
		Panel:        rgb(0x0F171E),
		Header:       rgb(0x142830),
		Field:        rgb(0x081218),
		FieldFocused: rgb(0x0C1B23),
		Hover:        rgb(0x14242C),
		Selected:     rgb(0x16323C),
		Button:       rgb(0x111E25),
		ButtonHover:  rgb(0x203740),
		Rule:         rgba(0x749DAF, 132),
		Line:         rgb(0x578F9A),
		Text:         rgb(0xD2D2D2),
		Hint:         rgb(0x8C9BA0),
		Accent:       rgb(0x5CCEE2),
		Success:      rgb(0x7EDCA0),
		Warning:      rgb(0xF0B45D),
		Error:        rgb(0xFF7070),
		ScrollTrack:  rgb(0x132229),
		ScrollThumb:  rgb(0x497780),
	},
	Terminal: TerminalPalette{
		Background: rgb(0x04060A),
		Text:       rgb(0xD2D2D2),
		Border:     rgba(0xFFFFFF, 28),
		Cursor:     rgba(0xE6EEF8, 140),
		Selection:  rgba(0x3D84DC, 110),
		Error:      rgb(0xFF8484),
		ErrorBar:   rgba(0x220C10, 236),
		FocusLine:  rgba(0x769CF0, 92),
	},
}

// mediumPalette is cream on golden brown, with gold for what is chosen. As in
// the dark palette, what the user types into is the darkest.
var mediumPalette = Palette{
	Window:   rgb(0x544020),
	Scrim:    rgba(0x0E0802, 125),
	Dialog:   rgba(0x483414, 253),
	Panel:    rgb(0x3E2B0A),
	Segment:  rgb(0x5F4315),
	Note:     rgba(0x372302, 252),
	RowHover: rgba(0xFCF5DF, 16),

	RowSelected: rgba(0xCF9A35, 58),

	Border:       rgba(0xFCF5DF, 42),
	BorderStrong: rgba(0xFCF5DF, 82),
	Divider:      rgba(0xFCF5DF, 48),
	Focus:        rgba(0xF7BC50, 240),

	Text:         rgb(0xF2EBD7),
	TextStrong:   rgb(0xFFFAEB),
	TextMuted:    rgb(0xDAD1B4),
	TextHint:     rgb(0xC5BA9A),
	TextDisabled: rgb(0x9F9576),
	TextFocus:    rgb(0xFFF5D7),
	KeyName:      rgb(0xFFC762),

	Error:   rgb(0xFEA69F),
	Warning: rgb(0xFDBC6F),
	Success: rgb(0xA4DD98),
	Info:    rgb(0xA3D3EB),

	Field:             rgb(0x312004),
	FieldLine:         rgba(0xAF8C4F, 200),
	FieldFocused:      rgb(0x2A1B01),
	FieldLineFocused:  rgba(0xF7BC50, 240),
	FieldDisabled:     rgb(0x3D2D15),
	FieldLineDisabled: rgba(0x898065, 130),

	Button:        rgb(0x392604),
	ButtonHover:   rgb(0x614619),
	ButtonFocused: rgba(0x6F4F0C, 240),
	ButtonDefault: rgba(0x684C13, 240),
	Primary:       rgb(0x7F5C15),
	PrimaryLine:   rgba(0xF0BA59, 215),
	OnPrimary:     rgb(0xFFFAEB),
	Danger:        rgba(0x862726, 242),
	DangerPressed: rgb(0x9A2929),
	DangerLine:    rgba(0xFF958E, 225),
	OnDanger:      rgb(0xFFDBD5),

	ScrollTrack:      rgba(0xFCF5DF, 18),
	ScrollThumb:      rgba(0xC29E61, 190),
	ScrollThumbHover: rgba(0xEDBF71, 238),

	Hue: Hues{
		Red:    rgb(0xFF958E),
		Orange: rgb(0xFEA668),
		Amber:  rgb(0xF4C855),
		Green:  rgb(0x9DDB8F),
		Teal:   rgb(0x7ED8C6),
		Cyan:   rgb(0x86D7E0),
		Blue:   rgb(0x84C3EF),
		Violet: rgb(0xD2ACEE),
		Grey:   rgb(0xC9C4B6),
	},
	Tool: ToolPalette{
		Surface:      rgb(0x3E321B),
		Panel:        rgb(0x443720),
		Header:       rgb(0x4E3F22),
		Field:        rgb(0x30240E),
		FieldFocused: rgb(0x2A1E08),
		Hover:        rgb(0x524122),
		Selected:     rgb(0x624819),
		Button:       rgb(0x473A20),
		ButtonHover:  rgb(0x5D4C2C),
		Rule:         rgba(0xD9B982, 130),
		Line:         rgb(0xC69E58),
		Text:         rgb(0xF2EBD7),
		Hint:         rgb(0xC7BDA1),
		Accent:       rgb(0xFEC766),
		Success:      rgb(0xA0E298),
		Warning:      rgb(0xFEBA7E),
		Error:        rgb(0xFEA69E),
		ScrollTrack:  rgb(0x4C3F28),
		ScrollThumb:  rgb(0xAC8D58),
	},
	Terminal: TerminalPalette{
		Background: rgb(0x1E1810),
		Text:       rgb(0xEDDFCC),
		Border:     rgba(0xFEECD1, 50),
		Cursor:     rgba(0xFFE3BC, 170),
		Selection:  rgba(0xBE8F42, 110),
		Error:      rgb(0xFB9890),
		ErrorBar:   rgba(0x3F1917, 240),
		FocusLine:  rgba(0xECB253, 150),
	},
}

// lightPalette is brown ink on a darker yellow, with teal and deep blue for
// what is chosen. What lies higher is lighter: the window, then a dialog, then
// a field. palette_test.go checks the contrast of all of it.
var lightPalette = Palette{
	Window:   rgb(0xD3B777),
	Scrim:    rgba(0x1E1406, 110),
	Dialog:   rgba(0xE1CB99, 253),
	Panel:    rgb(0xD9C18C),
	Segment:  rgb(0xC8A85D),
	Note:     rgba(0xEBDBB5, 252),
	RowHover: rgba(0x281D0E, 16),

	RowSelected: rgba(0x3383AD, 66),

	Border:       rgba(0x281D0E, 58),
	BorderStrong: rgba(0x281D0E, 112),
	Divider:      rgba(0x281D0E, 60),
	Focus:        rgba(0x015766, 240),

	Text:         rgb(0x281D0E),
	TextStrong:   rgb(0x160E04),
	TextMuted:    rgb(0x3A2A11),
	TextHint:     rgb(0x513C1D),
	TextDisabled: rgb(0x735D3D),
	TextFocus:    rgb(0x160E04),
	KeyName:      rgb(0x045066),

	Error:   rgb(0x8D0C0D),
	Warning: rgb(0x733E01),
	Success: rgb(0x165626),
	Info:    rgb(0x1D487C),

	Field:             rgb(0xEEE0C0),
	FieldLine:         rgba(0x69502E, 170),
	FieldFocused:      rgb(0xF4EAD4),
	FieldLineFocused:  rgba(0x015766, 240),
	FieldDisabled:     rgb(0xD4C49F),
	FieldLineDisabled: rgba(0x745F43, 110),

	Button:        rgb(0xE6D4AB),
	ButtonHover:   rgb(0xF3E5C5),
	ButtonFocused: rgba(0xECC25A, 240),
	ButtonDefault: rgba(0xE8B54A, 235),
	Primary:       rgb(0x02556D),
	PrimaryLine:   rgba(0x013C4D, 210),
	OnPrimary:     rgb(0xFEF4DF),
	Danger:        rgba(0x9B1F1B, 245),
	DangerPressed: rgb(0x800709),
	DangerLine:    rgba(0x8A0509, 230),
	OnDanger:      rgb(0xFEEEE6),

	ScrollTrack:      rgba(0x281D0E, 20),
	ScrollThumb:      rgba(0x69502E, 180),
	ScrollThumbHover: rgba(0x473418, 230),

	Hue: Hues{
		Red:    rgb(0x9E1618),
		Orange: rgb(0x934302),
		Amber:  rgb(0x835A01),
		Green:  rgb(0x13662B),
		Teal:   rgb(0x056058),
		Cyan:   rgb(0x065D6D),
		Blue:   rgb(0x135298),
		Violet: rgb(0x62359C),
		Grey:   rgb(0x5B5140),
	},
	Tool: ToolPalette{
		Surface:      rgb(0xDACBA0),
		Panel:        rgb(0xD2C398),
		Header:       rgb(0xC5B178),
		Field:        rgb(0xE1D5B2),
		FieldFocused: rgb(0xE8DDBF),
		Hover:        rgb(0xCDBB86),
		Selected:     rgb(0x8DC5C8),
		Button:       rgb(0xD0BE8A),
		ButtonHover:  rgb(0xC0AA6D),
		Rule:         rgba(0x155157, 150),
		Line:         rgb(0x19636B),
		Text:         rgb(0x23190A),
		Hint:         rgb(0x55452F),
		Accent:       rgb(0x004B59),
		Success:      rgb(0x0F5021),
		Warning:      rgb(0x6E3602),
		Error:        rgb(0x8A0509),
		ScrollTrack:  rgb(0xC7B480),
		ScrollThumb:  rgb(0x356D73),
	},
	Terminal: TerminalPalette{
		Background: rgb(0x1D1910),
		Text:       rgb(0xEAE0CB),
		Border:     rgba(0xFAEDD1, 50),
		Cursor:     rgba(0xFEE5AC, 170),
		Selection:  rgba(0xB6933F, 110),
		Error:      rgb(0xFB9890),
		ErrorBar:   rgba(0x3F1917, 240),
		FocusLine:  rgba(0xE2B850, 150),
	},
}

var currentPalette atomic.Pointer[Palette]

func init() {
	currentPalette.Store(&darkPalette)
}

// Names lists the palettes in the order Settings shows them.
func Names() []string {
	return []string{Dark, Medium, Light}
}

// Named returns a palette by its name, and the dark one for any other name.
func Named(name string) *Palette {
	switch name {
	case Medium:
		return &mediumPalette
	case Light:
		return &lightPalette
	}
	return &darkPalette
}

// Colors returns the palette in use. Read it while drawing instead of keeping
// it, so that a change of theme reaches every screen with the next frame.
func Colors() *Palette {
	return currentPalette.Load()
}

// Tool returns the colours of the protocol analyzer and the HTTP client.
func Tool() *ToolPalette {
	return &Colors().Tool
}

// Use makes the named palette the one that Colors returns, and reports whether
// that changed it.
func Use(name string) bool {
	next := Named(name)
	return currentPalette.Swap(next) != next
}
