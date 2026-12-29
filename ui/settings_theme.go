// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"

	"hexone/fm"
	"hexone/ui/kit"
)

// syncTheme picks the colours for this frame. While Settings is open that is
// the theme of its draft, so that the user sees what they choose.
func (ui *UI) syncTheme() {
	theme := ""
	if ui.fmCfg != nil {
		theme = ui.fmCfg.Colors.Theme
	}
	if ui.settingsModal != nil {
		theme = ui.settingsModal.colorTheme
	}
	kit.Use(theme)
}

// themeKey names the draft theme in the strip of choices.
func (st *settingsModalState) themeKey() string {
	if st.colorTheme == "" {
		return fm.ThemeDark
	}
	return st.colorTheme
}

func (st *settingsModalState) loadThemeColors(cfg *fm.Config) {
	st.colorTheme = cfg.Colors.Theme
	st.colorPaneBackground = cfg.Colors.FilePaneBackground
	st.colorPaneText = cfg.Colors.FilePaneText
	st.colorHover = cfg.Colors.Hover
	st.colorHoverText = cfg.Colors.HoverText
	st.colorPopupHover = cfg.Colors.PopupHover
	st.colorPopupHoverText = cfg.Colors.PopupHoverText
	st.colorSelection = cfg.Colors.Selection
	st.colorSelectionText = cfg.Colors.SelectionText
	st.colorSelectedFiles = cfg.Colors.SelectedFiles
	st.colorSelectedFilesText = cfg.Colors.SelectedFilesText
	st.colorFocusedSelected = cfg.Colors.FocusedSelected
	st.colorFocusedSelectedText = cfg.Colors.FocusedSelectedText
	st.colorCurrentDir = cfg.Colors.CurrentDirBg
	st.colorCurrentDirText = cfg.Colors.CurrentDirText
	st.colorScrollbarThumb = cfg.Colors.ScrollbarThumb
	st.colorScrollbarTrack = cfg.Colors.ScrollbarTrack
	st.colorViewerBackground = cfg.Viewer.Background
	st.colorViewerText = cfg.Viewer.Text
	st.colorViewerSelection = cfg.Viewer.Selection
	st.colorViewerHexSelection = cfg.Viewer.HexSelection
	st.colorViewerHexOffsetText = cfg.Viewer.HexOffsetText
	st.colorViewerHexBytesText = cfg.Viewer.HexBytesText
	st.colorViewerHexASCIIText = cfg.Viewer.HexASCIIText
}

// draftThemeColors is the reverse of loadThemeColors.
func (st *settingsModalState) draftThemeColors() *fm.Config {
	cfg := new(fm.Config)
	cfg.Colors = fm.ColorsConfig{
		Theme:               st.colorTheme,
		FilePaneBackground:  st.colorPaneBackground,
		FilePaneText:        st.colorPaneText,
		Hover:               st.colorHover,
		HoverText:           st.colorHoverText,
		PopupHover:          st.colorPopupHover,
		PopupHoverText:      st.colorPopupHoverText,
		Selection:           st.colorSelection,
		SelectionText:       st.colorSelectionText,
		SelectedFiles:       st.colorSelectedFiles,
		SelectedFilesText:   st.colorSelectedFilesText,
		FocusedSelected:     st.colorFocusedSelected,
		FocusedSelectedText: st.colorFocusedSelectedText,
		CurrentDirBg:        st.colorCurrentDir,
		CurrentDirText:      st.colorCurrentDirText,
		ScrollbarThumb:      st.colorScrollbarThumb,
		ScrollbarTrack:      st.colorScrollbarTrack,
	}
	cfg.Viewer.Background = st.colorViewerBackground
	cfg.Viewer.Text = st.colorViewerText
	cfg.Viewer.Selection = st.colorViewerSelection
	cfg.Viewer.HexSelection = st.colorViewerHexSelection
	cfg.Viewer.HexOffsetText = st.colorViewerHexOffsetText
	cfg.Viewer.HexBytesText = st.colorViewerHexBytesText
	cfg.Viewer.HexASCIIText = st.colorViewerHexASCIIText
	return cfg
}

func (st *settingsModalState) setTheme(name string, now time.Time) {
	before := st.themeKey()
	draft := st.draftThemeColors()
	draft.Colors.Filenames.AgeRules = st.filenameAgeEntries
	draft.SetTheme(name)
	st.loadThemeColors(draft)
	st.filenameAgeEntries = draft.Colors.Filenames.AgeRules
	if st.themeKey() != before {
		st.colorThemeAnim.From(before, now)
	}
	st.themeColorsChanged()
}

func (st *settingsModalState) resetThemeColors() {
	draft := st.draftThemeColors()
	draft.ResetThemeColors()
	st.loadThemeColors(draft)
	st.themeColorsChanged()
}

func (st *settingsModalState) themeColorsChanged() {
	st.closeSettingsPopupsExcept("")
	st.syncColorEditors()
	st.errText = ""
}

func (st *settingsModalState) hasOwnThemeColors() bool {
	return st.draftThemeColors().HasOwnColors()
}

func (st *settingsModalState) themeOptions() []kit.Option {
	return []kit.Option{
		{Key: fm.ThemeDark, Label: "Dark", Click: &st.colorThemeDarkClick},
		{Key: fm.ThemeMedium, Label: "Medium", Click: &st.colorThemeMediumClick},
		{Key: fm.ThemeLight, Label: "Light", Click: &st.colorThemeLightClick},
	}
}

func (st *settingsModalState) stepTheme(step int, now time.Time) bool {
	options := st.themeOptions()
	keys := make([]string, len(options))
	for i, option := range options {
		keys[i] = option.Key
	}
	next := settingsChoiceStep(st.themeKey(), keys, step)
	if next == "" || next == st.themeKey() {
		return false
	}
	st.setTheme(next, now)
	st.colorThemeAnim.SetPulse(next, now)
	return true
}

// layoutSettingsColorsHeader is the top of the Colors tab, whichever colours
// are shown below it.
func (ui *UI) layoutSettingsColorsHeader(th *material.Theme, gtx layout.Context, st *settingsModalState) layout.Dimensions {
	options := st.themeOptions()
	for _, option := range options {
		if option.Click.Clicked(gtx) {
			st.setKeyboardFocus(settingsKeyboardFocusColorsTheme)
			st.setTheme(option.Key, gtx.Now)
			st.colorThemeAnim.SetPulse(option.Key, gtx.Now)
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if st.colorThemeResetClick.Clicked(gtx) {
		st.resetThemeColors()
		st.setKeyboardFocus(settingsKeyboardFocusColorsTheme)
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(settingsViewerRowLabel(ui, th, "Theme", true)),
		kit.Gap(kit.SpaceXS),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return ui.settingsStyle(th).Choose(gtx, &st.colorThemeAnim, settingsChoiceHeight, kit.BodySize, st.themeKey(), st.focus == settingsKeyboardFocusColorsTheme, options)
				}),
				layout.Rigid(layout.Spacer{Width: kit.SpaceL}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !st.hasOwnThemeColors() {
						return layout.Dimensions{}
					}
					return ui.layoutSettingsFlatActionButton(th, gtx, &st.colorThemeResetClick, "Use theme colors", true, st.focus == settingsKeyboardFocusColorsThemeReset, false)
				}),
			)
		}),
		kit.Gap(kit.SpaceL),
		layout.Rigid(settingsViewerRowLabel(ui, th, "Palette", true)),
		kit.Gap(kit.SpaceXS),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutSettingsColorScopeTabs(th, gtx, st)
		}),
	)
}
