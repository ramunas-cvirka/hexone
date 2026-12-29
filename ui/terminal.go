// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"errors"
	resources "hexone"
	"hexone/fm"
	"hexone/shells"
	"hexone/ui/kit"
	"hexone/ui/platform"
	"hexone/ui/term"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	uitheme "hexone/ui/theme"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/danielgatis/go-ansicode"
	headlessterm "github.com/danielgatis/go-headless-term"
	"golang.org/x/image/math/fixed"
)

const (
	terminalDefaultRows = 24
	terminalDefaultCols = 80
	terminalReadBufSize = 8192
	terminalScrollRange = 1 << 20
)

const (
	terminalPreferredRows = 24
	terminalMaxPaneNum    = 3
	terminalMaxPaneDen    = 4
)

const (
	terminalSelectAutoScrollTick   = 50 * time.Millisecond
	terminalSelectAutoScrollNearPx = 20
	terminalSelectAutoScrollMidPx  = 64
	terminalSelectAutoScrollAccel1 = 650 * time.Millisecond
	terminalSelectAutoScrollAccel2 = 1400 * time.Millisecond
	terminalDoubleClickDur         = 420 * time.Millisecond
	terminalDoubleClickDist        = 6
)

const (
	terminalWheelAccel         = 2.25
	terminalSmoothJumpMinLines = 6
	terminalDirProbeTimeout    = 3 * time.Second
	terminalPasteReadTimeout   = 2 * time.Second
)

var (
	readTerminalClipboardText = platform.ReadClipboardTextNow
	terminalProcessSSHTarget  = shells.DetectSSHTarget
	terminalWordSelectRE      = regexp.MustCompile(`[A-Za-z0-9_./\\~:@%+=-]+`)
)

type TerminalCell struct {
	Rune rune
	FG   color.NRGBA
	BG   color.NRGBA
	Bold bool
	Dim  bool
}

type TerminalState struct {
	Mu       sync.RWMutex
	revision uint64 // Invalidate cached drawing even when the cursor has not moved.

	Cursor struct{ X, Y int }

	Active        bool
	CursorVisible bool
	Rows          int
	Cols          int
	ScrollOffset  int
	Scrollback    int
	ViewStart     int
	Alternate     bool
	Err           string
}

type terminalProcess interface {
	io.ReadWriteCloser
	Resize(rows, cols int) error
	Wait() error
	Kill() error
	PID() int
}

type terminalSession struct {
	State  TerminalState
	render terminalRenderCache // owned by the UI goroutine

	term       *headlessterm.Terminal
	parserMu   sync.Mutex
	scrollback *terminalScrollback // term's scrollback; guarded by parserMu
	rowCells   []headlessterm.Cell // virtualRow's result; guarded by parserMu
	outputNorm term.Normalizer
	modeMu     sync.RWMutex
	modes      terminalModes

	procMu          sync.Mutex
	writeMu         sync.Mutex
	pty             terminalProcess
	running         bool
	startAttempted  bool
	closing         bool
	startDir        string
	pendingStartDir string
	rows            int
	cols            int

	viewMu              sync.Mutex
	scrollOffset        int
	wheel               kit.Wheel
	lastScrollbackLen   int
	glide               kit.Glide // of the first row in view
	scrollbarTrack      image.Rectangle
	scrollbarThumb      image.Rectangle
	scrollbarHover      bool
	scrollbarDragging   bool
	scrollbarDragID     pointer.ID
	scrollbarDragGrab   int
	resizeDragging      bool
	resizeDragID        pointer.ID
	resizeDragStartY    int
	resizeDragStartRows int
	resizeHover         bool
	paneHeight          int
	paneCellHeight      int
	selectionActive     bool
	selectionSelecting  bool
	selectionMoved      bool
	selectionStart      terminalPoint
	selectionEnd        terminalPoint
	selectionPointer    pointer.ID
	selectionLastPos    image.Point
	lastPrimaryPressed  bool
	lastPrimaryPressAt  time.Time
	lastPrimaryPressPos image.Point
	autoScrollDir       int
	autoScrollStep      int
	autoScrollAt        time.Time
	autoScrollStartedAt time.Time
	menuOpen            bool
	menuPos             image.Point
	menuRect            image.Rectangle
	menuItemRects       []terminalMenuItemRect
	menuOpenedAt        time.Time
	menuHoverID         string
	menuHoverAnim       kit.Anim
	pastePending        bool
	pastePendingAt      time.Time

	inputMu          sync.Mutex
	commandDraft     []rune
	commandCursor    int
	lastCommand      string
	commandReliable  bool
	lastSSHTarget    shells.SSHTarget
	hasLastSSHTarget bool
	keyRepeatActive  bool
	keyRepeatKey     key.Name
	keyRepeatStarted time.Time
	keyRepeatNext    time.Time
	keyRepeatPeriod  time.Duration
	find             terminalFindState

	invalidateMu sync.RWMutex
	invalidate   func()

	keyTag        uiEventTag
	pointerTag    uiEventTag
	resizeTag     uiEventTag
	menuTag       uiEventTag
	menuActionTag uiEventTag
	pasteTag      uiEventTag
	wantFocus     bool

	menuCopy      widget.Clickable
	menuPaste     widget.Clickable
	menuSelectAll widget.Clickable
	menuGoPane1   widget.Clickable
	menuGoPane2   widget.Clickable
	menuSetPane1  widget.Clickable
	menuSetPane2  widget.Clickable
}

func newTerminalSession(invalidate func(), preferredRows ...int) *terminalSession {
	rows := terminalDefaultRows
	if len(preferredRows) > 0 {
		rows = fm.NormalizeTerminalHeightRows(preferredRows[0])
	}
	st := &terminalSession{
		rows:            rows,
		scrollback:      newTerminalScrollback(terminalScrollbackLines),
		cols:            terminalDefaultCols,
		commandReliable: true,
		find: terminalFindState{
			previewIndex: -1,
			previewStart: 0,
			previewEnd:   2,
		},
		modes: terminalModes{
			eraseTemplate: headlessterm.NewCellTemplate(),
		},
	}
	st.term = headlessterm.New(
		headlessterm.WithSize(rows, terminalDefaultCols),
		headlessterm.WithScrollback(st.scrollback),
		headlessterm.WithSixel(false),
		headlessterm.WithKitty(false),
		headlessterm.WithMiddleware(st.terminalMiddleware()),
	)
	st.setInvalidate(invalidate)
	st.snapshot()
	return st
}

func (s *terminalSession) terminalMiddleware() *headlessterm.Middleware {
	return &headlessterm.Middleware{
		Input: func(r rune, next func(rune)) {
			if s.inputTerminalNarrowRune(r, next) {
				return
			}
			next(r)
		},
		SetMode: func(mode ansicode.TerminalMode, next func(ansicode.TerminalMode)) {
			s.setTerminalMode(mode, true)
			next(mode)
		},
		UnsetMode: func(mode ansicode.TerminalMode, next func(ansicode.TerminalMode)) {
			s.setTerminalMode(mode, false)
			next(mode)
		},
		SetTerminalCharAttribute: func(attr ansicode.TerminalCharAttribute, next func(ansicode.TerminalCharAttribute)) {
			next(attr)
			s.updateTerminalEraseTemplate(attr)
		},
		ClearLine: func(mode ansicode.LineClearMode, next func(ansicode.LineClearMode)) {
			row, col, rows, cols := s.terminalCursorSnapshot()
			next(mode)
			s.applyTerminalEraseLine(mode, row, col, rows, cols)
		},
		ClearScreen: func(mode ansicode.ClearMode, next func(ansicode.ClearMode)) {
			row, col, rows, cols := s.terminalCursorSnapshot()
			next(mode)
			s.applyTerminalEraseScreen(mode, row, col, rows, cols)
		},
		MoveUpCr: func(n int, next func(int)) {
			next(terminalCorrectLineMoveCount(n))
		},
		MoveDownCr: func(n int, next func(int)) {
			next(terminalCorrectLineMoveCount(n))
		},
		SetScrollingRegion: func(top, bottom int, next func(int, int)) {
			_, _, rows, _ := s.terminalCursorSnapshot()
			next(terminalCorrectScrollRegion(top, bottom, rows))
		},
		EraseChars: func(n int, next func(int)) {
			row, col, rows, cols := s.terminalCursorSnapshot()
			next(n)
			if n > 0 && row >= 0 && row < rows {
				s.applyTerminalEraseRange(row, col, col+n, cols)
			}
		},
		InsertBlank: func(n int, next func(int)) {
			row, col, rows, cols := s.terminalCursorSnapshot()
			next(n)
			if n > 0 && row >= 0 && row < rows {
				s.applyTerminalEraseRange(row, col, col+n, cols)
			}
		},
		DeleteChars: func(n int, next func(int)) {
			row, _, rows, cols := s.terminalCursorSnapshot()
			next(n)
			if n > 0 && row >= 0 && row < rows {
				s.applyTerminalEraseRange(row, cols-n, cols, cols)
			}
		},
		ResetState: func(next func()) {
			s.resetTerminalModes()
			next()
		},
	}
}

func (s *terminalSession) inputTerminalNarrowRune(r rune, next func(rune)) bool {
	if !terminalNarrowStatusRune(r) || s == nil || s.term == nil {
		return false
	}
	// Homebrew emits these as one-cell text symbols; write a one-cell glyph
	// with current attributes, then restore the original rune in that cell.
	beforeRow, beforeCol := s.term.CursorPos()
	next(' ')
	row, col := s.term.CursorPos()
	writeRow, writeCol := row, col-1
	if writeCol < 0 {
		writeRow, writeCol = beforeRow, beforeCol
		if cols := s.term.Cols(); cols > 0 && writeCol >= cols {
			writeCol = cols - 1
		}
	}
	cell := s.term.Cell(writeRow, writeCol)
	if cell == nil {
		return true
	}
	cell.Char = r
	cell.ClearFlag(headlessterm.CellFlagWideChar | headlessterm.CellFlagWideCharSpacer)
	cell.MarkDirty()
	if nextCell := s.term.Cell(writeRow, writeCol+1); nextCell != nil && nextCell.HasFlag(headlessterm.CellFlagWideCharSpacer) {
		blank := cell.Copy()
		blank.Char = ' '
		blank.ClearFlag(headlessterm.CellFlagWideChar | headlessterm.CellFlagWideCharSpacer)
		*nextCell = blank
		nextCell.MarkDirty()
	}
	return true
}

func terminalNarrowStatusRune(r rune) bool {
	switch r {
	case '✔', '✘':
		return true
	default:
		return false
	}
}

func terminalCorrectLineMoveCount(n int) int {
	// go-ansicode v1.0.14 dispatches CSI E/F as MoveDownCr/MoveUpCr(n-1).
	if n < 0 {
		n = 0
	}
	return n + 1
}

func terminalCorrectScrollRegion(top, bottom, rows int) (int, int) {
	// go-headless-term v1.0.9 treats the 1-based inclusive bottom as though it
	// were already exclusive. Pass one extra row so regions like CSI 2;23 r
	// include row 23, which fullscreen tools such as mc rely on when scrolling.
	if rows < 1 {
		rows = terminalDefaultRows
	}
	if top < 1 {
		top = 1
	}
	if bottom <= top {
		bottom = rows
	}
	if bottom > rows {
		bottom = rows
	}
	return top, bottom + 1
}

type terminalModes struct {
	cursorKeys      bool
	mouseClicks     bool
	mouseCellMotion bool
	mouseAllMotion  bool
	mouseUTF8       bool
	mouseSGR        bool
	alternateScroll bool
	bracketedPaste  bool
	mousePressed    bool
	mousePointer    pointer.ID
	mouseButton     int
	eraseTemplate   headlessterm.CellTemplate
}

func (s *terminalSession) setTerminalMode(mode ansicode.TerminalMode, enabled bool) {
	if s == nil {
		return
	}
	s.modeMu.Lock()
	switch mode {
	case ansicode.TerminalModeCursorKeys:
		s.modes.cursorKeys = enabled
	case ansicode.TerminalModeReportMouseClicks:
		s.modes.mouseClicks = enabled
	case ansicode.TerminalModeReportCellMouseMotion:
		s.modes.mouseCellMotion = enabled
	case ansicode.TerminalModeReportAllMouseMotion:
		s.modes.mouseAllMotion = enabled
	case ansicode.TerminalModeUTF8Mouse:
		s.modes.mouseUTF8 = enabled
	case ansicode.TerminalModeSGRMouse:
		s.modes.mouseSGR = enabled
	case ansicode.TerminalModeAlternateScroll:
		s.modes.alternateScroll = enabled
	case ansicode.TerminalModeBracketedPaste:
		s.modes.bracketedPaste = enabled
	}
	s.modeMu.Unlock()
}

func (s *terminalSession) cursorKeysApplication() bool {
	if s == nil {
		return false
	}
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	return s.modes.cursorKeys
}

func (s *terminalSession) terminalMouseModes() term.MouseModes {
	if s == nil {
		return term.MouseModes{}
	}
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	return term.MouseModes{
		Clicks:     s.modes.mouseClicks,
		CellMotion: s.modes.mouseCellMotion,
		AllMotion:  s.modes.mouseAllMotion,
		UTF8:       s.modes.mouseUTF8,
		SGR:        s.modes.mouseSGR,
	}
}

