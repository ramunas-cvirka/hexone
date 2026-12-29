// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"strings"
	"unicode/utf8"
)

// Normalizer turns 8-bit control characters into the escape sequences that the
// parser knows, without touching UTF-8 text cut between two reads.
type Normalizer struct {
	pending []byte
}

func normalizeC1Controls(data []byte) []byte {
	var norm Normalizer
	return norm.Normalize(data)
}

func (n *Normalizer) Normalize(data []byte) []byte {
	var out []byte
	if len(n.pending) > 0 {
		merged := make([]byte, 0, len(n.pending)+len(data))
		merged = append(merged, n.pending...)
		merged = append(merged, data...)
		data = merged
		n.pending = n.pending[:0]
	}
	for i := 0; i < len(data); {
		b := data[i]
		if cont := continuationCount(b); cont > 0 {
			size := cont + 1
			if i+size > len(data) {
				n.pending = append(n.pending[:0], data[i:]...)
				if out == nil {
					return data[:i]
				}
				return out
			}
			seq := data[i : i+size]
			if utf8.Valid(seq) {
				if size == 2 && b == 0xc2 {
					if repl, ok := c1Replacement(seq[1]); ok {
						if out == nil {
							out = make([]byte, 0, len(data)+2)
							out = append(out, data[:i]...)
						}
						out = append(out, repl...)
						i += size
						continue
					}
				}
				if out != nil {
					out = append(out, seq...)
				}
				i += size
				continue
			}
		}
		repl, ok := c1Replacement(b)
		if !ok {
			if out != nil {
				out = append(out, b)
			}
			i++
			continue
		}
		if out == nil {
			out = make([]byte, 0, len(data)+2)
			out = append(out, data[:i]...)
		}
		out = append(out, repl...)
		i++
	}
	if out == nil {
		return data
	}
	return out
}

func continuationCount(b byte) int {
	switch {
	case b >= 0xc2 && b <= 0xdf:
		return 1
	case b >= 0xe0 && b <= 0xef:
		return 2
	case b >= 0xf0 && b <= 0xf4:
		return 3
	default:
		return 0
	}
}

func c1Replacement(b byte) ([]byte, bool) {
	switch b {
	case 0x84:
		return []byte{0x1b, 'D'}, true // IND
	case 0x85:
		return []byte{0x1b, 'E'}, true // NEL
	case 0x88:
		return []byte{0x1b, 'H'}, true // HTS
	case 0x8d:
		return []byte{0x1b, 'M'}, true // RI
	case 0x8e:
		return []byte{0x1b, 'N'}, true // SS2
	case 0x8f:
		return []byte{0x1b, 'O'}, true // SS3
	case 0x90:
		return []byte{0x1b, 'P'}, true // DCS
	case 0x98:
		return []byte{0x1b, 'X'}, true // SOS
	case 0x9b:
		return []byte{0x1b, '['}, true // CSI
	case 0x9c:
		return []byte{0x1b, '\\'}, true // ST
	case 0x9d:
		return []byte{0x1b, ']'}, true // OSC
	case 0x9e:
		return []byte{0x1b, '^'}, true // PM
	case 0x9f:
		return []byte{0x1b, '_'}, true // APC
	default:
		return nil, false
	}
}

// PasteBytes returns pasted text the way a program expects it.
func PasteBytes(text string, bracketed bool) []byte {
	text = strings.ReplaceAll(text, "\x00", "")
	if text == "" {
		return nil
	}
	if bracketed {
		text = pasteLineEndings(text, "\n")
		return []byte("\x1b[200~" + text + "\x1b[201~")
	}
	text = pasteLineEndings(text, "\r")
	return []byte(text)
}

func pasteLineEndings(text, newline string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if newline != "\n" {
		text = strings.ReplaceAll(text, "\n", newline)
	}
	return text
}
