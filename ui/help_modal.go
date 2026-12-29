// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	resources "hexone"
	"hexone/buildinfo"
	"hexone/ui/kit"
	"hexone/ui/widget/table"
	"image"
	"image/color"
	"strings"
	"time"

	uitheme "hexone/ui/theme"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type helpBlockKind uint8

const (
	helpBlockParagraph helpBlockKind = iota
	helpBlockBullets
	helpBlockCode
	helpBlockHeading
)

type helpBlock struct {
	Kind  helpBlockKind
	Text  string
	Items []string
	Level int
}

type helpSection struct {
	Title  string
	Blocks []helpBlock
}

type helpDocument struct {
	Title      string
	SourcePath string
	LoadErr    string
	Sections   []helpSection
}

type helpModalState struct {
	backdropClick widget.Clickable
	closeClick    widget.Clickable
	sectionClicks []widget.Clickable
	bodyList      widget.List
	doc           helpDocument
	activeSection int
	section       kit.Choice
	wantKeyFocus  bool
	keyTag        struct{}
	codeBlocks    map[string]*widget.Selectable
}

type helpInlineToken struct {
	Text string
	Code bool
}

type helpModalTheme struct {
	popup         kit.PopupColors
	shellBg       color.NRGBA
	shellBorder   color.NRGBA
	navBg         color.NRGBA
	navSliderBg   color.NRGBA
	headingText   color.NRGBA
	bulletText    color.NRGBA
	codeText      color.NRGBA
	codeSelection color.NRGBA
	chipBg        color.NRGBA
	chipBorder    color.NRGBA
	chipText      color.NRGBA
}

func (ui *UI) helpModalColors() helpModalTheme {
	popup := ui.filePanePopupTheme()

	shellBg := kit.Mix(popup.Bg, popup.ButtonBg, 0.28)
	shellBg.A = 248
	shellBorder := kit.Mix(popup.Border, popup.ButtonBorder, 0.35)
	shellBorder.A = 78

	navBg := kit.Mix(popup.Bg, popup.ButtonBg, 0.62)
	navBg.A = 244
	navSliderBg := kit.Mix(popup.ButtonBg, popup.ActiveBg, 0.86)
	navSliderBg.A = 248

	headingText := kit.Mix(popup.Text, popup.Title, 0.42)
	bulletText := kit.Mix(popup.Text, popup.ActiveText, 0.58)

	codeText := kit.Mix(popup.Text, popup.Title, 0.18)
	codeSelection := popup.ActiveBg
	codeSelection.A = 136

	chipText := kit.Mix(popup.Text, popup.HoverText, 0.2)
	if kit.Luminance(popup.Bg) > kit.Luminance(popup.Text) {
		chipText = popup.Text
	}
	chipBg := kit.Readable(kit.Mix(popup.ButtonBg, popup.HoverBg, 0.36), chipText, 7.1)
	chipBg.A = 248
	chipBorder := kit.Mix(popup.ButtonBorder, popup.HoverText, 0.16)
	chipBorder.A = 86

	return helpModalTheme{
		popup:         popup,
		shellBg:       shellBg,
		shellBorder:   shellBorder,
		navBg:         navBg,
		navSliderBg:   navSliderBg,
		headingText:   headingText,
		bulletText:    bulletText,
		codeText:      codeText,
		codeSelection: codeSelection,
		chipBg:        chipBg,
		chipBorder:    chipBorder,
		chipText:      chipText,
	}
}

func (ui *UI) openHelpModal() {
	if ui == nil {
		return
	}
	ui.closeFunctionBarToolsMenu()
	st := ui.helpModal
	if st == nil {
		st = &helpModalState{}
	}
	st.doc = loadHelpDocument()
	st.ensureSectionClicks(len(st.doc.Sections))
	if st.activeSection < 0 || st.activeSection >= len(st.doc.Sections) {
		st.activeSection = 0
	}
	st.bodyList = widget.List{List: layout.List{Axis: layout.Vertical}}
	st.codeBlocks = nil
	st.wantKeyFocus = true
	ui.helpModal = st
}

func (ui *UI) closeHelpModal() {
	if ui == nil {
		return
	}
	ui.helpModal = nil
}

func (st *helpModalState) ensureSectionClicks(n int) {
	if st == nil || n <= 0 {
		return
	}
	if len(st.sectionClicks) >= n {
		return
	}
	st.sectionClicks = append(st.sectionClicks, make([]widget.Clickable, n-len(st.sectionClicks))...)
}