func (s *terminalSession) terminalMouseReporting() bool {
	modes := s.terminalMouseModes()
	return modes.On()
}

func (s *terminalSession) bracketedPasteMode() bool {
	if s == nil {
		return false
	}
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	return s.modes.bracketedPaste
}

func (s *terminalSession) beginTerminalMousePress(id pointer.ID, button int) {
	if s == nil {
		return
	}
	s.modeMu.Lock()
	s.modes.mousePressed = true
	s.modes.mousePointer = id
	s.modes.mouseButton = button
	s.modeMu.Unlock()
}

func (s *terminalSession) terminalMousePressButton(id pointer.ID) (button int, ok bool) {
	if s == nil {
		return 0, false
	}
	s.modeMu.RLock()
	defer s.modeMu.RUnlock()
	if !s.modes.mousePressed || s.modes.mousePointer != id {
		return 0, false
	}
	return s.modes.mouseButton, true
}

func (s *terminalSession) endTerminalMousePress(id pointer.ID) (button int, ok bool) {
	if s == nil {
		return 0, false
	}
	s.modeMu.Lock()
	defer s.modeMu.Unlock()
	if !s.modes.mousePressed || s.modes.mousePointer != id {
		return 0, false
	}
	button = s.modes.mouseButton
	s.modes.mousePressed = false
	s.modes.mousePointer = 0
	s.modes.mouseButton = 0
	return button, true
}

func (s *terminalSession) resetTerminalModes() {
	if s == nil {
		return
	}
	s.modeMu.Lock()
	s.modes = terminalModes{eraseTemplate: headlessterm.NewCellTemplate()}
	s.modeMu.Unlock()
}

func (s *terminalSession) updateTerminalEraseTemplate(attr ansicode.TerminalCharAttribute) {
	if s == nil {
		return
	}
	s.modeMu.Lock()
	defer s.modeMu.Unlock()
	switch attr.Attr {
	case ansicode.CharAttributeReset:
		s.modes.eraseTemplate = headlessterm.NewCellTemplate()
	case ansicode.CharAttributeBold:
		s.modes.eraseTemplate.SetFlag(headlessterm.CellFlagBold)
	case ansicode.CharAttributeDim:
		s.modes.eraseTemplate.SetFlag(headlessterm.CellFlagDim)
	case ansicode.CharAttributeItalic:
		s.modes.eraseTemplate.SetFlag(headlessterm.CellFlagItalic)
	case ansicode.CharAttributeUnderline:
		s.modes.eraseTemplate.SetFlag(headlessterm.CellFlagUnderline)
		s.modes.eraseTemplate.ClearFlag(headlessterm.CellFlagDoubleUnderline | headlessterm.CellFlagCurlyUnderline | headlessterm.CellFlagDottedUnderline | headlessterm.CellFlagDashedUnderline)
	case ansicode.CharAttributeDoubleUnderline:
		s.modes.eraseTemplate.SetFlag(headlessterm.CellFlagDoubleUnderline)
		s.modes.eraseTemplate.ClearFlag(headlessterm.CellFlagUnderline | headlessterm.CellFlagCurlyUnderline | headlessterm.CellFlagDottedUnderline | headlessterm.CellFlagDashedUnderline)
	case ansicode.CharAttributeCurlyUnderline:
		s.modes.eraseTemplate.SetFlag(headlessterm.CellFlagCurlyUnderline)
		s.modes.eraseTemplate.ClearFlag(headlessterm.CellFlagUnderline | headlessterm.CellFlagDoubleUnderline | headlessterm.CellFlagDottedUnderline | headlessterm.CellFlagDashedUnderline)
	case ansicode.CharAttributeDottedUnderline:
		s.modes.eraseTemplate.SetFlag(headlessterm.CellFlagDottedUnderline)
		s.modes.eraseTemplate.ClearFlag(headlessterm.CellFlagUnderline | headlessterm.CellFlagDoubleUnderline | headlessterm.CellFlagCurlyUnderline | headlessterm.CellFlagDashedUnderline)
	case ansicode.CharAttributeDashedUnderline:
		s.modes.eraseTemplate.SetFlag(headlessterm.CellFlagDashedUnderline)
		s.modes.eraseTemplate.ClearFlag(headlessterm.CellFlagUnderline | headlessterm.CellFlagDoubleUnderline | headlessterm.CellFlagCurlyUnderline | headlessterm.CellFlagDottedUnderline)
	case ansicode.CharAttributeBlinkSlow:
		s.modes.eraseTemplate.SetFlag(headlessterm.CellFlagBlinkSlow)
	case ansicode.CharAttributeBlinkFast:
		s.modes.eraseTemplate.SetFlag(headlessterm.CellFlagBlinkFast)
	case ansicode.CharAttributeReverse:
		s.modes.eraseTemplate.SetFlag(headlessterm.CellFlagReverse)
	case ansicode.CharAttributeHidden:
		s.modes.eraseTemplate.SetFlag(headlessterm.CellFlagHidden)
	case ansicode.CharAttributeStrike:
		s.modes.eraseTemplate.SetFlag(headlessterm.CellFlagStrike)
	case ansicode.CharAttributeCancelBold:
		s.modes.eraseTemplate.ClearFlag(headlessterm.CellFlagBold)
	case ansicode.CharAttributeCancelBoldDim:
		s.modes.eraseTemplate.ClearFlag(headlessterm.CellFlagBold | headlessterm.CellFlagDim)
	case ansicode.CharAttributeCancelItalic:
		s.modes.eraseTemplate.ClearFlag(headlessterm.CellFlagItalic)
	case ansicode.CharAttributeCancelUnderline:
		s.modes.eraseTemplate.ClearFlag(headlessterm.CellFlagUnderline | headlessterm.CellFlagDoubleUnderline | headlessterm.CellFlagCurlyUnderline | headlessterm.CellFlagDottedUnderline | headlessterm.CellFlagDashedUnderline)
	case ansicode.CharAttributeCancelBlink:
		s.modes.eraseTemplate.ClearFlag(headlessterm.CellFlagBlinkSlow | headlessterm.CellFlagBlinkFast)
	case ansicode.CharAttributeCancelReverse:
		s.modes.eraseTemplate.ClearFlag(headlessterm.CellFlagReverse)
	case ansicode.CharAttributeCancelHidden:
		s.modes.eraseTemplate.ClearFlag(headlessterm.CellFlagHidden)
	case ansicode.CharAttributeCancelStrike:
		s.modes.eraseTemplate.ClearFlag(headlessterm.CellFlagStrike)
	case ansicode.CharAttributeForeground:
		s.modes.eraseTemplate.Fg = terminalANSICodeColor(attr, true)
	case ansicode.CharAttributeBackground:
		s.modes.eraseTemplate.Bg = terminalANSICodeColor(attr, false)
	}
}

func terminalANSICodeColor(attr ansicode.TerminalCharAttribute, fg bool) color.Color {
	if attr.RGBColor != nil {
		return color.RGBA{R: attr.RGBColor.R, G: attr.RGBColor.G, B: attr.RGBColor.B, A: 255}
	}
	if attr.IndexedColor != nil {
		return &headlessterm.IndexedColor{Index: int(attr.IndexedColor.Index)}
	}
	if attr.NamedColor != nil {
		return &headlessterm.NamedColor{Name: int(*attr.NamedColor)}
	}
	if fg {
		return &headlessterm.NamedColor{Name: headlessterm.NamedColorForeground}
	}
	return &headlessterm.NamedColor{Name: headlessterm.NamedColorBackground}
}

func (s *terminalSession) terminalEraseCell() headlessterm.Cell {
	if s == nil {
		return headlessterm.NewCell()
	}
	s.modeMu.RLock()
	cell := s.modes.eraseTemplate.Cell.Copy()
	s.modeMu.RUnlock()
	cell.Char = ' '
	cell.ClearFlag(headlessterm.CellFlagWideChar | headlessterm.CellFlagWideCharSpacer | headlessterm.CellFlagDirty)
	cell.Hyperlink = nil
	cell.Image = nil
	return cell
}

func (s *terminalSession) terminalCursorSnapshot() (row, col, rows, cols int) {
	if s == nil || s.term == nil {
		return 0, 0, 0, 0
	}
	row, col = s.term.CursorPos()
	return row, col, s.term.Rows(), s.term.Cols()
}

func (s *terminalSession) applyTerminalEraseLine(mode ansicode.LineClearMode, row, col, rows, cols int) {
	if row < 0 || row >= rows || cols <= 0 {
		return
	}
	switch mode {
	case ansicode.LineClearModeRight:
		s.applyTerminalEraseRange(row, col, cols, cols)
	case ansicode.LineClearModeLeft:
		s.applyTerminalEraseRange(row, 0, col+1, cols)
	case ansicode.LineClearModeAll:
		s.applyTerminalEraseRange(row, 0, cols, cols)
	}
}

func (s *terminalSession) applyTerminalEraseScreen(mode ansicode.ClearMode, row, col, rows, cols int) {
	if rows <= 0 || cols <= 0 {
		return
	}
	switch mode {
	case ansicode.ClearModeBelow:
		if row >= 0 && row < rows {
			s.applyTerminalEraseRange(row, col, cols, cols)
		}
		for y := row + 1; y < rows; y++ {
			s.applyTerminalEraseRange(y, 0, cols, cols)
		}
	case ansicode.ClearModeAbove:
		for y := 0; y < row && y < rows; y++ {
			s.applyTerminalEraseRange(y, 0, cols, cols)
		}
		if row >= 0 && row < rows {
			s.applyTerminalEraseRange(row, 0, col+1, cols)
		}
	case ansicode.ClearModeAll, ansicode.ClearModeSaved:
		for y := 0; y < rows; y++ {
			s.applyTerminalEraseRange(y, 0, cols, cols)
		}
	}
}

func (s *terminalSession) applyTerminalEraseRange(row, fromCol, toCol, cols int) {
	if s == nil || s.term == nil || row < 0 || cols <= 0 {
		return
	}
	if fromCol < 0 {
		fromCol = 0
	}
	if toCol > cols {
		toCol = cols
	}
	if fromCol >= toCol {
		return
	}
	template := s.terminalEraseCell()
	for col := fromCol; col < toCol; col++ {
		cell := s.term.Cell(row, col)
		if cell == nil {
			continue
		}
		*cell = template.Copy()
		cell.MarkDirty()
	}
}

func (ui *UI) SetInvalidateFunc(fn func()) {
	if ui == nil {
		return
	}
	ui.invalidate = fn
	if ui.terminal != nil {
		ui.terminal.setInvalidate(fn)
	}
}

func (ui *UI) Close() {
	if ui == nil {
		return
	}
	ui.dirWaker.stop()
	ui.viewerWaker.stop()
	ui.closeAllTerminalTabs()
}

func (ui *UI) ensureTerminalSession() *terminalSession {
	if ui == nil {
		return nil
	}
	ui.ensureTerminalTabs()
	return ui.terminal
}

func (ui *UI) toggleTerminal() bool {
	st := ui.ensureTerminalSession()
	if st == nil {
		return false
	}
	active := !st.active()
	st.setActive(active)
	if active {
		ui.closeFunctionBarPopups()
		ui.resetKeys()
		st.focusKeyboard()
	} else {
		ui.closeTerminalSnippetMenu()
		st.closeFind()
		st.wantFocus = false
	}
	return true
}

func (ui *UI) terminalMaximized() bool {
	return ui != nil &&
		ui.fmCfg != nil &&
		ui.fmCfg.Terminal.Maximized &&
		ui.terminal != nil &&
		ui.terminal.active()
}

func (ui *UI) toggleTerminalMaximized() bool {
	st := ui.ensureTerminalSession()
	if st == nil || ui.fmCfg == nil {
		return false
	}
	next := !ui.fmCfg.Terminal.Maximized
	ui.fmCfg.Terminal.Maximized = next
	ui.functionBarTerminalShown = false
	st.setActive(true)
	st.focusKeyboard()
	ui.closeFunctionBarPopups()
	ui.resetKeys()
	if err := ui.saveFMConfigWithOptions("terminal-layout", false); err != nil {
		st.setError("save terminal layout failed: " + err.Error())
	}
	if ui.invalidate != nil {
		ui.invalidate()
	}
	return true
}

