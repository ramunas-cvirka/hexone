// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package httpview

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"hexone/httpclient"
	"hexone/ui/kit"
)

type httpKeyboardTarget struct {
	kind  string
	index int
}

const (
	keyEnvironmentGroup = "environment-group"
	keyTree             = "tree"
	keyRequestTab       = "request-tabs"
	keyMethod           = "method"
	keyURL              = "url"
	keyCommandGroup     = "command-group"
	keyDetailTab        = "detail-tabs"
	keyRequestAuthTab   = "request-auth-tabs"
	keyRequestAuthUser  = "request-auth-username"
	keyRequestAuthPass  = "request-auth-password"
	keyRequestAuthToken = "request-auth-token"
	keyRequestAuthKey   = "request-auth-key-name"
	keyRequestAuthLoc   = "request-auth-location"
	keyRequestAuthValue = "request-auth-value"
	keyResponseTab      = "response-tabs"
	keyTreeMenu         = "tree-menu"

	keyEnvName         = "env-name"
	keyEnvAuthTab      = "env-auth-tabs"
	keyEnvAuthUsername = "env-auth-username"
	keyEnvAuthPassword = "env-auth-password"
	keyEnvAuthToken    = "env-auth-token"
	keyEnvAuthKeyName  = "env-auth-key-name"
	keyEnvAuthLocation = "env-auth-location"
	keyEnvAuthValue    = "env-auth-value"
	keyEnvVariables    = "env-variables"
	keyEnvActions      = "env-actions"
)

func (st *View) keyboardTargets() []httpKeyboardTarget {
	if st == nil {
		return nil
	}
	if st.treeMenuOpen {
		return []httpKeyboardTarget{{kind: keyTreeMenu}}
	}
	if st.envEditorOpen {
		targets := []httpKeyboardTarget{{kind: keyEnvName}, {kind: keyEnvAuthTab}}
		switch st.environmentAuth.typeName {
		case httpclient.AuthBasic:
			targets = append(targets,
				httpKeyboardTarget{kind: keyEnvAuthUsername},
				httpKeyboardTarget{kind: keyEnvAuthPassword},
			)
		case httpclient.AuthBearer:
			targets = append(targets, httpKeyboardTarget{kind: keyEnvAuthToken})
		case httpclient.AuthAPIKey:
			targets = append(targets,
				httpKeyboardTarget{kind: keyEnvAuthKeyName},
				httpKeyboardTarget{kind: keyEnvAuthLocation},
				httpKeyboardTarget{kind: keyEnvAuthValue},
			)
		}
		return append(targets,
			httpKeyboardTarget{kind: keyEnvVariables},
			httpKeyboardTarget{kind: keyEnvActions},
		)
	}

	targets := []httpKeyboardTarget{
		{kind: keyEnvironmentGroup},
		{kind: keyTree},
	}
	if len(st.openTabs) > 0 {
		targets = append(targets, httpKeyboardTarget{kind: keyRequestTab})
	}
	targets = append(targets,
		httpKeyboardTarget{kind: keyMethod},
		httpKeyboardTarget{kind: keyURL},
		httpKeyboardTarget{kind: keyCommandGroup},
		httpKeyboardTarget{kind: keyDetailTab},
	)
	if st.detailMode == detailAuth {
		targets = append(targets, httpKeyboardTarget{kind: keyRequestAuthTab})
		switch st.requestAuth.typeName {
		case httpclient.AuthBasic:
			targets = append(targets,
				httpKeyboardTarget{kind: keyRequestAuthUser},
				httpKeyboardTarget{kind: keyRequestAuthPass},
			)
		case httpclient.AuthBearer:
			targets = append(targets, httpKeyboardTarget{kind: keyRequestAuthToken})
		case httpclient.AuthAPIKey:
			targets = append(targets,
				httpKeyboardTarget{kind: keyRequestAuthKey},
				httpKeyboardTarget{kind: keyRequestAuthLoc},
				httpKeyboardTarget{kind: keyRequestAuthValue},
			)
		}
	}
	return append(targets, httpKeyboardTarget{kind: keyResponseTab})
}

