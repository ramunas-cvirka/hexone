// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"hexone/fm"
	"hexone/shells"
	"hexone/ui/kit"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	headlessterm "github.com/danielgatis/go-headless-term"
)

type terminalSnippetContext struct {
	directory         string
	directoryDisplay  string
	repository        string
	repositoryDisplay string
}

type terminalSnippetMenuItem struct {
	configIndex int
	snippet     fm.TerminalSnippet
}

type terminalSnippetEditorState struct {
	nameEdit    widget.Editor
	commandEdit widget.Editor
	scope       string
	context     terminalSnippetContext
	wantFocus   bool
	lastErr     string

	scopeClicks   [3]widget.Clickable
	cancelClick   widget.Clickable
	saveClick     widget.Clickable
	closeClick    widget.Clickable
	backdropClick widget.Clickable
	scopeAnim     kit.Choice
	actionsAnim   kit.Anim
}

func (ui *UI) toggleTerminalSnippetMenu(now time.Time) {
	if ui == nil {
		return
	}
	if ui.terminalSnippetEditor != nil {
		return
	}
	ui.terminalSnippetMenuOpen = !ui.terminalSnippetMenuOpen
	if ui.terminalSnippetMenuOpen {
		ui.terminalSnippetMenuOpenedAt = now
		ui.terminalSnippetMenuSelected = 0
		ui.closeCustomCommandMenu()
		ui.closeFunctionBarToolsMenu()
		return
	}
	ui.closeTerminalSnippetMenu()
}

func (ui *UI) closeTerminalSnippetMenu() {
	if ui == nil {
		return
	}
	ui.terminalSnippetMenuOpen = false
	ui.terminalSnippetMenuOpenedAt = time.Time{}
	ui.terminalSnippetMenuSelected = -1
	ui.terminalSnippetMenuHoverID = ""
	ui.terminalSnippetMenuHoverAnim = kit.Anim{}
}

func (ui *UI) terminalSnippetContext() terminalSnippetContext {
	if ui == nil || ui.terminal == nil {
		return terminalSnippetContext{}
	}
	st := ui.terminal
	if loc, ok := st.osc7Location(); ok {
		if shells.IsLocalHost(loc.Host) {
			dir := filepath.Clean(shells.LocalDir(loc.Dir))
			return localTerminalSnippetContext(dir)
		}
		dir := strings.TrimSpace(loc.Dir)
		if dir == "" {
			return terminalSnippetContext{}
		}
		host := strings.ToLower(strings.TrimSpace(loc.Host))
		port := loc.Port
		if port <= 0 {
			port = 22
		}
		user := strings.TrimSpace(loc.User)
		identity := host
		if user != "" {
			identity = user + "@" + identity
		}
		key := fmt.Sprintf("ssh://%s:%d%s", identity, port, dir)
		return terminalSnippetContext{
			directory:        key,
			directoryDisplay: identity + ":" + dir,
		}
	}
	if dir, ok := st.currentDir(); ok {
		return localTerminalSnippetContext(dir)
	}
	return terminalSnippetContext{}
}

func localTerminalSnippetContext(dir string) terminalSnippetContext {
	dir = filepath.Clean(strings.TrimSpace(dir))
	if dir == "" || dir == "." {
		return terminalSnippetContext{}
	}
	ctx := terminalSnippetContext{
		directory:        terminalSnippetLocalKey(dir),
		directoryDisplay: dir,
	}
	if root, ok := findTerminalSnippetRepository(dir); ok {
		ctx.repository = terminalSnippetLocalKey(root)
		ctx.repositoryDisplay = root
	}
	return ctx
}

func terminalSnippetLocalKey(path string) string {
	clean := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		clean = strings.ToLower(clean)
	}
	return clean
}

