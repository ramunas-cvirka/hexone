// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"hexone/fm"
	"hexone/ui/highlight"
	"hexone/ui/kit"
	"image/color"
	"strings"
)

type fileViewerTheme struct {
	Backdrop           color.NRGBA
	HeaderBg           color.NRGBA
	HeaderText         color.NRGBA
	PanelBg            color.NRGBA
	PanelBorder        color.NRGBA
	Text               color.NRGBA
	HexText            color.NRGBA
	ModifiedText       color.NRGBA
	EditCursorBg       color.NRGBA
	Muted              color.NRGBA
	Hint               color.NRGBA
	Error              color.NRGBA
	StatusAccent       color.NRGBA
	StatusWarn         color.NRGBA
	StatusError        color.NRGBA
	Divider            color.NRGBA
	Selection          color.NRGBA
	StrongSelection    color.NRGBA
	HexSelection       color.NRGBA
	HexStrongSelection color.NRGBA
	ScrollTrack        color.NRGBA
	ScrollTrackHover   color.NRGBA
	ScrollThumb        color.NRGBA
	ScrollThumbHover   color.NRGBA
	ScrollThumbDrag    color.NRGBA
	TooltipBg          color.NRGBA
	TooltipBorder      color.NRGBA
	TooltipText        color.NRGBA
	Separator          color.NRGBA
	OffsetText         color.NRGBA
	ASCIIText          color.NRGBA
	CommandBg          color.NRGBA
	CommandBgHover     color.NRGBA
	CommandBorder      color.NRGBA
	CommandBorderHover color.NRGBA
	CommandText        color.NRGBA
	CommandStaticText  color.NRGBA
	CommandHint        color.NRGBA
	HistoryBg          color.NRGBA
	HistoryBorder      color.NRGBA
	HistoryText        color.NRGBA
	HistoryMuted       color.NRGBA
	HistoryChipBg      color.NRGBA
	HistoryChipBgHover color.NRGBA
	HistoryChipBorder  color.NRGBA
	HistoryChipBorderH color.NRGBA
	HistoryChipText    color.NRGBA
}

