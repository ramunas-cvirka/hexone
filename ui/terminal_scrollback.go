// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"image/color"
	"math"
	"unicode/utf8"

	headlessterm "github.com/danielgatis/go-headless-term"
)

const terminalScrollbackLines = 4000

// terminalScrollback is a headlessterm.ScrollbackProvider that packs lines. The
// library's own store keeps an 80-byte Cell for every column, which costs a
// 200-column tab about 65 MB; here a line is its text plus one record per run of
// equally styled cells. Every line is self-contained, so evicting it frees
// everything it used.
//
// The terminal calls it with its own lock held; rows are read under
// terminalSession.parserMu.
type terminalScrollback struct {
	ring     []terminalPackedLine
	head     int // ring index of the oldest line
	count    int
	maxLines int // 0 means unlimited

	// Reused by Push to size each stored line exactly.
	text []byte
	runs []terminalCellRun
}

type terminalPackedLine struct {
	text  string // one rune per cell
	runs  []terminalCellRun
	links []terminalCellLink
}

// terminalCellRun is the style shared by n consecutive cells.
type terminalCellRun struct {
	fg, bg, underline terminalPackedColor
	flags             headlessterm.CellFlags
	n                 uint16
}

// terminalCellLink holds the rare pointers a cell can carry.
type terminalCellLink struct {
	col       int
	hyperlink *headlessterm.Hyperlink
	image     *headlessterm.CellImage
}

func newTerminalScrollback(maxLines int) *terminalScrollback {
	return &terminalScrollback{maxLines: maxLines}
}

func (s *terminalScrollback) at(index int) *terminalPackedLine {
	return &s.ring[(s.head+index)%len(s.ring)]
}

func (s *terminalScrollback) Push(cells []headlessterm.Cell) {
	if s.maxLines > 0 && s.count >= s.maxLines {
		s.dropOldest(s.count - s.maxLines + 1)
	}
	if s.count == len(s.ring) {
		size := max(64, 2*len(s.ring))
		if s.maxLines > 0 {
			size = min(size, s.maxLines)
		}
		s.setCapacity(size)
	}
	s.count++
	*s.at(s.count - 1) = s.pack(cells)
}

func (s *terminalScrollback) pack(cells []headlessterm.Cell) terminalPackedLine {
	s.text, s.runs = s.text[:0], s.runs[:0]
	var line terminalPackedLine
	for col := range cells {
		cell := &cells[col]
		s.text = utf8.AppendRune(s.text, cell.Char)
		if cell.Hyperlink != nil || cell.Image != nil {
			line.links = append(line.links, terminalCellLink{col: col, hyperlink: cell.Hyperlink, image: cell.Image})
		}
		run := terminalCellRun{
			fg:        packTerminalColor(cell.Fg),
			bg:        packTerminalColor(cell.Bg),
			underline: packTerminalColor(cell.UnderlineColor),
			// The dirty flag tracks repaints of the live screen only, and
			// would split runs.
			flags: cell.Flags &^ headlessterm.CellFlagDirty,
		}
		if last := len(s.runs) - 1; last >= 0 && s.runs[last].n < math.MaxUint16 {
			run.n = s.runs[last].n
			if run == s.runs[last] {
				s.runs[last].n++
				continue
			}
		}
		run.n = 1
		s.runs = append(s.runs, run)
	}
	line.text = string(s.text)
	line.runs = make([]terminalCellRun, len(s.runs))
	copy(line.runs, s.runs)
	return line
}

// appendLine unpacks the line at index onto dst, so a caller that reads many
// rows can reuse one buffer.
func (s *terminalScrollback) appendLine(dst []headlessterm.Cell, index int) []headlessterm.Cell {
	if index < 0 || index >= s.count {
		return dst
	}
	line := s.at(index)
	start := len(dst)
	text := line.text
	for _, run := range line.runs {
		cell := headlessterm.Cell{
			Fg:             run.fg.color(),
			Bg:             run.bg.color(),
			UnderlineColor: run.underline.color(),
			Flags:          run.flags,
		}
		for range run.n {
			r, size := utf8.DecodeRuneInString(text)
			text = text[size:]
			cell.Char = r
			dst = append(dst, cell)
		}
	}
	for _, link := range line.links {
		dst[start+link.col].Hyperlink = link.hyperlink
		dst[start+link.col].Image = link.image
	}
	return dst
}