func loadHelpDocument() helpDocument {
	doc := parseHelpDocument(resources.EmbeddedHelpSource, resources.HelpMarkdown())
	if strings.TrimSpace(doc.Title) == "" {
		doc = parseHelpDocument(resources.EmbeddedHelpSource, fallbackHelpMarkdown())
	}
	appendHelpPlainTextSection(&doc, "License", resources.LicenseText())
	appendHelpPlainTextSection(&doc, "Notice", resources.NoticeText())
	return doc
}

func appendHelpPlainTextSection(doc *helpDocument, title, raw string) {
	if doc == nil {
		return
	}
	trimmed := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	if trimmed == "" {
		return
	}
	doc.Sections = append(doc.Sections, helpSection{
		Title: title,
		Blocks: []helpBlock{
			{
				Kind: helpBlockCode,
				Text: trimmed,
			},
		},
	})
}

func parseHelpDocument(path, raw string) helpDocument {
	doc := helpDocument{
		Title:      "Help",
		SourcePath: path,
	}

	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	current := helpSection{Title: "Overview"}
	var paragraph []string
	var bullets []string
	var code []string
	inCode := false

	flushParagraph := func() {
		if len(paragraph) == 0 {
			return
		}
		current.Blocks = append(current.Blocks, helpBlock{
			Kind: helpBlockParagraph,
			Text: strings.Join(paragraph, " "),
		})
		paragraph = nil
	}
	flushBullets := func() {
		if len(bullets) == 0 {
			return
		}
		items := make([]string, len(bullets))
		copy(items, bullets)
		current.Blocks = append(current.Blocks, helpBlock{
			Kind:  helpBlockBullets,
			Items: items,
		})
		bullets = nil
	}
	flushCode := func() {
		if len(code) == 0 {
			return
		}
		current.Blocks = append(current.Blocks, helpBlock{
			Kind: helpBlockCode,
			Text: strings.Join(code, "\n"),
		})
		code = nil
	}
	flushAll := func() {
		flushParagraph()
		flushBullets()
		flushCode()
	}
	pushSection := func() {
		flushAll()
		if strings.TrimSpace(current.Title) == "" {
			current.Title = "Overview"
		}
		if len(current.Blocks) == 0 {
			return
		}
		doc.Sections = append(doc.Sections, current)
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if inCode {
				flushCode()
				inCode = false
			} else {
				flushParagraph()
				flushBullets()
				inCode = true
			}
			continue
		}
		if inCode {
			code = append(code, line)
			continue
		}
		if trimmed == "" {
			flushParagraph()
			flushBullets()
			continue
		}
		if level, title, ok := parseHelpHeading(trimmed); ok {
			flushAll()
			switch level {
			case 1:
				doc.Title = title
			case 2:
				pushSection()
				current = helpSection{Title: title}
			default:
				current.Blocks = append(current.Blocks, helpBlock{
					Kind:  helpBlockHeading,
					Text:  title,
					Level: level,
				})
			}
			continue
		}
		if item, ok := parseHelpBullet(trimmed); ok {
			flushParagraph()
			bullets = append(bullets, item)
			continue
		}
		paragraph = append(paragraph, trimmed)
	}

	pushSection()
	if len(doc.Sections) == 0 {
		doc.Sections = append(doc.Sections, helpSection{
			Title: "Overview",
			Blocks: []helpBlock{{
				Kind: helpBlockParagraph,
				Text: "No help content is available yet.",
			}},
		})
	}
	if strings.TrimSpace(doc.Title) == "" {
		doc.Title = "Help"
	}
	if doc.Sections[0].Title == "" {
		doc.Sections[0].Title = "Overview"
	}
	return doc
}

func parseHelpHeading(line string) (int, string, bool) {
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	if level == 0 || level >= len(line) || line[level] != ' ' {
		return 0, "", false
	}
	title := strings.TrimSpace(line[level:])
	if title == "" {
		return 0, "", false
	}
	return level, title, true
}

func parseHelpBullet(line string) (string, bool) {
	if len(line) < 3 {
		return "", false
	}
	switch line[0] {
	case '-', '*', '+':
		if line[1] == ' ' {
			item := strings.TrimSpace(line[2:])
			if item != "" {
				return item, true
			}
		}
	}
	return "", false
}

func fallbackHelpMarkdown() string {
	return "# Hexone Help\n\n" +
		"## Overview\n\n" +
		"Hexone is a keyboard-focused file manager with extra protocol and text tools.\n\n" +
		"## Basics\n\n" +
		"- Press F1 to open or close this help window.\n" +
		"- Press Esc to close dialogs or return to the file manager.\n" +
		"- Press F3 to open the viewer for the current selection.\n" +
		"- Press F4 to open the current file with the system association.\n"
}

