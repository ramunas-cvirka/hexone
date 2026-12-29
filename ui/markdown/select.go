// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"hexone/ui/kit"
	"image"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

type visibleBlock struct {
	index       int
	rect        image.Rectangle
	contentRect image.Rectangle
}

type sourceLine struct {
	start int
	end   int
}

const selectionAutoScrollTick = 50 * time.Millisecond

func (st *View) SelectedText() string {
	if st == nil {
		return ""
	}
	if st.blockSelection {
		return st.selectedSource()
	}
	if st.selectAll {
		return st.Source
	}
	return ""
}

func (st *View) SelectAll() {
	if st == nil {
		return
	}
	st.selectAll = true
	st.blockSelection = false
}

func (st *View) selectedSource() string {
	if st == nil || !st.blockSelection || len(st.doc.blocks) == 0 {
		return ""
	}
	startBlock, startLine := st.selectionAnchor, st.selectionAnchorLine
	endBlock, endLine := st.selectionHead, st.selectionHeadLine
	if startBlock > endBlock || startBlock == endBlock && startLine > endLine {
		startBlock, endBlock = endBlock, startBlock
		startLine, endLine = endLine, startLine
	}
	if startBlock < 0 || endBlock >= len(st.doc.blocks) {
		return ""
	}
	start := st.doc.blocks[startBlock].sourceStart
	end := st.doc.blocks[endBlock].sourceEnd
	if st.lineSelection {
		startLines := st.blockSourceLines(startBlock)
		endLines := st.blockSourceLines(endBlock)
		if startLine < 0 || startLine >= len(startLines) || endLine < 0 || endLine >= len(endLines) {
			return ""
		}
		start = startLines[startLine].start
		end = endLines[endLine].end
	}
	if start < 0 || end < start || end > len(st.Source) {
		return ""
	}
	return st.Source[start:end]
}

func (st *View) blockSourceLines(index int) []sourceLine {
	if st == nil || index < 0 || index >= len(st.doc.blocks) {
		return nil
	}
	block := st.doc.blocks[index]
	start := max(0, block.sourceStart)
	end := min(len(st.Source), block.sourceEnd)
	if start >= end {
		return nil
	}
	lines := make([]sourceLine, 0, 4)
	for cursor := start; cursor < end; {
		lineEnd := end
		if newline := strings.IndexByte(st.Source[cursor:end], '\n'); newline >= 0 {
			lineEnd = cursor + newline + 1
		}
		lines = append(lines, sourceLine{start: cursor, end: lineEnd})
		cursor = lineEnd
	}
	for len(lines) > 0 {
		line := strings.TrimSuffix(st.Source[lines[len(lines)-1].start:lines[len(lines)-1].end], "\n")
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) != "" {
			break
		}
		lines = lines[:len(lines)-1]
	}
	if block.kind == blockTable && len(lines) >= 2 {
		merged := make([]sourceLine, 0, len(lines)-1)
		merged = append(merged, sourceLine{start: lines[0].start, end: lines[1].end})
		merged = append(merged, lines[2:]...)
		return merged
	}
	if block.kind == blockCode && len(lines) >= 2 &&
		sourceLineLooksFence([]byte(st.Source), lines[0].start) &&
		sourceLineLooksFence([]byte(st.Source), lines[len(lines)-1].start) {
		// Fences are not rendered, so fold them into the neighbouring code
		// lines: the selectable lines must map one-to-one onto the rendered
		// rows or pointer positions resolve to the wrong line.
		visible := append([]sourceLine(nil), lines[:len(lines)-1]...)
		visible[len(visible)-1].end = lines[len(lines)-1].end
		if len(visible) >= 2 {
			visible = append([]sourceLine{{start: visible[0].start, end: visible[1].end}}, visible[2:]...)
		}
		return visible
	}
	return lines
}

func (st *View) clearSelectableSelections() {
	if st == nil {
		return
	}
	st.selectAll = false
}

func (st *View) blockSelected(index int) bool {
	if st == nil {
		return false
	}
	if st.selectAll {
		return true
	}
	if !st.blockSelection {
		return false
	}
	start := min(st.selectionAnchor, st.selectionHead)
	end := max(st.selectionAnchor, st.selectionHead)
	return index >= start && index <= end
}

