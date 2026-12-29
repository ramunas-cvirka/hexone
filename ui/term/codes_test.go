// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"bytes"
	"testing"

	"gioui.org/io/key"
)

func TestTerminalKeyBytesSpecialKeys(t *testing.T) {
	tests := []struct {
		name string
		ev   key.Event
		want string
	}{
		{
			name: "enter",
			ev:   key.Event{Name: key.NameEnter, State: key.Press},
			want: "\r",
		},
		{
			name: "shift tab",
			ev:   key.Event{Name: key.NameTab, State: key.Press, Modifiers: key.ModShift},
			want: "\x1b[Z",
		},
		{
			name: "up",
			ev:   key.Event{Name: key.NameUpArrow, State: key.Press},
			want: "\x1b[A",
		},
		{
			name: "ctrl c",
			ev:   key.Event{Name: "C", State: key.Press, Modifiers: key.ModCtrl},
			want: "\x03",
		},
		{
			name: "alt x",
			ev:   key.Event{Name: "x", State: key.Press, Modifiers: key.ModAlt},
			want: "\x1bx",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(KeyBytes(tc.ev, false)); got != tc.want {
				t.Fatalf("terminalKeyBytesForMode(, false)=%q want %q", got, tc.want)
			}
		})
	}
}

func TestTerminalApplicationCursorKeys(t *testing.T) {
	if got, want := string(KeyBytes(key.Event{Name: key.NameUpArrow, State: key.Press}, true)), "\x1bOA"; got != want {
		t.Fatalf("application up=%q want %q", got, want)
	}
	if got, want := string(KeyBytes(key.Event{Name: key.NameDownArrow, State: key.Press}, true)), "\x1bOB"; got != want {
		t.Fatalf("application down=%q want %q", got, want)
	}
	if got, want := string(KeyBytes(key.Event{Name: key.NameRightArrow, State: key.Press}, true)), "\x1bOC"; got != want {
		t.Fatalf("application right=%q want %q", got, want)
	}
	if got, want := string(KeyBytes(key.Event{Name: key.NameLeftArrow, State: key.Press}, true)), "\x1bOD"; got != want {
		t.Fatalf("application left=%q want %q", got, want)
	}
	if got, want := string(KeyBytes(key.Event{Name: key.NameHome, State: key.Press}, true)), "\x1bOH"; got != want {
		t.Fatalf("application home=%q want %q", got, want)
	}
	if got, want := string(KeyBytes(key.Event{Name: key.NameEnd, State: key.Press}, true)), "\x1bOF"; got != want {
		t.Fatalf("application end=%q want %q", got, want)
	}
}

func TestTerminalMouseReportBytes(t *testing.T) {
	sgr := MouseModes{Clicks: true, SGR: true}
	if got, want := string(MouseReport(0, 4, 9, false, false, 0, sgr)), "\x1b[<0;10;5M"; got != want {
		t.Fatalf("sgr press=%q want %q", got, want)
	}
	if got, want := string(MouseReport(0, 4, 9, true, false, 0, sgr)), "\x1b[<0;10;5m"; got != want {
		t.Fatalf("sgr release=%q want %q", got, want)
	}
	if got, want := string(MouseReport(0, 4, 9, false, true, key.ModShift|key.ModCtrl, sgr)), "\x1b[<52;10;5M"; got != want {
		t.Fatalf("sgr motion=%q want %q", got, want)
	}
	if got, want := string(MouseReport(64, 0, 0, false, false, 0, sgr)), "\x1b[<64;1;1M"; got != want {
		t.Fatalf("sgr wheel=%q want %q", got, want)
	}

	legacy := MouseModes{Clicks: true}
	if got, want := string(MouseReport(0, 0, 0, false, false, 0, legacy)), "\x1b[M !!"; got != want {
		t.Fatalf("legacy press=%q want %q", got, want)
	}
	if got, want := string(MouseReport(0, 0, 0, true, false, 0, legacy)), "\x1b[M#!!"; got != want {
		t.Fatalf("legacy release=%q want %q", got, want)
	}
}

func TestTerminalSelectAllKey(t *testing.T) {
	if !IsSelectAll(key.Event{Name: "A", State: key.Press, Modifiers: key.ModCtrl}) {
		t.Fatal("Ctrl+A should select all")
	}
	if !IsSelectAll(key.Event{Name: "a", State: key.Press, Modifiers: key.ModShortcut}) {
		t.Fatal("Shortcut+A should select all")
	}
	if IsSelectAll(key.Event{Name: "A", State: key.Press}) {
		t.Fatal("plain A should not select all")
	}
}

