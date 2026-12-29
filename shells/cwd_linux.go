// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package shells

import (
	"os"
	"strconv"
)

func processWorkingDir(pid int) (string, bool) {
	dir, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/cwd")
	return dir, err == nil
}
