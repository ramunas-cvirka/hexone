// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"bytes"
	"errors"
	resources "hexone"
	"hexone/filesys"
	"hexone/fm"
	"hexone/shells"
	"hexone/ui/kit"
	"image"
	"image/color"
	"io"
	"math"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget/material"
	headlessterm "github.com/danielgatis/go-headless-term"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func TestTerminalCtrlCInterruptsEvenWithSelection(t *testing.T) {
	st := newTerminalSession(nil)
	proc := &terminalWriteProcess{}
	st.procMu.Lock()
	st.pty = proc
	st.running = true
	st.procMu.Unlock()
	st.viewMu.Lock()
	st.selectionActive = true
	st.selectionStart = terminalPoint{Row: 0, Col: 0}
	st.selectionEnd = terminalPoint{Row: 0, Col: 1}
	st.viewMu.Unlock()

	gtx, router := testKeyContext()
	gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
	router.Event(key.Filter{Focus: &st.keyTag, Optional: ^key.Modifiers(0)})
	router.Queue(key.Event{Name: "C", State: key.Press, Modifiers: key.ModCtrl})

	if !st.handleInput(gtx) {
		t.Fatal("Ctrl+C should be handled by the terminal")
	}
	if got, want := proc.String(), "\x03"; got != want {
		t.Fatalf("Ctrl+C input=%q want interrupt byte %q", got, want)
	}
}

func TestTerminalCmdCInterruptsWithoutSelectionOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Command+C is a macOS-only terminal shortcut")
	}

	st := newTerminalSession(nil)
	proc := &terminalWriteProcess{}
	st.procMu.Lock()
	st.pty = proc
	st.running = true
	st.procMu.Unlock()

	gtx, router := testKeyContext()
	gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
	router.Event(key.Filter{Focus: &st.keyTag, Optional: ^key.Modifiers(0)})
	router.Queue(key.Event{Name: "C", State: key.Press, Modifiers: key.ModCommand})

	if !st.handleInput(gtx) {
		t.Fatal("Cmd+C should be handled by the terminal")
	}
	if got, want := proc.String(), "\x03"; got != want {
		t.Fatalf("Cmd+C input=%q want interrupt byte %q", got, want)
	}
}

func TestTerminalCtrlFOpenFindDoesNotReachShell(t *testing.T) {
	st := newTerminalSession(nil)
	proc := &terminalWriteProcess{}
	st.procMu.Lock()
	st.pty = proc
	st.running = true
	st.procMu.Unlock()

	gtx, router := testKeyContext()
	gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
	router.Event(key.Filter{Focus: &st.keyTag, Optional: ^key.Modifiers(0)})
	router.Queue(key.Event{Name: "F", State: key.Press, Modifiers: key.ModCtrl})

	if !st.handleInput(gtx) {
		t.Fatal("Ctrl+F should be handled by the terminal")
	}
	if !st.find.open {
		t.Fatal("Ctrl+F should open terminal find")
	}
	if got := proc.String(); got != "" {
		t.Fatalf("Ctrl+F reached shell as %q", got)
	}
}

func TestTerminalHeldHorizontalArrowUsesAcceleratedRepeat(t *testing.T) {
	st := newTerminalSession(nil)
	proc := &terminalWriteProcess{}
	st.procMu.Lock()
	st.pty = proc
	st.running = true
	st.procMu.Unlock()

	start := time.Date(2026, time.June, 29, 12, 0, 0, 0, time.UTC)
	gtx, router := testKeyContext()
	gtx.Now = start
	gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
	anyMods := ^key.Modifiers(0)
	router.Event(
		key.FocusFilter{Target: &st.keyTag},
		key.Filter{Focus: &st.keyTag, Name: key.NameLeftArrow, Optional: anyMods},
	)
	router.Queue(key.Event{Name: key.NameLeftArrow, State: key.Press})

	if !st.handleInput(gtx) {
		t.Fatal("initial Left press should be handled")
	}
	if got, want := proc.String(), "\x1b[D"; got != want {
		t.Fatalf("initial Left input=%q want %q", got, want)
	}
	if !st.keyRepeating(key.NameLeftArrow) {
		t.Fatal("initial Left press should start terminal repeat")
	}

	// Ignore the operating system's own repeat presses; Hexone drives a
	// deterministic accelerated cadence after the initial key-down.
	router.Queue(key.Event{Name: key.NameLeftArrow, State: key.Press})
	st.handleInput(gtx)
	if got, want := proc.String(), "\x1b[D"; got != want {
		t.Fatalf("OS repeat input=%q want unchanged %q", got, want)
	}

	gtx.Now = start.Add(repeatStartDelay - time.Millisecond)
	st.handleInput(gtx)
	if got, want := proc.String(), "\x1b[D"; got != want {
		t.Fatalf("input before repeat delay=%q want %q", got, want)
	}

	gtx.Now = start.Add(repeatStartDelay)
	st.handleInput(gtx)
	if got, want := proc.String(), "\x1b[D\x1b[D"; got != want {
		t.Fatalf("input at repeat delay=%q want %q", got, want)
	}

	gtx.Now = gtx.Now.Add(repeatFast)
	st.handleInput(gtx)
	if got, want := proc.String(), "\x1b[D\x1b[D\x1b[D"; got != want {
		t.Fatalf("accelerated repeat input=%q want %q", got, want)
	}

	router.Queue(key.Event{Name: key.NameLeftArrow, State: key.Release})
	st.handleInput(gtx)
	if st.keyRepeating(key.NameLeftArrow) {
		t.Fatal("Left release should stop terminal repeat")
	}
	gtx.Now = gtx.Now.Add(repeatFast)
	st.handleInput(gtx)
	if got, want := proc.String(), "\x1b[D\x1b[D\x1b[D"; got != want {
		t.Fatalf("input after release=%q want unchanged %q", got, want)
	}
}

func TestTerminalModifiedHorizontalArrowDoesNotStartAcceleratedRepeat(t *testing.T) {
	st := newTerminalSession(nil)
	proc := &terminalWriteProcess{}
	st.procMu.Lock()
	st.pty = proc
	st.running = true
	st.procMu.Unlock()

	gtx, router := testKeyContext()
	gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
	router.Event(key.Filter{
		Focus:    &st.keyTag,
		Name:     key.NameRightArrow,
		Optional: ^key.Modifiers(0),
	})
	router.Queue(key.Event{Name: key.NameRightArrow, State: key.Press, Modifiers: key.ModCtrl})
	st.handleInput(gtx)
	if st.keyRepeating(key.NameRightArrow) {
		t.Fatal("modified Right press should remain under normal terminal handling")
	}
}

func TestTerminalDisabledAcceleratedKeysUsesNormalInput(t *testing.T) {
	cases := []struct {
		name key.Name
		want string
	}{
		{name: key.NameRightArrow, want: "\x1b[C"},
		{name: key.NameDeleteForward, want: "\x1b[3~"},
	}
	for _, tc := range cases {
		t.Run(string(tc.name), func(t *testing.T) {
			st := newTerminalSession(nil)
			proc := &terminalWriteProcess{}
			st.procMu.Lock()
			st.pty = proc
			st.running = true
			st.procMu.Unlock()

			gtx, router := testKeyContext()
			gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
			anyMods := ^key.Modifiers(0)
			router.Event(
				key.FocusFilter{Target: &st.keyTag},
				key.Filter{Focus: &st.keyTag, Name: tc.name, Optional: anyMods},
			)
			router.Queue(key.Event{Name: tc.name, State: key.Press})

			if !st.handleInputWithAcceleratedKeys(gtx, false) {
				t.Fatal("plain press should be handled")
			}
			if got := proc.String(); got != tc.want {
				t.Fatalf("plain input=%q want %q", got, tc.want)
			}
			if st.keyRepeating(tc.name) {
				t.Fatal("disabled accelerated keys should not start terminal repeat")
			}

			router.Queue(key.Event{Name: tc.name, State: key.Press})
			st.handleInputWithAcceleratedKeys(gtx, false)
			if got, want := proc.String(), tc.want+tc.want; got != want {
				t.Fatalf("OS repeat input=%q want %q", got, want)
			}
		})
	}
}

func TestTerminalHeldDeletionKeysUseAcceleratedRepeat(t *testing.T) {
	cases := []struct {
		label string
		name  key.Name
		want  string
	}{
		{label: "Backspace", name: key.NameDeleteBackward, want: "\x7f"},
		{label: "Delete", name: key.NameDeleteForward, want: "\x1b[3~"},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			st := newTerminalSession(nil)
			proc := &terminalWriteProcess{}
			st.procMu.Lock()
			st.pty = proc
			st.running = true
			st.procMu.Unlock()

			start := time.Date(2026, time.June, 29, 12, 0, 0, 0, time.UTC)
			gtx, router := testKeyContext()
			gtx.Now = start
			gtx.Execute(key.FocusCmd{Tag: &st.keyTag})
			router.Event(key.Filter{
				Focus:    &st.keyTag,
				Name:     tc.name,
				Optional: ^key.Modifiers(0),
			})
			router.Queue(key.Event{Name: tc.name, State: key.Press})

			if !st.handleInput(gtx) {
				t.Fatal("initial press should be handled")
			}
			if got := proc.String(); got != tc.want {
				t.Fatalf("initial input=%q want %q", got, tc.want)
			}
			if !st.keyRepeating(tc.name) {
				t.Fatal("initial press should start terminal repeat")
			}

			router.Queue(key.Event{Name: tc.name, State: key.Press})
			st.handleInput(gtx)
			if got := proc.String(); got != tc.want {
				t.Fatalf("OS repeat input=%q want unchanged %q", got, tc.want)
			}

			gtx.Now = start.Add(repeatStartDelay)
			st.handleInput(gtx)
			gtx.Now = gtx.Now.Add(repeatFast)
			st.handleInput(gtx)
			if got, want := proc.String(), tc.want+tc.want+tc.want; got != want {
				t.Fatalf("accelerated input=%q want %q", got, want)
			}

			router.Queue(key.Event{Name: tc.name, State: key.Release})
			st.handleInput(gtx)
			if st.keyRepeating(tc.name) {
				t.Fatal("release should stop terminal repeat")
			}
		})
	}
}

func TestTerminalTracksApplicationCursorMode(t *testing.T) {
	st := newTerminalSession(nil)

	st.writeOutput([]byte("\x1b[?1h"))
	if !st.cursorKeysApplication() {
		t.Fatal("DECCKM set should enable application cursor-key mode")
	}

	st.writeOutput([]byte("\x1b[?1l"))
	if st.cursorKeysApplication() {
		t.Fatal("DECCKM reset should disable application cursor-key mode")
	}
}

func TestTerminalTracksMouseModes(t *testing.T) {
	st := newTerminalSession(nil)

	st.writeOutput([]byte("\x1b[?1000h\x1b[?1006h"))
	modes := st.terminalMouseModes()
	if !modes.Clicks || !modes.SGR || !st.terminalMouseReporting() {
		t.Fatalf("mouse modes after enable=%+v reporting=%v", modes, st.terminalMouseReporting())
	}

	st.writeOutput([]byte("\x1b[?1000l\x1b[?1006l"))
	modes = st.terminalMouseModes()
	if modes.Clicks || modes.SGR || st.terminalMouseReporting() {
		t.Fatalf("mouse modes after disable=%+v reporting=%v", modes, st.terminalMouseReporting())
	}
}

func TestTerminalTracksBracketedPasteMode(t *testing.T) {
	st := newTerminalSession(nil)

	st.writeOutput([]byte("\x1b[?2004h"))
	if !st.bracketedPasteMode() {
		t.Fatal("bracketed paste should be enabled after CSI ? 2004 h")
	}

	st.writeOutput([]byte("\x1b[?2004l"))
	if st.bracketedPasteMode() {
		t.Fatal("bracketed paste should be disabled after CSI ? 2004 l")
	}
}

