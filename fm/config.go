// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package fm

import (
	"errors"
	"fmt"
	resources "hexone"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

const (
	defaultApproxCharPx       = 8
	defaultNameKeepStartChars = 6
	defaultNameCompactMarker  = ".."
	defaultColumnPadDp        = 4
	defaultFullColumnGapDp    = 12
	// Brief mode already has left/right cell padding; keep the explicit
	// inter-column gap at zero so the visible separation stays near 1ch.
	defaultBriefGapDp           = 0
	defaultNameIconReserveDp    = 14
	defaultNameChars            = 20.0
	defaultBriefChars           = 16.0
	defaultNameMinWidthDp       = 52
	defaultPermWidthChars       = 9.5
	defaultOctalWidthChars      = 4.5
	defaultSizeWidthChars       = 7.5
	defaultDateWidthChars       = 15.0
	defaultNameTextReserveDp    = defaultApproxCharPx/2 + 2
	configBackupSuffix          = ".bak"
	defaultTerminalHeightRows   = 24
	minTerminalHeightRows       = 4
	defaultTerminalPreviewStart = 0
	defaultTerminalPreviewEnd   = 2
	defaultViewerPreviewStart   = 0
	defaultViewerPreviewEnd     = 2
	defaultViewerHexPreviewRows = 2
	maxViewerHexPreviewRows     = 8
	minTerminalPreviewOffset    = -8
	maxTerminalPreviewOffset    = 8
	// This is only a malformed-config safety limit. The interactive terminal
	// ceiling is derived from 75% of the available pane height.
	maxTerminalHeightRows  = 512
	defaultTabMinWidthDp   = 72
	defaultTabFixedWidthDp = 118
	defaultTabMaxWidthDp   = 168
)

// Two retired keys are deliberately absent, and both migrate the same way:
// they became unknown keys, and NormalizeStatusBarFields drops unknown keys
// from old configs on load.
//
//   - "selection" (Revision 1's marked-selection field): the marked-mode
//     summary now renders whenever rows are marked, not via a field.
//   - "items" (retired by Revision 2.1): the item count was never a per-file
//     attribute, and the marked mode already reports counts.
const (
	StatusBarFieldSize  = "size"
	StatusBarFieldDate  = "date"
	StatusBarFieldPerms = "perms"
	StatusBarFieldOwner = "owner"
	StatusBarFieldFree  = "free"
)

// Status bar field keys, in canonical display order. The order of this slice
// is the order fields render in; NormalizeStatusBarFields sorts into it.
// Every StatusBarField* constant above must appear here, or
// NormalizeStatusBarFields will silently drop it; a guard test enforces this.
var statusBarFieldOrder = []string{
	StatusBarFieldSize,
	StatusBarFieldDate,
	StatusBarFieldPerms,
	StatusBarFieldOwner,
	StatusBarFieldFree,
}

func defaultStatusBarFields() []string {
	return []string{StatusBarFieldSize, StatusBarFieldDate, StatusBarFieldFree}
}

// status_bar.date_format keys (Revision 2.1): the bar's own date layout,
// independent of the Full-mode column date builder.
const (
	// StatusBarDateFormatAuto follows DateFormats[0] through the column date
	// path — the pre-existing behaviour, so nobody's bar changes on upgrade.
	StatusBarDateFormatAuto  = "auto"
	StatusBarDateFormatISO   = "iso"
	StatusBarDateFormatUS    = "us"
	StatusBarDateFormatShort = "short"
)

// NormalizeStatusBarDateFormat maps anything that is not a known
// status_bar.date_format key to "auto", matching how columns.permission_format
// treats unknown values.
func NormalizeStatusBarDateFormat(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case StatusBarDateFormatISO:
		return StatusBarDateFormatISO
	case StatusBarDateFormatUS:
		return StatusBarDateFormatUS
	case StatusBarDateFormatShort:
		return StatusBarDateFormatShort
	}
	return StatusBarDateFormatAuto
}

// StatusBarDateLayout returns the Go time layout for a status_bar.date_format
// key, or "" for "auto" (and, defensively, for anything unknown — normalize()
// rewrites those to auto before this is consulted). An empty layout tells the
// bar to follow DateFormats[0] via the pane's own formatDate path instead.
func StatusBarDateLayout(key string) string {
	switch key {
	case StatusBarDateFormatISO:
		return "2006-01-02 15:04"
	case StatusBarDateFormatUS:
		return "01/02/2006 3:04 PM"
	case StatusBarDateFormatShort:
		return "01-02 15:04"
	}
	return ""
}

const (
	ViewerFileEncodingAuto    = "auto"
	ViewerFileEncodingUTF8    = "utf-8"
	ViewerFileEncodingUTF16LE = "utf-16le"
	ViewerFileEncodingUTF16BE = "utf-16be"
	ViewerFileEncodingCP437   = "cp437"
	ViewerEditorIndentAuto    = "auto"
	ViewerEditorIndentSpaces  = "spaces"
	ViewerEditorIndentTabs    = "tabs"

	CompletionSoundNever      = "never"
	CompletionSoundAlways     = "always"
	CompletionSoundBackground = "background"

	FontWeightRegular = "regular"
	FontWeightBold    = "bold"

	TerminalSnippetScopeGlobal     = "global"
	TerminalSnippetScopeDirectory  = "directory"
	TerminalSnippetScopeRepository = "repository"
)

type NameCompact struct {
	KeepStartChars int    `yaml:"keep_start_chars"`
	Marker         string `yaml:"marker"`
}

type nameCompactCompat struct {
	KeepStartChars int    `yaml:"keep_start_chars"`
	MinHead        int    `yaml:"min_head"`
	Marker         string `yaml:"marker"`
}

func (n *NameCompact) UnmarshalYAML(node *yaml.Node) error {
	var raw nameCompactCompat
	if err := node.Decode(&raw); err != nil {
		return err
	}
	n.KeepStartChars = raw.KeepStartChars
	if n.KeepStartChars < 1 {
		n.KeepStartChars = raw.MinHead
	}
	n.Marker = raw.Marker
	return nil
}

type ColumnWidths struct {
	NameChars        float32  `yaml:"full_chars"`
	BriefChars       float32  `yaml:"brief_chars"`
	FullDropPriority []string `yaml:"full_drop_priority"`
	ShowPermissions  bool     `yaml:"show_permissions"`
	PermissionFormat string   `yaml:"permission_format"`
}

type columnWidthsCompat struct {
	FullChars        float32  `yaml:"full_chars"`
	NameChars        float32  `yaml:"name_chars"`
	BriefChars       float32  `yaml:"brief_chars"`
	FullDropPriority []string `yaml:"full_drop_priority"`
	ShowPermissions  *bool    `yaml:"show_permissions"`
	PermissionFormat string   `yaml:"permission_format"`

	NameWidthDp    int `yaml:"name_width_dp"`
	NameMinWidthDp int `yaml:"name_min_width_dp"`
	PermWidthDp    int `yaml:"perm_width_dp"`
	FullPadDp      int `yaml:"full_pad_dp"`
	SizeWidthDp    int `yaml:"size_width_dp"`
	DateWidthDp    int `yaml:"date_width_dp"`
	BriefWidthDp   int `yaml:"brief_width_dp"`
	BriefGapDp     int `yaml:"brief_gap_dp"`
}

func (c *ColumnWidths) UnmarshalYAML(node *yaml.Node) error {
	raw := columnWidthsCompat{}
	if err := node.Decode(&raw); err != nil {
		return err
	}

	out := defaultColumnWidths()
	if raw.FullChars > 0 {
		out.NameChars = normalizeColumnChars(raw.FullChars, defaultNameChars)
	} else if raw.NameChars > 0 {
		out.NameChars = normalizeColumnChars(raw.NameChars, defaultNameChars)
	} else if raw.NameWidthDp > 0 {
		out.NameChars = legacyWidthDpToChars(raw.NameWidthDp, raw.FullPadDp, true)
	}
	if raw.BriefChars > 0 {
		out.BriefChars = normalizeColumnChars(raw.BriefChars, defaultBriefChars)
	} else if raw.BriefWidthDp > 0 {
		out.BriefChars = legacyWidthDpToChars(raw.BriefWidthDp, raw.FullPadDp, true)
	}
	if raw.ShowPermissions != nil {
		out.ShowPermissions = *raw.ShowPermissions
	}
	if strings.TrimSpace(raw.PermissionFormat) != "" {
		out.PermissionFormat = raw.PermissionFormat
	}
	if len(raw.FullDropPriority) > 0 {
		out.FullDropPriority = append([]string(nil), raw.FullDropPriority...)
	}

	*c = out
	return nil
}

type StatusBarConfig struct {
	Enabled    bool     `yaml:"enabled"`
	HideInFull bool     `yaml:"hide_in_full"`
	Fields     []string `yaml:"fields"`
	DateFormat string   `yaml:"date_format"`
}

func defaultStatusBarConfig() StatusBarConfig {
	return StatusBarConfig{
		Enabled:    true,
		HideInFull: false,
		Fields:     defaultStatusBarFields(),
		DateFormat: StatusBarDateFormatAuto,
	}
}

