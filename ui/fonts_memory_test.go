// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	resources "hexone"
	"runtime"
	"testing"
)

// Every outline of a font is parsed when it loads, so glyphs the app can never
// show cost memory from the first frame. Full Iosevka took 42 MB per weight.
func TestBundledFontsStaySmallInMemory(t *testing.T) {
	const limit = 16 << 20
	for _, family := range resources.BundledFontFamilies() {
		for _, path := range []string{family.RegularPath, family.BoldPath} {
			before := liveHeap()
			face := parseBundledFace(path)
			if got := int64(liveHeap()) - int64(before); got > limit {
				t.Errorf("%s takes %d MB, want at most %d MB", path, got>>20, limit>>20)
			}
			runtime.KeepAlive(face)
		}
	}
}