func (ui *UI) handleTerminalFocusToggleKey(gtx layout.Context) bool {
	if ui == nil || ui.terminal == nil || !ui.terminal.active() {
		return false
	}
	terminalFocused := gtx.Focused(&ui.terminal.keyTag)
	if ui.helpModal != nil || ui.settingsModal != nil || ui.sshModal != nil || ui.hasBlockingFileDialog() {
		return false
	}
	if !terminalFocused && (ui.Tabs.Value != "tab0" || ui.fileViewer != nil || ui.pathEditActive()) {
		return false
	}
	anyMods := ^key.Modifiers(0)
	handled := false
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameTab, Required: key.ModShift, Optional: anyMods})
		if !ok {
			return handled
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		handled = true
		if ke.Modifiers != key.ModShift {
			continue
		}
		if ui.toggleTerminalKeyboardFocus(gtx, terminalFocused) {
			terminalFocused = !terminalFocused
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func (ui *UI) toggleTerminalKeyboardFocus(gtx layout.Context, terminalFocused bool) bool {
	if ui == nil || ui.terminal == nil || !ui.terminal.active() {
		return false
	}
	ui.closeFunctionBarPopups()
	ui.resetKeys()
	if terminalFocused {
		if ui.Tabs.Value != "tab0" {
			ui.setActiveTab("tab0", gtx.Now)
		}
		ui.releaseTerminalKeyboardFocus(gtx)
		return true
	}
	ui.terminal.focusKeyboard()
	gtx.Execute(key.FocusCmd{Tag: &ui.terminal.keyTag})
	gtx.Execute(key.SoftKeyboardCmd{Show: true})
	return true
}

func (ui *UI) terminalFocused(gtx layout.Context) bool {
	return ui != nil && ui.terminal != nil && ui.terminal.active() && ui.terminal.keyboardFocused(gtx)
}

func (ui *UI) terminalVisuallyFocused(gtx layout.Context) bool {
	if ui == nil || ui.terminal == nil || !ui.terminal.active() {
		return false
	}
	return ui.terminal.wantFocus || ui.terminal.keyboardFocused(gtx)
}

func (s *terminalSession) keyboardFocused(gtx layout.Context) bool {
	if s == nil {
		return false
	}
	return gtx.Focused(&s.keyTag) || (s.find.open && gtx.Focused(&s.find.editor))
}

func (ui *UI) releaseTerminalKeyboardFocus(gtx layout.Context) bool {
	if ui == nil || ui.terminal == nil {
		return false
	}
	ui.terminal.wantFocus = false
	gtx.Execute(key.FocusCmd{})
	gtx.Execute(key.SoftKeyboardCmd{Show: false})
	return true
}

func (ui *UI) handleTerminalOutsidePointerFocus(gtx layout.Context) bool {
	if ui == nil {
		return false
	}
	terminalActive := ui.terminal != nil && ui.terminal.active()
	terminalFocused := terminalActive && gtx.Focused(&ui.terminal.keyTag)
	changed := false
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &ui.terminalFocusPointerTag,
			Kinds:  pointer.Press,
		})
		if !ok {
			return changed
		}
		pe, ok := ev.(pointer.Event)
		if !ok || !terminalOutsideFocusPointerEvent(pe) {
			continue
		}
		if !terminalActive {
			continue
		}
		if !terminalFocused {
			continue
		}
		pos := pe.Position.Round()
		if ui.terminalPointerOnTerminalSurface(gtx, pos) {
			continue
		}
		if ui.releaseTerminalKeyboardFocus(gtx) {
			terminalFocused = false
			changed = true
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func terminalOutsideFocusPointerEvent(pe pointer.Event) bool {
	return pe.Kind == pointer.Press && terminalPointerPressButton(pe.Buttons)
}

func terminalSurfaceFocusPointerEvent(pe pointer.Event) bool {
	switch pe.Kind {
	case pointer.Press:
		return terminalPointerPressButton(pe.Buttons)
	case pointer.Scroll:
		return pe.Scroll.X != 0 || pe.Scroll.Y != 0
	default:
		return false
	}
}

func terminalPointerPressButton(buttons pointer.Buttons) bool {
	return buttons.Contain(pointer.ButtonPrimary) ||
		buttons.Contain(pointer.ButtonSecondary) ||
		buttons.Contain(pointer.ButtonTertiary)
}

func (ui *UI) terminalPointerOnTerminalSurface(gtx layout.Context, pos image.Point) bool {
	if ui == nil || ui.terminal == nil || !ui.terminal.active() {
		return false
	}
	if ui.terminal.contextMenuConsumesPointer(pos) {
		return true
	}
	height, _, ok := ui.terminal.paneMetrics()
	if !ok {
		height = ui.terminalPaneHeightWithTabs(gtx, 16, terminalConfiguredRows(ui.fmCfg))
	}
	if height <= 0 {
		return false
	}
	bounds := gtx.Constraints.Max
	if bounds.X <= 0 || bounds.Y <= 0 {
		return false
	}
	if height > bounds.Y {
		height = bounds.Y
	}
	return viewerPointInRect(pos, image.Rect(0, bounds.Y-height, bounds.X, bounds.Y))
}

func (ui *UI) registerTerminalOutsidePointerFocus(gtx layout.Context) {
	if ui == nil || ui.terminal == nil || !ui.terminal.active() {
		return
	}
	defer clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops).Pop()
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &ui.terminalFocusPointerTag)
	pass.Pop()
}

func (ui *UI) handleTerminalToggleKey(gtx layout.Context) bool {
	if ui == nil {
		return false
	}
	handled := false
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameF12})
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		handled = true
		if ke.Modifiers == 0 && ui.toggleTerminal() {
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	return handled
}

func (ui *UI) handleTerminalFunctionBarToggleKey(gtx layout.Context) bool {
	if ui == nil || !ui.terminalMaximized() {
		return false
	}
	handled := false
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameF11})
		if !ok {
			return handled
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		handled = true
		if ke.Modifiers == 0 && ui.toggleFunctionBarVisibility(gtx.Now) {
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func (s *terminalSession) setInvalidate(fn func()) {
	if s == nil {
		return
	}
	s.invalidateMu.Lock()
	s.invalidate = fn
	s.invalidateMu.Unlock()
}

func (s *terminalSession) invalidateNow() {
	if s == nil {
		return
	}
	s.invalidateMu.RLock()
	invalidate := s.invalidate
	s.invalidateMu.RUnlock()
	if invalidate != nil {
		invalidate()
	}
}

func (s *terminalSession) active() bool {
	if s == nil {
		return false
	}
	s.State.Mu.RLock()
	defer s.State.Mu.RUnlock()
	return s.State.Active
}

func (s *terminalSession) setActive(active bool) {
	if s == nil {
		return
	}
	if !active {
		s.render = terminalRenderCache{}
		s.stopKeyRepeat("")
	}
	s.procMu.Lock()
	if active && !s.running {
		s.startAttempted = false
	}
	s.procMu.Unlock()

	s.State.Mu.Lock()
	s.State.Active = active
	if active {
		s.State.Err = ""
	}
	s.State.Mu.Unlock()
}

func (s *terminalSession) focusKeyboard() {
	if s != nil {
		s.wantFocus = true
	}
}

func (s *terminalSession) Close() {
	if s == nil {
		return
	}
	s.render = terminalRenderCache{}
	s.stopKeyRepeat("")
	s.procMu.Lock()
	s.closing = true
	proc := s.pty
	s.pty = nil
	s.running = false
	s.procMu.Unlock()

	if proc != nil {
		_ = proc.Kill()
		_ = proc.Close()
	}
}

func (s *terminalSession) start(cwd, shell string) {
	if s == nil {
		return
	}
	s.procMu.Lock()
	if s.running || s.startAttempted || s.closing {
		s.procMu.Unlock()
		return
	}
	s.startAttempted = true
	if pending := strings.TrimSpace(s.pendingStartDir); pending != "" {
		cwd = pending
		s.pendingStartDir = ""
	}
	rows, cols := s.rows, s.cols
	s.procMu.Unlock()

	if rows <= 0 {
		rows = terminalDefaultRows
	}
	if cols <= 0 {
		cols = terminalDefaultCols
	}

	name, args := shells.Command(shell, cwd)
	proc, err := startTerminalProcess(name, args, cwd, shells.Environ(os.Environ(), rows, cols), rows, cols)
	if err != nil {
		s.setError(terminalStartError(err))
		return
	}

	s.parserMu.Lock()
	s.term.SetPTYWriter(proc)
	s.parserMu.Unlock()

	s.procMu.Lock()
	if s.closing {
		s.procMu.Unlock()
		_ = proc.Close()
		_ = proc.Kill()
		return
	}
	s.pty = proc
	s.running = true
	s.startDir = cwd
	s.procMu.Unlock()

	s.setError("")
	go s.readLoop(proc)
}

func (s *terminalSession) readLoop(proc terminalProcess) {
	buf := make([]byte, terminalReadBufSize)
	for {
		n, err := proc.Read(buf)
		if n > 0 {
			s.writeOutput(buf[:n])
			s.invalidateNow()
		}
		if err != nil {
			if !errors.Is(err, os.ErrClosed) && !errors.Is(err, io.EOF) {
				s.setError(err.Error())
			}
			break
		}
	}
	if proc != nil {
		_ = proc.Wait()
	}

	s.procMu.Lock()
	closing := s.closing
	if s.pty == proc {
		s.pty = nil
		s.running = false
	}
	s.procMu.Unlock()
	if !closing {
		_ = proc.Close()
	}

	if !closing {
		s.setError("terminal exited; close and reopen the drawer to start a new shell")
	}
	s.invalidateNow()
}

func (s *terminalSession) writeOutput(data []byte) {
	if s == nil || s.term == nil || len(data) == 0 {
		return
	}
	s.parserMu.Lock()
	normalized := s.outputNorm.Normalize(data)
	_, _ = s.term.Write(normalized)
	s.parserMu.Unlock()
	s.snapshot()
}

func (s *terminalSession) resize(rows, cols int) {
	if s == nil || rows <= 0 || cols <= 0 {
		return
	}
	s.procMu.Lock()
	if s.rows == rows && s.cols == cols {
		s.procMu.Unlock()
		return
	}
	s.rows = rows
	s.cols = cols
	proc := s.pty
	running := s.running
	s.procMu.Unlock()

	s.parserMu.Lock()
	s.term.Resize(rows, cols)
	s.parserMu.Unlock()

	if proc != nil && running {
		_ = proc.Resize(rows, cols)
	}
	s.snapshot()
}

func (s *terminalSession) write(data []byte) {
	if s == nil || len(data) == 0 {
		return
	}
	if s.scrollToBottom() {
		s.snapshot()
	}
	s.procMu.Lock()
	proc := s.pty
	running := s.running
	s.procMu.Unlock()
	if proc == nil || !running {
		return
	}
	s.trackCommandInput(data)
	s.writeMu.Lock()
	_, err := proc.Write(data)
	s.writeMu.Unlock()
	if err != nil {
		s.setError(err.Error())
	}
}

func (s *terminalSession) writeUntracked(data []byte) bool {
	if s == nil || len(data) == 0 {
		return false
	}
	if s.scrollToBottom() {
		s.snapshot()
	}
	s.procMu.Lock()
	proc := s.pty
	running := s.running
	s.procMu.Unlock()
	if proc == nil || !running {
		return false
	}
	s.writeMu.Lock()
	_, err := proc.Write(data)
	s.writeMu.Unlock()
	if err != nil {
		s.setError(err.Error())
		return false
	}
	return true
}

func (s *terminalSession) writeString(text string) {
	if text != "" {
		s.write([]byte(text))
	}
}

func (s *terminalSession) scrollToBottom() bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	changed := s.scrollOffset != 0 || s.wheel != (kit.Wheel{})
	s.scrollOffset = 0
	s.wheel = kit.Wheel{}
	s.viewMu.Unlock()
	return changed
}

func (s *terminalSession) scrollByDelta(delta float32) bool {
	if s == nil || delta == 0 {
		return false
	}
	delta *= terminalWheelAccel
	if delta > 3 {
		delta = 3
	} else if delta < -3 {
		delta = -3
	}
	s.viewMu.Lock()
	steps := s.wheel.Steps(delta)
	s.viewMu.Unlock()
	if steps == 0 {
		return false
	}
	return s.scrollByLines(-steps)
}

func (s *terminalSession) scrollByLines(lines int) bool {
	if s == nil || lines == 0 {
		return false
	}
	s.viewMu.Lock()
	prev := s.scrollOffset
	s.scrollOffset += lines
	if s.scrollOffset < 0 {
		s.scrollOffset = 0
	}
	if s.scrollOffset > s.lastScrollbackLen {
		s.scrollOffset = s.lastScrollbackLen
	}
	changed := s.scrollOffset != prev
	s.viewMu.Unlock()
	if changed {
		s.snapshot()
	}
	return changed
}

func (s *terminalSession) setScrollOffset(offset int) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	prev := s.scrollOffset
	if offset < 0 {
		offset = 0
	}
	if offset > s.lastScrollbackLen {
		offset = s.lastScrollbackLen
	}
	s.scrollOffset = offset
	s.wheel = kit.Wheel{}
	changed := s.scrollOffset != prev
	s.viewMu.Unlock()
	if changed {
		s.snapshot()
	}
	return changed
}

func (s *terminalSession) prepareVisualScroll(now time.Time, smooth bool) bool {
	if s == nil {
		return false
	}
	s.State.Mu.RLock()
	target := float64(s.State.ViewStart)
	rows := s.State.Rows
	scrollback := s.State.Scrollback
	alternate := s.State.Alternate
	s.State.Mu.RUnlock()

	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	selectionAutoScroll := s.selectionSelecting && s.autoScrollDir != 0 && s.autoScrollStep > 0
	smooth = smooth && rows > 0 && !alternate && !s.scrollbarDragging && !selectionAutoScroll
	moving := s.glide.Follow(target, now, glideReach(smooth, terminalSmoothJumpMinLines, rows))
	if moving {
		s.glide.Limit(float64(scrollback))
	}
	return moving
}