func (s *StatusBarConfig) UnmarshalYAML(node *yaml.Node) error {
	var raw struct {
		Enabled    *bool    `yaml:"enabled"`
		HideInFull bool     `yaml:"hide_in_full"`
		Fields     []string `yaml:"fields"`
		DateFormat string   `yaml:"date_format"`
	}
	if err := node.Decode(&raw); err != nil {
		return err
	}

	out := defaultStatusBarConfig()
	if raw.Enabled != nil {
		out.Enabled = *raw.Enabled
	}
	out.HideInFull = raw.HideInFull
	if len(raw.Fields) > 0 {
		out.Fields = NormalizeStatusBarFields(raw.Fields)
	}
	// An absent key normalises to the "auto" default, so no presence check is
	// needed the way Fields needs one.
	out.DateFormat = NormalizeStatusBarDateFormat(raw.DateFormat)

	*s = out
	return nil
}

// NormalizeStatusBarFields drops unknown keys, removes duplicates and sorts the
// result into canonical display order, so a hand-edited config cannot produce an
// unexpected field arrangement. An empty result falls back to the defaults.
func NormalizeStatusBarFields(raw []string) []string {
	seen := make(map[string]bool, len(raw))
	for _, field := range raw {
		key := strings.ToLower(strings.TrimSpace(field))
		if slices.Contains(statusBarFieldOrder, key) {
			seen[key] = true
		}
	}
	if len(seen) == 0 {
		return defaultStatusBarFields()
	}
	out := make([]string, 0, len(seen))
	for _, field := range statusBarFieldOrder {
		if seen[field] {
			out = append(out, field)
		}
	}
	return out
}

type SortConfig struct {
	DefaultKey       string            `yaml:"default_key"`
	Descending       bool              `yaml:"descending"`
	DirectoriesFirst bool              `yaml:"directories_first"`
	PerDir           map[string]string `yaml:"per_dir,omitempty"`
}

type TerminalConfig struct {
	HeightRows      int     `yaml:"height_rows"`
	Typeface        string  `yaml:"typeface"`
	FontSizeSp      float32 `yaml:"font_size_sp"`
	AcceleratedKeys bool    `yaml:"accelerated_keys"`
	PreviewStart    int     `yaml:"preview_start"`
	PreviewEnd      int     `yaml:"preview_end"`
	Maximized       bool    `yaml:"maximized"`
}

type TabsConfig struct {
	WidthMode    string  `yaml:"width_mode"`
	MinWidthDp   int     `yaml:"min_width_dp"`
	FixedWidthDp int     `yaml:"fixed_width_dp"`
	MaxWidthDp   int     `yaml:"max_width_dp"`
	Typeface     string  `yaml:"typeface"`
	FontSizeSp   float32 `yaml:"font_size_sp"`
	Color        string  `yaml:"color,omitempty"`
	AltColor     string  `yaml:"alt_color,omitempty"`
	ActiveColor  string  `yaml:"active_color,omitempty"`
}

type InterfaceConfig struct {
	Typeface   string  `yaml:"typeface"`
	FontSizeSp float32 `yaml:"font_size_sp"`
}

type CurrentDirConfig struct {
	Typeface   string  `yaml:"typeface"`
	FontSizeSp float32 `yaml:"font_size_sp"`
}

func NormalizeViewerShell(raw string) string {
	shell, ok := NormalizeKnownViewerShell(raw)
	if !ok {
		return "auto"
	}
	return shell
}

func NormalizeKnownViewerShell(raw string) (string, bool) {
	shell := strings.TrimSpace(raw)
	lower := strings.ToLower(shell)
	switch lower {
	case "", "auto":
		return "auto", true
	case "sh", "bash":
		return "sh", true
	case "pwsh", "pwsh.exe":
		return "pwsh", true
	case "powershell", "powershell.exe":
		return "powershell", true
	case "cmd", "cmd.exe":
		return "cmd", true
	case "wsl", "wsl.exe":
		return "wsl", true
	}
	if strings.HasPrefix(lower, "wsl:") {
		distro := strings.TrimSpace(shell[len("wsl:"):])
		if distro == "" {
			return "wsl", true
		}
		return "wsl:" + distro, true
	}
	return "", false
}

func ViewerShellIsWSL(shell string) bool {
	normalized, ok := NormalizeKnownViewerShell(shell)
	if !ok {
		return false
	}
	lower := strings.ToLower(normalized)
	return lower == "wsl" || strings.HasPrefix(lower, "wsl:")
}

func ViewerShellWSLDistro(shell string) string {
	normalized, ok := NormalizeKnownViewerShell(shell)
	if !ok {
		return ""
	}
	if !strings.HasPrefix(strings.ToLower(normalized), "wsl:") {
		return ""
	}
	return strings.TrimSpace(normalized[len("wsl:"):])
}

func NormalizeSortKey(raw string) string {
	key, ok := normalizeSortKey(raw)
	if !ok {
		return "name"
	}
	return key
}

func normalizeSortKey(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "name", "filename", "file":
		return "name", true
	case "ext", "extension", "type":
		return "ext", true
	case "size":
		return "size", true
	case "date", "time", "datetime":
		return "date", true
	default:
		return "", false
	}
}

func SortOrderCode(key string, descending bool) string {
	prefix := "n"
	switch NormalizeSortKey(key) {
	case "ext":
		prefix = "e"
	case "size":
		prefix = "s"
	case "date":
		prefix = "d"
	}
	if descending {
		return prefix + "-"
	}
	return prefix + "+"
}

func ParseSortOrderCode(raw string) (key string, descending bool, ok bool) {
	token := strings.ToLower(strings.TrimSpace(raw))
	if token == "" {
		return "", false, false
	}
	if len(token) == 2 && (token[1] == '+' || token[1] == '-') {
		switch token[0] {
		case 'n':
			key = "name"
		case 'e':
			key = "ext"
		case 's':
			key = "size"
		case 'd':
			key = "date"
		default:
			return "", false, false
		}
		return key, token[1] == '-', true
	}

	parts := strings.FieldsFunc(token, func(r rune) bool {
		return r == ':' || r == ',' || r == ' '
	})
	if len(parts) == 0 {
		return "", false, false
	}
	key, ok = normalizeSortKey(parts[0])
	if !ok {
		return "", false, false
	}
	if len(parts) == 1 {
		return key, false, true
	}
	switch parts[1] {
	case "desc", "descending", "down", "-":
		return key, true, true
	case "asc", "ascending", "up", "+":
		return key, false, true
	default:
		return "", false, false
	}
}

func SortOrderIsDefault(cfg SortConfig, key string, descending bool) bool {
	return NormalizeSortKey(cfg.DefaultKey) == NormalizeSortKey(key) && cfg.Descending == descending
}

func NormalizeSortPerDir(raw map[string]string, cfg SortConfig) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string]string, len(raw))
	for rawDir, rawOrder := range raw {
		dir := strings.TrimSpace(rawDir)
		if dir == "" {
			continue
		}
		dir = filepath.Clean(dir)
		if dir == "." {
			continue
		}
		key, descending, ok := ParseSortOrderCode(rawOrder)
		if !ok || SortOrderIsDefault(cfg, key, descending) {
			continue
		}
		out[dir] = SortOrderCode(key, descending)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func NormalizeTerminalHeightRows(rows int) int {
	if rows <= 0 {
		return defaultTerminalHeightRows
	}
	if rows < minTerminalHeightRows {
		return minTerminalHeightRows
	}
	if rows > maxTerminalHeightRows {
		return maxTerminalHeightRows
	}
	return rows
}

func NormalizeTerminalPreviewRange(start, end int) (int, int) {
	return normalizeFindPreviewRange(start, end)
}

func NormalizeViewerPreviewRange(start, end int) (int, int) {
	return normalizeFindPreviewRange(start, end)
}

func NormalizeViewerEditorIndentStyle(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ViewerEditorIndentSpaces, "space":
		return ViewerEditorIndentSpaces
	case ViewerEditorIndentTabs, "tab":
		return ViewerEditorIndentTabs
	default:
		return ViewerEditorIndentAuto
	}
}

func NormalizeViewerEditorTabSize(size int) int {
	if size < 1 || size > 16 {
		return 4
	}
	return size
}

func NormalizeViewerHexPreviewRows(rows int) int {
	if rows < 1 {
		return defaultViewerHexPreviewRows
	}
	return min(rows, maxViewerHexPreviewRows)
}

func normalizeFindPreviewRange(start, end int) (int, int) {
	if start < minTerminalPreviewOffset {
		start = minTerminalPreviewOffset
	}
	if start > 0 {
		start = 0
	}
	if end < 0 {
		end = 0
	}
	if end > maxTerminalPreviewOffset {
		end = maxTerminalPreviewOffset
	}
	return start, end
}

func NormalizeTabWidthMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "fixed", "uniform", "same":
		return "fixed"
	default:
		return "variable"
	}
}

func NormalizeTabWidthDp(v, fallback int) int {
	if v <= 0 {
		return fallback
	}
	if v < 44 {
		return 44
	}
	if v > 320 {
		return 320
	}
	return v
}

