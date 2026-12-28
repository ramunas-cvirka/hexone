// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

//go:build pdfium

package ui

import (
	"bytes"
	"errors"
	"fmt"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero/experimental"
)

// testPDFWithText builds a single-page 200x100pt PDF drawing "Hello" at
// baseline (10, 50) in Helvetica 12.
func testPDFWithText() []byte {
	return testPDFWithTextPage("")
}

// testPDFWithTextPage is testPDFWithText with extra page dictionary entries
// (e.g. "/CropBox [...]" or "/Rotate 90") spliced into the page object.
func testPDFWithTextPage(pageExtra string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := []int{0}
	writeObject := func(n int, body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, body)
	}
	content := "BT /F1 12 Tf 10 50 Td (Hello) Tj ET"
	writeObject(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObject(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	writeObject(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] "+pageExtra+" /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>")
	writeObject(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	writeObject(5, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))

	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n", len(offsets))
	b.WriteString("0000000000 65535 f \n")
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	return b.Bytes()
}

// testPDFWithLinks builds a two-page 200x100pt PDF whose first page has two
// link annotations: an internal GoTo link over [10 40 100 60] targeting page
// two, and an external URI link.
func testPDFWithLinks() []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := []int{0}
	writeObject := func(n int, body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, body)
	}
	writeObject(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObject(2, "<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>")
	writeObject(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Annots [5 0 R 6 0 R] >>")
	writeObject(4, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] >>")
	writeObject(5, "<< /Type /Annot /Subtype /Link /Rect [10 40 100 60] /Border [0 0 0] /Dest [4 0 R /XYZ null null null] >>")
	writeObject(6, "<< /Type /Annot /Subtype /Link /Rect [110 10 150 30] /Border [0 0 0] /A << /S /URI /URI (https://example.com) >> >>")

	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n", len(offsets))
	b.WriteString("0000000000 65535 f \n")
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	return b.Bytes()
}

func testPDFWithBookmarks() []byte {
	return testPDFWithOutline(
		"<< /Title (Introduction) /Parent 5 0 R /Next 7 0 R /First 8 0 R /Last 8 0 R /Count 1 /Dest [3 0 R /Fit] >>",
		"<< /Title (Details) /Parent 5 0 R /Prev 6 0 R /Dest [3 0 R /Fit] >>",
		"<< /Title (Getting Started) /Parent 6 0 R /Dest [3 0 R /Fit] >>",
	)
}

// testPDFWithOutline builds a one-page PDF whose outline is object 5. The given
// bookmarks become the objects from 6 on, and object 6 is the first of them.
func testPDFWithOutline(bookmarks ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := []int{0}
	writeObject := func(n int, body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, body)
	}
	writeObject(1, "<< /Type /Catalog /Pages 2 0 R /Outlines 5 0 R >>")
	writeObject(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	writeObject(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] >>")
	writeObject(4, "<< >>")
	writeObject(5, "<< /Type /Outlines /First 6 0 R /Last 7 0 R /Count 3 >>")
	for i, bookmark := range bookmarks {
		writeObject(6+i, bookmark)
	}

	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n", len(offsets))
	b.WriteString("0000000000 65535 f \n")
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	return b.Bytes()
}

func TestPDFiumDocInfoReturnsPageSizes(t *testing.T) {
	if !viewerPDFPreviewBackend.Available() {
		t.Skip("pdfium backend unavailable")
	}
	info, err := viewerPDFPreviewBackend.DocInfo(viewerPDFRenderRequest{Data: testPDFWithText()})
	if err != nil {
		t.Fatalf("DocInfo: %v", err)
	}
	if info.PageCount != 1 || len(info.PageSizes) != 1 {
		t.Fatalf("PageCount=%d sizes=%d want 1/1", info.PageCount, len(info.PageSizes))
	}
	if info.PageSizes[0].W != 200 || info.PageSizes[0].H != 100 {
		t.Fatalf("page size=%+v want 200x100pt", info.PageSizes[0])
	}
}

func TestPDFiumPageTextFlipsToTopLeftOrigin(t *testing.T) {
	if !viewerPDFPreviewBackend.Available() {
		t.Skip("pdfium backend unavailable")
	}
	text, err := viewerPDFPreviewBackend.PageText(viewerPDFRenderRequest{Data: testPDFWithText(), Page: 0})
	if err != nil {
		t.Fatalf("PageText: %v", err)
	}
	var got strings.Builder
	for _, ch := range text.Chars {
		got.WriteRune(ch.Rune)
	}
	if !strings.Contains(got.String(), "Hello") {
		t.Fatalf("page text=%q want to contain %q", got.String(), "Hello")
	}
	for i, ch := range text.Chars {
		if ch.Rune == '\r' || ch.Rune == '\n' {
			continue
		}
		if ch.Top >= ch.Bottom {
			t.Fatalf("char %d %q: Top=%f Bottom=%f want top-left origin (Top < Bottom)", i, ch.Rune, ch.Top, ch.Bottom)
		}
		if ch.Top < 0 || ch.Bottom > 100 {
			t.Fatalf("char %d %q: rect outside page: Top=%f Bottom=%f", i, ch.Rune, ch.Top, ch.Bottom)
		}
		// Baseline is 50pt from the bottom of a 100pt page, so glyphs sit in
		// the upper half after flipping.
		if ch.Bottom > 55 {
			t.Fatalf("char %d %q: Bottom=%f want <= 55 (upper half of the page)", i, ch.Rune, ch.Bottom)
		}
	}
}

// TestPDFiumPageTextHonorsCropBoxOrigin covers PDFs whose displayed area
// (CropBox) does not start at the user-space origin: pdfium renders and
// reports page sizes against the crop box, but char boxes stay in raw user
// space, so they must be shifted by the box origin.
func TestPDFiumPageTextHonorsCropBoxOrigin(t *testing.T) {
	if !viewerPDFPreviewBackend.Available() {
		t.Skip("pdfium backend unavailable")
	}
	// Crop is [5 40 195 90] => displayed page is 190x50pt and the "Hello"
	// baseline at user-space (10, 50) sits at display (5, 40).
	data := testPDFWithTextPage("/CropBox [5 40 195 90]")
	info, err := viewerPDFPreviewBackend.DocInfo(viewerPDFRenderRequest{Data: data})
	if err != nil {
		t.Fatalf("DocInfo: %v", err)
	}
	if info.PageSizes[0].W != 190 || info.PageSizes[0].H != 50 {
		t.Fatalf("page size=%+v want 190x50pt", info.PageSizes[0])
	}
	text, err := viewerPDFPreviewBackend.PageText(viewerPDFRenderRequest{Data: data, Page: 0})
	if err != nil {
		t.Fatalf("PageText: %v", err)
	}
	if len(text.Chars) == 0 || text.Chars[0].Rune != 'H' {
		t.Fatalf("chars=%+v want to start with 'H'", text.Chars)
	}
	for i, ch := range text.Chars {
		if ch.Rune == '\r' || ch.Rune == '\n' {
			continue
		}
		if ch.Left < 0 || ch.Right > 190 || ch.Top < 0 || ch.Bottom > 50 {
			t.Fatalf("char %d %q: box (%f,%f)-(%f,%f) outside 190x50 crop", i, ch.Rune, ch.Left, ch.Top, ch.Right, ch.Bottom)
		}
	}
	h := text.Chars[0]
	// 12pt Helvetica 'H' on baseline user y=50: display left ~= 10-5, bottom
	// ~= 90-50, top ~= bottom minus cap height (~8.6pt).
	if h.Left < 4 || h.Left > 8 {
		t.Fatalf("'H' Left=%f want ~5", h.Left)
	}
	if h.Bottom < 38 || h.Bottom > 42 {
		t.Fatalf("'H' Bottom=%f want ~40", h.Bottom)
	}
	if h.Top < 28 || h.Top > 34 {
		t.Fatalf("'H' Top=%f want ~31", h.Top)
	}
}

// TestPDFiumPageTextHonorsPageRotation covers /Rotate 90 pages: the bitmap
// is rendered rotated, so char boxes must be rotated into display space too.
func TestPDFiumPageTextHonorsPageRotation(t *testing.T) {
	if !viewerPDFPreviewBackend.Available() {
		t.Skip("pdfium backend unavailable")
	}
	data := testPDFWithTextPage("/Rotate 90")
	info, err := viewerPDFPreviewBackend.DocInfo(viewerPDFRenderRequest{Data: data})
	if err != nil {
		t.Fatalf("DocInfo: %v", err)
	}
	if info.PageSizes[0].W != 100 || info.PageSizes[0].H != 200 {
		t.Fatalf("page size=%+v want 100x200pt", info.PageSizes[0])
	}
	text, err := viewerPDFPreviewBackend.PageText(viewerPDFRenderRequest{Data: data, Page: 0})
	if err != nil {
		t.Fatalf("PageText: %v", err)
	}
	if len(text.Chars) == 0 || text.Chars[0].Rune != 'H' {
		t.Fatalf("chars=%+v want to start with 'H'", text.Chars)
	}
	for i, ch := range text.Chars {
		if ch.Rune == '\r' || ch.Rune == '\n' {
			continue
		}
		if ch.Left < 0 || ch.Right > 100 || ch.Top < 0 || ch.Bottom > 200 {
			t.Fatalf("char %d %q: box (%f,%f)-(%f,%f) outside rotated 100x200 page", i, ch.Rune, ch.Left, ch.Top, ch.Right, ch.Bottom)
		}
	}
	// Rotated 90 degrees clockwise, the baseline at user y=50 becomes a
	// vertical line at display x=50 with glyphs extending right of it, and
	// the 'H' at user x~10 lands near display y~10.
	h := text.Chars[0]
	if h.Left < 48 || h.Left > 52 {
		t.Fatalf("'H' Left=%f want ~50", h.Left)
	}
	if h.Right < 56 || h.Right > 61 {
		t.Fatalf("'H' Right=%f want ~59", h.Right)
	}
	if h.Top < 8 || h.Top > 13 {
		t.Fatalf("'H' Top=%f want ~10", h.Top)
	}
}

// TestPDFiumPageLinksReturnsInternalLinks checks that link annotations with
// an internal destination come back with top-left-origin display rects and a
// resolved destination page, while external URI links are skipped.
func TestPDFiumPageLinksReturnsInternalLinks(t *testing.T) {
	if !viewerPDFPreviewBackend.Available() {
		t.Skip("pdfium backend unavailable")
	}
	links, err := viewerPDFPreviewBackend.PageLinks(viewerPDFRenderRequest{Data: testPDFWithLinks(), Page: 0})
	if err != nil {
		t.Fatalf("PageLinks: %v", err)
	}
	if links.Page != 0 {
		t.Fatalf("Page=%d want 0", links.Page)
	}
	if len(links.Links) != 1 {
		t.Fatalf("links=%+v want exactly the one internal link", links.Links)
	}
	l := links.Links[0]
	if l.DestPage != 1 {
		t.Fatalf("DestPage=%d want 1", l.DestPage)
	}
	// Rect [10 40 100 60] on a 100pt-tall page flips to top-left origin.
	if l.Left != 10 || l.Top != 40 || l.Right != 100 || l.Bottom != 60 {
		t.Fatalf("rect=(%f,%f)-(%f,%f) want (10,40)-(100,60)", l.Left, l.Top, l.Right, l.Bottom)
	}

	empty, err := viewerPDFPreviewBackend.PageLinks(viewerPDFRenderRequest{Data: testPDFWithLinks(), Page: 1})
	if err != nil {
		t.Fatalf("PageLinks page 1: %v", err)
	}
	if len(empty.Links) != 0 {
		t.Fatalf("page 1 links=%+v want none", empty.Links)
	}
}

func TestPDFiumTOCReportsNoEntriesForDocumentWithoutOutlines(t *testing.T) {
	if !viewerPDFPreviewBackend.Available() {
		t.Skip("pdfium backend unavailable")
	}
	toc, err := viewerPDFPreviewBackend.TOC(viewerPDFRenderRequest{Data: testPDFWithText()})
	if err != nil {
		t.Fatalf("TOC: %v", err)
	}
	if len(toc) != 0 {
		t.Fatalf("TOC=%+v want no entries", toc)
	}
}

func TestPDFiumTOCReturnsNavigableBookmarks(t *testing.T) {
	if !viewerPDFPreviewBackend.Available() {
		t.Skip("pdfium backend unavailable")
	}
	toc, err := viewerPDFPreviewBackend.TOC(viewerPDFRenderRequest{Data: testPDFWithBookmarks()})
	if err != nil {
		t.Fatalf("TOC: %v", err)
	}
	if len(toc) != 3 {
		t.Fatalf("TOC=%+v want three entries", toc)
	}
	if toc[0].Title != "Introduction" || toc[0].Page != 0 || !toc[0].HasChildren ||
		toc[1].Title != "Getting Started" || toc[1].Page != 0 || toc[1].Level != 1 || toc[1].ParentID != toc[0].ID ||
		toc[2].Title != "Details" || toc[2].Page != 0 || toc[2].Level != 0 {
		t.Fatalf("TOC=%+v", toc)
	}
}

// The PDF library follows an outline that points back to itself forever.
func TestPDFiumTOCSurvivesCircularOutline(t *testing.T) {
	outlines := map[string][]byte{
		"next points back": testPDFWithOutline(
			"<< /Title (One) /Parent 5 0 R /Next 7 0 R >>",
			"<< /Title (Two) /Parent 5 0 R /Next 6 0 R >>"),
		"child points back": testPDFWithOutline(
			"<< /Title (One) /Parent 5 0 R /First 7 0 R /Last 7 0 R >>",
			"<< /Title (Two) /Parent 6 0 R /First 6 0 R /Last 6 0 R >>"),
		"both, untitled": testPDFWithOutline(
			"<< /Parent 5 0 R /Next 7 0 R /First 7 0 R /Last 7 0 R >>",
			"<< /Parent 5 0 R /Next 6 0 R /First 6 0 R /Last 6 0 R >>"),
	}
	for name, data := range outlines {
		t.Run(name, func(t *testing.T) {
			toc, err := viewerPDFPreviewBackend.TOC(viewerPDFRenderRequest{Data: data})
			if err != nil || len(toc) != 0 {
				t.Fatalf("TOC = %d entries, %v; want none", len(toc), err)
			}
		})
	}
}

func TestPDFiumTOCKeepsLongOutline(t *testing.T) {
	const count = 3000
	bookmarks := make([]string, count)
	for i := range bookmarks {
		next := ""
		if i+1 < count {
			next = fmt.Sprintf("/Next %d 0 R ", 7+i)
		}
		bookmarks[i] = fmt.Sprintf("<< /Title (Item %d) /Parent 5 0 R %s/Dest [3 0 R /Fit] >>", i, next)
	}
	toc, err := viewerPDFPreviewBackend.TOC(viewerPDFRenderRequest{Data: testPDFWithOutline(bookmarks...)})
	if err != nil {
		t.Fatal(err)
	}
	if len(toc) != 2048 || toc[2047].Title != "Item 2047" {
		t.Fatalf("TOC has %d entries, want the first 2048", len(toc))
	}
}

func TestPDFiumDetectionDoesNotInitializePool(t *testing.T) {
	prev := viewerPDFPreviewBackend
	renderer := &viewerPDFiumRenderer{}
	viewerPDFPreviewBackend = renderer
	t.Cleanup(func() { viewerPDFPreviewBackend = prev })
	if !viewerPathSupportsUnboundedPreview("large.pdf") || !viewerLooksPreviewablePDF("sample", testPDFWithText()) {
		t.Fatal("built-in PDF support not detected")
	}
	if viewerLooksPreviewablePDF("main.go", []byte("package main")) {
		t.Fatal("text treated as PDF")
	}
	if renderer.pool != nil {
		t.Fatal("detecting a PDF initialized the renderer on the caller")
	}
}

// The engine starts again after every idle minute, so one failed start, say for
// lack of memory, must not cost the user PDFs until the app is restarted.
func TestPDFiumStartsAfterFailedStart(t *testing.T) {
	failed := errors.New("out of memory")
	starts := 0
	renderer := &viewerPDFiumRenderer{
		idleTimeout: 50 * time.Millisecond,
		start: func(config webassembly.Config) (pdfium.Pool, error) {
			if starts++; starts == 1 {
				return nil, failed
			}
			return webassembly.Init(config)
		},
	}
	req := viewerPDFRenderRequest{Data: testPDFWithText()}
	if _, err := renderer.DocInfo(req); !errors.Is(err, failed) {
		t.Fatalf("first request = %v, want %v", err, failed)
	}
	if info, err := renderer.DocInfo(req); err != nil || info.PageCount != 1 {
		t.Fatalf("second request = %+v, %v", info, err)
	}
	waitForPDFiumRelease(t, renderer)
}

func (r *viewerPDFiumRenderer) engineRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pool != nil
}

