// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

//go:build pdfium && unix

package ui

import "golang.org/x/sys/unix"

func reserveMemory(size uint64) ([]byte, error) {
	return unix.Mmap(-1, 0, int(size), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANON|unix.MAP_NORESERVE)
}

// commitMemory has nothing to do: pages are provided when first touched.
func commitMemory([]byte) error { return nil }

func releaseMemory(b []byte) error { return unix.Munmap(b) }
