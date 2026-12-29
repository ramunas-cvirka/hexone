// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package protocols

import (
	"encoding/hex"
	"errors"
	"strings"
)

// HexText returns the bytes as upper-case hex pairs with spaces between them.
func HexText(data []byte) string {
	var b strings.Builder
	for i := range data {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(hexBytesCompact(data[i : i+1]))
	}
	return b.String()
}

// ParseHexText reads bytes from hex text as people copy it: with separators,
// 0x before the bytes, and line ends that are real, escaped or spelled out.
func ParseHexText(text string) ([]byte, error) {
	digits := make([]byte, 0, len(text))
	for i := 0; i < len(text); i++ {
		if n := lineEndLen(text, i); n > 0 {
			i += n - 1
			continue
		}
		if text[i] == '0' && i+1 < len(text) && (text[i+1] == 'x' || text[i+1] == 'X') {
			i++
			continue
		}
		if isHex(text[i]) {
			digits = append(digits, text[i])
		}
	}
	if len(digits)%2 != 0 {
		return nil, errors.New("odd number of hex digits")
	}
	if len(digits) == 0 {
		return nil, nil
	}
	data := make([]byte, len(digits)/2)
	_, err := hex.Decode(data, digits)
	return data, err
}

// lineEndLen returns the length of a line end written as text at i, or 0. CF is
// a byte, so CR and LF count only when no hex digit touches them.
func lineEndLen(text string, i int) int {
	rest := text[i:]
	switch {
	case strings.HasPrefix(rest, `\r\n`):
		return 4
	case strings.HasPrefix(rest, `\n`), strings.HasPrefix(rest, `\r`):
		return 2
	}
	for _, name := range [...]string{"CRLF", "CR", "LF"} {
		if len(rest) < len(name) || !strings.EqualFold(rest[:len(name)], name) {
			continue
		}
		after := i + len(name)
		if (i == 0 || !isHex(text[i-1])) && (after >= len(text) || !isHex(text[after])) {
			return len(name)
		}
	}
	return 0
}