type GeneralConfig struct {
	Typeface              string  `yaml:"typeface"`
	FontSizeSp            float32 `yaml:"font_size_sp"`
	FileWeight            string  `yaml:"file_weight"`
	DirWeight             string  `yaml:"dir_weight"`
	PermissionsWeight     string  `yaml:"permissions_weight"`
	SizeWeight            string  `yaml:"size_weight"`
	DateWeight            string  `yaml:"date_weight"`
	DimInactivePanes      bool    `yaml:"dim_inactive_panes"`
	OpenFavoritesInNewTab bool    `yaml:"open_favorites_in_new_tab"`
	WheelMovesSelection   bool    `yaml:"wheel_moves_selection"`
	UseTrash              bool    `yaml:"use_trash"`
	DeleteWithoutConfirm  bool    `yaml:"delete_without_confirmation"`
	CompletionSound       string  `yaml:"completion_sound"`
}

func (g *GeneralConfig) UnmarshalYAML(node *yaml.Node) error {
	var raw struct {
		Typeface              string  `yaml:"typeface"`
		FontSizeSp            float32 `yaml:"font_size_sp"`
		FileWeight            string  `yaml:"file_weight"`
		DirWeight             string  `yaml:"dir_weight"`
		PermissionsWeight     string  `yaml:"permissions_weight"`
		SizeWeight            string  `yaml:"size_weight"`
		DateWeight            string  `yaml:"date_weight"`
		DimInactivePanes      bool    `yaml:"dim_inactive_panes"`
		OpenFavoritesInNewTab *bool   `yaml:"open_favorites_in_new_tab"`
		WheelMovesSelection   bool    `yaml:"wheel_moves_selection"`
		UseTrash              bool    `yaml:"use_trash"`
		DeleteWithoutConfirm  bool    `yaml:"delete_without_confirmation"`
		CompletionSound       string  `yaml:"completion_sound"`
	}
	if err := node.Decode(&raw); err != nil {
		return err
	}
	g.Typeface = raw.Typeface
	g.FontSizeSp = raw.FontSizeSp
	g.FileWeight = NormalizeFontWeight(raw.FileWeight, FontWeightRegular)
	g.DirWeight = NormalizeFontWeight(raw.DirWeight, FontWeightBold)
	g.PermissionsWeight = NormalizeFontWeight(raw.PermissionsWeight, FontWeightRegular)
	g.SizeWeight = NormalizeFontWeight(raw.SizeWeight, FontWeightRegular)
	g.DateWeight = NormalizeFontWeight(raw.DateWeight, FontWeightRegular)
	g.DimInactivePanes = raw.DimInactivePanes
	g.OpenFavoritesInNewTab = true
	if raw.OpenFavoritesInNewTab != nil {
		g.OpenFavoritesInNewTab = *raw.OpenFavoritesInNewTab
	}
	g.WheelMovesSelection = raw.WheelMovesSelection
	g.UseTrash = raw.UseTrash
	g.DeleteWithoutConfirm = raw.DeleteWithoutConfirm
	g.CompletionSound = NormalizeCompletionSound(raw.CompletionSound)
	return nil
}

func NormalizeFontWeight(raw, fallback string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", FontWeightRegular, "normal":
		if strings.TrimSpace(raw) == "" {
			break
		}
		return FontWeightRegular
	case "light", "medium":
		return FontWeightRegular
	case FontWeightBold:
		return FontWeightBold
	}
	switch strings.ToLower(strings.TrimSpace(fallback)) {
	case FontWeightRegular, "normal":
		return FontWeightRegular
	case "light", "medium":
		return FontWeightRegular
	case FontWeightBold:
		return FontWeightBold
	default:
		return FontWeightRegular
	}
}

func NormalizeCompletionSound(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case CompletionSoundNever, "none", "off", "disabled", "false":
		return CompletionSoundNever
	case CompletionSoundAlways, "on", "enabled", "true":
		return CompletionSoundAlways
	case "", CompletionSoundBackground, "background_only", "background-only", "background only", "unfocused", "not_focused", "not-focused", "app_not_focused", "app-not-focused":
		return CompletionSoundBackground
	default:
		return CompletionSoundBackground
	}
}

type legacyFontConfig struct {
	Typeface string  `yaml:"typeface"`
	SizeSp   float32 `yaml:"size_sp"`
}

type ViewerAssociation struct {
	Extension string `yaml:"extension"`
	AppPath   string `yaml:"app_path"`
}

type ViewerCommandRule struct {
	Pattern string `yaml:"pattern"`
	Command string `yaml:"command"`
}

type CustomCommand struct {
	Slot    int    `yaml:"slot,omitempty"`
	Name    string `yaml:"name"`
	Command string `yaml:"command"`
}

type TerminalSnippet struct {
	Name    string `yaml:"name"`
	Command string `yaml:"command"`
	Scope   string `yaml:"scope"`
	Context string `yaml:"context,omitempty"`
}

type AssociationProgram struct {
	AppPath    string   `yaml:"app_path"`
	Extensions []string `yaml:"extensions"`
}

type associationProgramYAML struct {
	AppPath    string `yaml:"app_path"`
	Extensions string `yaml:"extensions"`
}

func (a *AssociationProgram) UnmarshalYAML(node *yaml.Node) error {
	var raw struct {
		AppPath    string `yaml:"app_path"`
		Extensions any    `yaml:"extensions"`
	}
	if err := node.Decode(&raw); err != nil {
		return err
	}
	a.AppPath = raw.AppPath
	a.Extensions = parseAssociationProgramExtensions(raw.Extensions)
	return nil
}

func (a AssociationProgram) MarshalYAML() (any, error) {
	return associationProgramYAML{
		AppPath:    NormalizeViewerAssociationAppPath(a.AppPath),
		Extensions: associationProgramExtensionsCSV(a.Extensions),
	}, nil
}

type ViewerConfig struct {
	FileEncoding            string              `yaml:"file_encoding"`
	Typeface                string              `yaml:"typeface"`
	Background              string              `yaml:"background,omitempty"`
	Text                    string              `yaml:"text,omitempty"`
	Selection               string              `yaml:"selection,omitempty"`
	HexSelection            string              `yaml:"hex_selection,omitempty"`
	HexOffsetText           string              `yaml:"hex_offset_text,omitempty"`
	HexBytesText            string              `yaml:"hex_bytes_text,omitempty"`
	HexASCIIText            string              `yaml:"hex_ascii_text,omitempty"`
	SmoothScrolling         bool                `yaml:"smooth_scrolling"`
	ShowLineNumbers         bool                `yaml:"show_line_numbers"`
	Shell                   string              `yaml:"shell"`
	Command                 string              `yaml:"command"`
	RemoteSearchMode        string              `yaml:"remote_search_mode"`
	RemoteSearchCommand     string              `yaml:"remote_search_command"`
	Associations            []ViewerAssociation `yaml:"associations,omitempty"`
	CommandRules            []ViewerCommandRule `yaml:"command_rules,omitempty"`
	CommandByTarget         map[string]string   `yaml:"command_by_target"`
	CommandHistory          []string            `yaml:"command_history"`
	WordSelectRegex         string              `yaml:"word_select_regex"`
	FontSizeSp              float32             `yaml:"font_size_sp"`
	WordWrap                bool                `yaml:"word_wrap"`
	EditorIndentStyle       string              `yaml:"editor_indent_style"`
	EditorTabSize           int                 `yaml:"editor_tab_size"`
	MaxReadMB               float32             `yaml:"max_read_mb"`
	CommandAutoRefresh      bool                `yaml:"command_auto_refresh"`
	CommandRefreshMs        int                 `yaml:"command_refresh_ms"`
	HideFunctionBarWhenOpen bool                `yaml:"hide_function_bar_when_open"`
	PreviewStart            int                 `yaml:"preview_start"`
	PreviewEnd              int                 `yaml:"preview_end"`
	HexPreviewRows          int                 `yaml:"hex_preview_rows"`
}

type SSHSetup struct {
	Name          string `yaml:"name"`
	Host          string `yaml:"host"`
	Port          int    `yaml:"port"`
	User          string `yaml:"user"`
	Password      string `yaml:"password"`
	KeyPath       string `yaml:"key_path"`
	KeyPassphrase string `yaml:"key_passphrase"`
	CredentialID  string `yaml:"credential_id,omitempty"`
}

// MarshalYAML deliberately excludes authentication secrets. Password and
// key_passphrase remain tagged above so older plaintext configs can be read
// once and migrated to the operating system credential store.
func (s SSHSetup) MarshalYAML() (any, error) {
	type persistedSSHSetup struct {
		Name         string `yaml:"name"`
		Host         string `yaml:"host"`
		Port         int    `yaml:"port"`
		User         string `yaml:"user"`
		KeyPath      string `yaml:"key_path"`
		CredentialID string `yaml:"credential_id,omitempty"`
	}
	return persistedSSHSetup{
		Name:         s.Name,
		Host:         s.Host,
		Port:         s.Port,
		User:         s.User,
		KeyPath:      s.KeyPath,
		CredentialID: s.CredentialID,
	}, nil
}

type SSHConfig struct {
	Setups []SSHSetup `yaml:"setups"`
}

