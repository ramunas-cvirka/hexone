// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	resources "hexone"
	"hexone/appdata"
	"hexone/fm"
	"hexone/ui/analyzer"
	"hexone/ui/httpview"
	"hexone/ui/kit"
	"image"
	"image/color"
	"os"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

const (
	repeatStartDelay = 180 * time.Millisecond
	repeatSlow       = 80 * time.Millisecond
	repeatFast       = 25 * time.Millisecond
	repeatAccelAfter = 120 * time.Millisecond
	defaultUIFontSp  = kit.DefaultTextSize
	modalFontScale   = 15.0 / 14.0
	toolbarAnimDur   = kit.SlideDuration
)

type KeyRepeat struct {
	active     bool
	pane       int
	name       string
	next       time.Time
	started    time.Time
	period     time.Duration
	slow       time.Duration
	fast       time.Duration
	accelAfter time.Duration
}

type fileOpenRequest struct {
	pane int
	row  int
}

type FieldSpan struct {
	Name      string
	StartByte int
	EndByte   int
	Value     string
	Meaning   string
	Color     color.NRGBA
}

// Gio event tags must not be zero-sized. Distinct zero-sized fields can share
// the same address, which breaks event routing across handlers that are meant
// to be independent.
type uiEventTag struct {
	_ byte
}

func registerPointerTransparentEventTarget(gtx layout.Context, tag event.Tag) {
	if tag == nil {
		return
	}
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	pass.Pop()
}

type UI struct {
	Tabs widget.Enum // selected tab key: "tab0" / "tab1" / "tab2" / "tab3"

	LeftEd  widget.Editor
	RightEd widget.Editor

	LeftInfo string

	// naive "on change" detection
	leftPrev       string
	rightPrev      string
	wantFocusTable bool
	rep            KeyRepeat
	held           map[string]bool // key glyph -> isDown

	analyzer *analyzer.View
	httpView *httpview.View

	toolbarPrevTab               string
	toolbarAnimAt                time.Time
	toolbar                      kit.Anim
	functionBarClicks            [10]widget.Clickable
	functionBarHidden            bool
	functionBarViewerShown       bool
	functionBarTerminalShown     bool
	customCommandMenuOpen        bool
	customCommandMenuButtonRect  image.Rectangle
	customCommandMenuRect        image.Rectangle
	customCommandMenuOpenedAt    time.Time
	customCommandMenuHoverID     string
	customCommandMenuHoverAnim   kit.Anim
	customCommandMenuSelected    int
	customCommandMenuClicks      []widget.Clickable
	customCommandMenuGlobalTag   uiEventTag
	customCommandMenuBodyTag     uiEventTag
	functionBarToolsOpen         bool
	functionBarToolsButtonRect   image.Rectangle
	functionBarToolsRect         image.Rectangle
	functionBarToolsOpenedAt     time.Time
	functionBarToolsHoverID      string
	functionBarToolsHoverAnim    kit.Anim
	functionBarToolsSelected     int
	functionBarToolClicks        []widget.Clickable
	functionBarPopupGlobalTag    uiEventTag
	functionBarPopupBodyTag      uiEventTag
	functionBarSliderPrevIndex   int
	functionBarSliderIndex       int
	functionBarSliderPrevShown   bool
	functionBarSliderShown       bool
	functionBarSliderAnimAt      time.Time
	functionBarHeldMods          key.Modifiers
	requestedWindowClose         bool
	filePanes                    []*filePaneState
	dirWaker                     *diskWaker[filePaneDirProbe]
	viewerWaker                  *diskWaker[viewerFileProbe]
	dirProbes                    []filePaneDirProbe // reused by every frame
	fmCfg                        *fm.Config
	configPath                   string
	httpCollectionsPath          string
	httpCredentials              httpCredentialState
	fonts                        *bundledFonts
	typeface                     font.Typeface
	textSize                     unit.Sp
	invalidate                   func()
	windowFocused                bool
	fileKeys                     fileKeyMap
	activeFilePane               int
	filePaneTabs                 []filePaneTabSet
	tabShortcut                  tabShortcutState
	sortDirPrunedAt              time.Time
	terminal                     *terminalSession
	terminalTabs                 terminalTabSet
	terminalDirProbe             *terminalDirProbeState
	terminalSnippetMenuOpen      bool
	terminalSnippetMenuOpenedAt  time.Time
	terminalSnippetMenuClicks    []widget.Clickable
	terminalSnippetRemoveClicks  []widget.Clickable
	terminalSnippetMenuSelected  int
	terminalSnippetMenuHoverID   string
	terminalSnippetMenuHoverAnim kit.Anim
	terminalSnippetList          layout.List
	terminalSnippetMenuTag       uiEventTag
	terminalSnippetMenuBodyTag   uiEventTag
	terminalSnippetEditor        *terminalSnippetEditorState
	runtimeTerminalShell         string
	terminalFocusPointerTag      uiEventTag
	pendingFileOpen              *fileOpenRequest
	fileCopy                     *fileCopyState
	archiveExtract               *archiveExtractState
	fileDelete                   *fileDeleteState
	fileMove                     *fileMoveState
	fileCreate                   *fileCreateState
	filePerm                     *filePermState
	multiRename                  *multiRenameState
	fileViewer                   *fileViewerState
	viewerOpen                   viewerOpenState
	customCommandEditor          *customCommandEditorState
	helpModal                    *helpModalState
	settingsModal                *settingsModalState
	sshModal                     *sshModalState
	sshCredentials               sshCredentialState
	editorMenuOpenID             string
	editorMenuTarget             *widget.Editor
	editorMenuPos                image.Point
	editorMenuPressPos           image.Point
	editorMenuRect               image.Rectangle
	editorMenuOpenedAt           time.Time
	editorMenuHoverAction        string
	editorMenuHoverAnim          kit.Anim
	editorMenuTags               map[string]*editorMenuEventTag
	editorMenuCanPaste           bool
	editorMenuUseExplicitCaret   bool
	editorMenuClipboardTarget    *widget.Editor
	editorMenuClipboardUseCaret  bool
	editorMenuClipboardPendingAt time.Time
	editorMenuClipboardTag       uiEventTag
	editorMenuGlobalPointerTag   uiEventTag
}

