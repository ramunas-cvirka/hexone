// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

//go:build darwin && !ios

package shells

/*
#include <libproc.h>
*/
import "C"

import "unsafe"

// processWorkingDir asks the kernel directly. It takes microseconds, so it is
// safe to call while drawing a frame.
func processWorkingDir(pid int) (string, bool) {
	var info C.struct_proc_vnodepathinfo
	size := C.int(unsafe.Sizeof(info))
	if C.proc_pidinfo(C.int(pid), C.PROC_PIDVNODEPATHINFO, 0, unsafe.Pointer(&info), size) != size {
		return "", false
	}
	dir := C.GoString((*C.char)(unsafe.Pointer(&info.pvi_cdir.vip_path)))
	return dir, dir != ""
}
