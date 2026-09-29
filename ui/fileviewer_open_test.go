// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"bytes"
	"image"
	"os"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/pkg/sftp"
	"hexone/filesys"
	"hexone/fm"
)

type remoteOpenFixture struct {
	ui     *UI
	pane   *filePaneState
	client *sftp.Client
	lister *gatedStatSFTPLister
	gtx    layout.Context
}

func newRemoteOpenFixture(t *testing.T, cfg *fm.Config, files map[string][]byte, entries ...filesys.Entry) *remoteOpenFixture {
	t.Helper()
	handlers := sftp.InMemHandler()
	lister := &gatedStatSFTPLister{FileLister: handlers.FileList}
	handlers.FileList = lister
	client := newTestSFTPClient(t, handlers)
	for name, data := range files {
		file, err := client.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC)
		if err != nil {
			t.Fatalf("OpenFile %s: %v", name, err)
		}
		if _, err := file.Write(data); err != nil {
			t.Fatalf("Write %s: %v", name, err)
		}
		if err := file.Close(); err != nil {
			t.Fatalf("Close %s: %v", name, err)
		}
	}

	if cfg == nil {
		cfg = fm.DefaultConfig()
	}
	ui := NewUI(cfg)
	pane := newFilePaneState("/", cfg)
	pane.remote = &paneSSHSession{conn: newSharedSSHConn(sshClientBundle{sftp: client})}
	ui.filePanes = []*filePaneState{pane}
	ui.filePaneTabs = []filePaneTabSet{{tabs: []*filePaneState{pane}}}
	pane.applyListing(filesys.Listing{Dir: "/", Entries: entries}, entries[0].Path, "", 0)

	f := &remoteOpenFixture{
		ui:     ui,
		pane:   pane,
		client: client,
		lister: lister,
		gtx: layout.Context{
			Ops:         new(op.Ops),
			Source:      new(input.Router).Source(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Max: image.Pt(800, 600)},
			Now:         time.Now(),
		},
	}
	t.Cleanup(func() {
		lister.release()
		if ui.fileViewer != nil {
			ui.closeFileViewer()
		}
	})
	return f
}

func remoteOpenEntry(path string) filesys.Entry {
	name := path[strings.LastIndex(path, "/")+1:]
	return filesys.Entry{Name: name, DisplayName: name, Path: path, Kind: filesys.EntryFile}
}

func (f *remoteOpenFixture) selectPath(path string) {
	f.pane.applySelection(path, "", 0, true)
}

// openFrames pumps frames until the pending open has been answered.
func (f *remoteOpenFixture) openFrames(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		f.gtx.Now = f.gtx.Now.Add(16 * time.Millisecond)
		f.ui.pumpFileViewerOpen(f.gtx)
		time.Sleep(time.Millisecond)
	}
}

func (f *remoteOpenFixture) connRefs() int {
	conn := f.pane.remote.conn
	conn.mu.Lock()
	defer conn.mu.Unlock()
	return conn.refs
}

func TestStartFileViewerRemoteDoesNotBlockFrame(t *testing.T) {
	f := newRemoteOpenFixture(t, nil, map[string][]byte{"/remote.txt": []byte("hello\n")}, remoteOpenEntry("/remote.txt"))

	f.lister.hold()
	if !frameReturns(func() { f.ui.startFileViewer(0, f.gtx.Now) }) {
		t.Fatal("F3 on a remote file blocked the frame on SFTP round trips")
	}
	f.lister.release()
	f.openFrames(t, "the viewer to open", func() bool { return f.ui.fileViewer != nil })

	st := f.ui.fileViewer
	if st.mode != "file" || st.path != "/remote.txt" || st.remote == nil {
		t.Fatalf("viewer = mode %q path %q remote %v, want file /remote.txt over SFTP", st.mode, st.path, st.remote != nil)
	}
	if !st.watchExists || st.watchSize != int64(len("hello\n")) {
		t.Fatalf("watch baseline = exists %v size %d, want size %d", st.watchExists, st.watchSize, len("hello\n"))
	}
	if f.pane.noticeText != "" {
		t.Fatalf("pane notice %q left behind once the viewer opened", f.pane.noticeText)
	}
}

