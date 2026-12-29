// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"hexone/ui/kit"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

var testPage = Page{
	Background: color.NRGBA{R: 14, G: 19, B: 27, A: 255}, Text: color.NRGBA{R: 220, G: 226, B: 236, A: 255},
	Track: color.NRGBA{R: 1, A: 255}, Thumb: color.NRGBA{R: 2, A: 255}, ThumbHover: color.NRGBA{R: 3, A: 255},
	Size: 14,
}

func TestAClickOnALinkIsReported(t *testing.T) {
	st := &View{}
	st.SetSource("README.md", "[linked words that are easy to hit](https://example.test/page)\n")
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	router := new(input.Router)
	frame := func() Events {
		gtx := layout.Context{
			Ops: new(op.Ops), Source: router.Source(), Now: time.Now(),
			Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(600, 200)),
		}
		_, events := st.Layout(th, gtx, testPage)
		router.Frame(gtx.Ops)
		return events
	}
	if events := frame(); events != (Events{}) {
		t.Fatalf("untouched, the preview reports %+v", events)
	}
	at := f32.Pt(60, float32(spaceMD)+8)
	router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	link := ""
	for range 3 {
		if events := frame(); events.Link != "" {
			link = events.Link
		}
	}
	if link != "https://example.test/page" {
		t.Fatalf("clicked link %q", link)
	}

	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: at})
	if events := frame(); events.Menu == nil || *events.Menu != at.Round() || !events.Moved {
		t.Fatalf("a right click reports %+v", events)
	}
}

func TestLinksAreReadableOnAnyPage(t *testing.T) {
	ink, paper := color.NRGBA{R: 36, G: 28, B: 18, A: 255}, color.NRGBA{R: 224, G: 202, B: 144, A: 255}
	for _, page := range []Page{{Text: paper, Background: ink}, {Text: ink, Background: paper}} {
		link := colorsOf(page).link
		if got := kit.Contrast(link, page.Background); got < 4.5 {
			t.Errorf("a link on %v has contrast %.2f", page.Background, got)
		}
		if link.B < link.R+40 {
			t.Errorf("the link %v on %v is not blue", link, page.Background)
		}
	}
}

func TestViewerPathLooksMarkdown(t *testing.T) {
	tests := map[string]bool{
		"README.md":         true,
		"guide.MARKDOWN":    true,
		"notes.mdown":       true,
		"legacy.mkdn":       true,
		"readme.mdtext":     true,
		"markdown.txt":      false,
		"README":            false,
		"archive.md.backup": false,
	}
	for path, want := range tests {
		if got := IsMarkdown(path); got != want {
			t.Errorf("viewerPathLooksMarkdown(%q)=%v want %v", path, got, want)
		}
	}
}

func TestParseMarkdownDocumentSupportsGFMBlocksAndInlineStyles(t *testing.T) {
	source := []byte("# Project\n\nParagraph with *italic*, **bold**, ~~gone~~, `code`, and [docs](https://example.com).\n\n> quoted **text**\n\n- [x] shipped\n- [ ] pending\n\n| Name | Value |\n| --- | ---: |\n| alpha | 1 |\n\n```go\nfmt.Println(\"ok\")\n```\n")
	doc := parse(source)

	var heading, quote, list, table, code bool
	var allInline []inline
	var walk func([]element)
	walk = func(blocks []element) {
		for _, block := range blocks {
			switch block.kind {
			case blockHeading:
				heading = block.level == 1 && inlineText(block.inlines) == "Project"
			case blockQuote:
				quote = true
			case blockList:
				list = len(block.children) == 2
			case blockTable:
				table = len(block.rows) == 2 && block.rows[0].header && len(block.rows[1].cells) == 2
			case blockCode:
				code = block.language == "go" && strings.Contains(block.text, `fmt.Println("ok")`)
			}
			allInline = append(allInline, block.inlines...)
			for _, row := range block.rows {
				for _, cell := range row.cells {
					allInline = append(allInline, cell.inlines...)
				}
			}
			walk(block.children)
		}
	}
	walk(doc.blocks)
	if !heading || !quote || !list || !table || !code {
		t.Fatalf("parsed blocks heading=%v quote=%v list=%v table=%v code=%v", heading, quote, list, table, code)
	}

	var italic, bold, strike, inlineCode, link, checked, unchecked bool
	for _, inline := range allInline {
		italic = italic || inline.italic
		bold = bold || inline.bold
		strike = strike || inline.strike
		inlineCode = inlineCode || inline.code
		link = link || inline.link == "https://example.com"
		checked = checked || inline.text == "[x]"
		unchecked = unchecked || inline.text == "[ ]"
	}
	if !italic || !bold || !strike || !inlineCode || !link || !checked || !unchecked {
		t.Fatalf("parsed inline italic=%v bold=%v strike=%v code=%v link=%v checked=%v unchecked=%v", italic, bold, strike, inlineCode, link, checked, unchecked)
	}
}