func TestTerminalShellRuntimeChangeRecreatesOpenTabs(t *testing.T) {
	cfg := fm.DefaultConfig()
	ui := NewUI(cfg)
	firstDir := t.TempDir()
	secondDir := t.TempDir()
	first := newTerminalSession(nil, 9)
	second := newTerminalSession(nil, 15)
	first.startDir = firstDir
	second.startDir = secondDir
	second.setActive(true)
	ui.terminalTabs = terminalTabSet{
		sessions: []*terminalSession{first, second},
		active:   1,
		strip:    kit.Strip{Scroll: 1},
	}
	ui.terminal = second

	cfg.Viewer.Shell = "cmd"
	if !ui.applyTerminalShellRuntime() {
		t.Fatal("shell change should recreate existing terminal tabs")
	}
	if got, want := ui.runtimeTerminalShell, "cmd"; got != want {
		t.Fatalf("runtime shell=%q want %q", got, want)
	}
	if got, want := len(ui.terminalTabs.sessions), 2; got != want {
		t.Fatalf("terminal tab count=%d want %d", got, want)
	}
	if ui.terminalTabs.sessions[0] == first || ui.terminalTabs.sessions[1] == second {
		t.Fatal("terminal sessions were not replaced")
	}
	if !first.closing || !second.closing {
		t.Fatal("old terminal sessions were not closed")
	}
	if got, want := ui.terminalTabs.active, 1; got != want {
		t.Fatalf("active terminal tab=%d want %d", got, want)
	}
	if ui.terminal != ui.terminalTabs.sessions[1] || !ui.terminal.active() {
		t.Fatal("active terminal drawer state was not preserved")
	}
	if !ui.terminal.wantFocus {
		t.Fatal("replacement terminal should reclaim keyboard focus")
	}
	if got, want := ui.terminal.rows, 15; got != want {
		t.Fatalf("replacement rows=%d want %d", got, want)
	}
	if got, want := ui.terminalTabs.sessions[0].pendingDirectory(), firstDir; got != want {
		t.Fatalf("first replacement dir=%q want %q", got, want)
	}
	if got, want := ui.terminalTabs.sessions[1].pendingDirectory(), secondDir; got != want {
		t.Fatalf("second replacement dir=%q want %q", got, want)
	}

	current := ui.terminal
	if ui.applyTerminalShellRuntime() {
		t.Fatal("unchanged shell should not recreate terminal tabs")
	}
	if ui.terminal != current {
		t.Fatal("unchanged shell replaced the active terminal")
	}
}

func TestTerminalClearBufferClearsViewportAndScrollback(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 20)
	st.parserMu.Unlock()
	st.writeOutput([]byte("one\r\ntwo\r\nthree\r\nfour\r\nPS C:\\repo> git st"))
	if st.term.ScrollbackLen() == 0 {
		t.Fatal("test setup did not produce scrollback")
	}
	st.viewMu.Lock()
	st.scrollOffset = 1
	st.selectionActive = true
	st.viewMu.Unlock()

	if !st.clearBuffer() {
		t.Fatal("clearBuffer should report success")
	}
	if got := st.term.ScrollbackLen(); got != 0 {
		t.Fatalf("scrollback length=%d want 0", got)
	}
	if got, want := st.term.LineContent(0), `PS C:\repo> git st`; got != want {
		t.Fatalf("preserved prompt line=%q want %q", got, want)
	}
	for row := 1; row < st.term.Rows(); row++ {
		if got := st.term.LineContent(row); got != "" {
			t.Fatalf("row %d content=%q want empty", row, got)
		}
	}
	if row, col := st.term.CursorPos(); row != 0 || col != len(`PS C:\repo> git st`) {
		t.Fatalf("cursor=(%d,%d) want (0,%d)", row, col, len(`PS C:\repo> git st`))
	}
	st.viewMu.Lock()
	scrollOffset := st.scrollOffset
	selectionActive := st.selectionActive
	st.viewMu.Unlock()
	if scrollOffset != 0 || selectionActive {
		t.Fatalf("scroll offset=%d selection active=%v after clear", scrollOffset, selectionActive)
	}
}

func TestTerminalC1CursorDownDoesNotPrintFinalByte(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 24)
	st.parserMu.Unlock()

	st.writeOutput([]byte("top\r\nmid\x9bBdown"))

	if got := st.term.LineContent(1); strings.Contains(got, "B") {
		t.Fatalf("C1 CSI final byte leaked into line: %q", got)
	}
	if got := st.term.LineContent(2); !strings.Contains(got, "down") {
		t.Fatalf("C1 CSI B did not move cursor down, row2=%q", got)
	}
}

func TestTerminalUTF8EncodedC1CursorDownDoesNotPrintFinalByte(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 24)
	st.parserMu.Unlock()

	st.writeOutput([]byte("top\r\nmid\xc2\x9bBdown"))

	if got := st.term.LineContent(1); strings.Contains(got, "B") {
		t.Fatalf("UTF-8 encoded C1 CSI final byte leaked into line: %q", got)
	}
	if got := st.term.LineContent(2); !strings.Contains(got, "down") {
		t.Fatalf("UTF-8 encoded C1 CSI B did not move cursor down, row2=%q", got)
	}
}

func TestTerminalSplitC1CursorDownDoesNotPrintFinalByte(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 24)
	st.parserMu.Unlock()

	st.writeOutput([]byte("top\r\nmid"))
	st.writeOutput([]byte{0x9b})
	st.writeOutput([]byte("Bdown"))

	if got := st.term.LineContent(1); strings.Contains(got, "B") {
		t.Fatalf("split C1 CSI final byte leaked into line: %q", got)
	}
	if got := st.term.LineContent(2); !strings.Contains(got, "down") {
		t.Fatalf("split C1 CSI B did not move cursor down, row2=%q", got)
	}
}

func TestTerminalC1ProgressRedrawStaysInPlace(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(4, 48)
	st.parserMu.Unlock()

	st.writeOutput([]byte("==> Fetching\r\n" +
		"spinner Bottle pyenv (2.7.2)\r\n" +
		"\x9bA\x9b2K" +
		"done Bottle pyenv (2.7.2)"))

	if got := st.term.LineContent(1); strings.Contains(got, "spinner") || !strings.Contains(got, "done Bottle pyenv") {
		t.Fatalf("progress line was not redrawn in place: %q", got)
	}
	if scrollback := st.term.ScrollbackLen(); scrollback != 0 {
		t.Fatalf("progress redraw should not create scrollback, got %d lines", scrollback)
	}
}

func TestTerminalCursorVisibilityCSI(t *testing.T) {
	st := newTerminalSession(nil)

	st.writeOutput([]byte("\x1b[?25l"))
	st.State.Mu.RLock()
	hidden := !st.State.CursorVisible
	st.State.Mu.RUnlock()
	if !hidden {
		t.Fatal("CSI ?25l should hide the cursor")
	}

	st.writeOutput([]byte("\x1b[?25h"))
	st.State.Mu.RLock()
	visible := st.State.CursorVisible
	st.State.Mu.RUnlock()
	if !visible {
		t.Fatal("CSI ?25h should show the cursor")
	}
}

func TestTerminalCSIPreviousLineUsesFullCount(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(4, 24)
	st.parserMu.Unlock()

	st.writeOutput([]byte("one\r\ntwo\r\nthree\x1b[2Ftop"))

	if got := st.term.LineContent(0); !strings.HasPrefix(got, "top") {
		t.Fatalf("CSI 2 F should move up two rows, row0=%q", got)
	}
	if got := st.term.LineContent(1); strings.HasPrefix(got, "top") {
		t.Fatalf("CSI 2 F only moved up one row, row1=%q", got)
	}
}

func TestTerminalCSINextLineUsesFullCount(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(4, 24)
	st.parserMu.Unlock()

	st.writeOutput([]byte("top\x1b[2Ebottom"))

	if got := st.term.LineContent(2); !strings.HasPrefix(got, "bottom") {
		t.Fatalf("CSI 2 E should move down two rows, row2=%q", got)
	}
	if got := st.term.LineContent(1); strings.HasPrefix(got, "bottom") {
		t.Fatalf("CSI 2 E only moved down one row, row1=%q", got)
	}
}

func TestTerminalScrollRegionIncludesBottomRow(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(24, 24)
	st.parserMu.Unlock()

	var b strings.Builder
	b.WriteString("title")
	for i := 1; i <= 22; i++ {
		b.WriteString("\r\nline")
		b.WriteString(strconv.Itoa(i))
	}
	b.WriteString("\r\nstatus")
	b.WriteString("\x1b[2;23r\x1b[2;1H\x1b[3M")
	st.writeOutput([]byte(b.String()))

	if got := st.term.LineContent(1); !strings.HasPrefix(got, "line4") {
		t.Fatalf("scroll region did not shift from the top, row2=%q", got)
	}
	if got := st.term.LineContent(22); got != "" {
		t.Fatalf("scroll region bottom row should be cleared by delete-lines, row23=%q", got)
	}
	if got := st.term.LineContent(23); !strings.HasPrefix(got, "status") {
		t.Fatalf("delete-lines should not affect row24 outside scroll region, row24=%q", got)
	}
}

func TestTerminalHomebrewCheckmarkLineFitsReportedWidth(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 40)
	st.parserMu.Unlock()

	line := "✔ " + strings.Repeat("x", 36) + "KB"
	st.writeOutput([]byte(line))

	if got := st.term.LineContent(0); !strings.HasSuffix(got, "KB") {
		t.Fatalf("status line should keep trailing KB on row 0: %q", got)
	}
	if got := st.term.LineContent(1); strings.Contains(got, "B") {
		t.Fatalf("status line leaked trailing B to row 1: %q", got)
	}
}

func TestTerminalHomebrewDownloadRowsRedrawInPlace(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(8, 100)
	st.parserMu.Unlock()

	st.writeOutput([]byte("==> Fetching downloads\r\n" +
		"⠋ Bottle pandoc (3.10) Downloading 18.7MB/55.2MB\r\n" +
		"⠋ Cask postman (12.14.5) Downloading 20.0MB/137.4MB\r\n" +
		"⠋ Cask visual-studio-code (1.124.2) Verifying 249.5MB/249.5MB" +
		"\x1b[2F" +
		"⠙ Bottle pandoc (3.10) Downloading 21.4MB/55.2MB\x1b[K\r\n" +
		"✔ Cask postman (12.14.5) Verified 137.4MB/137.4MB\x1b[K\r\n" +
		"✔ Cask visual-studio-code (1.124.2) Verified 249.5MB/249.5MB\x1b[K"))

	for row, want := range map[int]string{
		1: "⠙ Bottle pandoc",
		2: "✔ Cask postman",
		3: "✔ Cask visual-studio-code",
	} {
		if got := st.term.LineContent(row); !strings.HasPrefix(got, want) {
			t.Fatalf("row %d=%q want prefix %q", row, got, want)
		}
	}
	if got := st.term.LineContent(4); strings.Contains(got, "visual-studio-code") {
		t.Fatalf("homebrew redraw leaked into an extra row: %q", got)
	}
}

func TestTerminalPreservesHomebrewStatusGlyphs(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(4, 48)
	st.parserMu.Unlock()

	st.writeOutput([]byte("⠋ Bottle nss\r\n"))
	st.writeOutput([]byte("🍺 /opt/homebrew/Cellar/nss/3.125"))

	if got := st.term.LineContent(0); !strings.HasPrefix(got, "⠋ Bottle") || strings.HasPrefix(got, "B Bottle") {
		t.Fatalf("spinner glyph was not preserved: %q", got)
	}
	if got := st.term.LineContent(1); !strings.HasPrefix(got, "🍺 /opt") {
		t.Fatalf("emoji glyph was not preserved in terminal cells: %q", got)
	}
}

func TestTerminalACSLineDrawingForMCLikeBorders(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(2, 16)
	st.parserMu.Unlock()

	st.writeOutput([]byte("\x1b)0\x0elqqqk\x0f"))

	if got, want := st.term.LineContent(0), "┌───┐"; got != want {
		t.Fatalf("G1 ACS border=%q want %q", got, want)
	}

	st.writeOutput([]byte("\r\n\x1b(0xqqqx\x1b(B"))
	if got, want := st.term.LineContent(1), "│───│"; got != want {
		t.Fatalf("G0 ACS border=%q want %q", got, want)
	}
}

func TestTerminalPreservesMCUTF8BoxDrawing(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 16)
	st.parserMu.Unlock()

	st.writeOutput([]byte("╔══╗\r\n║mc║\r\n╚══╝"))

	for row, want := range []string{"╔══╗", "║mc║", "╚══╝"} {
		if got := st.term.LineContent(row); got != want {
			t.Fatalf("row %d=%q want %q", row, got, want)
		}
		if got := st.term.LineContent(row); strings.ContainsAny(got, "PQ") {
			t.Fatalf("row %d leaked C1 replacement letters: %q", row, got)
		}
	}
}

func TestTerminalEraseLineUsesCurrentBackground(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(1, 8)
	st.parserMu.Unlock()

	st.writeOutput([]byte("\x1b[48;5;250m\x1b[2K"))

	for col := 0; col < 8; col++ {
		cell := st.term.Cell(0, col)
		if cell == nil {
			t.Fatalf("missing cell %d", col)
		}
		assertTerminalCellBGIndex(t, *cell, 250)
	}
}

