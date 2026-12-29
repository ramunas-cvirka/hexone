// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import "time"

// How long the small movements take.
const (
	HoverDuration = 120 * time.Millisecond
	PulseDuration = 140 * time.Millisecond
	SlideDuration = 260 * time.Millisecond
)

// Anim fades the hover and the click of a group of controls, each known by a
// key. Its zero value is ready to use.
type Anim struct {
	hoverKey  string
	hoverPrev string
	hoverAt   time.Time
	pulseKey  string
	pulseSet  bool
	pulseAt   time.Time
}

// SetHover says which control the pointer is over, or "" for none.
func (a *Anim) SetHover(key string, now time.Time) {
	if a == nil || a.hoverKey == key {
		return
	}
	a.hoverPrev, a.hoverKey, a.hoverAt = a.hoverKey, key, now
}

// Hover returns how strongly to show the hover of key, from 0 to 1, and
// whether that is still changing.
func (a *Anim) Hover(now time.Time, key string) (float32, bool) {
	if a == nil || key == "" {
		return 0, false
	}
	settled := func() float32 {
		if a.hoverKey == key {
			return 1
		}
		return 0
	}
	if a.hoverAt.IsZero() || a.hoverPrev == a.hoverKey {
		return settled(), false
	}
	elapsed := now.Sub(a.hoverAt)
	if elapsed >= HoverDuration {
		a.hoverPrev, a.hoverAt = "", time.Time{}
		return settled(), false
	}
	t := min(max(float32(elapsed)/float32(HoverDuration), 0), 1)
	switch key {
	case a.hoverKey:
		return t, true
	case a.hoverPrev:
		return 1 - t, true
	}
	return 0, true
}

// SetPulse starts the flash that answers a click on key.
func (a *Anim) SetPulse(key string, now time.Time) {
	if a == nil {
		return
	}
	a.pulseKey, a.pulseSet, a.pulseAt = key, true, now
}

// Pulse returns how strong the flash of key still is, from 1 down to 0, and
// whether that is still changing.
func (a *Anim) Pulse(now time.Time, key string) (float32, bool) {
	if a == nil || !a.pulseSet || a.pulseKey != key || a.pulseAt.IsZero() {
		return 0, false
	}
	elapsed := now.Sub(a.pulseAt)
	if elapsed >= PulseDuration {
		a.pulseKey, a.pulseSet, a.pulseAt = "", false, time.Time{}
		return 0, false
	}
	return 1 - min(max(float32(elapsed)/float32(PulseDuration), 0), 1), true
}
