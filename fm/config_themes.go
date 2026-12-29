// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package fm

import (
	"slices"
	"strings"
)

// Names of the themes, as they are written in the config. A theme colours the
// dialogs and tools, and gives the panes and the viewer their colours until the
// user picks other ones.
const (
	ThemeDark   = "dark"
	ThemeMedium = "medium"
	ThemeLight  = "light"
)

// NormalizeTheme returns the name to store: "" for the dark theme, which is
// the default, and for a name that is not known.
func NormalizeTheme(raw string) string {
	switch name := strings.ToLower(strings.TrimSpace(raw)); name {
	case ThemeMedium, ThemeLight:
		return name
	}
	return ""
}

// themeColors lists the colours that belong to the theme.
func (c *Config) themeColors() []*string {
	return []*string{
		&c.Colors.FilePaneBackground,
		&c.Colors.FilePaneText,
		&c.Colors.Hover,
		&c.Colors.HoverText,
		&c.Colors.PopupHover,
		&c.Colors.PopupHoverText,
		&c.Colors.Selection,
		&c.Colors.SelectionText,
		&c.Colors.SelectedFiles,
		&c.Colors.SelectedFilesText,
		&c.Colors.FocusedSelected,
		&c.Colors.FocusedSelectedText,
		&c.Colors.CurrentDirBg,
		&c.Colors.CurrentDirText,
		&c.Colors.ScrollbarThumb,
		&c.Colors.ScrollbarTrack,
		&c.Viewer.Background,
		&c.Viewer.Text,
		&c.Viewer.Selection,
		&c.Viewer.HexSelection,
		&c.Viewer.HexOffsetText,
		&c.Viewer.HexBytesText,
		&c.Viewer.HexASCIIText,
	}
}

// themeDefaults returns a config that has only the colours of a theme.
func themeDefaults(name string) *Config {
	c := new(Config)
	c.Colors.Theme = NormalizeTheme(name)
	c.Colors.HoverText = TransparentColor
	c.Colors.SelectionText = TransparentColor
	c.Colors.Filenames.AgeRules = []FilenameAgeRule{{MaxAge: "1d", Text: "#FFFFFF"}}
	switch c.Colors.Theme {
	case ThemeMedium:
		c.Colors.FilePaneBackground = "#544020"
		c.Colors.FilePaneText = "#EBE3C9"
		c.Colors.Hover = "#634B25"
		c.Colors.PopupHover = "#7F5C15"
		c.Colors.PopupHoverText = "#FFFAEB"
		c.Colors.Selection = "#755622"
		c.Colors.SelectedFiles = "#815C0A"
		c.Colors.SelectedFilesText = "#FFF8E5"
		c.Colors.FocusedSelected = "#976B03"
		c.Colors.FocusedSelectedText = "#FFFCF3"
		c.Colors.CurrentDirBg = "#6E5122"
		c.Colors.CurrentDirText = "#FFF8E5"
		c.Viewer.Background = "#4D3919"
		c.Viewer.Text = "#EFE8D2"
		c.Viewer.Selection = "#72551F"
	case ThemeLight:
		c.Colors.Filenames.AgeRules[0].Text = "#120A00"
		c.Colors.FilePaneBackground = "#D3B777"
		c.Colors.FilePaneText = "#261C0D"
		c.Colors.Hover = "#CAAB65"
		c.Colors.PopupHover = "#02556D"
		c.Colors.PopupHoverText = "#FEF4DF"
		c.Colors.Selection = "#C39B43"
		c.Colors.SelectedFiles = "#0A5475"
		c.Colors.SelectedFilesText = "#FFF1D1"
		c.Colors.FocusedSelected = "#01385C"
		c.Colors.FocusedSelectedText = "#FEE5AC"
		c.Colors.CurrentDirBg = "#C5A760"
		c.Colors.CurrentDirText = "#1E1406"
		c.Viewer.Background = "#DCC58F"
		c.Viewer.Text = "#281D0E"
		c.Viewer.Selection = "#5FB8CC"
	default:
		c.Colors.FilePaneBackground = DefaultFilePaneBackgroundHex
		c.Colors.FilePaneText = DefaultFilePaneTextHex
		c.Colors.Hover = DefaultFilePaneHoverHex
		c.Colors.PopupHover = DefaultPopupHoverHex
		c.Colors.PopupHoverText = DefaultPopupHoverTextHex
		c.Colors.Selection = DefaultFilePaneSelectionHex
		c.Colors.SelectedFiles = DefaultFilePaneSelectedFilesHex
		c.Colors.SelectedFilesText = DefaultFilePaneSelectedTextHex
		c.Colors.FocusedSelected = DefaultFilePaneFocusedSelectedHex
		c.Colors.FocusedSelectedText = DefaultFilePaneFocusedSelectedTextHex
		c.Colors.CurrentDirBg = DefaultCurrentDirBackgroundHex
		c.Colors.CurrentDirText = DefaultCurrentDirTextHex
		c.Viewer.Background = DefaultViewerBackgroundHex
		c.Viewer.Text = DefaultViewerTextHex
		c.Viewer.Selection = DefaultViewerSelectionHex
	}
	return c
}

// SetTheme changes the theme. Colours that the user has changed stay as they
// are.
func (c *Config) SetTheme(name string) {
	before, after := themeDefaults(c.Colors.Theme), themeDefaults(name)
	for i, slot := range c.themeColors() {
		if strings.EqualFold(strings.TrimSpace(*slot), *before.themeColors()[i]) {
			*slot = *after.themeColors()[i]
		}
	}
	// The names of files changed lately stand out in the strongest colour.
	recent, next := before.Colors.Filenames.AgeRules[0], after.Colors.Filenames.AgeRules[0]
	c.Colors.Filenames.AgeRules = slices.Clone(c.Colors.Filenames.AgeRules)
	for i, rule := range c.Colors.Filenames.AgeRules {
		if strings.EqualFold(strings.TrimSpace(rule.Text), recent.Text) {
			c.Colors.Filenames.AgeRules[i].Text = next.Text
		}
	}
	c.Colors.Theme = after.Colors.Theme
}

// adoptTheme brings the colours of the theme along when only its name was
// changed in the file, which holds every colour: the panes and the viewer then
// still have those of another theme.
func (c *Config) adoptTheme() {
	wanted := c.Colors.Theme
	for _, name := range []string{ThemeDark, ThemeMedium, ThemeLight} {
		other := themeDefaults(name)
		if other.Colors.Theme != wanted &&
			c.Colors.FilePaneBackground == other.Colors.FilePaneBackground && c.Colors.FilePaneText == other.Colors.FilePaneText &&
			c.Viewer.Background == other.Viewer.Background && c.Viewer.Text == other.Viewer.Text {
			c.Colors.Theme = other.Colors.Theme
			c.SetTheme(wanted)
			return
		}
	}
}

// ResetThemeColors gives every colour of the theme back, also the ones that
// the user has changed.
func (c *Config) ResetThemeColors() {
	defaults := themeDefaults(c.Colors.Theme).themeColors()
	for i, slot := range c.themeColors() {
		*slot = *defaults[i]
	}
}

// HasOwnColors reports whether the user has changed a colour of the theme.
func (c *Config) HasOwnColors() bool {
	defaults := themeDefaults(c.Colors.Theme).themeColors()
	for i, slot := range c.themeColors() {
		if !strings.EqualFold(strings.TrimSpace(*slot), *defaults[i]) {
			return true
		}
	}
	return false
}