func (st *View) blockSelectionLines(index int) (start, end, count int, selected bool) {
	lines := st.blockSourceLines(index)
	count = max(1, len(lines))
	if st == nil {
		return 0, 0, count, false
	}
	if st.selectAll || st.blockSelection && !st.lineSelection && st.blockSelected(index) {
		return 0, count - 1, count, true
	}
	if !st.blockSelection || !st.lineSelection {
		return 0, 0, count, false
	}
	startBlock, startLine := st.selectionAnchor, st.selectionAnchorLine
	endBlock, endLine := st.selectionHead, st.selectionHeadLine
	if startBlock > endBlock || startBlock == endBlock && startLine > endLine {
		startBlock, endBlock = endBlock, startBlock
		startLine, endLine = endLine, startLine
	}
	if index < startBlock || index > endBlock {
		return 0, 0, count, false
	}
	start, end = 0, count-1
	if index == startBlock {
		start = min(max(startLine, 0), count-1)
	}
	if index == endBlock {
		end = min(max(endLine, 0), count-1)
	}
	return start, end, count, start <= end
}

func (st *View) selectionLineWeights(index, count int) []int {
	if st != nil && index >= 0 && index < len(st.blockLineWeights) && len(st.blockLineWeights[index]) == count {
		return st.blockLineWeights[index]
	}
	weights := make([]int, count)
	for i := range weights {
		weights[i] = 1
	}
	return weights
}

func selectionWeightOffset(weights []int, line int) (offset, total int) {
	for index, weight := range weights {
		weight = max(1, weight)
		total += weight
		if index < line {
			offset += weight
		}
	}
	return offset, max(1, total)
}

func (st *View) stopBlockSelectionDrag() {
	if st == nil {
		return
	}
	st.selectingBlocks = false
	st.selectionID = 0
	st.selectionAutoDir = 0
	st.selectionAutoStep = 0
	st.selectionAutoAt = time.Time{}
}

func (st *View) rebuildVisibleBlockRects() {
	if st == nil {
		return
	}
	st.visibleBlockRects = st.visibleBlockRects[:0]
	if len(st.blockHeights) == 0 || st.list.Position.Count <= 0 {
		return
	}
	top := st.list.Position.Offset
	first := max(0, st.list.Position.First)
	end := min(len(st.blockHeights), first+st.list.Position.Count)
	for index := first; index < end; index++ {
		height := st.blockHeights[index]
		if height < 1 {
			continue
		}
		rect := image.Rect(st.selectionViewport.Min.X, top, st.selectionViewport.Max.X, top+height)
		contentTop := top
		contentHeight := height
		if index < len(st.blockContentTop) {
			contentTop += st.blockContentTop[index]
		}
		if index < len(st.blockContentSize) && st.blockContentSize[index] > 0 {
			contentHeight = st.blockContentSize[index]
		}
		contentRect := image.Rect(rect.Min.X, contentTop, rect.Max.X, min(rect.Max.Y, contentTop+contentHeight))
		st.visibleBlockRects = append(st.visibleBlockRects, visibleBlock{index: index, rect: rect, contentRect: contentRect})
		top += height
	}
}

func (st *View) blockAtPoint(pos image.Point, clampToVisible bool) (int, bool) {
	if st == nil || len(st.visibleBlockRects) == 0 {
		return 0, false
	}
	for _, visible := range st.visibleBlockRects {
		if pos.Y >= visible.rect.Min.Y && pos.Y < visible.rect.Max.Y {
			return visible.index, true
		}
	}
	if !clampToVisible {
		return 0, false
	}
	if pos.Y < st.visibleBlockRects[0].rect.Min.Y {
		return st.visibleBlockRects[0].index, true
	}
	return st.visibleBlockRects[len(st.visibleBlockRects)-1].index, true
}

func (st *View) selectionPointAt(pos image.Point, clampToVisible bool) (block, line int, ok bool) {
	block, ok = st.blockAtPoint(pos, clampToVisible)
	if !ok {
		return 0, 0, false
	}
	lines := st.blockSourceLines(block)
	if len(lines) == 0 {
		return block, 0, true
	}
	var content image.Rectangle
	for _, visible := range st.visibleBlockRects {
		if visible.index == block {
			content = visible.contentRect
			break
		}
	}
	if content.Dy() <= 0 {
		return block, 0, true
	}
	switch {
	case pos.Y <= content.Min.Y:
		line = 0
	case pos.Y >= content.Max.Y:
		line = len(lines) - 1
	default:
		weights := st.selectionLineWeights(block, len(lines))
		_, totalWeight := selectionWeightOffset(weights, len(weights))
		pointWeight := (pos.Y - content.Min.Y) * totalWeight / content.Dy()
		cumulative := 0
		for index, weight := range weights {
			cumulative += max(1, weight)
			line = index
			if pointWeight < cumulative {
				break
			}
		}
	}
	return block, line, true
}

