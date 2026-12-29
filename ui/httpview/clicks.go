// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package httpview

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"hexone/httpclient"
)

func (st *View) handleClientClicks(gtx layout.Context) {
	flushEnvironmentSingleClick(gtx, st)
	handleChoiceMenuDismissPresses(gtx, st)
	handleSelectorSecondaryPresses(gtx, st)
	previousRequestAuthType := st.requestAuth.typeName
	previousRequestAuthLocation := st.requestAuth.apiKeyLocation()
	if handleAuthEditorClicks(gtx, &st.requestAuth, true) {
		switch {
		case previousRequestAuthType != st.requestAuth.typeName:
			st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyRequestAuthTab})
		case previousRequestAuthLocation != st.requestAuth.apiKeyLocation():
			st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyRequestAuthLoc})
		}
	}
	for st.requestAuth.editEnvClick.Clicked(gtx) {
		if st.file != nil && st.environment >= 0 && st.environment < len(st.file.Environments) {
			st.openEnvironmentEditor(st.environment, false)
		}
	}
	ensureChoiceClicks(&st.methodMenuClicks, len(methods))
	environmentCount := 0
	if st.file != nil {
		environmentCount = len(st.file.Environments)
	}
	ensureChoiceClicks(&st.envMenuClicks, environmentCount)
	ensureChoiceClicks(&st.treeMenuRunClicks, environmentCount)
	for st.treeMenuRenameClick.Clicked(gtx) {
		row := st.treeMenuRow
		st.treeMenuOpen = false
		st.beginTreeRename(row)
	}
	for index := range st.treeMenuRunClicks {
		for st.treeMenuRunClicks[index].Clicked(gtx) {
			row := st.treeMenuRow
			st.treeMenuOpen = false
			if row.kind == "request" && st.requestAt(row.ref) != nil {
				st.environment = index
				st.selectRequest(row.ref)
				st.startRequest()
			}
		}
	}
	for st.treeMenuDeleteClick.Clicked(gtx) {
		row := st.treeMenuRow
		st.treeMenuOpen = false
		if st.deleteTreeRow(row) {
			_ = st.saveCollections()
		}
	}
	for index := range st.methodMenuClicks {
		for st.methodMenuClicks[index].Clicked(gtx) {
			st.method = methods[index]
			st.methodMenuOpen = false
		}
	}
	for index := range st.envMenuClicks {
		for st.envMenuClicks[index].Clicked(gtx) {
			st.envCyclePending = false
			st.closeEnvironmentEditor()
			st.environment = index
			st.envMenuOpen = false
		}
	}
	for st.addEnvironmentClick.Clicked(gtx) {
		st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyEnvironmentGroup, index: 1})
		st.envCyclePending = false
		if st.addEnvironment() {
			_ = st.saveCollections()
			st.openEnvironmentEditor(st.environment, true)
		}
	}
	for st.addCollectionClick.Clicked(gtx) {
		st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyEnvironmentGroup, index: 2})
		if st.addCollection() {
			st.beginTreeRename(st.treeSelected)
			_ = st.saveCollections()
		}
	}
	for st.addRequestClick.Clicked(gtx) {
		st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyEnvironmentGroup, index: 3})
		if st.addRequestToSelection() {
			st.beginTreeRename(st.treeSelected)
			_ = st.saveCollections()
		}
	}
	for st.methodClick.Clicked(gtx) {
		st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyMethod})
		st.methodMenuOpen = false
		index := 0
		for i, method := range methods {
			if method == st.method {
				index = i
				break
			}
		}
		st.method = methods[(index+1)%len(methods)]
	}
	for {
		click, ok := st.envClick.Update(gtx)
		if !ok {
			break
		}
		st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyEnvironmentGroup, index: 0})
		st.envMenuOpen = false
		if st.file == nil || len(st.file.Environments) == 0 {
			continue
		}
		if click.NumClicks >= 2 {
			origin := st.environment
			if st.envCyclePending {
				origin = st.envCycleOrigin
			}
			st.envCyclePending = false
			st.environment = origin
			st.openEnvironmentEditor(origin, true)
			continue
		}
		if st.envCyclePending && gtx.Now.Before(st.envCycleDue) {
			origin := st.envCycleOrigin
			st.envCyclePending = false
			st.environment = origin
			st.openEnvironmentEditor(origin, true)
			continue
		}
		st.envCycleOrigin = st.environment
		st.envCyclePending = true
		st.envCycleDue = gtx.Now.Add(400 * time.Millisecond)
		gtx.Execute(op.InvalidateCmd{At: st.envCycleDue})
	}
	for st.detailAddClick.Clicked(gtx) {
		st.closeChoiceMenus()
		var editor *widget.Editor
		line := ""
		switch st.detailMode {
		case detailParams:
			editor, line = &st.queryEd, "key=value"
		case detailHeaders:
			editor, line = &st.headersEd, "Header: value"
		case detailAuth:
			if st.requestAuth.typeName == httpclient.AuthNone {
				st.requestAuth.typeName = httpclient.AuthBearer
			}
			editor, line = &st.requestAuth.tokenEd, "{{token}}"
		case detailBody:
			st.detailMode = detailParams
			editor, line = &st.queryEd, "key=value"
		}
		if editor != nil {
			appendEditorLine(editor, line)
			gtx.Execute(key.FocusCmd{Tag: editor})
		}
	}
	for st.sendClick.Clicked(gtx) {
		st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyCommandGroup, index: 0})
		st.closeChoiceMenus()
		st.startRequest()
	}
	for st.saveClick.Clicked(gtx) {
		st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyCommandGroup, index: 1})
		st.closeChoiceMenus()
		_ = st.saveCollections()
	}
	detailModes := []string{detailParams, detailHeaders, detailAuth, detailBody}
	for index := range st.detailClicks {
		for st.detailClicks[index].Clicked(gtx) {
			st.closeChoiceMenus()
			st.detailMode = detailModes[index]
			st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyDetailTab, index: index})
		}
	}
	responseModes := []string{responsePretty, responseRaw, responseHeaders}
	for index := range st.responseClicks {
		for st.responseClicks[index].Clicked(gtx) {
			st.closeChoiceMenus()
			st.responseMode = responseModes[index]
			st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyResponseTab, index: index})
			st.updateResponseEditor()
		}
	}

	rows := st.collectionRows()
	st.ensureRequestClicks(len(rows))
	st.ensureGroupClicks(len(rows))
	st.handleTreeSecondaryPresses(gtx, rows)
	for index := range rows {
		if rows[index].kind == "request" {
			for {
				click, ok := st.requestClicks[index].Update(gtx)
				if !ok {
					break
				}
				st.closeChoiceMenus()
				st.selectTreeRequest(rows[index])
				st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyTree})
				if click.NumClicks >= 2 {
					st.beginTreeRename(rows[index])
				}
			}
		} else {
			for {
				click, ok := st.groupClicks[index].Update(gtx)
				if !ok {
					break
				}
				st.closeChoiceMenus()
				if st.envEditorOpen {
					st.closeEnvironmentEditor()
					gtx.Execute(key.FocusCmd{})
				}
				if st.cancelTreeRenameForSelection(rows[index]) {
					gtx.Execute(key.FocusCmd{})
				}
				if (rows[index].kind == "collection" || rows[index].kind == "folder") && click.NumClicks >= 2 {
					// The first click in the pair toggled the group; restore its
					// prior expansion while the double-click enters rename mode.
					if rows[index].kind == "collection" {
						collection := rows[index].ref.collection
						st.collapsedCollections[collection] = !st.collapsedCollections[collection]
					} else {
						folder := [2]int{rows[index].ref.collection, rows[index].ref.folder}
						st.collapsedFolders[folder] = !st.collapsedFolders[folder]
					}
					st.beginTreeRename(rows[index])
					continue
				}
				st.selectTreeGroup(rows[index])
				st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyTree})
			}
		}
	}
}

