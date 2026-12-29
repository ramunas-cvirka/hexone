// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"hexone/ui/kit"
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func (s *terminalSession) openContextMenu(pos image.Point, now time.Time) {
	if s == nil {
		return
	}
	s.viewMu.Lock()
	s.menuOpen = true
	s.menuPos = pos
	s.menuRect = image.Rectangle{}
	s.menuItemRects = nil
	s.menuOpenedAt = now
	s.menuHoverID = ""
	s.menuHoverAnim = kit.Anim{}
	s.viewMu.Unlock()
}

func (s *terminalSession) closeContextMenu() bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	changed := s.menuOpen
	s.menuOpen = false
	s.menuRect = image.Rectangle{}
	s.menuItemRects = nil
	s.menuOpenedAt = time.Time{}
	s.menuHoverID = ""
	s.menuHoverAnim = kit.Anim{}
	s.viewMu.Unlock()
	return changed
}

func (ui *UI) layoutTerminalContextMenu(th *material.Theme, gtx layout.Context, st *terminalSession) layout.Dimensions {
	if st == nil {
		return layout.Dimensions{}
	}
	st.viewMu.Lock()
	open := st.menuOpen
	st.viewMu.Unlock()
	if !open {
		return layout.Dimensions{}
	}

	items := ui.terminalContextMenuItems(st)
	if ui.handleTerminalContextMenuPointer(gtx, st) {
		gtx.Execute(op.InvalidateCmd{})
	}

	st.viewMu.Lock()
	open = st.menuOpen
	openedAt := st.menuOpenedAt
	menuPos := st.menuPos
	st.viewMu.Unlock()
	if !open {
		return layout.Dimensions{}
	}

	alpha, slideY, animating := kit.Opening(gtx.Now, openedAt)
	if animating {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(16 * time.Millisecond)})
	}
	menuDims := ui.terminalContextMenuSize(th, gtx, items)
	blockClip := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	event.Op(gtx.Ops, &st.menuTag)
	blockClip.Pop()

	anchor := menuPos
	anchor.Y += slideY
	anchor = clampFilePaneMenuPoint(anchor, menuDims, gtx.Constraints.Max)
	st.setTerminalMenuGeometry(anchor, menuDims, ui.terminalContextMenuItemRects(gtx, anchor, menuDims.X, items))
	if st.setTerminalMenuHover(terminalContextMenuHoveredItemID(items), gtx.Now) {
		gtx.Execute(op.InvalidateCmd{})
	}

	bodyClip := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	offset := op.Offset(anchor).Push(gtx.Ops)
	cardGtx := gtx
	cardGtx.Constraints = layout.Exact(menuDims)
	ui.layoutTerminalContextMenuCard(th, cardGtx, st, items, menuDims.X, alpha)
	offset.Pop()
	bodyClip.Pop()

	menuClip := clip.Rect(image.Rectangle{Min: anchor, Max: anchor.Add(menuDims)}).Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &st.menuActionTag)
	pass.Pop()
	menuClip.Pop()

	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (ui *UI) handleTerminalContextMenuPointer(gtx layout.Context, st *terminalSession) bool {
	if ui == nil || st == nil {
		return false
	}
	changed := false
	consumedSurface := false
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &st.menuActionTag,
			Kinds:  pointer.Press,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		consumedSurface = true
		if !pe.Buttons.Contain(pointer.ButtonPrimary) {
			continue
		}
		pos := pe.Position.Round()
		id, disabled, ok := st.terminalMenuItemAt(pos)
		if !ok || disabled {
			continue
		}
		ui.activateTerminalContextMenuItem(gtx, st, id)
		changed = true
	}
	if consumedSurface {
		return changed
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &st.menuTag,
			Kinds:  pointer.Press,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pos := pe.Position.Round()
		if pe.Buttons.Contain(pointer.ButtonPrimary) {
			if id, disabled, ok := st.terminalMenuItemAt(pos); ok {
				if !disabled {
					ui.activateTerminalContextMenuItem(gtx, st, id)
					changed = true
				}
				continue
			}
		}
		if st.terminalMenuContains(pos) {
			continue
		}
		if pe.Buttons.Contain(pointer.ButtonSecondary) {
			st.openContextMenu(pos, gtx.Now)
			changed = true
			continue
		}
		if pe.Buttons.Contain(pointer.ButtonPrimary) {
			if st.closeContextMenu() {
				changed = true
			}
		}
	}
	return changed
}