func NewUI(cfg *fm.Config) *UI {
	if cfg == nil {
		cfg = fm.DefaultConfig()
	}
	ui := &UI{
		fmCfg:                      cfg,
		configPath:                 resolveUIConfigPath(),
		httpCollectionsPath:        appdata.HTTPCollectionsPath(),
		typeface:                   font.Typeface(cfg.General.Typeface),
		textSize:                   fontSizeFromConfig(cfg),
		runtimeTerminalShell:       fm.NormalizeViewerShell(cfg.Viewer.Shell),
		customCommandMenuSelected:  -1,
		functionBarToolsSelected:   -1,
		functionBarSliderPrevIndex: -1,
		functionBarSliderIndex:     -1,
		windowFocused:              true,
	}
	ui.Tabs.Value = "tab0"

	ui.LeftEd.SingleLine = false
	ui.LeftEd.Submit = false

	ui.RightEd.SingleLine = false
	ui.RightEd.Submit = false

	ui.LeftInfo = "0 bytes"
	ui.held = make(map[string]bool, 16)

	ui.analyzer = analyzer.New(resources.ProtocolsYAML())
	ui.fileKeys = newFileKeyMap(ui.fmCfg)

	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}

	ui.filePanes = []*filePaneState{
		newFilePaneState(cwd, ui.fmCfg),
		newFilePaneState(cwd, ui.fmCfg),
	}
	ui.activeFilePane = 0
	ui.filePaneTabs = make([]filePaneTabSet, len(ui.filePanes))
	for i, pane := range ui.filePanes {
		ui.installFilePaneHandlers(i, pane)
		ui.filePaneTabs[i].tabs = []*filePaneState{pane}
		ui.requestPaneLoadWithSelection(i, cwd, "", "", 0)
	}
	return ui
}

func (ui *UI) resetKeys() {
	ui.rep.active = false
	ui.rep.pane = -1
	for k := range ui.held {
		ui.held[k] = false
	}
	ui.functionBarHeldMods = 0
}

func (ui *UI) mainTypeface() font.Typeface {
	if ui == nil || ui.typeface == "" {
		return font.Typeface(resources.BundledFontFamilyFiraCodeNerdFontMono)
	}
	return ui.typeface
}