func TestTerminalCopyKey(t *testing.T) {
	if isCopyOn(key.Event{Name: "C", State: key.Press, Modifiers: key.ModCtrl}, "linux") {
		t.Fatal("plain Ctrl+C must remain available to interrupt the shell")
	}
	if !isCopyOn(key.Event{Name: "c", State: key.Press, Modifiers: key.ModCtrl | key.ModShift}, "linux") {
		t.Fatal("Ctrl+Shift+C should copy terminal selection on Linux")
	}
	if !isCopyOn(key.Event{Name: "c", State: key.Press, Modifiers: key.ModCommand}, "darwin") {
		t.Fatal("Command+C should copy terminal selection on macOS")
	}
	if IsCopy(key.Event{Name: "C", State: key.Press}) {
		t.Fatal("plain C should not copy")
	}
}

func TestTerminalInterruptKeyUsesPlatformShortcuts(t *testing.T) {
	tests := []struct {
		name string
		goos string
		mods key.Modifiers
		want bool
	}{
		{name: "macOS Ctrl+C", goos: "darwin", mods: key.ModCtrl, want: true},
		{name: "Linux Ctrl+C", goos: "linux", mods: key.ModCtrl, want: true},
		{name: "Windows Ctrl+C", goos: "windows", mods: key.ModCtrl, want: true},
		{name: "macOS Command+C", goos: "darwin", mods: key.ModCommand, want: true},
		{name: "Linux Command+C", goos: "linux", mods: key.ModCommand, want: false},
		{name: "Windows Command+C", goos: "windows", mods: key.ModCommand, want: false},
		{name: "macOS Ctrl+Shift+C", goos: "darwin", mods: key.ModCtrl | key.ModShift, want: false},
		{name: "Linux Ctrl+Shift+C", goos: "linux", mods: key.ModCtrl | key.ModShift, want: false},
		{name: "Windows Ctrl+Shift+C", goos: "windows", mods: key.ModCtrl | key.ModShift, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ev := key.Event{Name: "C", State: key.Press, Modifiers: tc.mods}
			if got := isInterruptOn(ev, tc.goos); got != tc.want {
				t.Fatalf("terminalInterruptKeyForGOOS(%q)=%t want %t", tc.goos, got, tc.want)
			}
		})
	}
}

func TestTerminalPasteKey(t *testing.T) {
	if !IsPaste(key.Event{Name: "V", State: key.Press, Modifiers: key.ModCtrl}) {
		t.Fatal("Ctrl+V should paste")
	}
	if !IsPaste(key.Event{Name: "v", State: key.Press, Modifiers: key.ModShortcut}) {
		t.Fatal("Shortcut+V should paste")
	}
	if IsPaste(key.Event{Name: "V", State: key.Press}) {
		t.Fatal("plain V should not paste")
	}
}

func TestTerminalClearBufferKeyUsesPlatformConvention(t *testing.T) {
	if !isClearOn(key.Event{Name: "K", State: key.Press, Modifiers: key.ModCommand}, "darwin") {
		t.Fatal("Command+K should clear the terminal on macOS")
	}
	if !isClearOn(key.Event{Name: "K", State: key.Press, Modifiers: key.ModCtrl | key.ModShift}, "windows") {
		t.Fatal("Ctrl+Shift+K should clear the terminal on Windows")
	}
	if !isClearOn(key.Event{Name: "k", State: key.Press, Modifiers: key.ModCtrl | key.ModShift}, "linux") {
		t.Fatal("Ctrl+Shift+K should clear the terminal on Linux")
	}
	if isClearOn(key.Event{Name: "K", State: key.Press, Modifiers: key.ModCtrl}, "linux") {
		t.Fatal("plain Ctrl+K must remain available to the shell")
	}
	if got := KeyBytes(key.Event{Name: "K", State: key.Press, Modifiers: key.ModCtrl}, false); !bytes.Equal(got, []byte{0x0b}) {
		t.Fatalf("plain Ctrl+K=%v want shell kill-line byte", got)
	}
}