func (s *terminalSession) displayRows(cellH int) (top, offsetY, count int) {
	if s == nil {
		return 0, 0, 0
	}
	s.State.Mu.RLock()
	rows := s.State.Rows
	scrollback := s.State.Scrollback
	target := s.State.ViewStart
	s.State.Mu.RUnlock()
	if rows <= 0 {
		return target, 0, 0
	}
	s.viewMu.Lock()
	shown := s.glide.Shown(float64(target), float64(scrollback))
	s.viewMu.Unlock()
	first, offsetY, count := kit.Rows(shown, cellH, rows, int64(scrollback+rows))
	return int(first), offsetY, count
}

func (s *terminalSession) clearBuffer() bool {
	if s == nil || s.term == nil {
		return false
	}
	s.parserMu.Lock()
	cursorRow, cursorCol := s.term.CursorPos()
	cols := s.term.Cols()
	currentLine := make([]headlessterm.Cell, 0, cols)
	if cursorRow >= 0 && cursorRow < s.term.Rows() {
		for col := 0; col < cols; col++ {
			if cell := s.term.Cell(cursorRow, col); cell != nil {
				currentLine = append(currentLine, cell.Copy())
			} else {
				currentLine = append(currentLine, headlessterm.NewCell())
			}
		}
	}
	_, _ = s.term.Write([]byte("\x1b[H\x1b[2J"))
	s.term.ClearScrollback()
	s.term.ClearSelection()
	s.term.ClearPromptMarks()
	for col, cell := range currentLine {
		if dst := s.term.Cell(0, col); dst != nil {
			*dst = cell.Copy()
			dst.MarkDirty()
		}
	}
	if cursorCol < 0 {
		cursorCol = 0
	}
	if cols > 0 && cursorCol >= cols {
		cursorCol = cols - 1
	}
	_, _ = s.term.Write([]byte("\x1b[1;" + strconv.Itoa(cursorCol+1) + "H"))
	s.term.SetWrapped(0, false)
	s.parserMu.Unlock()

	s.clearSelection()
	s.viewMu.Lock()
	s.scrollOffset = 0
	s.wheel = kit.Wheel{}
	s.lastScrollbackLen = 0
	s.glide = kit.Glide{}
	s.viewMu.Unlock()
	s.snapshot()
	s.invalidateNow()
	return true
}

func (ui *UI) copyTerminalText(gtx layout.Context, fallbackAll bool) bool {
	if ui == nil || ui.terminal == nil {
		return false
	}
	return ui.terminal.copyText(gtx, fallbackAll)
}

func (ui *UI) pasteTerminalText(gtx layout.Context) bool {
	if ui == nil || ui.terminal == nil {
		return false
	}
	return ui.terminal.pasteText(gtx)
}

func (s *terminalSession) copyText(gtx layout.Context, fallbackAll bool) bool {
	if s == nil {
		return false
	}
	text := s.selectedText(fallbackAll)
	text = strings.TrimRightFunc(text, unicode.IsSpace)
	if text == "" {
		return false
	}
	gtx.Execute(clipboard.WriteCmd{
		Type: "application/text",
		Data: io.NopCloser(strings.NewReader(text)),
	})
	return true
}

func (s *terminalSession) pasteText(gtx layout.Context) bool {
	if s == nil {
		return false
	}
	gtx.Execute(key.FocusCmd{Tag: &s.keyTag})
	if text, err := readTerminalClipboardText(); err == nil {
		return s.writePastedText(text)
	}
	s.beginPasteRead(gtx.Now)
	gtx.Execute(clipboard.ReadCmd{Tag: &s.pasteTag})
	return true
}

func (s *terminalSession) pastePrimarySelectionOrClipboard(gtx layout.Context) bool {
	if s == nil {
		return false
	}
	if s.hasActiveSelection() {
		data := term.PasteBytes(s.selectedText(false), s.bracketedPasteMode())
		if len(data) > 0 {
			gtx.Execute(key.FocusCmd{Tag: &s.keyTag})
			// The terminal selection acts as a primary-selection buffer. Keep it
			// independent of the system clipboard and visible after it is pasted.
			s.write(data)
			return true
		}
	}
	return s.pasteText(gtx)
}

func (s *terminalSession) handleClipboardEvents(gtx layout.Context) bool {
	if s == nil || !s.pasteReadPending(gtx.Now) {
		return false
	}
	handled := false
	for {
		ev, ok := gtx.Event(transfer.TargetFilter{
			Target: &s.pasteTag,
			Type:   "application/text",
		})
		if !ok {
			break
		}
		s.setPastePending(false)
		de, ok := ev.(transfer.DataEvent)
		if !ok {
			continue
		}
		data := de.Open()
		if data == nil {
			continue
		}
		content, err := io.ReadAll(data)
		_ = data.Close()
		if err != nil {
			continue
		}
		if s.writePastedText(string(content)) {
			handled = true
		}
	}
	return handled
}

func (ui *UI) handleTerminalClipboardEvents(gtx layout.Context) {
	if ui == nil || ui.terminal == nil {
		return
	}
	if ui.terminal.handleClipboardEvents(gtx) {
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (ui *UI) registerTerminalClipboardTarget(gtx layout.Context) {
	if ui == nil || ui.terminal == nil {
		return
	}
	pending, deadline := ui.terminal.pasteReadState(gtx.Now)
	if !pending {
		return
	}
	registerPointerTransparentEventTarget(gtx, &ui.terminal.pasteTag)
	if !deadline.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: deadline})
	}
}

func (s *terminalSession) beginPasteRead(now time.Time) {
	if s == nil {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}
	s.viewMu.Lock()
	s.pastePending = true
	s.pastePendingAt = now
	s.viewMu.Unlock()
}

func (s *terminalSession) setPastePending(pending bool) {
	if s == nil {
		return
	}
	s.viewMu.Lock()
	s.pastePending = pending
	if !pending {
		s.pastePendingAt = time.Time{}
	}
	s.viewMu.Unlock()
}

func (s *terminalSession) pasteReadPending(now time.Time) bool {
	pending, _ := s.pasteReadState(now)
	return pending
}

