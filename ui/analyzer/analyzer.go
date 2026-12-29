// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

// Package analyzer is the protocol analyzer: it takes the bytes of a packet as
// hex text and shows the fields in them.
package analyzer

import (
	"time"

	"hexone/protocols"
	"hexone/ui/kit"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// View is the state of the analyzer.
type View struct {
	host kit.Host

	hexEd      widget.Editor
	protocol   string
	spec       *protocols.Spec
	hooks      *protocols.DefaultHookRegistry
	specError  string
	decodedHex string
	decodedFor string
	decoded    bool
	lastBytes  []byte
	lastRes    protocols.Result
	lastErr    string

	// What is selected or under the pointer is a field, not a piece of the
	// byte map. A span key is "start:end".
	selectedSpanKey string
	selectedRowID   string
	selectedHint    *protocols.Span
	hoverSpanKey    string
	hoverRowID      string
	hoverSpan       *protocols.Span
	hoverFromBytes  bool
	selectPressHeld map[string]bool

	menuOpen     bool
	menuOpenedAt time.Time
	outsideTag   byte

	scrollList widget.List
	clicks     map[string]*widget.Clickable
	copiedAt   time.Time
}

// New returns an analyzer for the protocols that spec describes.
func New(spec []byte) *View {
	st := &View{
		scrollList:      widget.List{List: layout.List{Axis: layout.Vertical}},
		clicks:          map[string]*widget.Clickable{},
		selectPressHeld: map[string]bool{},
		protocol:        "gt06",
	}
	st.hexEd.SingleLine = true
	st.hexEd.Filter = "0123456789abcdefABCDEFxX ,:\t\r\n-_"
	var err error
	if st.spec, err = protocols.LoadSpecYAML(spec); err != nil {
		st.spec, st.specError = nil, err.Error()
		return st
	}
	st.hooks = protocols.NewDefaultHookRegistry()
	if !protocolExists(st.spec, st.protocol) && len(st.spec.Protocols) > 0 {
		st.protocol = st.spec.Protocols[0].Name
	}
	return st
}

// SetHex replaces the packet.
func (st *View) SetHex(text string) {
	st.hexEd.SetText(text)
}

// SelectField selects the first field with this name and reports whether
// there is one.
func (st *View) SelectField(name string) bool {
	st.decode()
	for _, row := range leafRows(st) {
		if row.Span.Name == name {
			st.selectedSpanKey, st.selectedRowID, st.selectedHint = "", "", nil
			st.toggleSelection(rangeKey(row.Span.Start, row.Span.End), row.Key, row.Span)
			return true
		}
	}
	return false
}

func (st *View) decode() {
	text := st.hexEd.Text()
	if st.decoded && st.decodedFor == st.protocol && st.decodedHex == text {
		return
	}
	st.decoded, st.decodedFor, st.decodedHex = true, st.protocol, text
	st.lastErr, st.lastRes, st.lastBytes = "", protocols.Result{}, nil
	st.selectedHint = nil
	st.scrollList.Position = layout.Position{}
	clear(st.selectPressHeld)

	data, err := protocols.ParseHexText(text)
	switch {
	case err != nil:
		st.lastErr = err.Error()
	case st.spec == nil:
		st.lastErr = st.specError
	default:
		st.lastBytes = data
		if st.lastRes, err = st.spec.Decode(st.protocol, data, st.hooks); err != nil {
			st.lastErr = err.Error()
		}
	}
}

// Layout draws the analyzer.
func (st *View) Layout(th *material.Theme, gtx layout.Context, host kit.Host) layout.Dimensions {
	st.host = host
	st.decode()
	// What is under the pointer is found again while drawing.
	st.hoverSpanKey, st.hoverRowID, st.hoverSpan, st.hoverFromBytes = "", "", nil, false

	inset := layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7), Top: unit.Dp(5), Bottom: unit.Dp(5)}
	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		widgets := []layout.Widget{
			func(gtx layout.Context) layout.Dimensions { return st.inputRow(th, gtx) },
			func(gtx layout.Context) layout.Dimensions { return statusRow(th, gtx, st) },
			func(gtx layout.Context) layout.Dimensions {
				return sectionHeader(th, gtx, st.host.Face, "BYTE MAP", byteCount(st), nil)
			},
			func(gtx layout.Context) layout.Dimensions { return byteMap(th, gtx, st) },
			func(gtx layout.Context) layout.Dimensions { return inspector(th, gtx, st, shownSpan(st)) },
			func(gtx layout.Context) layout.Dimensions {
				return sectionHeader(th, gtx, st.host.Face, "PARSED DECODE TREE", fieldCount(st), nil)
			},
		}
		rows := treeRows(st)
		if len(rows) == 0 {
			widgets = append(widgets, func(gtx layout.Context) layout.Dimensions { return emptyTree(th, gtx, st) })
		}
		for _, row := range rows {
			widgets = append(widgets, func(gtx layout.Context) layout.Dimensions { return layoutTreeRow(th, gtx, st, row) })
		}
		return fillSurface(gtx, func(gtx layout.Context) layout.Dimensions {
			return listStyle(th, &st.scrollList).LayoutWidgets(gtx, widgets...)
		})
	})
}

func (st *View) handleSelectTogglePress(pressID string, c *widget.Clickable, spanKey, rowID string, sp *protocols.Span) {
	if st == nil || c == nil {
		return
	}
	if st.selectPressHeld == nil {
		st.selectPressHeld = map[string]bool{}
	}
	if c.Pressed() {
		if !st.selectPressHeld[pressID] {
			st.selectPressHeld[pressID] = true
			st.toggleSelection(spanKey, rowID, sp)
		}
		return
	}
	delete(st.selectPressHeld, pressID)
}

func (st *View) toggleSelection(spanKey, rowID string, sp *protocols.Span) {
	if st == nil || spanKey == "" || sp == nil {
		return
	}
	if st.selectedSpanKey == spanKey {
		st.selectedSpanKey = ""
		st.selectedRowID = ""
		st.selectedHint = nil
		return
	}
	st.selectedSpanKey = spanKey
	st.selectedRowID = rowID
	st.selectedHint = sp
}

func (st *View) click(key string) *widget.Clickable {
	if st.clicks == nil {
		st.clicks = map[string]*widget.Clickable{}
	}
	if c, ok := st.clicks[key]; ok {
		return c
	}
	c := new(widget.Clickable)
	st.clicks[key] = c
	return c
}