// heapHeldFromOS is the heap the system counts against the process, including
// free memory not handed back yet.
func heapHeldFromOS() int64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapSys - m.HeapReleased)
}

func waitForPDFiumRelease(t *testing.T, r *viewerPDFiumRenderer) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for r.engineRunning() {
		if time.Now().After(deadline) {
			t.Fatal("idle PDF engine was not released")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestPDFiumReleasesIdleEngineAndRestarts(t *testing.T) {
	renderer := &viewerPDFiumRenderer{idleTimeout: 50 * time.Millisecond}
	req := viewerPDFRenderRequest{Data: testPDFWithText()}
	debug.FreeOSMemory()
	before := heapHeldFromOS()
	for range 2 {
		info, err := renderer.DocInfo(req)
		if err != nil || info.PageCount != 1 {
			t.Fatalf("DocInfo = %+v, %v", info, err)
		}
		waitForPDFiumRelease(t, renderer)
	}
	// The pool closes just after the renderer lets go of it. An idle app
	// allocates too little to trigger a collection, so none is forced here.
	const limit = 16 << 20
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := heapHeldFromOS() - before
		if got <= limit {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("released PDF engine still holds %d MB", got>>20)
		}
		time.Sleep(20 * time.Millisecond)
	}
	runtime.KeepAlive(req)
}

func TestPDFiumKeepsEngineDuringRequest(t *testing.T) {
	renderer := &viewerPDFiumRenderer{idleTimeout: 20 * time.Millisecond}
	req := viewerPDFRenderRequest{Data: testPDFWithText()}
	err := renderer.withDocument(req, func(_ pdfium.Pdfium, _ references.FPDF_DOCUMENT, _ int) error {
		// A second request ending must not start the clock for this one.
		if _, err := renderer.DocInfo(req); err != nil {
			return err
		}
		time.Sleep(150 * time.Millisecond)
		if !renderer.engineRunning() {
			return fmt.Errorf("engine released while a request was using it")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForPDFiumRelease(t, renderer)
}

// paddedTestPDF is testPDFWithText with a comment of size bytes and a matching
// cross-reference table.
func paddedTestPDF(size int) []byte {
	pdf := testPDFWithText()
	xref := bytes.LastIndex(pdf, []byte("xref\n0 "))
	trailer := bytes.Index(pdf, []byte("startxref"))
	padding := "%" + strings.Repeat("x", size) + "\n"
	return slices.Concat(pdf[:xref], []byte(padding), pdf[xref:trailer],
		fmt.Appendf(nil, "startxref\n%d\n%%%%EOF\n", xref+len(padding)))
}

// Each worker used to copy the whole file into its own memory on every request,
// and that memory never shrinks. An open 89 MB PDF took 2 GB.
func TestPDFiumDoesNotCopyDocument(t *testing.T) {
	renderer := &viewerPDFiumRenderer{}
	t.Cleanup(func() {
		renderer.idleTimeout = time.Nanosecond
		renderer.closeIdlePool()
	})
	allocated := func(data []byte) uint64 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		req := viewerPDFRenderRequest{Data: data, Width: 400}
		if info, err := renderer.DocInfo(req); err != nil || info.PageCount != 1 {
			t.Fatalf("DocInfo = %+v, %v", info, err)
		}
		if res, err := renderer.RenderPage(req); err != nil || res.Image == nil {
			t.Fatalf("RenderPage: %v", err)
		}
		if text, err := renderer.PageText(req); err != nil || len(text.Chars) == 0 {
			t.Fatalf("PageText = %d chars, %v", len(text.Chars), err)
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	allocated(paddedTestPDF(0)) // start the engine
	small := allocated(paddedTestPDF(0))
	large := paddedTestPDF(64 << 20)
	if got := allocated(large); got > small+16<<20 {
		t.Fatalf("reading a 64 MB document allocated %d MB, a small one %d MB", got>>20, small>>20)
	}
}

// A worker's memory grew by copying it into a larger buffer, which left about
// 750 MB of garbage behind while an 89 MB PDF opened, and was kept for reuse.
func TestPDFiumRenderLeavesNoEngineMemory(t *testing.T) {
	var inUse atomic.Int64
	renderer := &viewerPDFiumRenderer{allocate: func(reserve, limit uint64) experimental.LinearMemory {
		inUse.Add(1)
		return countedPDFiumMemory{allocatePDFiumMemory(reserve, limit), &inUse}
	}}
	t.Cleanup(func() {
		renderer.idleTimeout = time.Nanosecond
		renderer.closeIdlePool()
	})
	data := testPDFWithText()
	if _, err := renderer.DocInfo(viewerPDFRenderRequest{Data: data}); err != nil { // start the engine
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	res, err := renderer.RenderPage(viewerPDFRenderRequest{Data: data, Width: 4000})
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	page := uint64(4 * res.Size.X * res.Size.Y)
	if got := after.TotalAlloc - before.TotalAlloc; got > page+8<<20 {
		t.Fatalf("rendering a %d MB page allocated %d MB", page>>20, got>>20)
	}
	if n := inUse.Load(); n != 0 {
		t.Fatalf("%d workers still hold memory after their request", n)
	}
}

type countedPDFiumMemory struct {
	experimental.LinearMemory
	inUse *atomic.Int64
}

func (m countedPDFiumMemory) Free() {
	m.LinearMemory.Free()
	m.inUse.Add(-1)
}

func TestPDFiumMemoryGrows(t *testing.T) {
	const page, limit = 64 << 10, 1 << 30
	for name, memory := range map[string]experimental.LinearMemory{
		"reserved": allocatePDFiumMemory(page, limit),
		"heap":     &pdfiumHeapMemory{limit: limit},
	} {
		t.Run(name, func(t *testing.T) {
			defer memory.Free()
			b := memory.Reallocate(page)
			b[0], b[page-1] = 1, 2
			for size := 2 * page; size <= 256*page; size *= 2 {
				b = memory.Reallocate(uint64(size))
				if len(b) != size {
					t.Fatalf("got %d bytes, want %d", len(b), size)
				}
				if b[0] != 1 || b[page-1] != 2 || b[size-1] != 0 {
					t.Fatalf("contents changed when growing to %d bytes", size)
				}
			}
			if memory.Reallocate(limit+page) != nil {
				t.Fatal("grew past its limit")
			}
		})
	}
}

// Compiling the engine leaves about 300 MB of garbage. The app may be idle for
// long after the page is drawn, so it is handed back at once.
func TestPDFiumStartLeavesNoGarbage(t *testing.T) {
	renderer := &viewerPDFiumRenderer{}
	t.Cleanup(func() {
		renderer.idleTimeout = time.Nanosecond
		renderer.closeIdlePool()
	})
	debug.FreeOSMemory()
	before := heapHeldFromOS()
	if _, err := renderer.DocInfo(viewerPDFRenderRequest{Data: testPDFWithText()}); err != nil {
		t.Fatal(err)
	}
	if got := heapHeldFromOS() - before; got > 64<<20 {
		t.Fatalf("the started engine holds %d MB", got>>20)
	}
}