func TestStartFileViewerRemoteLargeFileOpensInHexFromOneStat(t *testing.T) {
	cfg := fm.DefaultConfig()
	cfg.Viewer.MaxReadMB = 1
	big := bytes.Repeat([]byte{0xAB}, 1<<20+1)
	f := newRemoteOpenFixture(t, cfg, map[string][]byte{"/big.bin": big}, remoteOpenEntry("/big.bin"))
	before := f.lister.stats.Load()

	f.ui.startFileViewer(0, f.gtx.Now)
	f.openFrames(t, "the viewer to open", func() bool { return f.ui.fileViewer != nil })

	// Everything opening needs to know comes from one Stat: whether the file
	// exists and is regular, whether it fits the text viewer, and the watch
	// baseline. Each separate Stat was another round trip before F3 answered.
	if got := f.lister.stats.Load() - before; got != 1 {
		t.Fatalf("stats before the viewer opened = %d, want 1", got)
	}
	st := f.ui.fileViewer
	if st.mode != "hex" {
		t.Fatalf("mode = %q, want hex for a file over the load limit", st.mode)
	}
	if st.watchSize != int64(len(big)) {
		t.Fatalf("watch baseline size = %d, want %d", st.watchSize, len(big))
	}
	if want := viewerHexOffsetDigits(int64(len(big))); st.hex.offsetDigits != want {
		t.Fatalf("hex offset digits = %d, want %d", st.hex.offsetDigits, want)
	}
}

func TestStartFileViewerRemoteMissingSymlinkTargetShowsPaneNotice(t *testing.T) {
	link := remoteOpenEntry("/dangling")
	link.IsSymlink = true
	link.LinkTarget = "/nowhere"
	f := newRemoteOpenFixture(t, nil, nil, link)
	refs := f.connRefs()

	f.ui.startFileViewer(0, f.gtx.Now)
	want := viewerSymlinkTargetMissingNotice("/nowhere")
	f.openFrames(t, "the pane notice", func() bool { return f.pane.noticeText == want })
	if f.ui.fileViewer != nil {
		t.Fatal("a viewer opened for a dangling link")
	}
	if got := f.connRefs(); got != refs {
		t.Fatalf("connection refs = %d, want %d: the refused open kept its session", got, refs)
	}
}

func TestStartFileViewerRemoteMissingFileShowsPaneNotice(t *testing.T) {
	f := newRemoteOpenFixture(t, nil, nil, remoteOpenEntry("/gone.txt"))

	f.ui.startFileViewer(0, f.gtx.Now)
	f.openFrames(t, "the pane notice", func() bool { return strings.HasPrefix(f.pane.noticeText, "open failed: ") })
	if f.ui.fileViewer != nil {
		t.Fatal("a viewer opened for a missing file")
	}
}

func TestStartFileViewerRemoteLaterOpenReplacesPendingOne(t *testing.T) {
	f := newRemoteOpenFixture(t, nil, map[string][]byte{
		"/a.txt": []byte("a\n"),
		"/b.txt": []byte("b\n"),
	}, remoteOpenEntry("/a.txt"), remoteOpenEntry("/b.txt"))
	refs := f.connRefs()

	f.lister.hold()
	f.selectPath("/a.txt")
	f.ui.startFileViewer(0, f.gtx.Now)
	f.selectPath("/b.txt")
	f.ui.startFileViewer(0, f.gtx.Now)
	f.lister.release()

	f.openFrames(t, "the viewer to open", func() bool { return f.ui.fileViewer != nil })
	deadline := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(deadline) { // let the first probe's answer land too
		f.ui.pumpFileViewerOpen(f.gtx)
		time.Sleep(time.Millisecond)
	}
	if got := f.ui.fileViewer.path; got != "/b.txt" {
		t.Fatalf("viewer path = %q, want the later open /b.txt", got)
	}
	if got := f.connRefs(); got != refs+1 {
		t.Fatalf("connection refs = %d, want %d: only the open viewer should hold a session", got, refs+1)
	}
}

func TestStartFileViewerRemoteDroppedWhenPaneLeavesServer(t *testing.T) {
	f := newRemoteOpenFixture(t, nil, map[string][]byte{"/remote.txt": []byte("hello\n")}, remoteOpenEntry("/remote.txt"))
	conn := f.pane.remote.conn

	f.lister.hold()
	f.ui.startFileViewer(0, f.gtx.Now)
	f.pane.remote.close() // as a disconnect does
	f.pane.remote = nil
	f.lister.release()

	deadline := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) {
		f.gtx.Now = f.gtx.Now.Add(16 * time.Millisecond)
		f.ui.pumpFileViewerOpen(f.gtx)
		time.Sleep(time.Millisecond)
	}
	if f.ui.fileViewer != nil {
		t.Fatal("a viewer opened for a server the pane has left")
	}
	conn.mu.Lock()
	refs := conn.refs
	conn.mu.Unlock()
	if refs != 0 {
		t.Fatalf("connection refs = %d, want 0 once the pane and the dropped open let go", refs)
	}
}
