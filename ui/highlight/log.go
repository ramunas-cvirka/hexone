// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package highlight

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

func buildLog(path, content string) Document {
	if !looksLikeStructuredLog(path, content) {
		return Document{}
	}
	lines := strings.Split(content, "\n")
	doc := Document{Lines: make([]Line, len(lines))}
	totalSpans := 0
	matchedLines := 0
	for i, line := range lines {
		spans, ok := logLine(line)
		if !ok {
			continue
		}
		doc.Lines[i].Spans = spans
		totalSpans += len(spans)
		if totalSpans > maxSpans {
			return Document{}
		}
		matchedLines++
	}
	if matchedLines == 0 {
		return Document{}
	}
	return doc
}

func looksLikeStructuredLog(path, content string) bool {
	strongPath := pathLooksLikeLog(path)
	strongLines := 0
	structuredLines := 0
	sampledLines := 0
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		sampledLines++
		sig := structuredLogLineSignature(line)
		if sig.strong() {
			strongLines++
		}
		if sig.structured() {
			structuredLines++
		}
		if sampledLines >= 32 {
			break
		}
	}
	switch {
	case strongLines >= 2:
		return true
	case strongPath && strongLines >= 1:
		return true
	case strongPath && structuredLines >= 2:
		return true
	default:
		return false
	}
}

type structuredLogSignature struct {
	timestamp bool
	level     bool
	bracket   bool
	fields    bool
	hex       bool
}

func (sig structuredLogSignature) structured() bool {
	return sig.timestamp && (sig.level || sig.fields || sig.bracket || sig.hex)
}

func (sig structuredLogSignature) strong() bool {
	return sig.timestamp && (sig.level || sig.fields || sig.hex)
}

func structuredLogLineSignature(line string) structuredLogSignature {
	sig := structuredLogSignature{}
	if matchLogTimestamp(line) == 0 {
		return sig
	}
	sig.timestamp = true
	rest := line[matchLogTimestamp(line):]
	rest = strings.TrimLeftFunc(rest, unicode.IsSpace)
	if levelLen, _, _ := matchLogLevel(rest); levelLen > 0 {
		sig.level = true
	}
	sig.bracket = strings.Contains(line, "[") && strings.Contains(line, "]")
	sig.hex = strings.Contains(line, "HEX:")
	sig.fields = logHasKeyValue(line)
	return sig
}

func pathLooksLikeLog(path string) bool {
	name := strings.ToLower(strings.TrimSpace(filepath.Base(path)))
	switch {
	case strings.HasSuffix(name, ".log"),
		strings.Contains(name, ".log."),
		strings.HasSuffix(name, ".out"),
		strings.Contains(name, ".out."),
		strings.HasSuffix(name, ".trace"),
		strings.Contains(name, "journal"):
		return true
	default:
		return false
	}
}

func logHasKeyValue(line string) bool {
	for i := 0; i < len(line); i++ {
		if !logKeyStart(line[i]) {
			continue
		}
		j := i + 1
		for j < len(line) && logKeyChar(line[j]) {
			j++
		}
		if j > i && j < len(line) && (line[j] == ':' || line[j] == '=') {
			return true
		}
		i = j
	}
	return false
}

