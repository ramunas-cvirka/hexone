// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

//go:build pdfium

package ui

import "github.com/tetratelabs/wazero/experimental"

// allocatePDFiumMemory provides the memory of one PDFium worker. By default it
// is a Go slice that grows by being copied into a larger one, and the garbage
// collector keeps the old ones around for a while. Here the address range is
// reserved up front, takes up memory only where it is used, and goes back to
// the system when the worker closes.
func allocatePDFiumMemory(_, limit uint64) experimental.LinearMemory {
	reserved, err := reserveMemory(limit)
	if err != nil {
		// Linux can be set up to refuse reserving more than there is.
		return &pdfiumHeapMemory{limit: limit}
	}
	return &pdfiumReservedMemory{reserved: reserved}
}

type pdfiumReservedMemory struct {
	reserved []byte
	size     uint64
}

func (m *pdfiumReservedMemory) Reallocate(size uint64) []byte {
	if size > uint64(len(m.reserved)) {
		return nil
	}
	if size > m.size {
		if err := commitMemory(m.reserved[m.size:size]); err != nil {
			return nil
		}
		m.size = size
	}
	return m.reserved[:size:size]
}

func (m *pdfiumReservedMemory) Free() {
	if m.reserved != nil {
		_ = releaseMemory(m.reserved)
		m.reserved, m.size = nil, 0
	}
}

type pdfiumHeapMemory struct {
	limit uint64
	data  []byte
}

func (m *pdfiumHeapMemory) Reallocate(size uint64) []byte {
	if size > m.limit {
		return nil
	}
	if size > uint64(cap(m.data)) {
		grown := make([]byte, size, min(size+size/4, m.limit))
		copy(grown, m.data)
		m.data = grown
	}
	m.data = m.data[:size]
	return m.data
}

func (m *pdfiumHeapMemory) Free() { m.data = nil }
