// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

// Package markdown shows a rendered Markdown document.
package markdown

import (
	"fmt"
	"hexone/ui/kit"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type blockKind uint8

const (
	blockParagraph blockKind = iota
	blockHeading
	blockCode
	blockQuote
	blockList
	blockListItem
	blockRule
	blockTable
)

type inline struct {
	id      int
	text    string
	link    string
	image   string
	bold    bool
	italic  bool
	strike  bool
	code    bool
	hardEnd bool
}

type tableCell struct {
	inlines []inline
}

type tableRow struct {
	header bool
	cells  []tableCell
}

type element struct {
	id       int
	kind     blockKind
	level    int
	ordered  bool
	start    int
	language string
	text     string
	inlines  []inline
	children []element
	rows     []tableRow

	sourceStart int
	sourceEnd   int
}

type document struct {
	blocks []element
}

type linkState struct {
	click       widget.Clickable
	destination string
}

// Page is how the preview looks.
type Page struct {
	Background, Text, Muted, Heading, Accent, Selection color.NRGBA
	Track, Thumb, ThumbHover                            color.NRGBA

	Face, CodeFace font.Typeface
	Size           unit.Sp
}

// Events is what the user did in the preview during a frame.
type Events struct {
	Moved bool         // scrolled, selected or opened the menu
	Menu  *image.Point // where a context menu was asked for
	Link  string       // the target of a link that was clicked
}

// View shows a Markdown document.
type View struct {
	page   Page
	events Events

	Detected  bool
	path      string
	Source    string
	doc       document
	list      widget.List
	selectAll bool

	links      map[string]*linkState
	tableLists map[int]*widget.List
	codeLists  map[int]*widget.List

	// scrollLists holds the horizontal scrollbars that were actually laid out
	// on the previous frame, so a press on one is left to the scrollbar
	// instead of starting a text selection.
	scrollLists []*widget.List
	codeMetrics map[int]codeMetrics

	selectionTag        struct{}
	selectionViewport   image.Rectangle
	blockHeights        []int
	blockContentTop     []int
	blockContentSize    []int
	blockLineWeights    [][]int
	visibleBlockRects   []visibleBlock
	selectingBlocks     bool
	blockSelection      bool
	lineSelection       bool
	selectionID         pointer.ID
	selectionAnchor     int
	selectionAnchorLine int
	selectionHead       int
	selectionHeadLine   int
	selectionDragPos    image.Point
	selectionAutoDir    int
	selectionAutoStep   float32
	selectionAutoAt     time.Time
}

// codeMetrics records the rendered geometry of a code block so the
// selection line mapping can follow the code rows instead of spreading evenly
// across the padding and the horizontal scrollbar strip.
type codeMetrics struct {
	padTop     int
	padBottom  int
	lineHeight int
}

func IsMarkdown(path string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(path)))
	switch ext {
	case ".md", ".markdown", ".mdown", ".mkd", ".mkdn", ".mdtext":
		return true
	default:
		return false
	}
}

func (st *View) Initialize(path string) {
	if st == nil {
		return
	}
	st.Detected = IsMarkdown(path)
	st.path = path
	st.list.Axis = layout.Vertical
	st.ensureMaps()
}

func (st *View) ensureMaps() {
	if st.links == nil {
		st.links = make(map[string]*linkState)
	}
	if st.tableLists == nil {
		st.tableLists = make(map[int]*widget.List)
	}
	if st.codeLists == nil {
		st.codeLists = make(map[int]*widget.List)
	}
	if st.codeMetrics == nil {
		st.codeMetrics = make(map[int]codeMetrics)
	}
}

// scrollbarEngaged reports whether the pointer is on a scrollbar or already
// dragging it, in which case the pointer belongs to the scrollbar.
func scrollbarEngaged(bar *widget.Scrollbar) bool {
	return bar != nil && (bar.Dragging() || bar.TrackHovered() || bar.IndicatorHovered())
}

