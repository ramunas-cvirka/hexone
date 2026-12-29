// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"errors"
	"hexone/fm"
	"hexone/ui/kit"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type fileCreateKind uint8

const (
	fileCreateKindFolder fileCreateKind = iota
	fileCreateKindFile
)

func (kind fileCreateKind) key() string {
	if kind == fileCreateKindFile {
		return "file"
	}
	return "folder"
}

const fileCreateSuccessNoticeDur = 1200 * time.Millisecond

type fileCreateState struct {
	pane int

	baseDir string
	kind    fileCreateKind

	targetRaw  string
	targetPath string
	targetInfo fileCopyPathInfo

	endpoint copyEndpoint
	remote   *paneSSHSession

	nameEdit     widget.Editor
	nameEditWant bool

	kindFolderClick widget.Clickable
	kindFileClick   widget.Clickable

	backdropClick widget.Clickable
	closeClick    widget.Clickable
	confirmClick  widget.Clickable
	cancelClick   widget.Clickable

	running bool
	lastErr string

	doneCh      chan error
	actionsAnim kit.Anim
	kindChoice  kit.Choice
	keyFocus    dialogKeyboardFocusState
	focus       fileCreateDialogFocus
	kindFocus   fileCreateKind
	actionFocus fileCreateDialogAction
}

type fileCreateDialogFocus uint8

const (
	fileCreateDialogFocusKindTabs fileCreateDialogFocus = iota
	fileCreateDialogFocusName
	fileCreateDialogFocusActions
)

type fileCreateDialogAction uint8

const (
	fileCreateDialogActionCancel fileCreateDialogAction = iota
	fileCreateDialogActionConfirm
)

func (ui *UI) startFileCreateDialog(idx int, now time.Time) {
	if idx < 0 || idx >= len(ui.filePanes) {
		return
	}
	pane := ui.filePanes[idx]
	if pane == nil {
		return
	}
	if pane.archiveBrowsing() {
		pane.setNotice("cannot create files inside an archive", now)
		return
	}

	ui.setActiveFilePane(idx)
	pane.stopPathEdit()
	pane.sortMenuOpen = false
	pane.closeFavoriteMenu()
	pane.closeContextMenu()
	ui.closeSortMenusExcept(idx)
	ui.closeFavoriteMenusExcept(idx)
	ui.closeContextMenusExcept(idx)

	var remote *paneSSHSession
	if pane.remoteConnected() {
		remote = pane.remote.clone()
		if remote == nil {
			pane.setNotice("remote session is not connected", now)
			return
		}
	}

	baseDir := strings.TrimSpace(pane.dir)
	if baseDir == "" {
		if remote != nil {
			baseDir = "/"
		} else {
			baseDir = "."
		}
	}

	st := &fileCreateState{
		pane:        idx,
		baseDir:     baseDir,
		kind:        fileCreateKindFolder,
		kindFocus:   fileCreateKindFolder,
		focus:       fileCreateDialogFocusName,
		actionFocus: fileCreateDialogActionConfirm,
		remote:      remote,
		endpoint:    copyEndpoint{pane: idx, remote: remote, dir: strings.TrimSpace(pane.dir)},
	}
	st.nameEdit.SingleLine = true
	st.nameEdit.Submit = true
	st.nameEdit.SetText("")
	st.nameEditWant = true

	ui.fileCreate = st
	ui.rep.active = false
	ui.rep.pane = -1
	ui.clearFileCreateHotkeyHold()
}

func (st *fileCreateState) setKind(next fileCreateKind, now time.Time) {
	if st == nil || st.kind == next {
		if st != nil {
			st.kindFocus = next
		}
		return
	}
	st.kindChoice.From(st.kind.key(), now)
	st.kind = next
	st.kindFocus = next
}

func (ui *UI) clearFileCreateHotkeyHold() {
	if ui == nil || ui.held == nil {
		return
	}
	ui.held[fileActionKey(fileActionCreate)] = false
}

