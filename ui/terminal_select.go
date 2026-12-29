// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"image"
	"strings"
	"time"
	"unicode"

	"gioui.org/io/pointer"
	headlessterm "github.com/danielgatis/go-headless-term"
)

type terminalPoint struct {
	Row int
	Col int
}

func (s *terminalSession) terminalPointFromPosition(pos image.Point, content image.Rectangle, cellW, cellH int) (terminalPoint, bool) {
	if s == nil || cellW <= 0 || cellH <= 0 || content.Dx() <= 0 || content.Dy() <= 0 {
		return terminalPoint{}, false
	}
	s.State.Mu.RLock()
	rows := s.State.Rows
	cols := s.State.Cols
	viewStart := s.State.ViewStart
	s.State.Mu.RUnlock()
	if rows <= 0 || cols <= 0 {
		return terminalPoint{}, false
	}
	col := (pos.X - content.Min.X) / cellW
	if col < 0 {
		col = 0
	}
	if col >= cols {
		col = cols - 1
	}
	if pos.Y < content.Min.Y {
		return terminalPoint{Row: viewStart, Col: col}, true
	}
	if pos.Y >= content.Max.Y {
		return terminalPoint{Row: viewStart + rows - 1, Col: col}, true
	}

	displayTop, displayY, displayCount := s.displayRows(cellH)
	row := (pos.Y - content.Min.Y - displayY) / cellH
	if row < 0 {
		row = 0
	}
	if displayCount <= 0 {
		displayCount = rows
	}
	if row >= displayCount {
		row = displayCount - 1
	}
	return terminalPoint{Row: displayTop + row, Col: col}, true
}

func (s *terminalSession) beginSelection(pos image.Point, content image.Rectangle, cellW, cellH int, id pointer.ID) bool {
	pt, ok := s.terminalPointFromPosition(pos, content, cellW, cellH)
	if !ok {
		return false
	}
	s.viewMu.Lock()
	s.selectionSelecting = true
	s.selectionMoved = false
	s.selectionActive = false
	s.selectionStart = pt
	s.selectionEnd = pt
	s.selectionPointer = id
	s.selectionLastPos = pos
	s.autoScrollDir = 0
	s.autoScrollStep = 0
	s.autoScrollAt = time.Time{}
	s.autoScrollStartedAt = time.Time{}
	s.viewMu.Unlock()
	return true
}

func (s *terminalSession) registerPrimaryPress(now time.Time, pos image.Point) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if s.lastPrimaryPressed {
		dt := now.Sub(s.lastPrimaryPressAt)
		if dt < 0 {
			dt = -dt
		}
		dx := pos.X - s.lastPrimaryPressPos.X
		if dx < 0 {
			dx = -dx
		}
		dy := pos.Y - s.lastPrimaryPressPos.Y
		if dy < 0 {
			dy = -dy
		}
		if dt <= terminalDoubleClickDur && dx <= terminalDoubleClickDist && dy <= terminalDoubleClickDist {
			s.lastPrimaryPressed = false
			return true
		}
	}
	s.lastPrimaryPressed = true
	s.lastPrimaryPressAt = now
	s.lastPrimaryPressPos = pos
	return false
}

func (s *terminalSession) selectWordAtPosition(pos image.Point, content image.Rectangle, cellW, cellH int) bool {
	pt, ok := s.terminalPointFromPosition(pos, content, cellW, cellH)
	if !ok {
		return false
	}
	return s.selectWordAtPoint(pt)
}

