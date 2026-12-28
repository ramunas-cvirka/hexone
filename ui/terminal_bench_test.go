// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strings"
	"testing"
)

const terminalBenchLine = "\x1b[32mPASS\x1b[0m  file manager  tests finished successfully   /source/tests/fixture/subdir/results.txt  2026-01-02\r\n"

func benchmarkTerminalSession() *terminalSession {
	s := newTerminalSession(nil)
	s.resize(30, 200)
	s.writeOutput([]byte(strings.Repeat(terminalBenchLine, 45)))
	return s
}

func BenchmarkTerminalOutput(b *testing.B) {
	s := benchmarkTerminalSession()
	line := []byte("\x1b[32mPASS\x1b[0m  file manager  tests finished successfully\r\n")
	b.ReportAllocs()
	for b.Loop() {
		s.writeOutput(line)
	}
}

func BenchmarkTerminalResize(b *testing.B) {
	s := benchmarkTerminalSession()
	n := 0
	b.ReportAllocs()
	for b.Loop() {
		s.resize(30, 200+n%2)
		n++
	}
}
