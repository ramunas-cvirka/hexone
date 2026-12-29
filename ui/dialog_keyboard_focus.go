// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"hexone/ui/kit"
)

type dialogKeyboardFocusState struct {
	tag       uiEventTag
	wantFocus bool
}

type dialogActionVisualState struct {
	Focused bool
	Default bool
}

// action is a dialog button that looks like this state.
func (v dialogActionVisualState) action(key, label string, click *widget.Clickable, disabled bool) kit.Action {
	return kit.Action{Key: key, Label: label, Click: click, Disabled: disabled, Focused: v.Focused, Default: v.Default}
}

func (st *dialogKeyboardFocusState) attach(gtx layout.Context) {
	if st == nil {
		return
	}
	event.Op(gtx.Ops, &st.tag)
	if st.wantFocus {
		gtx.Execute(key.FocusCmd{Tag: &st.tag})
		st.wantFocus = false
	}
}

func (st *dialogKeyboardFocusState) focusKeyboard() {
	if st == nil {
		return
	}
	st.wantFocus = true
}

func dialogTabStep(mods key.Modifiers) (int, bool) {
	switch mods {
	case 0:
		return 1, true
	case key.ModShift:
		return -1, true
	default:
		return 0, false
	}
}
