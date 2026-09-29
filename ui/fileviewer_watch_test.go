// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"image"
	"io/fs"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/pkg/sftp"
)

// gatedStatSFTPLister holds SFTP Stat requests until released, standing in for
// a remote server with a slow round trip.
type gatedStatSFTPLister struct {
	sftp.FileLister
	mu    sync.Mutex
	gate  chan struct{}
	stats atomic.Int32
}

func (l *gatedStatSFTPLister) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	if r.Method == "Stat" {
		l.stats.Add(1)
		l.mu.Lock()
		gate := l.gate
		l.mu.Unlock()
		if gate != nil {
			<-gate
		}
	}
	return l.FileLister.Filelist(r)
}

func (l *gatedStatSFTPLister) hold() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.gate == nil {
		l.gate = make(chan struct{})
	}
}

func (l *gatedStatSFTPLister) release() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.gate != nil {
		close(l.gate)
		l.gate = nil
	}
}

type remoteWatchFixture struct {
	ui     *UI
	st     *fileViewerState
	client *sftp.Client
	lister *gatedStatSFTPLister
	gtx    layout.Context
}

func newRemoteWatchFixture(t *testing.T, mode, content string) *remoteWatchFixture {
	t.Helper()
	handlers := sftp.InMemHandler()
	lister := &gatedStatSFTPLister{FileLister: handlers.FileList}
	handlers.FileList = lister
	client := newTestSFTPClient(t, handlers)
	writeRemoteWatchFile(t, client, content)

	st := &fileViewerState{
		path:     "/watched.log",
		name:     "watched.log",
		mode:     mode,
		remote:   &paneSSHSession{conn: newSharedSSHConn(sshClientBundle{sftp: client})},
		resultCh: make(chan fileViewerResult, 4),
		hex:      newHexViewerState(),
	}
	st.captureWatchState()
	if !st.watchExists || st.watchSize != int64(len(content)) {
		t.Fatalf("baseline = exists %v size %d, want size %d", st.watchExists, st.watchSize, len(content))
	}
	f := &remoteWatchFixture{
		ui:     &UI{fileViewer: st},
		st:     st,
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
		if st.loadCancel != nil {
			st.loadCancel()
		}
	})
	return f
}

func writeRemoteWatchFile(t *testing.T, client *sftp.Client, content string) {
	t.Helper()
	file, err := client.OpenFile("/watched.log", os.O_CREATE|os.O_WRONLY|os.O_TRUNC)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := file.Write([]byte(content)); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// frameReturns runs fn as a frame would and reports whether it came back
// while the remote stat is still being held.
func frameReturns(fn func()) bool {
	done := make(chan struct{})
	go func() {
		fn()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(500 * time.Millisecond):
		return false
	}
}

// watchFrame advances the clock one watch interval and runs the watch part of
// a viewer frame.
func (f *remoteWatchFixture) watchFrame() {
	f.gtx.Now = f.gtx.Now.Add(600 * time.Millisecond)
	f.ui.pumpFileViewerState(f.gtx)
	f.ui.scheduleFileViewerWatch(f.gtx)
}

func (f *remoteWatchFixture) framesUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		f.watchFrame()
		time.Sleep(5 * time.Millisecond)
	}
}

// pumpUntil drains worker results without scheduling new checks, so cond is
// not raced by a check the wait itself started.
func (f *remoteWatchFixture) pumpUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		f.ui.pumpFileViewerState(f.gtx)
		time.Sleep(time.Millisecond)
	}
}

func waitForCount(t *testing.T, what string, count *atomic.Int32, want int32) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for count.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestFileViewerWatchCheckDoesNotBlockFrameOnRemoteStat(t *testing.T) {
	f := newRemoteWatchFixture(t, "file", "one\n")
	f.watchFrame() // arms the first check
	before := f.lister.stats.Load()

	f.lister.hold()
	if !frameReturns(f.watchFrame) {
		t.Fatal("the watch check blocked the frame on an SFTP stat round trip")
	}
	waitForCount(t, "the check to reach the server", &f.lister.stats, before+1)
	if !frameReturns(f.watchFrame) {
		t.Fatal("a second frame blocked while the first stat was outstanding")
	}
	if got := f.lister.stats.Load() - before; got != 1 {
		t.Fatalf("stats issued while one was outstanding = %d, want 1", got)
	}

	f.lister.release()
	f.pumpUntil(t, "the held stat to be pumped", func() bool { return !f.st.watchInFlight })
	if f.st.loading {
		t.Fatal("an unchanged file started a reload")
	}
}