func helpSectionKey(index int) string {
	return fmt.Sprintf("help-section-%d", index)
}

func helpCodeBlockKey(sectionIndex, blockIndex int) string {
	return fmt.Sprintf("help-code-%d-%d", sectionIndex, blockIndex)
}

func (st *helpModalState) setActiveSection(next int, now time.Time) bool {
	if st == nil || len(st.doc.Sections) == 0 {
		return false
	}
	if next < 0 {
		next = 0
	}
	if max := len(st.doc.Sections) - 1; next > max {
		next = max
	}
	if st.activeSection == next {
		return false
	}
	st.section.From(helpSectionKey(st.activeSection), now)
	st.activeSection = next
	st.bodyList = widget.List{List: layout.List{Axis: layout.Vertical}}
	st.wantKeyFocus = true
	st.section.SetPulse(helpSectionKey(next), now)
	return true
}

func (st *helpModalState) codeSelectable(sectionIndex, blockIndex int) *widget.Selectable {
	if st == nil {
		return nil
	}
	if st.codeBlocks == nil {
		st.codeBlocks = make(map[string]*widget.Selectable)
	}
	key := helpCodeBlockKey(sectionIndex, blockIndex)
	if sel, ok := st.codeBlocks[key]; ok {
		return sel
	}
	sel := &widget.Selectable{}
	st.codeBlocks[key] = sel
	return sel
}

func (ui *UI) layoutHelpModal(th *material.Theme, gtx layout.Context) layout.Dimensions {
	st := ui.helpModal
	if st == nil {
		return layout.Dimensions{}
	}
	theme := ui.helpModalColors()
	event.Op(gtx.Ops, &st.keyTag)
	if st.wantKeyFocus {
		gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
		st.wantKeyFocus = false
	}

	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameEscape},
			key.Filter{Name: key.NameF1},
		)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press || ke.Modifiers != 0 {
			continue
		}
		if ke.Name == key.NameEscape || ke.Name == key.NameF1 {
			ui.closeHelpModal()
			return layout.Dimensions{}
		}
	}
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &st.keyTag},
			key.Filter{Focus: &st.keyTag, Name: key.NameUpArrow},
			key.Filter{Focus: &st.keyTag, Name: key.NameDownArrow},
		)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press || ke.Modifiers != 0 {
			continue
		}
		next := st.activeSection
		switch ke.Name {
		case key.NameUpArrow:
			next--
		case key.NameDownArrow:
			next++
		default:
			continue
		}
		if st.setActiveSection(next, gtx.Now) {
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	for st.backdropClick.Clicked(gtx) {
	}
	if st.closeClick.Clicked(gtx) {
		ui.closeHelpModal()
		return layout.Dimensions{}
	}
	for i := range st.doc.Sections {
		for st.sectionClicks[i].Clicked(gtx) {
			if st.setActiveSection(i, gtx.Now) {
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}

	dims := kit.Dialog{Width: 900, MinWidth: 560, Height: responsiveModalHeight(gtx, gtx.Constraints.Max.Y-2*gtx.Dp(kit.DialogMargin))}.Layout(gtx, &st.backdropClick, func(gtx layout.Context) layout.Dimensions {
		style := ui.settingsStyle(th)
		return style.Column(gtx, st.doc.Title, &st.closeClick, nil,
			layout.Rigid(style.Caption(buildinfo.HelpVersionText()+"  ·  Up/Down switches topics. F1 or Esc closes help.").Layout),
			kit.Gap(kit.SpaceL),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return ui.layoutHelpModalBody(th, gtx, st, theme)
			}),
		)
	})
	return dims
}

func (ui *UI) layoutHelpModalBody(th *material.Theme, gtx layout.Context, st *helpModalState, theme helpModalTheme) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.FixedWidth(gtx, gtx.Dp(unit.Dp(146)), func(gtx layout.Context) layout.Dimensions {
				return ui.layoutHelpSectionTabs(th, gtx, st)
			})
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
		layout.Rigid(kit.VerticalDivider),
		layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return ui.layoutHelpSectionContent(th, gtx, st, theme)
		}),
	)
}