func TestTerminalEraseCharsAndInsertBlanksUseCurrentBackground(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(1, 8)
	st.parserMu.Unlock()

	st.writeOutput([]byte("abcdefgh\r\x1b[48;5;240m\x1b[2X"))
	for col := 0; col < 2; col++ {
		cell := st.term.Cell(0, col)
		if cell == nil {
			t.Fatalf("missing erased cell %d", col)
		}
		assertTerminalCellBGIndex(t, *cell, 240)
	}

	st.writeOutput([]byte("\r\x1b[48;5;242m\x1b[2@"))
	for col := 0; col < 2; col++ {
		cell := st.term.Cell(0, col)
		if cell == nil {
			t.Fatalf("missing inserted cell %d", col)
		}
		assertTerminalCellBGIndex(t, *cell, 242)
	}
}

func TestTerminalDeleteCharsUsesCurrentBackgroundAtLineEnd(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(1, 8)
	st.parserMu.Unlock()

	st.writeOutput([]byte("abcdefgh\r\x1b[48;5;244m\x1b[2P"))

	for col := 6; col < 8; col++ {
		cell := st.term.Cell(0, col)
		if cell == nil {
			t.Fatalf("missing deleted tail cell %d", col)
		}
		assertTerminalCellBGIndex(t, *cell, 244)
	}
}

func TestTerminalMCStartupUTF8BorderSegment(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(6, 80)
	st.parserMu.Unlock()

	st.writeOutput([]byte("\x1b[?1049h\x1b[1;24r\x1b[4l\x1b[?1h\x1b=\x1b(B\x1b[m\x1b[39m\x1b[49m\x1b[H\x1b[2J" +
		"\x1b[2;79H\x1b[1K \x1b[38;5;250m\x1b[48;5;234m╗\x1b[2;80H" +
		"\x1b]0;mc [ramunas@host]:~/go/src/hexone\x1b\\\x1b>" +
		"\x1b]7;file://host/Users/ramunas/go/src/hexone\x1b\\\r" +
		"╔«═\x1b[38;5;234m\x1b[48;5;250m ~/go/src/hexone \x1b[38;5;250m\x1b[48;5;234m══════════════•[^]»╗"))

	got := ""
	for row := 0; row < st.term.Rows(); row++ {
		line := st.term.LineContent(row)
		if strings.Contains(line, "go/src/hexone") || strings.ContainsAny(line, "PQ") {
			got = line
			break
		}
	}
	if strings.ContainsAny(got, "PQ") {
		t.Fatalf("mc UTF-8 border leaked literal control fallback letters: %q", got)
	}
	if !strings.Contains(got, "╔«═") || !strings.Contains(got, "════════") {
		t.Fatalf("mc UTF-8 border not preserved: %q", got)
	}
}

func assertTerminalCellBGIndex(t *testing.T, cell headlessterm.Cell, index int) {
	t.Helper()
	got := terminalColor(cell.Bg, false)
	palette := headlessterm.DefaultPalette[index]
	want := color.NRGBA{R: palette.R, G: palette.G, B: palette.B, A: palette.A}
	if got != want {
		t.Fatalf("cell bg=%+v want palette[%d]=%+v", got, index, want)
	}
	if cell.Char != ' ' {
		t.Fatalf("cell char=%q want space", cell.Char)
	}
}

func TestTerminalContextMenuPressDoesNotCloseFromTerminalPointer(t *testing.T) {
	st := newTerminalSession(nil)
	gtx, router := testPointerContext()
	registerPointerTag(router, gtx.Ops, &st.pointerTag)
	primePointerFilter(router, &st.pointerTag)

	st.openContextMenu(image.Pt(20, 20), time.Now())
	st.setTerminalMenuGeometry(
		image.Pt(20, 20),
		image.Pt(120, 90),
		[]terminalMenuItemRect{{id: "copy", rect: image.Rect(20, 20, 140, 42)}},
	)
	router.Queue(pointer.Event{
		Kind:     pointer.Press,
		Buttons:  pointer.ButtonPrimary,
		Position: f32.Pt(34, 34),
	})

	if !st.handlePointer(gtx, image.Rect(0, 0, 240, 160), 8, 16) {
		t.Fatal("press inside open menu should be handled")
	}
	st.viewMu.Lock()
	open := st.menuOpen
	st.viewMu.Unlock()
	if !open {
		t.Fatal("terminal pointer handler should not close context menu for menu item clicks")
	}
}

func TestOutsidePointerPressReleasesTerminalFocus(t *testing.T) {
	ui := NewUI(fm.DefaultConfig())
	ui.terminal = newTerminalSession(nil)
	ui.terminal.setActive(true)
	ui.terminal.setPaneMetrics(60, 16)

	gtx, router := testPointerContext()
	gtx.Constraints = layout.Constraints{Max: image.Pt(200, 200)}
	registerPointerTag(router, gtx.Ops, &ui.terminalFocusPointerTag)
	primePointerFilter(router, &ui.terminalFocusPointerTag)
	gtx.Execute(key.FocusCmd{Tag: &ui.terminal.keyTag})
	if !ui.terminalFocused(gtx) {
		t.Fatal("terminal should start focused")
	}
	router.Queue(pointer.Event{
		Kind:     pointer.Press,
		Buttons:  pointer.ButtonPrimary,
		Position: f32.Pt(40, 80),
	})

	if !ui.handleTerminalOutsidePointerFocus(gtx) {
		t.Fatal("outside pointer press should release terminal focus")
	}
	if ui.terminalFocused(gtx) {
		t.Fatal("terminal should lose focus after an outside pointer press")
	}
}

func TestTerminalPointerPressKeepsTerminalFocus(t *testing.T) {
	ui := NewUI(fm.DefaultConfig())
	ui.terminal = newTerminalSession(nil)
	ui.terminal.setActive(true)
	ui.terminal.setPaneMetrics(60, 16)

	gtx, router := testPointerContext()
	gtx.Constraints = layout.Constraints{Max: image.Pt(200, 200)}
	registerPointerTag(router, gtx.Ops, &ui.terminalFocusPointerTag)
	primePointerFilter(router, &ui.terminalFocusPointerTag)
	gtx.Execute(key.FocusCmd{Tag: &ui.terminal.keyTag})
	if !ui.terminalFocused(gtx) {
		t.Fatal("terminal should start focused")
	}
	router.Queue(pointer.Event{
		Kind:     pointer.Press,
		Buttons:  pointer.ButtonPrimary,
		Position: f32.Pt(40, 170),
	})

	if ui.handleTerminalOutsidePointerFocus(gtx) {
		t.Fatal("inside terminal press should not release terminal focus")
	}
	if !ui.terminalFocused(gtx) {
		t.Fatal("terminal should stay focused after a pointer press inside the drawer")
	}
}

func TestTerminalWheelFocusesTerminal(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 12)
	if _, err := st.term.Write([]byte("line0\r\nline1\r\nline2\r\nline3\r\nline4\r\nline5")); err != nil {
		st.parserMu.Unlock()
		t.Fatalf("Write lines: %v", err)
	}
	st.parserMu.Unlock()
	st.snapshot()

	gtx, router := testPointerContext()
	primePointerScrollFilter(router, &st.pointerTag, pointer.ScrollRange{}, pointer.ScrollRange{Min: -terminalScrollRange, Max: terminalScrollRange})
	registerPointerTag(router, gtx.Ops, &st.pointerTag)
	if gtx.Focused(&st.keyTag) {
		t.Fatal("terminal should start unfocused")
	}
	router.Queue(pointer.Event{
		Kind:     pointer.Scroll,
		Scroll:   f32.Pt(0, -1),
		Position: f32.Pt(40, 40),
	})

	if !st.handlePointer(gtx, image.Rect(0, 0, 240, 160), 8, 16) {
		t.Fatal("terminal wheel event should be handled")
	}
	if !gtx.Focused(&st.keyTag) {
		t.Fatal("terminal should focus when wheeled")
	}
}

func TestTerminalMiddleClickPastesClipboardToProcess(t *testing.T) {
	oldRead := readTerminalClipboardText
	readTerminalClipboardText = func() (string, error) {
		return "echo middle", nil
	}
	defer func() {
		readTerminalClipboardText = oldRead
	}()

	st := newTerminalSession(nil)
	proc := &terminalWriteProcess{}
	st.procMu.Lock()
	st.pty = proc
	st.running = true
	st.procMu.Unlock()

	gtx, router := testPointerContext()
	registerPointerTag(router, gtx.Ops, &st.pointerTag)
	primePointerFilter(router, &st.pointerTag)
	router.Queue(pointer.Event{
		Kind:     pointer.Press,
		Buttons:  pointer.ButtonTertiary,
		Position: f32.Pt(40, 40),
	})

	if !st.handlePointer(gtx, image.Rect(0, 0, 240, 160), 8, 16) {
		t.Fatal("middle click should be handled")
	}
	if got, want := proc.String(), "echo middle"; got != want {
		t.Fatalf("middle click pasted bytes=%q want %q", got, want)
	}
}

func TestTerminalMiddleClickPrefersSelectionWithoutChangingClipboard(t *testing.T) {
	oldRead := readTerminalClipboardText
	readTerminalClipboardText = func() (string, error) {
		t.Fatal("middle click must not read the clipboard while terminal text is selected")
		return "clipboard text", nil
	}
	defer func() {
		readTerminalClipboardText = oldRead
	}()

	st := newTerminalSession(nil)
	st.writeOutput([]byte("selected text"))
	st.viewMu.Lock()
	st.selectionActive = true
	st.selectionStart = terminalPoint{Row: 0, Col: 0}
	st.selectionEnd = terminalPoint{Row: 0, Col: 7}
	st.viewMu.Unlock()
	proc := &terminalWriteProcess{}
	st.procMu.Lock()
	st.pty = proc
	st.running = true
	st.procMu.Unlock()

	gtx, router := testPointerContext()
	registerPointerTag(router, gtx.Ops, &st.pointerTag)
	primePointerFilter(router, &st.pointerTag)
	router.Queue(pointer.Event{
		Kind:     pointer.Press,
		Buttons:  pointer.ButtonTertiary,
		Position: f32.Pt(40, 40),
	})

	if !st.handlePointer(gtx, image.Rect(0, 0, 240, 160), 8, 16) {
		t.Fatal("middle click should be handled")
	}
	if got, want := proc.String(), "selected"; got != want {
		t.Fatalf("middle click pasted bytes=%q want %q", got, want)
	}
	if !st.hasActiveSelection() {
		t.Fatal("middle-click paste should preserve the terminal selection")
	}
}

func TestTerminalMiddleClickFallsBackToClipboardForStaleSelection(t *testing.T) {
	oldRead := readTerminalClipboardText
	readTerminalClipboardText = func() (string, error) {
		return "clipboard fallback", nil
	}
	defer func() {
		readTerminalClipboardText = oldRead
	}()

	st := newTerminalSession(nil)
	st.writeOutput([]byte("visible text"))
	st.viewMu.Lock()
	st.selectionActive = true
	st.selectionStart = terminalPoint{Row: 100, Col: 0}
	st.selectionEnd = terminalPoint{Row: 100, Col: 5}
	st.viewMu.Unlock()
	proc := &terminalWriteProcess{}
	st.procMu.Lock()
	st.pty = proc
	st.running = true
	st.procMu.Unlock()

	gtx, router := testPointerContext()
	registerPointerTag(router, gtx.Ops, &st.pointerTag)
	primePointerFilter(router, &st.pointerTag)
	router.Queue(pointer.Event{
		Kind:     pointer.Press,
		Buttons:  pointer.ButtonTertiary,
		Position: f32.Pt(40, 40),
	})

	if !st.handlePointer(gtx, image.Rect(0, 0, 240, 160), 8, 16) {
		t.Fatal("middle click should be handled")
	}
	if got, want := proc.String(), "clipboard fallback"; got != want {
		t.Fatalf("middle click pasted bytes=%q want %q", got, want)
	}
}

