// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package resources

import (
	_ "embed"
	"strings"
)

const (
	EmbeddedHelpSource    = "bundled help"
	EmbeddedLicenseSource = "bundled LICENSE"
	EmbeddedNoticeSource  = "bundled NOTICE"

	EmbeddedFiraCodeNerdFontMonoRegularPath      = "embedded:FiraCodeNerdFontMono-Regular.ttf"
	EmbeddedFiraCodeNerdFontMonoBoldPath         = "embedded:FiraCodeNerdFontMono-Bold.ttf"
	EmbeddedHackNerdFontMonoRegularPath          = "embedded:HackNerdFontMono-Regular.ttf"
	EmbeddedHackNerdFontMonoBoldPath             = "embedded:HackNerdFontMono-Bold.ttf"
	EmbeddedJetBrainsMonoNerdFontMonoRegularPath = "embedded:JetBrainsMonoNerdFontMono-Regular.ttf"
	EmbeddedJetBrainsMonoNerdFontMonoBoldPath    = "embedded:JetBrainsMonoNerdFontMono-Bold.ttf"
	EmbeddedIosevkaNerdFontMonoRegularPath       = "embedded:IosevkaNerdFontMono-Regular.ttf"
	EmbeddedIosevkaNerdFontMonoBoldPath          = "embedded:IosevkaNerdFontMono-Bold.ttf"

	BundledFontFamilyFiraCodeNerdFontMono      = "FiraCode Nerd Font Mono"
	BundledFontFamilyHackNerdFontMono          = "Hack Nerd Font Mono"
	BundledFontFamilyJetBrainsMonoNerdFontMono = "JetBrainsMono Nerd Font Mono"
	BundledFontFamilyIosevkaNerdFontMono       = "Iosevka Nerd Font Mono"
)

type BundledFontFamily struct {
	Name        string
	Label       string
	RegularPath string
	BoldPath    string
	Monospace   bool
}

//go:embed HELP.md
var embeddedHelpMarkdown string

//go:embed LICENSE
var embeddedLicenseText string

//go:embed NOTICE
var embeddedNoticeText string

//go:embed protocols.yaml
var embeddedProtocolsYAML []byte

//go:embed assets/h1_icon_art.png
var embeddedAppIconPNG []byte

//go:embed assets/FiraCodeNerdFontMono-Regular.ttf
var embeddedFiraCodeNerdFontMonoRegular string

//go:embed assets/FiraCodeNerdFontMono-Bold.ttf
var embeddedFiraCodeNerdFontMonoBold string

//go:embed assets/HackNerdFontMono-Regular.ttf
var embeddedHackNerdFontMonoRegular string

//go:embed assets/HackNerdFontMono-Bold.ttf
var embeddedHackNerdFontMonoBold string

//go:embed assets/JetBrainsMonoNerdFontMono-Regular.ttf
var embeddedJetBrainsMonoNerdFontMonoRegular string

//go:embed assets/JetBrainsMonoNerdFontMono-Bold.ttf
var embeddedJetBrainsMonoNerdFontMonoBold string

// The Iosevka files are trimmed: 11 of their 14 MB were glyph variants that the
// app cannot select, and each took 30 MB of memory once parsed. Every character
// is still there. After updating the font, trim it again with HarfBuzz:
//
//	hb-subset --unicodes='*' --notdef-outline --name-IDs='*' --name-languages='*' \
//		--name-legacy --output-file=OUT.ttf IN.ttf
//
//go:embed assets/IosevkaNerdFontMono-Regular.ttf
var embeddedIosevkaNerdFontMonoRegular string

//go:embed assets/IosevkaNerdFontMono-Bold.ttf
var embeddedIosevkaNerdFontMonoBold string

