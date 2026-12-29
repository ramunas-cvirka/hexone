// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"hexone/shells"
	"os"
	"runtime"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

func terminalPaneLocalDir(pane *filePaneState) string {
	if pane == nil || pane.remoteConnected() || pane.archiveBrowsing() {
		return ""
	}
	dir := strings.TrimSpace(pane.dir)
	if dir == "" {
		return ""
	}
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir
	}
	return ""
}

func (ui *UI) terminalGoToPaneDir(idx int, now time.Time) bool {
	if ui == nil || ui.terminal == nil || idx < 0 || idx >= len(ui.filePanes) {
		return false
	}
	pane := ui.filePanes[idx]
	dir := terminalPaneLocalDir(pane)
	if dir == "" {
		if pane != nil {
			pane.setNotice("pane dir is not a local folder", now)
		}
		return false
	}
	ui.terminal.writeString(shells.ChangeDir(dir, ui.terminalShell(), runtime.GOOS))
	ui.terminal.focusKeyboard()
	return true
}

func (ui *UI) setPaneDirToTerminalDir(idx int, now time.Time) bool {
	if ui == nil || ui.terminal == nil || idx < 0 || idx >= len(ui.filePanes) {
		return false
	}
	pane := ui.filePanes[idx]
	if pane == nil {
		return false
	}
	if loc, ok := ui.terminal.osc7Location(); ok {
		if !shells.IsLocalHost(loc.Host) {
			if shells.IsProbeHost(loc.Host) {
				if target, sshOK := ui.terminal.activeSSHTarget(); sshOK {
					return ui.startTerminalDirProbe(idx, target, now)
				}
			}
			return ui.setPaneDirToTerminalRemoteDir(idx, loc, now)
		}
		if target, sshOK := ui.terminal.activeSSHTarget(); sshOK {
			return ui.startTerminalDirProbe(idx, target, now)
		}
		if ui.setPaneDirToLocalTerminalDir(idx, shells.LocalDir(loc.Dir), now) {
			return true
		}
		pane = ui.filePanes[idx]
		if pane == nil {
			return false
		}
	}
	if target, sshOK := ui.terminal.activeSSHTarget(); sshOK {
		return ui.startTerminalDirProbe(idx, target, now)
	}
	dir, ok := ui.terminal.currentDir()
	if !ok {
		pane.setNotice("terminal current dir unavailable", now)
		return false
	}
	return ui.setPaneDirToLocalTerminalDir(idx, dir, now)
}

type terminalDirProbeState struct {
	session  *terminalSession
	pane     int
	target   shells.SSHTarget
	host     string
	deadline time.Time
}

func (ui *UI) startTerminalDirProbe(idx int, target shells.SSHTarget, now time.Time) bool {
	if ui == nil || ui.terminal == nil || idx < 0 || idx >= len(ui.filePanes) {
		return false
	}
	pane := ui.filePanes[idx]
	if pane == nil {
		return false
	}
	ui.terminal.State.Mu.RLock()
	alternate := ui.terminal.State.Alternate
	ui.terminal.State.Mu.RUnlock()
	if alternate {
		pane.setNotice("leave the full-screen terminal program before syncing its dir", now)
		return false
	}
	draft, _, reliable := ui.terminal.trackedCommand()
	if draft != "" || !reliable {
		pane.setNotice("clear the current terminal command before syncing its dir", now)
		return false
	}
	host := fmt.Sprintf("%s%x.invalid", shells.ProbeHostPrefix, now.UnixNano())
	probe := &terminalDirProbeState{
		session:  ui.terminal,
		pane:     idx,
		target:   target,
		host:     host,
		deadline: now.Add(terminalDirProbeTimeout),
	}
	ui.terminalDirProbe = probe
	if !probe.session.writeUntracked([]byte(shells.ProbeCommand(host))) {
		ui.terminalDirProbe = nil
		pane.setNotice("failed to query terminal SSH dir", now)
		return false
	}
	pane.setNotice("querying terminal SSH dir…", now)
	return true
}

func (ui *UI) pumpTerminalDirProbe(gtx layout.Context) {
	if ui == nil || ui.terminalDirProbe == nil {
		return
	}
	probe := ui.terminalDirProbe
	if probe.session == nil || probe.pane < 0 || probe.pane >= len(ui.filePanes) || ui.filePanes[probe.pane] == nil {
		ui.terminalDirProbe = nil
		return
	}
	if loc, ok := probe.session.osc7Location(); ok && strings.EqualFold(loc.Host, probe.host) {
		ui.terminalDirProbe = nil
		ui.setPaneDirToTerminalRemoteDirForTarget(probe.pane, loc, probe.target, gtx.Now)
		return
	}
	if !gtx.Now.Before(probe.deadline) {
		ui.terminalDirProbe = nil
		ui.filePanes[probe.pane].setNotice("terminal SSH dir query timed out; run it from a shell prompt", gtx.Now)
		return
	}
	gtx.Execute(op.InvalidateCmd{At: probe.deadline})
}

