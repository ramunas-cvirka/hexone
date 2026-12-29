// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"hexone/ui/kit"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type fileViewerModeSwitchAction uint8

const fileViewerModeSwitchDialogWidthDp = 260

const (
	fileViewerModeSwitchDiscard fileViewerModeSwitchAction = iota
	fileViewerModeSwitchSave
)

type fileViewerModeSwitchState struct {
	open         bool
	targetMode   string
	awaitingSave bool
	actionFocus  fileViewerModeSwitchAction
	keyFocus     dialogKeyboardFocusState
	backdrop     widget.Clickable
	discardClick widget.Clickable
	saveClick    widget.Clickable
	actionsAnim  kit.Anim
}

func (st *fileViewerModeSwitchState) openFor(targetMode string, awaitingSave bool) {
	if st == nil {
		return
	}
	st.open = true
	st.targetMode = normalizeViewerMode(targetMode)
	st.awaitingSave = awaitingSave
	st.actionFocus = fileViewerModeSwitchSave
	st.keyFocus.focusKeyboard()
	st.actionsAnim = kit.Anim{}
}

func (st *fileViewerModeSwitchState) close() {
	if st == nil {
		return
	}
	st.open = false
	st.targetMode = ""
	st.awaitingSave = false
	st.actionFocus = fileViewerModeSwitchSave
	st.actionsAnim = kit.Anim{}
}

func (st *fileViewerModeSwitchState) stepAction(step int) bool {
	if st == nil || st.awaitingSave {
		return false
	}
	order := []fileViewerModeSwitchAction{fileViewerModeSwitchDiscard, fileViewerModeSwitchSave}
	current := 0
	for i, action := range order {
		if action == st.actionFocus {
			current = i
			break
		}
	}
	next := order[kit.WrapIndex(current, len(order), step)]
	if next == st.actionFocus {
		return false
	}
	st.actionFocus = next
	return true
}

func (st *fileViewerModeSwitchState) actionVisualState(target fileViewerModeSwitchAction) dialogActionVisualState {
	if st == nil {
		return dialogActionVisualState{}
	}
	active := st.actionFocus == target
	return dialogActionVisualState{Focused: active, Default: active}
}

func viewerModeDialogName(mode string) string {
	switch normalizeViewerMode(mode) {
	case "hex":
		return "Hex"
	case "command":
		return "Cmd"
	default:
		return "File"
	}
}

func (ui *UI) openFileViewerModeSwitchPrompt(st *fileViewerState, targetMode string, awaitingSave bool) {
	if st == nil {
		return
	}
	st.closeContextMenu()
	st.closeEncodingMenu()
	ui.closeEditorContextMenu()
	st.modeSwitchPrompt.openFor(targetMode, awaitingSave)
}

func (ui *UI) closeFileViewerModeSwitchPrompt(st *fileViewerState) {
	if st == nil {
		return
	}
	st.modeSwitchPrompt.close()
}

func (ui *UI) confirmFileViewerModeSwitchDiscard(st *fileViewerState, now time.Time) {
	if st == nil || !st.modeSwitchPrompt.open || st.modeSwitchPrompt.awaitingSave {
		return
	}
	target := st.modeSwitchPrompt.targetMode
	ui.closeFileViewerModeSwitchPrompt(st)
	ui.discardFileViewerChanges(st)
	ui.setFileViewerMode(target, now)
}

func (ui *UI) confirmFileViewerModeSwitchSave(st *fileViewerState, now time.Time) {
	if st == nil || !st.modeSwitchPrompt.open || st.modeSwitchPrompt.awaitingSave {
		return
	}
	if ui.startFileViewerSave(now) {
		st.modeSwitchPrompt.awaitingSave = true
		return
	}
	if !st.editDirty && !st.saving {
		target := st.modeSwitchPrompt.targetMode
		ui.closeFileViewerModeSwitchPrompt(st)
		ui.setFileViewerMode(target, now)
	}
}

func (ui *UI) finishFileViewerModeSwitchSave(st *fileViewerState, succeeded bool, now time.Time) {
	if st == nil || !st.modeSwitchPrompt.open || !st.modeSwitchPrompt.awaitingSave {
		return
	}
	st.modeSwitchPrompt.awaitingSave = false
	if !succeeded || st.editDirty {
		st.modeSwitchPrompt.actionFocus = fileViewerModeSwitchSave
		st.modeSwitchPrompt.keyFocus.focusKeyboard()
		return
	}
	target := st.modeSwitchPrompt.targetMode
	ui.closeFileViewerModeSwitchPrompt(st)
	ui.setFileViewerMode(target, now)
}

