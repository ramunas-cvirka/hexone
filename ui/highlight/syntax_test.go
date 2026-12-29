// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package highlight

import (
	"context"
	"strings"
	"testing"
)

const structuredLogSample = "2026-04-09 12:03:37  INFO: [e96bfd45: 5048] -- id: 111111111111762, time: 2026-04-09 09:03:35, lat: 54.90000, lon: 23.90000, speed: 32.39742, course: 90.0\n" +
	"2026-04-09 12:03:38  INFO: [e96bfd45: 5048 < 127.0.0.1:55977] [tcp] HEX: 68682a0102011111111111176210041c1e776966695f737369643a5465737441502c776966695f727373693a2d35300d0a\n" +
	"2026-04-09 12:03:38  INFO: [e96bfd45: 5048] -- id: 111111111111762, time: 2026-04-09 09:03:35, lat: 54.90000, lon: 23.90000, speed: 32.39742, course: 90.0, result: wifi_ssid:TestAP,wifi_rssi:-50"

func TestViewerBuildSyntaxDocumentForGoSource(t *testing.T) {
	content := "package main\n\nfunc main() {\n\tfmt.Println(\"hi\")\n}\n"
	doc := Build(context.Background(), "/tmp/main.go", content)
	if !doc.Ready() {
		t.Fatal("expected syntax document for Go source")
	}
	if got, want := len(doc.Lines), (strings.Count(content, "\n") + 1); got != want {
		t.Fatalf("syntax line count = %d, want %d", got, want)
	}
	if !syntaxLineHasNonTextSpan(doc, 0) {
		t.Fatal("expected highlighted spans on the package line")
	}
	if !syntaxLineHasRoleText(content, doc, 2, Function, "main") {
		t.Fatal("expected function-name highlight on line 2")
	}
	if !syntaxLineHasRoleText(content, doc, 3, String, "\"hi\"") {
		t.Fatal("expected string highlight on line 3")
	}
}

func TestViewerBuildSyntaxDocumentSkipsPlaintextFallback(t *testing.T) {
	doc := Build(context.Background(), "/tmp/notes.txt", "just some plain text\nnothing fancy")
	if doc.Ready() {
		t.Fatal("plain text fallback should not enable syntax highlighting")
	}
}

func TestViewerBuildSyntaxDocumentNeverGuessesLanguageForTxt(t *testing.T) {
	content := "package main\n\nfunc main() { println(\"looks like Go\") }\n"
	doc := Build(context.Background(), "/tmp/pasted-snippet.txt", content)
	if doc.Ready() {
		t.Fatal("an explicit .txt file should remain plain text even when its content resembles source code")
	}
}

func TestViewerBuildSyntaxDocumentForStructuredLogs(t *testing.T) {
	doc := Build(context.Background(), "/tmp/app.log", structuredLogSample)
	if !doc.Ready() {
		t.Fatal("expected syntax document for structured log content")
	}
	if !syntaxLineHasRoleText(structuredLogSample, doc, 0, Keyword, "INFO") {
		t.Fatal("expected INFO log level highlight on line 0")
	}
	if !syntaxLineHasRoleText(structuredLogSample, doc, 0, Attribute, "lat") {
		t.Fatal("expected key highlight for lat on line 0")
	}
	if !syntaxLineHasRoleText(structuredLogSample, doc, 0, Number, "54.90000") {
		t.Fatal("expected numeric highlight for lat value on line 0")
	}
	if !syntaxLineHasRoleText(structuredLogSample, doc, 1, Attribute, "HEX") {
		t.Fatal("expected HEX field highlight on line 1")
	}
	if !syntaxLineHasRoleText(structuredLogSample, doc, 1, String, "68682a0102011111111111176210041c1e776966695f737369643a5465737441502c776966695f727373693a2d35300d0a") {
		t.Fatal("expected hex payload highlight on line 1")
	}
}

func syntaxLineHasRoleText(content string, doc Document, line int, role Role, want string) bool {
	lines := strings.Split(content, "\n")
	if line < 0 || line >= len(lines) || line >= len(doc.Lines) {
		return false
	}
	lineText := lines[line]
	for _, span := range doc.Lines[line].Spans {
		if span.Role != role {
			continue
		}
		if span.ByteStart < 0 || span.ByteEnd > len(lineText) || span.ByteEnd <= span.ByteStart {
			continue
		}
		if lineText[span.ByteStart:span.ByteEnd] == want {
			return true
		}
	}
	return false
}

func syntaxLineHasNonTextSpan(doc Document, line int) bool {
	if line < 0 || line >= len(doc.Lines) {
		return false
	}
	for _, span := range doc.Lines[line].Spans {
		if span.Role != Text {
			return true
		}
	}
	return false
}
