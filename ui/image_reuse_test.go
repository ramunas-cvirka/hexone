// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"image"
	"reflect"
	"testing"

	"gioui.org/op"
)

// drawnImageHandles returns the identities Gio caches the drawn images under.
// An image with a new identity is uploaded to the graphics card again.
func drawnImageHandles(ops *op.Ops) []*int {
	refs := reflect.ValueOf(&ops.Internal).Elem().FieldByName("refs")
	var handles []*int
	for i := range refs.Len() {
		if ref := refs.Index(i).Elem(); ref.Type() == reflect.TypeFor[*int]() {
			handles = append(handles, (*int)(ref.UnsafePointer()))
		}
	}
	return handles
}

func assertImageIsReused(t *testing.T, paint func(ops *op.Ops)) {
	t.Helper()
	var first, second op.Ops
	paint(&first)
	paint(&second)
	a, b := drawnImageHandles(&first), drawnImageHandles(&second)
	if len(a) != 1 || len(b) != 1 {
		t.Fatalf("frames drew %d and %d images, want 1 each", len(a), len(b))
	}
	if a[0] != b[0] {
		t.Fatal("the second frame uploads the same image again")
	}
}

// A page at full width is about 40 MB, and an open PDF draws several.
func TestPDFPageIsUploadedOnce(t *testing.T) {
	st := &fileViewerState{pdfDoc: *testPDFDocView(1, 100, 200, image.Rect(0, 0, 100, 200))}
	st.pdfDoc.storeRender(0, pdfDocPageRender{img: image.NewRGBA(image.Rect(0, 0, 100, 200)), width: 100})
	ui := NewUI(nil)
	assertImageIsReused(t, func(ops *op.Ops) {
		gtx := testPathLayoutContext()
		gtx.Ops = ops
		ui.paintPDFDocPages(gtx, st)
	})
}

func TestImagePreviewIsUploadedOnce(t *testing.T) {
	st := &fileViewerState{imagePreview: image.NewRGBA(image.Rect(0, 0, 100, 200))}
	st.imageView.viewportRect = image.Rect(0, 0, 100, 200)
	st.imageView.zoom, st.imageView.zoomReady = 1, true
	ui := NewUI(nil)
	draw := func(ops *op.Ops) {
		gtx := testPathLayoutContext()
		gtx.Ops = ops
		ui.paintImagePreview(gtx, st)
	}
	assertImageIsReused(t, draw)

	var before, after op.Ops
	draw(&before)
	st.imagePreview = image.NewRGBA(image.Rect(0, 0, 100, 200))
	draw(&after)
	if drawnImageHandles(&before)[0] == drawnImageHandles(&after)[0] {
		t.Fatal("a new image is drawn as the old one")
	}
}
