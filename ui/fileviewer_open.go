// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"hexone/filesys"
	"io"
	"os"
	"time"

	"gioui.org/layout"
	"github.com/pkg/sftp"
)

// Opening a remote file first asks the server whether it can be viewed and how
// big it is. Asked on the frame, those round trips froze the whole app on
// every F3. The answer now arrives through pumpFileViewerOpen, and the viewer
// opens, or the pane says why not, when it does. The frame owns the pending
// session clone; the worker only does I/O.
type viewerOpenState struct {
	pane   *filePaneState
	remote *paneSSHSession
	notice string
	// ch belongs to this open alone. A replaced open still answers, into a
	// channel nobody reads, so a slow answer can never displace a newer one.
	ch chan viewerOpenResult
}

type viewerOpenResult struct {
	idx    int
	entry  filesys.Entry
	info   os.FileInfo
	notice string
}

func (ui *UI) startRemoteFileViewerOpen(idx int, pane *filePaneState, entry filesys.Entry, remote *paneSSHSession, now time.Time) {
	ch := make(chan viewerOpenResult, 1)
	ui.viewerOpen = viewerOpenState{pane: pane, remote: remote, notice: viewerOpeningNotice(entry), ch: ch}
	pane.setNotice(ui.viewerOpen.notice, now)
	client := remote.sftpClient()
	go func() {
		info, notice, opened := probeRemoteViewerFile(entry, client)
		ch <- viewerOpenResult{idx: idx, entry: entry, info: info, notice: notice}
		ui.invalidateFromWorker()
		if opened != nil {
			// The handle only proved the file opens; the viewer's load opens
			// its own. Closing after answering keeps this round trip off F3.
			_ = opened.Close()
		}
	}()
}

// probeRemoteViewerFile answers with one Stat what the local path asks with
// several: Stat follows a link, so it also proves a link's target exists. The
// Open turns a permission problem into a pane notice rather than a viewer that
// opens only to show an error.
func probeRemoteViewerFile(entry filesys.Entry, client *sftp.Client) (os.FileInfo, string, io.Closer) {
	if client == nil {
		return nil, "sftp session is not connected", nil
	}
	info, err := client.Stat(entry.Path)
	if err != nil {
		if entry.IsSymlink {
			return nil, viewerSymlinkTargetMissingNotice(entry.LinkTarget), nil
		}
		return nil, viewerOpenFailedNotice(entry.Path, err), nil
	}
	if !info.Mode().IsRegular() {
		return nil, viewerUnsupportedFileNotice(entry.Path, info.Mode()), nil
	}
	file, err := client.Open(entry.Path)
	if err != nil {
		return nil, viewerOpenFailedNotice(entry.Path, err), nil
	}
	return info, "", file
}

func viewerOpeningNotice(entry filesys.Entry) string {
	name := entry.DisplayName
	if name == "" {
		name = entry.Name
	}
	return "opening " + name + "..."
}

// cancelPendingFileViewerOpen drops an open still waiting on its server.
func (ui *UI) cancelPendingFileViewerOpen() {
	pending := ui.viewerOpen
	ui.viewerOpen = viewerOpenState{}
	if pending.remote != nil {
		pending.remote.close()
		pending.pane.clearNoticeIf(pending.notice)
	}
}

func (ui *UI) pumpFileViewerOpen(gtx layout.Context) {
	if ui.viewerOpen.ch == nil {
		return
	}
	var res viewerOpenResult
	select {
	case res = <-ui.viewerOpen.ch:
	default:
		return
	}
	pending := ui.viewerOpen
	ui.viewerOpen = viewerOpenState{}
	pane, remote := pending.pane, pending.remote
	pane.clearNoticeIf(pending.notice)
	// The pane may have left that server, or another viewer taken the screen,
	// while the server was answering.
	current := res.idx >= 0 && res.idx < len(ui.filePanes) && ui.filePanes[res.idx] == pane
	if !current || !pane.remoteConnected() || pane.remote.conn != remote.conn || ui.fileViewer != nil {
		remote.close()
		return
	}
	if res.notice != "" {
		remote.close()
		pane.setNotice(res.notice, gtx.Now)
		return
	}
	ui.openFileViewer(res.idx, &res.entry, remote, res.info, gtx.Now)
}