func fileViewerThemeFromConfig(cfg *fm.Config) fileViewerTheme {
	palette := filePanePaletteFromConfig(nil)
	if cfg != nil {
		palette = filePanePaletteFromConfig(cfg)
	}
	ui := &UI{fmCfg: cfg}
	popup := ui.filePanePopupTheme()

	baseBg := kit.Mix(palette.PaneBg, palette.CurrentDirBg, 0.12)
	baseBg.A = 0xFF
	if cfg != nil {
		if c, ok := fm.ParseHexColor(strings.TrimSpace(cfg.Viewer.Background)); ok {
			baseBg = c
		}
	}

	baseText := bestContrastColor(baseBg, palette.PaneFg, palette.CurrentDirFg, palette.HoverFg, palette.SelectedFg, popup.Text)
	if cfg != nil {
		if c, ok := fm.ParseHexColor(strings.TrimSpace(cfg.Viewer.Text)); ok {
			baseText = c
		}
	}
	baseText.A = 0xFF
	selectionBase := palette.SelectedBg
	if cfg != nil {
		if c, ok := fm.ParseHexColor(strings.TrimSpace(cfg.Viewer.Selection)); ok {
			selectionBase = c
		}
	}
	selectionBase.A = 0xFF

	backdrop := kit.Mix(baseBg, color.NRGBA{A: 0xFF}, 0.46)
	backdrop.A = 252

	headerBg := kit.Mix(baseBg, popup.Bg, 0.26)
	headerBg.A = 0xFF

	panelBorder := filePaneActiveBorderColor(baseBg)
	panelBorder.A = 0

	headerText := bestContrastColor(headerBg, baseText, popup.Text, palette.CurrentDirFg, palette.SelectedFg)
	headerText.A = 0xFF

	muted := kit.Quiet(baseText, baseBg, 0.38)
	hint := kit.Quiet(baseText, baseBg, 0.52)

	errorText := bestContrastColor(baseBg, color.NRGBA{R: 255, G: 186, B: 186, A: 255}, headerText)
	errorText = kit.Mix(errorText, color.NRGBA{R: 255, G: 164, B: 164, A: 255}, 0.28)
	errorText.A = 0xFF
	onLight := kit.Luminance(baseBg) > kit.Luminance(baseText)
	if onLight {
		errorText = kit.Readable(color.NRGBA{R: 214, G: 58, B: 58, A: 255}, baseBg, 5)
	}

	statusAccent := kit.Mix(headerText, palette.CurrentDirFg, 0.18)
	statusAccent.A = 0xFF
	statusWarn := kit.Mix(bestContrastColor(baseBg, headerText, baseText), color.NRGBA{R: 255, G: 208, B: 136, A: 255}, 0.34)
	statusWarn.A = 0xFF
	statusError := kit.Mix(errorText, color.NRGBA{R: 255, G: 170, B: 170, A: 255}, 0.18)
	statusError.A = 0xFF
	if onLight {
		statusWarn = kit.Readable(color.NRGBA{R: 196, G: 120, B: 20, A: 255}, baseBg, 5)
		statusError = errorText
	}

	divider := kit.Mix(headerText, baseBg, 0.8)
	divider.A = 36

	selectionText := bestContrastColor(selectionBase, popup.ActiveText, popup.HoverText, baseText)
	selection := viewerSelectionFill(baseBg, baseText, selectionBase, 224, 2.2, 4.0)
	strongSelection := viewerSelectionFill(baseBg, baseText, selectionBase, 244, 3.0, 3.0)
	hexSelectionBase := selectionBase
	if cfg != nil {
		if c, ok := fm.ParseHexColor(strings.TrimSpace(cfg.Viewer.HexSelection)); ok {
			hexSelectionBase = c
		}
	}
	hexSelection := viewerSelectionFill(baseBg, baseText, hexSelectionBase, 224, 2.2, 4.0)
	hexStrongSelection := viewerSelectionFill(baseBg, baseText, hexSelectionBase, 244, 3.0, 3.0)

	scrollThumbOverride := ""
	scrollTrackOverride := ""
	if cfg != nil {
		scrollThumbOverride = cfg.Colors.ScrollbarThumb
		scrollTrackOverride = cfg.Colors.ScrollbarTrack
	}
	scrollTrack, scrollTrackHover, scrollThumb, scrollThumbHover, scrollThumbDrag := filePaneScrollbarColors(baseBg, baseText, headerText, popup.HoverText, selectionText, scrollThumbOverride, scrollTrackOverride)

	tooltipBg := kit.Mix(baseBg, popup.Bg, 0.44)
	tooltipBg.A = 255
	tooltipBorder := kit.Mix(panelBorder, popup.Border, 0.56)
	tooltipBorder.A = 88
	tooltipText := bestContrastColor(tooltipBg, headerText, popup.Text, baseText)
	tooltipText.A = 0xFF

	separatorBase := bestContrastColor(baseBg, baseText, headerText, palette.CurrentDirFg, popup.HoverText)
	separator := kit.Mix(separatorBase, baseBg, 0.48)
	separator.A = 176
	offsetText := kit.Quiet(headerText, baseBg, 0.40)
	hexText := baseText
	asciiText := kit.Mix(baseText, palette.CurrentDirFg, 0.22)
	asciiText.A = 0xFF
	modifiedText := color.NRGBA{R: 255, G: 158, B: 170, A: 255}
	modifiedTextDark := color.NRGBA{R: 160, G: 24, B: 48, A: 255}
	if kit.Contrast(baseBg, modifiedTextDark) > kit.Contrast(baseBg, modifiedText) {
		modifiedText = modifiedTextDark
	}
	modifiedText.A = 0xFF
	editCursorBg := kit.Mix(baseBg, color.NRGBA{R: 92, G: 214, B: 255, A: 255}, 0.18)
	editCursorBg.A = 0xFF
	if cfg != nil {
		if c, ok := fm.ParseHexColor(strings.TrimSpace(cfg.Viewer.HexOffsetText)); ok {
			offsetText = c
		}
		if c, ok := fm.ParseHexColor(strings.TrimSpace(cfg.Viewer.HexBytesText)); ok {
			hexText = c
		}
		if c, ok := fm.ParseHexColor(strings.TrimSpace(cfg.Viewer.HexASCIIText)); ok {
			asciiText = c
		}
	}

	commandBg := kit.Mix(baseBg, palette.CurrentDirBg, 0.32)
	commandBg.A = 0xFF
	commandBgHover := kit.Mix(commandBg, palette.HoverBg, 0.42)
	commandBgHover.A = 0xFF
	commandBorder := kit.Mix(panelBorder, palette.CurrentDirFg, 0.26)
	commandBorder.A = 132
	commandBorderHover := kit.Mix(commandBorder, popup.HoverText, 0.32)
	commandBorderHover.A = 168
	commandText := bestContrastColor(commandBg, baseText, palette.CurrentDirFg, popup.Text)
	commandText.A = 0xFF
	commandStaticText := kit.Mix(commandText, popup.ActiveText, 0.34)
	if kit.Contrast(commandBg, commandStaticText) < kit.Contrast(commandBg, commandText) {
		commandStaticText = bestContrastColor(commandBg, popup.ActiveText, popup.HoverText, commandText)
	}
	commandStaticText.A = 0xFF
	commandHint := kit.Quiet(commandText, commandBg, 0.40)

	historyBg := kit.Mix(baseBg, popup.Bg, 0.34)
	historyBg.A = 0xFF
	historyText := bestContrastColor(historyBg, baseText, popup.Text, headerText)
	historyText.A = 0xFF
	historyBorder := kit.Mix(historyText, historyBg, 0.74)
	historyBorder.A = 78
	historyMuted := kit.Quiet(historyText, historyBg, 0.44)
	historyChipBg := kit.Mix(historyBg, historyText, 0.08)
	historyChipBg.A = 0xFF
	historyChipBgHover := kit.Mix(historyChipBg, historyText, 0.09)
	historyChipBgHover.A = 0xFF
	historyChipBorder := kit.Mix(historyText, historyChipBg, 0.70)
	historyChipBorder.A = 86
	historyChipBorderH := kit.Mix(historyText, historyChipBgHover, 0.54)
	historyChipBorderH.A = 122
	historyChipText := bestContrastColor(historyChipBg, commandText, historyText, popup.Text)
	historyChipText.A = 0xFF

	return fileViewerTheme{
		Backdrop:           backdrop,
		HeaderBg:           headerBg,
		HeaderText:         headerText,
		PanelBg:            baseBg,
		PanelBorder:        panelBorder,
		Text:               baseText,
		HexText:            hexText,
		ModifiedText:       modifiedText,
		EditCursorBg:       editCursorBg,
		Muted:              muted,
		Hint:               hint,
		Error:              errorText,
		StatusAccent:       statusAccent,
		StatusWarn:         statusWarn,
		StatusError:        statusError,
		Divider:            divider,
		Selection:          selection,
		StrongSelection:    strongSelection,
		HexSelection:       hexSelection,
		HexStrongSelection: hexStrongSelection,
		ScrollTrack:        scrollTrack,
		ScrollTrackHover:   scrollTrackHover,
		ScrollThumb:        scrollThumb,
		ScrollThumbHover:   scrollThumbHover,
		ScrollThumbDrag:    scrollThumbDrag,
		TooltipBg:          tooltipBg,
		TooltipBorder:      tooltipBorder,
		TooltipText:        tooltipText,
		Separator:          separator,
		OffsetText:         offsetText,
		ASCIIText:          asciiText,
		CommandBg:          commandBg,
		CommandBgHover:     commandBgHover,
		CommandBorder:      commandBorder,
		CommandBorderHover: commandBorderHover,
		CommandText:        commandText,
		CommandStaticText:  commandStaticText,
		CommandHint:        commandHint,
		HistoryBg:          historyBg,
		HistoryBorder:      historyBorder,
		HistoryText:        historyText,
		HistoryMuted:       historyMuted,
		HistoryChipBg:      historyChipBg,
		HistoryChipBgHover: historyChipBgHover,
		HistoryChipBorder:  historyChipBorder,
		HistoryChipBorderH: historyChipBorderH,
		HistoryChipText:    historyChipText,
	}
}

