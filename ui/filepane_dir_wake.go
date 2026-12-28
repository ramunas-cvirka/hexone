// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"os"
	"time"

	"hexone/filesys"
)

// filePaneDirStamp is what a folder looked like when it was last read.
type filePaneDirStamp struct {
	dir     string
	modTime time.Time
	size    int64
	errText string
}

func readFilePaneDirStamp(dir string) filePaneDirStamp {
	stamp := filePaneDirStamp{dir: dir}
	info, err := os.Stat(dir)
	if err != nil {
		stamp.errText = err.Error()
		return stamp
	}
	stamp.modTime, stamp.size = info.ModTime(), info.Size()
	return stamp
}

func (s filePaneDirStamp) equal(other filePaneDirStamp) bool {
	return s.dir == other.dir && s.size == other.size && s.errText == other.errText && s.modTime.Equal(other.modTime)
}

// filePaneFileStamp is what the listing says about the selected file. The zero
// value stands for a selection that is not watched and never counts as changed.
type filePaneFileStamp struct {
	path    string
	modTime time.Time
	size    int64
}

func (s filePaneFileStamp) changed() bool {
	if s.path == "" {
		return false
	}
	info, err := os.Lstat(s.path)
	return err != nil || s.size != info.Size() || !s.modTime.Equal(info.ModTime())
}

func (s filePaneFileStamp) equal(other filePaneFileStamp) bool {
	return s.path == other.path && s.size == other.size && s.modTime.Equal(other.modTime)
}

func (p *filePaneState) selectedLocalFileStamp() filePaneFileStamp {
	if p == nil || p.remoteConnected() || p.archiveBrowsing() {
		return filePaneFileStamp{}
	}
	entry := p.selectedEntry()
	if entry == nil || entry.Kind == filesys.EntryDir || entry.Kind == filesys.EntryParent {
		return filePaneFileStamp{}
	}
	return filePaneFileStamp{path: entry.Path, modTime: entry.ModTime, size: entry.SizeBytes}
}

// filePaneDirProbe is one pane's last known state, watched by a diskWaker.
type filePaneDirProbe struct {
	dir  filePaneDirStamp
	file filePaneFileStamp
}

func (p filePaneDirProbe) changed() bool {
	return !p.dir.equal(readFilePaneDirStamp(p.dir.dir)) || p.file.changed()
}

func (p filePaneDirProbe) equal(other filePaneDirProbe) bool {
	return p.dir.equal(other.dir) && p.file.equal(other.file)
}