func (ui *UI) setPaneDirToLocalTerminalDir(idx int, dir string, now time.Time) bool {
	if ui == nil || idx < 0 || idx >= len(ui.filePanes) {
		return false
	}
	pane := ui.filePanes[idx]
	if pane == nil {
		return false
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		pane.setNotice("terminal current dir is not a folder", now)
		return false
	}
	if pane.remoteConnected() {
		ui.disconnectPaneSSH(idx, now)
		pane = ui.filePanes[idx]
		if pane == nil {
			return false
		}
	}
	if ui.loadPaneDir(idx, dir) {
		pane.setNotice("pane set to terminal dir", now)
		return true
	}
	pane.setNotice("failed to set pane dir", now)
	return false
}

func (ui *UI) setPaneDirToTerminalRemoteDir(idx int, loc shells.Location, now time.Time) bool {
	return ui.setPaneDirToTerminalRemoteDirWithTarget(idx, loc, shells.SSHTarget{}, false, now)
}

func (ui *UI) setPaneDirToTerminalRemoteDirForTarget(idx int, loc shells.Location, target shells.SSHTarget, now time.Time) bool {
	return ui.setPaneDirToTerminalRemoteDirWithTarget(idx, loc, target, true, now)
}

func (ui *UI) setPaneDirToTerminalRemoteDirWithTarget(idx int, loc shells.Location, suppliedTarget shells.SSHTarget, suppliedTargetFound bool, now time.Time) bool {
	if ui == nil || idx < 0 || idx >= len(ui.filePanes) {
		return false
	}
	pane := ui.filePanes[idx]
	if pane == nil {
		return false
	}
	activeTarget := suppliedTarget
	activeTargetFound := suppliedTargetFound
	if !activeTargetFound && ui.terminal != nil {
		if target, ok := ui.terminal.activeSSHTarget(); ok {
			activeTarget = target
			activeTargetFound = true
		}
		if !activeTargetFound {
			activeTarget, activeTargetFound = ui.terminal.trackedSSHTarget()
		}
	}
	if tabIdx := ui.findFilePaneTabForTerminalRemote(idx, loc, activeTarget, activeTargetFound); tabIdx >= 0 {
		return ui.activateAndSyncTerminalRemoteTab(idx, tabIdx, loc.Dir, now)
	}

	setup, found, ambiguous := shells.SetupForLocation(ui.fmCfg, loc)
	if (!found || ambiguous) && activeTargetFound {
		if targetSetup, targetFound, targetAmbiguous := shells.SetupForTarget(ui.fmCfg, activeTarget); targetFound {
			setup = targetSetup
			found = true
			ambiguous = false
		} else if !found && targetAmbiguous {
			ambiguous = true
		}
	}
	if ambiguous {
		pane.setNotice("multiple SSH setups match terminal host: "+shells.DisplayHost(loc), now)
		return false
	}

	var spec sshConnectionSpec
	if !found {
		if !activeTargetFound {
			activeTarget = shells.SSHTarget{
				User:    loc.User,
				Host:    loc.Host,
				Port:    loc.Port,
				HasPort: loc.HasPort,
			}
		}
		if activeTarget.User == "" {
			activeTarget.User = loc.User
		}
		if !activeTarget.HasPort && loc.HasPort {
			activeTarget.Port = loc.Port
			activeTarget.HasPort = true
		}
		var err error
		spec, err = resolveOpenSSHConnectionSpecFunc(activeTarget)
		if err != nil {
			pane.setNotice("ssh config failed: "+err.Error(), now)
			return false
		}
		setup = spec.setup
	} else {
		spec = directSSHConnectionSpec(setup)
	}
	if tabIdx := ui.findFilePaneTabForSSHSpec(idx, spec); tabIdx >= 0 {
		return ui.activateAndSyncTerminalRemoteTab(idx, tabIdx, loc.Dir, now)
	}

	ui.ensureFilePaneTabs()
	originalTab := 0
	var originalPane *filePaneState
	if idx < len(ui.filePaneTabs) {
		originalTab = ui.filePaneTabs[idx].active
		if originalTab >= 0 && originalTab < len(ui.filePaneTabs[idx].tabs) {
			originalPane = ui.filePaneTabs[idx].tabs[originalTab]
		}
	}
	if !ui.addFilePaneTabForRemoteSync(idx, now) {
		return false
	}
	createdTab := ui.filePaneTabs[idx].active
	err := ui.connectPaneSSHSpec(idx, spec, loc.Dir, now)
	if err != nil {
		if ui.openSSHPassphraseRetry(idx, loc.Dir, err) {
			if request := ui.sshModal.transientConnect; request != nil {
				request.restoreTab = originalPane
				request.removeTabOnCancel = true
			}
			if pane = ui.filePanes[idx]; pane != nil {
				pane.setNotice("SSH key passphrase required", now)
			}
			return true
		}
		ui.rollbackTerminalRemoteSyncTab(idx, createdTab, originalTab)
		if pane = ui.filePanes[idx]; pane != nil {
			pane.setNotice("ssh connect failed: "+err.Error(), now)
		}
		return false
	}
	if pane = ui.filePanes[idx]; pane != nil {
		pane.setNotice("pane set to terminal dir", now)
	}
	return true
}

