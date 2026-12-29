// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"hexone/ui/markdown"
	"net/url"
	"path"
	"path/filepath"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget/material"
)

func viewerMarkdownPreviewActive(st *fileViewerState) bool {
	return st != nil && st.markdown.Detected && st.mode == "file" && !st.editMode &&
		!st.detectedImagePreview && !st.detectedBinaryPreview
}

func (ui *UI) markdownPage() markdown.Page {
	theme := ui.fileViewerTheme()
	return markdown.Page{
		Background: theme.PanelBg, Text: theme.Text, Muted: theme.Muted, Heading: theme.HeaderText,
		Accent: theme.StatusAccent, Selection: theme.Selection,
		Track: theme.ScrollTrack, Thumb: theme.ScrollThumb, ThumbHover: theme.ScrollThumbHover,
		Face: ui.viewerTypeface(), CodeFace: ui.viewerMonospaceTypeface(), Size: ui.viewerTextSize(),
	}
}

func (ui *UI) layoutMarkdownPreview(th *material.Theme, gtx layout.Context, viewer *fileViewerState) layout.Dimensions {
	dims, events := viewer.markdown.Layout(th, gtx, ui.markdownPage())
	if events.Menu != nil {
		viewer.openContextMenu(*events.Menu, gtx.Now)
	}
	if events.Moved {
		viewer.markUserBrowsing(gtx.Now)
	}
	if events.Link != "" {
		viewer.openMarkdownLink(events.Link)
	}
	return dims
}

// openMarkdownLink opens a link in the program that the system has for it.
func (viewer *fileViewerState) openMarkdownLink(destination string) {
	destination = strings.TrimSpace(destination)
	if destination == "" {
		return
	}
	parsed, err := url.Parse(destination)
	if err != nil {
		viewer.status = "invalid Markdown link"
		return
	}
	scheme := strings.ToLower(parsed.Scheme)
	switch scheme {
	case "http", "https", "mailto":
		if err := openFileWithSystemAssociationFunc(destination); err != nil {
			viewer.status = "link open failed: " + err.Error()
		}
		return
	case "":
		if parsed.Path == "" {
			viewer.status = "document anchor: " + destination
			return
		}
		if viewer.remote != nil {
			viewer.status = "relative links from SFTP previews are not available yet"
			return
		}
		target := filepath.FromSlash(parsed.Path)
		if path.IsAbs(parsed.Path) || filepath.IsAbs(target) || !opensAsDocument(target) {
			viewer.status = "open it from the file panes: " + target
			return
		}
		if err := openFileWithSystemAssociationFunc(filepath.Join(filepath.Dir(viewer.path), target)); err != nil {
			viewer.status = "link open failed: " + err.Error()
		}
		return
	default:
		viewer.status = "blocked Markdown link scheme: " + scheme
	}
}

// opensAsDocument tells files that are safe to open from a page somebody else
// wrote from those that could be programs.
func opensAsDocument(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".txt", ".pdf", ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	}
	return false
}