func (ui *UI) activateTerminalContextMenuItem(gtx layout.Context, st *terminalSession, id string) {
	if ui == nil || st == nil {
		return
	}
	switch id {
	case "copy":
		_ = ui.copyTerminalText(gtx, true)
	case "paste":
		_ = ui.pasteTerminalText(gtx)
	case "select-all":
		_ = st.selectAll()
	case "go-pane-1":
		ui.terminalGoToPaneDir(0, gtx.Now)
	case "go-pane-2":
		ui.terminalGoToPaneDir(1, gtx.Now)
	case "set-pane-1":
		ui.setPaneDirToTerminalDir(0, gtx.Now)
	case "set-pane-2":
		ui.setPaneDirToTerminalDir(1, gtx.Now)
	}
	st.closeContextMenu()
}

type terminalContextMenuItem struct {
	id        string
	label     string
	click     *widget.Clickable
	separator bool
	disabled  bool
}

type terminalMenuItemRect struct {
	id       string
	rect     image.Rectangle
	disabled bool
}

func (ui *UI) terminalContextMenuSize(th *material.Theme, gtx layout.Context, items []terminalContextMenuItem) image.Point {
	width := 0
	for _, item := range items {
		if item.separator {
			continue
		}
		lbl := material.Body2(th, item.label)
		lbl.Font.Typeface = ui.mainTypeface()
		lbl.TextSize = ui.functionBarTextSize()
		lbl.Font.Weight = font.Medium
		if measured := kit.MeasureLabel(gtx, lbl).Size.X + gtx.Dp(unit.Dp(18)); measured > width {
			width = measured
		}
	}
	if minW := gtx.Dp(unit.Dp(122)); width < minW {
		width = minW
	}
	if width > gtx.Constraints.Max.X {
		width = gtx.Constraints.Max.X
	}
	if width < 1 {
		width = 1
	}
	height := gtx.Dp(unit.Dp(2))
	for _, item := range items {
		if item.separator {
			height += ui.fileContextMenuSeparatorHeight(gtx)
			continue
		}
		height += ui.fileContextMenuRowHeight(gtx, fileContextMenuItem{ID: item.id, Label: item.label, Disabled: item.disabled})
	}
	if height < 1 {
		height = 1
	}
	if height > gtx.Constraints.Max.Y {
		height = gtx.Constraints.Max.Y
	}
	return image.Pt(width, height)
}

func (ui *UI) terminalContextMenuItemRects(gtx layout.Context, anchor image.Point, width int, items []terminalContextMenuItem) []terminalMenuItemRect {
	y := anchor.Y + gtx.Dp(unit.Dp(1))
	rects := make([]terminalMenuItemRect, 0, len(items))
	for _, item := range items {
		if item.separator {
			y += ui.fileContextMenuSeparatorHeight(gtx)
			continue
		}
		rowH := ui.fileContextMenuRowHeight(gtx, fileContextMenuItem{ID: item.id, Label: item.label, Disabled: item.disabled})
		rects = append(rects, terminalMenuItemRect{
			id:       item.id,
			rect:     image.Rect(anchor.X, y, anchor.X+width, y+rowH),
			disabled: item.disabled,
		})
		y += rowH
	}
	return rects
}

func (s *terminalSession) setTerminalMenuGeometry(anchor, size image.Point, items []terminalMenuItemRect) {
	if s == nil {
		return
	}
	s.viewMu.Lock()
	s.menuRect = image.Rectangle{Min: anchor, Max: anchor.Add(size)}
	s.menuItemRects = append(s.menuItemRects[:0], items...)
	s.viewMu.Unlock()
}

func (s *terminalSession) terminalMenuContains(pos image.Point) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	rect := s.menuRect
	s.viewMu.Unlock()
	return viewerPointInRect(pos, rect)
}

func (s *terminalSession) terminalMenuItemAt(pos image.Point) (id string, disabled bool, ok bool) {
	if s == nil {
		return "", false, false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	for _, item := range s.menuItemRects {
		if viewerPointInRect(pos, item.rect) {
			return item.id, item.disabled, true
		}
	}
	return "", false, false
}

func (s *terminalSession) setTerminalMenuHover(id string, now time.Time) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	if s.menuHoverID == id {
		return false
	}
	s.menuHoverID = id
	s.menuHoverAnim.SetHover(id, now)
	return true
}

