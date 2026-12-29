// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

// Package highlight finds the colours of source code and of log files.
package highlight

import (
	"context"
	"hexone/ui/kit"
	"image/color"
	"path/filepath"
	"strings"
	"unicode/utf8"

	chroma "github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

const (
	analyseBytes = 64 << 10
	maxLines     = 20000
	maxSpans     = 120000
)

type Role uint8

const (
	Text Role = iota
	Comment
	Keyword
	Type
	Function
	Builtin
	Variable
	String
	Number
	Operator
	Punctuation
	Tag
	Attribute
	Escape
	Preproc
	Error
)

type Span struct {
	Role      Role
	ByteStart int
	ByteEnd   int
	ColStart  int
	ColEnd    int
}

type Line struct {
	Spans []Span
}

type Document struct {
	Lines []Line
}

func (doc Document) Ready() bool {
	return len(doc.Lines) > 0
}

// line returns the coloured parts of a line, if it is known.
func (doc Document) Line(line int) ([]Span, bool) {
	if line < 0 || line >= len(doc.Lines) {
		return nil, false
	}
	return doc.Lines[line].Spans, true
}

// AfterEdit keeps unaffected highlighting visible while a
// debounced full-document reparse is pending. The edited line is adjusted for
// a single-line replacement; multiline edits temporarily render only their
// changed lines as plain text.
func AfterEdit(doc Document, oldChangedLines []string, startLine, endLine, startLocal, endLocal int, replacement string, newLines []string) Document {
	if !doc.Ready() || startLine < 0 || endLine < startLine || startLine > len(doc.Lines) {
		return Document{}
	}
	affected := strings.Count(replacement, "\n") + 1
	if affected < 1 || startLine+affected > len(newLines) {
		return Document{}
	}
	if len(oldChangedLines) == 1 && affected == 1 && len(doc.Lines) == len(newLines) && startLine < len(doc.Lines) {
		doc.Lines[startLine] = adjustLine(doc.Lines[startLine], oldChangedLines[0], startLocal, endLocal, replacement)
		return doc
	}
	next := Document{Lines: make([]Line, len(newLines))}
	copy(next.Lines[:startLine], doc.Lines[:min(startLine, len(doc.Lines))])

	oldSuffix := endLine + 1
	newSuffix := startLine + affected
	if oldSuffix < len(doc.Lines) && newSuffix < len(next.Lines) {
		copy(next.Lines[newSuffix:], doc.Lines[oldSuffix:])
	}
	for i := startLine; i < newSuffix; i++ {
		next.Lines[i] = plainLine(newLines[i])
	}
	return next
}

func adjustLine(line Line, oldText string, startByte, endByte int, replacement string) Line {
	if startByte < 0 || endByte < startByte || endByte > len(oldText) || strings.Contains(replacement, "\n") {
		return plainLine(oldText[:max(0, min(len(oldText), startByte))] + replacement + oldText[max(0, min(len(oldText), endByte)):])
	}
	oldRunes := []rune(oldText)
	roles := make([]Role, len(oldRunes))
	for _, span := range line.Spans {
		from := max(0, min(len(roles), span.ColStart))
		to := max(from, min(len(roles), span.ColEnd))
		for i := from; i < to; i++ {
			roles[i] = span.Role
		}
	}
	startCol := utf8.RuneCountInString(oldText[:startByte])
	endCol := utf8.RuneCountInString(oldText[:endByte])
	replacementRunes := []rune(replacement)
	replacementRole := Text
	if startCol > 0 && startCol-1 < len(roles) {
		replacementRole = roles[startCol-1]
	}
	if replacementRole == Text && endCol < len(roles) {
		replacementRole = roles[endCol]
	}
	if strings.TrimSpace(replacement) == "" {
		replacementRole = Text
	}
	newRoles := make([]Role, 0, len(roles)-(endCol-startCol)+len(replacementRunes))
	newRoles = append(newRoles, roles[:startCol]...)
	for range replacementRunes {
		newRoles = append(newRoles, replacementRole)
	}
	newRoles = append(newRoles, roles[endCol:]...)
	newText := oldText[:startByte] + replacement + oldText[endByte:]
	return lineFromRoles(newText, newRoles)
}

func plainLine(text string) Line {
	return lineFromRoles(text, make([]Role, utf8.RuneCountInString(text)))
}

func lineFromRoles(text string, roles []Role) Line {
	if text == "" {
		return Line{}
	}
	runes := []rune(text)
	if len(roles) != len(runes) {
		roles = make([]Role, len(runes))
	}
	var line Line
	byteStart := 0
	for colStart := 0; colStart < len(runes); {
		role := roles[colStart]
		colEnd := colStart + 1
		for colEnd < len(runes) && roles[colEnd] == role {
			colEnd++
		}
		byteEnd := byteStart + len(string(runes[colStart:colEnd]))
		appendSpan(&line, Span{Role: role, ByteStart: byteStart, ByteEnd: byteEnd, ColStart: colStart, ColEnd: colEnd})
		byteStart = byteEnd
		colStart = colEnd
	}
	return line
}

func Build(ctx context.Context, path, content string) Document {
	if strings.TrimSpace(content) == "" || strings.Count(content, "\n") >= maxLines {
		return Document{}
	}
	if doc := buildLog(path, content); doc.Ready() {
		return doc
	}
	lexer := lexerFor(path, content)
	if lexer == nil {
		return Document{}
	}
	iterator, err := chroma.Coalesce(lexer).Tokenise(nil, content)
	if err != nil {
		return Document{}
	}

	wantLines := strings.Count(content, "\n") + 1
	doc := Document{
		Lines: make([]Line, 1, wantLines),
	}

	line := 0
	bytePos := 0
	colPos := 0
	totalSpans := 0
	checkCountdown := 128

	for {
		if ctx != nil {
			checkCountdown--
			if checkCountdown <= 0 {
				checkCountdown = 128
				if err := ctx.Err(); err != nil {
					return Document{}
				}
			}
		}
		tok := iterator()
		if tok == chroma.EOF {
			break
		}
		value := tok.Value
		if value == "" {
			continue
		}
		role := roleForToken(tok.Type)
		for len(value) > 0 {
			split := strings.IndexByte(value, '\n')
			part := value
			hasNewline := false
			if split >= 0 {
				part = value[:split]
				hasNewline = true
			}
			if part != "" {
				endByte := bytePos + len(part)
				endCol := colPos + utf8.RuneCountInString(part)
				if appendSpan(&doc.Lines[line], Span{
					Role:      role,
					ByteStart: bytePos,
					ByteEnd:   endByte,
					ColStart:  colPos,
					ColEnd:    endCol,
				}) {
					totalSpans++
					if totalSpans > maxSpans {
						return Document{}
					}
				}
				bytePos = endByte
				colPos = endCol
			}
			if !hasNewline {
				break
			}
			line++
			if line >= len(doc.Lines) {
				doc.Lines = append(doc.Lines, Line{})
			}
			bytePos = 0
			colPos = 0
			value = value[split+1:]
		}
	}

	switch {
	case len(doc.Lines) > wantLines:
		doc.Lines = doc.Lines[:wantLines]
	case len(doc.Lines) < wantLines:
		doc.Lines = append(doc.Lines, make([]Line, wantLines-len(doc.Lines))...)
	}
	if !doc.Ready() {
		return Document{}
	}
	return doc
}

func BuildLive(path, content string) Document {
	if strings.TrimSpace(content) == "" || strings.Count(content, "\n") >= maxLines {
		return Document{}
	}
	return buildLog(path, content)
}

func appendSpan(line *Line, span Span) bool {
	if line == nil || span.ByteEnd <= span.ByteStart || span.ColEnd <= span.ColStart {
		return false
	}
	if n := len(line.Spans); n > 0 {
		last := &line.Spans[n-1]
		if last.Role == span.Role && last.ByteEnd == span.ByteStart && last.ColEnd == span.ColStart {
			last.ByteEnd = span.ByteEnd
			last.ColEnd = span.ColEnd
			return false
		}
	}
	line.Spans = append(line.Spans, span)
	return true
}

func lexerFor(path, content string) chroma.Lexer {
	matchName := strings.TrimSpace(path)
	if matchName == "" {
		matchName = "view"
	}
	// An explicit plain-text extension is a stronger signal than Chroma's
	// content analyser. Without this guard, code-like prose or logs saved as
	// .txt can be guessed as an unrelated language and colored unpredictably.
	if pathIsExplicitPlainText(matchName) {
		return nil
	}
	lexer := lexers.Match(matchName)
	if isFallbackLexer(lexer) {
		lexer = nil
	}
	if lexer == nil {
		base := filepath.Base(matchName)
		if base != matchName {
			lexer = lexers.Match(base)
			if isFallbackLexer(lexer) {
				lexer = nil
			}
		}
	}
	if lexer == nil && len(content) <= analyseBytes {
		lexer = lexers.Analyse(content)
		if isFallbackLexer(lexer) {
			lexer = nil
		}
	}
	return lexer
}

func pathIsExplicitPlainText(path string) bool {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(path))) {
	case ".txt", ".text":
		return true
	default:
		return false
	}
}