// viewerSelectionFill keeps a configured selection hue where possible, then
// moves it toward black or white only as far as needed for the composited fill
// to stand apart from the panel while retaining readable selected text.
func viewerSelectionFill(bg, textColor, base color.NRGBA, alpha uint8, minBGContrast, minTextContrast float64) color.NRGBA {
	bg.A = 0xFF
	textColor.A = 0xFF
	base.A = 0xFF
	targets := [...]color.NRGBA{
		{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
		{A: 0xFF},
	}

	fallback := base
	fallback.A = alpha
	chosen := fallback
	bestDistance := float32(2)
	bestBalance := -1.0
	found := false
	for _, target := range targets {
		const searchSteps = 20
		for step := 0; step <= searchSteps; step++ {
			distance := float32(step) / searchSteps
			candidate := kit.Mix(base, target, distance)
			candidate.A = alpha
			rendered := kit.Over(bg, candidate)
			bgContrast := kit.Contrast(bg, rendered)
			textContrast := kit.Contrast(rendered, textColor)
			balance := min(bgContrast/minBGContrast, textContrast/minTextContrast)
			if balance > bestBalance {
				fallback = candidate
				bestBalance = balance
			}
			if bgContrast >= minBGContrast && textContrast >= minTextContrast && distance < bestDistance {
				chosen = candidate
				bestDistance = distance
				found = true
			}
		}
	}
	if found {
		return chosen
	}
	return fallback
}

func (ui *UI) fileViewerTheme() fileViewerTheme {
	if ui == nil {
		return fileViewerThemeFromConfig(nil)
	}
	return fileViewerThemeFromConfig(ui.fmCfg)
}

func (theme fileViewerTheme) syntaxColors() highlight.Colors {
	return highlight.Colors{Background: theme.PanelBg, Text: theme.Text, Muted: theme.Muted, Error: theme.Error}
}
