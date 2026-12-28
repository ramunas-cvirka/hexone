// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"testing"
	"time"
)

func heapHeldFromSystem() uint64 {
	samples := []metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/memory/classes/heap/unused:bytes"},
		{Name: "/memory/classes/heap/free:bytes"},
	}
	metrics.Read(samples)
	return samples[0].Value.Uint64() + samples[1].Value.Uint64() + samples[2].Value.Uint64()
}

func TestIdleMemoryGoesBackToTheSystem(t *testing.T) {
	debug.FreeOSMemory()
	before := heapHeldFromSystem()
	garbage := make([]byte, 200<<20)
	for i := 0; i < len(garbage); i += 4096 {
		garbage[i] = 1
	}
	runtime.KeepAlive(garbage)
	garbage = nil

	r := newIdleMemoryReleaser()
	r.delay = 50 * time.Millisecond
	r.frameDrawn()
	const limit = 32 << 20
	deadline := time.Now().Add(5 * time.Second)
	for heapHeldFromSystem() > before+limit {
		if time.Now().After(deadline) {
			t.Fatalf("idle app still holds %d MB of freed memory", (heapHeldFromSystem()-before)>>20)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestIdleMemoryWaitsForStillWindow(t *testing.T) {
	released := make(chan struct{}, 8)
	r := idleMemoryReleaser{delay: 150 * time.Millisecond, release: func() { released <- struct{}{} }}
	for start := time.Now(); time.Since(start) < 450*time.Millisecond; time.Sleep(10 * time.Millisecond) {
		r.frameDrawn()
	}
	select {
	case <-released:
		t.Fatal("released memory while frames were being drawn")
	default:
	}
	select {
	case <-released:
	case <-time.After(5 * time.Second):
		t.Fatal("never released after the window went still")
	}
}

func TestIdleMemorySpacesReleasesOut(t *testing.T) {
	released := make(chan time.Time, 8)
	r := idleMemoryReleaser{
		delay:    10 * time.Millisecond,
		interval: 300 * time.Millisecond,
		release:  func() { released <- time.Now() },
	}
	r.frameDrawn()
	first := <-released
	r.frameDrawn()
	select {
	case second := <-released:
		if gap := second.Sub(first); gap < 290*time.Millisecond {
			t.Fatalf("second release came %v after the first, want at least 300ms", gap)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the postponed release never came")
	}
}