type Config struct {
	DateFormats       []string             `yaml:"date_formats"`
	FavoriteLocations []string             `yaml:"favorite_locations"`
	NameCompact       NameCompact          `yaml:"name_compact"`
	Columns           ColumnWidths         `yaml:"columns"`
	StatusBar         StatusBarConfig      `yaml:"status_bar"`
	Sort              SortConfig           `yaml:"sort"`
	Terminal          TerminalConfig       `yaml:"terminal"`
	Tabs              TabsConfig           `yaml:"tabs"`
	Interface         InterfaceConfig      `yaml:"interface"`
	CurrentDir        CurrentDirConfig     `yaml:"current_dir"`
	General           GeneralConfig        `yaml:"general"`
	Colors            ColorsConfig         `yaml:"colors"`
	Associations      []AssociationProgram `yaml:"associations,omitempty"`
	CustomCommands    []CustomCommand      `yaml:"custom_commands,omitempty"`
	TerminalSnippets  []TerminalSnippet    `yaml:"terminal_snippets,omitempty"`
	Viewer            ViewerConfig         `yaml:"viewer"`
	SSH               SSHConfig            `yaml:"ssh"`

	loadIssue error
}

func (c *Config) UnmarshalYAML(node *yaml.Node) error {
	raw := struct {
		DateFormats       []string             `yaml:"date_formats"`
		FavoriteLocations []string             `yaml:"favorite_locations"`
		NameCompact       NameCompact          `yaml:"name_compact"`
		Columns           *ColumnWidths        `yaml:"columns"`
		StatusBar         *StatusBarConfig     `yaml:"status_bar"`
		Sort              SortConfig           `yaml:"sort"`
		Terminal          TerminalConfig       `yaml:"terminal"`
		Tabs              TabsConfig           `yaml:"tabs"`
		Interface         InterfaceConfig      `yaml:"interface"`
		CurrentDir        CurrentDirConfig     `yaml:"current_dir"`
		Font              legacyFontConfig     `yaml:"font"`
		General           GeneralConfig        `yaml:"general"`
		Colors            ColorsConfig         `yaml:"colors"`
		Associations      []AssociationProgram `yaml:"associations,omitempty"`
		CustomCommands    []CustomCommand      `yaml:"custom_commands,omitempty"`
		TerminalSnippets  []TerminalSnippet    `yaml:"terminal_snippets,omitempty"`
		Viewer            ViewerConfig         `yaml:"viewer"`
		SSH               SSHConfig            `yaml:"ssh"`
	}{
		Terminal: TerminalConfig{
			AcceleratedKeys: true,
			PreviewStart:    defaultTerminalPreviewStart,
			PreviewEnd:      defaultTerminalPreviewEnd,
		},
		General: GeneralConfig{
			OpenFavoritesInNewTab: true,
			CompletionSound:       CompletionSoundBackground,
		},
		Viewer: ViewerConfig{
			SmoothScrolling:   true,
			ShowLineNumbers:   true,
			EditorIndentStyle: ViewerEditorIndentAuto,
			EditorTabSize:     4,
			PreviewStart:      defaultViewerPreviewStart,
			PreviewEnd:        defaultViewerPreviewEnd,
			HexPreviewRows:    defaultViewerHexPreviewRows,
		},
	}
	if err := node.Decode(&raw); err != nil {
		return err
	}
	if strings.TrimSpace(raw.General.Typeface) == "" {
		raw.General.Typeface = raw.Font.Typeface
	}
	if raw.General.FontSizeSp <= 0 {
		raw.General.FontSizeSp = raw.Font.SizeSp
	}
	columns := defaultColumnWidths()
	if raw.Columns != nil {
		columns = *raw.Columns
	}
	statusBar := defaultStatusBarConfig()
	if raw.StatusBar != nil {
		statusBar = *raw.StatusBar
	}
	*c = Config{
		DateFormats:       raw.DateFormats,
		FavoriteLocations: raw.FavoriteLocations,
		NameCompact:       raw.NameCompact,
		Columns:           columns,
		StatusBar:         statusBar,
		Sort:              raw.Sort,
		Terminal:          raw.Terminal,
		Tabs:              raw.Tabs,
		Interface:         raw.Interface,
		CurrentDir:        raw.CurrentDir,
		General:           raw.General,
		Colors:            raw.Colors,
		Associations:      raw.Associations,
		CustomCommands:    raw.CustomCommands,
		TerminalSnippets:  raw.TerminalSnippets,
		Viewer:            raw.Viewer,
		SSH:               raw.SSH,
	}
	return nil
}

func DefaultConfig() *Config {
	cfg := &Config{
		DateFormats: []string{
			"Jan 02 2006 15:04",
			"Jan 02 15:04",
			"Jan 02 2006",
			"Jan 02",
			"01-02",
		},
		FavoriteLocations: []string{},
		NameCompact: NameCompact{
			KeepStartChars: defaultNameKeepStartChars,
			Marker:         defaultNameCompactMarker,
		},
		Columns:   defaultColumnWidths(),
		StatusBar: defaultStatusBarConfig(),
		Sort: SortConfig{
			DefaultKey:       "name",
			Descending:       false,
			DirectoriesFirst: true,
		},
		Terminal: TerminalConfig{
			HeightRows:      defaultTerminalHeightRows,
			Typeface:        resources.BundledFontFamilyFiraCodeNerdFontMono,
			FontSizeSp:      14,
			AcceleratedKeys: true,
			PreviewStart:    defaultTerminalPreviewStart,
			PreviewEnd:      defaultTerminalPreviewEnd,
		},
		Tabs: TabsConfig{
			WidthMode:    "variable",
			MinWidthDp:   defaultTabMinWidthDp,
			FixedWidthDp: defaultTabFixedWidthDp,
			MaxWidthDp:   defaultTabMaxWidthDp,
			Typeface:     resources.BundledFontFamilyIosevkaNerdFontMono,
			FontSizeSp:   12,
		},
		Interface: InterfaceConfig{
			Typeface:   resources.BundledFontFamilyFiraCodeNerdFontMono,
			FontSizeSp: 14,
		},
		CurrentDir: CurrentDirConfig{
			Typeface:   resources.BundledFontFamilyIosevkaNerdFontMono,
			FontSizeSp: 11,
		},
		General: GeneralConfig{
			Typeface:              resources.BundledFontFamilyFiraCodeNerdFontMono,
			FontSizeSp:            15,
			FileWeight:            FontWeightRegular,
			DirWeight:             FontWeightBold,
			PermissionsWeight:     FontWeightRegular,
			SizeWeight:            FontWeightRegular,
			DateWeight:            FontWeightRegular,
			DimInactivePanes:      true,
			OpenFavoritesInNewTab: true,
			CompletionSound:       CompletionSoundBackground,
		},
		Colors: ColorsConfig{
			FilePaneBackground:  DefaultFilePaneBackgroundHex,
			FilePaneText:        DefaultFilePaneTextHex,
			Hover:               DefaultFilePaneHoverHex,
			HoverText:           TransparentColor,
			PopupHover:          DefaultPopupHoverHex,
			PopupHoverText:      DefaultPopupHoverTextHex,
			Selection:           DefaultFilePaneSelectionHex,
			SelectionText:       TransparentColor,
			SelectedFiles:       DefaultFilePaneSelectedFilesHex,
			SelectedFilesText:   DefaultFilePaneSelectedTextHex,
			FocusedSelected:     DefaultFilePaneFocusedSelectedHex,
			FocusedSelectedText: DefaultFilePaneFocusedSelectedTextHex,
			CurrentDirBg:        DefaultCurrentDirBackgroundHex,
			CurrentDirText:      DefaultCurrentDirTextHex,
			Filenames:           themeDefaults(ThemeDark).Colors.Filenames,
		},
		Associations:     nil,
		CustomCommands:   nil,
		TerminalSnippets: nil,
		Viewer: ViewerConfig{
			FileEncoding:            ViewerFileEncodingAuto,
			Typeface:                resources.BundledFontFamilyFiraCodeNerdFontMono,
			Background:              DefaultViewerBackgroundHex,
			Text:                    DefaultViewerTextHex,
			Selection:               DefaultViewerSelectionHex,
			SmoothScrolling:         true,
			ShowLineNumbers:         true,
			Shell:                   "auto",
			Command:                 "cat {path}",
			RemoteSearchMode:        ViewerRemoteSearchModeRemote,
			RemoteSearchCommand:     DefaultViewerRemoteSearchCommand,
			Associations:            nil,
			CommandRules:            nil,
			CommandByTarget:         map[string]string{},
			CommandHistory:          []string{},
			WordSelectRegex:         "[a-zA-Z0-9]+",
			FontSizeSp:              14,
			WordWrap:                false,
			EditorIndentStyle:       ViewerEditorIndentAuto,
			EditorTabSize:           4,
			MaxReadMB:               1,
			CommandAutoRefresh:      true,
			CommandRefreshMs:        1500,
			HideFunctionBarWhenOpen: true,
			PreviewStart:            defaultViewerPreviewStart,
			PreviewEnd:              defaultViewerPreviewEnd,
			HexPreviewRows:          defaultViewerHexPreviewRows,
		},
		SSH: SSHConfig{
			Setups: []SSHSetup{},
		},
	}
	cfg.normalize()
	return cfg
}

func SaveConfig(path string, cfg *Config) error {
	data, err := marshalConfig(cfg)
	if err != nil {
		return err
	}
	return writeConfigFileAtomic(path, data, 0o644, true)
}

// RewriteConfigWithoutBackup is reserved for migrations that remove sensitive
// data from an existing config. It also removes the previous backup so the
// sensitive representation is not retained there.
func RewriteConfigWithoutBackup(path string, cfg *Config) error {
	data, err := marshalConfig(cfg)
	if err != nil {
		return err
	}
	if err := os.Remove(configBackupPath(path)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove config backup %s: %w", configBackupPath(path), err)
	}
	return writeConfigFileAtomic(path, data, 0o644, false)
}

