// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"errors"
	"fmt"
	"hexone/filesys"
	"hexone/ui/kit"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

var permBitMasks = [...]os.FileMode{
	0o400, 0o200, 0o100,
	0o040, 0o020, 0o010,
	0o004, 0o002, 0o001,
}

type filePermState struct {
	pane int
	row  int

	targetPath string
	targetName string

	endpoint copyEndpoint
	remote   *paneSSHSession

	permMode os.FileMode
	permEdit widget.Editor

	backdropClick widget.Clickable
	closeClick    widget.Clickable
	confirmClick  widget.Clickable
	cancelClick   widget.Clickable

	checks [9]widget.Bool

	running bool
	lastErr string
	doneCh  chan error

	actionsAnim kit.Anim
}

func (ui *UI) startFilePermDialog(idx, row int, now time.Time) bool {
	if idx < 0 || idx >= len(ui.filePanes) {
		return false
	}
	pane := ui.filePanes[idx]
	if pane == nil || pane.model == nil || pane.table == nil {
		return false
	}
	if pane.archiveBrowsing() {
		pane.setNotice("cannot change permissions inside an archive", now)
		return false
	}
	entry := pane.model.Entry(row)
	if entry == nil || entry.Path == "" {
		pane.setNotice("nothing selected", now)
		return false
	}
	if entry.Kind == filesys.EntryParent {
		pane.setNotice("cannot change parent entry permissions", now)
		return false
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
			return false
		}
	}

	endpoint := copyEndpoint{pane: idx, remote: remote, dir: strings.TrimSpace(pane.dir)}
	if runtime.GOOS == "windows" && !endpoint.isRemote() {
		if remote != nil {
			remote.close()
		}
		pane.setNotice("local Windows permissions are ACL-based; chmod rwx is unsupported", now)
		return false
	}
	info, err := endpointStat(endpoint, entry.Path)
	if err != nil {
		if remote != nil {
			remote.close()
		}
		pane.setNotice("failed to read permissions: "+err.Error(), now)
		return false
	}

	st := &filePermState{
		pane:       idx,
		row:        row,
		targetPath: entry.Path,
		targetName: entry.DisplayName,
		endpoint:   endpoint,
		remote:     remote,
		permMode:   info.Mode().Perm(),
	}
	st.permEdit.SingleLine = true
	st.permEdit.Submit = true
	st.syncChecksFromMode()
	st.permEdit.SetText(formatPermDigits(st.permMode))
	st.permEdit.SetCaret(st.permEdit.Len(), st.permEdit.Len())

	ui.filePerm = st
	ui.rep.active = false
	ui.rep.pane = -1
	return true
}

func (ui *UI) closeFilePermDialog() {
	st := ui.filePerm
	if st != nil && st.remote != nil {
		st.remote.close()
		st.remote = nil
	}
	ui.filePerm = nil
}

func (ui *UI) submitFilePermDialog(now time.Time) {
	st := ui.filePerm
	if st == nil || st.running {
		return
	}
	mode, ok := parsePermDigits(st.permEdit.Text())
	if !ok {
		st.lastErr = "enter octal permissions (e.g. 0755)"
		return
	}
	st.permMode = mode.Perm()
	st.lastErr = ""
	st.running = true
	st.doneCh = make(chan error, 1)

	endpoint := st.endpoint
	targetPath := st.targetPath
	perm := st.permMode
	doneCh := st.doneCh
	go func() {
		doneCh <- endpointChmod(endpoint, targetPath, perm)
	}()

	_ = now
}

