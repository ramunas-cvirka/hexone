// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	resources "hexone"
	"maps"

	"gioui.org/font"
	"gioui.org/text"
	"gioui.org/widget/material"
	fontapi "github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
)

// Parsed font data is immutable. Give each Gio shaper its own mutable face,
// including the temporary shaper used for the font picker.
type bundledFace struct{ data *fontapi.Font }

func (f bundledFace) Face() *fontapi.Face { return fontapi.NewFace(f.data) }

func bundledLoader(path string) *opentype.Loader {
	src, ok := resources.BundledFontReader(path)
	if !ok {
		panic("missing bundled font: " + path)
	}
	loader, err := opentype.NewLoader(src)
	if err != nil {
		panic(fmt.Errorf("load %s: %w", path, err))
	}
	return loader
}

func parseBundledFace(path string) bundledFace {
	data, err := fontapi.NewFont(bundledLoader(path))
	if err != nil {
		panic(fmt.Errorf("parse %s: %w", path, err))
	}
	return bundledFace{data}
}

type fontSelection struct {
	pane, chrome, path, tabs, viewer, terminal font.Typeface
}

type bundledFonts struct {
	selection fontSelection
	faces     map[font.Font]bundledFace
	coverage  map[string]fontapi.Cmap
}

// NewTheme enables bundled fonts for this window. Tests and other callers
// that supply their own Gio theme retain their own choice of shaper.
func (ui *UI) NewTheme() *material.Theme {
	th := material.NewTheme()
	ui.fonts = &bundledFonts{}
	ui.syncThemeRuntime(th)
	return th
}

func regular(face font.Typeface) font.Font { return font.Font{Typeface: face} }
func bold(face font.Typeface) font.Font    { return font.Font{Typeface: face, Weight: font.Bold} }

func (f *bundledFonts) sync(th *material.Theme, ui *UI) {
	selection := fontSelection{
		pane: ui.mainTypeface(), chrome: ui.interfaceTypeface(),
		path: ui.currentDirTypeface(), tabs: ui.tabStripTypeface(),
		viewer: ui.viewerTypeface(), terminal: ui.terminalBaseTypeface(),
	}
	if f.selection == selection {
		return
	}
	f.selection = selection
	// Tabs and path labels use Normal or Medium. Gio resolves Medium to
	// Regular in these two-weight families.
	required := []font.Font{
		regular(selection.pane), bold(selection.pane),
		regular(selection.chrome), bold(selection.chrome),
		regular(selection.path), regular(selection.tabs),
		// Iosevka has every symbol of the interface and by far the most others.
		// The shaper takes from it what the chosen fonts lack.
		regular(resources.BundledFontFamilyIosevkaNerdFontMono),
		bold(resources.BundledFontFamilyIosevkaNerdFontMono),
	}
	previous := f.faces
	f.faces = make(map[font.Font]bundledFace)
	for _, face := range required {
		if parsed, ok := previous[face]; ok {
			f.faces[face] = parsed
		}
	}
	f.add(required...)
	th.Shaper = f.shaper()
}

// Gio fixes a shaper's font collection at construction. Only rebuild when
// entering a surface that needs a previously unused face.
func (f *bundledFonts) ensure(th *material.Theme, faces ...font.Font) {
	if f != nil && f.add(faces...) {
		th.Shaper = f.shaper()
	}
}

func (f *bundledFonts) add(faces ...font.Font) bool {
	changed := false
	for _, face := range faces {
		if _, ok := f.faces[face]; ok {
			continue
		}
		family, ok := resources.BundledFontFamilyByName(string(face.Typeface))
		if !ok {
			continue
		}
		path := family.RegularPath
		if face.Weight == font.Bold {
			path = family.BoldPath
		}
		f.faces[face] = parseBundledFace(path)
		changed = true
	}
	return changed
}

func (f *bundledFonts) shaper() *text.Shaper {
	collection := make([]text.FontFace, 0, len(f.faces))
	// Preserve the bundled fallback order regardless of activation order.
	for _, family := range resources.BundledFontFamilies() {
		face := font.Typeface(family.Name)
		for _, key := range []font.Font{regular(face), bold(face)} {
			if parsed, ok := f.faces[key]; ok {
				collection = append(collection, text.FontFace{Font: key, Face: parsed})
			}
		}
	}
	return text.NewShaper(text.WithCollection(collection))
}

func (f *bundledFonts) previewShaper() *text.Shaper {
	preview := bundledFonts{faces: maps.Clone(f.faces)}
	for _, family := range resources.BundledFontFamilies() {
		preview.add(regular(font.Typeface(family.Name)))
	}
	return preview.shaper()
}

// The terminal explicitly requests all four families in fallback order.
// Inspect just the character maps for missing symbols, instead of parsing
// every outline and layout table when a shell first displays Unicode.
func (f *bundledFonts) ensureTerminalFallbacks(th *material.Theme, grid []TerminalCell) {
	primary := f.selection.terminal
	normal, heavy := f.faces[regular(primary)].data, f.faces[bold(primary)].data
	if normal == nil || heavy == nil {
		return
	}
	var families []resources.BundledFontFamily
	changed := false
	for _, cell := range grid {
		if cell.Rune < 128 {
			continue
		}
		face := normal
		if cell.Bold {
			face = heavy
		}
		if _, ok := face.Cmap.Lookup(cell.Rune); ok {
			continue
		}
		if families == nil {
			families = resources.BundledFontFamilies()
		}
		for _, family := range families {
			key, path := regular(font.Typeface(family.Name)), family.RegularPath
			if cell.Bold {
				key.Weight = font.Bold
				path = family.BoldPath
			}
			if key.Typeface == primary {
				continue
			}
			if loaded, ok := f.faces[key]; ok {
				if _, found := loaded.data.Cmap.Lookup(cell.Rune); found {
					break
				}
				continue
			}
			if f.covers(path, cell.Rune) {
				f.add(key)
				changed = true
				break
			}
		}
	}
	if changed {
		th.Shaper = f.shaper()
	}
}

func (f *bundledFonts) covers(path string, r rune) bool {
	if f.coverage == nil {
		f.coverage = make(map[string]fontapi.Cmap)
	}
	cmap, ok := f.coverage[path]
	if !ok {
		raw, err := bundledLoader(path).RawTable(opentype.MustNewTag("cmap"))
		if err != nil {
			panic(err)
		}
		table, _, err := tables.ParseCmap(raw)
		if err != nil {
			panic(err)
		}
		cmap, _, err = fontapi.ProcessCmap(table, 0)
		if err != nil {
			panic(err)
		}
		f.coverage[path] = cmap
	}
	_, ok = cmap.Lookup(r)
	return ok
}