func (ui *UI) handleFileViewerModeSwitchKeys(gtx layout.Context, st *fileViewerState) {
	if st == nil || !st.modeSwitchPrompt.open {
		return
	}
	prompt := &st.modeSwitchPrompt
	anyMods := ^key.Modifiers(0)
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &prompt.keyFocus.tag, Name: key.NameEscape, Optional: anyMods},
			key.Filter{Focus: &prompt.keyFocus.tag, Name: key.NameTab, Optional: anyMods},
			key.Filter{Focus: &prompt.keyFocus.tag, Name: key.NameLeftArrow, Optional: anyMods},
			key.Filter{Focus: &prompt.keyFocus.tag, Name: key.NameRightArrow, Optional: anyMods},
			key.Filter{Focus: &prompt.keyFocus.tag, Name: key.NameEnter, Optional: anyMods},
			key.Filter{Focus: &prompt.keyFocus.tag, Name: key.NameReturn, Optional: anyMods},
		)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameEscape:
			if !prompt.awaitingSave {
				ui.closeFileViewerModeSwitchPrompt(st)
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameTab:
			step, ok := dialogTabStep(ke.Modifiers)
			if ok && prompt.stepAction(step) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameLeftArrow:
			if ke.Modifiers == 0 && prompt.stepAction(-1) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameRightArrow:
			if ke.Modifiers == 0 && prompt.stepAction(1) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameEnter, key.NameReturn:
			if ke.Modifiers != 0 || prompt.awaitingSave {
				continue
			}
			switch prompt.actionFocus {
			case fileViewerModeSwitchDiscard:
				prompt.actionsAnim.SetPulse("discard", gtx.Now)
				ui.confirmFileViewerModeSwitchDiscard(st, gtx.Now)
			case fileViewerModeSwitchSave:
				prompt.actionsAnim.SetPulse("save", gtx.Now)
				ui.confirmFileViewerModeSwitchSave(st, gtx.Now)
			}
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func (ui *UI) layoutFileViewerModeSwitchModal(th *material.Theme, gtx layout.Context, st *fileViewerState) layout.Dimensions {
	if st == nil || !st.modeSwitchPrompt.open {
		return layout.Dimensions{}
	}
	prompt := &st.modeSwitchPrompt
	prompt.keyFocus.attach(gtx)
	ui.handleFileViewerModeSwitchKeys(gtx, st)
	if !prompt.open {
		return layout.Dimensions{}
	}

	if prompt.discardClick.Clicked(gtx) && !prompt.awaitingSave {
		prompt.actionsAnim.SetPulse("discard", gtx.Now)
		ui.confirmFileViewerModeSwitchDiscard(st, gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	if prompt.saveClick.Clicked(gtx) && !prompt.awaitingSave {
		prompt.actionsAnim.SetPulse("save", gtx.Now)
		ui.confirmFileViewerModeSwitchSave(st, gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
	}
	for prompt.backdrop.Clicked(gtx) {
	}

	return kit.Dialog{Width: ui.scaleInterfaceDp(fileViewerModeSwitchDialogWidthDp), Running: prompt.awaitingSave}.Layout(gtx, &prompt.backdrop, func(gtx layout.Context) layout.Dimensions {
		return ui.layoutFileViewerModeSwitchBody(th, gtx, st)
	})
}

func (ui *UI) layoutFileViewerModeSwitchBody(th *material.Theme, gtx layout.Context, st *fileViewerState) layout.Dimensions {
	prompt := &st.modeSwitchPrompt
	save := "Save"
	if prompt.awaitingSave {
		save = "Saving..."
	}
	style := ui.dialogStyle(th)
	transition := fmt.Sprintf("%s → %s", viewerModeDialogName(st.mode), viewerModeDialogName(prompt.targetMode))
	return style.Column(gtx, "Unsaved changes", nil,
		style.Actions(&prompt.actionsAnim,
			prompt.actionVisualState(fileViewerModeSwitchDiscard).action("discard", "Discard", &prompt.discardClick, prompt.awaitingSave),
			prompt.actionVisualState(fileViewerModeSwitchSave).action("save", save, &prompt.saveClick, prompt.awaitingSave),
		),
		layout.Rigid(style.Label("Before switching modes, choose what to do with your unsaved changes.", kit.BodySize, kit.Colors().Text).Layout),
		kit.Gap(kit.SpaceM),
		layout.Rigid(style.Caption(transition).Layout),
		kit.When(st.err != "", kit.SpaceM, style.Error(st.err).Layout),
	)
}