func (s *terminalSession) selectWordAtPoint(pt terminalPoint) bool {
	if s == nil || s.term == nil {
		return false
	}
	s.parserMu.Lock()
	rows, cols := s.term.Rows(), s.term.Cols()
	scrollback := s.term.ScrollbackLen()
	alternate := s.term.IsAlternateScreen()
	maxRow := rows - 1
	if !alternate {
		maxRow = scrollback + rows - 1
	}
	if rows <= 0 || cols <= 0 || pt.Row < 0 || pt.Row > maxRow || pt.Col < 0 || pt.Col >= cols {
		s.parserMu.Unlock()
		return false
	}
	lineText, byteCols := s.virtualLineTextWithColumnMap(pt.Row, cols, scrollback, alternate)
	s.parserMu.Unlock()
	if lineText == "" || len(byteCols) == 0 {
		return false
	}

	targetStart, targetEnd := -1, -1
	for _, loc := range terminalWordSelectRE.FindAllStringIndex(lineText, -1) {
		if len(loc) != 2 || loc[0] < 0 || loc[1] <= loc[0] || loc[1] > len(byteCols) {
			continue
		}
		startCol := byteCols[loc[0]]
		endCol := byteCols[loc[1]-1]
		if terminalWordSpanContainsCol(startCol, endCol, pt.Col) ||
			(pt.Col > 0 && terminalWordSpanContainsCol(startCol, endCol, pt.Col-1)) {
			targetStart = startCol
			targetEnd = endCol
			break
		}
	}
	if targetStart < 0 || targetEnd < targetStart {
		return false
	}

	s.viewMu.Lock()
	s.selectionActive = true
	s.selectionSelecting = false
	s.selectionMoved = false
	s.selectionStart = terminalPoint{Row: pt.Row, Col: targetStart}
	s.selectionEnd = terminalPoint{Row: pt.Row, Col: targetEnd}
	s.selectionPointer = 0
	s.autoScrollDir = 0
	s.autoScrollStep = 0
	s.autoScrollAt = time.Time{}
	s.autoScrollStartedAt = time.Time{}
	s.viewMu.Unlock()
	return true
}

func (s *terminalSession) virtualLineTextWithColumnMap(row, cols, scrollback int, alternate bool) (string, []int) {
	if s == nil || cols <= 0 {
		return "", nil
	}
	var b strings.Builder
	byteCols := make([]int, 0, cols)
	lastNonSpaceByte := -1
	cells := s.virtualRow(row, cols, scrollback, alternate)
	for col := 0; col < cols; col++ {
		r := ' '
		if col < len(cells) {
			tc := terminalCellFromHeadless(cells[col])
			if tc.Rune != 0 {
				r = tc.Rune
			}
		}
		start := b.Len()
		b.WriteRune(r)
		for i := start; i < b.Len(); i++ {
			byteCols = append(byteCols, col)
		}
		if !unicode.IsSpace(r) {
			lastNonSpaceByte = b.Len()
		}
	}
	if lastNonSpaceByte <= 0 {
		return "", nil
	}
	return b.String()[:lastNonSpaceByte], byteCols[:lastNonSpaceByte]
}

func terminalWordSpanContainsCol(start, end, col int) bool {
	return col >= start && col <= end
}

func (s *terminalSession) updateSelection(pos image.Point, content image.Rectangle, cellW, cellH int, now time.Time) bool {
	pt, ok := s.terminalPointFromPosition(pos, content, cellW, cellH)
	if !ok {
		return false
	}
	s.viewMu.Lock()
	changed := s.selectionEnd != pt || !s.selectionActive
	s.selectionEnd = pt
	s.selectionMoved = true
	s.selectionActive = true
	s.selectionLastPos = pos
	if s.updateSelectionAutoScrollLocked(pos, content, now) {
		changed = true
	}
	s.viewMu.Unlock()
	return changed
}

func (s *terminalSession) updateSelectionAutoScrollLocked(pos image.Point, content image.Rectangle, now time.Time) bool {
	dir, step := terminalSelectionAutoScrollParams(pos, content)
	prevDir := s.autoScrollDir
	prevStep := s.autoScrollStep
	prevAt := s.autoScrollAt
	s.autoScrollDir = dir
	s.autoScrollStep = step
	if dir == 0 || step <= 0 {
		s.autoScrollAt = time.Time{}
		s.autoScrollStartedAt = time.Time{}
		return prevDir != 0 || prevStep != 0 || !prevAt.IsZero()
	}
	if prevDir != dir || s.autoScrollStartedAt.IsZero() {
		s.autoScrollStartedAt = now
	}
	if prevDir != dir || prevStep != step {
		s.autoScrollAt = now
		return true
	}
	if s.autoScrollAt.IsZero() {
		s.autoScrollAt = now.Add(terminalSelectAutoScrollTick)
		return true
	}
	return false
}

func terminalSelectionAutoScrollParams(pos image.Point, content image.Rectangle) (dir, step int) {
	if content.Dx() <= 0 || content.Dy() <= 0 {
		return 0, 0
	}
	dist := 0
	switch {
	case pos.Y < content.Min.Y:
		dir = 1
		dist = content.Min.Y - pos.Y
	case pos.Y >= content.Max.Y:
		dir = -1
		dist = pos.Y - content.Max.Y + 1
	default:
		return 0, 0
	}
	return dir, terminalSelectionAutoScrollStep(dist)
}