// pointerOnScrollLists reports whether the pointer is on one of the horizontal
// scrollbars rendered inside code blocks or tables.
func (st *View) pointerOnScrollLists() bool {
	if st == nil {
		return false
	}
	for _, list := range st.scrollLists {
		if list != nil && scrollbarEngaged(&list.Scrollbar) {
			return true
		}
	}
	return false
}

func (st *View) SetSource(path, source string) {
	if st == nil {
		return
	}
	st.list.Axis = layout.Vertical
	detected := IsMarkdown(path)
	pathChanged := st.path != path
	if st.Detected == detected && !pathChanged && st.Source == source {
		return
	}
	st.Detected = detected
	st.path = path
	st.Source = source
	if pathChanged {
		st.list.Position = layout.Position{}
	}
	st.links = make(map[string]*linkState)
	st.selectAll = false
	st.tableLists = make(map[int]*widget.List)
	st.codeLists = make(map[int]*widget.List)
	st.codeMetrics = make(map[int]codeMetrics)
	st.scrollLists = nil
	st.blockHeights = nil
	st.blockContentTop = nil
	st.blockContentSize = nil
	st.blockLineWeights = nil
	st.visibleBlockRects = nil
	st.stopBlockSelectionDrag()
	st.blockSelection = false
	st.lineSelection = false
	st.selectionAnchor = -1
	st.selectionAnchorLine = -1
	st.selectionHead = -1
	st.selectionHeadLine = -1
	if !detected {
		st.doc = document{}
		return
	}
	st.doc = parse([]byte(source))
}

func (st *View) ScrollByKey(name key.Name) bool {
	if st == nil || len(st.doc.blocks) == 0 {
		return false
	}
	before := st.list.Position
	switch name {
	case key.NameUpArrow:
		st.list.ScrollBy(-1)
	case key.NameDownArrow:
		st.list.ScrollBy(1)
	case key.NamePageUp:
		st.list.ScrollBy(-float32(max(1, st.list.Position.Count-1)))
	case key.NamePageDown:
		st.list.ScrollBy(float32(max(1, st.list.Position.Count-1)))
	case key.NameHome:
		st.list.ScrollTo(0)
	case key.NameEnd:
		st.list.ScrollToEnd = true
		st.list.Position.BeforeEnd = false
	default:
		return false
	}
	return st.list.Position != before || name == key.NameEnd
}

type renderToken struct {
	inline      inline
	text        string
	spaceBefore bool
	breakAfter  bool
	key         string
}

func tokens(blockID int, inlines []inline) []renderToken {
	var out []renderToken
	pendingSpace := false
	for _, in := range inlines {
		if in.image != "" || in.code {
			text := strings.TrimSpace(in.text)
			if in.image != "" {
				text = "▧ " + text
			}
			if text != "" {
				out = append(out, renderToken{
					inline: in, text: text, spaceBefore: pendingSpace && len(out) > 0,
					breakAfter: in.hardEnd, key: fmt.Sprintf("%d:%d:0", blockID, in.id),
				})
				pendingSpace = false
			}
			continue
		}
		var word []rune
		wordIndex := 0
		flush := func() {
			if len(word) == 0 {
				return
			}
			out = append(out, renderToken{
				inline: in, text: string(word), spaceBefore: pendingSpace && len(out) > 0,
				key: fmt.Sprintf("%d:%d:%d", blockID, in.id, wordIndex),
			})
			wordIndex++
			word = word[:0]
			pendingSpace = false
		}
		for _, r := range in.text {
			if unicode.IsSpace(r) {
				flush()
				pendingSpace = true
				continue
			}
			word = append(word, r)
		}
		flush()
		if in.hardEnd && len(out) > 0 {
			out[len(out)-1].breakAfter = true
			pendingSpace = false
		}
	}
	return out
}

type palette struct {
	text, muted, heading, link               color.NRGBA
	codeBg, codeBorder, quoteBg, quoteBorder color.NRGBA
	tableHeader, tableCell, tableBorder      color.NRGBA
}

const (
	spaceXS unit.Dp = 4
	spaceSM unit.Dp = 8
	spaceMD unit.Dp = 16
	spaceLG unit.Dp = 24
)