func (ui *UI) pumpFilePermState(gtx layout.Context) {
	st := ui.filePerm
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
		ui.finishFilePermDialog(gtx.Now)
	default:
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (ui *UI) finishFilePermDialog(now time.Time) {
	st := ui.filePerm
	if st == nil {
		return
	}
	ui.refreshPanesAfterPermChange(st, now)
	ui.closeFilePermDialog()
}

func (ui *UI) refreshPanesAfterPermChange(st *filePermState, _ time.Time) {
	if st == nil {
		return
	}
	target := st.targetPath
	targetDir := st.endpoint.dirName(target)
	remoteChange := st.endpoint.isRemote()

	for i, pane := range ui.filePanes {
		if pane == nil || pane.model == nil || pane.table == nil {
			continue
		}
		if remoteChange {
			if !pane.remoteConnected() || pane.remote == nil || !sameSSHRemoteTarget(pane.remote.setup, st.remote.setup) {
				continue
			}
			if path.Clean(pane.dir) != path.Clean(targetDir) {
				continue
			}
		} else {
			if pane.remoteConnected() {
				continue
			}
			if !samePath(filepath.Clean(pane.dir), filepath.Clean(targetDir)) {
				continue
			}
		}

		selectedPath := ""
		if sel := pane.selectedEntry(); sel != nil {
			selectedPath = sel.Path
		}
		ui.requestPaneLoadWithSelection(i, pane.dir, target, selectedPath, pane.table.Selected)
	}
}

func (ui *UI) layoutFilePermDialog(th *material.Theme, gtx layout.Context) layout.Dimensions {
	st := ui.filePerm
	if st == nil {
		return layout.Dimensions{}
	}

	if changed := st.syncPermCheckboxesFromUI(gtx); changed {
		st.permMode = st.permModeFromChecks()
		st.permEdit.SetText(formatPermDigits(st.permMode))
		st.permEdit.SetCaret(st.permEdit.Len(), st.permEdit.Len())
		st.lastErr = ""
	}
	for {
		ev, ok := st.permEdit.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			st.onPermEditChanged()
		case widget.SubmitEvent:
			if !st.running {
				st.actionsAnim.SetPulse("confirm", gtx.Now)
				ui.submitFilePermDialog(gtx.Now)
			}
		}
	}

	for _, name := range []key.Name{key.NameEscape, key.NameEnter, key.NameReturn} {
		for {
			ev, ok := gtx.Event(key.Filter{Name: name})
			if !ok {
				break
			}
			ke, ok := ev.(key.Event)
			if !ok || ke.State != key.Press {
				continue
			}
			switch name {
			case key.NameEscape:
				if !st.running {
					ui.closeFilePermDialog()
				}
			case key.NameEnter, key.NameReturn:
				if !st.running {
					st.actionsAnim.SetPulse("confirm", gtx.Now)
					ui.submitFilePermDialog(gtx.Now)
				}
			}
		}
	}

	if st.cancelClick.Clicked(gtx) && !st.running {
		ui.closeFilePermDialog()
		return layout.Dimensions{}
	}
	if st.closeClick.Clicked(gtx) && !st.running {
		ui.closeFilePermDialog()
		return layout.Dimensions{}
	}
	if st.confirmClick.Clicked(gtx) && !st.running {
		st.actionsAnim.SetPulse("confirm", gtx.Now)
		ui.submitFilePermDialog(gtx.Now)
	}
	if st.running {
		for st.closeClick.Clicked(gtx) {
		}
	}
	for st.backdropClick.Clicked(gtx) {
	}

	return kit.Dialog{Area: ui.filePaneRectForOverlay(gtx, st.pane), Width: 258, MinWidth: 220, Running: st.running}.Layout(gtx, &st.backdropClick, func(gtx layout.Context) layout.Dimensions {
		return ui.layoutFilePermDialogBody(th, gtx, st)
	})
}

func (ui *UI) layoutFilePermDialogBody(th *material.Theme, gtx layout.Context, st *filePermState) layout.Dimensions {
	target := st.targetName
	if target == "" {
		if st.endpoint.isRemote() {
			target = path.Base(st.targetPath)
		} else {
			target = filepath.Base(st.targetPath)
		}
	}
	apply := "Apply"
	if st.running {
		apply = "Applying..."
	}
	_, valid := parsePermDigits(st.permEdit.Text())
	colors := kit.Colors()
	style := ui.dialogStyle(th)
	name := style.OneLine(target, kit.BodySize, colors.Text)
	name.Font.Weight = font.Medium
	return style.Column(gtx, "Permissions", &st.closeClick,
		style.Actions(&st.actionsAnim,
			kit.Action{Key: "cancel", Label: "Cancel", Click: &st.cancelClick, Disabled: st.running},
			kit.Action{Key: "confirm", Label: apply, Click: &st.confirmClick, Disabled: st.running || !valid, Default: true},
		),
		layout.Rigid(name.Layout),
		kit.Gap(kit.SpaceXS),
		layout.Rigid(style.OneLine(st.targetPath, kit.CaptionSize, colors.TextHint).Layout),
		kit.Gap(kit.SpaceS),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutPermMatrix(th, gtx, st)
		}),
		kit.Gap(kit.SpaceS),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.layoutPermDigitsEditor(th, gtx, st)
		}),
		kit.When(st.lastErr != "", kit.SpaceM, style.Error(st.lastErr).Layout),
	)
}

func (ui *UI) layoutPermMatrix(th *material.Theme, gtx layout.Context, st *filePermState) layout.Dimensions {
	style := ui.dialogStyle(th)
	colors := kit.Colors()
	cell := func(width unit.Dp, content layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.FixedWidth(gtx, gtx.Dp(width), content)
		})
	}
	row := func(name string, column func(i int) layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{cell(60, style.OneLine(name, kit.BodySize, colors.TextMuted).Layout)}
			for i := range 3 {
				children = append(children, cell(47, func(gtx layout.Context) layout.Dimensions {
					return layout.Center.Layout(gtx, column(i))
				}))
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		})
	}
	checks := func(first int) func(i int) layout.Widget {
		return func(i int) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				return ui.layoutThemeCheckbox(th, gtx, &st.checks[first+i], "", style.Sp(kit.BodySize))
			}
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		row("", func(i int) layout.Widget {
			head := style.OneLine([]string{"Read", "Write", "Exec"}[i], kit.BodySize, colors.TextMuted)
			head.Font.Weight = font.Medium
			return head.Layout
		}),
		kit.Gap(kit.SpaceXS),
		row("Owner", checks(0)),
		kit.Gap(kit.SpaceS),
		row("Group", checks(3)),
		kit.Gap(kit.SpaceS),
		row("Other", checks(6)),
	)
}