func (ui *UI) layoutTerminalContextMenuCard(th *material.Theme, gtx layout.Context, st *terminalSession, items []terminalContextMenuItem, width int, alpha float32) layout.Dimensions {
	theme := ui.filePanePopupTheme()
	cardGtx := gtx
	cardGtx.Constraints.Min.Y = 0
	return kit.FixedWidth(cardGtx, width, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return kit.FillRoundedClip(
			gtx,
			gtx.Dp(unit.Dp(filePaneOverlayCornerDp)),
			kit.Fade(theme.Bg, alpha),
			kit.Fade(theme.Border, alpha),
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Inset{Top: unit.Dp(1), Bottom: unit.Dp(1)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					children := make([]layout.FlexChild, 0, len(items))
					for _, item := range items {
						item := item
						if item.separator {
							children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								sepH := ui.fileContextMenuSeparatorHeight(gtx)
								return kit.FixedHeight(gtx, sepH, func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Left: unit.Dp(6), Right: unit.Dp(6), Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										h := gtx.Dp(unit.Dp(1))
										if h < 1 {
											h = 1
										}
										return kit.Fill(gtx, kit.Fade(theme.Divider, alpha), func(gtx layout.Context) layout.Dimensions {
											return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
										})
									})
								})
							}))
							continue
						}
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							menuItem := fileContextMenuItem{ID: item.id, Label: item.label, Disabled: item.disabled}
							hoverFill, hoverAnim := st.terminalMenuHoverFill(gtx.Now, item.id)
							if hoverAnim {
								gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(16 * time.Millisecond)})
							}
							dims, animating := ui.layoutTerminalContextMenuItem(th, gtx, theme, item.click, menuItem, hoverFill, alpha, width, ui.fileContextMenuRowHeight(gtx, menuItem))
							if animating {
								gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(16 * time.Millisecond)})
							}
							return dims
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				})
			},
		)
	})
}

func (ui *UI) terminalContextMenuItems(st *terminalSession) []terminalContextMenuItem {
	if st == nil {
		return nil
	}
	paneDirAvailable := func(idx int) bool {
		return ui != nil && idx >= 0 && idx < len(ui.filePanes) && terminalPaneLocalDir(ui.filePanes[idx]) != ""
	}
	return []terminalContextMenuItem{
		{id: "copy", label: "Copy", click: &st.menuCopy},
		{id: "paste", label: "Paste", click: &st.menuPaste},
		{id: "select-all", label: "Select All", click: &st.menuSelectAll},
		{id: "sep-pane", separator: true},
		{id: "go-pane-1", label: "cd to Left Pane", click: &st.menuGoPane1, disabled: !paneDirAvailable(0)},
		{id: "go-pane-2", label: "cd to Right Pane", click: &st.menuGoPane2, disabled: !paneDirAvailable(1)},
		{id: "set-pane-1", label: "Set Left Pane to Terminal Dir", click: &st.menuSetPane1, disabled: ui == nil || len(ui.filePanes) <= 0 || ui.filePanes[0] == nil},
		{id: "set-pane-2", label: "Set Right Pane to Terminal Dir", click: &st.menuSetPane2, disabled: ui == nil || len(ui.filePanes) <= 1 || ui.filePanes[1] == nil},
	}
}

func (ui *UI) layoutTerminalContextMenuItem(th *material.Theme, gtx layout.Context, theme kit.PopupColors, click *widget.Clickable, item fileContextMenuItem, hoverFill, alpha float32, width, rowH int) (layout.Dimensions, bool) {
	if click == nil {
		return layout.Dimensions{}, false
	}
	hoverT := smoothstep01(clamp01(hoverFill))
	dims := click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if !item.Disabled {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		bg := color.NRGBA{}
		fg := kit.Fade(theme.Text, alpha)
		if item.Disabled {
			fg = kit.Fade(theme.DisabledText, alpha)
		} else if hoverT > 0 {
			bg = kit.Fade(theme.HoverBg, alpha*hoverT)
			fg = kit.Fade(kit.Mix(theme.Text, theme.HoverText, hoverT), alpha)
		}
		return kit.FixedWidth(gtx, width, func(gtx layout.Context) layout.Dimensions {
			return kit.FixedHeight(gtx, rowH, func(gtx layout.Context) layout.Dimensions {
				return kit.Fill(gtx, bg, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body2(th, item.Label)
						lbl.Font.Typeface = ui.mainTypeface()
						lbl.TextSize = ui.functionBarTextSize()
						lbl.Font.Weight = font.Medium
						lbl.Color = fg
						lbl.MaxLines = 1
						lbl.Truncator = "..."
						return kit.CenteredLabel(gtx, lbl)
					})
				})
			})
		})
	})
	return dims, hoverT > 0 && hoverT < 1
}

func (s *terminalSession) terminalMenuHoverFill(now time.Time, id string) (float32, bool) {
	if s == nil {
		return 0, false
	}
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	fill, animating := s.menuHoverAnim.Hover(now, id)
	return fill, animating
}

func terminalContextMenuHoveredItemID(items []terminalContextMenuItem) string {
	for _, item := range items {
		if item.separator || item.disabled || item.click == nil {
			continue
		}
		if item.click.Hovered() {
			return item.id
		}
	}
	return ""
}

func (s *terminalSession) contextMenuConsumesPointer(pos image.Point) bool {
	if s == nil {
		return false
	}
	s.viewMu.Lock()
	open := s.menuOpen
	rect := s.menuRect
	s.viewMu.Unlock()
	return open && viewerPointInRect(pos, rect)
}