func blockGap(current, next element, depth int) unit.Dp {
	if depth <= 0 {
		if next.kind == blockHeading || current.kind == blockRule || next.kind == blockRule {
			return spaceLG
		}
		return spaceMD
	}
	if next.kind == blockHeading || current.kind == blockRule || next.kind == blockRule {
		return spaceMD
	}
	if current.kind == blockParagraph && next.kind == blockParagraph {
		return unit.Dp(12)
	}
	return spaceSM
}

func colorsOf(page Page) palette {
	link := color.NRGBA{R: 72, G: 190, B: 255, A: 255}
	if kit.Luminance(page.Background) < kit.Luminance(page.Text) {
		link = kit.Mix(page.Text, link, 0.72)
	}
	link.A = 255
	link = kit.Readable(link, page.Background, 4.5)
	return palette{
		text: page.Text, muted: page.Muted, heading: page.Heading, link: link,
		codeBg:      kit.Mix(page.Background, page.Text, 0.055),
		codeBorder:  kit.Mix(page.Background, page.Text, 0.22),
		quoteBg:     kit.Mix(page.Background, page.Accent, 0.07),
		quoteBorder: kit.Mix(page.Background, page.Accent, 0.52),
		tableHeader: kit.Mix(page.Background, page.Text, 0.10),
		tableCell:   kit.Mix(page.Background, page.Text, 0.035),
		tableBorder: kit.Mix(page.Background, page.Text, 0.20),
	}
}

// Layout draws the document and returns what the user did in it.
func (st *View) Layout(th *material.Theme, gtx layout.Context, page Page) (layout.Dimensions, Events) {
	st.page = page
	st.events = Events{}
	dims := st.layoutPage(th, gtx)
	return dims, st.events
}

func (st *View) layoutPage(th *material.Theme, gtx layout.Context) layout.Dimensions {
	st.ensureMaps()
	colors := colorsOf(st.page)
	style := st.listStyle(th, &st.list)
	style.AnchorStrategy = material.Occupy
	st.selectionViewport = image.Rectangle{Max: gtx.Constraints.Max}
	st.handleSelection(gtx)
	if st.runBlockSelectionAutoScroll(gtx.Now) {
		st.events.Moved = true
		gtx.Execute(op.InvalidateCmd{})
	}

	if len(st.doc.blocks) == 0 {
		label := material.Body1(th, "Empty Markdown document")
		label.Font.Typeface = st.page.Face
		label.TextSize = st.page.Size
		label.Color = colors.muted
		return layout.Center.Layout(gtx, label.Layout)
	}
	if len(st.blockHeights) != len(st.doc.blocks) {
		st.blockHeights = make([]int, len(st.doc.blocks))
		st.blockContentTop = make([]int, len(st.doc.blocks))
		st.blockContentSize = make([]int, len(st.doc.blocks))
		st.blockLineWeights = make([][]int, len(st.doc.blocks))
	}
	if len(st.blockLineWeights) != len(st.doc.blocks) {
		st.blockLineWeights = make([][]int, len(st.doc.blocks))
	}
	selectionArea := clip.Rect(st.selectionViewport).Push(gtx.Ops)
	event.Op(gtx.Ops, &st.selectionTag)
	selectionArea.Pop()

	// Rebuilt while laying out below, after the press handler above consumed
	// the set from the previous frame.
	st.scrollLists = st.scrollLists[:0]
	pass := pointer.PassOp{}.Push(gtx.Ops)
	dims := style.Layout(gtx, len(st.doc.blocks), func(gtx layout.Context, index int) layout.Dimensions {
		bottom := spaceMD
		if index < len(st.doc.blocks)-1 {
			bottom = blockGap(st.doc.blocks[index], st.doc.blocks[index+1], 0)
		}
		top := unit.Dp(0)
		if index == 0 {
			top = spaceMD
		}
		st.blockContentTop[index] = gtx.Dp(top)
		itemDims := layout.Inset{Left: spaceMD, Right: spaceMD, Top: top, Bottom: bottom}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			maxWidth := gtx.Dp(unit.Dp(980))
			width := gtx.Constraints.Max.X
			if width > maxWidth {
				width = maxWidth
			}
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.FixedWidth(gtx, width, func(gtx layout.Context) layout.Dimensions {
					startLine, endLine, lineCount, selected := st.blockSelectionLines(index)
					st.blockLineWeights[index] = st.measureLineWeights(th, gtx, index)
					lineWeights := st.selectionLineWeights(index, lineCount)
					dims := st.layoutBlockRangeSelection(gtx, startLine, endLine, lineWeights, selected, func(gtx layout.Context) layout.Dimensions {
						return st.layoutBlock(th, gtx, st.doc.blocks[index], colors, 0)
					})
					st.blockContentSize[index] = dims.Size.Y
					return dims
				})
			})
		})
		st.blockHeights[index] = itemDims.Size.Y
		return itemDims
	})
	pass.Pop()
	st.rebuildVisibleBlockRects()
	if st.selectingBlocks && st.blockSelection {
		if index, line, ok := st.selectionPointAt(st.selectionDragPos, true); ok &&
			(index != st.selectionHead || line != st.selectionHeadLine) {
			st.selectionHead = index
			st.selectionHeadLine = line
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if st.selectingBlocks && st.selectionAutoDir != 0 && !st.selectionAutoAt.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: st.selectionAutoAt})
	}
	for _, link := range st.links {
		if link.click.Hovered() {
			pointer.CursorPointer.Add(gtx.Ops)
			break
		}
	}
	return dims
}

