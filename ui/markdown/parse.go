// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"html"
	"strings"

	"github.com/yuin/goldmark"
	gast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	gmtext "github.com/yuin/goldmark/text"
)

type builder struct {
	source []byte
	nextID int
}

func (b *builder) id() int {
	b.nextID++
	return b.nextID
}

func parse(source []byte) document {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.Footnote),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)
	root := md.Parser().Parse(gmtext.NewReader(source))
	builder := builder{source: source}
	type blockGroup struct {
		start  int
		blocks []element
	}
	groups := make([]blockGroup, 0, root.ChildCount())
	for child := root.FirstChild(); child != nil; child = child.NextSibling() {
		blocks := builder.block(child)
		if len(blocks) == 0 {
			continue
		}
		groups = append(groups, blockGroup{start: nodeSourceStart(child, source), blocks: blocks})
	}
	var blocks []element
	for index, group := range groups {
		end := len(source)
		if index+1 < len(groups) {
			end = groups[index+1].start
		}
		if end < group.start {
			end = group.start
		}
		for _, block := range group.blocks {
			block.sourceStart = group.start
			block.sourceEnd = end
			blocks = append(blocks, block)
		}
	}
	return document{blocks: blocks}
}

func nodeSourceStart(node gast.Node, source []byte) int {
	start := len(source)
	var visit func(gast.Node)
	visit = func(current gast.Node) {
		if pos := current.Pos(); pos >= 0 && pos < start {
			start = pos
		}
		if current.Type() == gast.TypeBlock {
			lines := current.Lines()
			for index := range lines.Len() {
				if segment := lines.At(index); segment.Start >= 0 && segment.Start < start {
					start = segment.Start
				}
			}
		}
		for child := current.FirstChild(); child != nil; child = child.NextSibling() {
			visit(child)
		}
	}
	visit(node)
	if fenced, ok := node.(*gast.FencedCodeBlock); ok && fenced.Info != nil && fenced.Info.Segment.Start < start {
		start = fenced.Info.Segment.Start
	}
	if start < 0 || start > len(source) {
		start = 0
	}
	start = sourceLineStart(source, start)
	if _, ok := node.(*gast.FencedCodeBlock); ok && !sourceLineLooksFence(source, start) && start > 0 {
		previous := sourceLineStart(source, start-1)
		if sourceLineLooksFence(source, previous) {
			start = previous
		}
	}
	return start
}

func sourceLineStart(source []byte, offset int) int {
	offset = min(max(offset, 0), len(source))
	for offset > 0 && source[offset-1] != '\n' {
		offset--
	}
	return offset
}

func sourceLineLooksFence(source []byte, start int) bool {
	if start < 0 || start >= len(source) {
		return false
	}
	end := start
	for end < len(source) && source[end] != '\n' {
		end++
	}
	line := strings.TrimSpace(string(source[start:end]))
	return strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~")
}

func (b *builder) blocks(parent gast.Node) []element {
	var out []element
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		out = append(out, b.block(child)...)
	}
	return out
}

func (b *builder) block(node gast.Node) []element {
	switch n := node.(type) {
	case *gast.Paragraph:
		return []element{{id: b.id(), kind: blockParagraph, inlines: b.inlines(n)}}
	case *gast.TextBlock:
		return []element{{id: b.id(), kind: blockParagraph, inlines: b.inlines(n)}}
	case *gast.Heading:
		return []element{{id: b.id(), kind: blockHeading, level: n.Level, inlines: b.inlines(n)}}
	case *gast.ThematicBreak:
		return []element{{id: b.id(), kind: blockRule}}
	case *gast.CodeBlock:
		return []element{{id: b.id(), kind: blockCode, text: string(n.Lines().Value(b.source))}}
	case *gast.FencedCodeBlock:
		return []element{{
			id:       b.id(),
			kind:     blockCode,
			language: strings.TrimSpace(string(n.Language(b.source))),
			text:     string(n.Lines().Value(b.source)),
		}}
	case *gast.HTMLBlock:
		// Raw HTML is intentionally displayed as source. Native preview never
		// executes document-controlled markup.
		return []element{{id: b.id(), kind: blockCode, language: "html", text: string(n.Lines().Value(b.source))}}
	case *gast.Blockquote:
		return []element{{id: b.id(), kind: blockQuote, children: b.blocks(n)}}
	case *gast.List:
		start := n.Start
		if start < 1 {
			start = 1
		}
		return []element{{id: b.id(), kind: blockList, ordered: n.IsOrdered(), start: start, children: b.blocks(n)}}
	case *gast.ListItem:
		return []element{{id: b.id(), kind: blockListItem, children: b.blocks(n)}}
	case *extast.Table:
		return []element{b.table(n)}
	default:
		return b.blocks(node)
	}
}

