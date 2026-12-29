// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"strconv"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// MouseModes is what a program wants to hear about the mouse.
type MouseModes struct {
	Clicks     bool
	CellMotion bool
	AllMotion  bool
	UTF8       bool
	SGR        bool
}

// On tells whether it wants to hear anything.
func (m MouseModes) On() bool {
	return m.Clicks || m.CellMotion || m.AllMotion
}

// Motion tells whether it wants to hear about movement.
func (m MouseModes) Motion(buttonDown bool) bool {
	return m.AllMotion || (m.CellMotion && buttonDown)
}

// ButtonOf returns the number that reports use for a button.
func ButtonOf(buttons pointer.Buttons) (int, bool) {
	switch {
	case buttons.Contain(pointer.ButtonPrimary):
		return 0, true
	case buttons.Contain(pointer.ButtonTertiary):
		return 1, true
	case buttons.Contain(pointer.ButtonSecondary):
		return 2, true
	default:
		return 0, false
	}
}

// MouseReport returns what tells a program about the mouse.
func MouseReport(button, row, col int, release, motion bool, mods key.Modifiers, modes MouseModes) []byte {
	if row < 0 || col < 0 {
		return nil
	}
	x := col + 1
	y := row + 1
	code := button | modifierBits(mods)
	if motion {
		code |= 32
	}
	if modes.SGR {
		return sgrReport(code, x, y, release)
	}
	if release {
		code = 3 | modifierBits(mods)
	}
	return legacyReport(code, x, y, modes.UTF8)
}

func modifierBits(mods key.Modifiers) int {
	bits := 0
	if mods.Contain(key.ModShift) {
		bits |= 4
	}
	if mods.Contain(key.ModAlt) {
		bits |= 8
	}
	if mods.Contain(key.ModCtrl) {
		bits |= 16
	}
	return bits
}

func sgrReport(code, x, y int, release bool) []byte {
	out := []byte("\x1b[<")
	out = append(out, strconv.Itoa(code)...)
	out = append(out, ';')
	out = append(out, strconv.Itoa(x)...)
	out = append(out, ';')
	out = append(out, strconv.Itoa(y)...)
	if release {
		out = append(out, 'm')
	} else {
		out = append(out, 'M')
	}
	return out
}

func legacyReport(code, x, y int, utf8Mouse bool) []byte {
	if code < 0 || x <= 0 || y <= 0 {
		return nil
	}
	if !utf8Mouse && (code+32 > 255 || x+32 > 255 || y+32 > 255) {
		return nil
	}
	out := []byte{0x1b, '[', 'M'}
	out = appendCoord(out, code+32, utf8Mouse)
	out = appendCoord(out, x+32, utf8Mouse)
	out = appendCoord(out, y+32, utf8Mouse)
	return out
}

func appendCoord(out []byte, value int, utf8Mouse bool) []byte {
	if utf8Mouse && value > 255 {
		return append(out, string(rune(value))...)
	}
	return append(out, byte(value))
}