func (ui *UI) layoutHelpSectionTabs(th *material.Theme, gtx layout.Context, st *helpModalState) layout.Dimensions {
	options := make([]kit.Option, 0, len(st.doc.Sections))
	for i, section := range st.doc.Sections {
		options = append(options, kit.Option{Key: helpSectionKey(i), Label: section.Title, Click: &st.sectionClicks[i]})
	}
	return ui.settingsStyle(th).Nav(gtx, &st.section, helpSectionKey(st.activeSection), false, options)
}

func (ui *UI) layoutHelpSectionContent(th *material.Theme, gtx layout.Context, st *helpModalState, theme helpModalTheme) layout.Dimensions {
	if st.activeSection < 0 || st.activeSection >= len(st.doc.Sections) {
		return layout.Dimensions{}
	}
	section := st.doc.Sections[st.activeSection]
	return layout.Inset{Top: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		list := settingsScrollableListStyle(th, &st.bodyList)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return list.Layout(gtx, len(section.Blocks), func(gtx layout.Context, index int) layout.Dimensions {
					return layout.Inset{Right: unit.Dp(6), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return ui.layoutHelpBlock(th, gtx, st, theme, st.activeSection, index, section.Blocks[index])
					})
				})
			}),
		)
	})
}

func (ui *UI) layoutHelpBlock(th *material.Theme, gtx layout.Context, st *helpModalState, theme helpModalTheme, sectionIndex, blockIndex int, block helpBlock) layout.Dimensions {
	switch block.Kind {
	case helpBlockHeading:
		return ui.layoutHelpInlineText(
			th,
			gtx,
			block.Text,
			ui.scaleModalFontSize(11),
			theme.headingText,
			font.Bold,
		)
	case helpBlockBullets:
		children := make([]layout.FlexChild, 0, len(block.Items))
		for _, item := range block.Items {
			item := item
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							bullet := material.Body2(th, "•")
							bullet.Font.Typeface = ui.interfaceTypeface()
							bullet.TextSize = ui.scaleModalFontSize(10)
							bullet.Color = theme.bulletText
							return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, bullet.Layout)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return ui.layoutHelpInlineText(
								th,
								gtx,
								item,
								ui.scaleModalFontSize(10),
								theme.popup.Text,
								font.Normal,
							)
						}),
					)
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	case helpBlockCode:
		return layout.Inset{Left: unit.Dp(4), Right: unit.Dp(4), Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Body2(th, block.Text)
			lbl.Font.Typeface = ui.interfaceTypeface()
			lbl.TextSize = ui.scaleModalFontSize(9)
			lbl.Color = theme.codeText
			lbl.SelectionColor = theme.codeSelection
			lbl.State = st.codeSelectable(sectionIndex, blockIndex)
			return lbl.Layout(gtx)
		})
	default:
		return ui.layoutHelpInlineText(
			th,
			gtx,
			block.Text,
			ui.scaleModalFontSize(10),
			theme.popup.Text,
			font.Normal,
		)
	}
}

func parseHelpInlineTokens(text string) []helpInlineToken {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var out []helpInlineToken
	appendPlain := func(chunk string) {
		for _, field := range strings.Fields(chunk) {
			if field == "" {
				continue
			}
			out = append(out, helpInlineToken{Text: field})
		}
	}
	for len(text) > 0 {
		start := strings.IndexByte(text, '`')
		if start < 0 {
			appendPlain(text)
			break
		}
		appendPlain(text[:start])
		text = text[start+1:]
		end := strings.IndexByte(text, '`')
		if end < 0 {
			appendPlain(text)
			break
		}
		code := strings.TrimSpace(text[:end])
		if code != "" {
			out = append(out, helpInlineToken{Text: code, Code: true})
		}
		text = text[end+1:]
	}
	return out
}