func logLine(line string) ([]Span, bool) {
	prefixLen := matchLogTimestamp(line)
	if prefixLen == 0 {
		return nil, false
	}

	builder := structuredLogLineBuilder{
		line:  line,
		spans: make([]Span, 0, 16),
	}
	builder.emit(prefixLen, Comment)
	for builder.pos < len(line) {
		if n := consumeSpaces(line[builder.pos:]); n > 0 {
			builder.emit(n, Text)
			if levelLen, punctLen, role := matchLogLevel(line[builder.pos:]); levelLen > 0 {
				builder.emit(levelLen, role)
				if punctLen > 0 {
					builder.emit(punctLen, Punctuation)
				}
			}
			continue
		}
		if n := matchLogTimestamp(line[builder.pos:]); n > 0 {
			builder.emit(n, Comment)
			continue
		}
		if n, role := matchLogBracket(line[builder.pos:]); n > 0 {
			if n >= 2 {
				builder.emit(1, Punctuation)
				builder.emit(n-2, role)
				builder.emit(1, Punctuation)
			} else {
				builder.emit(n, role)
			}
			continue
		}
		if n := matchQuotedString(line[builder.pos:]); n > 0 {
			builder.emit(n, String)
			continue
		}
		if strings.HasPrefix(line[builder.pos:], "--") {
			builder.emit(2, Operator)
			continue
		}
		if keyLen, sepLen := matchLogKey(line[builder.pos:]); keyLen > 0 {
			builder.emit(keyLen, Attribute)
			if sepLen > 0 {
				role := Punctuation
				if line[builder.pos] == '=' {
					role = Operator
				}
				builder.emit(sepLen, role)
			}
			continue
		}
		if n, role := matchLogValueToken(line[builder.pos:]); n > 0 {
			builder.emit(n, role)
			continue
		}
		if logWordStart(line[builder.pos]) {
			builder.emit(consumeLogWord(line[builder.pos:]), Text)
			continue
		}
		if n := consumePunctuation(line[builder.pos:]); n > 0 {
			builder.emit(n, Text)
			continue
		}
		builder.emit(1, Text)
	}
	return builder.spans, true
}

type structuredLogLineBuilder struct {
	line  string
	pos   int
	col   int
	spans []Span
}

func (b *structuredLogLineBuilder) emit(n int, role Role) {
	if b == nil || n <= 0 || b.pos >= len(b.line) {
		return
	}
	end := b.pos + n
	if end > len(b.line) {
		end = len(b.line)
	}
	if end <= b.pos {
		return
	}
	part := b.line[b.pos:end]
	nextCol := b.col + utf8.RuneCountInString(part)
	b.spans = appendStructuredLogSpan(b.spans, Span{
		Role:      role,
		ByteStart: b.pos,
		ByteEnd:   end,
		ColStart:  b.col,
		ColEnd:    nextCol,
	})
	b.pos = end
	b.col = nextCol
}

func appendStructuredLogSpan(spans []Span, span Span) []Span {
	if span.ByteEnd <= span.ByteStart || span.ColEnd <= span.ColStart {
		return spans
	}
	if n := len(spans); n > 0 {
		last := &spans[n-1]
		if last.Role == span.Role && last.ByteEnd == span.ByteStart && last.ColEnd == span.ColStart {
			last.ByteEnd = span.ByteEnd
			last.ColEnd = span.ColEnd
			return spans
		}
	}
	return append(spans, span)
}

func consumeSpaces(s string) int {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func matchLogLevel(s string) (int, int, Role) {
	i := 0
	for i < len(s) && s[i] >= 'A' && s[i] <= 'Z' {
		i++
	}
	if i == 0 {
		return 0, 0, Text
	}
	level := s[:i]
	role, ok := roleForLogLevel(level)
	if !ok {
		return 0, 0, Text
	}
	punctLen := 0
	if i < len(s) && s[i] == ':' {
		punctLen = 1
	}
	return i, punctLen, role
}

func roleForLogLevel(level string) (Role, bool) {
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "TRACE":
		return Comment, true
	case "DEBUG":
		return Builtin, true
	case "INFO", "NOTICE":
		return Keyword, true
	case "WARN", "WARNING":
		return Preproc, true
	case "ERROR", "ERR", "FATAL", "PANIC", "CRITICAL":
		return Error, true
	default:
		return Text, false
	}
}

func matchLogTimestamp(s string) int {
	if len(s) < len("2006-01-02 15:04:05") {
		return 0
	}
	if !isDigits(s, 0, 4) || len(s) < 5 || s[4] != '-' {
		return 0
	}
	if !isDigits(s, 5, 2) || len(s) < 8 || s[7] != '-' {
		return 0
	}
	if !isDigits(s, 8, 2) || len(s) < 11 {
		return 0
	}
	sep := s[10]
	if sep != ' ' && sep != 'T' {
		return 0
	}
	if !isDigits(s, 11, 2) || len(s) < 14 || s[13] != ':' {
		return 0
	}
	if !isDigits(s, 14, 2) || len(s) < 17 || s[16] != ':' {
		return 0
	}
	if !isDigits(s, 17, 2) {
		return 0
	}
	i := 19
	if i < len(s) && s[i] == '.' {
		j := i + 1
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j == i+1 {
			return 0
		}
		i = j
	}
	if i < len(s) && (s[i] == 'Z' || s[i] == 'z') {
		i++
	}
	if i+6 <= len(s) && (s[i] == '+' || s[i] == '-') && isDigits(s, i+1, 2) && s[i+3] == ':' && isDigits(s, i+4, 2) {
		i += 6
	}
	return i
}