func marshalConfig(cfg *Config) ([]byte, error) {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	if err := cfg.LoadIssue(); err != nil {
		return nil, fmt.Errorf("refusing to overwrite config because the existing file did not load cleanly: %w", err)
	}
	cfg.normalize()
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func LoadConfig(path string) *Config {
	cfg, _ := loadConfigFile(path)
	return cfg
}

func LoadConfigEnsuringFile(path string) (*Config, error) {
	cfg, err := loadConfigFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, SaveConfig(path, cfg)
		}
		return cfg, err
	}
	return cfg, nil
}

func (c *Config) LoadIssue() error {
	if c == nil {
		return nil
	}
	return c.loadIssue
}

func (c *Config) setLoadIssue(err error) {
	if c == nil {
		return
	}
	c.loadIssue = err
}

func loadConfigFile(path string) (*Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, err
		}
		loadErr := fmt.Errorf("read config %s: %w", path, err)
		cfg.setLoadIssue(loadErr)
		return cfg, loadErr
	}
	loaded, err := DecodeConfig(data)
	if err == nil {
		return loaded, nil
	}

	loadErr := fmt.Errorf("parse config %s: %w", path, err)
	if recovered, ok := loadConfigBackup(path, loadErr); ok {
		return recovered, recovered.LoadIssue()
	}
	cfg.setLoadIssue(loadErr)
	return cfg, loadErr
}

// DecodeConfig reads a config. What it does not mention has its default, and a
// colour has the one of the chosen theme.
func DecodeConfig(data []byte) (*Config, error) {
	cfg := DefaultConfig()
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	cfg.normalize()
	return cfg, nil
}

func loadConfigBackup(path string, primaryErr error) (*Config, bool) {
	backupPath := configBackupPath(path)
	data, err := os.ReadFile(backupPath)
	if err != nil {
		return nil, false
	}
	cfg, err := DecodeConfig(data)
	if err != nil {
		return nil, false
	}
	cfg.setLoadIssue(fmt.Errorf("%v; loaded recovery backup %s", primaryErr, backupPath))
	return cfg, true
}

func configBackupPath(path string) string {
	return path + configBackupSuffix
}