func (ui *UI) interfaceTypeface() font.Typeface {
	if ui == nil || ui.fmCfg == nil || ui.fmCfg.Interface.Typeface == "" {
		return font.Typeface(resources.BundledFontFamilyFiraCodeNerdFontMono)
	}
	return font.Typeface(ui.fmCfg.Interface.Typeface)
}

func (ui *UI) currentDirTypeface() font.Typeface {
	if ui == nil || ui.fmCfg == nil || ui.fmCfg.CurrentDir.Typeface == "" {
		return font.Typeface(resources.BundledFontFamilyIosevkaNerdFontMono)
	}
	return font.Typeface(ui.fmCfg.CurrentDir.Typeface)
}

func (ui *UI) currentDirTextSize() unit.Sp {
	if ui == nil || ui.fmCfg == nil || ui.fmCfg.CurrentDir.FontSizeSp < 6 {
		return 11
	}
	return normalizeUIFontSize(unit.Sp(ui.fmCfg.CurrentDir.FontSizeSp))
}

func (ui *UI) interfaceBaseTextSize() unit.Sp {
	if ui == nil || ui.fmCfg == nil {
		return defaultUIFontSp
	}
	return normalizeUIFontSize(unit.Sp(ui.fmCfg.Interface.FontSizeSp))
}

func (ui *UI) scaleInterfaceFontSize(size unit.Sp) unit.Sp {
	return scaleFontSize(ui.interfaceBaseTextSize(), size)
}

func (ui *UI) scaleModalFontSize(size unit.Sp) unit.Sp {
	out := unit.Sp(float32(ui.scaleInterfaceFontSize(size)) * modalFontScale)
	if out < 1 {
		return 1
	}
	return out
}

func (ui *UI) scaleDialogFontSize(size unit.Sp) unit.Sp {
	return ui.scaleInterfaceFontSize(size)
}

func (ui *UI) scaleInterfaceDp(size unit.Dp) unit.Dp {
	scale := float32(ui.interfaceBaseTextSize()) / float32(defaultUIFontSp)
	if scale <= 0 {
		scale = 1
	}
	return unit.Dp(float32(size) * scale)
}

func (ui *UI) viewerTypeface() font.Typeface {
	if ui == nil || ui.fmCfg == nil || ui.fmCfg.Viewer.Typeface == "" {
		return ui.mainTypeface()
	}
	return font.Typeface(ui.fmCfg.Viewer.Typeface)
}

func (ui *UI) viewerMonospaceTypeface() font.Typeface {
	if resources.IsBundledMonospaceFontFamily(string(ui.viewerTypeface())) {
		return ui.viewerTypeface()
	}
	return font.Typeface(resources.BundledFontFamilyFiraCodeNerdFontMono)
}

func (ui *UI) mainTextSize() unit.Sp {
	if ui == nil {
		return defaultUIFontSp
	}
	return normalizeUIFontSize(ui.textSize)
}

func normalizeUIFontSize(size unit.Sp) unit.Sp {
	if size <= 0 {
		return defaultUIFontSp
	}
	return size
}

func fontSizeFromConfig(cfg *fm.Config) unit.Sp {
	if cfg == nil {
		return defaultUIFontSp
	}
	return normalizeUIFontSize(unit.Sp(cfg.General.FontSizeSp))
}

func scaleFontSize(base, size unit.Sp) unit.Sp {
	base = normalizeUIFontSize(base)
	size = normalizeUIFontSize(size)
	scaled := unit.Sp(float32(size) * float32(base) / float32(defaultUIFontSp))
	if scaled < 1 {
		return 1
	}
	return scaled
}

func scaleThemeFontSize(th *material.Theme, size unit.Sp) unit.Sp {
	return kit.ThemeSp(th, size)
}

// toolHost is what the tools with a package of their own get from here.
func (ui *UI) toolHost() kit.Host {
	return kit.Host{
		Face: ui.mainTypeface(), Popup: ui.filePanePopupTheme(), Editor: ui.layoutEditorWithContextMenu,
		Strip: ui.layoutToolStrip, StripHeight: ui.tabStripHeight,
	}
}

func scaleConfigFontSize(cfg *fm.Config, size unit.Sp) unit.Sp {
	return scaleFontSize(fontSizeFromConfig(cfg), size)
}

func interfaceFontSizeFromConfig(cfg *fm.Config) unit.Sp {
	if cfg == nil {
		return defaultUIFontSp
	}
	return normalizeUIFontSize(unit.Sp(cfg.Interface.FontSizeSp))
}

