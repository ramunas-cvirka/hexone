// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"path/filepath"
	"testing"
)

func TestMarkdownLinksOpenPagesAndDocumentsOnly(t *testing.T) {
	opened := ""
	old := openFileWithSystemAssociationFunc
	openFileWithSystemAssociationFunc = func(target string) error { opened = target; return nil }
	t.Cleanup(func() { openFileWithSystemAssociationFunc = old })

	dir := t.TempDir()
	for link, want := range map[string]string{
		"https://example.test/a?b=c":  "https://example.test/a?b=c",
		"mailto:someone@example.test": "mailto:someone@example.test",
		"docs/guide.md":               filepath.Join(dir, "docs", "guide.md"),
		"../Manual.PDF#page=2":        filepath.Join(filepath.Dir(dir), "Manual.PDF"),
		"setup.command":               "",
		"run.sh":                      "",
		"tool":                        "",
		"Some.app":                    "",
		"/etc/readme.md":              "",
		"file:///tmp/readme.md":       "",
		"javascript:alert(1)":         "",
		"#section":                    "",
	} {
		opened = ""
		viewer := &fileViewerState{path: filepath.Join(dir, "README.md")}
		viewer.openMarkdownLink(link)
		if opened != want {
			t.Errorf("%s opens %q, want %q", link, opened, want)
		}
		if want == "" && viewer.status == "" {
			t.Errorf("%s: nothing says why it does not open", link)
		}
	}
}