func isFallbackLexer(lexer chroma.Lexer) bool {
	if lexer == nil {
		return true
	}
	cfg := lexer.Config()
	if cfg == nil {
		return false
	}
	name := strings.ToLower(strings.TrimSpace(cfg.Name))
	return name == "" || name == "fallback" || name == "plaintext"
}

func roleForToken(tt chroma.TokenType) Role {
	switch {
	case tt == chroma.Error:
		return Error
	case tt == chroma.CommentPreproc || tt.InSubCategory(chroma.CommentPreproc):
		return Preproc
	case tt.InCategory(chroma.Comment):
		return Comment
	case tt == chroma.NameTag:
		return Tag
	case tt == chroma.NameAttribute || tt == chroma.NameDecorator:
		return Attribute
	case tt == chroma.LiteralStringEscape || tt == chroma.LiteralStringAffix || tt == chroma.LiteralStringInterpol:
		return Escape
	case tt == chroma.KeywordType || tt == chroma.KeywordDeclaration || tt.InSubCategory(chroma.KeywordType):
		return Type
	case tt.InCategory(chroma.Keyword):
		return Keyword
	case tt == chroma.NameFunction || tt == chroma.NameFunctionMagic || tt.InSubCategory(chroma.NameFunction):
		return Function
	case tt == chroma.NameBuiltin || tt == chroma.NameBuiltinPseudo || tt.InSubCategory(chroma.NameBuiltin):
		return Builtin
	case tt == chroma.NameVariable || tt == chroma.NameVariableClass || tt == chroma.NameVariableGlobal || tt == chroma.NameVariableInstance || tt == chroma.NameVariableMagic || tt.InSubCategory(chroma.NameVariable):
		return Variable
	case tt == chroma.NameClass || tt == chroma.NameNamespace || tt == chroma.NameException || tt == chroma.NameConstant || tt == chroma.NameEntity || tt == chroma.NameLabel:
		return Type
	case tt.InSubCategory(chroma.LiteralString):
		return String
	case tt.InSubCategory(chroma.LiteralNumber):
		return Number
	case tt.InCategory(chroma.Operator):
		return Operator
	case tt == chroma.Punctuation:
		return Punctuation
	default:
		return Text
	}
}