func terminalSelectionAutoScrollStep(dist int) int {
	if dist > terminalSelectAutoScrollMidPx {
		return 6
	}
	if dist > terminalSelectAutoScrollNearPx {
		return 3
	}
	return 1
}

func terminalSelectionAutoScrollStepForElapsed(base int, elapsed time.Duration) int {
	if base <= 0 {
		return 0
	}
	step := base
	if elapsed >= terminalSelectAutoScrollAccel2 {
		step += 3
	} else if elapsed >= terminalSelectAutoScrollAccel1 {
		step++
	}
	if step > 9 {
		return 9
	}
	return step
}

func (s *terminalSession) endSelection(id pointer.ID) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if !s.selectionSelecting || s.selectionPointer != id {
		return false
	}
	changed := false
	if !s.selectionMoved {
		changed = s.selectionActive
		s.selectionActive = false
	}
	s.selectionSelecting = false
	s.selectionMoved = false
	s.autoScrollDir = 0
	s.autoScrollStep = 0
	s.autoScrollAt = time.Time{}
	s.autoScrollStartedAt = time.Time{}
	return changed
}

func (s *terminalSession) selectionAutoScrollNext() (time.Time, bool) {
	if s == nil {
		return time.Time{}, false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if !s.selectionSelecting || s.autoScrollDir == 0 || s.autoScrollStep <= 0 || s.autoScrollAt.IsZero() {
		return time.Time{}, false
	}
	return s.autoScrollAt, true
}

func (s *terminalSession) runSelectionAutoScroll(now time.Time, content image.Rectangle, cellW, cellH int) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	if !s.selectionSelecting || s.autoScrollDir == 0 || s.autoScrollStep <= 0 || s.autoScrollAt.IsZero() || now.Before(s.autoScrollAt) {
		s.viewMu.Unlock()
		return false
	}
	dir := s.autoScrollDir
	step := terminalSelectionAutoScrollStepForElapsed(s.autoScrollStep, now.Sub(s.autoScrollStartedAt))
	lastPos := s.selectionLastPos
	s.autoScrollAt = now.Add(terminalSelectAutoScrollTick)
	s.viewMu.Unlock()

	if !s.scrollByLines(dir * step) {
		s.viewMu.Lock()
		s.autoScrollDir = 0
		s.autoScrollStep = 0
		s.autoScrollAt = time.Time{}
		s.autoScrollStartedAt = time.Time{}
		s.viewMu.Unlock()
		return false
	}
	return s.updateSelection(lastPos, content, cellW, cellH, now)
}

func (s *terminalSession) selectAll() bool {
	if s == nil {
		return false
	}
	s.State.Mu.RLock()
	rows := s.State.Rows
	cols := s.State.Cols
	scrollback := s.State.Scrollback
	alternate := s.State.Alternate
	s.State.Mu.RUnlock()
	if rows <= 0 || cols <= 0 {
		return false
	}
	startRow := 0
	endRow := scrollback + rows - 1
	if alternate {
		endRow = rows - 1
	}
	s.viewMu.Lock()
	prevActive := s.selectionActive
	prevStart := s.selectionStart
	prevEnd := s.selectionEnd
	s.selectionActive = true
	s.selectionSelecting = false
	s.selectionMoved = false
	s.selectionStart = terminalPoint{Row: startRow, Col: 0}
	s.selectionEnd = terminalPoint{Row: endRow, Col: cols - 1}
	s.autoScrollDir = 0
	s.autoScrollStep = 0
	s.autoScrollAt = time.Time{}
	s.autoScrollStartedAt = time.Time{}
	changed := !prevActive || prevStart != s.selectionStart || prevEnd != s.selectionEnd
	s.viewMu.Unlock()
	return changed
}

func (s *terminalSession) clearSelection() bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	changed := s.selectionActive || s.selectionSelecting
	s.selectionActive = false
	s.selectionSelecting = false
	s.selectionMoved = false
	s.autoScrollDir = 0
	s.autoScrollStep = 0
	s.autoScrollAt = time.Time{}
	s.autoScrollStartedAt = time.Time{}
	s.viewMu.Unlock()
	return changed
}