var bundledFontFamilies = []BundledFontFamily{
	{
		Name:        BundledFontFamilyFiraCodeNerdFontMono,
		Label:       "FiraCode",
		RegularPath: EmbeddedFiraCodeNerdFontMonoRegularPath,
		BoldPath:    EmbeddedFiraCodeNerdFontMonoBoldPath,
		Monospace:   true,
	},
	{
		Name:        BundledFontFamilyJetBrainsMonoNerdFontMono,
		Label:       "JetBrains",
		RegularPath: EmbeddedJetBrainsMonoNerdFontMonoRegularPath,
		BoldPath:    EmbeddedJetBrainsMonoNerdFontMonoBoldPath,
		Monospace:   true,
	},
	{
		Name:        BundledFontFamilyHackNerdFontMono,
		Label:       "Hack",
		RegularPath: EmbeddedHackNerdFontMonoRegularPath,
		BoldPath:    EmbeddedHackNerdFontMonoBoldPath,
		Monospace:   true,
	},
	{
		Name:        BundledFontFamilyIosevkaNerdFontMono,
		Label:       "Iosevka",
		RegularPath: EmbeddedIosevkaNerdFontMonoRegularPath,
		BoldPath:    EmbeddedIosevkaNerdFontMonoBoldPath,
		Monospace:   true,
	},
}

func HelpMarkdown() string {
	return embeddedHelpMarkdown
}

func LicenseText() string {
	return embeddedLicenseText
}

func NoticeText() string {
	return embeddedNoticeText
}

// AppIconPNG returns the canonical artwork used by every platform icon path.
func AppIconPNG() []byte {
	return embeddedAppIconPNG
}

func BundledFontFamilies() []BundledFontFamily {
	out := make([]BundledFontFamily, len(bundledFontFamilies))
	copy(out, bundledFontFamilies)
	return out
}

func BundledFontFamilyByName(name string) (BundledFontFamily, bool) {
	for _, family := range bundledFontFamilies {
		if family.Name == name {
			return family, true
		}
	}
	return BundledFontFamily{}, false
}

func IsBundledFontFamily(name string) bool {
	_, ok := BundledFontFamilyByName(name)
	return ok
}

func IsBundledMonospaceFontFamily(name string) bool {
	family, ok := BundledFontFamilyByName(name)
	return ok && family.Monospace
}

// BundledFont returns a private copy for callers that require a byte slice.
func BundledFont(path string) ([]byte, bool) {
	data, ok := bundledFontData(path)
	if !ok {
		return nil, false
	}
	return []byte(data), true
}

// BundledFontReader reads directly from immutable, embedded data. Each parser
// gets an independent offset without copying the entire TTF onto the heap.
func BundledFontReader(path string) (*strings.Reader, bool) {
	data, ok := bundledFontData(path)
	if !ok {
		return nil, false
	}
	return strings.NewReader(data), true
}

func bundledFontData(path string) (string, bool) {
	switch path {
	case EmbeddedFiraCodeNerdFontMonoRegularPath:
		return embeddedFiraCodeNerdFontMonoRegular, true
	case EmbeddedFiraCodeNerdFontMonoBoldPath:
		return embeddedFiraCodeNerdFontMonoBold, true
	case EmbeddedHackNerdFontMonoRegularPath:
		return embeddedHackNerdFontMonoRegular, true
	case EmbeddedHackNerdFontMonoBoldPath:
		return embeddedHackNerdFontMonoBold, true
	case EmbeddedJetBrainsMonoNerdFontMonoRegularPath:
		return embeddedJetBrainsMonoNerdFontMonoRegular, true
	case EmbeddedJetBrainsMonoNerdFontMonoBoldPath:
		return embeddedJetBrainsMonoNerdFontMonoBold, true
	case EmbeddedIosevkaNerdFontMonoRegularPath:
		return embeddedIosevkaNerdFontMonoRegular, true
	case EmbeddedIosevkaNerdFontMonoBoldPath:
		return embeddedIosevkaNerdFontMonoBold, true
	default:
		return "", false
	}
}
