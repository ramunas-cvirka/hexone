// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import "os"

func processWorkingDir(pid int) (string, bool) {
	dir, err := os.Readlink("/proc/" + strconvItoa(pid) + "/cwd")
	return dir, err == nil
}
