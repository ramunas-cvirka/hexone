// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"image/color"

	"gioui.org/layout"
	"gioui.org/widget/material"

	"hexone/httpclient"
	"hexone/secretstore"
	"hexone/ui/httpview"
	"hexone/ui/kit"
)

type httpCredentialState struct {
	store       secretstore.Store
	initialized bool
}

// InitializeHTTPCredentialStore enables protected HTTP collection persistence.
// Secret values are stored in the operating system credential vault; YAML files
// contain opaque references only.
func (ui *UI) InitializeHTTPCredentialStore() {
	if ui == nil {
		return
	}
	ui.httpCredentials.store = secretstore.NewKeyring(sshCredentialService)
	ui.httpCredentials.initialized = true
}

// httpTool opens the HTTP client's collections when it is first needed.
func (ui *UI) httpTool() *httpview.View {
	if ui.httpView == nil {
		var vault *httpclient.Vault
		if ui.httpCredentials.initialized {
			vault = httpclient.NewVault(ui.httpCredentials.store)
		}
		ui.httpView = httpview.New(ui.httpCollectionsPath, vault, func() {
			if ui.invalidate != nil {
				ui.invalidate()
			}
		})
	}
	return ui.httpView
}

// handleHTTPClientKeys passes the keys on unless something else on the screen
// has the keyboard.
func (ui *UI) handleHTTPClientKeys(gtx layout.Context) {
	if ui.Tabs.Value != "tab3" || ui.helpModal != nil || ui.settingsModal != nil || ui.sshModal != nil {
		return
	}
	if ui.terminalVisuallyFocused(gtx) {
		return
	}
	ui.httpTool().HandleKeys(gtx)
}

// layoutToolStrip draws the tabs of a tool like those of the file panes.
func (ui *UI) layoutToolStrip(th *material.Theme, gtx layout.Context, strip *kit.Strip, tabs []kit.StripTab, active, focus color.NRGBA) (kit.StripPress, layout.Dimensions) {
	items := make([]appTabItem, len(tabs))
	for i, tab := range tabs {
		items[i] = appTabItem{title: tab.Title, active: tab.Active, keyboardFocused: tab.Focused}
	}
	return ui.layoutAppTabStrip(th, gtx, items, strip, appTabStripStyle{inks: ui.tabStripInks(), open: true, activeBackground: active, keyboardFocus: focus})
}