func TestFileViewerWatchReloadsWhenRemoteFileChanges(t *testing.T) {
	f := newRemoteWatchFixture(t, "file", "one\n")
	f.watchFrame()
	seq := f.st.seq

	writeRemoteWatchFile(t, f.client, "one\ntwo\n")
	f.framesUntil(t, "the change to start a reload", func() bool { return f.st.seq != seq })
	if !f.st.loading {
		t.Fatal("reload did not start")
	}
	if f.st.watchSize != int64(len("one\ntwo\n")) {
		t.Fatalf("watch baseline size = %d, want %d", f.st.watchSize, len("one\ntwo\n"))
	}
}

func TestHexViewerChunkDoesNotStatOnFrame(t *testing.T) {
	f := newRemoteWatchFixture(t, "hex", "0123456789")
	f.st.hex.resultCh <- fileViewerHexResult{seq: f.st.seq, start: 0, size: 10, data: []byte("0123456789")}

	f.lister.hold()
	if !frameReturns(func() { f.ui.pumpFileViewerState(f.gtx) }) {
		t.Fatal("applying a hex chunk blocked the frame on an SFTP stat round trip")
	}
	f.lister.release()
	f.pumpUntil(t, "the baseline refresh to land", func() bool { return !f.st.watchInFlight })
	if f.st.watchSize != 10 {
		t.Fatalf("watch baseline size = %d, want 10", f.st.watchSize)
	}
}

type watchTestFileInfo struct{ size int64 }

func (i watchTestFileInfo) Name() string       { return "watched.log" }
func (i watchTestFileInfo) Size() int64        { return i.size }
func (i watchTestFileInfo) Mode() fs.FileMode  { return 0o644 }
func (i watchTestFileInfo) ModTime() time.Time { return time.Unix(1_700_000_000, 0) }
func (i watchTestFileInfo) IsDir() bool        { return false }
func (i watchTestFileInfo) Sys() any           { return nil }

func TestFileViewerWatchBaselineDiscardsOlderCheck(t *testing.T) {
	// A check that was already in flight when a save or load refreshed the
	// baseline saw the file as it was before. Letting it land would compare
	// old against new, report a change, and reload a file nobody touched.
	checkHeld := make(chan struct{})
	checkRelease := make(chan struct{})
	var releaseOnce sync.Once
	releaseCheck := func() { releaseOnce.Do(func() { close(checkRelease) }) }
	var calls atomic.Int32
	restore := statViewerWatchTargetFunc
	statViewerWatchTargetFunc = func(viewerWatchTarget) (os.FileInfo, error) {
		if calls.Add(1) == 1 {
			close(checkHeld)
			<-checkRelease
			return watchTestFileInfo{size: 4}, nil
		}
		return watchTestFileInfo{size: 8}, nil
	}
	t.Cleanup(func() {
		releaseCheck()
		statViewerWatchTargetFunc = restore
	})

	st := &fileViewerState{
		path:         "/watched.log",
		mode:         "file",
		resultCh:     make(chan fileViewerResult, 4),
		watchExists:  true,
		watchSize:    4,
		watchModTime: time.Unix(1_700_000_000, 0),
	}
	f := &remoteWatchFixture{
		ui: &UI{fileViewer: st},
		st: st,
		gtx: layout.Context{
			Ops:    new(op.Ops),
			Source: new(input.Router).Source(),
			Now:    time.Now(),
		},
	}
	f.watchFrame() // arms
	f.watchFrame() // starts the check, held in the stat
	select {
	case <-checkHeld:
	case <-time.After(2 * time.Second):
		t.Fatal("the watch check never reached its stat")
	}

	f.ui.refreshFileViewerWatchBaseline(st) // as after a save
	f.pumpUntil(t, "the refreshed baseline", func() bool { return st.watchSize == 8 })

	stale := st.watchCh
	releaseCheck()
	deadline := time.Now().Add(2 * time.Second)
	for len(stale) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(stale) == 0 {
		t.Fatal("the stale check never answered")
	}
	f.ui.pumpFileViewerState(f.gtx)
	if st.watchSize != 8 {
		t.Fatalf("stale check overwrote the baseline: size = %d, want 8", st.watchSize)
	}
	if st.loading {
		t.Fatal("stale check started a reload")
	}
}