func indexKeyboardTarget(targets []httpKeyboardTarget, target httpKeyboardTarget) int {
	for index := range targets {
		if targets[index].kind == target.kind {
			return index
		}
	}
	return -1
}

func (st *View) focusKeyboardTarget(gtx layout.Context, target httpKeyboardTarget) {
	if st == nil {
		return
	}
	switch target.kind {
	case keyEnvironmentGroup:
		target.index = max(0, min(3, target.index))
	case keyRequestTab:
		target.index = max(0, min(len(st.openTabs)-1, st.activeTab))
	case keyCommandGroup:
		target.index = max(0, min(1, target.index))
	case keyDetailTab:
		target.index = choiceIndex([]string{detailParams, detailHeaders, detailAuth, detailBody}, st.detailMode)
	case keyRequestAuthTab:
		target.index = choiceIndex(authTypes, st.requestAuth.typeName)
	case keyRequestAuthLoc:
		if st.requestAuth.apiKeyLocation() == httpclient.AuthInQuery {
			target.index = 1
		}
	case keyResponseTab:
		target.index = choiceIndex([]string{responsePretty, responseRaw, responseHeaders}, st.responseMode)
	case keyTreeMenu:
		target.index = max(0, min(st.treeMenuActionCount()-1, target.index))
	case keyEnvAuthTab:
		target.index = choiceIndex(environmentAuthTypes(), st.environmentAuth.typeName)
	case keyEnvAuthLocation:
		if st.environmentAuth.apiKeyLocation() == httpclient.AuthInQuery {
			target.index = 1
		}
	case keyEnvActions:
		target.index = 1
		target.index = max(0, min(1, target.index))
	}
	st.keyboardTarget = target
	switch target.kind {
	case keyURL:
		gtx.Execute(key.FocusCmd{Tag: &st.urlEd})
		return
	case keyEnvName:
		gtx.Execute(key.FocusCmd{Tag: &st.envEditorNameEd})
		return
	case keyRequestAuthUser:
		gtx.Execute(key.FocusCmd{Tag: &st.requestAuth.usernameEd})
		return
	case keyRequestAuthPass:
		gtx.Execute(key.FocusCmd{Tag: &st.requestAuth.passwordEd})
		return
	case keyRequestAuthToken:
		gtx.Execute(key.FocusCmd{Tag: &st.requestAuth.tokenEd})
		return
	case keyRequestAuthKey:
		gtx.Execute(key.FocusCmd{Tag: &st.requestAuth.apiKeyNameEd})
		return
	case keyRequestAuthValue:
		gtx.Execute(key.FocusCmd{Tag: &st.requestAuth.apiKeyValueEd})
		return
	case keyEnvAuthUsername:
		gtx.Execute(key.FocusCmd{Tag: &st.environmentAuth.usernameEd})
		return
	case keyEnvAuthPassword:
		gtx.Execute(key.FocusCmd{Tag: &st.environmentAuth.passwordEd})
		return
	case keyEnvAuthToken:
		gtx.Execute(key.FocusCmd{Tag: &st.environmentAuth.tokenEd})
		return
	case keyEnvAuthKeyName:
		gtx.Execute(key.FocusCmd{Tag: &st.environmentAuth.apiKeyNameEd})
		return
	case keyEnvAuthValue:
		gtx.Execute(key.FocusCmd{Tag: &st.environmentAuth.apiKeyValueEd})
		return
	case keyEnvVariables:
		gtx.Execute(key.FocusCmd{Tag: &st.envEditorVarsEd})
		return
	}
	if target.kind == keyTree && !st.hasTreeSelected {
		st.selectFirstKeyboardTreeRow()
		st.collectionList.ScrollTo(0)
	}
	if target.kind == keyRequestTab && target.index >= 0 && target.index < len(st.openTabs) {
		st.strip.Show(target.index)
	}
	gtx.Execute(key.FocusCmd{Tag: &st.treeKeyTag})
}