func findTerminalSnippetRepository(dir string) (string, bool) {
	dir = filepath.Clean(strings.TrimSpace(dir))
	for dir != "" {
		if info, err := os.Stat(filepath.Join(dir, ".git")); err == nil && (info.IsDir() || info.Mode().IsRegular()) {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", false
}

func (ui *UI) applicableTerminalSnippets() []terminalSnippetMenuItem {
	if ui == nil || ui.fmCfg == nil {
		return nil
	}
	ctx := ui.terminalSnippetContext()
	items := make([]terminalSnippetMenuItem, 0, len(ui.fmCfg.TerminalSnippets))
	for i, raw := range ui.fmCfg.TerminalSnippets {
		snippet, ok := fm.NormalizeTerminalSnippet(raw)
		if !ok {
			continue
		}
		matches := snippet.Scope == fm.TerminalSnippetScopeGlobal ||
			(snippet.Scope == fm.TerminalSnippetScopeDirectory && ctx.directory != "" && snippet.Context == ctx.directory) ||
			(snippet.Scope == fm.TerminalSnippetScopeRepository && ctx.repository != "" && snippet.Context == ctx.repository)
		if matches {
			items = append(items, terminalSnippetMenuItem{configIndex: i, snippet: snippet})
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		left := terminalSnippetScopeRank(items[i].snippet.Scope)
		right := terminalSnippetScopeRank(items[j].snippet.Scope)
		if left != right {
			return left < right
		}
		return strings.ToLower(items[i].snippet.Name) < strings.ToLower(items[j].snippet.Name)
	})
	return items
}

func terminalSnippetScopeRank(scope string) int {
	switch scope {
	case fm.TerminalSnippetScopeRepository:
		return 0
	case fm.TerminalSnippetScopeDirectory:
		return 1
	default:
		return 2
	}
}

func ensureTerminalSnippetClickables(clicks *[]widget.Clickable, n int) {
	if n <= cap(*clicks) {
		*clicks = (*clicks)[:n]
		return
	}
	old := *clicks
	*clicks = make([]widget.Clickable, n)
	copy(*clicks, old)
}

func (ui *UI) insertTerminalSnippet(snippet fm.TerminalSnippet) bool {
	if ui == nil || ui.terminal == nil {
		return false
	}
	normalized, ok := fm.NormalizeTerminalSnippet(snippet)
	if !ok {
		return false
	}
	ui.terminal.writeString(normalized.Command)
	ui.terminal.focusKeyboard()
	ui.closeTerminalSnippetMenu()
	return true
}

func (ui *UI) removeTerminalSnippet(index int) bool {
	if ui == nil || ui.fmCfg == nil || index < 0 || index >= len(ui.fmCfg.TerminalSnippets) {
		return false
	}
	previous := append([]fm.TerminalSnippet(nil), ui.fmCfg.TerminalSnippets...)
	ui.fmCfg.TerminalSnippets = append(ui.fmCfg.TerminalSnippets[:index], ui.fmCfg.TerminalSnippets[index+1:]...)
	if err := ui.saveFMConfigWithOptions("terminal-snippets", false); err != nil {
		ui.fmCfg.TerminalSnippets = previous
		if ui.terminal != nil {
			ui.terminal.setError("save snippets failed: " + err.Error())
		}
		return false
	}
	return true
}

func (ui *UI) openTerminalSnippetEditor() {
	if ui == nil {
		return
	}
	ctx := ui.terminalSnippetContext()
	scope := fm.TerminalSnippetScopeGlobal
	if ctx.repository != "" {
		scope = fm.TerminalSnippetScopeRepository
	} else if ctx.directory != "" {
		scope = fm.TerminalSnippetScopeDirectory
	}
	st := &terminalSnippetEditorState{
		scope:     scope,
		context:   ctx,
		wantFocus: true,
	}
	st.nameEdit.SingleLine = true
	st.nameEdit.Submit = true
	st.commandEdit.SingleLine = true
	st.commandEdit.Submit = true
	st.commandEdit.SetText(ui.terminal.currentCommandDraft())
	ui.terminalSnippetEditor = st
	ui.closeTerminalSnippetMenu()
}

func (ui *UI) closeTerminalSnippetEditor() {
	if ui == nil {
		return
	}
	ui.terminalSnippetEditor = nil
	if ui.terminal != nil {
		ui.terminal.focusKeyboard()
	}
}

func (st *terminalSnippetEditorState) selectedContext() (string, string, bool) {
	if st == nil {
		return "", "", false
	}
	switch st.scope {
	case fm.TerminalSnippetScopeGlobal:
		return "", "Available in every terminal", true
	case fm.TerminalSnippetScopeDirectory:
		return st.context.directory, st.context.directoryDisplay, st.context.directory != ""
	case fm.TerminalSnippetScopeRepository:
		return st.context.repository, st.context.repositoryDisplay, st.context.repository != ""
	default:
		return "", "", false
	}
}

func (ui *UI) saveTerminalSnippetEditor() bool {
	if ui == nil || ui.fmCfg == nil || ui.terminalSnippetEditor == nil {
		return false
	}
	st := ui.terminalSnippetEditor
	context, _, available := st.selectedContext()
	if !available {
		st.lastErr = "The selected scope is unavailable for this terminal location."
		return false
	}
	snippet, ok := fm.NormalizeTerminalSnippet(fm.TerminalSnippet{
		Name:    st.nameEdit.Text(),
		Command: st.commandEdit.Text(),
		Scope:   st.scope,
		Context: context,
	})
	if !ok {
		st.lastErr = "Enter a command to save."
		return false
	}
	previous := append([]fm.TerminalSnippet(nil), ui.fmCfg.TerminalSnippets...)
	ui.fmCfg.TerminalSnippets = fm.NormalizeTerminalSnippets(append(ui.fmCfg.TerminalSnippets, snippet))
	if err := ui.saveFMConfigWithOptions("terminal-snippets", false); err != nil {
		ui.fmCfg.TerminalSnippets = previous
		st.lastErr = "Save failed: " + err.Error()
		return false
	}
	ui.closeTerminalSnippetEditor()
	return true
}

func (s *terminalSession) currentCommandDraft() string {
	if s == nil || s.term == nil {
		return ""
	}
	if selected := strings.TrimSpace(s.selectedText(false)); selected != "" && !strings.Contains(selected, "\n") {
		return selected
	}
	draft, last, reliable := s.trackedCommand()
	if reliable {
		if draft != "" {
			return draft
		}
		if last != "" {
			return last
		}
	}
	screen := s.commandFromScreen()
	if screen != "" {
		return screen
	}
	return last
}

func (s *terminalSession) commandFromScreen() string {
	s.parserMu.Lock()
	defer s.parserMu.Unlock()
	if s.term.IsAlternateScreen() {
		return ""
	}
	row, col := s.term.CursorPos()
	rows, cols := s.term.Rows(), s.term.Cols()
	if row < 0 || row >= rows || cols <= 0 {
		return ""
	}
	if col < 0 {
		col = 0
	}
	if col > cols {
		col = cols
	}
	parts := []string{terminalScreenLineText(s.term, row, col)}
	for previous := row - 1; previous >= 0 && len(parts) < 8; previous-- {
		line := terminalScreenLineText(s.term, previous, cols)
		if terminalScreenLineLastColumnBlank(s.term, previous, cols) {
			break
		}
		parts = append([]string{line}, parts...)
	}
	return stripTerminalPrompt(strings.Join(parts, ""))
}

func (s *terminalSession) trackedCommand() (draft, last string, reliable bool) {
	if s == nil {
		return "", "", false
	}
	s.inputMu.Lock()
	defer s.inputMu.Unlock()
	return strings.TrimSpace(string(s.commandDraft)), s.lastCommand, s.commandReliable
}

func (s *terminalSession) trackCommandInput(data []byte) {
	if s == nil || len(data) == 0 {
		return
	}
	s.inputMu.Lock()
	defer s.inputMu.Unlock()
	for len(data) > 0 {
		if data[0] == '\x1b' {
			sequence, rest := terminalInputEscapeSequence(data)
			s.trackCommandEscape(sequence)
			data = rest
			continue
		}
		switch data[0] {
		case '\r', '\n':
			if s.commandReliable {
				command := strings.TrimSpace(string(s.commandDraft))
				if command != "" && !strings.ContainsAny(command, "\r\n") {
					s.lastCommand = command
					if target, ok := shells.ParseSSHCommand(command); ok {
						s.lastSSHTarget = target
						s.hasLastSSHTarget = true
					}
				}
			} else if command := s.commandFromScreen(); command != "" && !strings.ContainsAny(command, "\r\n") {
				s.lastCommand = command
				if target, ok := shells.ParseSSHCommand(command); ok {
					s.lastSSHTarget = target
					s.hasLastSSHTarget = true
				}
			}
			s.commandDraft = s.commandDraft[:0]
			s.commandCursor = 0
			s.commandReliable = true
			data = data[1:]
			continue
		case 0x03: // Ctrl+C
			s.commandDraft = s.commandDraft[:0]
			s.commandCursor = 0
			s.commandReliable = true
		case 0x01: // Ctrl+A
			s.commandCursor = 0
		case 0x05: // Ctrl+E
			s.commandCursor = len(s.commandDraft)
		case 0x0b: // Ctrl+K
			s.commandDraft = s.commandDraft[:s.commandCursor]
		case 0x15: // Ctrl+U
			s.commandDraft = append([]rune(nil), s.commandDraft[s.commandCursor:]...)
			s.commandCursor = 0
		case 0x17: // Ctrl+W
			s.trackCommandDeleteWord()
		case 0x7f, 0x08:
			s.trackCommandBackspace()
		case '\t':
			// Completion can replace much more than the tab itself; use the
			// rendered prompt line if the user saves before pressing Enter.
			s.commandReliable = false
		default:
			r, size := utf8.DecodeRune(data)
			if r != utf8.RuneError || size > 1 {
				if unicode.IsControl(r) {
					// Readline/fish/zsh bind many control bytes to history and
					// editing actions that are not portable to emulate here.
					s.commandReliable = false
				} else {
					s.trackCommandInsert(r)
				}
				data = data[size:]
				continue
			}
		}
		data = data[1:]
	}
}

func (s *terminalSession) trackedSSHTarget() (shells.SSHTarget, bool) {
	if s == nil {
		return shells.SSHTarget{}, false
	}
	s.inputMu.Lock()
	defer s.inputMu.Unlock()
	return s.lastSSHTarget, s.hasLastSSHTarget
}

func terminalInputEscapeSequence(data []byte) (sequence, rest []byte) {
	if len(data) <= 1 {
		return data, nil
	}
	if data[1] == '[' {
		for i := 2; i < len(data); i++ {
			if data[i] >= 0x40 && data[i] <= 0x7e {
				return data[:i+1], data[i+1:]
			}
		}
		return data, nil
	}
	if data[1] == 'O' && len(data) >= 3 {
		return data[:3], data[3:]
	}
	return data[:2], data[2:]
}

func (s *terminalSession) trackCommandEscape(sequence []byte) {
	if len(sequence) < 2 {
		s.commandReliable = false
		return
	}
	switch string(sequence) {
	case "\x1b[D", "\x1bOD":
		if s.commandCursor > 0 {
			s.commandCursor--
		}
	case "\x1b[C", "\x1bOC":
		if s.commandCursor < len(s.commandDraft) {
			s.commandCursor++
		}
	case "\x1b[H", "\x1b[1~", "\x1bOH":
		s.commandCursor = 0
	case "\x1b[F", "\x1b[4~", "\x1bOF":
		s.commandCursor = len(s.commandDraft)
	case "\x1b[3~":
		if s.commandCursor < len(s.commandDraft) {
			s.commandDraft = append(s.commandDraft[:s.commandCursor], s.commandDraft[s.commandCursor+1:]...)
		}
	case "\x1b[200~", "\x1b[201~":
		// Bracketed-paste delimiters are not part of the command.
	default:
		// History navigation, word movement, completion menus, and application
		// key modes can all replace text in ways that cannot be reconstructed
		// from the bytes alone.
		s.commandReliable = false
	}
}

func (s *terminalSession) trackCommandInsert(r rune) {
	if s.commandCursor < 0 || s.commandCursor > len(s.commandDraft) {
		s.commandCursor = len(s.commandDraft)
	}
	s.commandDraft = append(s.commandDraft, 0)
	copy(s.commandDraft[s.commandCursor+1:], s.commandDraft[s.commandCursor:])
	s.commandDraft[s.commandCursor] = r
	s.commandCursor++
}

func (s *terminalSession) trackCommandBackspace() {
	if s.commandCursor <= 0 || s.commandCursor > len(s.commandDraft) {
		return
	}
	s.commandDraft = append(s.commandDraft[:s.commandCursor-1], s.commandDraft[s.commandCursor:]...)
	s.commandCursor--
}

func (s *terminalSession) trackCommandDeleteWord() {
	for s.commandCursor > 0 && unicode.IsSpace(s.commandDraft[s.commandCursor-1]) {
		s.trackCommandBackspace()
	}
	for s.commandCursor > 0 && !unicode.IsSpace(s.commandDraft[s.commandCursor-1]) {
		s.trackCommandBackspace()
	}
}

func terminalScreenLineText(term *headlessterm.Terminal, row, end int) string {
	if term == nil || row < 0 || end <= 0 {
		return ""
	}
	var b strings.Builder
	for col := 0; col < end; col++ {
		cell := term.Cell(row, col)
		if cell == nil {
			continue
		}
		r := terminalCellFromHeadless(*cell).Rune
		if r != 0 {
			b.WriteRune(r)
		}
	}
	return strings.TrimRight(b.String(), " ")
}

func terminalScreenLineLastColumnBlank(term *headlessterm.Terminal, row, cols int) bool {
	if term == nil || row < 0 || cols <= 0 {
		return true
	}
	cell := term.Cell(row, cols-1)
	if cell == nil {
		return true
	}
	r := terminalCellFromHeadless(*cell).Rune
	return r == 0 || r == ' '
}

func stripTerminalPrompt(line string) string {
	line = strings.TrimSpace(line)
	if line == "" {
		return ""
	}
	best := -1
	for _, marker := range []string{"❯ ", "❮", "➜ ", "λ ", "$ ", "# ", "% ", "> "} {
		if index := terminalPromptMarkerIndex(line, marker); index >= 0 {
			end := index + len(marker)
			if best < 0 || end < best {
				best = end
			}
		}
	}
	if best >= 0 && best <= len(line) {
		line = line[best:]
	}
	return strings.TrimSpace(line)
}

func terminalPromptMarkerIndex(line, marker string) int {
	index := strings.Index(line, marker)
	if index < 0 || index > 96 {
		return -1
	}
	if marker == "❯ " || marker == "❮" || marker == "➜ " || marker == "λ " || index == 0 {
		return index
	}
	prefix := line[:index]
	if strings.ContainsAny(prefix, "@:/\\~[]()") {
		return index
	}
	if marker == "> " && strings.HasPrefix(strings.ToLower(strings.TrimSpace(prefix)), "ps ") {
		return index
	}
	return -1
}

func (ui *UI) handleTerminalSnippetMenuKeys(gtx layout.Context) {
	if ui == nil || !ui.terminalSnippetMenuOpen {
		return
	}
	items := ui.applicableTerminalSnippets()
	count := len(items) + 1
	if count < 1 {
		count = 1
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameEscape},
			key.Filter{Name: key.NameUpArrow},
			key.Filter{Name: key.NameDownArrow},
			key.Filter{Name: key.NameEnter},
			key.Filter{Name: key.NameReturn},
		)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press || ke.Modifiers != 0 {
			continue
		}
		switch ke.Name {
		case key.NameEscape:
			ui.closeTerminalSnippetMenu()
		case key.NameUpArrow:
			ui.terminalSnippetMenuSelected--
			if ui.terminalSnippetMenuSelected < 0 {
				ui.terminalSnippetMenuSelected = count - 1
			}
		case key.NameDownArrow:
			ui.terminalSnippetMenuSelected++
			if ui.terminalSnippetMenuSelected >= count {
				ui.terminalSnippetMenuSelected = 0
			}
		case key.NameEnter, key.NameReturn:
			if ui.terminalSnippetMenuSelected <= 0 {
				ui.openTerminalSnippetEditor()
			} else if index := ui.terminalSnippetMenuSelected - 1; index >= 0 && index < len(items) {
				ui.insertTerminalSnippet(items[index].snippet)
			}
		}
		gtx.Execute(op.InvalidateCmd{})
		return
	}
}