func writeConfigFileAtomic(path string, data []byte, defaultMode os.FileMode, createBackup bool) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("config path is empty")
	}

	dir := filepath.Dir(path)
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	mode := defaultMode
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
		if createBackup {
			if err := copyFile(path, configBackupPath(path), mode); err != nil {
				return fmt.Errorf("backup config %s: %w", path, err)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := renameReplace(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	tmpPath := dst
	cleanup := true
	defer func() {
		if cleanup {
			_ = out.Close()
			_ = os.Remove(tmpPath)
		}
	}()
	if err := out.Chmod(mode); err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func renameReplace(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if info, statErr := os.Stat(dst); statErr == nil && !info.IsDir() {
		if removeErr := os.Remove(dst); removeErr != nil {
			return removeErr
		}
		return os.Rename(src, dst)
	}
	return os.Rename(src, dst)
}

func (c *Config) normalize() {
	if c == nil {
		return
	}
	if len(c.DateFormats) == 0 {
		c.DateFormats = DefaultConfig().DateFormats
	}
	c.normalizeFavoriteLocations()
	if c.NameCompact.KeepStartChars < 1 {
		c.NameCompact.KeepStartChars = defaultNameKeepStartChars
	}
	if c.NameCompact.Marker == "" {
		c.NameCompact.Marker = defaultNameCompactMarker
	}

	if c.Columns.NameChars <= 0 {
		c.Columns.NameChars = defaultNameChars
	}
	if c.Columns.BriefChars <= 0 {
		c.Columns.BriefChars = defaultBriefChars
	}
	c.Columns.FullDropPriority = normalizeFullDropPriority(c.Columns.FullDropPriority)
	switch c.Columns.PermissionFormat {
	case "symbolic", "octal", "auto":
	default:
		c.Columns.PermissionFormat = "auto"
	}

	c.StatusBar.Fields = NormalizeStatusBarFields(c.StatusBar.Fields)
	c.StatusBar.DateFormat = NormalizeStatusBarDateFormat(c.StatusBar.DateFormat)

	c.Sort.DefaultKey = NormalizeSortKey(c.Sort.DefaultKey)
	c.Sort.PerDir = NormalizeSortPerDir(c.Sort.PerDir, c.Sort)
	c.Terminal.HeightRows = NormalizeTerminalHeightRows(c.Terminal.HeightRows)
	c.Terminal.PreviewStart, c.Terminal.PreviewEnd = NormalizeTerminalPreviewRange(c.Terminal.PreviewStart, c.Terminal.PreviewEnd)
	c.Viewer.PreviewStart, c.Viewer.PreviewEnd = NormalizeViewerPreviewRange(c.Viewer.PreviewStart, c.Viewer.PreviewEnd)
	c.Viewer.HexPreviewRows = NormalizeViewerHexPreviewRows(c.Viewer.HexPreviewRows)
	c.Viewer.EditorIndentStyle = NormalizeViewerEditorIndentStyle(c.Viewer.EditorIndentStyle)
	c.Viewer.EditorTabSize = NormalizeViewerEditorTabSize(c.Viewer.EditorTabSize)
	c.Tabs.WidthMode = NormalizeTabWidthMode(c.Tabs.WidthMode)
	c.Tabs.MinWidthDp = NormalizeTabWidthDp(c.Tabs.MinWidthDp, defaultTabMinWidthDp)
	c.Tabs.FixedWidthDp = NormalizeTabWidthDp(c.Tabs.FixedWidthDp, defaultTabFixedWidthDp)
	c.Tabs.MaxWidthDp = NormalizeTabWidthDp(c.Tabs.MaxWidthDp, defaultTabMaxWidthDp)
	if c.Tabs.MaxWidthDp < c.Tabs.MinWidthDp {
		c.Tabs.MaxWidthDp = c.Tabs.MinWidthDp
	}
	if c.Tabs.FixedWidthDp < c.Tabs.MinWidthDp {
		c.Tabs.FixedWidthDp = c.Tabs.MinWidthDp
	}
	if c.Tabs.FixedWidthDp > c.Tabs.MaxWidthDp {
		c.Tabs.FixedWidthDp = c.Tabs.MaxWidthDp
	}
	c.Tabs.Color = NormalizeOptionalHexColor(c.Tabs.Color)
	c.Tabs.AltColor = NormalizeOptionalHexColor(c.Tabs.AltColor)
	c.Tabs.ActiveColor = NormalizeOptionalHexColor(c.Tabs.ActiveColor)

	if c.General.Typeface == "" || !resources.IsBundledFontFamily(c.General.Typeface) {
		c.General.Typeface = resources.BundledFontFamilyFiraCodeNerdFontMono
	}
	if c.General.FontSizeSp <= 0 {
		c.General.FontSizeSp = 14
	}
	c.General.FileWeight = NormalizeFontWeight(c.General.FileWeight, FontWeightRegular)
	c.General.DirWeight = NormalizeFontWeight(c.General.DirWeight, FontWeightBold)
	c.General.PermissionsWeight = NormalizeFontWeight(c.General.PermissionsWeight, FontWeightRegular)
	c.General.SizeWeight = NormalizeFontWeight(c.General.SizeWeight, FontWeightRegular)
	c.General.DateWeight = NormalizeFontWeight(c.General.DateWeight, FontWeightRegular)
	c.General.CompletionSound = NormalizeCompletionSound(c.General.CompletionSound)
	if c.Interface.Typeface == "" || !resources.IsBundledFontFamily(c.Interface.Typeface) {
		c.Interface.Typeface = resources.BundledFontFamilyFiraCodeNerdFontMono
	}
	if c.Interface.FontSizeSp < 6 {
		c.Interface.FontSizeSp = 14
	}
	if c.CurrentDir.Typeface == "" || !resources.IsBundledFontFamily(c.CurrentDir.Typeface) {
		c.CurrentDir.Typeface = resources.BundledFontFamilyIosevkaNerdFontMono
	}
	if c.CurrentDir.FontSizeSp < 6 {
		c.CurrentDir.FontSizeSp = 11
	}
	if c.Tabs.Typeface == "" {
		c.Tabs.Typeface = c.General.Typeface
	}
	if !resources.IsBundledFontFamily(c.Tabs.Typeface) {
		c.Tabs.Typeface = c.General.Typeface
	}
	if c.Tabs.FontSizeSp < 6 {
		c.Tabs.FontSizeSp = c.General.FontSizeSp * (10.0 / 14.0)
		if c.Tabs.FontSizeSp < 6 {
			c.Tabs.FontSizeSp = 10
		}
	}
	if c.Terminal.Typeface == "" {
		c.Terminal.Typeface = c.General.Typeface
	}
	if !resources.IsBundledMonospaceFontFamily(c.Terminal.Typeface) {
		c.Terminal.Typeface = resources.BundledFontFamilyFiraCodeNerdFontMono
	}
	if c.Terminal.FontSizeSp < 6 {
		c.Terminal.FontSizeSp = c.General.FontSizeSp * (13.0 / 14.0)
		if c.Terminal.FontSizeSp < 6 {
			c.Terminal.FontSizeSp = 13
		}
	}
	if c.Viewer.Typeface == "" {
		c.Viewer.Typeface = c.General.Typeface
	}
	if c.Viewer.Typeface != c.General.Typeface && !resources.IsBundledFontFamily(c.Viewer.Typeface) {
		c.Viewer.Typeface = c.General.Typeface
	}
	c.Colors.Theme = NormalizeTheme(c.Colors.Theme)
	theme := themeDefaults(c.Colors.Theme)
	c.Viewer.Background = NormalizeHexColor(c.Viewer.Background, theme.Viewer.Background)
	c.Viewer.Text = NormalizeHexColor(c.Viewer.Text, theme.Viewer.Text)
	c.Viewer.Selection = NormalizeHexColor(c.Viewer.Selection, theme.Viewer.Selection)
	c.Viewer.HexSelection = NormalizeOptionalHexColor(c.Viewer.HexSelection)
	c.Viewer.HexOffsetText = NormalizeOptionalHexColor(c.Viewer.HexOffsetText)
	c.Viewer.HexBytesText = NormalizeOptionalHexColor(c.Viewer.HexBytesText)
	c.Viewer.HexASCIIText = NormalizeOptionalHexColor(c.Viewer.HexASCIIText)
	c.Colors.FilePaneBackground = NormalizeHexColor(c.Colors.FilePaneBackground, theme.Colors.FilePaneBackground)
	c.Colors.FilePaneText = NormalizeHexColor(c.Colors.FilePaneText, theme.Colors.FilePaneText)
	c.Colors.Hover = NormalizeHexColor(c.Colors.Hover, theme.Colors.Hover)
	c.Colors.HoverText = NormalizeHexOrTransparentColor(c.Colors.HoverText, TransparentColor)
	c.Colors.PopupHover = NormalizeHexColor(c.Colors.PopupHover, theme.Colors.PopupHover)
	c.Colors.PopupHoverText = NormalizeHexColor(c.Colors.PopupHoverText, theme.Colors.PopupHoverText)
	c.Colors.Selection = NormalizeHexColor(c.Colors.Selection, theme.Colors.Selection)
	c.Colors.SelectionText = NormalizeHexOrTransparentColor(c.Colors.SelectionText, TransparentColor)
	c.Colors.SelectedFiles = NormalizeHexColor(c.Colors.SelectedFiles, theme.Colors.SelectedFiles)
	c.Colors.SelectedFilesText = NormalizeHexOrTransparentColor(c.Colors.SelectedFilesText, TransparentColor)
	c.Colors.FocusedSelected = NormalizeHexColor(c.Colors.FocusedSelected, theme.Colors.FocusedSelected)
	c.Colors.FocusedSelectedText = NormalizeHexOrTransparentColor(c.Colors.FocusedSelectedText, TransparentColor)
	c.Colors.CurrentDirBg = NormalizeHexColor(c.Colors.CurrentDirBg, theme.Colors.CurrentDirBg)
	c.Colors.CurrentDirText = NormalizeHexColor(c.Colors.CurrentDirText, theme.Colors.CurrentDirText)
	c.Colors.ScrollbarThumb = NormalizeOptionalHexColor(c.Colors.ScrollbarThumb)
	c.Colors.ScrollbarTrack = NormalizeOptionalHexColor(c.Colors.ScrollbarTrack)
	c.Colors.Filenames.Target = NormalizeFilenameTarget(c.Colors.Filenames.Target)
	c.Colors.Filenames.Text = NormalizeOptionalHexColor(c.Colors.Filenames.Text)
	c.Colors.Filenames.Icon = NormalizeFilenameIcon(c.Colors.Filenames.Icon)
	c.Colors.Filenames.AgeRules = NormalizeFilenameAgeRules(c.Colors.Filenames.AgeRules)
	c.adoptTheme()
	c.Colors.Filenames.PermissionRules = NormalizeFilenamePermissionRules(c.Colors.Filenames.PermissionRules)
	c.Colors.Filenames.ExtensionRules = NormalizeFilenameExtensionRules(c.Colors.Filenames.ExtensionRules)
	c.Colors.Filenames.SizeRules = NormalizeFilenameSizeRules(c.Colors.Filenames.SizeRules)
	c.CustomCommands = NormalizeCustomCommands(c.CustomCommands)
	c.TerminalSnippets = NormalizeTerminalSnippets(c.TerminalSnippets)

	c.Viewer.FileEncoding = NormalizeViewerFileEncoding(c.Viewer.FileEncoding)
	c.Viewer.Shell = NormalizeViewerShell(c.Viewer.Shell)
	if c.Viewer.Command == "" {
		c.Viewer.Command = "cat {path}"
	}
	legacyAssociations := NormalizeViewerAssociations(c.Viewer.Associations)
	c.Associations = NormalizeAssociationPrograms(c.Associations)
	if len(legacyAssociations) > 0 {
		combined := append(FlattenAssociationPrograms(c.Associations), legacyAssociations...)
		c.Associations = GroupViewerAssociations(combined)
	} else if len(c.Associations) == 0 {
		c.Associations = GroupViewerAssociations(legacyAssociations)
	}
	c.Viewer.Associations = nil
	c.Viewer.CommandRules = NormalizeViewerCommandRules(c.Viewer.CommandRules)
	if len(c.Viewer.CommandByTarget) > 0 {
		normalized := make(map[string]string, len(c.Viewer.CommandByTarget))
		for rawKey, rawCmd := range c.Viewer.CommandByTarget {
			key := strings.TrimSpace(rawKey)
			cmd := strings.TrimSpace(rawCmd)
			if key == "" || cmd == "" {
				continue
			}
			normalized[key] = cmd
		}
		if len(normalized) == 0 {
			c.Viewer.CommandByTarget = nil
		} else {
			c.Viewer.CommandByTarget = normalized
		}
	} else {
		c.Viewer.CommandByTarget = nil
	}
	if len(c.Viewer.CommandHistory) > 0 {
		history := make([]string, 0, len(c.Viewer.CommandHistory))
		for _, raw := range c.Viewer.CommandHistory {
			cmd := strings.TrimSpace(raw)
			if cmd == "" {
				continue
			}
			duplicate := false
			for _, existing := range history {
				if existing == cmd {
					duplicate = true
					break
				}
			}
			if duplicate {
				continue
			}
			history = append(history, cmd)
			if len(history) >= 100 {
				break
			}
		}
		if len(history) == 0 {
			c.Viewer.CommandHistory = nil
		} else {
			c.Viewer.CommandHistory = history
		}
	} else {
		c.Viewer.CommandHistory = nil
	}
	if strings.TrimSpace(c.Viewer.WordSelectRegex) == "" {
		c.Viewer.WordSelectRegex = "[a-zA-Z0-9]+"
	}
	if c.Viewer.FontSizeSp < 6 {
		c.Viewer.FontSizeSp = c.General.FontSizeSp * (13.0 / 14.0)
		if c.Viewer.FontSizeSp < 6 {
			c.Viewer.FontSizeSp = 13
		}
	}
	if c.Viewer.MaxReadMB <= 0 {
		c.Viewer.MaxReadMB = 1
	}
	if c.Viewer.CommandRefreshMs < 200 {
		c.Viewer.CommandRefreshMs = 1500
	}
	c.Viewer.RemoteSearchMode = NormalizeViewerRemoteSearchMode(c.Viewer.RemoteSearchMode)
	c.Viewer.RemoteSearchCommand = NormalizeViewerRemoteSearchCommand(c.Viewer.RemoteSearchCommand)

	c.normalizeSSHSetups()
}

const (
	ViewerRemoteSearchModeRemote = "remote"
	ViewerRemoteSearchModeLocal  = "local"

	DefaultViewerRemoteSearchCommand = "tail -c +{range_start_1based} {path} | head -c {range_len} | LC_ALL=C grep -aobF {match_limit} -- {pattern} | {result_select}"
	legacyViewerRemoteSearchCommand  = "tail -c +{range_start1} {path} | head -c {range_len} | LC_ALL=C grep -aobF {match_limit} -- {pattern} | {result_select}"
	viewerRemoteSearchDisabledValue  = "off"
)

func NormalizeViewerRemoteSearchMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "default", "auto", ViewerRemoteSearchModeRemote, "command", "utility", "remote-command":
		return ViewerRemoteSearchModeRemote
	case ViewerRemoteSearchModeLocal, "builtin", "internal", "sftp":
		return ViewerRemoteSearchModeLocal
	default:
		return ViewerRemoteSearchModeRemote
	}
}

func NormalizeViewerRemoteSearchCommand(raw string) string {
	cmd := strings.TrimSpace(raw)
	switch strings.ToLower(cmd) {
	case "", "default":
		return DefaultViewerRemoteSearchCommand
	case "off", "none", "disabled":
		return viewerRemoteSearchDisabledValue
	default:
		if cmd == legacyViewerRemoteSearchCommand {
			return DefaultViewerRemoteSearchCommand
		}
		return cmd
	}
}

func EffectiveViewerRemoteSearchCommand(raw string) string {
	cmd := NormalizeViewerRemoteSearchCommand(raw)
	if strings.EqualFold(cmd, viewerRemoteSearchDisabledValue) {
		return ""
	}
	return cmd
}

func (c *Config) normalizeFavoriteLocations() {
	if c == nil {
		return
	}
	if len(c.FavoriteLocations) == 0 {
		c.FavoriteLocations = nil
		return
	}
	out := make([]string, 0, len(c.FavoriteLocations))
	for _, raw := range c.FavoriteLocations {
		loc := strings.TrimSpace(raw)
		if loc == "" {
			continue
		}
		duplicate := false
		for _, existing := range out {
			if sameFavoriteLocation(existing, loc) {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		out = append(out, loc)
	}
	c.FavoriteLocations = out
}

func sameFavoriteLocation(a, b string) bool {
	if filepath.IsAbs(a) && filepath.IsAbs(b) {
		a = filepath.Clean(a)
		b = filepath.Clean(b)
		if os.PathSeparator == '\\' {
			return strings.EqualFold(a, b)
		}
		return a == b
	}
	return a == b
}

func (c *Config) normalizeSSHSetups() {
	if c == nil {
		return
	}
	if len(c.SSH.Setups) == 0 {
		c.SSH.Setups = nil
		return
	}
	out := make([]SSHSetup, 0, len(c.SSH.Setups))
	for _, raw := range c.SSH.Setups {
		setup := SSHSetup{
			Name:          strings.TrimSpace(raw.Name),
			Host:          strings.TrimSpace(raw.Host),
			Port:          raw.Port,
			User:          strings.TrimSpace(raw.User),
			Password:      raw.Password,
			KeyPath:       strings.TrimSpace(raw.KeyPath),
			KeyPassphrase: raw.KeyPassphrase,
			CredentialID:  strings.TrimSpace(raw.CredentialID),
		}
		if setup.Port <= 0 {
			setup.Port = 22
		}
		out = append(out, setup)
	}
	c.SSH.Setups = out
}

func normalizeFullDropPriority(raw []string) []string {
	defaultOrder := []string{"date", "size", "permissions", "name"}
	if len(raw) == 0 {
		return append([]string(nil), defaultOrder...)
	}

	normalize := func(v string) string {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "date", "time", "datetime":
			return "date"
		case "size":
			return "size"
		case "permissions", "permission", "perms", "perm":
			return "permissions"
		case "name", "filename", "file":
			return "name"
		default:
			return ""
		}
	}

	seen := make(map[string]struct{}, len(defaultOrder))
	out := make([]string, 0, len(defaultOrder))
	for _, item := range raw {
		key := normalize(item)
		if key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	for _, key := range defaultOrder {
		if _, exists := seen[key]; exists {
			continue
		}
		out = append(out, key)
	}
	return out
}

func NormalizeViewerFileEncoding(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", ViewerFileEncodingAuto, "detect", "auto-detect", "autodetect":
		return ViewerFileEncodingAuto
	case ViewerFileEncodingUTF8, "utf8":
		return ViewerFileEncodingUTF8
	case ViewerFileEncodingUTF16LE, "utf-16-le", "utf16le", "utf16-le":
		return ViewerFileEncodingUTF16LE
	case ViewerFileEncodingUTF16BE, "utf-16-be", "utf16be", "utf16-be":
		return ViewerFileEncodingUTF16BE
	case ViewerFileEncodingCP437, "437", "ibm437", "codepage437", "oem437":
		return ViewerFileEncodingCP437
	default:
		return ViewerFileEncodingAuto
	}
}

func NormalizeCustomCommand(raw CustomCommand) (CustomCommand, bool) {
	command := strings.TrimSpace(raw.Command)
	if command == "" {
		return CustomCommand{}, false
	}
	name := strings.TrimSpace(raw.Name)
	if name == "" {
		name = customCommandFallbackName(command)
	}
	if name == "" {
		return CustomCommand{}, false
	}
	slot := raw.Slot
	if slot < 1 || slot > 10 {
		slot = 0
	}
	return CustomCommand{
		Slot:    slot,
		Name:    name,
		Command: command,
	}, true
}

func NormalizeCustomCommands(raw []CustomCommand) []CustomCommand {
	if len(raw) == 0 {
		return nil
	}
	slots := make([]CustomCommand, 10)
	used := make([]bool, 10)
	nextSlot := 1
	for _, rawCmd := range raw {
		cmd, ok := NormalizeCustomCommand(rawCmd)
		if !ok {
			continue
		}
		slot := cmd.Slot
		if slot < 1 || slot > 10 {
			for nextSlot <= 10 && used[nextSlot-1] {
				nextSlot++
			}
			if nextSlot > 10 {
				continue
			}
			slot = nextSlot
			nextSlot++
		}
		cmd.Slot = slot
		slots[slot-1] = cmd
		used[slot-1] = true
	}
	out := make([]CustomCommand, 0, 10)
	for i, cmd := range slots {
		if !used[i] {
			continue
		}
		cmd.Slot = i + 1
		out = append(out, cmd)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func NormalizeTerminalSnippet(raw TerminalSnippet) (TerminalSnippet, bool) {
	command := strings.TrimSpace(raw.Command)
	if command == "" || strings.ContainsAny(command, "\r\n") {
		return TerminalSnippet{}, false
	}
	name := strings.TrimSpace(raw.Name)
	if name == "" {
		name = customCommandFallbackName(command)
	}
	scope := strings.ToLower(strings.TrimSpace(raw.Scope))
	context := strings.TrimSpace(raw.Context)
	switch scope {
	case "", TerminalSnippetScopeGlobal:
		scope = TerminalSnippetScopeGlobal
		context = ""
	case TerminalSnippetScopeDirectory, TerminalSnippetScopeRepository:
		if context == "" {
			return TerminalSnippet{}, false
		}
	default:
		return TerminalSnippet{}, false
	}
	return TerminalSnippet{
		Name:    name,
		Command: command,
		Scope:   scope,
		Context: context,
	}, true
}

func NormalizeTerminalSnippets(raw []TerminalSnippet) []TerminalSnippet {
	if len(raw) == 0 {
		return nil
	}
	out := make([]TerminalSnippet, 0, len(raw))
	seen := make(map[string]int, len(raw))
	for _, candidate := range raw {
		snippet, ok := NormalizeTerminalSnippet(candidate)
		if !ok {
			continue
		}
		key := strings.ToLower(snippet.Name) + "\x00" + snippet.Scope + "\x00" + snippet.Context
		if index, exists := seen[key]; exists {
			out[index] = snippet
			continue
		}
		seen[key] = len(out)
		out = append(out, snippet)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func customCommandFallbackName(command string) string {
	for _, line := range strings.Split(command, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) > 48 {
			runes := []rune(line)
			line = strings.TrimSpace(string(runes[:48]))
		}
		return line
	}
	return ""
}

// NormalizeViewerAssociationExtension accepts forms like ".pdf", "pdf", or
// "*.pdf" and converts them to a lowercase suffix match key such as ".pdf".
// Invalid values are dropped by returning an empty string.
func NormalizeViewerAssociationExtension(raw string) string {
	ext := strings.ToLower(strings.TrimSpace(raw))
	if ext == "" {
		return ""
	}
	if strings.HasPrefix(ext, "*.") {
		ext = ext[2:]
	} else if strings.HasPrefix(ext, "*") {
		ext = strings.TrimPrefix(ext, "*")
	}
	ext = strings.TrimLeft(ext, ".")
	if ext == "" {
		return ""
	}
	if strings.ContainsAny(ext, `/\:`) {
		return ""
	}
	return "." + ext
}

func NormalizeViewerAssociationAppPath(raw string) string {
	app := strings.TrimSpace(raw)
	if len(app) >= 2 {
		if (app[0] == '"' && app[len(app)-1] == '"') || (app[0] == '\'' && app[len(app)-1] == '\'') {
			app = strings.TrimSpace(app[1 : len(app)-1])
		}
	}
	return app
}

func NormalizeViewerAssociation(raw ViewerAssociation) (ViewerAssociation, bool) {
	ext := NormalizeViewerAssociationExtension(raw.Extension)
	app := NormalizeViewerAssociationAppPath(raw.AppPath)
	if ext == "" || app == "" {
		return ViewerAssociation{}, false
	}
	return ViewerAssociation{
		Extension: ext,
		AppPath:   app,
	}, true
}

func NormalizeViewerAssociations(raw []ViewerAssociation) []ViewerAssociation {
	if len(raw) == 0 {
		return nil
	}
	byExt := make(map[string]ViewerAssociation, len(raw))
	for _, item := range raw {
		assoc, ok := NormalizeViewerAssociation(item)
		if !ok {
			continue
		}
		byExt[assoc.Extension] = assoc
	}
	if len(byExt) == 0 {
		return nil
	}
	keys := make([]string, 0, len(byExt))
	for ext := range byExt {
		keys = append(keys, ext)
	}
	sort.Strings(keys)
	out := make([]ViewerAssociation, 0, len(keys))
	for _, ext := range keys {
		out = append(out, byExt[ext])
	}
	return out
}

func NormalizeViewerCommandRule(raw ViewerCommandRule) (ViewerCommandRule, bool) {
	pattern := strings.TrimSpace(raw.Pattern)
	command := strings.TrimSpace(raw.Command)
	if pattern == "" || command == "" {
		return ViewerCommandRule{}, false
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return ViewerCommandRule{}, false
	}
	return ViewerCommandRule{
		Pattern: pattern,
		Command: command,
	}, true
}

func NormalizeViewerCommandRules(raw []ViewerCommandRule) []ViewerCommandRule {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw))
	reversed := make([]ViewerCommandRule, 0, len(raw))
	for i := len(raw) - 1; i >= 0; i-- {
		rule, ok := NormalizeViewerCommandRule(raw[i])
		if !ok {
			continue
		}
		if _, exists := seen[rule.Pattern]; exists {
			continue
		}
		seen[rule.Pattern] = struct{}{}
		reversed = append(reversed, rule)
	}
	if len(reversed) == 0 {
		return nil
	}
	out := make([]ViewerCommandRule, 0, len(reversed))
	for i := len(reversed) - 1; i >= 0; i-- {
		out = append(out, reversed[i])
	}
	return out
}

func MatchViewerCommandRules(raw []ViewerCommandRule, filename string) (string, bool) {
	filename = strings.TrimSpace(filename)
	if filename == "" || len(raw) == 0 {
		return "", false
	}
	rules := NormalizeViewerCommandRules(raw)
	if len(rules) == 0 {
		return "", false
	}
	command := ""
	matched := false
	for _, rule := range rules {
		re, err := regexp.Compile(rule.Pattern)
		if err != nil {
			continue
		}
		if re.MatchString(filename) {
			command = rule.Command
			matched = true
		}
	}
	return command, matched
}

func parseAssociationProgramExtensions(raw any) []string {
	switch v := raw.(type) {
	case nil:
		return nil
	case string:
		return splitAssociationProgramExtensions(v)
	case []string:
		out := make([]string, 0, len(v))
		for _, item := range v {
			out = append(out, splitAssociationProgramExtensions(item)...)
		}
		return out
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, splitAssociationProgramExtensions(s)...)
			}
		}
		return out
	default:
		return nil
	}
}