func isDigits(s string, start, count int) bool {
	if start < 0 || count <= 0 || start+count > len(s) {
		return false
	}
	for i := start; i < start+count; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func matchLogBracket(s string) (int, Role) {
	if s == "" || s[0] != '[' {
		return 0, Text
	}
	end := strings.IndexByte(s, ']')
	if end <= 0 {
		return 0, Text
	}
	content := strings.TrimSpace(s[1:end])
	role := Variable
	if content != "" && !strings.ContainsAny(content, " :<>") {
		role = Tag
	}
	return end + 1, role
}

func matchQuotedString(s string) int {
	if s == "" {
		return 0
	}
	quote := s[0]
	if quote != '"' && quote != '\'' {
		return 0
	}
	escaped := false
	for i := 1; i < len(s); i++ {
		if escaped {
			escaped = false
			continue
		}
		if s[i] == '\\' {
			escaped = true
			continue
		}
		if s[i] == quote {
			return i + 1
		}
	}
	return len(s)
}

func matchLogKey(s string) (int, int) {
	if s == "" || !logKeyStart(s[0]) {
		return 0, 0
	}
	i := 1
	for i < len(s) && logKeyChar(s[i]) {
		i++
	}
	if i >= len(s) {
		return 0, 0
	}
	switch s[i] {
	case ':', '=':
		return i, 1
	default:
		return 0, 0
	}
}

func logKeyStart(b byte) bool {
	return b == '_' || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func logKeyChar(b byte) bool {
	return logKeyStart(b) || (b >= '0' && b <= '9') || b == '.' || b == '-'
}

func matchLogValueToken(s string) (int, Role) {
	if n := matchHexBytes(s); n > 0 {
		return n, String
	}
	if n := matchIPPort(s); n > 0 {
		return n, Number
	}
	if n := matchSignedNumber(s); n > 0 {
		return n, Number
	}
	return 0, Text
}

func matchHexBytes(s string) int {
	if len(s) < 8 {
		return 0
	}
	i := 0
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		i = 2
	}
	start := i
	for i < len(s) && ((s[i] >= '0' && s[i] <= '9') || (s[i] >= 'a' && s[i] <= 'f') || (s[i] >= 'A' && s[i] <= 'F')) {
		i++
	}
	n := i - start
	if n < 8 || n%2 != 0 {
		return 0
	}
	return i
}

func matchIPPort(s string) int {
	i := 0
	for part := 0; part < 4; part++ {
		digits := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
		if digits == 0 {
			return 0
		}
		if part < 3 {
			if i >= len(s) || s[i] != '.' {
				return 0
			}
			i++
		}
	}
	if i < len(s) && s[i] == ':' {
		j := i + 1
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j > i+1 {
			i = j
		}
	}
	return i
}

func matchSignedNumber(s string) int {
	if s == "" {
		return 0
	}
	i := 0
	if s[i] == '+' || s[i] == '-' {
		i++
	}
	startDigits := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	if i == startDigits {
		return 0
	}
	return i
}

func logWordStart(b byte) bool {
	return logKeyStart(b) || (b >= '0' && b <= '9')
}

func consumeLogWord(s string) int {
	i := 0
	for i < len(s) && logKeyChar(s[i]) {
		i++
	}
	if i == 0 {
		for i < len(s) && s[i] != ' ' && s[i] != '\t' && s[i] != '[' && s[i] != ']' && s[i] != '"' && s[i] != '\'' {
			i++
		}
	}
	if i == 0 {
		return 1
	}
	return i
}

func consumePunctuation(s string) int {
	if s == "" {
		return 0
	}
	switch s[0] {
	case ',', '.', ';', '(', ')', '{', '}', '/', '\\', '<', '>', '|':
		return 1
	default:
		return 0
	}
}