func (ui *UI) handleTerminalSnippetShortcut(gtx layout.Context) {
	if ui == nil || ui.terminal == nil || ui.terminalSnippetEditor != nil {
		return
	}
	anyMods := ^key.Modifiers(0)
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &ui.terminal.keyTag, Name: "P", Required: key.ModShortcut | key.ModShift, Optional: anyMods},
			key.Filter{Focus: &ui.terminal.keyTag, Name: "p", Required: key.ModShortcut | key.ModShift, Optional: anyMods},
		)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if ok && ke.State == key.Press {
			ui.toggleTerminalSnippetMenu(gtx.Now)
			gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
}

func (ui *UI) handleTerminalSnippetEditorPreLayoutInput(gtx layout.Context) {
	st := ui.terminalSnippetEditor
	if ui == nil || st == nil {
		return
	}
	for _, editor := range []*widget.Editor{&st.nameEdit, &st.commandEdit} {
		for {
			ev, ok := editor.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.ChangeEvent); ok {
				st.lastErr = ""
			}
		}
	}
	anyMods := ^key.Modifiers(0)
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameEscape, Optional: anyMods},
			key.Filter{Name: "S", Required: key.ModShortcut, Optional: anyMods},
			key.Filter{Name: "s", Required: key.ModShortcut, Optional: anyMods},
		)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if ke.Name == key.NameEscape {
			ui.closeTerminalSnippetEditor()
		} else {
			ui.saveTerminalSnippetEditor()
		}
		gtx.Execute(op.InvalidateCmd{})
		return
	}
}

