// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"image"

	"gioui.org/op/paint"
)

// reusedImageOp draws the same image frame after frame. Gio tells images apart
// by their ImageOp, so making a new one for every frame uploads the image to
// the graphics card again each time.
type reusedImageOp struct {
	img image.Image
	op  paint.ImageOp
}

func (r *reusedImageOp) of(img image.Image) paint.ImageOp {
	if r.img != img {
		r.img, r.op = img, paint.NewImageOp(img)
	}
	return r.op
}