func flushEnvironmentSingleClick(gtx layout.Context, st *View) {
	if st == nil || !st.envCyclePending {
		return
	}
	if gtx.Now.Before(st.envCycleDue) {
		gtx.Execute(op.InvalidateCmd{At: st.envCycleDue})
		return
	}
	st.envCyclePending = false
	st.closeEnvironmentEditor()
	if st.file == nil || len(st.file.Environments) == 0 {
		return
	}
	st.environment = (st.envCycleOrigin + 1) % len(st.file.Environments)
}

func (st *View) closeChoiceMenus() {
	if st == nil {
		return
	}
	st.methodMenuOpen = false
	st.envMenuOpen = false
	st.treeMenuOpen = false
}

func handleChoiceMenuDismissPresses(gtx layout.Context, st *View) {
	if st == nil {
		return
	}
	insideMenu := false
	for {
		eventValue, ok := gtx.Event(pointer.Filter{Target: &st.menuSurfaceTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if pointerEvent, ok := eventValue.(pointer.Event); ok && pointerEvent.Buttons != 0 {
			insideMenu = true
		}
	}
	for {
		eventValue, ok := gtx.Event(pointer.Filter{Target: &st.menuDismissTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if pointerEvent, ok := eventValue.(pointer.Event); ok && pointerEvent.Buttons != 0 && !insideMenu {
			st.closeChoiceMenus()
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func registerMenuSurface(gtx layout.Context, st *View, size image.Point) {
	if st == nil || size.X <= 0 || size.Y <= 0 {
		return
	}
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &st.menuSurfaceTag)
	pass.Pop()
	stack.Pop()
}

func registerMenuDismissGlobal(gtx layout.Context, st *View) {
	if st == nil || (!st.methodMenuOpen && !st.envMenuOpen && !st.treeMenuOpen) {
		return
	}
	stack := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &st.menuDismissTag)
	pass.Pop()
	stack.Pop()
}

func (st *View) handleTreeSecondaryPresses(gtx layout.Context, rows []httpCollectionRow) {
	if st == nil {
		return
	}
	for index, row := range rows {
		var target *widget.Clickable
		if row.kind == "request" {
			if index >= len(st.requestClicks) {
				continue
			}
			target = &st.requestClicks[index]
		} else {
			if index >= len(st.groupClicks) {
				continue
			}
			target = &st.groupClicks[index]
		}
		for {
			eventValue, ok := gtx.Event(pointer.Filter{Target: target, Kinds: pointer.Press})
			if !ok {
				break
			}
			pointerEvent, ok := eventValue.(pointer.Event)
			if !ok || !pointerEvent.Buttons.Contain(pointer.ButtonSecondary) {
				continue
			}
			st.closeChoiceMenus()
			st.closeEnvironmentEditor()
			st.finishTreeRename(false)
			if row.kind == "request" {
				st.selectRequest(row.ref)
			} else {
				st.treeSelected = row
				st.hasTreeSelected = true
			}
			st.treeMenuRow = row
			st.treeMenuRowIndex = index
			st.treeMenuOpen = true
			st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyTreeMenu})
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func (st *View) handleTreeRename(gtx layout.Context) {
	if st == nil || !st.treeRenameActive {
		return
	}
	for {
		eventValue, ok := gtx.Event(key.Filter{Focus: &st.treeRenameEd, Name: key.NameEscape})
		if !ok {
			break
		}
		keyEvent, ok := eventValue.(key.Event)
		if ok && keyEvent.State == key.Press {
			st.finishTreeRename(false)
			gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
	for {
		eventValue, ok := st.treeRenameEd.Update(gtx)
		if !ok {
			break
		}
		submit, ok := eventValue.(widget.SubmitEvent)
		if !ok {
			continue
		}
		st.treeRenameEd.SetText(submit.Text)
		changed := st.finishTreeRename(true)
		if changed {
			_ = st.saveCollections()
		}
		gtx.Execute(op.InvalidateCmd{})
		return
	}
}

func (st *View) selectTreeRequest(row httpCollectionRow) bool {
	if st == nil || row.kind != "request" {
		return false
	}
	cancelledRename := st.cancelTreeRenameForSelection(row)
	if st.envEditorOpen {
		st.closeEnvironmentEditor()
		cancelledRename = true
	}
	st.selectRequest(row.ref)
	return cancelledRename
}

func (st *View) cancelTreeRenameForSelection(row httpCollectionRow) bool {
	if st == nil || !st.treeRenameActive || st.treeRenameMatches(row) {
		return false
	}
	st.finishTreeRename(false)
	return true
}

func handleSelectorSecondaryPresses(gtx layout.Context, st *View) {
	if st == nil {
		return
	}
	selectors := []struct {
		click *widget.Clickable
		open  *bool
	}{
		{click: &st.methodClick, open: &st.methodMenuOpen},
		{click: &st.envClick, open: &st.envMenuOpen},
	}
	for _, selector := range selectors {
		for {
			eventValue, ok := gtx.Event(pointer.Filter{Target: selector.click, Kinds: pointer.Press})
			if !ok {
				break
			}
			pointerEvent, ok := eventValue.(pointer.Event)
			if !ok || !pointerEvent.Buttons.Contain(pointer.ButtonSecondary) {
				continue
			}
			wasOpen := *selector.open
			st.closeChoiceMenus()
			*selector.open = !wasOpen
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func ensureChoiceClicks(clicks *[]widget.Clickable, count int) {
	if count < 0 {
		count = 0
	}
	if len(*clicks) != count {
		*clicks = make([]widget.Clickable, count)
	}
}
