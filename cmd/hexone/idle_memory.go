// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"runtime/debug"
	"sync/atomic"
	"time"
)

const (
	idleMemoryDelay = 5 * time.Second
	// A release runs a full collection, about 15 ms of CPU, so space them out.
	idleMemoryInterval = 20 * time.Second
)

// idleMemoryReleaser hands freed memory back to the system once no frame has
// been drawn for a while. An idle Go program otherwise keeps it for minutes,
// so closing a large file, or just starting, would seem to leave it in use.
type idleMemoryReleaser struct {
	delay    time.Duration // how long the window must be still
	interval time.Duration // least time between releases
	release  func()

	timer    *time.Timer
	earliest atomic.Int64 // Unix nanoseconds before which not to release again
}

func newIdleMemoryReleaser() *idleMemoryReleaser {
	return &idleMemoryReleaser{delay: idleMemoryDelay, interval: idleMemoryInterval, release: debug.FreeOSMemory}
}

func (r *idleMemoryReleaser) frameDrawn() {
	wait := max(r.delay, time.Until(time.Unix(0, r.earliest.Load())))
	if r.timer != nil {
		r.timer.Reset(wait)
		return
	}
	r.timer = time.AfterFunc(wait, func() {
		r.earliest.Store(time.Now().Add(r.interval).UnixNano())
		r.release()
	})
}