func (s *terminalScrollback) Line(index int) []headlessterm.Cell {
	if index < 0 || index >= s.count {
		return nil
	}
	return s.appendLine(make([]headlessterm.Cell, 0, utf8.RuneCountInString(s.at(index).text)), index)
}

func (s *terminalScrollback) Pop() []headlessterm.Cell {
	if s.count == 0 {
		return nil
	}
	cells := s.Line(s.count - 1)
	*s.at(s.count - 1) = terminalPackedLine{}
	s.count--
	return cells
}

func (s *terminalScrollback) Len() int { return s.count }

func (s *terminalScrollback) Clear() {
	s.ring, s.head, s.count = nil, 0, 0
}

func (s *terminalScrollback) MaxLines() int { return s.maxLines }

func (s *terminalScrollback) SetMaxLines(maxLines int) {
	s.maxLines = maxLines
	if maxLines > 0 && s.count > maxLines {
		s.dropOldest(s.count - maxLines)
		s.setCapacity(maxLines)
	}
}

func (s *terminalScrollback) dropOldest(n int) {
	for range n {
		*s.at(0) = terminalPackedLine{}
		s.head = (s.head + 1) % len(s.ring)
		s.count--
	}
}

// setCapacity moves the lines to a ring of the given size, oldest first.
func (s *terminalScrollback) setCapacity(size int) {
	ring := make([]terminalPackedLine, size)
	for i := range s.count {
		ring[i] = *s.at(i)
	}
	s.ring, s.head = ring, 0
}

// terminalPackedColor is a terminal colour in four bytes: its kind in the top
// one, then a palette index or RGB. The zero value is no colour.
type terminalPackedColor uint32

const (
	terminalPackedNamed terminalPackedColor = (iota + 1) << 24
	terminalPackedIndexed
	terminalPackedRGB

	terminalPackedValue terminalPackedColor = 1<<24 - 1
)

// Unpacked palette colours share these instead of allocating.
var (
	terminalNamedColors   [headlessterm.NamedColorDimForeground + 1]headlessterm.NamedColor
	terminalIndexedColors [256]headlessterm.IndexedColor
)

func init() {
	for i := range terminalNamedColors {
		terminalNamedColors[i].Name = i
	}
	for i := range terminalIndexedColors {
		terminalIndexedColors[i].Index = i
	}
}

// packTerminalColor covers every colour the terminal library puts in a cell:
// named, indexed and opaque RGB. Anything else is stored as opaque RGB.
func packTerminalColor(c color.Color) terminalPackedColor {
	switch c := c.(type) {
	case nil:
		return 0
	case *headlessterm.NamedColor:
		if c.Name >= 0 && c.Name < len(terminalNamedColors) {
			return terminalPackedNamed | terminalPackedColor(c.Name)
		}
	case *headlessterm.IndexedColor:
		if c.Index >= 0 && c.Index < len(terminalIndexedColors) {
			return terminalPackedIndexed | terminalPackedColor(c.Index)
		}
	case color.RGBA:
		return terminalPackedRGB | terminalPackedColor(c.R)<<16 | terminalPackedColor(c.G)<<8 | terminalPackedColor(c.B)
	}
	r, g, b, _ := c.RGBA()
	return terminalPackedRGB | terminalPackedColor(r>>8)<<16 | terminalPackedColor(g>>8)<<8 | terminalPackedColor(b>>8)
}

func (c terminalPackedColor) color() color.Color {
	value := c & terminalPackedValue
	switch c &^ terminalPackedValue {
	case terminalPackedNamed:
		return &terminalNamedColors[value]
	case terminalPackedIndexed:
		return &terminalIndexedColors[value]
	case terminalPackedRGB:
		return color.RGBA{R: uint8(value >> 16), G: uint8(value >> 8), B: uint8(value), A: 255}
	}
	return nil
}