func TestTerminalMiddleClickPastesClipboardWhenMouseReportingEnabled(t *testing.T) {
	oldRead := readTerminalClipboardText
	readTerminalClipboardText = func() (string, error) {
		return "paste-not-report", nil
	}
	defer func() {
		readTerminalClipboardText = oldRead
	}()

	st := newTerminalSession(nil)
	st.writeOutput([]byte("\x1b[?1000h\x1b[?1006h"))
	proc := &terminalWriteProcess{}
	st.procMu.Lock()
	st.pty = proc
	st.running = true
	st.procMu.Unlock()

	gtx, router := testPointerContext()
	registerPointerTag(router, gtx.Ops, &st.pointerTag)
	primePointerFilter(router, &st.pointerTag)
	router.Queue(pointer.Event{
		Kind:     pointer.Press,
		Buttons:  pointer.ButtonTertiary,
		Position: f32.Pt(20, 20),
	})

	if !st.handlePointer(gtx, image.Rect(0, 0, 240, 160), 8, 16) {
		t.Fatal("middle click paste should be handled")
	}
	if got, want := proc.String(), "paste-not-report"; got != want {
		t.Fatalf("middle click pasted bytes=%q want %q", got, want)
	}
}

func TestTerminalPrimaryDoubleClickSelectsShellToken(t *testing.T) {
	st := newTerminalSession(nil)
	st.writeOutput([]byte("open ~/src/hexone/path-1.2 and user@host:22"))

	gtx, router := testPointerContext()
	gtx.Now = time.Date(2026, time.March, 13, 12, 0, 0, 0, time.UTC)
	registerPointerTag(router, gtx.Ops, &st.pointerTag)
	primePointerFilter(router, &st.pointerTag)
	pos := f32.Pt(float32(10*8+1), float32(8))
	router.Queue(pointer.Event{
		Kind:     pointer.Press,
		Buttons:  pointer.ButtonPrimary,
		Position: pos,
	})
	router.Queue(pointer.Event{
		Kind:     pointer.Press,
		Buttons:  pointer.ButtonPrimary,
		Position: pos,
	})

	if !st.handlePointer(gtx, image.Rect(0, 0, 240, 160), 8, 16) {
		t.Fatal("double click should be handled")
	}
	if got, want := st.selectedText(false), "~/src/hexone/path-1.2"; got != want {
		t.Fatalf("double-click selected text=%q want %q", got, want)
	}
}

func TestTerminalContextMenuIncludesPaste(t *testing.T) {
	ui := &UI{}
	st := newTerminalSession(nil)

	items := ui.terminalContextMenuItems(st)
	for _, item := range items {
		if item.id == "paste" && item.label == "Paste" && item.click == &st.menuPaste {
			return
		}
	}
	t.Fatalf("terminal context menu missing Paste item: %+v", items)
}

func TestTerminalContextMenuPaneLabels(t *testing.T) {
	ui := &UI{}
	st := newTerminalSession(nil)

	items := ui.terminalContextMenuItems(st)
	want := map[string]string{
		"go-pane-1":  "cd to Left Pane",
		"go-pane-2":  "cd to Right Pane",
		"set-pane-1": "Set Left Pane to Terminal Dir",
		"set-pane-2": "Set Right Pane to Terminal Dir",
	}
	for id, label := range want {
		found := false
		for _, item := range items {
			if item.id == id {
				found = true
				if item.label != label {
					t.Fatalf("%s label=%q want %q", id, item.label, label)
				}
				break
			}
		}
		if !found {
			t.Fatalf("missing terminal context menu item %s", id)
		}
	}
}

func TestSetPaneDirToTerminalOSC7RemoteDir(t *testing.T) {
	oldReadDir := readDirSFTPFunc
	oldOpen := openSSHClientsFunc
	oldCloseSFTP := closeSFTPClientFunc
	oldCloseSSH := closeSSHClientFunc
	t.Cleanup(func() {
		readDirSFTPFunc = oldReadDir
		openSSHClientsFunc = oldOpen
		closeSFTPClientFunc = oldCloseSFTP
		closeSSHClientFunc = oldCloseSSH
	})

	closeSFTPClientFunc = func(*sftp.Client) {}
	closeSSHClientFunc = func(*ssh.Client) {}

	cfg := fm.DefaultConfig()
	cfg.SSH.Setups = []fm.SSHSetup{
		{Host: "srv.test", Port: 2222, User: "alice", Password: "secret"},
	}
	ui := &UI{
		fmCfg: cfg,
		filePanes: []*filePaneState{
			newFilePaneState(t.TempDir(), cfg),
		},
		terminal: newTerminalSession(nil),
	}

	remoteClient := new(sftp.Client)
	openSSHClientsFunc = func(got fm.SSHSetup) (sshClientBundle, error) {
		if got.Host != "srv.test" || got.Port != 2222 || got.User != "alice" {
			t.Fatalf("unexpected terminal SSH setup: %+v", got)
		}
		return sshClientBundle{
			sshClient: new(ssh.Client),
			sftpBase:  new(ssh.Client),
			sftp:      remoteClient,
		}, nil
	}
	readDirSFTPFunc = func(client *sftp.Client, dir string) (filesys.Listing, error) {
		if client != remoteClient {
			t.Fatalf("unexpected readDir client %p", client)
		}
		if dir != "/var/log/app" {
			t.Fatalf("readDir dir=%q want /var/log/app", dir)
		}
		return filesys.Listing{Dir: dir}, nil
	}

	ui.terminal.writeOutput([]byte("\x1b]7;file://alice@srv.test:2222/var/log/app\x07"))
	if !ui.setPaneDirToTerminalDir(0, time.Now()) {
		t.Fatal("setPaneDirToTerminalDir returned false")
	}
	pane := ui.filePanes[0]
	if pane == nil || pane.remote == nil {
		t.Fatal("pane should be connected to terminal SSH host")
	}
	if pane.dir != "/var/log/app" {
		t.Fatalf("pane dir=%q want /var/log/app", pane.dir)
	}
}

func TestSetPaneDirToTerminalOSC7RemoteDirUsesActiveSSHCommandTarget(t *testing.T) {
	oldReadDir := readDirSFTPFunc
	oldOpen := openSSHClientsFunc
	oldCloseSFTP := closeSFTPClientFunc
	oldCloseSSH := closeSSHClientFunc
	oldSSHTarget := terminalProcessSSHTarget
	t.Cleanup(func() {
		readDirSFTPFunc = oldReadDir
		openSSHClientsFunc = oldOpen
		closeSFTPClientFunc = oldCloseSFTP
		closeSSHClientFunc = oldCloseSSH
		terminalProcessSSHTarget = oldSSHTarget
	})

	closeSFTPClientFunc = func(*sftp.Client) {}
	closeSSHClientFunc = func(*ssh.Client) {}
	terminalProcessSSHTarget = func(pid int) (shells.SSHTarget, bool) {
		if pid != 1 {
			t.Fatalf("unexpected terminal pid %d", pid)
		}
		return shells.SSHTarget{User: "root", Host: "157.180.68.247", Port: 22}, true
	}

	cfg := fm.DefaultConfig()
	cfg.SSH.Setups = []fm.SSHSetup{
		{Host: "157.180.68.247", Port: 22, User: "root", Password: "secret"},
	}
	st := newTerminalSession(nil)
	st.procMu.Lock()
	st.pty = &terminalWriteProcess{}
	st.running = true
	st.procMu.Unlock()
	ui := &UI{
		fmCfg: cfg,
		filePanes: []*filePaneState{
			newFilePaneState(t.TempDir(), cfg),
		},
		terminal: st,
	}

	remoteClient := new(sftp.Client)
	openSSHClientsFunc = func(got fm.SSHSetup) (sshClientBundle, error) {
		if got.Host != "157.180.68.247" || got.Port != 22 || got.User != "root" {
			t.Fatalf("unexpected terminal SSH setup: %+v", got)
		}
		return sshClientBundle{
			sshClient: new(ssh.Client),
			sftpBase:  new(ssh.Client),
			sftp:      remoteClient,
		}, nil
	}
	readDirSFTPFunc = func(client *sftp.Client, dir string) (filesys.Listing, error) {
		if client != remoteClient {
			t.Fatalf("unexpected readDir client %p", client)
		}
		if dir != "/opt/gpstrack" {
			t.Fatalf("readDir dir=%q want /opt/gpstrack", dir)
		}
		return filesys.Listing{Dir: dir}, nil
	}

	ui.terminal.writeOutput([]byte("\x1b]7;file://rocky-8gb-hel1-6/opt/gpstrack\x07"))
	if !ui.setPaneDirToTerminalDir(0, time.Now()) {
		t.Fatal("setPaneDirToTerminalDir returned false")
	}
	if pane := ui.filePanes[0]; pane == nil || pane.remote == nil || pane.dir != "/opt/gpstrack" {
		t.Fatalf("pane not connected to OSC7 remote dir: %+v", pane)
	}
}

func TestSetPaneDirToTerminalOSC7RemoteDirReportsOpenSSHConfigFailure(t *testing.T) {
	oldResolve := resolveOpenSSHConnectionSpecFunc
	t.Cleanup(func() {
		resolveOpenSSHConnectionSpecFunc = oldResolve
	})
	resolveOpenSSHConnectionSpecFunc = func(shells.SSHTarget) (sshConnectionSpec, error) {
		return sshConnectionSpec{}, errors.New("ssh executable unavailable")
	}

	cfg := fm.DefaultConfig()
	ui := &UI{
		fmCfg: cfg,
		filePanes: []*filePaneState{
			newFilePaneState(t.TempDir(), cfg),
		},
		terminal: newTerminalSession(nil),
	}

	ui.terminal.writeOutput([]byte("\x1b]7;file://srv.test/var/log/app\x07"))
	if ui.setPaneDirToTerminalDir(0, time.Now()) {
		t.Fatal("setPaneDirToTerminalDir should fail when OpenSSH config resolution fails")
	}
	if pane := ui.filePanes[0]; pane == nil || pane.remote != nil {
		t.Fatalf("pane should remain local, pane=%+v", pane)
	}
}

func TestSetPaneDirToTerminalOSC7RemoteDirUsesTrackedSSHWithoutSetup(t *testing.T) {
	oldReadDir := readDirSFTPFunc
	oldResolve := resolveOpenSSHConnectionSpecFunc
	oldOpenSpec := openSSHConnectionSpecFunc
	oldCloseSFTP := closeSFTPClientFunc
	oldCloseSSH := closeSSHClientFunc
	t.Cleanup(func() {
		readDirSFTPFunc = oldReadDir
		resolveOpenSSHConnectionSpecFunc = oldResolve
		openSSHConnectionSpecFunc = oldOpenSpec
		closeSFTPClientFunc = oldCloseSFTP
		closeSSHClientFunc = oldCloseSSH
	})
	closeSFTPClientFunc = func(*sftp.Client) {}
	closeSSHClientFunc = func(*ssh.Client) {}

	cfg := fm.DefaultConfig()
	st := newTerminalSession(nil)
	st.trackCommandInput([]byte("ssh production\r"))
	ui := &UI{
		fmCfg: cfg,
		filePanes: []*filePaneState{
			newFilePaneState(t.TempDir(), cfg),
		},
		terminal: st,
	}
	remoteClient := new(sftp.Client)
	resolveOpenSSHConnectionSpecFunc = func(target shells.SSHTarget) (sshConnectionSpec, error) {
		if target.Host != "production" {
			t.Fatalf("tracked target=%+v want production alias", target)
		}
		return sshConnectionSpec{
			setup:     fm.SSHSetup{Host: "production", Port: 22, User: "deploy"},
			dialHost:  "srv.test",
			transient: true,
		}, nil
	}
	openSSHConnectionSpecFunc = func(spec sshConnectionSpec) (sshClientBundle, error) {
		if spec.dialHost != "srv.test" {
			t.Fatalf("dial host=%q want srv.test", spec.dialHost)
		}
		return sshClientBundle{sshClient: new(ssh.Client), sftpBase: new(ssh.Client), sftp: remoteClient}, nil
	}
	readDirSFTPFunc = func(client *sftp.Client, dir string) (filesys.Listing, error) {
		if client != remoteClient || dir != "/var/log/app" {
			t.Fatalf("readDir client=%p dir=%q", client, dir)
		}
		return filesys.Listing{Dir: dir}, nil
	}

	st.writeOutput([]byte("\x1b]7;file://actual-host/var/log/app\x07"))
	if !ui.setPaneDirToTerminalDir(0, time.Now()) {
		t.Fatal("setPaneDirToTerminalDir returned false")
	}
	if pane := ui.filePanes[0]; pane.remote == nil || pane.dir != "/var/log/app" {
		t.Fatalf("pane not connected through transient SSH spec: %+v", pane)
	}
}

