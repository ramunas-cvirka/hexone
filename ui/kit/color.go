// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image/color"
	"math"
)

// Mix moves a towards b: 0 is a, 1 is b. Alpha is mixed like the other channels.
// A colour that cannot be seen has no hue, so the other one only fades.
func Mix(a, b color.NRGBA, t float32) color.NRGBA {
	t = min(max(t, 0), 1)
	switch {
	case a.A == 0 && b.A != 0:
		a = WithAlpha(b, 0)
	case b.A == 0 && a.A != 0:
		b = WithAlpha(a, 0)
	}
	mix := func(from, to uint8) uint8 {
		return uint8(float32(from) + (float32(to)-float32(from))*t)
	}
	return color.NRGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: mix(a.A, b.A)}
}

// Fade scales the alpha of c by amount, from 0 to 1.
func Fade(c color.NRGBA, amount float32) color.NRGBA {
	c.A = uint8(float32(c.A) * min(max(amount, 0), 1))
	return c
}

// WithAlpha returns c with the given alpha.
func WithAlpha(c color.NRGBA, alpha uint8) color.NRGBA {
	c.A = alpha
	return c
}

// Over returns the opaque colour that is seen when top is painted on bottom.
func Over(bottom, top color.NRGBA) color.NRGBA {
	a, rest := uint32(top.A), 255-uint32(top.A)
	blend := func(under, over uint8) uint8 {
		return uint8((uint32(over)*a + uint32(under)*rest + 127) / 255)
	}
	return color.NRGBA{R: blend(bottom.R, top.R), G: blend(bottom.G, top.G), B: blend(bottom.B, top.B), A: 255}
}

// Luminance is the relative luminance that WCAG defines, from 0 to 1. It
// ignores alpha: use Over first for a colour that is not opaque.
func Luminance(c color.NRGBA) float64 {
	channel := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

// Contrast is the WCAG contrast ratio of two opaque colours, from 1 to 21.
func Contrast(a, b color.NRGBA) float64 {
	lighter, darker := Luminance(a), Luminance(b)
	if lighter < darker {
		lighter, darker = darker, lighter
	}
	return (lighter + 0.05) / (darker + 0.05)
}

// Lightness is how light c looks, from 0 (black) to 100 (white). Equal steps
// look equal, which is not true of Luminance.
func Lightness(c color.NRGBA) float64 {
	y := Luminance(c)
	if y <= 216.0/24389.0 {
		return y * 24389.0 / 27.0
	}
	return 116*math.Cbrt(y) - 16
}

// Readable returns ink with at least the given contrast on surface. It darkens
// or lightens ink only as far as it has to, and keeps its hue and its alpha.
func Readable(ink, surface color.NRGBA, minimum float64) color.NRGBA {
	surface.A = 255
	reads := func(c color.NRGBA) bool { return Contrast(Over(surface, c), surface) >= minimum }
	if reads(ink) {
		return ink
	}
	change := deepen
	if Contrast(surface, color.NRGBA{A: 255}) < Contrast(surface, color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		change = lighten
	}
	const steps = 24
	for step := 1; step < steps; step++ {
		if next := change(ink, float32(step)/steps); reads(next) {
			return next
		}
	}
	return change(ink, 1)
}

func lighten(c color.NRGBA, amount float32) color.NRGBA {
	return Mix(c, color.NRGBA{R: 255, G: 255, B: 255, A: c.A}, amount)
}

// deepen darkens c. A pale colour only turns grey when it is mixed with black,
// so the weak channels fall faster than the strong ones.
func deepen(c color.NRGBA, amount float32) color.NRGBA {
	channel := func(v uint8) uint8 {
		return uint8(255*math.Pow(float64(v)/255, 1+3*float64(amount))*(1-float64(amount)) + 0.5)
	}
	return color.NRGBA{R: channel(c.R), G: channel(c.G), B: channel(c.B), A: c.A}
}

// quietContrast is the least that WCAG AA asks of text.
const quietContrast = 4.5

// markContrast is the least that WCAG AA asks of a line or an icon that means
// something.
const markContrast = 3.0

// Quiet returns text faded into its surface by amount, or by less when that
// would make it hard to read.
func Quiet(text, surface color.NRGBA, amount float32) color.NRGBA {
	text.A, surface.A = 255, 255
	for ; amount > 0; amount -= 0.04 {
		if quiet := Mix(text, surface, amount); Contrast(quiet, surface) >= quietContrast {
			return quiet
		}
	}
	return text
}