func (s *terminalSession) pasteReadState(now time.Time) (bool, time.Time) {
	if s == nil {
		return false, time.Time{}
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	deadline := time.Time{}
	if !s.pastePendingAt.IsZero() {
		deadline = s.pastePendingAt.Add(terminalPasteReadTimeout)
	}
	if s.pastePending && !deadline.IsZero() && !now.IsZero() && !now.Before(deadline) {
		s.pastePending = false
		s.pastePendingAt = time.Time{}
		deadline = time.Time{}
	}
	return s.pastePending, deadline
}

func (s *terminalSession) writePastedText(text string) bool {
	data := term.PasteBytes(text, s.bracketedPasteMode())
	if len(data) == 0 {
		return false
	}
	s.clearSelection()
	s.write(data)
	return true
}

func (s *terminalSession) setError(msg string) {
	if s == nil {
		return
	}
	s.State.Mu.Lock()
	s.State.Err = msg
	s.State.Mu.Unlock()
	s.invalidateNow()
}

func (s *terminalSession) snapshot() {
	if s == nil || s.term == nil {
		return
	}
	s.parserMu.Lock()
	rows, cols := s.term.Rows(), s.term.Cols()
	scrollbackLen := s.term.ScrollbackLen()
	alternate := s.term.IsAlternateScreen()

	s.viewMu.Lock()
	if alternate {
		s.scrollOffset = 0
	} else if scrollbackLen < s.lastScrollbackLen {
		if s.scrollOffset > scrollbackLen {
			s.scrollOffset = scrollbackLen
		}
	} else if s.scrollOffset > 0 && scrollbackLen > s.lastScrollbackLen {
		s.scrollOffset += scrollbackLen - s.lastScrollbackLen
		if s.scrollOffset > scrollbackLen {
			s.scrollOffset = scrollbackLen
		}
	}
	if s.scrollOffset > scrollbackLen {
		s.scrollOffset = scrollbackLen
	}
	if s.scrollOffset < 0 {
		s.scrollOffset = 0
	}
	s.lastScrollbackLen = scrollbackLen
	scrollOffset := s.scrollOffset
	s.viewMu.Unlock()

	viewStart := scrollbackLen - scrollOffset
	if alternate {
		viewStart = 0
	}
	if viewStart < 0 {
		viewStart = 0
	}
	cursorRow, cursorCol := s.term.CursorPos()
	cursorVisible := s.term.CursorVisible()
	s.parserMu.Unlock()

	s.State.Mu.Lock()
	s.State.revision++
	s.State.Rows = rows
	s.State.Cols = cols
	s.State.Cursor.X = cursorCol
	s.State.Cursor.Y = cursorRow + scrollOffset
	s.State.CursorVisible = cursorVisible && scrollOffset == 0
	s.State.ScrollOffset = scrollOffset
	s.State.Scrollback = scrollbackLen
	s.State.ViewStart = viewStart
	s.State.Alternate = alternate
	s.State.Mu.Unlock()
}

func terminalCellFromHeadless(cell headlessterm.Cell) TerminalCell {
	fg := terminalColor(cell.Fg, true)
	bg := terminalColor(cell.Bg, false)
	if cell.HasFlag(headlessterm.CellFlagReverse) {
		fg, bg = bg, fg
	}
	dim := cell.HasFlag(headlessterm.CellFlagDim)
	if dim {
		fg = kit.Mix(fg, bg, 0.35)
	}
	if cell.HasFlag(headlessterm.CellFlagHidden) {
		fg = bg
	}
	r := cell.Char
	if r == 0 {
		r = ' '
	}
	if cell.HasFlag(headlessterm.CellFlagWideCharSpacer) {
		r = 0
	}
	return TerminalCell{
		Rune: r,
		FG:   fg,
		BG:   bg,
		Bold: cell.HasFlag(headlessterm.CellFlagBold),
		Dim:  dim,
	}
}

func terminalColor(c color.Color, fg bool) color.NRGBA {
	rgba := headlessterm.ResolveDefaultColor(c, fg)
	return color.NRGBA{R: rgba.R, G: rgba.G, B: rgba.B, A: rgba.A}
}

func (ui *UI) terminalShell() string {
	if ui != nil && ui.fmCfg != nil {
		return ui.fmCfg.Viewer.Shell
	}
	return "auto"
}

func (ui *UI) applyTerminalShellRuntime() bool {
	if ui == nil || ui.fmCfg == nil {
		return false
	}
	next := fm.NormalizeViewerShell(ui.fmCfg.Viewer.Shell)
	if ui.runtimeTerminalShell == "" {
		ui.runtimeTerminalShell = next
		return false
	}
	if next == ui.runtimeTerminalShell {
		return false
	}
	ui.runtimeTerminalShell = next
	return ui.restartTerminalSessionsForShellChange()
}

func (ui *UI) restartTerminalSessionsForShellChange() bool {
	if ui == nil {
		return false
	}
	sessions := ui.terminalTabs.sessions
	active := ui.terminalTabs.active
	if len(sessions) == 0 {
		if ui.terminal == nil {
			return false
		}
		sessions = []*terminalSession{ui.terminal}
		active = 0
	}
	active = clampTabIndex(active, len(sessions))
	drawerActive := ui.terminal != nil && ui.terminal.active()

	type replacementState struct {
		rows       int
		cols       int
		dir        string
		wasRunning bool
	}
	states := make([]replacementState, len(sessions))
	seen := make(map[*terminalSession]struct{}, len(sessions))
	for i, old := range sessions {
		state := replacementState{
			rows: terminalConfiguredRows(ui.fmCfg),
			cols: terminalDefaultCols,
		}
		if old != nil {
			state.dir = old.restartDirectory()
			old.procMu.Lock()
			if old.rows > 0 {
				state.rows = old.rows
			}
			if old.cols > 0 {
				state.cols = old.cols
			}
			state.wasRunning = old.running
			old.procMu.Unlock()
		}
		states[i] = state
	}
	for _, old := range sessions {
		if old == nil {
			continue
		}
		if _, ok := seen[old]; ok {
			continue
		}
		seen[old] = struct{}{}
		old.Close()
	}

	replacements := make([]*terminalSession, len(sessions))
	for i, state := range states {
		next := newTerminalSession(ui.invalidate, state.rows)
		next.resize(state.rows, state.cols)
		next.pendingStartDir = state.dir
		replacements[i] = next
	}

	ui.terminalTabs.sessions = replacements
	ui.terminalTabs.active = active
	ui.terminalTabs.strip.Scroll = clampTabScrollAnchor(ui.terminalTabs.strip.Scroll, len(replacements))
	ui.terminal = replacements[active]
	ui.terminal.setActive(drawerActive)
	fallbackDir := ui.terminalStartDir()
	for i, state := range states {
		if state.wasRunning {
			replacements[i].start(fallbackDir, ui.terminalShell())
		}
	}
	if drawerActive {
		ui.terminal.focusKeyboard()
	}
	if ui.invalidate != nil {
		ui.invalidate()
	}
	return true
}

func (s *terminalSession) restartDirectory() string {
	if s == nil {
		return ""
	}
	if loc, ok := s.osc7Location(); ok && shells.IsLocalHost(loc.Host) {
		if dir := shells.LocalDir(loc.Dir); shells.DirExists(dir) {
			return dir
		}
	}
	if dir, ok := s.currentDir(); ok && shells.DirExists(dir) {
		return dir
	}
	return ""
}

func (s *terminalSession) pendingDirectory() string {
	if s == nil {
		return ""
	}
	s.procMu.Lock()
	dir := strings.TrimSpace(s.pendingStartDir)
	s.procMu.Unlock()
	return dir
}

func (ui *UI) terminalStartDir() string {
	if ui != nil {
		if pane := ui.activePane(); pane != nil && !pane.remoteConnected() {
			if dir := strings.TrimSpace(pane.dir); dir != "" {
				if info, err := os.Stat(dir); err == nil && info.IsDir() {
					return dir
				}
			}
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "."
}

func (s *terminalSession) osc7Location() (shells.Location, bool) {
	if s == nil || s.term == nil {
		return shells.Location{}, false
	}
	s.parserMu.Lock()
	raw := s.term.WorkingDirectory()
	s.parserMu.Unlock()
	return shells.ParseLocation(raw)
}

func (s *terminalSession) activeSSHTarget() (shells.SSHTarget, bool) {
	if s == nil {
		return shells.SSHTarget{}, false
	}
	s.procMu.Lock()
	pid := 0
	if s.pty != nil && s.running {
		pid = s.pty.PID()
	}
	s.procMu.Unlock()
	if pid <= 0 {
		return shells.SSHTarget{}, false
	}
	return terminalProcessSSHTarget(pid)
}

func (s *terminalSession) currentDir() (string, bool) {
	if s == nil {
		return "", false
	}
	s.procMu.Lock()
	pid := 0
	if s.pty != nil && s.running {
		pid = s.pty.PID()
	}
	startDir := strings.TrimSpace(s.startDir)
	s.procMu.Unlock()

	if pid > 0 {
		if dir, ok := shells.WorkingDir(pid); ok {
			return dir, true
		}
	}
	if startDir != "" {
		if info, err := os.Stat(startDir); err == nil && info.IsDir() {
			return startDir, true
		}
	}
	return "", false
}

func terminalConfiguredRows(cfg *fm.Config) int {
	if cfg == nil {
		return terminalDefaultRows
	}
	return fm.NormalizeTerminalHeightRows(cfg.Terminal.HeightRows)
}

func (ui *UI) terminalAcceleratedKeysEnabled() bool {
	return ui == nil || ui.fmCfg == nil || ui.fmCfg.Terminal.AcceleratedKeys
}

func terminalPaneVerticalOverhead(gtx layout.Context) int {
	return gtx.Dp(unit.Dp(4)) +
		gtx.Dp(unit.Dp(tabStripHeightDp)) +
		gtx.Dp(unit.Dp(3)) +
		gtx.Dp(unit.Dp(4))
}

func terminalPaneHeightForRows(gtx layout.Context, cellH, rows int) int {
	if cellH <= 0 {
		cellH = 16
	}
	if rows < 1 {
		rows = 1
	}
	return rows*cellH + terminalPaneVerticalOverhead(gtx)
}

func terminalMaxPaneHeight(gtx layout.Context) int {
	maxY := gtx.Constraints.Max.Y
	if maxY <= 0 {
		return 0
	}
	h := maxY * terminalMaxPaneNum / terminalMaxPaneDen
	if h < 1 {
		h = 1
	}
	return h
}

func terminalMaxPaneRows(gtx layout.Context, cellH int) int {
	maxH := terminalMaxPaneHeight(gtx)
	if maxH <= 0 {
		return 0
	}
	if cellH <= 0 {
		cellH = 16
	}
	rows := (maxH - terminalPaneVerticalOverhead(gtx)) / cellH
	if rows < 1 {
		rows = 1
	}
	return rows
}

func terminalClampPaneRows(gtx layout.Context, cellH, rows int) int {
	if rows < 4 {
		rows = 4
	}
	maxRows := terminalMaxPaneRows(gtx, cellH)
	if maxRows < 1 {
		return 1
	}
	if rows > maxRows {
		rows = maxRows
	}
	return rows
}

func terminalPaneHeight(gtx layout.Context, cellH int, preferredRows ...int) int {
	rows := terminalPreferredRows
	if len(preferredRows) > 0 {
		rows = preferredRows[0]
	}
	if rows <= 0 {
		rows = terminalPreferredRows
	}
	rows = terminalClampPaneRows(gtx, cellH, rows)
	return terminalPaneHeightForRows(gtx, cellH, rows)
}

func (ui *UI) terminalPaneHeightWithTabs(gtx layout.Context, cellH int, preferredRows ...int) int {
	height := terminalPaneHeight(gtx, cellH, preferredRows...)
	height += ui.tabStripHeight(gtx) - gtx.Dp(unit.Dp(tabStripHeightDp))
	if maxHeight := terminalMaxPaneHeight(gtx); maxHeight > 0 && height > maxHeight {
		height = maxHeight
	}
	return height
}

func terminalRowsForPaneHeight(gtx layout.Context, cellH, height int) int {
	if cellH <= 0 || height <= 0 {
		return 0
	}
	rows := (height - terminalPaneVerticalOverhead(gtx)) / cellH
	if rows < 1 {
		return 0
	}
	return terminalClampPaneRows(gtx, cellH, rows)
}

func (ui *UI) terminalRowsForPaneHeightWithTabs(gtx layout.Context, cellH, height int) int {
	height -= ui.tabStripHeight(gtx) - gtx.Dp(unit.Dp(tabStripHeightDp))
	return terminalRowsForPaneHeight(gtx, cellH, height)
}

func terminalPaneCols(width int, cellW int) int {
	if cellW <= 0 {
		return 2
	}
	cols := width / cellW
	if cols < 2 {
		return 2
	}
	if cols > 2 {
		cols--
	}
	return cols
}

func (ui *UI) layoutTerminalPane(th *material.Theme, gtx layout.Context) layout.Dimensions {
	st := ui.ensureTerminalSession()
	if st == nil || !st.active() {
		return layout.Dimensions{}
	}
	ui.fonts.ensure(th, regular(ui.terminalBaseTypeface()), bold(ui.terminalBaseTypeface()))
	cellW, cellH := ui.terminalCellSize(th, gtx)
	if cellW <= 0 {
		cellW = 8
	}
	if cellH <= 0 {
		cellH = 16
	}
	h := ui.terminalPaneHeightWithTabs(gtx, cellH, terminalConfiguredRows(ui.fmCfg))
	if ui.terminalMaximized() {
		h = gtx.Constraints.Max.Y
	}
	if h <= 0 {
		st.setPaneMetrics(0, cellH)
		return layout.Dimensions{}
	}
	st.setPaneMetrics(h, cellH)
	return kit.FixedHeight(gtx, h, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		if size.X <= 0 || size.Y <= 0 {
			return layout.Dimensions{Size: size}
		}
		terminalFocused := st.keyboardFocused(gtx)
		paint.FillShape(gtx.Ops, kit.Colors().Terminal.Background, clip.Rect(image.Rectangle{Max: size}).Op())
		paint.FillShape(gtx.Ops, kit.Colors().Terminal.Border, clip.Rect(image.Rect(0, 0, size.X, 1)).Op())
		if st.resizeHandleActive() {
			paint.FillShape(gtx.Ops, kit.Colors().Terminal.FocusLine, clip.Rect(image.Rect(0, 0, size.X, 2)).Op())
		}

		defer clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops).Pop()
		key.InputHintOp{Tag: &st.keyTag, Hint: key.HintText}.Add(gtx.Ops)
		if st.wantFocus {
			terminalFocused = true
			st.wantFocus = false
			gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
			gtx.Execute(key.SoftKeyboardCmd{Show: true})
		}

		padX := gtx.Dp(unit.Dp(6))
		padTop := gtx.Dp(unit.Dp(4))
		padBottom := gtx.Dp(unit.Dp(4))
		tabH := ui.tabStripHeight(gtx)
		tabRect := image.Rect(padX, padTop, size.X-padX, padTop+tabH)
		contentTop := tabRect.Max.Y + gtx.Dp(unit.Dp(3))
		content := image.Rect(padX, contentTop, size.X-padX, size.Y-padBottom)
		if content.Dx() <= 0 || content.Dy() <= 0 {
			return layout.Dimensions{Size: size}
		}

		cols := terminalPaneCols(content.Dx(), cellW)
		content, rows := terminalGridContentRect(content, cellH)
		st.resize(rows, cols)
		st.start(ui.terminalStartDir(), ui.terminalShell())
		if ui.fmCfg != nil {
			st.setFindPreviewRange(ui.fmCfg.Terminal.PreviewStart, ui.fmCfg.Terminal.PreviewEnd)
		}
		st.layoutScrollbar(gtx, content)

		if st.handlePointer(gtx, content, cellW, cellH) {
			gtx.Execute(op.InvalidateCmd{})
		}
		if st.handleInputWithAcceleratedKeys(gtx, ui.terminalAcceleratedKeysEnabled()) {
			gtx.Execute(op.InvalidateCmd{})
		}
		if st.pumpFindResults() {
			gtx.Execute(op.InvalidateCmd{})
		}
		if st.runSelectionAutoScroll(gtx.Now, content, cellW, cellH) {
			gtx.Execute(op.InvalidateCmd{})
		}
		if next, ok := st.selectionAutoScrollNext(); ok {
			gtx.Execute(op.InvalidateCmd{At: next})
		}
		st.layoutScrollbar(gtx, content)
		if st.prepareVisualScroll(gtx.Now, true) {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(kit.GlideTick)})
		}

		contentGtx := gtx
		contentGtx.Constraints = layout.Constraints{Max: content.Size()}
		off := op.Offset(content.Min).Push(gtx.Ops)
		ui.drawTerminalGrid(th, contentGtx, st, cellW, cellH, terminalFocused)
		off.Pop()
		ui.drawTerminalScrollbar(gtx, st)
		event.Op(gtx.Ops, &st.keyTag)
		pointerStack := clip.Rect(content).Push(gtx.Ops)
		event.Op(gtx.Ops, &st.pointerTag)
		pointerStack.Pop()
		st.applyTerminalCursor(gtx, content)
		if tabRect.Dx() > 0 && tabRect.Dy() > 0 {
			tabGtx := gtx
			tabGtx.Constraints = layout.Exact(tabRect.Size())
			off := op.Offset(tabRect.Min).Push(gtx.Ops)
			ui.layoutTerminalTabStrip(th, tabGtx)
			off.Pop()
			ui.drawTerminalTabRail(gtx, tabRect)
		}
		ui.layoutTerminalFind(th, gtx, st, contentTop)
		if !terminalFocused {
			if shade := filePaneInactiveShadeColor(ui.fmCfg, kit.Colors().Terminal.Background); shade.A != 0 {
				paint.FillShape(gtx.Ops, shade, clip.Rect(image.Rectangle{Max: size}).Op())
			}
		}
		ui.layoutTerminalContextMenu(th, gtx, st)

		return layout.Dimensions{Size: size}
	})
}

func (ui *UI) drawTerminalTabRail(gtx layout.Context, tabRect image.Rectangle) {
	if ui == nil || tabRect.Dx() <= 0 {
		return
	}
	stroke := gtx.Dp(unit.Dp(1))
	if stroke < 1 {
		stroke = 1
	}
	y := tabRect.Max.Y
	w := tabRect.Dx()
	strip := &ui.terminalTabs.strip
	railColor := filePanePathFrameColor(filePanePaletteFromConfig(ui.fmCfg))
	if !strip.ActiveVisible {
		paint.FillShape(gtx.Ops, railColor, clip.Rect(image.Rect(tabRect.Min.X, y, tabRect.Max.X, y+stroke)).Op())
		return
	}
	activeMin := max(0, min(w, strip.ActiveFrom))
	activeMax := max(activeMin, min(w, strip.ActiveTo))
	legH := gtx.Dp(unit.Dp(4))
	if legH < stroke {
		legH = stroke
	}
	if activeMin > 0 {
		paint.FillShape(gtx.Ops, railColor, clip.Rect(image.Rect(tabRect.Min.X, y, tabRect.Min.X+activeMin, y+stroke)).Op())
		leftX := tabRect.Min.X + activeMin - stroke
		paint.FillShape(gtx.Ops, railColor, clip.Rect(image.Rect(leftX, y-legH, leftX+stroke, y+stroke)).Op())
	}
	if activeMax < w {
		paint.FillShape(gtx.Ops, railColor, clip.Rect(image.Rect(tabRect.Min.X+activeMax, y, tabRect.Max.X, y+stroke)).Op())
		rightX := tabRect.Min.X + activeMax
		paint.FillShape(gtx.Ops, railColor, clip.Rect(image.Rect(rightX, y-legH, rightX+stroke, y+stroke)).Op())
	}
}

func terminalGridContentRect(content image.Rectangle, cellH int) (image.Rectangle, int) {
	if cellH <= 0 || content.Dy() < cellH {
		return content, 1
	}
	rows := content.Dy() / cellH
	content.Min.Y = content.Max.Y - rows*cellH
	return content, rows
}

func (ui *UI) handleTerminalResizeRows(rows int, final bool) {
	if ui == nil {
		return
	}
	rows = fm.NormalizeTerminalHeightRows(rows)
	if ui.fmCfg != nil && ui.fmCfg.Terminal.HeightRows != rows {
		ui.fmCfg.Terminal.HeightRows = rows
	}
	if !final {
		return
	}
	if err := ui.saveFMConfigWithOptions("terminal-height", false); err != nil && ui.terminal != nil {
		ui.terminal.setError("save terminal height failed: " + err.Error())
	}
}