func (st *View) updateBlockSelectionAutoScroll(pos image.Point, now time.Time) {
	if st == nil || !st.selectingBlocks {
		return
	}
	dir := 0
	distance := 0
	switch {
	case pos.Y < st.selectionViewport.Min.Y:
		dir = -1
		distance = st.selectionViewport.Min.Y - pos.Y
	case pos.Y >= st.selectionViewport.Max.Y:
		dir = 1
		distance = pos.Y - st.selectionViewport.Max.Y + 1
	default:
		st.selectionAutoDir = 0
		st.selectionAutoStep = 0
		st.selectionAutoAt = time.Time{}
		return
	}
	step := float32(0.35)
	if distance > 64 {
		step = 1.5
	} else if distance > 20 {
		step = 0.8
	}
	changed := st.selectionAutoDir != dir || st.selectionAutoStep != step
	st.selectionAutoDir = dir
	st.selectionAutoStep = step
	if changed || st.selectionAutoAt.IsZero() {
		st.selectionAutoAt = now
	}
}

func (st *View) runBlockSelectionAutoScroll(now time.Time) bool {
	if st == nil || !st.selectingBlocks || st.selectionAutoDir == 0 || st.selectionAutoStep <= 0 ||
		st.selectionAutoAt.IsZero() || now.Before(st.selectionAutoAt) {
		return false
	}
	st.list.ScrollBy(float32(st.selectionAutoDir) * st.selectionAutoStep)
	st.selectionAutoAt = now.Add(selectionAutoScrollTick)
	return true
}