func (st *View) keyboardTargetFocused(gtx layout.Context, kind string, index int) bool {
	return st != nil && gtx.Focused(&st.treeKeyTag) && st.keyboardTarget == (httpKeyboardTarget{kind: kind, index: index})
}

func environmentAuthTypes() []string {
	return []string{httpclient.AuthNone, httpclient.AuthBasic, httpclient.AuthBearer, httpclient.AuthAPIKey}
}

func (st *View) treeMenuActionCount() int {
	count := 2 // Rename and Delete.
	if st != nil && st.treeMenuRow.kind == "request" && st.file != nil {
		count += len(st.file.Environments)
	}
	return count
}

func (st *View) currentKeyboardTarget(gtx layout.Context) httpKeyboardTarget {
	if st == nil {
		return httpKeyboardTarget{}
	}
	editors := []struct {
		kind string
		tag  *widget.Editor
	}{
		{keyURL, &st.urlEd},
		{keyRequestAuthUser, &st.requestAuth.usernameEd},
		{keyRequestAuthPass, &st.requestAuth.passwordEd},
		{keyRequestAuthToken, &st.requestAuth.tokenEd},
		{keyRequestAuthKey, &st.requestAuth.apiKeyNameEd},
		{keyRequestAuthValue, &st.requestAuth.apiKeyValueEd},
		{keyEnvName, &st.envEditorNameEd},
		{keyEnvAuthUsername, &st.environmentAuth.usernameEd},
		{keyEnvAuthPassword, &st.environmentAuth.passwordEd},
		{keyEnvAuthToken, &st.environmentAuth.tokenEd},
		{keyEnvAuthKeyName, &st.environmentAuth.apiKeyNameEd},
		{keyEnvAuthValue, &st.environmentAuth.apiKeyValueEd},
		{keyEnvVariables, &st.envEditorVarsEd},
	}
	for _, editor := range editors {
		if gtx.Focused(editor.tag) {
			return httpKeyboardTarget{kind: editor.kind}
		}
	}
	return st.keyboardTarget
}

func (st *View) stepKeyboardFocus(gtx layout.Context, backwards bool) {
	targets := st.keyboardTargets()
	if len(targets) == 0 {
		return
	}
	current := st.currentKeyboardTarget(gtx)
	index := indexKeyboardTarget(targets, current)
	if backwards {
		if index < 0 {
			index = 0
		}
		index = (index - 1 + len(targets)) % len(targets)
	} else {
		index = (index + 1) % len(targets)
	}
	st.focusKeyboardTarget(gtx, targets[index])
}

func (st *View) stepHorizontalGroup(gtx layout.Context, step int) bool {
	if st == nil || step == 0 {
		return false
	}
	target := st.keyboardTarget
	switch target.kind {
	case keyEnvironmentGroup:
		target.index = kit.WrapIndex(target.index, 4, step)
	case keyRequestTab:
		if len(st.openTabs) == 0 {
			return false
		}
		target.index = kit.WrapIndex(target.index, len(st.openTabs), step)
		st.activateRequestTab(target.index)
		st.strip.Show(target.index)
	case keyMethod:
		index := choiceIndex(methods, st.method)
		st.method = methods[kit.WrapIndex(index, len(methods), step)]
	case keyCommandGroup:
		target.index = kit.WrapIndex(target.index, 2, step)
	case keyDetailTab:
		modes := []string{detailParams, detailHeaders, detailAuth, detailBody}
		target.index = kit.WrapIndex(target.index, len(modes), step)
		st.detailMode = modes[target.index]
	case keyRequestAuthTab:
		target.index = kit.WrapIndex(target.index, len(authTypes), step)
		st.requestAuth.typeName = authTypes[target.index]
	case keyRequestAuthLoc:
		target.index = kit.WrapIndex(target.index, 2, step)
		if target.index == 1 {
			st.requestAuth.location = httpclient.AuthInQuery
		} else {
			st.requestAuth.location = httpclient.AuthInHeader
		}
	case keyResponseTab:
		modes := []string{responsePretty, responseRaw, responseHeaders}
		target.index = kit.WrapIndex(target.index, len(modes), step)
		st.responseMode = modes[target.index]
		st.updateResponseEditor()
	case keyEnvAuthTab:
		types := environmentAuthTypes()
		target.index = kit.WrapIndex(target.index, len(types), step)
		st.environmentAuth.typeName = types[target.index]
	case keyEnvAuthLocation:
		target.index = kit.WrapIndex(target.index, 2, step)
		if target.index == 1 {
			st.environmentAuth.location = httpclient.AuthInQuery
		} else {
			st.environmentAuth.location = httpclient.AuthInHeader
		}
	case keyEnvActions:
		target.index = kit.WrapIndex(target.index, 2, step)
	default:
		return false
	}
	st.keyboardTarget = target
	gtx.Execute(key.FocusCmd{Tag: &st.treeKeyTag})
	return true
}