func TestParseMarkdownDocumentDisplaysRawHTMLAsSource(t *testing.T) {
	doc := parse([]byte("<script>alert('no')</script>\n"))
	if len(doc.blocks) != 1 || doc.blocks[0].kind != blockCode {
		t.Fatalf("raw HTML blocks=%#v want one code block", doc.blocks)
	}
	if doc.blocks[0].language != "html" || !strings.Contains(doc.blocks[0].text, "<script>") {
		t.Fatalf("raw HTML preview=%#v", doc.blocks[0])
	}
}

func TestLayoutMarkdownPreviewSmoke(t *testing.T) {
	st := &View{page: testPage}
	st.SetSource("README.md", "# Preview\n\nA **native** Markdown preview.\n\n| A | B |\n|---|---|\n| 1 | 2 |\n")
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	gtx := layout.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(900, 600)),
		Now:         time.Now(),
	}
	dims, _ := st.Layout(th, gtx, testPage)
	if dims.Size.X != 900 || dims.Size.Y != 600 {
		t.Fatalf("preview dimensions=%v want (900,600)", dims.Size)
	}
}

func TestMarkdownBlockSelectionPreservesOriginalSourceSyntax(t *testing.T) {
	source := "# Heading\n\nParagraph with **bold**.\n\n- first\n- second\n\n```go\nfunc main() {}\n```\n"
	st := View{Source: source, doc: parse([]byte(source))}
	if len(st.doc.blocks) != 4 {
		t.Fatalf("top-level blocks=%d want 4", len(st.doc.blocks))
	}
	st.blockSelection = true
	st.selectionAnchor = 2
	st.selectionHead = 3
	want := "- first\n- second\n\n```go\nfunc main() {}\n```\n"
	if got := st.selectedSource(); got != want {
		t.Fatalf("selected Markdown source=%q want %q", got, want)
	}
	st.selectionAnchor, st.selectionHead = st.selectionHead, st.selectionAnchor
	if got := st.selectedSource(); got != want {
		t.Fatalf("reverse selected Markdown source=%q want %q", got, want)
	}
}

func TestMarkdownLineSelectionCopiesIndividualListAndTableRows(t *testing.T) {
	source := "- first\n- second\n- third\n\n| Name | Value |\n| --- | --- |\n| alpha | 1 |\n| beta | 2 |\n"
	st := View{Source: source, doc: parse([]byte(source))}
	if len(st.doc.blocks) != 2 {
		t.Fatalf("top-level blocks=%d want 2", len(st.doc.blocks))
	}
	st.blockSelection = true
	st.lineSelection = true
	st.selectionAnchor, st.selectionHead = 0, 0
	st.selectionAnchorLine, st.selectionHeadLine = 1, 1
	if got, want := st.selectedSource(), "- second\n"; got != want {
		t.Fatalf("selected list line=%q want %q", got, want)
	}

	st.selectionAnchor, st.selectionHead = 1, 1
	st.selectionAnchorLine, st.selectionHeadLine = 0, 0
	if got, want := st.selectedSource(), "| Name | Value |\n| --- | --- |\n"; got != want {
		t.Fatalf("selected table header=%q want %q", got, want)
	}
	st.selectionAnchorLine, st.selectionHeadLine = 2, 1
	if got, want := st.selectedSource(), "| alpha | 1 |\n| beta | 2 |\n"; got != want {
		t.Fatalf("reverse selected table rows=%q want %q", got, want)
	}
}