func TestTerminalPasteBytesNormalizeLineEndings(t *testing.T) {
	got := string(PasteBytes("one\r\ntwo\nthree\rfour", false))
	want := "one\rtwo\rthree\rfour"
	if got != want {
		t.Fatalf("plain paste bytes=%q want %q", got, want)
	}

	got = string(PasteBytes("one\r\ntwo\nthree\rfour", true))
	want = "\x1b[200~one\ntwo\nthree\nfour\x1b[201~"
	if got != want {
		t.Fatalf("bracketed paste bytes=%q want %q", got, want)
	}

	if got := PasteBytes("\x00", false); got != nil {
		t.Fatalf("empty sanitized paste=%q want nil", string(got))
	}
}

func TestTerminalNormalizeC1Controls(t *testing.T) {
	got := normalizeC1Controls([]byte{'a', 0x9b, '2', 'K', 0x9d, '0', 0x9c, 'z'})
	want := []byte{'a', 0x1b, '[', '2', 'K', 0x1b, ']', '0', 0x1b, '\\', 'z'}
	if string(got) != string(want) {
		t.Fatalf("normalized=%q want %q", got, want)
	}
	plain := []byte("plain")
	if normalized := normalizeC1Controls(plain); string(normalized) != "plain" {
		t.Fatalf("plain normalized=%q", normalized)
	}
	unicodeGlyphs := []byte("⠋ ✔ Bottle")
	if normalized := normalizeC1Controls(unicodeGlyphs); string(normalized) != string(unicodeGlyphs) {
		t.Fatalf("unicode normalized=%q want %q", normalized, unicodeGlyphs)
	}
	mcBoxGlyphs := []byte("╔══╗ ║ │")
	if normalized := normalizeC1Controls(mcBoxGlyphs); string(normalized) != string(mcBoxGlyphs) {
		t.Fatalf("mc box glyphs normalized=%q want %q", normalized, mcBoxGlyphs)
	}
	boxAfterControl := normalizeC1Controls(append([]byte{0x9b, 'H'}, []byte("╔══╗")...))
	if got, want := string(boxAfterControl), "\x1b[H╔══╗"; got != want {
		t.Fatalf("mc box glyphs after C1 normalized=%q want %q", got, want)
	}
	var norm Normalizer
	split := append([]byte{}, norm.Normalize([]byte{0xe2})...)
	split = append(split, norm.Normalize([]byte{0x9c, 0x94, 0x9b, 'B'})...)
	if got, want := string(split), "✔\x1b[B"; got != want {
		t.Fatalf("split UTF-8/C1 normalized=%q want %q", got, want)
	}
	var utf8C1Norm Normalizer
	splitC1 := append([]byte{}, utf8C1Norm.Normalize([]byte{0xc2})...)
	splitC1 = append(splitC1, utf8C1Norm.Normalize([]byte{0x9b, 'B'})...)
	if got, want := string(splitC1), "\x1b[B"; got != want {
		t.Fatalf("split UTF-8 encoded C1 normalized=%q want %q", got, want)
	}
	var boxNorm Normalizer
	splitBox := append([]byte{}, boxNorm.Normalize([]byte{0xe2})...)
	splitBox = append(splitBox, boxNorm.Normalize([]byte{0x95})...)
	splitBox = append(splitBox, boxNorm.Normalize([]byte{0x90, 0x9b, 'A'})...)
	if got, want := string(splitBox), "═\x1b[A"; got != want {
		t.Fatalf("split box UTF-8/C1 normalized=%q want %q", got, want)
	}
}

func TestTerminalBoxDrawingSpecCoversMCGlyphs(t *testing.T) {
	for _, r := range "─│┌┐└┘├┤┬┴┼═║╔╗╚╝╠╣╦╩╬╟╢" {
		if _, ok := boxSpec(r); !ok {
			t.Fatalf("terminalBoxSpec(%q) not covered", r)
		}
	}
	if _, ok := boxSpec('P'); ok {
		t.Fatal("plain letters should not be treated as box drawing")
	}
	spec, ok := boxSpec('╟')
	if !ok {
		t.Fatal("mixed connector missing")
	}
	if spec.right != boxSingle || spec.up != boxDouble || spec.down != boxDouble || spec.left != boxNone {
		t.Fatalf("╟ spec=%+v", spec)
	}
	spec, ok = boxSpec('╢')
	if !ok {
		t.Fatal("mixed connector missing")
	}
	if spec.left != boxSingle || spec.up != boxDouble || spec.down != boxDouble || spec.right != boxNone {
		t.Fatalf("╢ spec=%+v", spec)
	}
}
