// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"hexone/fm"
	"hexone/ui/kit"
	"image"
)

func openThemeSettings(t *testing.T) (*UI, *settingsModalState) {
	t.Helper()
	ui := NewUI(fm.DefaultConfig())
	ui.configPath = filepath.Join(t.TempDir(), "hexone.yaml")
	ui.openSettingsModal()
	if ui.settingsModal == nil {
		t.Fatal("settings did not open")
	}
	ui.settingsModal.activeTab = "colors"
	t.Cleanup(func() { kit.Use(kit.Dark) })
	return ui, ui.settingsModal
}

func drawThemeFrame(ui *UI) {
	gtx := layout.Context{
		Ops:         new(op.Ops),
		Source:      new(input.Router).Source(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1100, 800)),
		Now:         time.Now(),
	}
	ui.Layout(material.NewTheme(), gtx)
}

func TestChoosingAThemeChangesTheDraftColours(t *testing.T) {
	ui, st := openThemeSettings(t)
	st.colorCurrentDir = "#123456"
	st.focus = settingsKeyboardFocusColorsTheme
	if !st.stepFocusedHorizontalGroup(1, nil, time.Now()) {
		t.Fatal("an arrow key does not change the theme")
	}
	medium := fm.DefaultConfig()
	medium.SetTheme(fm.ThemeMedium)
	if st.colorTheme != fm.ThemeMedium || st.colorPaneBackground != medium.Colors.FilePaneBackground || st.colorViewerBackground != medium.Viewer.Background {
		t.Errorf("theme %q, pane %s, viewer %s", st.colorTheme, st.colorPaneBackground, st.colorViewerBackground)
	}
	if st.colorCurrentDir != "#123456" {
		t.Errorf("the user's own colour became %s", st.colorCurrentDir)
	}
	if st.colorValueEdit.Text() != st.colorValue(st.colorCategory) {
		t.Errorf("the field still shows %s", st.colorValueEdit.Text())
	}
	if !st.dirty() {
		t.Error("Settings does not offer to save the theme")
	}
	if ui.fmCfg.Colors.Theme != "" {
		t.Error("the theme was changed before saving")
	}
	if !slices.Contains(st.focusOrder(), settingsKeyboardFocusColorsThemeReset) {
		t.Error("the keyboard cannot reach the button that resets own colours")
	}
	st.resetThemeColors()
	if st.colorCurrentDir != medium.Colors.CurrentDirBg {
		t.Errorf("after a reset the colour is %s", st.colorCurrentDir)
	}
	if slices.Contains(st.focusOrder(), settingsKeyboardFocusColorsThemeReset) {
		t.Error("the keyboard stops at a button that has nothing to reset")
	}
}

func TestEveryThemeCanBeReachedWithTheArrowKeys(t *testing.T) {
	_, st := openThemeSettings(t)
	st.focus = settingsKeyboardFocusColorsTheme
	for _, want := range []string{fm.ThemeMedium, fm.ThemeLight} {
		if !st.stepFocusedHorizontalGroup(1, nil, time.Now()) || st.themeKey() != want {
			t.Fatalf("the arrow key leads to %q, want %q", st.themeKey(), want)
		}
	}
	if options := st.themeOptions(); len(options) != len(kit.Names()) {
		t.Errorf("Settings shows %d of %d themes", len(options), len(kit.Names()))
	}
}

func TestChoosingAThemeAlsoChangesRecentFiles(t *testing.T) {
	ui, st := openThemeSettings(t)
	light := fm.DefaultConfig()
	light.SetTheme(fm.ThemeLight)
	st.setTheme(fm.ThemeLight, time.Now())
	if err := ui.saveSettingsModal(time.Now()); err != nil {
		t.Fatal(err)
	}
	got, want := fm.LoadConfig(ui.configPath).Colors.Filenames.AgeRules, light.Colors.Filenames.AgeRules
	if !slices.Equal(got, want) {
		t.Errorf("recent files are %v, want %v", got, want)
	}
}

func TestTheWindowShowsTheThemeWhileItIsChosen(t *testing.T) {
	ui, st := openThemeSettings(t)
	drawThemeFrame(ui)
	if kit.Colors() != kit.Named(kit.Dark) {
		t.Fatal("the window does not start dark")
	}
	st.setTheme(fm.ThemeMedium, time.Now())
	drawThemeFrame(ui)
	if kit.Colors() != kit.Named(kit.Medium) {
		t.Error("the draft theme is not shown")
	}
	ui.closeSettingsModal()
	drawThemeFrame(ui)
	if kit.Colors() != kit.Named(kit.Dark) {
		t.Error("cancelling keeps the draft theme")
	}
}

func TestSavingSettingsKeepsTheTheme(t *testing.T) {
	ui, st := openThemeSettings(t)
	st.setTheme(fm.ThemeMedium, time.Now())
	if err := ui.saveSettingsModal(time.Now()); err != nil {
		t.Fatal(err)
	}
	if ui.fmCfg.Colors.Theme != fm.ThemeMedium {
		t.Errorf("theme is %q after saving", ui.fmCfg.Colors.Theme)
	}
	if got := fm.LoadConfig(ui.configPath); got.Colors.Theme != fm.ThemeMedium || got.HasOwnColors() {
		t.Errorf("the file has theme %q, own colours %v", got.Colors.Theme, got.HasOwnColors())
	}
	ui.closeSettingsModal()
	drawThemeFrame(ui)
	if kit.Colors() != kit.Named(kit.Medium) {
		t.Error("the saved theme is not shown")
	}
}
