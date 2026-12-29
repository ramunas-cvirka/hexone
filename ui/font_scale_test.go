// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"hexone/ui/kit"
	"image"
	"testing"

	"gioui.org/font"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	resources "hexone"
	"hexone/fm"
)

func TestScaleModalFontSizeTracksInterfaceFont(t *testing.T) {
	cfg := fm.DefaultConfig()
	ui := NewUI(cfg)
	base := ui.scaleModalFontSize(10)
	want := unit.Sp(float32(scaleInterfaceConfigFontSize(cfg, 10)) * modalFontScale)
	if base != want {
		t.Fatalf("base modal size = %v, want %v", base, want)
	}

	cfg.Interface.FontSizeSp = 20
	larger := ui.scaleModalFontSize(10)
	if larger <= base {
		t.Fatalf("larger modal size = %v, want > %v", larger, base)
	}
}

func TestSyncThemeRuntimeAppliesPaneFont(t *testing.T) {
	ui := &UI{
		typeface: font.Typeface(resources.BundledFontFamilyJetBrainsMonoNerdFontMono),
		textSize: unit.Sp(18),
	}
	th := material.NewTheme()

	ui.syncThemeRuntime(th)

	if th.Face != ui.mainTypeface() {
		t.Fatalf("theme face = %q, want %q", th.Face, ui.mainTypeface())
	}
	if th.TextSize != ui.mainTextSize() {
		t.Fatalf("theme text size = %v, want %v", th.TextSize, ui.mainTextSize())
	}
}

func TestDialogButtonsFollowTheInterfaceFont(t *testing.T) {
	cfg := fm.DefaultConfig()
	ui := NewUI(cfg)
	th := material.NewTheme()
	size := func() image.Point {
		ui.syncThemeRuntime(th)
		gtx := testLabelLayoutContext(image.Pt(320, 80))
		gtx.Constraints.Min = image.Point{}
		var click widget.Clickable
		button := kit.Action{Key: "delete", Label: "Deleting...", Click: &click}
		return ui.dialogStyle(th).Actions(&kit.Anim{}, button)(gtx).Size
	}

	base := size()
	ui.textSize = unit.Sp(20)
	if got := size(); got != base {
		t.Fatalf("the pane font changed a dialog button from %v to %v", base, got)
	}
	cfg.Interface.FontSizeSp = 20
	if got := size(); got.X <= base.X || got.Y <= base.Y {
		t.Fatalf("a dialog button with a large interface font is %v, want more than %v", got, base)
	}
}