func scaleInterfaceConfigFontSize(cfg *fm.Config, size unit.Sp) unit.Sp {
	return scaleFontSize(interfaceFontSizeFromConfig(cfg), size)
}

func scaleModalConfigFontSize(cfg *fm.Config, size unit.Sp) unit.Sp {
	out := unit.Sp(float32(scaleInterfaceConfigFontSize(cfg, size)) * modalFontScale)
	if out < 1 {
		return 1
	}
	return out
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func float32Abs(v float32) float32 {
	return max(v, -v)
}

func smoothstep01(t float32) float32 {
	t = clamp01(t)
	return t * t * (3 - 2*t)
}

func (ui *UI) setActiveTab(key string, now time.Time) {
	if ui == nil || key == "" || ui.Tabs.Value == key {
		return
	}
	ui.closeFunctionBarPopups()
	ui.toolbarPrevTab = ui.Tabs.Value
	ui.toolbarAnimAt = now
	ui.Tabs.Value = key
}

func layoutClippedToDimensions(gtx layout.Context, w layout.Widget) layout.Dimensions {
	if w == nil {
		return layout.Dimensions{}
	}
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		call.Add(gtx.Ops)
		return dims
	}
	stack := clip.Rect(image.Rectangle{Max: dims.Size}).Push(gtx.Ops)
	call.Add(gtx.Ops)
	stack.Pop()
	return dims
}

func (ui *UI) syncThemeRuntime(th *material.Theme) {
	ui.syncTheme()
	if th == nil {
		return
	}
	if ui.fonts != nil {
		ui.fonts.sync(th, ui)
		if ui.settingsModal != nil || ui.customCommandEditor != nil || ui.terminalSnippetEditor != nil {
			ui.fonts.ensure(th, regular(ui.viewerTypeface()))
		}
	}
	th.Face = ui.mainTypeface()
	th.TextSize = ui.mainTextSize()
}

func (ui *UI) Layout(th *material.Theme, gtx layout.Context) layout.Dimensions {
	ui.syncThemeRuntime(th)
	ui.pumpTerminalDirProbe(gtx)
	ui.pumpFilePaneVolumeLookups(gtx)
	ui.handleFunctionBarModifierKeys(gtx)
	ui.handleHTTPClientKeys(gtx)
	ui.handleGlobalFunctionKeys(gtx)
	ui.handleTerminalSnippetShortcut(gtx)
	ui.handleTerminalSnippetMenuKeys(gtx)
	ui.handleCustomCommandMenuKeys(gtx)
	ui.handleFunctionBarPopupKeys(gtx)
	ui.handleGlobalEscapeToFileManager(gtx)
	ui.handleEditorContextMenuGlobalPresses(gtx)
	ui.handleEditorContextMenuClipboardEvents(gtx)
	ui.handleTerminalClipboardEvents(gtx)
	ui.handleTerminalOutsidePointerFocus(gtx)
	ui.handleTerminalSnippetEditorPreLayoutInput(gtx)
	ui.handleCustomCommandEditorPreLayoutInput(gtx)
	ui.handleMultiRenamePreLayoutInput(gtx)

	r := image.Rectangle{Max: gtx.Constraints.Max}
	paint.FillShape(gtx.Ops, kit.Colors().Window, clip.Rect(r).Op())

	ui.handleEditorChanges()

	dims := layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if ui == nil || !ui.functionBarVisible() {
						return layout.Dimensions{}
					}
					return ui.layoutFunctionBar(th, gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if ui.terminalMaximized() {
						return ui.layoutTerminalPane(th, gtx)
					}
					switch ui.Tabs.Value {
					case "tab0":
						ui.wantFocusTable = true
						return ui.layoutTab1(th, gtx)
					case "tab1":
						ui.closeFileViewer()
						ui.resetKeys()
						return ui.layoutTab0(th, gtx)
					case "tab2":
						ui.closeFileViewer()
						ui.resetKeys()
						return ui.analyzer.Layout(th, gtx, ui.toolHost())
					case "tab3":
						ui.closeFileViewer()
						ui.resetKeys()
						return ui.httpTool().Layout(th, gtx, ui.toolHost())
					default:
						ui.wantFocusTable = true
						return ui.layoutTab1(th, gtx)
					}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if ui == nil || ui.terminal == nil || !ui.terminal.active() || ui.terminalMaximized() {
						return layout.Dimensions{}
					}
					return ui.layoutTerminalPane(th, gtx)
				}),
			)
			return dims
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if ui != nil && ui.terminalMaximized() {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			return ui.layoutTerminalResizeHandle(th, gtx)
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutCustomCommandMenuPopup(th, gtx)
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutFunctionBarPopup(th, gtx)
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutTerminalSnippetMenuPopup(th, gtx)
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutTerminalSnippetEditor(th, gtx)
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutCustomCommandEditor(th, gtx)
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutMultiRename(th, gtx)
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutHelpModal(th, gtx)
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutSettingsModal(th, gtx)
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutSSHModal(th, gtx)
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutEditorContextMenuOverlay(th, gtx)
		}),
	)
	ui.registerEditorContextMenuGlobalPointer(gtx)
	ui.registerEditorContextMenuClipboardTarget(gtx)
	ui.registerTerminalClipboardTarget(gtx)
	ui.registerTerminalOutsidePointerFocus(gtx)
	if ui.Tabs.Value == "tab2" && ui.analyzer != nil {
		ui.analyzer.CloseMenuOnPress(gtx)
	}
	ui.consumeUnusedFunctionKeys(gtx)
	return dims
}