func TestTerminalRemoteSyncActivatesExistingServerTab(t *testing.T) {
	oldReadDir := readDirSFTPFunc
	oldResolve := resolveOpenSSHConnectionSpecFunc
	t.Cleanup(func() {
		readDirSFTPFunc = oldReadDir
		resolveOpenSSHConnectionSpecFunc = oldResolve
	})
	resolveOpenSSHConnectionSpecFunc = func(shells.SSHTarget) (sshConnectionSpec, error) {
		t.Fatal("existing matching tab should not resolve or open another SSH connection")
		return sshConnectionSpec{}, nil
	}

	cfg := fm.DefaultConfig()
	client := new(sftp.Client)
	remoteTab := newFilePaneState("/old", cfg)
	remoteTab.remote = &paneSSHSession{
		setup: fm.SSHSetup{Host: "srv.test", Port: 22, User: "root"},
		conn:  newSharedSSHConn(sshClientBundle{sftp: client}),
	}
	remoteTab.dir = "/old"
	localTab := newFilePaneState(t.TempDir(), cfg)
	ui := &UI{
		fmCfg:        cfg,
		filePanes:    []*filePaneState{localTab},
		filePaneTabs: []filePaneTabSet{{tabs: []*filePaneState{remoteTab, localTab}, active: 1}},
	}
	readDirSFTPFunc = func(got *sftp.Client, dir string) (filesys.Listing, error) {
		if got != client || dir != "/var/log" {
			t.Fatalf("readDir client=%p dir=%q", got, dir)
		}
		return filesys.Listing{Dir: dir}, nil
	}

	loc := shells.Location{Host: "srv.test", User: "root", Port: 22, HasPort: true, Dir: "/var/log"}
	target := shells.SSHTarget{Host: "srv.test", User: "root", Port: 22}
	if !ui.setPaneDirToTerminalRemoteDirForTarget(0, loc, target, time.Now()) {
		t.Fatal("remote sync failed")
	}
	if got := len(ui.filePaneTabs[0].tabs); got != 2 {
		t.Fatalf("tabs=%d want existing two tabs", got)
	}
	if ui.filePaneTabs[0].active != 0 || ui.filePanes[0] != remoteTab {
		t.Fatal("matching remote tab was not activated")
	}
	if remoteTab.dir != "/var/log" || localTab.remote != nil {
		t.Fatalf("remote dir=%q local remote=%v", remoteTab.dir, localTab.remote)
	}
}

func TestTerminalRemoteSyncCreatesTabWithoutReplacingDifferentServer(t *testing.T) {
	oldReadDir := readDirSFTPFunc
	oldOpen := openSSHClientsFunc
	oldCloseSFTP := closeSFTPClientFunc
	oldCloseSSH := closeSSHClientFunc
	t.Cleanup(func() {
		readDirSFTPFunc = oldReadDir
		openSSHClientsFunc = oldOpen
		closeSFTPClientFunc = oldCloseSFTP
		closeSSHClientFunc = oldCloseSSH
	})

	cfg := fm.DefaultConfig()
	targetSetup := fm.SSHSetup{Host: "server-a.test", Port: 22, User: "root", Password: "secret"}
	cfg.SSH.Setups = []fm.SSHSetup{targetSetup}
	oldClient := new(sftp.Client)
	newClient := new(sftp.Client)
	oldTab := newFilePaneState("/srv/old", cfg)
	oldTab.remote = &paneSSHSession{
		setup: fm.SSHSetup{Host: "server-b.test", Port: 22, User: "root"},
		conn:  newSharedSSHConn(sshClientBundle{sftp: oldClient}),
	}
	oldTab.dir = "/srv/old"
	ui := &UI{
		fmCfg:        cfg,
		filePanes:    []*filePaneState{oldTab},
		filePaneTabs: []filePaneTabSet{{tabs: []*filePaneState{oldTab}, active: 0}},
	}
	closedOld := 0
	closeSFTPClientFunc = func(client *sftp.Client) {
		if client == oldClient {
			closedOld++
		}
	}
	closeSSHClientFunc = func(*ssh.Client) {}
	openSSHClientsFunc = func(got fm.SSHSetup) (sshClientBundle, error) {
		if !sameSSHRemoteTarget(got, targetSetup) {
			t.Fatalf("unexpected setup: %+v", got)
		}
		return sshClientBundle{sftp: newClient}, nil
	}
	oldReads := 0
	readDirSFTPFunc = func(client *sftp.Client, dir string) (filesys.Listing, error) {
		switch client {
		case oldClient:
			oldReads++
			if dir != "/srv/old" {
				t.Fatalf("old tab read dir=%q", dir)
			}
		case newClient:
			if dir != "/opt/app" {
				t.Fatalf("new tab read dir=%q", dir)
			}
		default:
			t.Fatalf("unexpected client %p", client)
		}
		return filesys.Listing{Dir: dir}, nil
	}

	loc := shells.Location{Host: targetSetup.Host, User: targetSetup.User, Port: 22, HasPort: true, Dir: "/opt/app"}
	target := shells.SSHTarget{Host: targetSetup.Host, User: targetSetup.User, Port: 22}
	if !ui.setPaneDirToTerminalRemoteDirForTarget(0, loc, target, time.Now()) {
		t.Fatal("remote sync failed")
	}
	set := &ui.filePaneTabs[0]
	if len(set.tabs) != 2 || set.active != 1 {
		t.Fatalf("tabs=%d active=%d want new active tab", len(set.tabs), set.active)
	}
	if set.tabs[0] != oldTab || oldTab.remote == nil || oldTab.dir != "/srv/old" {
		t.Fatal("previous server tab was replaced")
	}
	newTab := set.tabs[1]
	if ui.filePanes[0] != newTab || newTab.remote == nil || newTab.dir != "/opt/app" {
		t.Fatalf("new server tab not active and synced: %+v", newTab)
	}
	if closedOld != 0 {
		t.Fatalf("previous server connection closed %d times", closedOld)
	}
	if oldReads != 0 {
		t.Fatalf("remote sync redundantly reloaded previous server %d times", oldReads)
	}
}

func TestTerminalRemoteSyncRemovesNewTabWhenConnectionFails(t *testing.T) {
	oldOpen := openSSHClientsFunc
	t.Cleanup(func() { openSSHClientsFunc = oldOpen })
	openSSHClientsFunc = func(fm.SSHSetup) (sshClientBundle, error) {
		return sshClientBundle{}, errors.New("connection refused")
	}

	cfg := fm.DefaultConfig()
	setup := fm.SSHSetup{Host: "server-a.test", Port: 22, User: "root", Password: "secret"}
	cfg.SSH.Setups = []fm.SSHSetup{setup}
	localTab := newFilePaneState(t.TempDir(), cfg)
	ui := &UI{
		fmCfg:        cfg,
		filePanes:    []*filePaneState{localTab},
		filePaneTabs: []filePaneTabSet{{tabs: []*filePaneState{localTab}, active: 0}},
	}
	loc := shells.Location{Host: setup.Host, User: setup.User, Port: 22, HasPort: true, Dir: "/opt/app"}
	target := shells.SSHTarget{Host: setup.Host, User: setup.User, Port: 22}
	if ui.setPaneDirToTerminalRemoteDirForTarget(0, loc, target, time.Now()) {
		t.Fatal("failed remote sync should return false")
	}
	if len(ui.filePaneTabs[0].tabs) != 1 || ui.filePaneTabs[0].tabs[0] != localTab || ui.filePanes[0] != localTab {
		t.Fatalf("failed sync left an extra tab: %+v", ui.filePaneTabs[0])
	}
	if !strings.Contains(localTab.noticeText, "connection refused") {
		t.Fatalf("notice=%q", localTab.noticeText)
	}
}

func TestSetPaneDirToTerminalSSHWithoutRemoteOSC7InjectsProbe(t *testing.T) {
	oldSSHTarget := terminalProcessSSHTarget
	t.Cleanup(func() {
		terminalProcessSSHTarget = oldSSHTarget
	})
	terminalProcessSSHTarget = func(pid int) (shells.SSHTarget, bool) {
		return shells.SSHTarget{User: "root", Host: "157.180.68.247", Port: 22}, true
	}

	localDir := t.TempDir()
	cfg := fm.DefaultConfig()
	st := newTerminalSession(nil)
	st.writeOutput([]byte("\x1b]7;file://localhost" + localDir + "\x07"))
	proc := &terminalWriteProcess{}
	st.procMu.Lock()
	st.pty = proc
	st.running = true
	st.procMu.Unlock()
	ui := &UI{
		fmCfg: cfg,
		filePanes: []*filePaneState{
			newFilePaneState(t.TempDir(), cfg),
		},
		terminal: st,
	}

	now := time.Unix(123, 456)
	if !ui.setPaneDirToTerminalDir(0, now) {
		t.Fatal("active SSH without remote OSC7 should start a dir probe")
	}
	if pane := ui.filePanes[0]; pane == nil || pane.dir == localDir {
		t.Fatalf("pane should not move to local OSC7 dir, pane=%+v", pane)
	}
	if ui.terminalDirProbe == nil {
		t.Fatal("terminal dir probe was not recorded")
	}
	want := shells.ProbeCommand(ui.terminalDirProbe.host)
	if got := proc.String(); got != want {
		t.Fatalf("probe command=%q want %q", got, want)
	}
}

func TestTerminalDirProbeResultConnectsPane(t *testing.T) {
	oldSSHTarget := terminalProcessSSHTarget
	oldReadDir := readDirSFTPFunc
	oldOpen := openSSHClientsFunc
	t.Cleanup(func() {
		terminalProcessSSHTarget = oldSSHTarget
		readDirSFTPFunc = oldReadDir
		openSSHClientsFunc = oldOpen
	})
	target := shells.SSHTarget{User: "root", Host: "157.180.68.247", Port: 22}
	terminalProcessSSHTarget = func(int) (shells.SSHTarget, bool) { return target, true }

	cfg := fm.DefaultConfig()
	cfg.SSH.Setups = []fm.SSHSetup{{Host: target.Host, Port: target.Port, User: target.User, Password: "secret"}}
	st := newTerminalSession(nil)
	proc := &terminalWriteProcess{}
	st.procMu.Lock()
	st.pty = proc
	st.running = true
	st.procMu.Unlock()
	pane := newFilePaneState(t.TempDir(), cfg)
	ui := &UI{fmCfg: cfg, filePanes: []*filePaneState{pane}, terminal: st}
	client := new(sftp.Client)
	openSSHClientsFunc = func(got fm.SSHSetup) (sshClientBundle, error) {
		if got.Host != target.Host || got.Port != target.Port || got.User != target.User {
			t.Fatalf("unexpected setup: %+v", got)
		}
		return sshClientBundle{sshClient: new(ssh.Client), sftpBase: new(ssh.Client), sftp: client}, nil
	}
	readDirSFTPFunc = func(got *sftp.Client, dir string) (filesys.Listing, error) {
		if got != client || dir != "/var/log/app#one?raw%dir" {
			t.Fatalf("readDir client=%p dir=%q", got, dir)
		}
		return filesys.Listing{Dir: dir}, nil
	}

	now := time.Unix(123, 456)
	if !ui.setPaneDirToTerminalDir(0, now) || ui.terminalDirProbe == nil {
		t.Fatal("terminal dir probe did not start")
	}
	host := ui.terminalDirProbe.host
	st.writeOutput([]byte("\x1b]7;file://" + host + "/var/log/app#one?raw%dir\x07"))
	gtx := testPathLayoutContext()
	gtx.Now = now.Add(time.Millisecond)
	ui.pumpTerminalDirProbe(gtx)

	if ui.terminalDirProbe != nil {
		t.Fatal("terminal dir probe was not cleared")
	}
	if len(ui.filePaneTabs) != 1 || len(ui.filePaneTabs[0].tabs) != 2 {
		t.Fatalf("remote sync tabs=%+v want preserved local tab plus remote tab", ui.filePaneTabs)
	}
	if pane.remote != nil {
		t.Fatal("original local tab should remain unchanged")
	}
	synced := ui.filePanes[0]
	if synced == pane || synced.remote == nil || synced.dir != "/var/log/app#one?raw%dir" {
		t.Fatalf("active tab not connected to probed dir: %+v", synced)
	}
}

func TestTerminalDirProbeDoesNotOverwriteDraft(t *testing.T) {
	cfg := fm.DefaultConfig()
	st := newTerminalSession(nil)
	st.trackCommandInput([]byte("echo pending"))
	proc := &terminalWriteProcess{}
	st.procMu.Lock()
	st.pty = proc
	st.running = true
	st.procMu.Unlock()
	pane := newFilePaneState(t.TempDir(), cfg)
	ui := &UI{fmCfg: cfg, filePanes: []*filePaneState{pane}, terminal: st}

	if ui.startTerminalDirProbe(0, shells.SSHTarget{Host: "srv.test", User: "root", Port: 22}, time.Now()) {
		t.Fatal("probe should not overwrite a partially typed command")
	}
	if got := proc.String(); got != "" {
		t.Fatalf("unexpected injected command=%q", got)
	}
	if got := pane.noticeText; got != "clear the current terminal command before syncing its dir" {
		t.Fatalf("notice=%q", got)
	}
}

