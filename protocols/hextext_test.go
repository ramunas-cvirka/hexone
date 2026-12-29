// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package protocols

import (
	"testing"
)

func TestParseHexText(t *testing.T) {
	for text, want := range map[string]string{
		"":                       "",
		"48656c6C6F":             "48 65 6C 6C 6F",
		"0x48, 0x65-6c:6c_6f":    "48 65 6C 6C 6F",
		"48 65 LF 6C 6C CRLF 6F": "48 65 6C 6C 6F",
		`48 65 \r\n 6C`:          "48 65 6C",
		"CF":                     "CF",
	} {
		got, err := ParseHexText(text)
		if err != nil || HexText(got) != want {
			t.Errorf("%q: %q %v, want %q", text, HexText(got), err, want)
		}
	}
	for _, text := range []string{"4", "48 6", "4G"} {
		if got, err := ParseHexText(text); err == nil {
			t.Errorf("%q gives % X, want an error", text, got)
		}
	}
}