func (b *builder) table(table *extast.Table) element {
	block := element{id: b.id(), kind: blockTable}
	for rowNode := table.FirstChild(); rowNode != nil; rowNode = rowNode.NextSibling() {
		row := tableRow{}
		switch rowNode.(type) {
		case *extast.TableHeader:
			row.header = true
		case *extast.TableRow:
		default:
			continue
		}
		for cellNode := rowNode.FirstChild(); cellNode != nil; cellNode = cellNode.NextSibling() {
			cell, ok := cellNode.(*extast.TableCell)
			if !ok {
				continue
			}
			row.cells = append(row.cells, tableCell{inlines: b.inlines(cell)})
		}
		block.rows = append(block.rows, row)
	}
	return block
}

type inlineStyle struct {
	bold   bool
	italic bool
	strike bool
	code   bool
	link   string
}

func (b *builder) inlines(parent gast.Node) []inline {
	var out []inline
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		b.collectInline(child, inlineStyle{}, &out)
	}
	return out
}

func (b *builder) collectInline(node gast.Node, style inlineStyle, out *[]inline) {
	switch n := node.(type) {
	case *gast.Text:
		value := string(n.Value(b.source))
		if !n.IsRaw() {
			value = html.UnescapeString(value)
		}
		b.appendInline(out, value, style, "", n.HardLineBreak())
		if n.SoftLineBreak() {
			b.appendInline(out, " ", style, "", false)
		}
		return
	case *gast.String:
		b.appendInline(out, html.UnescapeString(string(n.Value)), style, "", false)
		return
	case *gast.Emphasis:
		if n.Level >= 2 {
			style.bold = true
		} else {
			style.italic = true
		}
	case *gast.CodeSpan:
		style.code = true
	case *gast.Link:
		style.link = strings.TrimSpace(string(n.Destination))
	case *gast.Image:
		alt := strings.TrimSpace(b.plainInlineText(n))
		if alt == "" {
			alt = "image"
		}
		*out = append(*out, inline{id: b.id(), text: alt, image: strings.TrimSpace(string(n.Destination))})
		return
	case *gast.AutoLink:
		destination := string(n.URL(b.source))
		if n.AutoLinkType == gast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(destination), "mailto:") {
			destination = "mailto:" + destination
		}
		style.link = destination
		b.appendInline(out, string(n.Label(b.source)), style, "", false)
		return
	case *gast.RawHTML:
		b.appendInline(out, string(n.Segments.Value(b.source)), inlineStyle{code: true}, "", false)
		return
	case *extast.Strikethrough:
		style.strike = true
	case *extast.TaskCheckBox:
		mark := "[ ]"
		if n.IsChecked {
			mark = "[x]"
		}
		b.appendInline(out, mark, inlineStyle{bold: true}, "", false)
		return
	}
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		b.collectInline(child, style, out)
	}
}

func (b *builder) appendInline(out *[]inline, value string, style inlineStyle, image string, hardEnd bool) {
	if value == "" && !hardEnd {
		return
	}
	*out = append(*out, inline{
		id: b.id(), text: value, image: image, hardEnd: hardEnd,
		link: style.link, bold: style.bold, italic: style.italic, strike: style.strike, code: style.code,
	})
}

func (b *builder) plainInlineText(parent gast.Node) string {
	var parts []string
	_ = gast.Walk(parent, func(node gast.Node, entering bool) (gast.WalkStatus, error) {
		if !entering || node == parent {
			return gast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *gast.Text:
			parts = append(parts, string(n.Value(b.source)))
		case *gast.String:
			parts = append(parts, string(n.Value))
		}
		return gast.WalkContinue, nil
	})
	return html.UnescapeString(strings.Join(parts, ""))
}