func TestMarkdownQuoteSelectionWeightsWrappedSourceLines(t *testing.T) {
	source := "> Laikai iš nupirktų bilietų pažymėti **paryškintai**.  \n" +
		"> Atstumai tarp viešbučių ir stočių yra apytiksliai.  \n" +
		"> Traukinių peronus ir galimus tvarkaraščio pakeitimus patikrinti kelionės išvakarėse ir dar kartą kelionės dieną.\n"
	st := View{page: testPage, Source: source, doc: parse([]byte(source))}
	if len(st.doc.blocks) != 1 || st.doc.blocks[0].kind != blockQuote {
		t.Fatalf("quote blocks=%#v", st.doc.blocks)
	}
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	gtx := layout.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(480, 600)),
		Now:         time.Now(),
	}
	weights := st.measureLineWeights(th, gtx, 0)
	if len(weights) != 3 || weights[2] <= weights[1] || weights[0] == weights[1] && weights[1] == weights[2] {
		t.Fatalf("quote line weights=%v want wrapped lines to receive additional height", weights)
	}
	st.blockLineWeights = [][]int{weights}
	total := 0
	for _, weight := range weights {
		total += weight
	}
	st.visibleBlockRects = []visibleBlock{{
		index:       0,
		rect:        image.Rect(0, 0, 480, total),
		contentRect: image.Rect(0, 0, 480, total),
	}}
	secondLineY := weights[0] + weights[1]/2
	block, line, ok := st.selectionPointAt(image.Pt(100, secondLineY), false)
	if !ok || block != 0 || line != 1 {
		t.Fatalf("second quote line hit=(%d,%d,%v), weights=%v", block, line, ok, weights)
	}
}

func TestMarkdownBlockGapUsesConsistentVerticalRhythm(t *testing.T) {
	paragraph := element{kind: blockParagraph}
	heading := element{kind: blockHeading}
	rule := element{kind: blockRule}
	if got := blockGap(paragraph, paragraph, 0); got != spaceMD {
		t.Fatalf("top-level paragraph gap=%v want %v", got, spaceMD)
	}
	if got := blockGap(paragraph, heading, 0); got != spaceLG {
		t.Fatalf("gap before heading=%v want %v", got, spaceLG)
	}
	if got := blockGap(paragraph, rule, 0); got != spaceLG {
		t.Fatalf("gap before rule=%v want %v", got, spaceLG)
	}
	if got := blockGap(paragraph, paragraph, 1); got != unit.Dp(12) {
		t.Fatalf("nested paragraph gap=%v want 12dp", got)
	}
	if got := blockGap(paragraph, element{kind: blockList}, 1); got != spaceSM {
		t.Fatalf("nested structural gap=%v want %v", got, spaceSM)
	}
}

func inlineText(inlines []inline) string {
	var b strings.Builder
	for _, inline := range inlines {
		b.WriteString(inline.text)
	}
	return b.String()
}

func codeLayoutContext(maxWidth int) layout.Context {
	return layout.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(maxWidth, 4000)},
		Now:         time.Now(),
	}
}