func (st *View) layoutBlock(th *material.Theme, gtx layout.Context, block element, colors palette, depth int) layout.Dimensions {
	base := st.page.Size
	switch block.kind {
	case blockHeading:
		scale := float32(1.08)
		switch block.level {
		case 1:
			scale = 1.70
		case 2:
			scale = 1.45
		case 3:
			scale = 1.28
		case 4:
			scale = 1.16
		}
		return st.layoutInline(th, gtx, block.id, block.inlines, unit.Sp(float32(base)*scale), font.Bold, colors)
	case blockParagraph:
		return st.layoutInline(th, gtx, block.id, block.inlines, base, font.Normal, colors)
	case blockRule:
		h := max(1, gtx.Dp(unit.Dp(1)))
		paint.FillShape(gtx.Ops, colors.tableBorder, clip.Rect(image.Rect(0, 0, gtx.Constraints.Max.X, h)).Op())
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
	case blockCode:
		return st.layoutCode(th, gtx, block, colors)
	case blockQuote:
		return st.layoutQuote(th, gtx, block, colors, depth)
	case blockList:
		return st.layoutList(th, gtx, block, colors, depth)
	case blockListItem:
		return st.layoutChildren(th, gtx, block.children, colors, depth)
	case blockTable:
		return st.layoutTable(th, gtx, block, colors)
	default:
		return layout.Dimensions{}
	}
}

func (st *View) layoutChildren(th *material.Theme, gtx layout.Context, blocks []element, colors palette, depth int) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(blocks)*2)
	for i := range blocks {
		block := blocks[i]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return st.layoutBlock(th, gtx, block, colors, depth)
		}))
		if i < len(blocks)-1 {
			gap := blockGap(block, blocks[i+1], depth)
			children = append(children, layout.Rigid(layout.Spacer{Height: gap}.Layout))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (st *View) layoutQuote(th *material.Theme, gtx layout.Context, block element, colors palette, depth int) layout.Dimensions {
	return kit.FillRounded(gtx, gtx.Dp(unit.Dp(4)), colors.quoteBg, color.NRGBA{}, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 18, Right: spaceMD, Top: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			dims := st.layoutChildren(th, gtx, block.children, colors, depth+1)
			barW := max(2, gtx.Dp(unit.Dp(3)))
			barX := -gtx.Dp(unit.Dp(12))
			paint.FillShape(gtx.Ops, colors.quoteBorder, clip.Rect(image.Rect(barX, 0, barX+barW, dims.Size.Y)).Op())
			return dims
		})
	})
}