func (ui *UI) layoutTerminalResizeHandle(th *material.Theme, gtx layout.Context) layout.Dimensions {
	if ui == nil || ui.terminal == nil || !ui.terminal.active() || ui.terminalMaximized() {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	st := ui.terminal
	rect, cellH, rows, ok := ui.terminalResizeHandleGeometry(th, gtx)
	if !ok {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}

	if st.handleResizePointer(gtx, rect, cellH, rows, ui.handleTerminalResizeRows) {
		gtx.Execute(op.InvalidateCmd{})
	}

	if st.resizeDraggingActive() {
		stack := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
		pointer.CursorNorthSouthResize.Add(gtx.Ops)
		stack.Pop()
	}
	eventStack := clip.Rect(rect).Push(gtx.Ops)
	event.Op(gtx.Ops, &st.resizeTag)
	eventStack.Pop()
	cursorStack := clip.Rect(rect).Push(gtx.Ops)
	pointer.CursorNorthSouthResize.Add(gtx.Ops)
	cursorStack.Pop()
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (ui *UI) terminalResizeHandleGeometry(th *material.Theme, gtx layout.Context) (image.Rectangle, int, int, bool) {
	if ui == nil || ui.terminal == nil || !ui.terminal.active() || ui.terminalMaximized() {
		return image.Rectangle{}, 0, 0, false
	}
	st := ui.terminal
	h, cellH, ok := st.paneMetrics()
	rows := ui.terminalRowsForPaneHeightWithTabs(gtx, cellH, h)
	if !ok || rows <= 0 {
		_, cellH = ui.terminalCellSize(th, gtx)
		if cellH <= 0 {
			cellH = 16
		}
		rows = terminalConfiguredRows(ui.fmCfg)
		h = ui.terminalPaneHeightWithTabs(gtx, cellH, rows)
	}
	if h <= 0 || gtx.Constraints.Max.X <= 0 || gtx.Constraints.Max.Y <= 0 {
		return image.Rectangle{}, 0, 0, false
	}
	rect := terminalResizeHandleRect(gtx, gtx.Constraints.Max.Y-h)
	if rect.Empty() {
		return image.Rectangle{}, 0, 0, false
	}
	return rect, cellH, rows, true
}

func (ui *UI) terminalCellSize(th *material.Theme, gtx layout.Context) (int, int) {
	face := ui.terminalBaseTypeface()
	size := ui.terminalTextSize()
	cellW := int(math.Ceil(float64(measureTypefaceCharAdvanceAt(th, gtx, face, size))))
	cellH := measureTypefaceLineHeightAt(th, gtx, face, size)
	if cellW < 4 {
		cellW = 4
	}
	if cellH < 8 {
		cellH = 8
	}
	return cellW, cellH
}

func (ui *UI) terminalBaseTypeface() font.Typeface {
	if ui != nil && ui.fmCfg != nil {
		face := strings.TrimSpace(ui.fmCfg.Terminal.Typeface)
		if resources.IsBundledMonospaceFontFamily(face) {
			return font.Typeface(face)
		}
	}
	face := ui.mainTypeface()
	if resources.IsBundledMonospaceFontFamily(string(face)) {
		return face
	}
	return font.Typeface(resources.BundledFontFamilyFiraCodeNerdFontMono)
}

func (ui *UI) terminalTextSize() unit.Sp {
	if ui == nil {
		return scaleConfigFontSize(nil, 13)
	}
	if ui.fmCfg != nil && ui.fmCfg.Terminal.FontSizeSp >= 6 {
		return normalizeUIFontSize(unit.Sp(ui.fmCfg.Terminal.FontSizeSp))
	}
	return scaleConfigFontSize(ui.fmCfg, 13)
}

func (ui *UI) terminalTypeface() font.Typeface {
	base := strings.TrimSpace(string(ui.terminalBaseTypeface()))
	fallbacks := strings.Join([]string{
		resources.BundledFontFamilyFiraCodeNerdFontMono,
		resources.BundledFontFamilyJetBrainsMonoNerdFontMono,
		resources.BundledFontFamilyHackNerdFontMono,
		resources.BundledFontFamilyIosevkaNerdFontMono,
		"Symbols Nerd Font Mono",
		"Symbols Nerd Font",
		"Font Awesome 6 Free",
		"Font Awesome 5 Free",
		"FontAwesome",
		"Font Awesome",
		"Apple Braille",
		"Apple Symbols",
		"Apple Color Emoji",
		"Segoe UI Symbol",
		"Segoe UI Emoji",
		"Noto Sans Symbols",
		"Noto Color Emoji",
		"monospace",
	}, ", ")
	if base == "" {
		return font.Typeface(fallbacks)
	}
	return font.Typeface(base + ", " + fallbacks)
}

func (s *terminalSession) layoutScrollbar(gtx layout.Context, content image.Rectangle) {
	if s == nil || content.Dx() <= 0 || content.Dy() <= 0 {
		return
	}
	s.State.Mu.RLock()
	rows := s.State.Rows
	scrollback := s.State.Scrollback
	viewStart := s.State.ViewStart
	alternate := s.State.Alternate
	s.State.Mu.RUnlock()

	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if alternate || scrollback <= 0 || rows <= 0 {
		s.scrollbarTrack = image.Rectangle{}
		s.scrollbarThumb = image.Rectangle{}
		s.scrollbarHover = false
		s.scrollbarDragging = false
		s.scrollbarDragGrab = 0
		return
	}
	trackW := viewerScrollbarThickness(gtx, content.Dx())
	if trackW <= 0 {
		s.scrollbarTrack = image.Rectangle{}
		s.scrollbarThumb = image.Rectangle{}
		s.scrollbarHover = false
		return
	}
	track := image.Rect(content.Max.X-trackW, content.Min.Y, content.Max.X, content.Max.Y)
	thumb := kit.Thumb(track, layout.Vertical, int64(rows), int64(scrollback+rows), float64(viewStart))
	s.scrollbarTrack = track
	s.scrollbarThumb = thumb
	if !s.scrollbarDragging && s.scrollbarHover && thumb.Empty() {
		s.scrollbarHover = false
	}
}

func (s *terminalSession) hitScrollbar(pos image.Point) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	return !s.scrollbarTrack.Empty() && viewerPointInRect(pos, s.scrollbarTrack)
}

func (s *terminalSession) beginScrollbarDrag(gtx layout.Context, pe pointer.Event) {
	if s == nil {
		return
	}
	pos := pe.Position.Round()
	s.viewMu.Lock()
	s.scrollbarDragging = true
	s.scrollbarDragID = pe.PointerID
	s.scrollbarDragGrab = kit.ThumbGrab(s.scrollbarThumb, layout.Vertical, pos)
	s.scrollbarHover = true
	s.viewMu.Unlock()
	gtx.Execute(pointer.GrabCmd{Tag: &s.pointerTag, ID: pe.PointerID})
}

func (s *terminalSession) draggingScrollbar(id pointer.ID) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	return s.scrollbarDragging && s.scrollbarDragID == id
}

func (s *terminalSession) selectingPointer(id pointer.ID) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	return s.selectionSelecting && s.selectionPointer == id
}

func (s *terminalSession) endScrollbarDrag(id pointer.ID) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if !s.scrollbarDragging || s.scrollbarDragID != id {
		return false
	}
	s.scrollbarDragging = false
	s.scrollbarDragGrab = 0
	return true
}

func (s *terminalSession) setScrollFromScrollbarPos(pos image.Point) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	at, ok := kit.ThumbDrag(s.scrollbarTrack, s.scrollbarThumb, layout.Vertical, pos, s.scrollbarDragGrab)
	s.viewMu.Unlock()
	s.State.Mu.RLock()
	scrollback := s.State.Scrollback
	s.State.Mu.RUnlock()
	if !ok || scrollback <= 0 {
		return false
	}
	return s.setScrollOffset(scrollback - int(math.Round(at*float64(scrollback))))
}

func (s *terminalSession) updateScrollbarHover(pos image.Point) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if s.scrollbarTrack.Empty() {
		changed := s.scrollbarHover
		s.scrollbarHover = false
		return changed
	}
	old := s.scrollbarHover
	s.scrollbarHover = viewerPointInRect(pos, s.scrollbarTrack)
	return old != s.scrollbarHover
}

func (s *terminalSession) clearScrollbarHover() bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if s.scrollbarDragging {
		return false
	}
	changed := s.scrollbarHover
	s.scrollbarHover = false
	return changed
}

func terminalResizeHandleHeight(gtx layout.Context) int {
	h := gtx.Dp(unit.Dp(10))
	if h < 6 {
		h = 6
	}
	return h
}

func terminalResizeHandleRect(gtx layout.Context, top int) image.Rectangle {
	h := terminalResizeHandleHeight(gtx)
	y0 := top - h/2
	y1 := y0 + h
	if y0 < 0 {
		y0 = 0
	}
	if y1 > gtx.Constraints.Max.Y {
		y1 = gtx.Constraints.Max.Y
	}
	if y1 <= y0 || gtx.Constraints.Max.X <= 0 {
		return image.Rectangle{}
	}
	return image.Rect(0, y0, gtx.Constraints.Max.X, y1)
}

func terminalRoundDiv(delta, divisor int) int {
	if divisor <= 0 {
		return 0
	}
	if delta >= 0 {
		return (delta + divisor/2) / divisor
	}
	return -((-delta + divisor/2) / divisor)
}

func (s *terminalSession) beginResizeDrag(gtx layout.Context, pe pointer.Event, rows int) {
	if s == nil {
		return
	}
	pos := pe.Position.Round()
	s.viewMu.Lock()
	s.resizeDragging = true
	s.resizeDragID = pe.PointerID
	s.resizeDragStartY = pos.Y
	s.resizeDragStartRows = rows
	s.resizeHover = true
	s.viewMu.Unlock()
	gtx.Execute(pointer.GrabCmd{Tag: &s.resizeTag, ID: pe.PointerID})
}

func (s *terminalSession) draggingResize(id pointer.ID) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	return s.resizeDragging && s.resizeDragID == id
}

func (s *terminalSession) resizeDraggingActive() bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	return s.resizeDragging
}

func (s *terminalSession) resizeRowsFromDrag(gtx layout.Context, pos image.Point, cellH int) int {
	if s == nil {
		return terminalClampPaneRows(gtx, cellH, terminalDefaultRows)
	}
	s.viewMu.Lock()
	startY := s.resizeDragStartY
	startRows := s.resizeDragStartRows
	s.viewMu.Unlock()
	return terminalClampPaneRows(gtx, cellH, startRows+terminalRoundDiv(startY-pos.Y, cellH))
}

func (s *terminalSession) endResizeDrag(id pointer.ID) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if !s.resizeDragging || s.resizeDragID != id {
		return false
	}
	s.resizeDragging = false
	s.resizeDragStartY = 0
	s.resizeDragStartRows = 0
	return true
}

func (s *terminalSession) setResizeHover(hover bool) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if s.resizeDragging {
		return false
	}
	old := s.resizeHover
	s.resizeHover = hover
	return old != s.resizeHover
}

func (s *terminalSession) setPaneMetrics(height, cellH int) {
	if s == nil {
		return
	}
	if height < 0 {
		height = 0
	}
	if cellH < 0 {
		cellH = 0
	}
	s.viewMu.Lock()
	s.paneHeight = height
	s.paneCellHeight = cellH
	s.viewMu.Unlock()
}

func (s *terminalSession) paneMetrics() (height, cellH int, ok bool) {
	if s == nil {
		return 0, 0, false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if s.paneHeight <= 0 || s.paneCellHeight <= 0 {
		return 0, 0, false
	}
	return s.paneHeight, s.paneCellHeight, true
}

func (s *terminalSession) clearResizeHover() bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if s.resizeDragging {
		return false
	}
	changed := s.resizeHover
	s.resizeHover = false
	return changed
}

func (s *terminalSession) resizeHandleActive() bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	return s.resizeDragging || s.resizeHover
}

func (s *terminalSession) handleResizePointer(gtx layout.Context, handle image.Rectangle, cellH, rows int, onResize terminalResizeRowsFunc) bool {
	if s == nil {
		return false
	}
	handled := false
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &s.resizeTag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move | pointer.Enter | pointer.Leave,
		})
		if !ok {
			return handled
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pos := pe.Position.Round()
		switch pe.Kind {
		case pointer.Press:
			if pe.Buttons.Contain(pointer.ButtonPrimary) && viewerPointInRect(pos, handle) {
				s.beginResizeDrag(gtx, pe, terminalClampPaneRows(gtx, cellH, rows))
				handled = true
			}
		case pointer.Drag:
			if s.draggingResize(pe.PointerID) {
				if onResize != nil {
					onResize(s.resizeRowsFromDrag(gtx, pos, cellH), false)
				}
				handled = true
			}
		case pointer.Release, pointer.Cancel:
			if s.draggingResize(pe.PointerID) {
				nextRows := s.resizeRowsFromDrag(gtx, pos, cellH)
				s.endResizeDrag(pe.PointerID)
				if onResize != nil {
					onResize(nextRows, true)
				}
				handled = true
			}
			if pe.Kind == pointer.Cancel {
				if s.clearResizeHover() {
					handled = true
				}
			} else if s.setResizeHover(viewerPointInRect(pos, handle)) {
				handled = true
			}
		case pointer.Move, pointer.Enter:
			if s.setResizeHover(true) {
				handled = true
			}
		case pointer.Leave:
			if s.clearResizeHover() {
				handled = true
			}
		}
	}
}