func (s *terminalSession) selectionSnapshot() (start, end terminalPoint, active bool) {
	if s == nil {
		return terminalPoint{}, terminalPoint{}, false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if !s.selectionActive {
		return terminalPoint{}, terminalPoint{}, false
	}
	start, end = normalizeTerminalSelection(s.selectionStart, s.selectionEnd)
	return start, end, true
}

func normalizeTerminalSelection(a, b terminalPoint) (terminalPoint, terminalPoint) {
	if compareTerminalPoints(a, b) <= 0 {
		return a, b
	}
	return b, a
}

func compareTerminalPoints(a, b terminalPoint) int {
	if a.Row < b.Row {
		return -1
	}
	if a.Row > b.Row {
		return 1
	}
	if a.Col < b.Col {
		return -1
	}
	if a.Col > b.Col {
		return 1
	}
	return 0
}

func terminalPointSelected(row, col int, start, end terminalPoint) bool {
	if row < start.Row || row > end.Row {
		return false
	}
	if start.Row == end.Row {
		return col >= start.Col && col <= end.Col
	}
	if row == start.Row {
		return col >= start.Col
	}
	if row == end.Row {
		return col <= end.Col
	}
	return true
}

func (s *terminalSession) hasActiveSelection() bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	return s.selectionActive
}

func (s *terminalSession) selectedText(fallbackAll bool) string {
	if s == nil || s.term == nil {
		return ""
	}
	start, end, active := s.selectionSnapshot()
	s.parserMu.Lock()
	defer s.parserMu.Unlock()
	rows, cols := s.term.Rows(), s.term.Cols()
	scrollback := s.term.ScrollbackLen()
	alternate := s.term.IsAlternateScreen()
	if rows <= 0 || cols <= 0 {
		return ""
	}
	if !active {
		if !fallbackAll {
			return ""
		}
		start = terminalPoint{Row: 0, Col: 0}
		end = terminalPoint{Row: rows - 1, Col: cols - 1}
		if !alternate {
			end.Row = scrollback + rows - 1
		}
	}
	maxRow := rows - 1
	if !alternate {
		maxRow = scrollback + rows - 1
	}
	if start.Row < 0 {
		start.Row = 0
	}
	if end.Row > maxRow {
		end.Row = maxRow
	}
	if start.Row > end.Row {
		return ""
	}

	var b strings.Builder
	for row := start.Row; row <= end.Row; row++ {
		if row > start.Row {
			b.WriteByte('\n')
		}
		fromCol := 0
		toCol := cols - 1
		if row == start.Row {
			fromCol = start.Col
		}
		if row == end.Row {
			toCol = end.Col
		}
		if fromCol < 0 {
			fromCol = 0
		}
		if toCol >= cols {
			toCol = cols - 1
		}
		line := s.virtualLineText(row, fromCol, toCol, scrollback, alternate)
		b.WriteString(line)
	}
	return b.String()
}

func (s *terminalSession) virtualLineText(row, fromCol, toCol, scrollback int, alternate bool) string {
	if s == nil || s.term == nil || fromCol > toCol {
		return ""
	}
	cells := s.virtualRow(row, toCol+1, scrollback, alternate)
	var b strings.Builder
	for _, cell := range cells[min(max(fromCol, 0), len(cells)):] {
		tc := terminalCellFromHeadless(cell)
		if tc.Rune == 0 {
			continue
		}
		b.WriteRune(tc.Rune)
	}
	return strings.TrimRight(b.String(), " ")
}

// virtualRow returns up to cols cells of a row counted from the oldest
// scrollback line. A line saved at a narrower width has fewer. The caller holds
// parserMu, and the result is valid until the next call.
func (s *terminalSession) virtualRow(row, cols, scrollback int, alternate bool) []headlessterm.Cell {
	if s == nil || s.term == nil || cols <= 0 {
		return nil
	}
	cells := s.rowCells[:0]
	if !alternate && row < scrollback {
		cells = s.scrollback.appendLine(cells, row)
	} else {
		if !alternate {
			row -= scrollback
		}
		for col := range cols {
			cell := s.term.Cell(row, col)
			if cell == nil {
				break
			}
			cells = append(cells, *cell)
		}
	}
	s.rowCells = cells
	return cells[:min(cols, len(cells))]
}