func TestTerminalDirProbeTimesOut(t *testing.T) {
	cfg := fm.DefaultConfig()
	pane := newFilePaneState(t.TempDir(), cfg)
	base := time.Unix(123, 0)
	ui := &UI{
		fmCfg:     cfg,
		filePanes: []*filePaneState{pane},
		terminalDirProbe: &terminalDirProbeState{
			session:  newTerminalSession(nil),
			pane:     0,
			host:     "hexone-probe-timeout.invalid",
			deadline: base,
		},
	}
	gtx := testPathLayoutContext()
	gtx.Now = base
	ui.pumpTerminalDirProbe(gtx)

	if ui.terminalDirProbe != nil {
		t.Fatal("timed-out probe was not cleared")
	}
	if got := pane.noticeText; got != "terminal SSH dir query timed out; run it from a shell prompt" {
		t.Fatalf("notice=%q", got)
	}
}

func TestTerminalCellFromHeadlessMapsStyle(t *testing.T) {
	src := headlessterm.Cell{
		Char: 'X',
		Fg:   color.RGBA{R: 10, G: 20, B: 30, A: 255},
		Bg:   color.RGBA{R: 40, G: 50, B: 60, A: 255},
	}
	src.SetFlag(headlessterm.CellFlagBold)
	src.SetFlag(headlessterm.CellFlagReverse)

	got := terminalCellFromHeadless(src)
	if got.Rune != 'X' {
		t.Fatalf("Rune=%q want X", got.Rune)
	}
	if !got.Bold {
		t.Fatal("Bold=false want true")
	}
	if got.FG != (color.NRGBA{R: 40, G: 50, B: 60, A: 255}) {
		t.Fatalf("FG=%v want reversed background", got.FG)
	}
	if got.BG != (color.NRGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Fatalf("BG=%v want reversed foreground", got.BG)
	}
}

func TestTerminalParserPreservesPromptGlyphs(t *testing.T) {
	st := newTerminalSession(nil)
	prompt := "~ \uf023 \u276f \u279c \ue0b0"

	st.parserMu.Lock()
	if _, err := st.term.Write([]byte(prompt)); err != nil {
		st.parserMu.Unlock()
		t.Fatalf("Write prompt glyphs: %v", err)
	}
	st.parserMu.Unlock()
	st.snapshot()

	st.parserMu.Lock()
	defer st.parserMu.Unlock()
	gotRunes := make([]rune, 0, len([]rune(prompt)))
	for _, raw := range st.virtualRow(0, st.term.Cols(), 0, false) {
		cell := terminalCellFromHeadless(raw)
		if cell.Rune == 0 {
			continue
		}
		gotRunes = append(gotRunes, cell.Rune)
		if len(gotRunes) == len([]rune(prompt)) {
			break
		}
	}
	if len(gotRunes) != len([]rune(prompt)) {
		t.Fatalf("visible rune count=%d want %d (%q)", len(gotRunes), len([]rune(prompt)), string(gotRunes))
	}
	for i, r := range []rune(prompt) {
		got := gotRunes[i]
		if got != r {
			t.Fatalf("visible rune %d=%U want %U", i, got, r)
		}
	}
}

func TestTerminalGlyphCellWidthUsesWideSpacer(t *testing.T) {
	row := []TerminalCell{{Rune: '\u276f'}, {Rune: 0}, {Rune: 'x'}}
	if got := terminalGlyphCellWidth(row, 0, len(row)); got != 2 {
		t.Fatalf("wide glyph cell width=%d want 2", got)
	}
	if got := terminalGlyphCellWidth(row, 2, len(row)); got != 1 {
		t.Fatalf("normal glyph cell width=%d want 1", got)
	}
	if got := terminalGlyphCellWidth(row, 0, 1); got != 1 {
		t.Fatalf("clipped glyph cell width=%d want 1", got)
	}
}

func TestTerminalScrollOffsetClamps(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 12)
	if _, err := st.term.Write([]byte("line0\r\nline1\r\nline2\r\nline3\r\nline4\r\nline5")); err != nil {
		st.parserMu.Unlock()
		t.Fatalf("Write lines: %v", err)
	}
	st.parserMu.Unlock()
	st.snapshot()

	st.State.Mu.RLock()
	scrollback := st.State.Scrollback
	st.State.Mu.RUnlock()
	if scrollback < 2 {
		t.Fatalf("scrollback=%d want at least 2", scrollback)
	}

	if !st.setScrollOffset(2) {
		t.Fatal("setScrollOffset should report change")
	}
	st.viewMu.Lock()
	if got := st.scrollOffset; got != 2 {
		st.viewMu.Unlock()
		t.Fatalf("scrollOffset=%d want 2", got)
	}
	st.viewMu.Unlock()

	st.setScrollOffset(99)
	st.viewMu.Lock()
	if got := st.scrollOffset; got != scrollback {
		st.viewMu.Unlock()
		t.Fatalf("scrollOffset after high clamp=%d want %d", got, scrollback)
	}
	st.viewMu.Unlock()

	st.setScrollOffset(-10)
	st.viewMu.Lock()
	if got := st.scrollOffset; got != 0 {
		st.viewMu.Unlock()
		t.Fatalf("scrollOffset after low clamp=%d want 0", got)
	}
	st.viewMu.Unlock()
}

func TestTerminalWheelDeltaScrollsIntoHistory(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 12)
	if _, err := st.term.Write([]byte("line0\r\nline1\r\nline2\r\nline3\r\nline4\r\nline5")); err != nil {
		st.parserMu.Unlock()
		t.Fatalf("Write lines: %v", err)
	}
	st.parserMu.Unlock()
	st.snapshot()

	if !st.scrollByDelta(-1) {
		t.Fatal("negative wheel delta should move into scrollback history")
	}
	st.viewMu.Lock()
	if got := st.scrollOffset; got != 2 {
		st.viewMu.Unlock()
		t.Fatalf("scrollOffset=%d want 2", got)
	}
	st.viewMu.Unlock()
	if !st.scrollByDelta(1) {
		t.Fatal("positive wheel delta should move back toward live bottom")
	}
	st.viewMu.Lock()
	if got := st.scrollOffset; got != 0 {
		st.viewMu.Unlock()
		t.Fatalf("scrollOffset after reverse=%d want 0", got)
	}
	st.viewMu.Unlock()
}

func TestTerminalVisualScrollAnimatesShortSteps(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 12)
	if _, err := st.term.Write([]byte("line0\r\nline1\r\nline2\r\nline3\r\nline4\r\nline5")); err != nil {
		st.parserMu.Unlock()
		t.Fatalf("Write lines: %v", err)
	}
	st.parserMu.Unlock()
	st.snapshot()

	now := time.Now()
	if st.prepareVisualScroll(now, true) {
		t.Fatal("initial visual sync should not animate")
	}
	if !st.scrollByDelta(-1) {
		t.Fatal("negative wheel delta should move into scrollback history")
	}
	if !st.prepareVisualScroll(now.Add(kit.GlideTick), true) {
		t.Fatal("short terminal scroll should animate")
	}
	st.viewMu.Lock()
	visual := st.glide.Pos
	st.viewMu.Unlock()
	st.State.Mu.RLock()
	target := float64(st.State.ViewStart)
	st.State.Mu.RUnlock()
	if visual == target {
		t.Fatal("visual top should ease toward target instead of snapping")
	}
}

func TestTerminalVisualScrollSnapsDuringSelectionAutoScroll(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 12)
	if _, err := st.term.Write([]byte("line0\r\nline1\r\nline2\r\nline3\r\nline4\r\nline5")); err != nil {
		st.parserMu.Unlock()
		t.Fatalf("Write lines: %v", err)
	}
	st.parserMu.Unlock()
	st.snapshot()

	now := time.Now()
	st.prepareVisualScroll(now, true)
	if !st.scrollByDelta(-1) {
		t.Fatal("scroll should move into terminal history")
	}
	st.viewMu.Lock()
	st.selectionSelecting = true
	st.autoScrollDir = 1
	st.autoScrollStep = 1
	st.viewMu.Unlock()

	if animating := st.prepareVisualScroll(now.Add(kit.GlideTick), true); animating {
		t.Fatal("terminal selection autoscroll should bypass smooth scrolling")
	}
	st.State.Mu.RLock()
	target := float64(st.State.ViewStart)
	st.State.Mu.RUnlock()
	st.viewMu.Lock()
	visual := st.glide.Pos
	st.selectionSelecting = false
	st.autoScrollDir = 0
	st.autoScrollStep = 0
	st.viewMu.Unlock()
	if visual != target {
		t.Fatalf("terminal visual top=%v want snapped target %v", visual, target)
	}

	if !st.scrollByDelta(-1) {
		t.Fatal("second scroll should move farther into terminal history")
	}
	if animating := st.prepareVisualScroll(now.Add(2*kit.GlideTick), true); !animating {
		t.Fatal("normal smooth scrolling should resume after selection autoscroll stops")
	}
}

func TestTerminalPointFromPositionOutsideGridUsesLogicalViewStart(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 12)
	if _, err := st.term.Write([]byte("line0\r\nline1\r\nline2\r\nline3\r\nline4\r\nline5")); err != nil {
		st.parserMu.Unlock()
		t.Fatalf("Write lines: %v", err)
	}
	st.parserMu.Unlock()
	st.snapshot()

	now := time.Date(2026, time.March, 8, 12, 0, 0, 0, time.UTC)
	if st.prepareVisualScroll(now, true) {
		t.Fatal("initial visual sync should not animate")
	}
	st.State.Mu.RLock()
	initialViewStart := st.State.ViewStart
	st.State.Mu.RUnlock()
	if initialViewStart <= 0 {
		t.Fatalf("initial ViewStart=%d want scrollback-backed view", initialViewStart)
	}
	if !st.scrollByLines(1) {
		t.Fatal("scrollByLines should move into scrollback history")
	}

	st.State.Mu.RLock()
	viewStart := st.State.ViewStart
	rows := st.State.Rows
	st.State.Mu.RUnlock()
	st.viewMu.Lock()
	visualTop := st.glide.Pos
	st.viewMu.Unlock()
	if int(visualTop) == viewStart {
		t.Fatalf("test setup expected lagging visual top, got visual=%v viewStart=%d", visualTop, viewStart)
	}

	content := image.Rect(0, 0, 96, 48)
	top, ok := st.terminalPointFromPosition(image.Pt(40, -8), content, 8, 16)
	if !ok {
		t.Fatal("terminalPointFromPosition above grid = not ok")
	}
	if top.Row != viewStart {
		t.Fatalf("above-grid row=%d want logical ViewStart %d", top.Row, viewStart)
	}

	bottom, ok := st.terminalPointFromPosition(image.Pt(40, content.Max.Y+8), content, 8, 16)
	if !ok {
		t.Fatal("terminalPointFromPosition below grid = not ok")
	}
	if want := viewStart + rows - 1; bottom.Row != want {
		t.Fatalf("below-grid row=%d want logical bottom row %d", bottom.Row, want)
	}
}

func TestTerminalSnapshotExposesScrollbackView(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 12)
	if _, err := st.term.Write([]byte("line0\r\nline1\r\nline2\r\nline3\r\nline4")); err != nil {
		st.parserMu.Unlock()
		t.Fatalf("Write lines: %v", err)
	}
	st.parserMu.Unlock()
	st.snapshot()

	st.State.Mu.RLock()
	scrollback := st.State.Scrollback
	st.State.Mu.RUnlock()
	if scrollback <= 0 {
		t.Fatal("expected scrollback after writing past terminal height")
	}
	st.setScrollOffset(scrollback)

	st.State.Mu.RLock()
	if got := st.State.ViewStart; got != 0 {
		st.State.Mu.RUnlock()
		t.Fatalf("ViewStart=%d want 0 when scrolled to oldest history", got)
	}
	if got := st.State.ScrollOffset; got != scrollback {
		st.State.Mu.RUnlock()
		t.Fatalf("ScrollOffset=%d want %d", got, scrollback)
	}
	st.State.Mu.RUnlock()
}