func (s *terminalSession) applyTerminalCursor(gtx layout.Context, content image.Rectangle) {
	if s == nil {
		return
	}
	s.viewMu.Lock()
	track := s.scrollbarTrack
	hover := s.scrollbarHover
	dragging := s.scrollbarDragging
	resizeDragging := s.resizeDragging
	s.viewMu.Unlock()
	if resizeDragging {
		return
	}
	if dragging {
		pointer.CursorGrabbing.Add(gtx.Ops)
		return
	}
	if hover && !track.Empty() {
		defer clip.Rect(track).Push(gtx.Ops).Pop()
		pointer.CursorPointer.Add(gtx.Ops)
		return
	}
	if !content.Empty() {
		defer clip.Rect(content).Push(gtx.Ops).Pop()
		pointer.CursorText.Add(gtx.Ops)
	}
}

// terminalScrollbarTheme is the viewer's, unless its scrollbar is made for a
// light page and would not show on the dark terminal.
func (ui *UI) terminalScrollbarTheme() fileViewerTheme {
	theme, terminal := ui.fileViewerTheme(), kit.Colors().Terminal
	if kit.Contrast(kit.Over(terminal.Background, theme.ScrollThumb), terminal.Background) < 3 {
		theme.ScrollTrack, theme.ScrollTrackHover, theme.ScrollThumb, theme.ScrollThumbHover, theme.ScrollThumbDrag =
			filePaneScrollbarColors(terminal.Background, terminal.Text, terminal.Text, terminal.Text, terminal.Text, "", "")
	}
	return theme
}

func (ui *UI) drawTerminalScrollbar(gtx layout.Context, st *terminalSession) {
	if st == nil {
		return
	}
	st.viewMu.Lock()
	track := st.scrollbarTrack
	thumb := st.scrollbarThumb
	hover := st.scrollbarHover
	dragging := st.scrollbarDragging
	st.viewMu.Unlock()
	if track.Empty() {
		return
	}
	paintViewerScrollbar(gtx, ui.terminalScrollbarTheme(), track, thumb, hover, hover, dragging)
}

type terminalResizeRowsFunc func(rows int, final bool)

func (s *terminalSession) handlePointer(gtx layout.Context, content image.Rectangle, cellW, cellH int) bool {
	handled := false
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &s.pointerTag,
			Kinds:   pointer.Scroll | pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move | pointer.Enter | pointer.Leave,
			ScrollY: pointer.ScrollRange{Min: -terminalScrollRange, Max: terminalScrollRange},
		})
		if !ok {
			return handled
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pos := pe.Position.Round()
		switch pe.Kind {
		case pointer.Scroll:
			if viewerPointInRect(pos, content) {
				gtx.Execute(key.FocusCmd{Tag: &s.keyTag})
			}
			if s.terminalMouseReporting() && viewerPointInRect(pos, content) {
				if s.reportTerminalMouseWheel(pe, content, cellW, cellH) {
					handled = true
					continue
				}
			}
			if pe.Scroll.Y != 0 && s.scrollByDelta(pe.Scroll.Y) {
				handled = true
			}
		case pointer.Press:
			if s.contextMenuConsumesPointer(pos) {
				handled = true
				continue
			}
			gtx.Execute(key.FocusCmd{Tag: &s.keyTag})
			// Middle-click is always the terminal's primary-selection paste
			// shortcut. Handle it before application mouse reporting so programs
			// that enable mouse mode cannot swallow the paste gesture.
			if pe.Buttons.Contain(pointer.ButtonTertiary) {
				s.closeContextMenu()
				if viewerPointInRect(pos, content) {
					_ = s.pastePrimarySelectionOrClipboard(gtx)
				}
				handled = true
				continue
			}
			if s.terminalMouseReporting() && viewerPointInRect(pos, content) {
				if s.reportTerminalMousePress(pe, content, cellW, cellH) {
					gtx.Execute(pointer.GrabCmd{Tag: &s.pointerTag, ID: pe.PointerID})
					handled = true
					continue
				}
			}
			if pe.Buttons.Contain(pointer.ButtonSecondary) {
				s.openContextMenu(pos, gtx.Now)
				handled = true
				continue
			}
			if pe.Buttons.Contain(pointer.ButtonPrimary) && s.hitScrollbar(pos) {
				s.beginScrollbarDrag(gtx, pe)
				handled = true
				if s.setScrollFromScrollbarPos(pos) {
					handled = true
				}
				continue
			}
			if pe.Buttons.Contain(pointer.ButtonPrimary) {
				s.closeContextMenu()
				if viewerPointInRect(pos, content) {
					doubleClick := s.registerPrimaryPress(gtx.Now, pos)
					if doubleClick && s.selectWordAtPosition(pos, content, cellW, cellH) {
						handled = true
						continue
					}
					if s.beginSelection(pos, content, cellW, cellH, pe.PointerID) {
						gtx.Execute(pointer.GrabCmd{Tag: &s.pointerTag, ID: pe.PointerID})
					}
				} else {
					s.clearSelection()
				}
				handled = true
			}
		case pointer.Drag:
			if s.reportTerminalMouseMotion(pe, content, cellW, cellH) {
				handled = true
				continue
			}
			if s.selectingPointer(pe.PointerID) {
				if s.updateSelection(pos, content, cellW, cellH, gtx.Now) {
					handled = true
				}
				continue
			}
			if s.draggingScrollbar(pe.PointerID) {
				if s.setScrollFromScrollbarPos(pos) {
					handled = true
				}
			}
			if s.updateScrollbarHover(pos) {
				handled = true
			}
		case pointer.Release, pointer.Cancel:
			if s.reportTerminalMouseRelease(pe, content, cellW, cellH) {
				handled = true
				continue
			}
			if s.endScrollbarDrag(pe.PointerID) {
				handled = true
			}
			if s.endSelection(pe.PointerID) {
				handled = true
			}
			if s.updateScrollbarHover(pos) {
				handled = true
			}
		case pointer.Move, pointer.Enter:
			if s.reportTerminalMouseMotion(pe, content, cellW, cellH) {
				handled = true
				continue
			}
			if s.updateScrollbarHover(pos) {
				handled = true
			}
		case pointer.Leave:
			if s.clearScrollbarHover() {
				handled = true
			}
		}
	}
}

func (s *terminalSession) reportTerminalMousePress(pe pointer.Event, content image.Rectangle, cellW, cellH int) bool {
	button, ok := term.ButtonOf(pe.Buttons)
	if !ok {
		return false
	}
	row, col, ok := s.terminalMouseCell(pe.Position.Round(), content, cellW, cellH)
	if !ok {
		return false
	}
	modes := s.terminalMouseModes()
	if !modes.On() {
		return false
	}
	data := term.MouseReport(button, row, col, false, false, pe.Modifiers, modes)
	if len(data) == 0 {
		return false
	}
	s.beginTerminalMousePress(pe.PointerID, button)
	s.write(data)
	return true
}

func (s *terminalSession) reportTerminalMouseRelease(pe pointer.Event, content image.Rectangle, cellW, cellH int) bool {
	button, ok := s.endTerminalMousePress(pe.PointerID)
	if !ok {
		return false
	}
	row, col, ok := s.terminalMouseCell(pe.Position.Round(), content, cellW, cellH)
	if !ok {
		return false
	}
	modes := s.terminalMouseModes()
	if !modes.On() {
		return false
	}
	data := term.MouseReport(button, row, col, true, false, pe.Modifiers, modes)
	if len(data) == 0 {
		return false
	}
	s.write(data)
	return true
}

func (s *terminalSession) reportTerminalMouseMotion(pe pointer.Event, content image.Rectangle, cellW, cellH int) bool {
	modes := s.terminalMouseModes()
	if !modes.Motion(false) {
		if _, pressed := s.terminalMousePressButton(pe.PointerID); !modes.Motion(pressed) {
			return false
		}
	}
	button, pressed := s.terminalMousePressButton(pe.PointerID)
	if !pressed {
		button = 0
	}
	if !modes.Motion(pressed) {
		return false
	}
	row, col, ok := s.terminalMouseCell(pe.Position.Round(), content, cellW, cellH)
	if !ok {
		return false
	}
	data := term.MouseReport(button, row, col, false, true, pe.Modifiers, modes)
	if len(data) == 0 {
		return false
	}
	s.write(data)
	return true
}

func (s *terminalSession) reportTerminalMouseWheel(pe pointer.Event, content image.Rectangle, cellW, cellH int) bool {
	if pe.Scroll.Y == 0 {
		return false
	}
	row, col, ok := s.terminalMouseCell(pe.Position.Round(), content, cellW, cellH)
	if !ok {
		return false
	}
	modes := s.terminalMouseModes()
	if !modes.On() {
		return false
	}
	button := 65
	if pe.Scroll.Y < 0 {
		button = 64
	}
	data := term.MouseReport(button, row, col, false, false, pe.Modifiers, modes)
	if len(data) == 0 {
		return false
	}
	s.write(data)
	return true
}

func (s *terminalSession) terminalMouseCell(pos image.Point, content image.Rectangle, cellW, cellH int) (row, col int, ok bool) {
	if s == nil || cellW <= 0 || cellH <= 0 || !viewerPointInRect(pos, content) {
		return 0, 0, false
	}
	s.State.Mu.RLock()
	rows := s.State.Rows
	cols := s.State.Cols
	s.State.Mu.RUnlock()
	if rows <= 0 || cols <= 0 {
		return 0, 0, false
	}
	col = (pos.X - content.Min.X) / cellW
	row = (pos.Y - content.Min.Y) / cellH
	if col < 0 {
		col = 0
	}
	if row < 0 {
		row = 0
	}
	if col >= cols {
		col = cols - 1
	}
	if row >= rows {
		row = rows - 1
	}
	return row, col, true
}

func (s *terminalSession) handleInput(gtx layout.Context) bool {
	return s.handleInputWithAcceleratedKeys(gtx, true)
}

func (s *terminalSession) handleInputWithAcceleratedKeys(gtx layout.Context, acceleratedKeys bool) bool {
	anyMods := ^key.Modifiers(0)
	handled := false
	if !acceleratedKeys {
		s.stopKeyRepeat("")
	}
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &s.keyTag},
			key.Filter{Focus: &s.keyTag, Name: key.NameReturn, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameEnter, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameTab, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameEscape, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameDeleteBackward, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameDeleteForward, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameUpArrow, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameDownArrow, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameLeftArrow, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameRightArrow, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameHome, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameEnd, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NamePageUp, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NamePageDown, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameF1, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameF2, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameF3, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameF4, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameF5, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameF6, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameF7, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameF8, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameF9, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameF10, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameF11, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Name: key.NameF12, Optional: anyMods},
			key.Filter{Focus: &s.keyTag, Optional: anyMods},
		)
		if !ok {
			if acceleratedKeys && s.pumpKeyRepeat(gtx) {
				handled = true
			}
			return handled
		}
		switch ev := ev.(type) {
		case key.FocusEvent:
			if ev.Focus {
				gtx.Execute(key.SoftKeyboardCmd{Show: true})
			} else {
				s.stopKeyRepeat("")
			}
		case key.EditEvent:
			if ev.Text != "" {
				s.writeString(ev.Text)
				handled = true
			}
		case key.Event:
			if ev.State == key.Release {
				if term.Repeats(ev.Name) {
					s.stopKeyRepeat(ev.Name)
				}
				continue
			}
			if ev.State != key.Press {
				continue
			}
			if acceleratedKeys && term.RepeatsPlain(ev) {
				if s.keyRepeating(ev.Name) {
					handled = true // Ignore operating-system repeat events.
					continue
				}
				s.stopKeyRepeat("")
				if data := term.KeyBytes(ev, s.cursorKeysApplication()); len(data) > 0 {
					s.write(data)
					s.startKeyRepeat(ev.Name, gtx.Now)
					if next, ok := s.keyRepeatDeadline(); ok {
						gtx.Execute(op.InvalidateCmd{At: next})
					}
					handled = true
				}
				continue
			}
			s.stopKeyRepeat("")
			if terminalFindKey(ev) {
				s.openFind(gtx)
				handled = true
				continue
			}
			if term.IsClear(ev) {
				if s.clearBuffer() {
					handled = true
				}
				continue
			}
			if term.IsCopy(ev) && s.hasActiveSelection() {
				if s.copyText(gtx, false) {
					handled = true
				}
				continue
			}
			if term.IsInterrupt(ev) {
				s.write([]byte{0x03})
				handled = true
				continue
			}
			if term.IsPaste(ev) {
				if s.pasteText(gtx) {
					handled = true
				}
				continue
			}
			if term.IsSelectAll(ev) {
				if s.selectAll() {
					handled = true
				}
				continue
			}
			if data := term.KeyBytes(ev, s.cursorKeysApplication()); len(data) > 0 {
				s.write(data)
				handled = true
			}
		}
	}
}