func (ui *UI) layoutTerminalSnippetMenuPopup(th *material.Theme, gtx layout.Context) layout.Dimensions {
	if ui == nil || !ui.terminalSnippetMenuOpen {
		return layout.Dimensions{}
	}
	ui.handleTerminalSnippetMenuKeys(gtx)
	if !ui.terminalSnippetMenuOpen {
		return layout.Dimensions{}
	}
	items := ui.applicableTerminalSnippets()
	ensureTerminalSnippetClickables(&ui.terminalSnippetMenuClicks, len(items)+1)
	ensureTerminalSnippetClickables(&ui.terminalSnippetRemoveClicks, len(items))
	if ui.terminalSnippetMenuClicks[0].Clicked(gtx) {
		ui.openTerminalSnippetEditor()
		gtx.Execute(op.InvalidateCmd{})
		return layout.Dimensions{}
	}
	for i := range items {
		if ui.terminalSnippetRemoveClicks[i].Clicked(gtx) {
			ui.removeTerminalSnippet(items[i].configIndex)
			gtx.Execute(op.InvalidateCmd{})
			return layout.Dimensions{}
		}
		if ui.terminalSnippetMenuClicks[i+1].Clicked(gtx) {
			ui.insertTerminalSnippet(items[i].snippet)
			gtx.Execute(op.InvalidateCmd{})
			return layout.Dimensions{}
		}
	}
	if ui.terminalSnippetMenuSelected < 0 || ui.terminalSnippetMenuSelected > len(items) {
		ui.terminalSnippetMenuSelected = 0
	}

	alpha, slideY, animating := kit.Opening(gtx.Now, ui.terminalSnippetMenuOpenedAt)
	if animating {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(16 * time.Millisecond)})
	}
	block := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	event.Op(gtx.Ops, &ui.terminalSnippetMenuTag)
	block.Pop()
	macro := op.Record(gtx.Ops)
	card := ui.layoutTerminalSnippetMenuCard(th, gtx, items, alpha)
	call := macro.Stop()
	margin := gtx.Dp(unit.Dp(10))
	anchorY := gtx.Constraints.Max.Y - card.Size.Y - gtx.Dp(unit.Dp(30)) - slideY
	if ui.terminal != nil {
		if paneHeight, _, ok := ui.terminal.paneMetrics(); ok {
			anchorY = gtx.Constraints.Max.Y - paneHeight + gtx.Dp(unit.Dp(4)) + ui.tabStripHeight(gtx) + gtx.Dp(unit.Dp(3)) + slideY
		}
	}
	anchor := image.Pt(
		gtx.Constraints.Max.X-card.Size.X-margin,
		anchorY,
	)
	anchor = clampFilePaneMenuPoint(anchor, card.Size, gtx.Constraints.Max)
	offset := op.Offset(anchor).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
	ui.handleTerminalSnippetMenuOutsideClick(gtx)
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (ui *UI) handleTerminalSnippetMenuOutsideClick(gtx layout.Context) {
	if ui == nil || !ui.terminalSnippetMenuOpen {
		return
	}
	pressedBody := popupPressed(gtx, &ui.terminalSnippetMenuBodyTag)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &ui.terminalSnippetMenuTag, Kinds: pointer.Press})
		if !ok {
			return
		}
		pe, ok := ev.(pointer.Event)
		if ok && pe.Kind == pointer.Press && pe.Buttons.Contain(pointer.ButtonPrimary) && !pressedBody {
			ui.closeTerminalSnippetMenu()
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func (ui *UI) layoutTerminalSnippetMenuCard(th *material.Theme, gtx layout.Context, items []terminalSnippetMenuItem, alpha float32) layout.Dimensions {
	width := ui.filePaneFavoriteMenuWidth(gtx)
	hoverID := ""
	if len(ui.terminalSnippetMenuClicks) > 0 && ui.terminalSnippetMenuClicks[0].Hovered() {
		hoverID = "snippet-save-current"
	} else {
		for i := range items {
			if i+1 < len(ui.terminalSnippetMenuClicks) && ui.terminalSnippetMenuClicks[i+1].Hovered() {
				hoverID = fmt.Sprintf("snippet:%d", items[i].configIndex)
				break
			}
		}
	}
	if hoverID != ui.terminalSnippetMenuHoverID {
		ui.terminalSnippetMenuHoverID = hoverID
		ui.terminalSnippetMenuHoverAnim.SetHover(hoverID, gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
	}
	theme := ui.filePanePopupTheme()
	return kit.FixedWidth(gtx, width, func(gtx layout.Context) layout.Dimensions {
		dims := kit.FillRoundedClip(gtx, gtx.Dp(unit.Dp(filePaneOverlayCornerDp)), kit.Fade(theme.Bg, alpha), kit.Fade(theme.Border, alpha), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.FixedHeight(gtx, ui.filePaneFavoriteMenuTitleHeight(gtx), func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7), Top: unit.Dp(3), Bottom: unit.Dp(1)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							lbl := material.Caption(th, "Snippets")
							lbl.Font.Typeface = ui.interfaceTypeface()
							lbl.Font.Weight = font.Medium
							lbl.TextSize = ui.scaleInterfaceFontSize(9)
							lbl.Color = kit.Fade(theme.Title, alpha)
							lbl.MaxLines = 1
							lbl.Truncator = "…"
							return kit.CenteredLabel(gtx, lbl)
						})
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					hoverFill, animating := ui.terminalSnippetMenuHoverAnim.Hover(gtx.Now, "snippet-save-current")
					if hoverID == "" && ui.terminalSnippetMenuSelected == 0 && hoverFill < 1 {
						hoverFill = 1
					}
					if animating {
						gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(16 * time.Millisecond)})
					}
					item := fileFavoriteItem{label: "Save current command…", addCurrent: true}
					return ui.layoutFilePaneFavoriteMenuItem(th, gtx, theme, &ui.terminalSnippetMenuClicks[0], nil, item, hoverFill, alpha, 0)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return ui.layoutTerminalSnippetMenuSeparator(gtx, theme, alpha)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(items) == 0 {
						item := fileFavoriteItem{label: "No snippets here", disabled: true}
						return ui.layoutFilePaneFavoriteMenuItem(th, gtx, theme, nil, nil, item, 0, alpha, 0)
					}
					rowH := ui.filePaneFavoriteMenuRowHeight(gtx)
					maxRows := len(items)
					if maxRows > 12 {
						maxRows = 12
					}
					ui.terminalSnippetList.Axis = layout.Vertical
					return kit.FixedHeight(gtx, rowH*maxRows, func(gtx layout.Context) layout.Dimensions {
						return ui.terminalSnippetList.Layout(gtx, len(items), func(gtx layout.Context, index int) layout.Dimensions {
							item := items[index]
							id := fmt.Sprintf("snippet:%d", item.configIndex)
							hoverFill, animating := ui.terminalSnippetMenuHoverAnim.Hover(gtx.Now, id)
							if hoverID == "" && ui.terminalSnippetMenuSelected == index+1 && hoverFill < 1 {
								hoverFill = 1
							}
							if animating {
								gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(16 * time.Millisecond)})
							}
							favorite := fileFavoriteItem{label: item.snippet.Name, removable: true}
							return ui.layoutFilePaneFavoriteMenuItem(th, gtx, theme, &ui.terminalSnippetMenuClicks[index+1], &ui.terminalSnippetRemoveClicks[index], favorite, hoverFill, alpha, 0)
						})
					})
				}),
			)
		})
		registerPopupArea(gtx, &ui.terminalSnippetMenuBodyTag, dims.Size)
		return dims
	})
}