func TestMarkdownListStyleUsesViewerScrollTheme(t *testing.T) {
	th := material.NewTheme()
	st := &View{page: testPage}
	style := st.listStyle(th, &widget.List{})
	if style.ScrollbarStyle.Track.Color != testPage.Track {
		t.Fatalf("track color=%v want the page's %v", style.ScrollbarStyle.Track.Color, testPage.Track)
	}
	if style.ScrollbarStyle.Indicator.Color != testPage.Thumb {
		t.Fatalf("indicator color=%v want the page's %v", style.ScrollbarStyle.Indicator.Color, testPage.Thumb)
	}
	if style.ScrollbarStyle.Indicator.HoverColor != testPage.ThumbHover {
		t.Fatalf("indicator hover color=%v want the page's %v", style.ScrollbarStyle.Indicator.HoverColor, testPage.ThumbHover)
	}
}

func TestLayoutMarkdownCodeReservesScrollbarStripWhenOverflowing(t *testing.T) {
	st := &View{page: testPage}
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	colors := colorsOf(testPage)
	line := strings.Repeat("x", 200) + "\n"
	fitting := st.layoutCode(th, codeLayoutContext(4000), element{id: 1, kind: blockCode, text: line}, colors)
	overflowing := st.layoutCode(th, codeLayoutContext(600), element{id: 2, kind: blockCode, text: line}, colors)
	gtx := codeLayoutContext(600)
	strip := gtx.Dp(st.listStyle(th, &widget.List{}).Width())
	if overflowing.Size.Y != fitting.Size.Y+strip {
		t.Fatalf("overflowing code height=%d want fitting height %d plus %dpx scrollbar strip below the text",
			overflowing.Size.Y, fitting.Size.Y, strip)
	}
}

func TestMarkdownFencedCodeSourceLinesAlignWithRenderedLines(t *testing.T) {
	const source = "```sh\nfirst --flag\nsecond --flag\nthird --flag\n```\n"
	st := &View{}
	st.SetSource("README.md", source)
	lines := st.blockSourceLines(0)
	// A fenced block renders exactly its code lines, so the selectable source
	// lines must match one-to-one or pointer positions map to the wrong line.
	if len(lines) != 3 {
		t.Fatalf("fenced code selectable lines=%d want 3 rendered code lines", len(lines))
	}
	want := []string{"```sh\nfirst --flag\n", "second --flag\n", "third --flag\n```\n"}
	for index, line := range lines {
		if got := source[line.start:line.end]; got != want[index] {
			t.Fatalf("line %d=%q want %q", index, got, want[index])
		}
	}
}

func TestMarkdownCodeSelectionWeightsFollowRenderedRows(t *testing.T) {
	st := &View{page: testPage}
	st.SetSource("README.md", "```sh\nalpha --flag\nbeta --flag\ngamma --flag\n```\n")
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	// The first pass records the rendered code geometry; the second weighs the
	// selection lines with it.
	for range 2 {
		st.Layout(th, layout.Context{
			Ops:         new(op.Ops),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(900, 600)),
			Now:         time.Now(),
		}, testPage)
	}
	weights := st.blockLineWeights[0]
	if len(weights) != 3 {
		t.Fatalf("code selection weights=%v want one per rendered row", weights)
	}
	// The outer rows carry the box padding, so only the middle row weighs a
	// bare line height.
	if weights[1] >= weights[0] || weights[1] >= weights[2] {
		t.Fatalf("weights=%v want the padding charged to the first and last rows", weights)
	}
	_, total := selectionWeightOffset(weights, len(weights))
	if diff := total - st.blockContentSize[0]; diff > len(weights) || diff < -len(weights) {
		t.Fatalf("weights total=%d want the rendered block height %d", total, st.blockContentSize[0])
	}
}

func TestLayoutMarkdownCodeOmitsLanguageCaption(t *testing.T) {
	st := &View{page: testPage}
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	colors := colorsOf(testPage)
	text := "echo hello\n"
	plain := st.layoutCode(th, codeLayoutContext(600), element{id: 1, kind: blockCode, text: text}, colors)
	tagged := st.layoutCode(th, codeLayoutContext(600), element{id: 2, kind: blockCode, language: "sh", text: text}, colors)
	if tagged.Size != plain.Size {
		t.Fatalf("language-tagged code block dims=%v want %v (no language caption rendered)", tagged.Size, plain.Size)
	}
}
