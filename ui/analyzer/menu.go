// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"hexone/protocols"
	"hexone/ui/kit"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// MenuOpen reports whether the list of protocols is open.
func (st *View) MenuOpen() bool {
	return st.menuOpen
}

// OpenMenu opens the list of protocols.
func (st *View) OpenMenu(now time.Time) {
	st.menuOpen, st.menuOpenedAt = true, now
}

// CloseMenu closes the list of protocols.
func (st *View) CloseMenu() {
	st.menuOpen, st.menuOpenedAt = false, time.Time{}
}

// CloseMenuOnPress closes the menu for a press anywhere in the window but on
// its own controls, which handle theirs. Call it after the window is laid out.
func (st *View) CloseMenuOnPress(gtx layout.Context) {
	for st.menuOpen {
		ev, ok := gtx.Event(pointer.Filter{Target: &st.outsideTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		press, ok := ev.(pointer.Event)
		if !ok || !press.Buttons.Contain(pointer.ButtonPrimary) || st.menuHovered() {
			continue
		}
		st.CloseMenu()
		gtx.Execute(op.InvalidateCmd{})
	}
	if st.menuOpen {
		defer clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops).Pop()
		defer pointer.PassOp{}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &st.outsideTag)
	}
}

func (st *View) menuHovered() bool {
	if st.click("proto:btn").Hovered() {
		return true
	}
	return slices.ContainsFunc(options(st), func(o option) bool { return st.click("proto:" + o.Name).Hovered() })
}

func (st *View) menuButton(th *material.Theme, gtx layout.Context) layout.Dimensions {
	btn := st.click("proto:btn")
	for btn.Clicked(gtx) {
		if st.menuOpen {
			st.CloseMenu()
		} else {
			st.OpenMenu(gtx.Now)
		}
	}

	label := protocolLabel(st.protocol)
	txt := strings.ToUpper(label)

	w := st.menuWidth(th, gtx)
	popupTheme := st.host.Popup
	return kit.FixedWidth(gtx, w, func(gtx layout.Context) layout.Dimensions {
		bracket := func(text string) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body2(th, text)
				lbl.Font.Typeface = st.host.Face
				lbl.TextSize = kit.ThemeSp(th, 11)
				lbl.Color = kit.Tool().Text
				lbl.MaxLines = 1
				lbl.Font.Weight = font.Medium
				return lbl.Layout(gtx)
			}
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(bracket("[ ")),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					bg := color.NRGBA{A: 0}
					fg := kit.Tool().Text
					if st.menuOpen {
						bg = popupTheme.ActiveBg
						fg = popupTheme.ActiveText
					} else if btn.Hovered() {
						bg = popupTheme.HoverBg
						fg = popupTheme.HoverText
					}
					return kit.Fill(gtx, bg, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(6), Right: unit.Dp(6), Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								lbl := material.Body2(th, txt)
								lbl.Font.Typeface = st.host.Face
								lbl.TextSize = kit.ThemeSp(th, 11)
								lbl.Color = fg
								lbl.MaxLines = 1
								lbl.Font.Weight = font.Medium
								return lbl.Layout(gtx)
							})
						})
					})
				})
			}),
			layout.Rigid(bracket(" ]")),
		)
	})
}