func (st *View) stepTreeMenu(step int) bool {
	if st == nil || st.keyboardTarget.kind != keyTreeMenu {
		return false
	}
	st.keyboardTarget.index = kit.WrapIndex(st.keyboardTarget.index, st.treeMenuActionCount(), step)
	return true
}

func (st *View) activateKeyboardTarget(gtx layout.Context) {
	if st == nil {
		return
	}
	target := st.keyboardTarget
	switch target.kind {
	case keyEnvironmentGroup:
		switch target.index {
		case 0:
			if st.file != nil && len(st.file.Environments) > 0 {
				st.environment = (st.environment + 1) % len(st.file.Environments)
			}
		case 1:
			if st.addEnvironment() {
				_ = st.saveCollections()
				st.openEnvironmentEditor(st.environment, true)
			}
		case 2:
			if st.addCollection() {
				st.beginTreeRename(st.treeSelected)
				_ = st.saveCollections()
			}
		case 3:
			if st.addRequestToSelection() {
				st.beginTreeRename(st.treeSelected)
				_ = st.saveCollections()
			}
		}
	case keyTree:
		if index, changed := st.navigateCollectionTree(key.NameLeftArrow); changed {
			st.collectionList.ScrollTo(index)
		}
	case keyRequestTab:
		st.activateRequestTab(target.index)
	case keyMethod:
		index := choiceIndex(methods, st.method)
		st.method = methods[(index+1)%len(methods)]
	case keyCommandGroup:
		if target.index == 0 {
			st.startRequest()
		} else {
			_ = st.saveCollections()
		}
	case keyDetailTab:
		modes := []string{detailParams, detailHeaders, detailAuth, detailBody}
		if target.index >= 0 && target.index < len(modes) {
			st.detailMode = modes[target.index]
		}
	case keyResponseTab:
		modes := []string{responsePretty, responseRaw, responseHeaders}
		if target.index >= 0 && target.index < len(modes) {
			st.responseMode = modes[target.index]
			st.updateResponseEditor()
		}
	case keyTreeMenu:
		row := st.treeMenuRow
		st.treeMenuOpen = false
		environmentCount := 0
		if row.kind == "request" && st.file != nil {
			environmentCount = len(st.file.Environments)
		}
		switch {
		case target.index == 0:
			st.beginTreeRename(row)
		case target.index <= environmentCount:
			environment := target.index - 1
			if row.kind == "request" && st.requestAt(row.ref) != nil {
				st.environment = environment
				st.selectRequest(row.ref)
				st.startRequest()
			}
		case st.deleteTreeRow(row):
			_ = st.saveCollections()
		}
	case keyEnvActions:
		if target.index == 0 {
			st.closeEnvironmentEditor()
		} else {
			st.saveEnvironmentEditor()
		}
	}
}