func (st *View) handleSelection(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &st.selectionTag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pos := pe.Position.Round()
		switch pe.Kind {
		case pointer.Press:
			if pe.Buttons.Contain(pointer.ButtonSecondary) {
				st.stopBlockSelectionDrag()
				st.events.Menu = &pos
				st.events.Moved = true
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			if !pe.Buttons.Contain(pointer.ButtonPrimary) || !pos.In(st.selectionViewport) ||
				pos.X >= st.selectionViewport.Max.X-gtx.Dp(unit.Dp(12)) {
				continue
			}
			// The preview passes pointer events through to this selection
			// layer, so a press aimed at a code or table scrollbar would also
			// start a selection and then grab the pointer away from the drag.
			if st.pointerOnScrollLists() {
				continue
			}
			index, line, ok := st.selectionPointAt(pos, false)
			if !ok {
				continue
			}
			st.blockSelection = false
			st.lineSelection = true
			st.selectingBlocks = true
			st.selectionID = pe.PointerID
			st.selectionAnchor = index
			st.selectionAnchorLine = line
			st.selectionHead = index
			st.selectionHeadLine = line
			st.selectionDragPos = pos
			st.selectionAutoDir = 0
			st.selectionAutoStep = 0
			st.selectionAutoAt = time.Time{}
		case pointer.Drag:
			if !st.selectingBlocks || pe.PointerID != st.selectionID {
				continue
			}
			if !pe.Buttons.Contain(pointer.ButtonPrimary) {
				st.stopBlockSelectionDrag()
				continue
			}
			st.selectionDragPos = pos
			if index, line, ok := st.selectionPointAt(pos, true); ok {
				if !st.blockSelection {
					st.clearSelectableSelections()
					st.blockSelection = true
					gtx.Execute(pointer.GrabCmd{Tag: &st.selectionTag, ID: pe.PointerID})
				}
				st.selectionHead = index
				st.selectionHeadLine = line
			}
			st.updateBlockSelectionAutoScroll(pos, gtx.Now)
			gtx.Execute(op.InvalidateCmd{})
			st.events.Moved = true
		case pointer.Release, pointer.Cancel:
			if st.selectingBlocks && pe.PointerID == st.selectionID {
				st.stopBlockSelectionDrag()
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
}

func (st *View) measureLineWeights(th *material.Theme, gtx layout.Context, index int) []int {
	lines := st.blockSourceLines(index)
	weights := make([]int, len(lines))
	if len(lines) == 0 {
		return weights
	}
	block := st.doc.blocks[index]
	if block.kind == blockCode {
		// Weigh the code rows by their rendered height and give the padding
		// and scrollbar strip to the outer rows, so a press resolves to the
		// row under the pointer and its highlight hugs that row.
		if metrics, ok := st.codeMetrics[block.id]; ok && metrics.lineHeight > 0 {
			for line := range weights {
				weights[line] = metrics.lineHeight
			}
			weights[0] += metrics.padTop
			weights[len(weights)-1] += metrics.padBottom
			return weights
		}
	}
	if block.kind == blockTable || block.kind == blockCode || block.kind == blockRule {
		for line := range weights {
			weights[line] = 1
		}
		return weights
	}
	for lineIndex, sourceLine := range lines {
		lineText := st.Source[sourceLine.start:sourceLine.end]
		lineText = strings.TrimSuffix(lineText, "\n")
		lineText = strings.TrimSuffix(lineText, "\r")
		measureGtx := gtx
		measureGtx.Constraints.Min = image.Point{}
		if block.kind == blockQuote {
			trimmed := strings.TrimLeft(lineText, " \t")
			if strings.HasPrefix(trimmed, ">") {
				lineText = strings.TrimPrefix(trimmed, ">")
				lineText = strings.TrimPrefix(lineText, " ")
			}
			measureGtx.Constraints.Max.X = max(1, measureGtx.Constraints.Max.X-gtx.Dp(unit.Dp(34)))
		}
		lineText = selectionMeasureText(lineText)
		if lineText == "" {
			lineText = " "
		}
		label := material.Body1(th, lineText)
		label.Font.Typeface = st.page.Face
		label.TextSize = st.page.Size
		record := op.Record(gtx.Ops)
		dims := label.Layout(measureGtx)
		_ = record.Stop()
		weights[lineIndex] = max(1, dims.Size.Y)
	}
	return weights
}

func selectionMeasureText(sourceLine string) string {
	text := strings.TrimRight(sourceLine, " \t")
	for {
		labelEnd := strings.Index(text, "](")
		if labelEnd < 0 {
			break
		}
		open := strings.LastIndexByte(text[:labelEnd], '[')
		if open < 0 {
			break
		}
		destinationEnd := strings.IndexByte(text[labelEnd+2:], ')')
		if destinationEnd < 0 {
			break
		}
		destinationEnd += labelEnd + 2
		labelStart := open + 1
		if open > 0 && text[open-1] == '!' {
			open--
		}
		text = text[:open] + text[labelStart:labelEnd] + text[destinationEnd+1:]
	}
	return strings.NewReplacer("**", "", "__", "", "~~", "", "`", "", "*", "", "_", "").Replace(text)
}

func (st *View) layoutBlockRangeSelection(gtx layout.Context, startLine, endLine int, lineWeights []int, selected bool, block layout.Widget) layout.Dimensions {
	record := op.Record(gtx.Ops)
	dims := block(gtx)
	call := record.Stop()
	call.Add(gtx.Ops)
	if selected && dims.Size.X > 0 && dims.Size.Y > 0 {
		lineCount := max(1, len(lineWeights))
		startLine = min(max(startLine, 0), lineCount-1)
		endLine = min(max(endLine, startLine), lineCount-1)
		if len(lineWeights) != lineCount {
			lineWeights = []int{1}
		}
		topWeight, totalWeight := selectionWeightOffset(lineWeights, startLine)
		bottomWeight, _ := selectionWeightOffset(lineWeights, endLine+1)
		top := dims.Size.Y * topWeight / totalWeight
		bottom := dims.Size.Y * bottomWeight / totalWeight
		bottom = max(top+1, bottom)
		selection := kit.Fade(st.page.Selection, 0.34)
		rect := image.Rect(0, top, dims.Size.X, bottom)
		paint.FillShape(gtx.Ops, selection, clip.Rect(rect).Op())

		edge := kit.Fade(st.page.Selection, 0.92)
		line := max(1, gtx.Dp(unit.Dp(1)))
		accent := max(line, gtx.Dp(unit.Dp(3)))
		paint.FillShape(gtx.Ops, edge, clip.Rect(image.Rect(0, top, dims.Size.X, min(bottom, top+line))).Op())
		paint.FillShape(gtx.Ops, edge, clip.Rect(image.Rect(0, max(top, bottom-line), dims.Size.X, bottom)).Op())
		paint.FillShape(gtx.Ops, edge, clip.Rect(image.Rect(0, top, accent, bottom)).Op())
		paint.FillShape(gtx.Ops, edge, clip.Rect(image.Rect(dims.Size.X-line, top, dims.Size.X, bottom)).Op())
	}
	return dims
}