func TestTerminalSelectedTextRange(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 12)
	if _, err := st.term.Write([]byte("abcdef")); err != nil {
		st.parserMu.Unlock()
		t.Fatalf("Write text: %v", err)
	}
	st.parserMu.Unlock()
	st.snapshot()

	st.viewMu.Lock()
	st.selectionActive = true
	st.selectionStart = terminalPoint{Row: 0, Col: 1}
	st.selectionEnd = terminalPoint{Row: 0, Col: 3}
	st.viewMu.Unlock()

	if got := st.selectedText(false); got != "bcd" {
		t.Fatalf("selectedText=%q want bcd", got)
	}
}

func TestTerminalSelectWordAtPointStopsAtPunctuation(t *testing.T) {
	st := newTerminalSession(nil)
	st.writeOutput([]byte(`echo "alpha,beta"`))

	if st.selectWordAtPoint(terminalPoint{Row: 0, Col: 5}) {
		t.Fatal("quote should not be selected as part of a terminal word")
	}
	if !st.selectWordAtPoint(terminalPoint{Row: 0, Col: 13}) {
		t.Fatal("word selection should find beta after punctuation")
	}
	if got, want := st.selectedText(false), "beta"; got != want {
		t.Fatalf("selected terminal word=%q want %q", got, want)
	}
}

func TestTerminalSelectAllTextIncludesScrollback(t *testing.T) {
	st := newTerminalSession(nil)
	st.parserMu.Lock()
	st.term.Resize(3, 12)
	if _, err := st.term.Write([]byte("line0\r\nline1\r\nline2\r\nline3\r\nline4")); err != nil {
		st.parserMu.Unlock()
		t.Fatalf("Write lines: %v", err)
	}
	st.parserMu.Unlock()
	st.snapshot()
	if !st.selectAll() {
		t.Fatal("selectAll should change selection")
	}
	text := st.selectedText(false)
	if !strings.Contains(text, "line1") || !strings.Contains(text, "line4") {
		t.Fatalf("selectAll text=%q, want scrollback and live rows", text)
	}
}

func TestTerminalPasteWritesClipboardToProcess(t *testing.T) {
	oldRead := readTerminalClipboardText
	readTerminalClipboardText = func() (string, error) {
		return "echo one\r\necho two", nil
	}
	defer func() {
		readTerminalClipboardText = oldRead
	}()

	st := newTerminalSession(nil)
	proc := &terminalWriteProcess{}
	st.procMu.Lock()
	st.pty = proc
	st.running = true
	st.procMu.Unlock()
	ui := &UI{terminal: st}
	gtx := testTerminalPaneHeightContext(image.Pt(640, 120))

	if !ui.pasteTerminalText(gtx) {
		t.Fatal("pasteTerminalText returned false")
	}
	if got, want := proc.String(), "echo one\recho two"; got != want {
		t.Fatalf("pasted bytes=%q want %q", got, want)
	}
	if st.pasteReadPending(gtx.Now) {
		t.Fatal("synchronous paste should not leave async paste pending")
	}
}

func TestTerminalPasteAsyncReadPendingExpires(t *testing.T) {
	oldRead := readTerminalClipboardText
	readTerminalClipboardText = func() (string, error) {
		return "", errors.New("force async paste")
	}
	defer func() {
		readTerminalClipboardText = oldRead
	}()

	st := newTerminalSession(nil)
	gtx := testTerminalPaneHeightContext(image.Pt(640, 120))
	gtx.Now = time.Now()

	if !st.pasteText(gtx) {
		t.Fatal("pasteText returned false")
	}
	if !st.pasteReadPending(gtx.Now) {
		t.Fatal("async paste should be pending after clipboard read request")
	}
	if st.pasteReadPending(gtx.Now.Add(terminalPasteReadTimeout + time.Millisecond)) {
		t.Fatal("async paste pending state should expire")
	}
}

func TestTerminalTypefaceUsesPaneFontWithSymbolFallback(t *testing.T) {
	cfg := fm.DefaultConfig()
	cfg.Terminal.Typeface = resources.BundledFontFamilyIosevkaNerdFontMono
	for _, tc := range []struct {
		name string
		ui   *UI
		want string
	}{
		{name: "default", ui: &UI{}, want: resources.BundledFontFamilyFiraCodeNerdFontMono},
		{name: "pane font", ui: &UI{typeface: font.Typeface(resources.BundledFontFamilyHackNerdFontMono)}, want: resources.BundledFontFamilyHackNerdFontMono},
		{name: "terminal font", ui: &UI{fmCfg: cfg, typeface: font.Typeface(resources.BundledFontFamilyHackNerdFontMono)}, want: resources.BundledFontFamilyIosevkaNerdFontMono},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := string(tc.ui.terminalTypeface())
			if !strings.HasPrefix(got, tc.want+", ") {
				t.Fatalf("terminalTypeface=%q want base pane face %q", got, tc.want)
			}
			if !strings.Contains(got, "Apple Symbols") || !strings.Contains(got, "Segoe UI Symbol") {
				t.Fatalf("terminalTypeface=%q missing symbol fallbacks", got)
			}
			if !strings.Contains(got, "Apple Braille") || !strings.Contains(got, "Apple Color Emoji") {
				t.Fatalf("terminalTypeface=%q missing braille/emoji fallbacks", got)
			}
			if !strings.Contains(got, "FiraCode Nerd Font Mono") || !strings.Contains(got, "Font Awesome 6 Free") {
				t.Fatalf("terminalTypeface=%q missing private-use icon fallbacks", got)
			}
			nerdIdx := strings.Index(got, "FiraCode Nerd Font Mono")
			appleIdx := strings.Index(got, "Apple Symbols")
			if nerdIdx < 0 || appleIdx < 0 || nerdIdx > appleIdx {
				t.Fatalf("terminalTypeface=%q should prefer Nerd Font before Apple private-use symbols", got)
			}
		})
	}
}

func TestTerminalTextSizeUsesTerminalConfig(t *testing.T) {
	cfg := fm.DefaultConfig()
	cfg.General.FontSizeSp = 18
	cfg.Terminal.FontSizeSp = 15.5
	ui := &UI{fmCfg: cfg}

	if got, want := ui.terminalTextSize(), normalizeUIFontSize(unit.Sp(15.5)); got != want {
		t.Fatalf("terminalTextSize=%v want terminal size %v", got, want)
	}
}

func TestTerminalBaseTypefaceFallsBackToMonoFamily(t *testing.T) {
	ui := &UI{typeface: font.Typeface("Some Proportional Face")}

	if got, want := ui.terminalBaseTypeface(), font.Typeface(resources.BundledFontFamilyFiraCodeNerdFontMono); got != want {
		t.Fatalf("terminalBaseTypeface=%q want monospace fallback %q", got, want)
	}
}

func TestTerminalCellWidthUsesTypefaceAdvance(t *testing.T) {
	cfg := fm.DefaultConfig()
	cfg.Terminal.Typeface = resources.BundledFontFamilyJetBrainsMonoNerdFontMono
	ui := &UI{fmCfg: cfg, typeface: font.Typeface(resources.BundledFontFamilyFiraCodeNerdFontMono)}
	th := material.NewTheme()
	gtx := testTerminalPaneHeightContext(image.Pt(640, 120))

	got, _ := ui.terminalCellSize(th, gtx)
	want := int(math.Ceil(float64(measureTypefaceCharAdvanceAt(th, gtx, ui.terminalBaseTypeface(), ui.terminalTextSize()))))
	if got != want {
		t.Fatalf("terminal cell width=%d want measured advance %d", got, want)
	}
}

func TestTerminalPaneColsKeepsRightEdgeGuard(t *testing.T) {
	if got := terminalPaneCols(800, 8); got != 99 {
		t.Fatalf("terminalPaneCols(800, 8)=%d want 99", got)
	}
	if got := terminalPaneCols(16, 8); got != 2 {
		t.Fatalf("terminalPaneCols(16, 8)=%d want 2", got)
	}
	if got := terminalPaneCols(1, 0); got != 2 {
		t.Fatalf("terminalPaneCols(1, 0)=%d want 2", got)
	}
}

func TestTerminalPaneHeightPrefersFullscreenRows(t *testing.T) {
	gtx := testTerminalPaneHeightContext(image.Pt(1200, 800))
	cellH := 20
	h := terminalPaneHeight(gtx, cellH)
	rows := (h - terminalPaneVerticalOverhead(gtx)) / cellH
	if rows < terminalPreferredRows {
		t.Fatalf("terminal rows=%d want at least %d, height=%d", rows, terminalPreferredRows, h)
	}
	if h > terminalMaxPaneHeight(gtx) {
		t.Fatalf("terminal height=%d should stay within 75%% cap %d", h, terminalMaxPaneHeight(gtx))
	}
}

func TestTerminalPaneHeightUsesConfiguredRows(t *testing.T) {
	gtx := testTerminalPaneHeightContext(image.Pt(1200, 800))
	cellH := 20
	h := terminalPaneHeight(gtx, cellH, 18)
	rows := (h - terminalPaneVerticalOverhead(gtx)) / cellH
	if got, want := rows, 18; got != want {
		t.Fatalf("terminal rows=%d want %d, height=%d", got, want, h)
	}
}

func TestTerminalPaneHeightIncludesGrowingTabStrip(t *testing.T) {
	gtx := testTerminalPaneHeightContext(image.Pt(1200, 800))
	cfg := fm.DefaultConfig()
	cfg.Tabs.FontSizeSp = 24
	ui := NewUI(cfg)
	cellH := 20
	rows := 18
	base := terminalPaneHeight(gtx, cellH, rows)
	got := ui.terminalPaneHeightWithTabs(gtx, cellH, rows)
	if want := base + (32 - tabStripHeightDp); got != want {
		t.Fatalf("large-font terminal height=%d want %d", got, want)
	}
	if gotRows := ui.terminalRowsForPaneHeightWithTabs(gtx, cellH, got); gotRows != rows {
		t.Fatalf("rows recovered from large-font terminal height=%d want %d", gotRows, rows)
	}
}

func TestTerminalGridContentUsesWholeRowsAtBottom(t *testing.T) {
	content := image.Rect(6, 31, 494, 140)
	got, rows := terminalGridContentRect(content, 20)
	if rows != 5 {
		t.Fatalf("terminal rows=%d want 5", rows)
	}
	if got.Min.Y != 40 || got.Max.Y != content.Max.Y || got.Dy() != rows*20 {
		t.Fatalf("bottom-aligned content=%v want y=40..140", got)
	}
}

func TestTerminalPaneHeightFallsBackInSmallWindow(t *testing.T) {
	gtx := testTerminalPaneHeightContext(image.Pt(900, 500))
	h := terminalPaneHeight(gtx, 22)
	if h <= 0 || h >= gtx.Constraints.Max.Y {
		t.Fatalf("terminal height=%d should fit small window height=%d", h, gtx.Constraints.Max.Y)
	}
	if h > terminalMaxPaneHeight(gtx) {
		t.Fatalf("terminal height=%d should stay within 75%% cap %d", h, terminalMaxPaneHeight(gtx))
	}
}

func TestTerminalPaneCanGrowPastOldFixedCapToSeventyFivePercent(t *testing.T) {
	gtx := testTerminalPaneHeightContext(image.Pt(1200, 1200))
	cellH := 16
	maxH := terminalMaxPaneHeight(gtx)
	if want := 900; maxH != want {
		t.Fatalf("maximum terminal height=%d want %d", maxH, want)
	}
	h := terminalPaneHeight(gtx, cellH, 300)
	if h <= 560 {
		t.Fatalf("terminal height=%d should grow beyond old 560px cap", h)
	}
	if h > maxH || maxH-h >= cellH {
		t.Fatalf("row-snapped terminal height=%d should be within one row of 75%% cap %d", h, maxH)
	}
	if remaining := gtx.Constraints.Max.Y - h; remaining < gtx.Constraints.Max.Y/4 {
		t.Fatalf("remaining file pane height=%d want at least %d", remaining, gtx.Constraints.Max.Y/4)
	}
}

func TestTerminalResizeDragSnapsByRows(t *testing.T) {
	gtx := testTerminalPaneHeightContext(image.Pt(1200, 800))
	st := newTerminalSession(nil)
	st.beginResizeDrag(gtx, pointer.Event{
		PointerID: 7,
		Position:  f32.Pt(10, 6),
	}, 10)

	if got, want := st.resizeRowsFromDrag(gtx, image.Pt(10, -34), 20), 12; got != want {
		t.Fatalf("resize rows after upward drag=%d want %d", got, want)
	}
	if got, want := st.resizeRowsFromDrag(gtx, image.Pt(10, 25), 20), 9; got != want {
		t.Fatalf("resize rows after downward drag=%d want %d", got, want)
	}
}