func (st *fileCreateState) focusOrder() []fileCreateDialogFocus {
	if st == nil {
		return nil
	}
	return []fileCreateDialogFocus{
		fileCreateDialogFocusKindTabs,
		fileCreateDialogFocusName,
		fileCreateDialogFocusActions,
	}
}

func (st *fileCreateState) syncEditorFocus(gtx layout.Context) {
	if st == nil || st.running {
		return
	}
	if gtx.Focused(&st.nameEdit) {
		st.focus = fileCreateDialogFocusName
	}
}

func (st *fileCreateState) setFocus(target fileCreateDialogFocus) bool {
	if st == nil {
		return false
	}
	changed := st.focus != target
	st.focus = target
	if target == fileCreateDialogFocusKindTabs {
		st.kindFocus = st.kind
	}
	switch target {
	case fileCreateDialogFocusName:
		st.nameEditWant = true
	default:
		st.nameEditWant = false
		st.keyFocus.focusKeyboard()
	}
	return changed
}

func (st *fileCreateState) stepFocus(step int) bool {
	order := st.focusOrder()
	if len(order) == 0 {
		return false
	}
	current := -1
	for i, target := range order {
		if target == st.focus {
			current = i
			break
		}
	}
	return st.setFocus(order[kit.WrapIndex(current, len(order), step)])
}

func (st *fileCreateState) stepKindFocus(step int, now time.Time) bool {
	if st == nil {
		return false
	}
	order := []fileCreateKind{fileCreateKindFolder, fileCreateKindFile}
	current := 0
	for i, kind := range order {
		if kind == st.kindFocus {
			current = i
			break
		}
	}
	next := order[kit.WrapIndex(current, len(order), step)]
	if next == st.kindFocus {
		return false
	}
	st.kindChoice.SetPulse(next.key(), now)
	st.setKind(next, now)
	return true
}

func (st *fileCreateState) stepAction(step int) bool {
	if st == nil {
		return false
	}
	order := []fileCreateDialogAction{fileCreateDialogActionCancel, fileCreateDialogActionConfirm}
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

func (st *fileCreateState) actionVisualState(target fileCreateDialogAction) dialogActionVisualState {
	if st == nil || st.running {
		return dialogActionVisualState{}
	}
	if st.focus == fileCreateDialogFocusActions {
		active := st.actionFocus == target
		return dialogActionVisualState{Focused: active, Default: active}
	}
	return dialogActionVisualState{Default: target == fileCreateDialogActionConfirm}
}

func (st *fileCreateState) refreshPreview() {
	if st == nil {
		return
	}
	raw := strings.TrimSpace(st.nameEdit.Text())
	st.targetRaw = raw
	st.targetPath = ""
	st.targetInfo = fileCopyPathInfo{}
	if raw == "" {
		return
	}

	target, err := resolveFileOpTargetPath(st.endpoint, st.baseDir, raw)
	if err != nil {
		return
	}
	st.targetPath = target

	info, err := endpointLstat(st.endpoint, target)
	if err != nil {
		return
	}
	st.targetInfo = fileCopyPathInfo{
		Path:    target,
		Exists:  true,
		IsDir:   info.IsDir(),
		ModTime: info.ModTime(),
	}
	if info.Mode().IsRegular() {
		st.targetInfo.Size = info.Size()
	}
}

func (ui *UI) submitFileCreateDialog(now time.Time) {
	st := ui.fileCreate
	if st == nil || st.running {
		return
	}

	raw := strings.TrimSpace(st.nameEdit.Text())
	if raw == "" {
		st.lastErr = "name/path is empty"
		return
	}
	target, err := resolveFileOpTargetPath(st.endpoint, st.baseDir, raw)
	if err != nil {
		st.lastErr = err.Error()
		return
	}
	if info, err := endpointLstat(st.endpoint, target); err == nil && info != nil {
		st.lastErr = "target already exists"
		st.refreshPreview()
		return
	}

	st.lastErr = ""
	st.targetRaw = raw
	st.targetPath = target
	st.running = true
	st.doneCh = make(chan error, 1)

	targetPath := st.targetPath
	kind := st.kind
	remote := st.remote
	doneCh := st.doneCh
	go func() {
		if remote != nil {
			client := remote.sftpClient()
			if client == nil {
				doneCh <- errors.New("sftp session is not connected")
				return
			}
			if kind == fileCreateKindFolder {
				doneCh <- client.Mkdir(targetPath)
				return
			}
			f, err := client.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
			if err != nil {
				doneCh <- err
				return
			}
			doneCh <- f.Close()
			return
		}

		if kind == fileCreateKindFolder {
			doneCh <- os.Mkdir(targetPath, 0o755)
			return
		}
		f, err := os.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			doneCh <- err
			return
		}
		doneCh <- f.Close()
	}()

	_ = now
}