func (ui *UI) layoutTerminalSnippetMenuSeparator(gtx layout.Context, theme kit.PopupColors, alpha float32) layout.Dimensions {
	sepH := ui.filePaneFavoriteMenuSeparatorHeight(gtx)
	return kit.FixedHeight(gtx, sepH, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(6), Right: unit.Dp(6), Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			h := gtx.Dp(unit.Dp(1))
			if h < 1 {
				h = 1
			}
			return kit.Fill(gtx, kit.Fade(theme.Divider, alpha), func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
			})
		})
	})
}

func (ui *UI) layoutTerminalSnippetEditor(th *material.Theme, gtx layout.Context) layout.Dimensions {
	st := ui.terminalSnippetEditor
	if ui == nil || st == nil {
		return layout.Dimensions{}
	}
	for i, scope := range []string{fm.TerminalSnippetScopeGlobal, fm.TerminalSnippetScopeDirectory, fm.TerminalSnippetScopeRepository} {
		if st.scopeClicks[i].Clicked(gtx) {
			_, _, available := (&terminalSnippetEditorState{scope: scope, context: st.context}).selectedContext()
			if available {
				st.scope = scope
				st.lastErr = ""
			}
		}
	}
	if st.cancelClick.Clicked(gtx) || st.closeClick.Clicked(gtx) {
		ui.closeTerminalSnippetEditor()
		return layout.Dimensions{}
	}
	if st.saveClick.Clicked(gtx) {
		ui.saveTerminalSnippetEditor()
		if ui.terminalSnippetEditor == nil {
			return layout.Dimensions{}
		}
	}
	for st.backdropClick.Clicked(gtx) {
	}
	return kit.Dialog{Width: 500}.Layout(gtx, &st.backdropClick, func(gtx layout.Context) layout.Dimensions {
		return ui.layoutTerminalSnippetEditorBody(th, gtx, st)
	})
}

