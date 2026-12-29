// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

// Package term speaks the language of terminals: what keys, the mouse and
// pasted text send, and how line-drawing characters look.
package term

import (
	"runtime"
	"unicode/utf8"

	"gioui.org/io/key"
)

// Repeats tells the keys that hold-to-repeat speeds up.
func Repeats(name key.Name) bool {
	return name == key.NameLeftArrow ||
		name == key.NameRightArrow ||
		name == key.NameDeleteBackward ||
		name == key.NameDeleteForward
}

// RepeatsPlain tells whether such a key is pressed without modifiers.
func RepeatsPlain(ev key.Event) bool {
	return ev.Modifiers == 0 && Repeats(ev.Name)
}

// IsClear tells the shortcut that clears the terminal on this system.
func IsClear(ev key.Event) bool {
	return isClearOn(ev, runtime.GOOS)
}

func isClearOn(ev key.Event, goos string) bool {
	if ev.Name != "K" && ev.Name != "k" {
		return false
	}
	if goos == "darwin" {
		return ev.Modifiers == key.ModCommand
	}
	return ev.Modifiers == key.ModCtrl|key.ModShift
}

// IsCopy tells the shortcut that copies the selection on this system.
func IsCopy(ev key.Event) bool {
	return isCopyOn(ev, runtime.GOOS)
}

func isCopyOn(ev key.Event, goos string) bool {
	if ev.Name != "C" && ev.Name != "c" {
		return false
	}
	if goos == "darwin" {
		return ev.Modifiers == key.ModCommand
	}
	return ev.Modifiers == key.ModCtrl|key.ModShift
}

// IsInterrupt tells the shortcut that stops the running program.
func IsInterrupt(ev key.Event) bool {
	return isInterruptOn(ev, runtime.GOOS)
}

func isInterruptOn(ev key.Event, goos string) bool {
	if ev.Name != "C" && ev.Name != "c" {
		return false
	}
	if ev.Modifiers == key.ModCtrl {
		return true
	}
	return goos == "darwin" && ev.Modifiers == key.ModCommand
}

// IsPaste tells the shortcut that pastes.
func IsPaste(ev key.Event) bool {
	if ev.Name != "V" && ev.Name != "v" {
		return false
	}
	return ev.Modifiers.Contain(key.ModCtrl) || ev.Modifiers.Contain(key.ModShortcut)
}

// IsSelectAll tells the shortcut that selects everything.
func IsSelectAll(ev key.Event) bool {
	if ev.Name != "A" && ev.Name != "a" {
		return false
	}
	return ev.Modifiers.Contain(key.ModCtrl) || ev.Modifiers.Contain(key.ModShortcut)
}

// KeyBytes returns what a key sends to the program in the terminal.
func KeyBytes(ev key.Event, cursorKeysApplication bool) []byte {
	if ev.Modifiers.Contain(key.ModCtrl) {
		if b, ok := ctrlByte(ev.Name); ok {
			return []byte{b}
		}
	}
	switch ev.Name {
	case key.NameReturn, key.NameEnter:
		return []byte("\r")
	case key.NameTab:
		if ev.Modifiers.Contain(key.ModShift) {
			return []byte("\x1b[Z")
		}
		return []byte("\t")
	case key.NameEscape:
		return []byte("\x1b")
	case key.NameDeleteBackward:
		return []byte{0x7f}
	case key.NameDeleteForward:
		return []byte("\x1b[3~")
	case key.NameUpArrow:
		if cursorKeysApplication {
			return []byte("\x1bOA")
		}
		return []byte("\x1b[A")
	case key.NameDownArrow:
		if cursorKeysApplication {
			return []byte("\x1bOB")
		}
		return []byte("\x1b[B")
	case key.NameRightArrow:
		if cursorKeysApplication {
			return []byte("\x1bOC")
		}
		return []byte("\x1b[C")
	case key.NameLeftArrow:
		if cursorKeysApplication {
			return []byte("\x1bOD")
		}
		return []byte("\x1b[D")
	case key.NameHome:
		if cursorKeysApplication {
			return []byte("\x1bOH")
		}
		return []byte("\x1b[H")
	case key.NameEnd:
		if cursorKeysApplication {
			return []byte("\x1bOF")
		}
		return []byte("\x1b[F")
	case key.NamePageUp:
		return []byte("\x1b[5~")
	case key.NamePageDown:
		return []byte("\x1b[6~")
	case key.NameF1:
		return []byte("\x1bOP")
	case key.NameF2:
		return []byte("\x1bOQ")
	case key.NameF3:
		return []byte("\x1bOR")
	case key.NameF4:
		return []byte("\x1bOS")
	case key.NameF5:
		return []byte("\x1b[15~")
	case key.NameF6:
		return []byte("\x1b[17~")
	case key.NameF7:
		return []byte("\x1b[18~")
	case key.NameF8:
		return []byte("\x1b[19~")
	case key.NameF9:
		return []byte("\x1b[20~")
	case key.NameF10:
		return []byte("\x1b[21~")
	case key.NameF11:
		return []byte("\x1b[23~")
	case key.NameF12:
		return []byte("\x1b[24~")
	default:
		if ev.Modifiers.Contain(key.ModAlt) && !ev.Modifiers.Contain(key.ModCtrl) {
			if r, ok := singleKeyRune(ev.Name); ok {
				return []byte("\x1b" + string(r))
			}
		}
	}
	return nil
}

func ctrlByte(name key.Name) (byte, bool) {
	if name == key.NameSpace {
		return 0, true
	}
	r, ok := singleKeyRune(name)
	if !ok {
		return 0, false
	}
	switch {
	case r >= 'A' && r <= 'Z':
		return byte(r - 'A' + 1), true
	case r >= 'a' && r <= 'z':
		return byte(r - 'a' + 1), true
	}
	switch r {
	case '[':
		return 0x1b, true
	case '\\':
		return 0x1c, true
	case ']':
		return 0x1d, true
	case '^':
		return 0x1e, true
	case '_':
		return 0x1f, true
	case '?':
		return 0x7f, true
	default:
		return 0, false
	}
}

func singleKeyRune(name key.Name) (rune, bool) {
	raw := string(name)
	r, size := utf8.DecodeRuneInString(raw)
	return r, r != utf8.RuneError && size == len(raw)
}
