// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package shells

import "os/exec"

// HideWindow keeps a console window from flashing up on Windows.
func HideWindow(*exec.Cmd) {}