func (st *View) layoutList(th *material.Theme, gtx layout.Context, block element, colors palette, depth int) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(block.children)*2)
	for index := range block.children {
		item := block.children[index]
		marker := "•"
		if block.ordered {
			marker = fmt.Sprintf("%d.", block.start+index)
		} else if depth%3 == 1 {
			marker = "◦"
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label := material.Body1(th, marker)
					label.Font.Typeface = st.page.Face
					label.Font.Weight = font.Bold
					label.TextSize = st.page.Size
					label.Color = colors.muted
					return kit.FixedWidth(gtx, gtx.Dp(unit.Dp(30)), label.Layout)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return st.layoutChildren(th, gtx, item.children, colors, depth+1)
				}),
			)
		}))
		if index < len(block.children)-1 {
			children = append(children, layout.Rigid(layout.Spacer{Height: spaceXS}.Layout))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (st *View) listStyle(th *material.Theme, state *widget.List) material.ListStyle {
	style := material.List(th, state)
	style.ScrollbarStyle.Track.Color = st.page.Track
	style.ScrollbarStyle.Indicator.Color = st.page.Thumb
	style.ScrollbarStyle.Indicator.HoverColor = st.page.ThumbHover
	style.ScrollbarStyle.Indicator.MinorWidth = unit.Dp(7)
	style.ScrollbarStyle.Indicator.CornerRadius = unit.Dp(4)
	return style
}

func (st *View) horizontalList(id int, table bool) *widget.List {
	st.ensureMaps()
	lists := st.codeLists
	if table {
		lists = st.tableLists
	}
	if list := lists[id]; list != nil {
		return list
	}
	list := &widget.List{List: layout.List{Axis: layout.Horizontal}}
	lists[id] = list
	return list
}

func (st *View) layoutCode(th *material.Theme, gtx layout.Context, block element, colors palette) layout.Dimensions {
	return kit.FillRounded(gtx, gtx.Dp(unit.Dp(5)), colors.codeBg, colors.codeBorder, func(gtx layout.Context) layout.Dimensions {
		pad := gtx.Dp(spaceMD)
		return layout.UniformInset(spaceMD).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			code := strings.ReplaceAll(strings.TrimSuffix(block.text, "\n"), "\t", "    ")
			label := material.Body2(th, code)
			label.Font.Typeface = st.page.CodeFace
			label.TextSize = unit.Sp(float32(st.page.Size) * 0.92)
			label.Color = colors.text
			listState := st.horizontalList(block.id, false)
			style := st.listStyle(th, listState)
			style.AnchorStrategy = material.Overlay
			strip := 0
			if kit.MeasureLabel(gtx, label).Size.X > gtx.Constraints.Max.X {
				// Overflowing code scrolls horizontally; reserve a strip below
				// the text so the scrollbar never occludes the last line.
				style.AnchorStrategy = material.Occupy
				strip = gtx.Dp(style.Width())
				st.scrollLists = append(st.scrollLists, listState)
			}
			dims := style.Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return label.Layout(gtx)
			})
			st.ensureMaps()
			st.codeMetrics[block.id] = codeMetrics{
				padTop:     pad,
				padBottom:  pad + strip,
				lineHeight: (dims.Size.Y - strip) / max(1, strings.Count(code, "\n")+1),
			}
			return dims
		})
	})
}