func (s *terminalSession) startKeyRepeat(name key.Name, now time.Time) {
	if s == nil || !term.Repeats(name) {
		return
	}
	s.inputMu.Lock()
	s.keyRepeatActive = true
	s.keyRepeatKey = name
	s.keyRepeatStarted = now
	s.keyRepeatPeriod = repeatSlow
	s.keyRepeatNext = now.Add(repeatStartDelay)
	s.inputMu.Unlock()
}

func (s *terminalSession) stopKeyRepeat(name key.Name) bool {
	if s == nil {
		return false
	}
	s.inputMu.Lock()
	defer s.inputMu.Unlock()
	if !s.keyRepeatActive || (name != "" && s.keyRepeatKey != name) {
		return false
	}
	s.keyRepeatActive = false
	s.keyRepeatKey = ""
	s.keyRepeatStarted = time.Time{}
	s.keyRepeatNext = time.Time{}
	s.keyRepeatPeriod = 0
	return true
}

func (s *terminalSession) keyRepeating(name key.Name) bool {
	if s == nil {
		return false
	}
	s.inputMu.Lock()
	defer s.inputMu.Unlock()
	return s.keyRepeatActive && s.keyRepeatKey == name
}

func (s *terminalSession) keyRepeatDeadline() (time.Time, bool) {
	if s == nil {
		return time.Time{}, false
	}
	s.inputMu.Lock()
	defer s.inputMu.Unlock()
	return s.keyRepeatNext, s.keyRepeatActive
}

func (s *terminalSession) pumpKeyRepeat(gtx layout.Context) bool {
	if s == nil {
		return false
	}
	s.inputMu.Lock()
	if !s.keyRepeatActive {
		s.inputMu.Unlock()
		return false
	}
	if gtx.Now.Sub(s.keyRepeatStarted) >= repeatAccelAfter && s.keyRepeatPeriod != repeatFast {
		s.keyRepeatPeriod = repeatFast
		if s.keyRepeatNext.Before(gtx.Now) {
			s.keyRepeatNext = gtx.Now.Add(s.keyRepeatPeriod)
		}
	}
	due := !gtx.Now.Before(s.keyRepeatNext)
	name := s.keyRepeatKey
	if due {
		s.keyRepeatNext = gtx.Now.Add(s.keyRepeatPeriod)
	}
	next := s.keyRepeatNext
	s.inputMu.Unlock()

	if due {
		s.write(term.KeyBytes(key.Event{Name: name, State: key.Press}, s.cursorKeysApplication()))
	}
	gtx.Execute(op.InvalidateCmd{At: next})
	return due
}

func (ui *UI) drawTerminalGrid(th *material.Theme, gtx layout.Context, st *terminalSession, cellW, cellH int, focused bool) {
	if st == nil || cellW <= 0 || cellH <= 0 {
		return
	}
	if gtx.Constraints.Max.X <= 0 || gtx.Constraints.Max.Y <= 0 {
		return
	}
	gridClip := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	defer gridClip.Pop()

	st.State.Mu.RLock()
	revision := st.State.revision
	cursorX := st.State.Cursor.X
	cursorY := st.State.Cursor.Y
	cursorVisible := st.State.CursorVisible
	errText := st.State.Err
	viewStart := st.State.ViewStart
	cols := st.State.Cols
	scrollback := st.State.Scrollback
	alternate := st.State.Alternate
	st.State.Mu.RUnlock()
	selectionStart, selectionEnd, selectionActive := st.selectionSnapshot()

	top, offset, count := st.displayRows(cellH)
	key := terminalRenderKey{
		revision: revision, size: gtx.Constraints.Max, cell: image.Pt(cellW, cellH),
		top: top, offset: offset, rows: count, cols: cols, scrollback: scrollback, alternate: alternate,
		start: selectionStart, end: selectionEnd, selected: selectionActive,
		face: ui.terminalBaseTypeface(), fontSize: ui.terminalTextSize(), metric: gtx.Metric, locale: gtx.Locale, shaper: th.Shaper,
		palette: kit.Colors(),
	}
	st.render.draw(gtx, key, func(ctx layout.Context) int { return ui.paintTerminalCells(th, ctx, st, key) })

	cursorAbs := viewStart + cursorY
	cursorDrawY := offset + (cursorAbs-top)*cellH
	if focused && cursorVisible && cursorX >= 0 && cursorDrawY >= 0 && cursorX < min(cols, gtx.Constraints.Max.X/cellW) && cursorDrawY < gtx.Constraints.Max.Y {
		rect := image.Rect(cursorX*cellW, cursorDrawY, (cursorX+1)*cellW, cursorDrawY+cellH)
		paint.FillShape(gtx.Ops, kit.Colors().Terminal.Cursor, clip.Rect(rect).Op())
	}
	if strings.TrimSpace(errText) != "" {
		ui.drawTerminalStatus(th, gtx, errText, cellW, cellH)
	}
}

func (ui *UI) paintTerminalCells(th *material.Theme, gtx layout.Context, st *terminalSession, key terminalRenderKey) int {
	cellW, cellH := key.cell.X, key.cell.Y
	if st.render.inks == nil || st.render.inks.palette != key.palette {
		st.render.inks = newTerminalInks()
	}
	inks := st.render.inks
	defaultBG := key.palette.Terminal.Background
	paint.FillShape(gtx.Ops, defaultBG, clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Op())
	maxRows := gtx.Constraints.Max.Y / cellH
	if gtx.Constraints.Max.Y%cellH != 0 {
		maxRows++
	}
	maxCols := gtx.Constraints.Max.X / cellW
	if key.cols > 0 && maxCols > key.cols {
		maxCols = key.cols
	}
	displayTop, displayY, displayCount := key.top, key.offset, key.rows
	if maxRows > 0 && displayCount > maxRows+1 {
		displayCount = maxRows + 1
	}

	grid := st.render.cells
	if cap(grid) < maxCols*displayCount {
		grid = make([]TerminalCell, maxCols*displayCount)
	}
	grid = grid[:maxCols*displayCount]
	st.render.cells = grid
	st.parserMu.Lock()
	for y := 0; y < displayCount; y++ {
		row := grid[y*maxCols : (y+1)*maxCols]
		cells := st.virtualRow(displayTop+y, maxCols, key.scrollback, key.alternate)
		for x := range row {
			if x < len(cells) {
				row[x] = inks.shown(terminalCellFromHeadless(cells[x]))
			} else {
				row[x] = TerminalCell{}
			}
		}
	}
	st.parserMu.Unlock()

	if ui.fonts != nil {
		ui.fonts.ensureTerminalFallbacks(th, grid)
	}
	typeface := ui.terminalTypeface()
	draws := 0
	ascii := terminalASCII{
		params: terminalTextParams(gtx, typeface, key.fontSize, cellW, cellH, false),
		yOff:   uitheme.OpticalTextYOffsetPx(gtx, key.face, key.fontSize),
	}
	for y := 0; y < displayCount; y++ {
		row := grid[y*maxCols : (y+1)*maxCols]
		absoluteRow := displayTop + y
		rowY := displayY + y*cellH
		if rowY >= gtx.Constraints.Max.Y || rowY+cellH <= 0 {
			continue
		}
		for x := 0; x < len(row); x++ {
			cell := row[x]
			if th.Shaper != nil && !key.selected && cell.BG == defaultBG && cell.Rune > ' ' && cell.Rune < 127 {
				if n := ascii.drawRun(th.Shaper, gtx, row[x:], image.Pt(x*cellW, rowY), cellW); n > 0 {
					x += n - 1
					draws++
					continue
				}
			}
			rect := image.Rect(x*cellW, rowY, (x+1)*cellW, rowY+cellH)
			if !sameNRGBA(cell.BG, defaultBG) {
				paint.FillShape(gtx.Ops, cell.BG, clip.Rect(rect).Op())
			}
			if key.selected && terminalPointSelected(absoluteRow, x, key.start, key.end) {
				paint.FillShape(gtx.Ops, kit.Colors().Terminal.Selection, clip.Rect(rect).Op())
			}
			if cell.Rune == 0 || cell.Rune == ' ' {
				continue
			}
			glyphW := terminalGlyphCellWidth(row, x, maxCols) * cellW
			if term.DrawBox(gtx, rect.Min, glyphW, cellH, cell.Rune, cell.FG) {
				continue
			}
			draws++
			ui.drawTerminalRune(th, gtx, typeface, rect.Min, glyphW, cellH, cell.Rune, cell.FG, cell.Bold)
		}
		rowEndX := len(row) * cellW
		if rowEndX < gtx.Constraints.Max.X && len(row) > 0 {
			bg := row[len(row)-1].BG
			if !sameNRGBA(bg, defaultBG) {
				paint.FillShape(gtx.Ops, bg, clip.Rect(image.Rect(rowEndX, rowY, gtx.Constraints.Max.X, rowY+cellH)).Op())
			}
		}
	}

	return draws
}

func terminalGlyphCellWidth(row []TerminalCell, x, maxCols int) int {
	if x+1 < len(row) && x+1 < maxCols && row[x+1].Rune == 0 {
		return 2
	}
	return 1
}

func sameNRGBA(a, b color.NRGBA) bool {
	return a.R == b.R && a.G == b.G && a.B == b.B && a.A == b.A
}

func (ui *UI) drawTerminalStatus(th *material.Theme, gtx layout.Context, msg string, cellW, cellH int) {
	if msg == "" || cellW <= 0 || cellH <= 0 {
		return
	}
	maxRunes := gtx.Constraints.Max.X / cellW
	if maxRunes <= 0 {
		return
	}
	y := gtx.Constraints.Max.Y - cellH
	if y < 0 {
		y = 0
	}
	paint.FillShape(gtx.Ops, kit.Colors().Terminal.ErrorBar, clip.Rect(image.Rect(0, y, gtx.Constraints.Max.X, y+cellH)).Op())
	typeface := ui.terminalTypeface()
	x := 0
	for _, r := range msg {
		if x >= maxRunes {
			break
		}
		ui.drawTerminalRune(th, gtx, typeface, image.Pt(x*cellW, y), cellW, cellH, r, kit.Colors().Terminal.Error, false)
		x++
	}
}

func terminalTextParams(gtx layout.Context, typeface font.Typeface, size unit.Sp, cellW, cellH int, bold bool) text.Parameters {
	weight := font.Normal
	if bold {
		weight = font.Bold
	}
	return text.Parameters{
		Font: font.Font{
			Typeface: typeface,
			Weight:   weight,
		},
		PxPerEm:          fixed.I(gtx.Sp(size)),
		MaxLines:         1,
		MaxWidth:         cellW,
		MinWidth:         cellW,
		Locale:           gtx.Locale,
		LineHeight:       fixed.I(cellH),
		LineHeightScale:  1,
		DisableSpaceTrim: true,
	}
}

func (ui *UI) drawTerminalRune(th *material.Theme, gtx layout.Context, typeface font.Typeface, pos image.Point, cellW, cellH int, r rune, fg color.NRGBA, bold bool) {
	if th == nil || th.Shaper == nil || r == 0 {
		return
	}
	size := ui.terminalTextSize()
	yOff := uitheme.OpticalTextYOffsetPx(gtx, ui.terminalBaseTypeface(), size)
	params := terminalTextParams(gtx, typeface, size, cellW, cellH, bold)
	th.Shaper.LayoutString(params, string(r))

	var glyphArray [8]text.Glyph
	glyphs := glyphArray[:0]
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		if g.Flags&text.FlagParagraphBreak != 0 {
			continue
		}
		glyphs = append(glyphs, g)
		if g.Flags&text.FlagLineBreak != 0 || len(glyphs) == cap(glyphs) {
			drawTerminalGlyphs(gtx, th.Shaper, glyphs, pos, yOff, fg)
			glyphs = glyphs[:0]
		}
	}
	if len(glyphs) > 0 {
		drawTerminalGlyphs(gtx, th.Shaper, glyphs, pos, yOff, fg)
	}
}

func drawTerminalGlyphs(gtx layout.Context, shaper *text.Shaper, glyphs []text.Glyph, pos image.Point, yOff int, fg color.NRGBA) {
	if len(glyphs) == 0 {
		return
	}
	lineOff := f32.Pt(float32(pos.X), float32(pos.Y+yOff)).Add(f32.Pt(terminalFixedToFloat(glyphs[0].X), float32(glyphs[0].Y)))
	stack := op.Affine(f32.AffineId().Offset(lineOff)).Push(gtx.Ops)
	path := shaper.Shape(glyphs)
	outline := clip.Outline{Path: path}.Op().Push(gtx.Ops)
	paint.ColorOp{Color: fg}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	outline.Pop()
	if call := shaper.Bitmaps(glyphs); call != (op.CallOp{}) {
		call.Add(gtx.Ops)
	}
	stack.Pop()
}

func terminalFixedToFloat(v fixed.Int26_6) float32 {
	return float32(v) / 64
}

func terminalStartError(err error) string {
	if terminalProcessUnsupported(err) {
		return "terminal PTY is not supported by the selected backend on this platform yet"
	}
	return "terminal start failed: " + err.Error()
}