func (ui *UI) layoutTerminalSnippetEditorBody(th *material.Theme, gtx layout.Context, st *terminalSnippetEditorState) layout.Dimensions {
	colors := kit.Colors()
	style := ui.dialogStyle(th)
	editor := func(id, hint string, edit *widget.Editor) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			ed := material.Editor(th, edit, hint)
			ed.Font.Typeface = ui.viewerTypeface()
			ed.TextSize = style.Sp(kit.BodySize)
			ed.Color = colors.Text
			ed.HintColor = colors.TextHint
			if st.wantFocus && edit == &st.nameEdit {
				st.wantFocus = false
				gtx.Execute(key.FocusCmd{Tag: edit})
			}
			return ui.layoutEditorWithContextMenu(gtx, id, edit, true, func(gtx layout.Context) layout.Dimensions {
				return kit.Field(gtx, gtx.Focused(edit), true, ed.Layout)
			})
		})
	}
	scope := 0
	switch st.scope {
	case fm.TerminalSnippetScopeDirectory:
		scope = 1
	case fm.TerminalSnippetScopeRepository:
		scope = 2
	}
	_, where, available := st.selectedContext()
	if where == "" {
		where = "Unavailable for the current terminal"
	}
	return style.Column(gtx, "Save Terminal Snippet", &st.closeClick,
		style.Actions(&st.actionsAnim,
			kit.Action{Key: "cancel", Label: "Cancel", Click: &st.cancelClick},
			kit.Action{Key: "save", Label: "Save", Click: &st.saveClick, Default: true, Disabled: !available || strings.TrimSpace(st.commandEdit.Text()) == ""},
		),
		layout.Rigid(style.Caption("Name").Layout),
		kit.Gap(kit.SpaceXS),
		editor("terminal-snippet-name", "Deploy staging", &st.nameEdit),
		kit.Gap(kit.SpaceM),
		layout.Rigid(style.Caption("Command").Layout),
		kit.Gap(kit.SpaceXS),
		editor("terminal-snippet-command", "go test ./...", &st.commandEdit),
		kit.Gap(kit.SpaceM),
		layout.Rigid(style.Caption("Scope").Layout),
		kit.Gap(kit.SpaceXS),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutIndexTabs(th, gtx, []string{"Global", "Directory", "Git repository"}, st.scopeClicks[:], scope, &st.scopeAnim, false, false, st.context.directory == "", st.context.repository == "")
		}),
		kit.Gap(kit.SpaceS),
		layout.Rigid(style.OneLine(where, kit.CaptionSize, colors.TextHint).Layout),
		kit.When(st.lastErr != "", kit.SpaceM, style.Error(st.lastErr).Layout),
	)
}