func (st *View) layoutTable(th *material.Theme, gtx layout.Context, block element, colors palette) layout.Dimensions {
	columns := 0
	for _, row := range block.rows {
		columns = max(columns, len(row.cells))
	}
	if columns == 0 {
		return layout.Dimensions{}
	}
	viewportW := gtx.Constraints.Max.X
	minCellW := gtx.Dp(unit.Dp(120))
	tableW := max(viewportW, minCellW*columns)
	cellW := tableW / columns
	listState := st.horizontalList(block.id, true)
	style := st.listStyle(th, listState)
	style.AnchorStrategy = material.Occupy
	if tableW > viewportW {
		st.scrollLists = append(st.scrollLists, listState)
	}
	return style.Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return kit.FixedWidth(gtx, tableW, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, len(block.rows))
			for rowIndex := range block.rows {
				row := block.rows[rowIndex]
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return st.layoutTableRow(th, gtx, block.id, rowIndex, row, columns, cellW, colors)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (st *View) layoutTableRow(th *material.Theme, gtx layout.Context, blockID, rowIndex int, row tableRow, columns, cellW int, colors palette) layout.Dimensions {
	type recordedCell struct {
		call op.CallOp
		dims layout.Dimensions
	}
	cells := make([]recordedCell, columns)
	rowH := 0
	for column := 0; column < columns; column++ {
		cellGtx := gtx
		cellGtx.Constraints.Min = image.Point{X: cellW}
		cellGtx.Constraints.Max.X = cellW
		record := op.Record(gtx.Ops)
		var dims layout.Dimensions
		if column < len(row.cells) {
			dims = layout.Inset{Left: 13, Right: 13, Top: 6, Bottom: 6}.Layout(cellGtx, func(gtx layout.Context) layout.Dimensions {
				weight := font.Normal
				if row.header {
					weight = font.Bold
				}
				return st.layoutInline(th, gtx, blockID*10000+rowIndex*100+column, row.cells[column].inlines, unit.Sp(float32(st.page.Size)*0.92), weight, colors)
			})
		} else {
			dims = layout.Dimensions{Size: image.Pt(cellW, gtx.Dp(unit.Dp(24)))}
		}
		cells[column] = recordedCell{call: record.Stop(), dims: dims}
		rowH = max(rowH, dims.Size.Y)
	}
	bg := colors.tableCell
	if row.header {
		bg = colors.tableHeader
	}
	for column, cell := range cells {
		x := column * cellW
		rect := image.Rect(x, 0, x+cellW, rowH)
		paint.FillShape(gtx.Ops, bg, clip.Rect(rect).Op())
		border := max(1, gtx.Dp(unit.Dp(1)))
		paint.FillShape(gtx.Ops, colors.tableBorder, clip.Rect(image.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+border)).Op())
		paint.FillShape(gtx.Ops, colors.tableBorder, clip.Rect(image.Rect(rect.Min.X, rect.Max.Y-border, rect.Max.X, rect.Max.Y)).Op())
		paint.FillShape(gtx.Ops, colors.tableBorder, clip.Rect(image.Rect(rect.Min.X, rect.Min.Y, rect.Min.X+border, rect.Max.Y)).Op())
		paint.FillShape(gtx.Ops, colors.tableBorder, clip.Rect(image.Rect(rect.Max.X-border, rect.Min.Y, rect.Max.X, rect.Max.Y)).Op())
		offset := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		cell.call.Add(gtx.Ops)
		offset.Pop()
	}
	return layout.Dimensions{Size: image.Pt(cellW*columns, rowH)}
}

func (st *View) layoutInline(th *material.Theme, gtx layout.Context, blockID int, inlines []inline, size unit.Sp, baseWeight font.Weight, colors palette) layout.Dimensions {
	tokens := tokens(blockID, inlines)
	if len(tokens) == 0 {
		return layout.Dimensions{}
	}
	spaceW := st.measureSpace(th, gtx, size)
	maxW := max(1, gtx.Constraints.Max.X)
	rows := make([][]renderToken, 1)
	rowW := 0
	for _, token := range tokens {
		width := st.measureToken(th, gtx, token, size, baseWeight)
		gap := 0
		if token.spaceBefore && len(rows[len(rows)-1]) > 0 {
			gap = spaceW
		}
		if len(rows[len(rows)-1]) > 0 && rowW+gap+width > maxW {
			rows = append(rows, nil)
			rowW = 0
			gap = 0
			token.spaceBefore = false
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], token)
		rowW += gap + width
		if token.breakAfter {
			rows = append(rows, nil)
			rowW = 0
		}
	}
	if len(rows[len(rows)-1]) == 0 {
		rows = rows[:len(rows)-1]
	}
	children := make([]layout.FlexChild, 0, len(rows)*2)
	for rowIndex := range rows {
		row := rows[rowIndex]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			rowChildren := make([]layout.FlexChild, 0, len(row)*2)
			for tokenIndex := range row {
				token := row[tokenIndex]
				if token.spaceBefore && tokenIndex > 0 {
					rowChildren = append(rowChildren, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(spaceW, 0)}
					}))
				}
				rowChildren = append(rowChildren, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return st.layoutToken(th, gtx, token, size, baseWeight, colors)
				}))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, rowChildren...)
		}))
		if rowIndex < len(rows)-1 {
			children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (st *View) measureSpace(th *material.Theme, gtx layout.Context, size unit.Sp) int {
	label := material.Body1(th, " ")
	label.Font.Typeface = st.page.Face
	label.TextSize = size
	return max(gtx.Dp(unit.Dp(3)), kit.MeasureLabel(gtx, label).Size.X)
}

func (st *View) measureToken(th *material.Theme, gtx layout.Context, token renderToken, size unit.Sp, baseWeight font.Weight) int {
	label := material.Body1(th, token.text)
	label.Font.Typeface = st.page.Face
	label.Font.Weight = baseWeight
	label.TextSize = size
	if token.inline.bold {
		label.Font.Weight = font.Bold
	}
	if token.inline.italic {
		label.Font.Style = font.Italic
	}
	if token.inline.code || token.inline.image != "" {
		label.Font.Typeface = st.page.CodeFace
	}
	width := kit.MeasureLabel(gtx, label).Size.X
	if token.inline.code || token.inline.image != "" {
		width += gtx.Dp(unit.Dp(8))
	}
	return width
}

func (st *View) link(key, destination string) *linkState {
	st.ensureMaps()
	if link := st.links[key]; link != nil {
		return link
	}
	link := &linkState{destination: destination}
	st.links[key] = link
	return link
}

func (st *View) layoutToken(th *material.Theme, gtx layout.Context, token renderToken, size unit.Sp, baseWeight font.Weight, colors palette) layout.Dimensions {
	labelWidget := func(gtx layout.Context) layout.Dimensions {
		label := material.Body1(th, token.text)
		label.Font.Typeface = st.page.Face
		label.Font.Weight = baseWeight
		label.TextSize = size
		label.Color = colors.text
		if token.inline.bold {
			label.Font.Weight = font.Bold
		}
		if token.inline.italic {
			label.Font.Style = font.Italic
		}
		if token.inline.link != "" {
			label.Color = colors.link
		}
		if token.inline.code || token.inline.image != "" {
			label.Font.Typeface = st.page.CodeFace
			label.TextSize = unit.Sp(float32(size) * 0.92)
			if token.inline.image != "" {
				label.Color = colors.muted
			}
			return kit.FillRounded(gtx, gtx.Dp(unit.Dp(3)), colors.codeBg, colors.codeBorder, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: spaceXS, Right: spaceXS, Top: 2, Bottom: 2}.Layout(gtx, label.Layout)
			})
		}
		return label.Layout(gtx)
	}

	content := layout.Widget(labelWidget)
	if token.inline.link != "" {
		link := st.link(token.key, token.inline.link)
		// Before Layout, which takes the click for itself.
		if link.click.Clicked(gtx) {
			st.events.Link = link.destination
		}
		content = func(gtx layout.Context) layout.Dimensions {
			return link.click.Layout(gtx, labelWidget)
		}
	}
	record := op.Record(gtx.Ops)
	dims := content(gtx)
	call := record.Stop()
	call.Add(gtx.Ops)
	lineH := max(1, gtx.Dp(unit.Dp(1)))
	if token.inline.link != "" {
		y := max(0, dims.Size.Y-lineH)
		paint.FillShape(gtx.Ops, colors.link, clip.Rect(image.Rect(0, y, dims.Size.X, y+lineH)).Op())
	}
	if token.inline.strike {
		y := dims.Size.Y / 2
		paint.FillShape(gtx.Ops, colors.muted, clip.Rect(image.Rect(0, y, dims.Size.X, y+lineH)).Op())
	}
	return dims
}