func (ui *UI) layoutHelpInlineText(th *material.Theme, gtx layout.Context, text string, size unit.Sp, fg color.NRGBA, weight font.Weight) layout.Dimensions {
	tokens := parseHelpInlineTokens(text)
	if len(tokens) == 0 {
		return layout.Dimensions{}
	}
	spaceW := gtx.Dp(unit.Dp(5))
	if spaceW < 2 {
		spaceW = 2
	}
	maxW := gtx.Constraints.Max.X
	if maxW <= 0 {
		maxW = 1 << 20
	}

	rows := make([][]helpInlineToken, 1)
	rowW := 0
	for _, tok := range tokens {
		tokW := ui.measureHelpInlineToken(gtx, th, tok, size, weight).X
		nextW := tokW
		if len(rows[len(rows)-1]) > 0 {
			nextW += spaceW
		}
		if len(rows[len(rows)-1]) > 0 && rowW+nextW > maxW {
			rows = append(rows, nil)
			rowW = 0
			nextW = tokW
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], tok)
		rowW += nextW
	}

	children := make([]layout.FlexChild, 0, len(rows)*2)
	for i, row := range rows {
		row := row
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			rowChildren := make([]layout.FlexChild, 0, len(row)*2)
			for j, tok := range row {
				tok := tok
				if j > 0 {
					rowChildren = append(rowChildren, layout.Rigid(layout.Spacer{Width: unit.Dp(5)}.Layout))
				}
				rowChildren = append(rowChildren, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if tok.Code {
						return ui.layoutHelpInlineCodeChip(th, gtx, tok.Text, size)
					}
					lbl := material.Body2(th, tok.Text)
					lbl.Font.Typeface = ui.interfaceTypeface()
					lbl.Font.Weight = weight
					lbl.TextSize = size
					lbl.Color = fg
					return lbl.Layout(gtx)
				}))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, rowChildren...)
		}))
		if i < len(rows)-1 {
			children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(3)}.Layout))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (ui *UI) measureHelpInlineToken(gtx layout.Context, th *material.Theme, tok helpInlineToken, size unit.Sp, weight font.Weight) image.Point {
	if tok.Code {
		return measureWidgetUnconstrained(gtx, func(gtx layout.Context) layout.Dimensions {
			return ui.layoutHelpInlineCodeChip(th, gtx, tok.Text, size)
		}).Size
	}
	lbl := material.Body2(th, tok.Text)
	lbl.Font.Typeface = ui.interfaceTypeface()
	lbl.Font.Weight = weight
	lbl.TextSize = size
	return kit.MeasureLabel(gtx, lbl).Size
}

func helpInlineCodeChipMode(text string) (table.Mode, bool) {
	switch strings.TrimSpace(text) {
	case "mode:full":
		return table.ModeFull, true
	case "mode:brief":
		return table.ModeBrief, true
	default:
		return 0, false
	}
}

func (ui *UI) helpInlineCodeChipIcon(text string) *widget.Icon {
	switch strings.TrimSpace(text) {
	case "☆":
		return uitheme.FavoriteIcon(false)
	case "★":
		return uitheme.FavoriteIcon(true)
	default:
		return nil
	}
}

func (ui *UI) layoutHelpInlineCodeChip(th *material.Theme, gtx layout.Context, text string, size unit.Sp) layout.Dimensions {
	theme := ui.helpModalColors()
	mode, hasMode := helpInlineCodeChipMode(text)
	icon := ui.helpInlineCodeChipIcon(text)
	contentH := 0
	if hasMode || icon != nil {
		contentH = gtx.Sp(size)
		if min := gtx.Dp(unit.Dp(12)); contentH < min {
			contentH = min
		}
	} else {
		lbl := material.Body2(th, text)
		lbl.Font.Typeface = ui.interfaceTypeface()
		lbl.Font.Weight = font.Bold
		lbl.TextSize = size
		contentH = kit.MeasureLabel(gtx, lbl).Size.Y
	}
	chipH := contentH + gtx.Dp(unit.Dp(4))
	if min := gtx.Dp(unit.Dp(18)); chipH < min {
		chipH = min
	}
	return kit.FillFlat(
		gtx,
		theme.chipBg,
		theme.chipBorder,
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.FixedHeight(gtx, chipH, func(gtx layout.Context) layout.Dimensions {
					if hasMode {
						iconSize := image.Pt(int(float32(contentH)*16/11+0.5), contentH)
						if iconSize.X < gtx.Dp(unit.Dp(16)) {
							iconSize.X = gtx.Dp(unit.Dp(16))
						}
						if iconSize.Y < gtx.Dp(unit.Dp(11)) {
							iconSize.Y = gtx.Dp(unit.Dp(11))
						}
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							iconGtx := gtx
							iconGtx.Constraints = layout.Exact(iconSize)
							return layoutFilePaneModeGlyph(iconGtx, mode, theme.chipText)
						})
					}
					if icon != nil {
						iconSize := contentH
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							iconGtx := gtx
							iconGtx.Constraints = layout.Exact(image.Pt(iconSize, iconSize))
							icon.Layout(iconGtx, theme.chipText)
							return layout.Dimensions{Size: image.Pt(iconSize, iconSize)}
						})
					}
					lbl := material.Body2(th, text)
					lbl.Font.Typeface = ui.interfaceTypeface()
					lbl.Font.Weight = font.Bold
					lbl.TextSize = size
					lbl.Color = theme.chipText
					return kit.CenteredLabel(gtx, lbl)
				})
			})
		},
	)
}
