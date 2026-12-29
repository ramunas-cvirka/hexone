// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

//go:build showcaseverify

package ui

import (
	"context"
	"hexone/filesys"
	"hexone/fm"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// themeCaptureConfig builds the configuration that the captured screens use.
// THEME_CAPTURE names a theme; empty keeps the default one.
func themeCaptureConfig(t *testing.T) *fm.Config {
	t.Helper()
	cfg := fm.DefaultConfig()
	cfg.SetTheme(os.Getenv("THEME_CAPTURE"))
	return cfg
}

// TestHeadlessThemeCaptures draws every dialog and every main screen, so that a
// change to shared colours or to the design kit can be compared picture by
// picture. SHOWCASE_OUT names the output folder.
func TestHeadlessThemeCaptures(t *testing.T) {
	outDir := os.Getenv("SHOWCASE_OUT")
	if outDir == "" {
		outDir = t.TempDir()
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	work := t.TempDir()
	source := "// Greeter says hello.\npackage main\n\nimport \"fmt\"\n\ntype Greeter struct{ name string }\n\nfunc (g Greeter) Hello(times int) string {\n\tconst greeting = \"hello\"\n\tfor i := 0; i < times; i++ {\n\t\tfmt.Printf(\"%s, %s %d\\n\", greeting, g.name, 0x1F)\n\t}\n\treturn greeting\n}\n"
	for _, name := range []string{"alpha.log", "beta.log", "gamma.log"} {
		if err := os.WriteFile(filepath.Join(work, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	workPane := func(ui *UI) {
		pane := ui.filePanes[0]
		listing := filesys.Listing{Dir: work}
		for _, name := range []string{"alpha.log", "beta.log", "gamma.log"} {
			listing.Entries = append(listing.Entries, filesys.Entry{
				Name: name, DisplayName: name, Path: filepath.Join(work, name),
				PermText: "rw-r--r--", SizeText: "1.2 KB", DateText: "Jul 27 10:35",
			})
		}
		pane.dir = work
		pane.applyListing(listing, listing.Entries[0].Path, "", 0)
	}
	now := time.Date(2026, 7, 13, 10, 20, 0, 0, time.UTC)

	screens := []struct {
		name  string
		setup func(ui *UI)
	}{
		{"panes", func(ui *UI) { ui.filePanes[0].replaceMarkedRows([]int{3, 4, 5}) }},
		{"panes-menu", func(ui *UI) {
			ui.openFilePaneContextMenu(0, 4, image.Pt(420, 300), time.Now().Add(-time.Second))
		}},
		{"analyzer", func(ui *UI) {
			ui.Tabs.Value = "tab2"
			ui.analyzer.SetHex("78 78 1F 12 0B 08 1D 11 2E 10 CC 02 7A C7 EB 0C 46 58 49 00 14 8F 01 CC 00 28 7D 00 1F B8 00 03 80 81 0D 0A")
		}},
		{"http", func(ui *UI) {
			ui.httpCollectionsPath = filepath.Join(t.TempDir(), "hexone-http.yaml")
			ui.Tabs.Value = "tab3"
			ui.httpTool().OpenRequest(0, 0, 1)
		}},
		{"copy", func(ui *UI) {
			_, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			ui.fileCopy = &fileCopyState{
				op:      fileCopyOpCopy,
				sources: []fileCopySource{{Path: "/srv/data/logs", Name: "logs"}, {Path: "/srv/data/archive", Name: "archive"}},
				srcPath: "/srv/data/logs", dstPath: "/srv/backup", dstRaw: "/srv/backup", running: true,
				progress: filesys.CopyProgress{
					Streaming: true, FilesDiscovered: 8492, FilesCopied: 1248, BytesDone: 84 << 20,
					CurrentBytesDone: 8 << 10, CurrentBytesTotal: 24 << 10,
					CurrentPath: "/srv/data/archive/2026/07/13/app.log", CurrentRootPath: "/srv/data/archive",
				},
				progressCh: make(chan filesys.CopyProgress), doneCh: make(chan error), cancelFunc: cancel, startedAt: time.Now(),
				srcEndpoint: copyEndpoint{dir: "/srv/data"}, dstEndpoint: copyEndpoint{dir: "/srv/backup"},
			}
			ui.fileCopy.dstEdit.SetText("/srv/backup")
		}},
		{"copy-overwrite", func(ui *UI) {
			ui.fileCopy = &fileCopyState{
				op:      fileCopyOpCopy,
				sources: []fileCopySource{{Path: "/srv/data/vendor", Name: "vendor"}},
				srcPath: "/srv/data/vendor", dstPath: "/srv/backup/vendor", dstRaw: "/srv/backup/vendor",
				srcInfo:     fileCopyPathInfo{Path: "/srv/data/vendor", Exists: true, IsDir: true, ModTime: now},
				dstInfo:     fileCopyPathInfo{Path: "/srv/backup/vendor", Exists: true, IsDir: true, ModTime: now.Add(-time.Hour)},
				srcEndpoint: copyEndpoint{dir: "/srv/data"}, dstEndpoint: copyEndpoint{dir: "/srv/backup"},
				focus: fileCopyDialogFocusDestination,
			}
			ui.fileCopy.dstEdit.SetText("/srv/backup/vendor")
		}},
		{"move", func(ui *UI) {
			ui.fileMove = &fileMoveState{
				sources: []fileMoveSource{{Path: "/srv/data/logs", Name: "logs"}, {Path: "/srv/data/archive", Name: "archive"}},
				srcPath: "/srv/data/logs", dstPath: "/srv/backup", endpoint: copyEndpoint{dir: "/srv/data"},
				focus: fileMoveDialogFocusDestination, lastErr: "destination is not writable",
			}
			ui.fileMove.dstEdit.SetText("/srv/backup")
		}},
		{"create", func(ui *UI) {
			ui.fileCreate = &fileCreateState{
				baseDir: "/srv/data/releases", kind: fileCreateKindFolder,
				targetPath: "/srv/data/releases/2026-07-13", focus: fileCreateDialogFocusName, kindFocus: fileCreateKindFolder,
			}
			ui.fileCreate.nameEdit.SetText("2026-07-13")
		}},
		{"delete", func(ui *UI) {
			ui.fileDelete = &fileDeleteState{
				targets:    []fileDeleteTarget{{Path: "/srv/data/logs", Name: "logs"}, {Path: "/srv/data/archive", Name: "archive"}},
				targetPath: "/srv/data/logs", targetName: "logs",
				targetInfo: fileCopyPathInfo{Path: "/srv/data/logs", Exists: true, IsDir: true}, actionFocus: fileDeleteDialogActionConfirm,
			}
		}},
		{"permissions", func(ui *UI) {
			workPane(ui)
			if !ui.startFilePermDialog(0, 0, time.Now()) {
				t.Fatal("permissions dialog did not open")
			}
		}},
		{"rename", func(ui *UI) {
			workPane(ui)
			ui.filePanes[0].replaceMarkedRows([]int{0, 1, 2})
			if !ui.startMultiRename(0, time.Now()) {
				t.Fatal("rename dialog did not open")
			}
		}},
		{"extract-conflict", func(ui *UI) {
			ui.archiveExtract = &archiveExtractState{
				archivePath: "/srv/data/release.zip", dstDir: "/srv/data", totalEntries: 12, startedAt: time.Now(),
				doneCh: make(chan archiveExtractDone), progressCh: make(chan filesys.CopyProgress),
				conflictReqCh: make(chan archiveExtractConflict), conflictRespCh: make(chan archiveExtractConflictDecision, 1),
				conflict: &archiveExtractConflict{dstPath: "/srv/data/README.md", displayPath: "README.md"},
			}
		}},
		{"commands", func(ui *UI) { ui.openCustomCommandEditor(0) }},
		{"ssh", func(ui *UI) { ui.openSSHModal() }},
		{"help", func(ui *UI) { ui.openHelpModal() }},
		{"viewer-text", func(ui *UI) { openCaptureViewer(ui, "main.go", source) }},
		{"viewer-discard", func(ui *UI) {
			openCaptureViewer(ui, "main.go", source)
			ui.openFileViewerModeSwitchPrompt(ui.fileViewer, "hex", false)
		}},
	}
	for _, tab := range []string{"general", "fonts", "terminal", "associations", "viewer", "colors", "config"} {
		screens = append(screens, struct {
			name  string
			setup func(ui *UI)
		}{"settings-" + tab, func(ui *UI) {
			ui.openSettingsModal()
			ui.settingsModal.activeTab = tab
		}})
	}

	for _, screen := range screens {
		t.Run(screen.name, func(t *testing.T) {
			ui := showcaseFileManagerUI(themeCaptureConfig(t))
			screen.setup(ui)
			renderShowcase(t, ui.NewTheme(), ui, filepath.Join(outDir, screen.name+".png"))
		})
	}
	t.Run("viewer-hex", func(t *testing.T) {
		hex := showcaseHexEditorUI(themeCaptureConfig(t))
		renderShowcase(t, hex.NewTheme(), hex, filepath.Join(outDir, "viewer-hex.png"))
	})
	t.Run("terminal", func(t *testing.T) {
		ui := showcaseTerminalUI(t, themeCaptureConfig(t))
		th := ui.NewTheme()
		renderShowcase(t, th, ui, filepath.Join(outDir, "terminal.png"))
		ui.openTerminalSnippetEditor()
		renderShowcase(t, th, ui, filepath.Join(outDir, "snippet.png"))
	})
}

func openCaptureViewer(ui *UI, name, content string) {
	st := &fileViewerState{
		mode: "file", path: "/srv/src/" + name, name: name,
		content: sanitizeViewerContent(content), editBaselineText: content, editableContent: content,
	}
	st.stream.SetContent(st.content)
	ui.fileViewer = st
	ui.applyFileViewerViewSyntax(st)
}