func splitAssociationProgramExtensions(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out = append(out, part)
	}
	return out
}

func associationProgramExtensionsCSV(exts []string) string {
	if len(exts) == 0 {
		return ""
	}
	parts := make([]string, 0, len(exts))
	for _, raw := range exts {
		ext := NormalizeViewerAssociationExtension(raw)
		if ext == "" {
			continue
		}
		parts = append(parts, strings.TrimPrefix(ext, "."))
	}
	return strings.Join(parts, ", ")
}

func NormalizeAssociationPrograms(raw []AssociationProgram) []AssociationProgram {
	if len(raw) == 0 {
		return nil
	}
	byApp := make(map[string]map[string]struct{}, len(raw))
	for _, item := range raw {
		app := NormalizeViewerAssociationAppPath(item.AppPath)
		if app == "" {
			continue
		}
		exts := byApp[app]
		if exts == nil {
			exts = make(map[string]struct{})
			byApp[app] = exts
		}
		for _, rawExt := range item.Extensions {
			ext := NormalizeViewerAssociationExtension(rawExt)
			if ext == "" {
				continue
			}
			exts[ext] = struct{}{}
		}
	}
	if len(byApp) == 0 {
		return nil
	}
	apps := make([]string, 0, len(byApp))
	for app := range byApp {
		apps = append(apps, app)
	}
	sort.Strings(apps)
	out := make([]AssociationProgram, 0, len(apps))
	for _, app := range apps {
		extMap := byApp[app]
		if len(extMap) == 0 {
			continue
		}
		exts := make([]string, 0, len(extMap))
		for ext := range extMap {
			exts = append(exts, ext)
		}
		sort.Strings(exts)
		out = append(out, AssociationProgram{
			AppPath:    app,
			Extensions: exts,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func FlattenAssociationPrograms(raw []AssociationProgram) []ViewerAssociation {
	if len(raw) == 0 {
		return nil
	}
	flat := make([]ViewerAssociation, 0)
	for _, group := range NormalizeAssociationPrograms(raw) {
		for _, ext := range group.Extensions {
			flat = append(flat, ViewerAssociation{
				Extension: ext,
				AppPath:   group.AppPath,
			})
		}
	}
	return NormalizeViewerAssociations(flat)
}

func GroupViewerAssociations(raw []ViewerAssociation) []AssociationProgram {
	flat := NormalizeViewerAssociations(raw)
	if len(flat) == 0 {
		return nil
	}
	byApp := make(map[string][]string, len(flat))
	for _, assoc := range flat {
		byApp[assoc.AppPath] = append(byApp[assoc.AppPath], assoc.Extension)
	}
	apps := make([]string, 0, len(byApp))
	for app := range byApp {
		apps = append(apps, app)
	}
	sort.Strings(apps)
	out := make([]AssociationProgram, 0, len(apps))
	for _, app := range apps {
		exts := byApp[app]
		sort.Strings(exts)
		out = append(out, AssociationProgram{
			AppPath:    app,
			Extensions: exts,
		})
	}
	return out
}

func defaultColumnWidths() ColumnWidths {
	return ColumnWidths{
		NameChars:        defaultNameChars,
		BriefChars:       defaultBriefChars,
		FullDropPriority: []string{"date", "size", "permissions", "name"},
		ShowPermissions:  true,
		PermissionFormat: "auto",
	}
}

func normalizeColumnChars(v, fallback float32) float32 {
	if v <= 0 {
		return fallback
	}
	if v < 1 {
		return 1
	}
	return v
}

func roundLegacyColumnChars(v float32) float32 {
	rounded := float32(math.Round(float64(v*2.0))) / 2.0
	if rounded < 1 {
		return 1
	}
	return rounded
}

func legacyWidthDpToChars(widthDp, padDp int, includeIcon bool) float32 {
	if widthDp < 1 {
		return 0
	}
	if padDp < 1 {
		padDp = defaultColumnPadDp
	}
	textWidth := widthDp - 2*padDp
	if includeIcon {
		textWidth -= defaultNameIconReserveDp
	}
	if textWidth < 1 {
		textWidth = 1
	}
	return roundLegacyColumnChars(float32(textWidth) / float32(defaultApproxCharPx))
}

func columnWidthDp(chars float32, includeIcon bool) int {
	textWidth := int(math.Round(float64(normalizeColumnChars(chars, 1) * float32(defaultApproxCharPx))))
	if textWidth < 1 {
		textWidth = 1
	}
	width := textWidth + columnPadReserveDp()
	if includeIcon {
		width += defaultNameIconReserveDp
	}
	return width
}

func ColumnPadDp() int {
	return defaultColumnPadDp
}

func FullColumnGapDp() int {
	return defaultFullColumnGapDp
}

func BriefGapDp() int {
	return defaultBriefGapDp
}

func NameWidthDp(cfg *Config) int {
	if cfg == nil {
		return columnWidthDp(defaultNameChars, true)
	}
	return columnWidthDp(cfg.Columns.NameChars, true)
}

func NameMinWidthDp(cfg *Config) int {
	width := NameWidthDp(cfg)
	if width < defaultNameMinWidthDp {
		return width
	}
	return defaultNameMinWidthDp
}

func PermWidthDp(cfg *Config) int {
	chars := float32(defaultPermWidthChars)
	if cfg != nil && cfg.Columns.PermissionFormat == "octal" {
		chars = defaultOctalWidthChars
	}
	return columnWidthDp(chars, false)
}

func SizeWidthDp(cfg *Config) int {
	return columnWidthDp(defaultSizeWidthChars, false)
}

func DateWidthDp(cfg *Config) int {
	chars := float32(defaultDateWidthChars)
	if cfg != nil && len(cfg.DateFormats) > 0 {
		// formatDate keeps a small safety reserve when exact glyph metrics are
		// unavailable. Include the same half-character here so the preferred
		// (first) layout is not skipped at the column's configured width.
		if preferred := float32(utf8.RuneCountInString(cfg.DateFormats[0])) + 0.5; preferred > chars {
			chars = preferred
		}
	}
	return columnWidthDp(chars, false)
}

func BriefWidthDp(cfg *Config) int {
	if cfg == nil {
		return briefMinWidthDp(defaultBriefChars)
	}
	return briefMinWidthDp(cfg.Columns.BriefChars)
}

func SizeMinWidthDp(cfg *Config) int {
	padReserve := columnPadReserveDp()
	return defaultApproxCharPx*5 + 8 + padReserve
}

func PermMinWidthDp(cfg *Config) int {
	// Permissions can fall back from symbolic to the four-digit octal form
	// as the pane narrows, so the minimum only needs to fit that fallback.
	return columnWidthDp(defaultOctalWidthChars, false)
}

func DateMinWidthDp(cfg *Config) int {
	shortestDate := 5
	if cfg != nil && len(cfg.DateFormats) > 0 {
		shortestDate = utf8.RuneCountInString(cfg.DateFormats[0])
		for _, format := range cfg.DateFormats[1:] {
			n := utf8.RuneCountInString(format)
			if n < shortestDate {
				shortestDate = n
			}
		}
	}
	padReserve := columnPadReserveDp()
	return defaultApproxCharPx*shortestDate + 16 + padReserve
}

func columnPadReserveDp() int {
	return 2 * defaultColumnPadDp
}

func briefMinWidthDp(chars float32) int {
	textWidth := int(math.Round(float64(normalizeColumnChars(chars, 1) * float32(defaultApproxCharPx))))
	if textWidth < 1 {
		textWidth = 1
	}
	return textWidth + defaultNameTextReserveDp + columnPadReserveDp() + defaultNameIconReserveDp
}