func (ui *UI) layoutPermDigitsEditor(th *material.Theme, gtx layout.Context, st *filePermState) layout.Dimensions {
	style := ui.dialogStyle(th)
	colors := kit.Colors()
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.FixedWidth(gtx, gtx.Dp(60), style.OneLine("Octal", kit.BodySize, colors.TextMuted).Layout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			ed := material.Editor(th, &st.permEdit, "0755")
			ed.Font.Typeface = ui.interfaceTypeface()
			ed.TextSize = style.Sp(kit.BodySize)
			ed.Color = colors.Text
			ed.HintColor = colors.TextHint
			return kit.FixedWidth(gtx, gtx.Dp(84), func(gtx layout.Context) layout.Dimensions {
				return ui.layoutEditorWithContextMenu(gtx, "fileperm-digits", &st.permEdit, !st.running, func(gtx layout.Context) layout.Dimensions {
					return kit.Field(gtx, gtx.Focused(&st.permEdit), !st.running, ed.Layout)
				})
			})
		}),
		layout.Rigid(layout.Spacer{Width: kit.SpaceM}.Layout),
		layout.Rigid(style.OneLine(formatPermSymbolicGrouped(st.permMode), kit.CaptionSize, colors.Info).Layout),
	)
}

func (st *filePermState) syncChecksFromMode() {
	if st == nil {
		return
	}
	mode := st.permMode.Perm()
	for i := range st.checks {
		st.checks[i].Value = mode&permBitMasks[i] != 0
	}
}

func (st *filePermState) permModeFromChecks() os.FileMode {
	if st == nil {
		return 0
	}
	var mode os.FileMode
	for i := range st.checks {
		if st.checks[i].Value {
			mode |= permBitMasks[i]
		}
	}
	return mode.Perm()
}

func (st *filePermState) syncPermCheckboxesFromUI(gtx layout.Context) bool {
	if st == nil {
		return false
	}
	changed := false
	for i := range st.checks {
		if st.checks[i].Update(gtx) {
			changed = true
		}
	}
	return changed
}

func (st *filePermState) onPermEditChanged() {
	if st == nil {
		return
	}
	clean := normalizePermDigits(st.permEdit.Text())
	if clean != st.permEdit.Text() {
		st.permEdit.SetText(clean)
		st.permEdit.SetCaret(st.permEdit.Len(), st.permEdit.Len())
	}
	mode, ok := parsePermDigits(clean)
	if !ok {
		return
	}
	st.permMode = mode.Perm()
	st.syncChecksFromMode()
	st.lastErr = ""
}

func normalizePermDigits(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range raw {
		if r < '0' || r > '7' {
			continue
		}
		b.WriteRune(r)
	}
	out := b.String()
	if len(out) > 4 {
		out = out[len(out)-4:]
	}
	return out
}

func parsePermDigits(raw string) (os.FileMode, bool) {
	txt := normalizePermDigits(raw)
	if len(txt) == 4 {
		txt = txt[1:]
	}
	if len(txt) != 3 {
		return 0, false
	}
	val, err := strconv.ParseUint(txt, 8, 16)
	if err != nil {
		return 0, false
	}
	return os.FileMode(val).Perm(), true
}

func formatPermDigits(mode os.FileMode) string {
	return fmt.Sprintf("%04o", mode.Perm())
}

func formatPermSymbolic(mode os.FileMode) string {
	chars := []byte("---------")
	if mode&0o400 != 0 {
		chars[0] = 'r'
	}
	if mode&0o200 != 0 {
		chars[1] = 'w'
	}
	if mode&0o100 != 0 {
		chars[2] = 'x'
	}
	if mode&0o040 != 0 {
		chars[3] = 'r'
	}
	if mode&0o020 != 0 {
		chars[4] = 'w'
	}
	if mode&0o010 != 0 {
		chars[5] = 'x'
	}
	if mode&0o004 != 0 {
		chars[6] = 'r'
	}
	if mode&0o002 != 0 {
		chars[7] = 'w'
	}
	if mode&0o001 != 0 {
		chars[8] = 'x'
	}
	return string(chars)
}

func formatPermSymbolicGrouped(mode os.FileMode) string {
	s := formatPermSymbolic(mode)
	if len(s) != 9 {
		return s
	}
	return s[0:3] + "-" + s[3:6] + "-" + s[6:9]
}

func endpointChmod(ep copyEndpoint, p string, mode os.FileMode) error {
	if ep.isRemote() {
		client := ep.remote.sftpClient()
		if client == nil {
			return errors.New("sftp session is not connected")
		}
		return client.Chmod(p, mode.Perm())
	}
	return os.Chmod(p, mode.Perm())
}