func (ui *UI) registerEditorContextMenuGlobalPointer(gtx layout.Context) {
	if ui == nil {
		return
	}
	defer clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops).Pop()
	if ui.editorMenuOpenID == "" {
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, &ui.editorMenuGlobalPointerTag)
		pass.Pop()
		return
	}
	event.Op(gtx.Ops, &ui.editorMenuGlobalPointerTag)
}

func (ui *UI) handleEditorContextMenuGlobalPresses(gtx layout.Context) {
	if ui == nil {
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &ui.editorMenuGlobalPointerTag,
			Kinds:  pointer.Press | pointer.Move,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pos := pe.Position.Round()
		switch pe.Kind {
		case pointer.Move:
			if ui.editorMenuOpenID == "" {
				continue
			}
			hover := ui.editorContextMenuActionAt(gtx, pos)
			if hover != ui.editorMenuHoverAction {
				ui.editorMenuHoverAction = hover
				ui.editorMenuHoverAnim.SetHover(hover, gtx.Now)
				gtx.Execute(op.InvalidateCmd{})
			}
		case pointer.Press:
			ui.editorMenuPressPos = pos
			if ui.editorMenuOpenID == "" {
				continue
			}
			action := ui.editorContextMenuActionAt(gtx, pos)
			if action == "" {
				ui.closeEditorContextMenu()
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			if !pe.Buttons.Contain(pointer.ButtonPrimary) {
				continue
			}
			if ui.editorMenuOpenID == "viewer-file-edit" && ui.fileViewer != nil {
				switch action {
				case "copy":
					ui.copyFileViewerVirtualEditText(gtx, ui.fileViewer)
				case "paste":
					if ui.editorMenuCanPaste {
						ui.pasteFileViewerVirtualEditText(gtx, ui.fileViewer)
					}
				case "word-wrap":
					ui.toggleViewerWordWrap()
				}
				ui.closeEditorContextMenu()
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			ed := ui.editorMenuTarget
			if ed == nil {
				ui.closeEditorContextMenu()
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			switch action {
			case "copy":
				ui.copyEditorText(gtx, ed)
			case "paste":
				if ui.editorMenuCanPaste {
					ui.pasteEditorText(gtx, ed, true)
				}
			}
			ui.closeEditorContextMenu()
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func (ui *UI) handleGlobalEscapeToFileManager(gtx layout.Context) {
	if ui == nil || ui.helpModal != nil || ui.settingsModal != nil || ui.sshModal != nil {
		return
	}
	if ui.terminalFocused(gtx) {
		return
	}
	if ui.Tabs.Value == "tab0" && !ui.customCommandMenuOpen && !ui.functionBarToolsOpen {
		return
	}
	switched := false
	closedProtoDropdown := false
	closedCustom := false
	closedTools := false
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press || ke.Name != key.NameEscape {
			continue
		}
		if ui.customCommandMenuOpen {
			ui.closeCustomCommandMenu()
			closedCustom = true
			continue
		}
		if ui.functionBarToolsOpen {
			ui.closeFunctionBarToolsMenu()
			closedTools = true
			continue
		}
		if ui.Tabs.Value == "tab0" {
			continue
		}
		if ui.Tabs.Value == "tab2" && ui.analyzer != nil && ui.analyzer.MenuOpen() {
			ui.analyzer.CloseMenu()
			closedProtoDropdown = true
			continue
		}
		ui.setActiveTab("tab0", gtx.Now)
		ui.closeFileViewer()
		ui.resetKeys()
		switched = true
	}
	if switched || closedProtoDropdown || closedCustom || closedTools {
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (ui *UI) handleGlobalFunctionKeys(gtx layout.Context) {
	if ui != nil && (ui.customCommandEditor != nil || ui.terminalSnippetEditor != nil || ui.multiRename != nil) {
		return
	}
	if ui != nil {
		ui.handleTabShortcuts(gtx)
		ui.handleTerminalFocusToggleKey(gtx)
	}
	if ui != nil && ui.fileViewer == nil && ui.terminalFocused(gtx) {
		ui.handleTerminalFunctionBarToggleKey(gtx)
		ui.handleTerminalToggleKey(gtx)
		ui.handleGlobalSettingsShortcut(gtx)
		return
	}
	anyMods := ^key.Modifiers(0)
	filters := []event.Filter{
		key.Filter{Name: key.NameF1},
		key.Filter{Name: key.NameF2},
		key.Filter{Name: key.NameF3, Optional: anyMods},
		key.Filter{Name: key.NameF4, Optional: anyMods},
		key.Filter{Name: key.NameF9, Optional: anyMods},
		key.Filter{Name: key.NameF10, Optional: anyMods},
		key.Filter{Name: key.NameF11, Optional: anyMods},
		key.Filter{Name: key.NameF12, Optional: anyMods},
		key.Filter{Name: "1", Required: key.ModAlt, Optional: anyMods},
		key.Filter{Name: "2", Required: key.ModAlt, Optional: anyMods},
		key.Filter{Name: "F", Required: key.ModCtrl, Optional: anyMods},
		key.Filter{Name: "f", Required: key.ModCtrl, Optional: anyMods},
		key.Filter{Name: "F", Required: key.ModShortcut, Optional: anyMods},
		key.Filter{Name: "f", Required: key.ModShortcut, Optional: anyMods},
		key.Filter{Name: "S", Required: key.ModCtrl, Optional: anyMods},
		key.Filter{Name: "s", Required: key.ModCtrl, Optional: anyMods},
		key.Filter{Name: "S", Required: key.ModShortcut, Optional: anyMods},
		key.Filter{Name: "s", Required: key.ModShortcut, Optional: anyMods},
		key.Filter{Name: "M", Required: key.ModCtrl, Optional: anyMods},
		key.Filter{Name: "m", Required: key.ModCtrl, Optional: anyMods},
		key.Filter{Name: "M", Required: key.ModShortcut, Optional: anyMods},
		key.Filter{Name: "m", Required: key.ModShortcut, Optional: anyMods},
	}
	if ui != nil && ui.fileViewer != nil {
		filters = append(filters,
			key.Filter{Name: key.NameF5, Optional: anyMods},
			key.Filter{Name: key.NameF6, Optional: anyMods},
			key.Filter{Name: key.NameF7, Optional: anyMods},
			key.Filter{Name: key.NameF8, Optional: anyMods},
		)
	}
	filters = append(filters, customCommandShortcutKeyFilters(anyMods)...)
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok {
			continue
		}
		switch ke.Name {
		case key.NameF1:
			if ke.State != key.Press || ke.Modifiers != 0 {
				continue
			}
			if ui.helpModal != nil {
				ui.closeHelpModal()
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			if ui.performFunctionBarActionContext(gtx, functionBarActionHelp) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameF2:
			if ke.State != key.Press || ke.Modifiers != 0 {
				continue
			}
			action := functionBarActionCustom
			if ui.fileViewer != nil {
				action = functionBarActionViewerSave
			}
			if ui.performFunctionBarActionContext(gtx, action) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameF3:
			if ke.State == key.Release {
				ui.clearFileViewHotkeyHold()
				continue
			}
			if ke.State != key.Press {
				continue
			}
			// Swallow modified/unknown-flag F3 to prevent system beep, but don't trigger actions.
			if ke.Modifiers != 0 {
				continue
			}
			if ui.performFunctionBarActionContext(gtx, functionBarActionView) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameF4:
			if ke.State != key.Press {
				continue
			}
			if ke.Modifiers != 0 {
				continue
			}
			if ui.performFunctionBarActionContext(gtx, functionBarActionOpen) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameF5:
			if ke.State != key.Press || ke.Modifiers != 0 || ui.fileViewer == nil {
				continue
			}
			if ui.performFunctionBarActionContext(gtx, functionBarActionViewerLineNumbers) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameF6:
			if ke.State != key.Press || ke.Modifiers != 0 || ui.fileViewer == nil {
				continue
			}
		case key.NameF7:
			if ke.State != key.Press || ke.Modifiers != 0 || ui.fileViewer == nil {
				continue
			}
			if ui.performFunctionBarActionContext(gtx, functionBarActionViewerFind) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameF8:
			if ke.State != key.Press || ke.Modifiers != 0 || ui.fileViewer == nil {
				continue
			}
			if ui.performFunctionBarActionContext(gtx, functionBarActionViewerMode) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameF9:
			if ke.State != key.Press || ke.Modifiers != 0 {
				continue
			}
			action := functionBarActionTools
			if ui.fileViewer != nil {
				action = functionBarActionViewerWrap
			}
			if ui.performFunctionBarActionContext(gtx, action) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameF10:
			if ke.State != key.Press || ke.Modifiers != 0 {
				continue
			}
			if ui.performFunctionBarActionContext(gtx, functionBarActionExit) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameF11:
			if ke.State != key.Press || ke.Modifiers != 0 {
				continue
			}
			if ui.toggleFunctionBarVisibility(gtx.Now) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameF12:
			if ke.State != key.Press || ke.Modifiers != 0 {
				continue
			}
			if ui.toggleTerminal() {
				gtx.Execute(op.InvalidateCmd{})
			}
		case "1":
			if ke.State != key.Press {
				continue
			}
			if customCommandShortcutModifier(ke.Modifiers) {
				if ui.activateCustomCommandGlobalShortcut(ke, gtx.Now) {
					gtx.Execute(op.InvalidateCmd{})
				}
				continue
			}
			// Swallow Alt+1 globally to avoid platform dinging even when the
			// drive picker can't be opened in the current context.
			if ke.Modifiers != key.ModAlt {
				continue
			}
			if ui == nil || ui.Tabs.Value != "tab0" || ui.helpModal != nil || ui.settingsModal != nil || ui.sshModal != nil || ui.hasBlockingFileDialog() || ui.pathEditActive() || ui.fileViewer != nil {
				continue
			}
			if ui.openPaneDriveMenu(0) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case "2":
			if ke.State != key.Press {
				continue
			}
			if customCommandShortcutModifier(ke.Modifiers) {
				if ui.activateCustomCommandGlobalShortcut(ke, gtx.Now) {
					gtx.Execute(op.InvalidateCmd{})
				}
				continue
			}
			// Swallow Alt+2 globally to avoid platform dinging even when the
			// drive picker can't be opened in the current context.
			if ke.Modifiers != key.ModAlt {
				continue
			}
			if ui == nil || ui.Tabs.Value != "tab0" || ui.helpModal != nil || ui.settingsModal != nil || ui.sshModal != nil || ui.hasBlockingFileDialog() || ui.pathEditActive() || ui.fileViewer != nil {
				continue
			}
			if ui.openPaneDriveMenu(1) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case "F", "f":
			if ke.State != key.Press {
				continue
			}
			// Swallow ctrl/cmd+f with extra modifiers to prevent system beep,
			// but only trigger action for plain Ctrl+F or Cmd+F.
			if ke.Modifiers != key.ModCtrl && ke.Modifiers != key.ModShortcut {
				continue
			}
			if ui == nil || ui.Tabs.Value != "tab0" {
				continue
			}
			if ui.fileViewer != nil {
				ui.openFileViewerFind(gtx.Now)
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			if ui.settingsModal != nil || ui.sshModal != nil {
				continue
			}
			if ui.hasBlockingFileDialog() {
				continue
			}
			if ui.pathEditActive() {
				continue
			}
			ui.openSSHModal()
			gtx.Execute(op.InvalidateCmd{})
		case "S", "s":
			if ke.State != key.Press {
				continue
			}
			if ke.Modifiers != key.ModCtrl && ke.Modifiers != key.ModShortcut {
				continue
			}
			if ui == nil || ui.helpModal != nil || ui.settingsModal != nil || ui.sshModal != nil || ui.hasBlockingFileDialog() {
				continue
			}
			if ui.fileViewer != nil {
				ui.startFileViewerSave(gtx.Now)
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			if ui.pathEditActive() {
				continue
			}
			ui.activateFunctionBarTool("settings", gtx.Now)
			gtx.Execute(op.InvalidateCmd{})
		case "M", "m":
			if ke.State != key.Press || (ke.Modifiers != key.ModCtrl && ke.Modifiers != key.ModShortcut) {
				continue
			}
			if ui == nil || ui.Tabs.Value != "tab0" || ui.helpModal != nil || ui.settingsModal != nil || ui.sshModal != nil || ui.hasBlockingFileDialog() || ui.pathEditActive() || ui.fileViewer != nil {
				continue
			}
			ui.activateFunctionBarTool("multi-rename", gtx.Now)
			gtx.Execute(op.InvalidateCmd{})
		default:
			if ui.activateCustomCommandGlobalShortcut(ke, gtx.Now) {
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
}

func (ui *UI) handleGlobalSettingsShortcut(gtx layout.Context) bool {
	if ui == nil {
		return false
	}
	anyMods := ^key.Modifiers(0)
	handled := false
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: "S", Required: key.ModCtrl, Optional: anyMods},
			key.Filter{Name: "s", Required: key.ModCtrl, Optional: anyMods},
			key.Filter{Name: "S", Required: key.ModShortcut, Optional: anyMods},
			key.Filter{Name: "s", Required: key.ModShortcut, Optional: anyMods},
		)
		if !ok {
			return handled
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		handled = true
		if ke.Modifiers != key.ModCtrl && ke.Modifiers != key.ModShortcut {
			continue
		}
		if ui.helpModal != nil || ui.settingsModal != nil || ui.sshModal != nil || ui.hasBlockingFileDialog() {
			continue
		}
		if ui.pathEditActive() {
			continue
		}
		ui.activateFunctionBarTool("settings", gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (ui *UI) consumeUnusedFunctionKeys(gtx layout.Context) {
	anyMods := ^key.Modifiers(0)
	for {
		_, ok := gtx.Event(
			key.Filter{Name: key.NameF1, Optional: anyMods},
			key.Filter{Name: key.NameF2, Optional: anyMods},
			key.Filter{Name: key.NameF3, Optional: anyMods},
			key.Filter{Name: key.NameF4, Optional: anyMods},
			key.Filter{Name: key.NameF5, Optional: anyMods},
			key.Filter{Name: key.NameF6, Optional: anyMods},
			key.Filter{Name: key.NameF7, Optional: anyMods},
			key.Filter{Name: key.NameF8, Optional: anyMods},
			key.Filter{Name: key.NameF9, Optional: anyMods},
			key.Filter{Name: key.NameF10, Optional: anyMods},
			key.Filter{Name: key.NameF11, Optional: anyMods},
			key.Filter{Name: key.NameF12, Optional: anyMods},
			key.Filter{Name: "1", Required: key.ModAlt, Optional: anyMods},
			key.Filter{Name: "2", Required: key.ModAlt, Optional: anyMods},
			key.Filter{Name: "F", Required: key.ModCtrl, Optional: anyMods},
			key.Filter{Name: "f", Required: key.ModCtrl, Optional: anyMods},
			key.Filter{Name: "F", Required: key.ModShortcut, Optional: anyMods},
			key.Filter{Name: "f", Required: key.ModShortcut, Optional: anyMods},
			// Also drain any unmatched Ctrl/Cmd shortcuts to prevent macOS beep.
			key.Filter{Required: key.ModAlt, Optional: anyMods},
			key.Filter{Required: key.ModCtrl, Optional: anyMods},
			key.Filter{Required: key.ModShortcut, Optional: anyMods},
		)
		if !ok {
			break
		}
	}

	// Fallback: drain any remaining unhandled key events to avoid system beep
	// on macOS when a key press is not claimed by other handlers.
	for {
		_, ok := gtx.Event(key.Filter{Optional: anyMods})
		if !ok {
			return
		}
	}
}