func (ui *UI) findFilePaneTabForTerminalRemote(paneIdx int, loc shells.Location, target shells.SSHTarget, targetFound bool) int {
	if ui == nil {
		return -1
	}
	ui.ensureFilePaneTabs()
	if paneIdx < 0 || paneIdx >= len(ui.filePaneTabs) {
		return -1
	}
	set := &ui.filePaneTabs[paneIdx]
	active := clampTabIndex(set.active, len(set.tabs))
	if active >= 0 && active < len(set.tabs) {
		pane := set.tabs[active]
		if pane != nil && pane.remote != nil && paneSSHSessionMatchesTerminalRemote(pane.remote, loc, target, targetFound) {
			return active
		}
	}
	match := -1
	for tabIdx, pane := range set.tabs {
		if tabIdx == active {
			continue
		}
		if pane == nil || pane.remote == nil {
			continue
		}
		if paneSSHSessionMatchesTerminalRemote(pane.remote, loc, target, targetFound) {
			if match >= 0 {
				// Let effective OpenSSH config disambiguate duplicate host aliases
				// or users before selecting an inactive tab.
				return -1
			}
			match = tabIdx
		}
	}
	return match
}

func paneSSHSessionMatchesTerminalRemote(session *paneSSHSession, loc shells.Location, target shells.SSHTarget, targetFound bool) bool {
	if session == nil {
		return false
	}
	if targetFound && paneSSHSessionMatchesRemoteIdentity(session, target.Host, target.User, target.Port, true) {
		return true
	}
	return paneSSHSessionMatchesRemoteIdentity(session, loc.Host, loc.User, loc.Port, loc.HasPort)
}

func paneSSHSessionMatchesRemoteIdentity(session *paneSSHSession, host, user string, port int, checkPort bool) bool {
	if session == nil {
		return false
	}
	host = strings.TrimSpace(host)
	if host == "" || shells.IsProbeHost(host) {
		return false
	}
	setup := session.setup
	if user = strings.TrimSpace(user); user != "" && user != strings.TrimSpace(setup.User) {
		return false
	}
	setupPort := setup.Port
	if setupPort <= 0 {
		setupPort = 22
	}
	if checkPort {
		if port <= 0 {
			port = 22
		}
		if port != setupPort {
			return false
		}
	}
	if strings.EqualFold(host, strings.TrimSpace(setup.Host)) {
		return true
	}
	return strings.EqualFold(host, strings.TrimSpace(session.connectionSpec().dialHost))
}

func (ui *UI) findFilePaneTabForSSHSpec(paneIdx int, spec sshConnectionSpec) int {
	if ui == nil {
		return -1
	}
	ui.ensureFilePaneTabs()
	if paneIdx < 0 || paneIdx >= len(ui.filePaneTabs) {
		return -1
	}
	set := &ui.filePaneTabs[paneIdx]
	matches := func(pane *filePaneState) bool {
		if pane == nil || pane.remote == nil {
			return false
		}
		if sameSSHRemoteTarget(pane.remote.setup, spec.setup) {
			return true
		}
		return paneSSHSessionMatchesRemoteIdentity(pane.remote, spec.dialHost, spec.setup.User, spec.setup.Port, true)
	}
	active := clampTabIndex(set.active, len(set.tabs))
	if active >= 0 && active < len(set.tabs) && matches(set.tabs[active]) {
		return active
	}
	for tabIdx, pane := range set.tabs {
		if tabIdx != active && matches(pane) {
			return tabIdx
		}
	}
	return -1
}

func (ui *UI) activateAndSyncTerminalRemoteTab(paneIdx, tabIdx int, dir string, now time.Time) bool {
	if !ui.activateFilePaneTab(paneIdx, tabIdx) {
		return false
	}
	set := &ui.filePaneTabs[paneIdx]
	set.strip.Show(set.active)
	pane := ui.filePanes[paneIdx]
	if pane == nil {
		return false
	}
	if !ui.loadPaneDir(paneIdx, dir) {
		pane.setNotice("failed to set pane dir", now)
		return false
	}
	pane.setNotice("pane set to terminal dir", now)
	return true
}

func (ui *UI) rollbackTerminalRemoteSyncTab(paneIdx, createdTab, originalTab int) {
	if ui == nil || paneIdx < 0 || paneIdx >= len(ui.filePaneTabs) {
		return
	}
	if createdTab >= 0 && createdTab < len(ui.filePaneTabs[paneIdx].tabs) {
		ui.closeFilePaneTab(paneIdx, createdTab)
	}
	if originalTab >= 0 && originalTab < len(ui.filePaneTabs[paneIdx].tabs) {
		ui.activateFilePaneTab(paneIdx, originalTab)
	}
}
