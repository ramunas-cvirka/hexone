// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"slices"
	"sync"
	"time"
)

// diskProbe is the last known state of something on disk, copied so that it can
// be compared with the disk off the UI thread.
type diskProbe[P any] interface {
	changed() bool
	equal(P) bool
}

// diskWaker looks at the disk between frames and asks for a frame only when a
// probe changed; that frame then does its own check and reloads. Scheduling a
// frame for every look would keep an idle window drawing, which costs CPU and
// keeps the graphics driver's memory in use.
type diskWaker[P diskProbe[P]] struct {
	mu       sync.Mutex
	probes   []P
	interval time.Duration
	wake     func()
	timer    *time.Timer
	looking  bool
}

// watch replaces what is watched. The first look is at due, the next ones
// follow at interval.
func (w *diskWaker[P]) watch(probes []P, due time.Time, interval time.Duration, wake func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !slices.EqualFunc(w.probes, probes, P.equal) {
		w.probes = slices.Clone(probes)
	}
	w.interval, w.wake = interval, wake
	if w.timer == nil {
		w.timer = time.AfterFunc(time.Until(due), w.look)
	} else {
		w.timer.Reset(time.Until(due))
	}
}

func (w *diskWaker[P]) stop() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.probes = nil
	if w.timer != nil {
		w.timer.Stop()
	}
}

// look runs on the timer's goroutine. A file on a dead network drive can block
// it for long, so a second look never starts meanwhile.
func (w *diskWaker[P]) look() {
	w.mu.Lock()
	probes, wake := w.probes, w.wake
	if w.looking || len(probes) == 0 {
		w.mu.Unlock()
		return
	}
	w.looking = true
	w.mu.Unlock()

	changed := slices.ContainsFunc(probes, P.changed)

	w.mu.Lock()
	w.looking = false
	watching := len(w.probes) > 0
	if watching {
		w.timer.Reset(w.interval)
	}
	w.mu.Unlock()
	if changed && watching {
		wake()
	}
}