func (ui *UI) pumpFileCreateState(gtx layout.Context) {
	st := ui.fileCreate
	if st == nil || !st.running || st.doneCh == nil {
		return
	}

	select {
	case err := <-st.doneCh:
		st.running = false
		st.doneCh = nil
		if err != nil {
			st.lastErr = err.Error()
			gtx.Execute(op.InvalidateCmd{})
			return
		}
		ui.finishFileCreate(gtx.Now)
	default:
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (ui *UI) finishFileCreate(now time.Time) {
	st := ui.fileCreate
	if st == nil {
		return
	}

	remoteCreate := st.remote != nil
	var remoteSetup fm.SSHSetup
	if remoteCreate {
		remoteSetup = st.remote.setup
	}
	createdPath := filepath.Clean(st.targetPath)
	createdDir := filepath.Clean(filepath.Dir(createdPath))
	if remoteCreate {
		createdPath = path.Clean(st.targetPath)
		createdDir = path.Clean(path.Dir(createdPath))
	}

	if st.remote != nil {
		st.remote.close()
		st.remote = nil
	}
	noticeText, noticeDur := fileCreateSuccessNotice(st.kind)
	ensureCreatedVisible := st.kind == fileCreateKindFolder
	ui.fileCreate = nil
	ui.clearFileCreateHotkeyHold()

	noticeShown := false
	for i, pane := range ui.filePanes {
		if pane == nil || pane.model == nil || pane.table == nil {
			continue
		}
		if remoteCreate {
			if !pane.remoteConnected() || pane.remote == nil || !sameSSHRemoteTarget(pane.remote.setup, remoteSetup) {
				continue
			}
			curDir := path.Clean(pane.dir)
			if curDir != createdDir {
				continue
			}
		} else {
			if pane.remoteConnected() {
				continue
			}
			curDir := filepath.Clean(pane.dir)
			if !samePath(curDir, createdDir) {
				continue
			}
		}

		selectedPath := ""
		selectedRow := pane.table.Selected
		if sel := pane.selectedEntry(); sel != nil {
			selectedPath = sel.Path
		}
		restorePos := sanitizePaneListPosition(pane.table.List.Position)
		restoreAnchor := pane.visibleAnchorPath()
		reloadNoticeText := ""
		reloadNoticeDur := time.Duration(0)
		if i == st.pane {
			reloadNoticeText = noticeText
			reloadNoticeDur = noticeDur
		}
		if ui.requestPaneLoadWithSelectionScrollAndVisibility(i, pane.dir, createdPath, selectedPath, selectedRow, restorePos, true, ensureCreatedVisible, restoreAnchor, reloadNoticeText, reloadNoticeDur) && i == st.pane {
			noticeShown = true
		}
	}
	if !noticeShown && noticeText != "" && st.pane >= 0 && st.pane < len(ui.filePanes) && ui.filePanes[st.pane] != nil {
		ui.filePanes[st.pane].setNoticeFor(noticeText, now, noticeDur)
	}
}

func fileCreateSuccessNotice(kind fileCreateKind) (string, time.Duration) {
	if kind == fileCreateKindFile {
		return "created file", fileCreateSuccessNoticeDur
	}
	return "created folder", fileCreateSuccessNoticeDur
}

func (ui *UI) closeFileCreateDialog() {
	st := ui.fileCreate
	if st != nil && st.remote != nil {
		st.remote.close()
		st.remote = nil
	}
	ui.fileCreate = nil
	ui.clearFileCreateHotkeyHold()
}

func (ui *UI) layoutFileCreateDialog(th *material.Theme, gtx layout.Context) layout.Dimensions {
	st := ui.fileCreate
	if st == nil {
		return layout.Dimensions{}
	}

	st.keyFocus.attach(gtx)
	st.syncEditorFocus(gtx)
	anyMods := ^key.Modifiers(0)

	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &st.nameEdit, Name: key.NameEnter, Optional: anyMods},
			key.Filter{Focus: &st.nameEdit, Name: key.NameReturn, Optional: anyMods},
		)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press || st.running || ke.Modifiers != 0 {
			continue
		}
		st.actionsAnim.SetPulse("confirm", gtx.Now)
		ui.submitFileCreateDialog(gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
	}

	for {
		filters := []event.Filter{
			key.Filter{Name: key.NameEscape, Optional: anyMods},
			key.Filter{Name: key.NameTab, Optional: anyMods},
		}
		if st.focus != fileCreateDialogFocusName {
			filters = append(filters,
				key.Filter{Name: key.NameEnter, Optional: anyMods},
				key.Filter{Name: key.NameReturn, Optional: anyMods},
				key.Filter{Name: key.NameLeftArrow, Optional: anyMods},
				key.Filter{Name: key.NameRightArrow, Optional: anyMods},
			)
		}
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameEscape:
			if st.running {
				continue
			}
			ui.closeFileCreateDialog()
			return layout.Dimensions{}
		case key.NameTab:
			if st.running {
				continue
			}
			step, ok := dialogTabStep(ke.Modifiers)
			if !ok {
				continue
			}
			if st.stepFocus(step) {
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameLeftArrow:
			if st.running || ke.Modifiers != 0 {
				continue
			}
			switch st.focus {
			case fileCreateDialogFocusKindTabs:
				if st.stepKindFocus(-1, gtx.Now) {
					gtx.Execute(op.InvalidateCmd{})
				}
			case fileCreateDialogFocusActions:
				if st.stepAction(-1) {
					gtx.Execute(op.InvalidateCmd{})
				}
			}
		case key.NameRightArrow:
			if st.running || ke.Modifiers != 0 {
				continue
			}
			switch st.focus {
			case fileCreateDialogFocusKindTabs:
				if st.stepKindFocus(1, gtx.Now) {
					gtx.Execute(op.InvalidateCmd{})
				}
			case fileCreateDialogFocusActions:
				if st.stepAction(1) {
					gtx.Execute(op.InvalidateCmd{})
				}
			}
		case key.NameEnter, key.NameReturn:
			if st.running || ke.Modifiers != 0 {
				continue
			}
			switch st.focus {
			case fileCreateDialogFocusActions:
				if st.actionFocus == fileCreateDialogActionCancel {
					st.actionsAnim.SetPulse("cancel", gtx.Now)
					ui.closeFileCreateDialog()
					return layout.Dimensions{}
				}
				st.actionsAnim.SetPulse("confirm", gtx.Now)
				ui.submitFileCreateDialog(gtx.Now)
				gtx.Execute(op.InvalidateCmd{})
			case fileCreateDialogFocusKindTabs:
				st.actionsAnim.SetPulse("confirm", gtx.Now)
				ui.submitFileCreateDialog(gtx.Now)
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}

	if !st.running {
		for {
			ev, ok := st.nameEdit.Update(gtx)
			if !ok {
				break
			}
			submit, ok := ev.(widget.SubmitEvent)
			if ok {
				st.nameEdit.SetText(submit.Text)
				st.actionsAnim.SetPulse("confirm", gtx.Now)
				ui.submitFileCreateDialog(gtx.Now)
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			if _, ok := ev.(widget.ChangeEvent); ok {
				st.lastErr = ""
				st.refreshPreview()
			}
		}
	}

	if st.kindFolderClick.Clicked(gtx) && !st.running {
		st.setFocus(fileCreateDialogFocusKindTabs)
		st.setKind(fileCreateKindFolder, gtx.Now)
		st.kindChoice.SetPulse(fileCreateKindFolder.key(), gtx.Now)
	}
	if st.kindFileClick.Clicked(gtx) && !st.running {
		st.setFocus(fileCreateDialogFocusKindTabs)
		st.setKind(fileCreateKindFile, gtx.Now)
		st.kindChoice.SetPulse(fileCreateKindFile.key(), gtx.Now)
	}

	if st.cancelClick.Clicked(gtx) && !st.running {
		ui.closeFileCreateDialog()
		return layout.Dimensions{}
	}
	if st.closeClick.Clicked(gtx) && !st.running {
		ui.closeFileCreateDialog()
		return layout.Dimensions{}
	}
	if st.confirmClick.Clicked(gtx) && !st.running {
		st.actionsAnim.SetPulse("confirm", gtx.Now)
		ui.submitFileCreateDialog(gtx.Now)
	}
	if st.running {
		for st.closeClick.Clicked(gtx) {
		}
	}
	for st.backdropClick.Clicked(gtx) {
	}

	if st.nameEditWant && !st.running {
		st.nameEditWant = false
		gtx.Execute(key.FocusCmd{Tag: &st.nameEdit})
	}

	return kit.Dialog{Area: ui.filePaneRectForOverlay(gtx, st.pane), Width: ui.scaleInterfaceDp(390), MinWidth: 220, Running: st.running}.Layout(gtx, &st.backdropClick, func(gtx layout.Context) layout.Dimensions {
		return ui.layoutFileCreateDialogBody(th, gtx, st)
	})
}

func (ui *UI) layoutFileCreateDialogBody(th *material.Theme, gtx layout.Context, st *fileCreateState) layout.Dimensions {
	colors := kit.Colors()
	target := st.targetPath
	if target == "" {
		target = st.baseDir
	}
	if st.targetInfo.Exists {
		target += " (exists)"
	}
	kind := "Folder"
	if st.kind == fileCreateKindFile {
		kind = "File"
	}
	confirm := "Create"
	if st.running {
		confirm = "Creating..."
	}
	style := ui.dialogStyle(th)
	return style.Column(gtx, "Create", &st.closeClick,
		style.Actions(&st.actionsAnim,
			st.actionVisualState(fileCreateDialogActionCancel).action("cancel", "Cancel", &st.cancelClick, st.running),
			st.actionVisualState(fileCreateDialogActionConfirm).action("confirm", confirm, &st.confirmClick, st.running),
		),
		ui.fileOpText(th, "Creating", kind, colors.Text),
		kit.Gap(kit.SpaceXS),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutFileCreateKindTabs(th, gtx, st)
		}),
		kit.Gap(kit.SpaceM),
		ui.fileOpPath(th, "Name", "filecreate-name", &st.nameEdit, st.focus == fileCreateDialogFocusName, st.running, strings.TrimSpace(st.targetPath)),
		kit.Gap(kit.SpaceM),
		ui.fileOpText(th, "Target", target, colors.TextMuted),
		kit.When(st.lastErr != "", kit.SpaceM, style.Error(st.lastErr).Layout),
	)
}

func (ui *UI) layoutFileCreateKindTabs(th *material.Theme, gtx layout.Context, st *fileCreateState) layout.Dimensions {
	if st.running {
		gtx = gtx.Disabled()
	}
	focused := st.focus == fileCreateDialogFocusKindTabs
	return ui.dialogStyle(th).Choose(gtx, &st.kindChoice, 22, kit.BodySize, st.kind.key(), focused, []kit.Option{
		{Key: fileCreateKindFolder.key(), Label: "Folder", Click: &st.kindFolderClick},
		{Key: fileCreateKindFile.key(), Label: "File", Click: &st.kindFileClick},
	})
}