func TestTerminalSelectionAutoScrollParamsUseDistanceTiers(t *testing.T) {
	content := image.Rect(0, 0, 120, 120)

	insideDir, insideStep := terminalSelectionAutoScrollParams(image.Pt(40, 16), content)
	nearDir, nearStep := terminalSelectionAutoScrollParams(image.Pt(40, 125), content)
	farDir, farStep := terminalSelectionAutoScrollParams(image.Pt(40, 190), content)
	topDir, topStep := terminalSelectionAutoScrollParams(image.Pt(40, -70), content)

	if insideDir != 0 || insideStep != 0 {
		t.Fatalf("inside-grid autoscroll=%d/%d want 0/0", insideDir, insideStep)
	}
	if nearDir != -1 || farDir != -1 {
		t.Fatalf("bottom autoscroll dirs near=%d far=%d want both -1", nearDir, farDir)
	}
	if nearStep >= farStep {
		t.Fatalf("bottom autoscroll steps near=%d far=%d want far > near", nearStep, farStep)
	}
	if topDir != 1 || topStep != farStep {
		t.Fatalf("top autoscroll dir/step=%d/%d want 1/%d", topDir, topStep, farStep)
	}
}

func TestTerminalSelectionAutoScrollStepAcceleratesWithHoldTime(t *testing.T) {
	base := terminalSelectionAutoScrollStep(1)
	if got := terminalSelectionAutoScrollStepForElapsed(base, 0); got != base {
		t.Fatalf("initial accelerated step=%d want base %d", got, base)
	}
	if got := terminalSelectionAutoScrollStepForElapsed(base, terminalSelectAutoScrollAccel1); got <= base {
		t.Fatalf("first acceleration step=%d want greater than base %d", got, base)
	}
	if got := terminalSelectionAutoScrollStepForElapsed(base, terminalSelectAutoScrollAccel2); got <= terminalSelectionAutoScrollStepForElapsed(base, terminalSelectAutoScrollAccel1) {
		t.Fatalf("second acceleration step=%d should exceed first acceleration", got)
	}
}

func TestTerminalSelectionAutoScrollDoesNotDelayDueTickOnMove(t *testing.T) {
	now := time.Date(2026, time.March, 8, 12, 0, 0, 0, time.UTC)
	later := now.Add(2 * terminalSelectAutoScrollTick)
	content := image.Rect(0, 0, 120, 120)
	st := newTerminalSession(nil)

	st.viewMu.Lock()
	st.selectionSelecting = true
	st.autoScrollDir = -1
	st.autoScrollStep = 1
	st.autoScrollAt = now
	st.autoScrollStartedAt = now
	st.updateSelectionAutoScrollLocked(image.Pt(40, 130), content, later)
	got := st.autoScrollAt
	st.viewMu.Unlock()

	if got.After(later) {
		t.Fatalf("terminal autoScrollAt=%v should stay due at or before %v", got, later)
	}
}

func TestTerminalSelectionAutoScrollSpeedChangeIsImmediate(t *testing.T) {
	now := time.Date(2026, time.March, 8, 12, 0, 0, 0, time.UTC)
	later := now.Add(2 * terminalSelectAutoScrollTick)
	content := image.Rect(0, 0, 120, 120)
	st := newTerminalSession(nil)

	st.viewMu.Lock()
	st.selectionSelecting = true
	st.autoScrollDir = -1
	st.autoScrollStep = 1
	st.autoScrollAt = now
	st.autoScrollStartedAt = now
	st.updateSelectionAutoScrollLocked(image.Pt(40, 190), content, later)
	gotDir, gotStep, gotAt := st.autoScrollDir, st.autoScrollStep, st.autoScrollAt
	st.viewMu.Unlock()

	if gotDir != -1 || gotStep != 6 {
		t.Fatalf("terminal autoscroll dir/step=%d/%d want -1/6", gotDir, gotStep)
	}
	if !gotAt.Equal(later) {
		t.Fatalf("terminal autoScrollAt after speed change=%v want %v", gotAt, later)
	}
}

func TestTerminalSelectionAutoScrollStopsOnReentry(t *testing.T) {
	now := time.Date(2026, time.March, 8, 12, 0, 0, 0, time.UTC)
	content := image.Rect(0, 0, 120, 120)
	st := newTerminalSession(nil)

	st.viewMu.Lock()
	st.selectionSelecting = true
	st.autoScrollDir = -1
	st.autoScrollStep = 6
	st.autoScrollAt = now
	st.autoScrollStartedAt = now
	st.updateSelectionAutoScrollLocked(image.Pt(40, 60), content, now.Add(terminalSelectAutoScrollTick))
	gotDir, gotStep, gotAt, gotStartedAt := st.autoScrollDir, st.autoScrollStep, st.autoScrollAt, st.autoScrollStartedAt
	st.viewMu.Unlock()

	if gotDir != 0 || gotStep != 0 || !gotAt.IsZero() || !gotStartedAt.IsZero() {
		t.Fatalf("terminal autoscroll should stop on reentry, got dir=%d step=%d at=%v started=%v", gotDir, gotStep, gotAt, gotStartedAt)
	}
}

func TestTerminalResizeHandleGeometryUsesLaidOutPaneHeight(t *testing.T) {
	rootGtx := testTerminalPaneHeightContext(image.Pt(1200, 800))
	paneGtx := testTerminalPaneHeightContext(image.Pt(1200, 680))
	cellH := 22
	rows := terminalConfiguredRows(fm.DefaultConfig())
	paneH := terminalPaneHeight(paneGtx, cellH, rows)
	fullWindowH := terminalPaneHeight(rootGtx, cellH, rows)
	if paneH == fullWindowH {
		t.Fatalf("test setup should clamp pane/full-window heights differently, both=%d", paneH)
	}

	st := newTerminalSession(nil)
	st.setActive(true)
	st.setPaneMetrics(paneH, cellH)
	ui := &UI{
		fmCfg:    fm.DefaultConfig(),
		terminal: st,
	}

	rect, gotCellH, gotRows, ok := ui.terminalResizeHandleGeometry(material.NewTheme(), rootGtx)
	if !ok {
		t.Fatal("resize handle geometry missing")
	}
	wantRect := terminalResizeHandleRect(rootGtx, rootGtx.Constraints.Max.Y-paneH)
	staleRect := terminalResizeHandleRect(rootGtx, rootGtx.Constraints.Max.Y-fullWindowH)
	if rect != wantRect {
		t.Fatalf("resize handle rect=%v want laid-out pane rect %v", rect, wantRect)
	}
	if rect == staleRect {
		t.Fatalf("resize handle used full-window fallback rect %v instead of pane rect %v", staleRect, wantRect)
	}
	if gotCellH != cellH {
		t.Fatalf("resize handle cellH=%d want %d", gotCellH, cellH)
	}
	if wantRows := terminalRowsForPaneHeight(rootGtx, cellH, paneH); gotRows != wantRows {
		t.Fatalf("resize handle rows=%d want %d", gotRows, wantRows)
	}
}

func TestTerminalMaximizedPaneUsesAvailableHeight(t *testing.T) {
	cfg := fm.DefaultConfig()
	cfg.Terminal.Maximized = true
	cfg.Terminal.HeightRows = 6
	ui := NewUI(cfg)
	ui.terminal = newTerminalSession(nil, cfg.Terminal.HeightRows)
	ui.terminal.setActive(true)
	ui.terminal.startAttempted = true

	gtx := testTerminalPaneHeightContext(image.Pt(1200, 640))
	dims := ui.layoutTerminalPane(material.NewTheme(), gtx)
	if got, want := dims.Size.Y, 640; got != want {
		t.Fatalf("maximized terminal height=%d want %d", got, want)
	}
	height, _, ok := ui.terminal.paneMetrics()
	if !ok {
		t.Fatal("terminal pane metrics missing")
	}
	if height != 640 {
		t.Fatalf("terminal pane metric height=%d want 640", height)
	}
	if got, want := ui.fmCfg.Terminal.HeightRows, 6; got != want {
		t.Fatalf("maximized layout should preserve saved partial rows=%d want %d", got, want)
	}
}

func TestTerminalResizeHandleHiddenWhenMaximized(t *testing.T) {
	cfg := fm.DefaultConfig()
	cfg.Terminal.Maximized = true
	st := newTerminalSession(nil)
	st.setActive(true)
	ui := &UI{
		fmCfg:    cfg,
		terminal: st,
	}

	rect, _, _, ok := ui.terminalResizeHandleGeometry(material.NewTheme(), testTerminalPaneHeightContext(image.Pt(1200, 800)))
	if ok || !rect.Empty() {
		t.Fatalf("maximized terminal resize handle=%v ok=%v want hidden", rect, ok)
	}
}

func TestTerminalResizeHandleUsesResizeCursor(t *testing.T) {
	gtx, router, st, rect := testTerminalResizeCursorFrame(t, false)
	router.Frame(gtx.Ops)
	router.Queue(pointer.Event{
		Kind:     pointer.Move,
		Source:   pointer.Mouse,
		Buttons:  pointer.ButtonPrimary,
		Position: f32.Pt(float32(rect.Min.X+10), float32(rect.Min.Y+rect.Dy()/2)),
	})
	drainTerminalResizePointerEvents(gtx, st)

	if got, want := router.Cursor(), pointer.CursorNorthSouthResize; got != want {
		t.Fatalf("resize handle cursor=%v want %v", got, want)
	}
}

func TestTerminalResizeDragKeepsResizeCursorAcrossWindow(t *testing.T) {
	gtx, router, st, rect := testTerminalResizeCursorFrame(t, true)
	router.Frame(gtx.Ops)
	router.Queue(pointer.Event{
		Kind:     pointer.Move,
		Source:   pointer.Mouse,
		Buttons:  pointer.ButtonPrimary,
		Position: f32.Pt(float32(gtx.Constraints.Max.X/2), float32(rect.Min.Y+rect.Dy()+80)),
	})
	drainTerminalResizePointerEvents(gtx, st)

	if got, want := router.Cursor(), pointer.CursorNorthSouthResize; got != want {
		t.Fatalf("drag cursor=%v want %v", got, want)
	}
}

func testTerminalPaneHeightContext(size image.Point) layout.Context {
	return layout.Context{
		Ops:    new(op.Ops),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{
			Max: size,
		},
	}
}

func testTerminalResizeCursorFrame(t *testing.T, dragging bool) (layout.Context, *input.Router, *terminalSession, image.Rectangle) {
	t.Helper()
	cfg := fm.DefaultConfig()
	cfg.Terminal.HeightRows = 12
	st := newTerminalSession(nil, cfg.Terminal.HeightRows)
	st.setActive(true)
	ui := &UI{
		fmCfg:    cfg,
		terminal: st,
	}
	router := new(input.Router)
	gtx := testTerminalPaneHeightContext(image.Pt(1200, 800))
	gtx.Source = router.Source()
	th := material.NewTheme()
	_, cellH := ui.terminalCellSize(th, gtx)
	rows := terminalConfiguredRows(ui.fmCfg)
	top := gtx.Constraints.Max.Y - terminalPaneHeight(gtx, cellH, rows)
	rect := terminalResizeHandleRect(gtx, top)
	if rect.Empty() {
		t.Fatal("resize handle rect is empty")
	}
	underlay := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	pointer.CursorText.Add(gtx.Ops)
	underlay.Pop()
	if dragging {
		st.beginResizeDrag(gtx, pointer.Event{
			PointerID: 1,
			Position:  f32.Pt(float32(rect.Min.X+10), float32(rect.Min.Y+rect.Dy()/2)),
		}, rows)
	}
	ui.layoutTerminalResizeHandle(th, gtx)
	return gtx, router, st, rect
}

func drainTerminalResizePointerEvents(gtx layout.Context, st *terminalSession) {
	for {
		_, ok := gtx.Event(pointer.Filter{
			Target: &st.resizeTag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move | pointer.Enter | pointer.Leave,
		})
		if !ok {
			return
		}
	}
}

type terminalWriteProcess struct {
	buf bytes.Buffer
}

func (p *terminalWriteProcess) Read([]byte) (int, error) {
	return 0, io.EOF
}

func (p *terminalWriteProcess) Write(data []byte) (int, error) {
	return p.buf.Write(data)
}

func (p *terminalWriteProcess) Close() error {
	return nil
}

func (p *terminalWriteProcess) Resize(int, int) error {
	return nil
}

func (p *terminalWriteProcess) Wait() error {
	return nil
}

func (p *terminalWriteProcess) Kill() error {
	return nil
}

func (p *terminalWriteProcess) PID() int {
	return 1
}

func (p *terminalWriteProcess) String() string {
	return p.buf.String()
}