// Colors are the colours of the page that the text lies on.
type Colors struct {
	Background, Text, Muted, Error color.NRGBA
}

// tint is how a role is coloured: by how much its hue replaces the colour of
// the text.
type tint struct {
	hue    color.NRGBA
	amount float32
}

var tints = map[Role]tint{
	Keyword:   {color.NRGBA{R: 117, G: 167, B: 246, A: 255}, 0.74},
	Type:      {color.NRGBA{R: 100, G: 202, B: 212, A: 255}, 0.66},
	Function:  {color.NRGBA{R: 234, G: 196, B: 111, A: 255}, 0.68},
	Builtin:   {color.NRGBA{R: 191, G: 149, B: 244, A: 255}, 0.66},
	Variable:  {color.NRGBA{R: 232, G: 165, B: 118, A: 255}, 0.52},
	String:    {color.NRGBA{R: 135, G: 207, B: 138, A: 255}, 0.74},
	Number:    {color.NRGBA{R: 244, G: 146, B: 104, A: 255}, 0.74},
	Operator:  {color.NRGBA{R: 218, G: 223, B: 231, A: 255}, 0.22},
	Tag:       {color.NRGBA{R: 111, G: 183, B: 246, A: 255}, 0.7},
	Attribute: {color.NRGBA{R: 221, G: 184, B: 111, A: 255}, 0.64},
	Escape:    {color.NRGBA{R: 250, G: 206, B: 129, A: 255}, 0.78},
	Preproc:   {color.NRGBA{R: 205, G: 142, B: 239, A: 255}, 0.68},
}

// codeContrast is a little more than WCAG AA asks of text, because code is
// read closely.
const codeContrast = 5.0

// ColorOf returns the colour of a role, clear enough to read on the
// background.
func ColorOf(theme Colors, role Role) color.NRGBA {
	onLight := kit.Luminance(theme.Background) > kit.Luminance(theme.Text)
	switch role {
	case Comment:
		return tone(theme, kit.Mix(theme.Muted, color.NRGBA{R: 143, G: 177, B: 126, A: 255}, 0.58))
	case Punctuation:
		return tone(theme, kit.Mix(theme.Text, theme.Muted, 0.28))
	case Error:
		return theme.Error
	case Text:
		return theme.Text
	}
	tint, ok := tints[role]
	switch {
	case !ok:
		return theme.Text
	case onLight && role == Operator:
		return theme.Text
	case onLight:
		// Dark text would only muddy the hue, so deepen the hue itself.
		return kit.Readable(tint.hue, theme.Background, codeContrast)
	}
	return tone(theme, kit.Mix(theme.Text, tint.hue, tint.amount))
}

func tone(theme Colors, c color.NRGBA) color.NRGBA {
	c.A = 0xFF
	if kit.Luminance(theme.Background) > kit.Luminance(theme.Text) {
		return kit.Readable(c, theme.Background, codeContrast)
	}
	if kit.Contrast(theme.Background, c) < kit.Contrast(theme.Background, theme.Text)*0.62 {
		c = kit.Mix(theme.Text, c, 0.58)
		c.A = 0xFF
	}
	return c
}