// HandleKeys handles the shortcuts and the keyboard focus. Call it only while
// the keyboard belongs to the HTTP client.
func (st *View) HandleKeys(gtx layout.Context) {
	event.Op(gtx.Ops, &st.treeKeyTag)
	anyMods := ^key.Modifiers(0)
	for {
		filters := []event.Filter{}
		if !st.envEditorOpen {
			filters = append(filters,
				key.Filter{Name: key.NameEnter, Required: key.ModCtrl, Optional: anyMods},
				key.Filter{Name: key.NameReturn, Required: key.ModCtrl, Optional: anyMods},
				key.Filter{Name: key.NameEnter, Required: key.ModShortcut, Optional: anyMods},
				key.Filter{Name: key.NameReturn, Required: key.ModShortcut, Optional: anyMods},
				key.Filter{Name: "s", Required: key.ModCtrl, Optional: anyMods},
				key.Filter{Name: "S", Required: key.ModCtrl, Optional: anyMods},
				key.Filter{Name: "s", Required: key.ModShortcut, Optional: anyMods},
				key.Filter{Name: "S", Required: key.ModShortcut, Optional: anyMods},
			)
		}
		if !st.treeRenameActive {
			filters = append(filters,
				key.Filter{Name: key.NameTab, Optional: key.ModShift},
				key.FocusFilter{Target: &st.treeKeyTag},
				key.Filter{Focus: &st.treeKeyTag, Name: key.NameUpArrow},
				key.Filter{Focus: &st.treeKeyTag, Name: key.NameDownArrow},
				key.Filter{Focus: &st.treeKeyTag, Name: key.NameLeftArrow},
				key.Filter{Focus: &st.treeKeyTag, Name: key.NameRightArrow},
				key.Filter{Focus: &st.treeKeyTag, Name: key.NameEnter},
				key.Filter{Focus: &st.treeKeyTag, Name: key.NameReturn},
				key.Filter{Focus: &st.treeKeyTag, Name: key.NameSpace},
				key.Filter{Focus: &st.treeKeyTag, Name: key.NameEscape},
			)
		}
		eventValue, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		keyEvent, ok := eventValue.(key.Event)
		if !ok || keyEvent.State != key.Press {
			continue
		}
		switch keyEvent.Name {
		case key.NameTab:
			if !st.treeMenuOpen {
				st.closeChoiceMenus()
			}
			st.stepKeyboardFocus(gtx, keyEvent.Modifiers == key.ModShift)
		case key.NameUpArrow, key.NameDownArrow:
			if st.treeMenuOpen {
				step := 1
				if keyEvent.Name == key.NameUpArrow {
					step = -1
				}
				st.stepTreeMenu(step)
			} else if st.keyboardTarget.kind == keyTree {
				st.closeChoiceMenus()
				if index, changed := st.navigateCollectionTree(keyEvent.Name); changed {
					st.collectionList.ScrollTo(index)
				}
			}
		case key.NameLeftArrow, key.NameRightArrow:
			if st.keyboardTarget.kind == keyTree {
				if index, changed := st.navigateCollectionTree(keyEvent.Name); changed {
					st.collectionList.ScrollTo(index)
				}
			} else {
				step := 1
				if keyEvent.Name == key.NameLeftArrow {
					step = -1
				}
				st.stepHorizontalGroup(gtx, step)
			}
		case key.NameSpace:
			st.activateKeyboardTarget(gtx)
		case key.NameEscape:
			switch {
			case st.treeMenuOpen:
				st.treeMenuOpen = false
				st.keyboardTarget = httpKeyboardTarget{kind: keyTree}
			case st.envEditorOpen:
				st.closeEnvironmentEditor()
			default:
				st.closeChoiceMenus()
			}
		case key.NameEnter, key.NameReturn:
			if keyEvent.Modifiers == 0 && gtx.Focused(&st.treeKeyTag) {
				st.activateKeyboardTarget(gtx)
			} else {
				st.startRequest()
			}
		case "s", "S":
			_ = st.saveCollections()
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}