// Popup ONLY draws the option box. Backdrop is handled in stacked overlay.
func (st *View) menuPopup(th *material.Theme, gtx layout.Context, width int) layout.Dimensions {
	opts := options(st)

	// Hard clamp popup height (prevents “stretches to bottom”).
	gtx2 := gtx
	maxH := gtx.Dp(unit.Dp(380))
	if gtx2.Constraints.Max.Y > maxH {
		gtx2.Constraints.Max.Y = maxH
	}

	popupTheme := st.host.Popup
	alpha, offsetY, animating := kit.Opening(gtx.Now, st.menuOpenedAt)
	if animating {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(16 * time.Millisecond)})
	}
	return kit.FixedWidth(gtx2, width, func(gtx layout.Context) layout.Dimensions {
		defer op.Offset(image.Pt(0, offsetY)).Push(gtx.Ops).Pop()
		return kit.FillRoundedClip(gtx, 0, kit.Fade(popupTheme.Bg, alpha), kit.Fade(popupTheme.Border, alpha), func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, len(opts))
			for _, opt := range opts {
				opt := opt
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					click := st.click("proto:" + opt.Name)
					return st.menuItem(th, gtx, click, opt.Label, st.protocol == opt.Name, alpha)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (st *View) menuWidth(th *material.Theme, gtx layout.Context) int {
	opts := options(st)
	maxTextW := 0
	for _, opt := range opts {
		lbl := material.Body2(th, strings.ToUpper(opt.Label))
		lbl.Font.Typeface = st.host.Face
		lbl.TextSize = kit.ThemeSp(th, 11)
		lbl.MaxLines = 1
		w := kit.MeasureLabel(gtx, lbl).Size.X
		if w > maxTextW {
			maxTextW = w
		}
	}
	if maxTextW == 0 {
		lbl := material.Body2(th, strings.ToUpper(protocolLabel(st.protocol)))
		lbl.Font.Typeface = st.host.Face
		lbl.TextSize = kit.ThemeSp(th, 11)
		lbl.MaxLines = 1
		maxTextW = kit.MeasureLabel(gtx, lbl).Size.X
	}
	brackets := material.Body2(th, "[  ]")
	brackets.Font.Typeface = st.host.Face
	brackets.TextSize = kit.ThemeSp(th, 11)
	brackets.MaxLines = 1
	w := maxTextW + kit.MeasureLabel(gtx, brackets).Size.X + gtx.Dp(unit.Dp(12))
	minW := gtx.Dp(unit.Dp(84))
	if w < minW {
		w = minW
	}
	if max := gtx.Constraints.Max.X; max > 0 && w > max {
		w = max
	}
	if w < 1 {
		w = 1
	}
	return w
}

func (st *View) menuItem(th *material.Theme, gtx layout.Context, c *widget.Clickable, label string, selected bool, alpha float32) layout.Dimensions {
	popupTheme := st.host.Popup
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := color.NRGBA{A: 0}
		fg := kit.Fade(popupTheme.Text, alpha)
		if selected {
			bg = kit.Fade(popupTheme.ActiveBg, alpha)
			fg = kit.Fade(popupTheme.ActiveText, alpha)
		} else if c.Hovered() {
			bg = kit.Fade(popupTheme.HoverBg, alpha)
			fg = kit.Fade(popupTheme.HoverText, alpha)
		}
		return kit.Fill(gtx, bg, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(5), Bottom: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				prefix := "  "
				if selected {
					prefix = "> "
				}
				lbl := material.Body2(th, prefix+strings.ToUpper(label))
				lbl.Font.Typeface = st.host.Face
				lbl.TextSize = kit.ThemeSp(th, 11)
				lbl.Color = fg
				lbl.MaxLines = 1
				lbl.Font.Weight = font.Medium
				return lbl.Layout(gtx)
			})
		})
	})
}

type option struct {
	Name  string
	Label string
}

func options(st *View) []option {
	if st != nil && st.spec != nil && len(st.spec.Protocols) > 0 {
		opts := make([]option, 0, len(st.spec.Protocols))
		teltonikaSeen := false
		for _, p := range st.spec.Protocols {
			if isTeltonikaProtocolName(p.Name) {
				if !teltonikaSeen {
					opts = append(opts, option{Name: "teltonika", Label: protocolLabel("teltonika")})
					teltonikaSeen = true
				}
				continue
			}
			opts = append(opts, option{Name: p.Name, Label: protocolLabel(p.Name)})
		}
		return opts
	}
	return []option{
		{Name: "gt06", Label: protocolLabel("gt06")},
		{Name: "teltonika", Label: protocolLabel("teltonika")},
	}
}

func protocolExists(sp *protocols.Spec, name string) bool {
	if sp == nil {
		return false
	}
	if name == "teltonika" {
		for _, p := range sp.Protocols {
			if isTeltonikaProtocolName(p.Name) {
				return true
			}
		}
		return false
	}
	_, ok := sp.ProtocolByName(name)
	return ok
}

func isTeltonikaProtocolName(name string) bool {
	return strings.HasPrefix(name, "teltonika")
}

func protocolLabel(name string) string {
	switch name {
	case "gt06":
		return "GT06"
	case "teltonika":
		return "Teltonika"
	}

	parts := strings.Split(name, "_")
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, " ")
}
