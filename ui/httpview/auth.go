// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package httpview

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"hexone/httpclient"
	"hexone/ui/kit"
)

var authTypes = []string{
	httpclient.AuthNone,
	httpclient.AuthInherit,
	httpclient.AuthBasic,
	httpclient.AuthBearer,
	httpclient.AuthAPIKey,
}

type authEditorState struct {
	typeName            string
	usernameEd          widget.Editor
	passwordEd          widget.Editor
	tokenEd             widget.Editor
	apiKeyNameEd        widget.Editor
	apiKeyValueEd       widget.Editor
	location            string
	typeClicks          [5]widget.Clickable
	headerClick         widget.Clickable
	queryClick          widget.Clickable
	editEnvClick        widget.Clickable
	passwordRevealClick widget.Clickable
	tokenRevealClick    widget.Clickable
	valueRevealClick    widget.Clickable
	passwordRevealed    bool
	tokenRevealed       bool
	valueRevealed       bool
}

func (auth *authEditorState) init() {
	if auth == nil {
		return
	}
	for _, editor := range []*widget.Editor{&auth.usernameEd, &auth.passwordEd, &auth.tokenEd, &auth.apiKeyNameEd, &auth.apiKeyValueEd} {
		editor.SingleLine = true
		editor.Submit = true
	}
	auth.typeName = httpclient.AuthNone
}

func (auth *authEditorState) set(value httpclient.Auth, allowInherit bool) {
	if auth == nil {
		return
	}
	value.Normalize(allowInherit)
	auth.typeName = value.Type
	auth.usernameEd.SetText(value.Username)
	auth.passwordEd.SetText(value.Password)
	auth.tokenEd.SetText(value.Token)
	auth.apiKeyNameEd.SetText(value.Key)
	auth.apiKeyValueEd.SetText(value.Value)
	auth.passwordRevealed = false
	auth.tokenRevealed = false
	auth.valueRevealed = false
	auth.setAPIKeyLocation(value.In)
}

func (auth *authEditorState) setAPIKeyLocation(location string) {
	if auth == nil {
		return
	}
	if location == httpclient.AuthInQuery {
		auth.location = httpclient.AuthInQuery
	} else {
		auth.location = httpclient.AuthInHeader
	}
}

func (auth *authEditorState) apiKeyLocation() string {
	if auth != nil && auth.location == httpclient.AuthInQuery {
		return httpclient.AuthInQuery
	}
	return httpclient.AuthInHeader
}

func (auth *authEditorState) value(allowInherit bool) httpclient.Auth {
	if auth == nil {
		return httpclient.Auth{}
	}
	value := httpclient.Auth{Type: auth.typeName}
	switch auth.typeName {
	case httpclient.AuthBasic:
		value.Username = strings.TrimSpace(auth.usernameEd.Text())
		value.Password = auth.passwordEd.Text()
	case httpclient.AuthBearer:
		value.Token = strings.TrimSpace(auth.tokenEd.Text())
	case httpclient.AuthAPIKey:
		value.Key = strings.TrimSpace(auth.apiKeyNameEd.Text())
		value.Value = auth.apiKeyValueEd.Text()
		value.In = auth.apiKeyLocation()
	case httpclient.AuthRaw:
		value.Value = auth.apiKeyValueEd.Text()
	}
	value.Normalize(allowInherit)
	return value
}

func handleAuthEditorClicks(gtx layout.Context, auth *authEditorState, allowInherit bool) bool {
	if auth == nil {
		return false
	}
	changed := false
	for index := range auth.typeClicks {
		if index >= len(authTypes) {
			break
		}
		for auth.typeClicks[index].Clicked(gtx) {
			next := authTypes[index]
			if next == httpclient.AuthInherit && !allowInherit {
				continue
			}
			if auth.typeName != next {
				auth.typeName = next
				changed = true
			}
		}
	}
	for auth.headerClick.Clicked(gtx) {
		if auth.location != httpclient.AuthInHeader {
			auth.location = httpclient.AuthInHeader
			changed = true
		}
	}
	for auth.queryClick.Clicked(gtx) {
		if auth.location != httpclient.AuthInQuery {
			auth.location = httpclient.AuthInQuery
			changed = true
		}
	}
	for auth.passwordRevealClick.Clicked(gtx) {
		auth.passwordRevealed = !auth.passwordRevealed
		changed = true
	}
	for auth.tokenRevealClick.Clicked(gtx) {
		auth.tokenRevealed = !auth.tokenRevealed
		changed = true
	}
	for auth.valueRevealClick.Clicked(gtx) {
		auth.valueRevealed = !auth.valueRevealed
		changed = true
	}
	if changed {
		gtx.Execute(op.InvalidateCmd{})
	}
	return changed
}

func authTypeLabel(authType string) string {
	switch authType {
	case httpclient.AuthInherit:
		return "Inherit env"
	case httpclient.AuthBasic:
		return "Basic"
	case httpclient.AuthBearer:
		return "Bearer"
	case httpclient.AuthAPIKey:
		return "API key"
	case httpclient.AuthRaw:
		return "Legacy"
	default:
		return "None"
	}
}

func (st *View) layoutAuthEditor(th *material.Theme, gtx layout.Context, auth *authEditorState, allowInherit bool, environmentName, idPrefix string) layout.Dimensions {
	if auth == nil {
		return layout.Dimensions{}
	}
	return kit.Fill(gtx, kit.Tool().Surface, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.FixedHeight(gtx, inlineTabHeight(th, gtx), func(gtx layout.Context) layout.Dimensions {
					content := func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							headerChildren := make([]layout.FlexChild, 0, 4)
							if !allowInherit {
								headerChildren = append(headerChildren,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return layoutWireLabelTight(th, gtx, st.host.Face, "[ AUTH ]", kit.Tool().Accent, kit.Tool().Surface)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return layoutWireGap(gtx, unit.Dp(6))
									}),
								)
							}
							headerChildren = append(headerChildren,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return st.layoutAuthModeChoices(th, gtx, auth, allowInherit)
								}),
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 1)}
								}),
							)
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, headerChildren...)
						})
					}
					if !allowInherit {
						dimensions, _ := layoutWireLinePanel(gtx, kit.Tool().Surface, kit.Tool().Rule, content)
						return dimensions
					}
					return layoutConnectedRow(gtx, kit.Tool().Surface, kit.Tool().Rule, content)
				})
			}),
		}
		switch auth.typeName {
		case httpclient.AuthBasic:
			children = append(children,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return st.layoutAuthField(th, gtx, "USERNAME", &auth.usernameEd, "username or {{user}}", idPrefix+"-username", nil, false, nil, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return st.layoutAuthField(th, gtx, "PASSWORD", &auth.passwordEd, "password or {{password}}", idPrefix+"-password", nil, true, &auth.passwordRevealClick, auth.passwordRevealed)
				}),
			)
		case httpclient.AuthBearer:
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return st.layoutAuthField(th, gtx, "TOKEN", &auth.tokenEd, "token or {{token}}", idPrefix+"-token", nil, true, &auth.tokenRevealClick, auth.tokenRevealed)
			}))
		case httpclient.AuthAPIKey:
			children = append(children,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return st.layoutAuthField(th, gtx, "KEY NAME", &auth.apiKeyNameEd, "X-API-Key", idPrefix+"-key", func(gtx layout.Context) layout.Dimensions {
						return st.layoutAuthLocationChoices(th, gtx, auth, !allowInherit)
					}, false, nil, false)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return st.layoutAuthField(th, gtx, "VALUE", &auth.apiKeyValueEd, "value or {{api_key}}", idPrefix+"-value", nil, true, &auth.valueRevealClick, auth.valueRevealed)
				}),
			)
		case httpclient.AuthInherit:
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				inherited := httpclient.Auth{}
				if st != nil && st.file != nil && st.environment >= 0 && st.environment < len(st.file.Environments) {
					inherited = st.file.Environments[st.environment].Auth
				}
				message := "Using " + authTypeLabel(inherited.Type) + " from " + environmentName
				return st.layoutAuthMessageRow(th, gtx, message, &auth.editEnvClick, "EDIT ENV")
			}))
		case httpclient.AuthRaw:
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return st.layoutAuthField(th, gtx, "LEGACY", &auth.apiKeyValueEd, "Authorization header value", idPrefix+"-legacy", nil, true, &auth.valueRevealClick, auth.valueRevealed)
			}))
		default:
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return st.layoutAuthMessageRow(th, gtx, "No authentication is sent with this request.", nil, "")
			}))
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (st *View) layoutAuthModeChoices(th *material.Theme, gtx layout.Context, auth *authEditorState, allowInherit bool) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(authTypes)*2)
	for index, authType := range authTypes {
		if authType == httpclient.AuthInherit && !allowInherit {
			continue
		}
		index, authType := index, authType
		if len(children) > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
				return layoutCommandSeparator(gtx)
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			focused := false
			if allowInherit {
				focusedIndex := choiceIndex(authTypes, authType)
				focused = focusedIndex >= 0 && st.keyboardTargetFocused(gtx, keyRequestAuthTab, focusedIndex)
			} else {
				focusedIndex := choiceIndex(environmentAuthTypes(), authType)
				focused = focusedIndex >= 0 && st.keyboardTargetFocused(gtx, keyEnvAuthTab, focusedIndex)
			}
			return st.layoutAuthChoiceFocused(th, gtx, &auth.typeClicks[index], authTypeLabel(authType), auth.typeName == authType, focused)
		}))
	}
	return layoutConnectedRow(gtx, kit.Tool().Surface, kit.Tool().Rule, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func (st *View) layoutAuthChoice(th *material.Theme, gtx layout.Context, click *widget.Clickable, text string, active bool) layout.Dimensions {
	return st.layoutAuthChoiceFocused(th, gtx, click, text, active, false)
}

func (st *View) layoutAuthChoiceFocused(th *material.Theme, gtx layout.Context, click *widget.Clickable, text string, active, focused bool) layout.Dimensions {
	gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		textColor := kit.Tool().Text
		if active || focused {
			textColor = kit.Tool().Accent
		}
		dimensions := layoutAuthTabBackground(gtx, active, click.Hovered(), func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				label := material.Body2(th, text)
				label.Font.Typeface = st.host.Face
				label.TextSize = kit.ThemeSp(th, 10)
				label.Color = textColor
				return kit.CenteredLabel(gtx, label)
			})
		})
		if focused {
			drawKeyboardFocusIndicator(gtx, dimensions.Size)
		}
		return dimensions
	})
}

func layoutAuthTabBackground(gtx layout.Context, active, hovered bool, content layout.Widget) layout.Dimensions {
	recording := op.Record(gtx.Ops)
	dimensions := content(gtx)
	call := recording.Stop()
	size := constrainRecordedSize(gtx, dimensions.Size)
	if size.X > 0 && size.Y > 0 {
		if active {
			paint.FillShape(gtx.Ops, kit.Tool().Selected, clip.Rect{Max: size}.Op())
		} else if hovered {
			paint.FillShape(gtx.Ops, kit.Tool().Hover, clip.Rect(image.Rect(0, 0, size.X, max(0, size.Y-1))).Op())
		}
		stack := clip.Rect{Max: size}.Push(gtx.Ops)
		call.Add(gtx.Ops)
		stack.Pop()
	} else {
		call.Add(gtx.Ops)
	}
	return layout.Dimensions{Size: size}
}

func (st *View) layoutAuthField(th *material.Theme, gtx layout.Context, caption string, editor *widget.Editor, hint, menuID string, trailing layout.Widget, secret bool, revealClick *widget.Clickable, revealed bool) layout.Dimensions {
	if secret && !revealed {
		editor.Mask = '•'
	} else {
		editor.Mask = 0
	}
	return kit.FixedHeight(gtx, editableFieldHeight(th, gtx), func(gtx layout.Context) layout.Dimensions {
		return layoutConnectedRow(gtx, kit.Tool().Field, kit.Tool().Rule, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					width := gtx.Dp(unit.Dp(82))
					gtx.Constraints.Min.X = width
					gtx.Constraints.Max.X = width
					label := material.Body2(th, caption)
					label.Font.Typeface = st.host.Face
					label.Font.Weight = font.Medium
					label.TextSize = kit.ThemeSp(th, 10)
					label.Color = kit.Tool().Accent
					return layout.Inset{Left: unit.Dp(9)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.InkCenteredLabel(gtx, label)
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
					return layoutURLField(gtx, gtx.Focused(editor), func(gtx layout.Context) layout.Dimensions {
						return layoutSingleLineEditor(th, gtx, st, menuID, editor, hint)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if revealClick == nil {
						return layout.Dimensions{}
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layoutCommandSeparator(gtx) }),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							label := "SHOW"
							if revealed {
								label = "HIDE"
							}
							return st.layoutAuthChoice(th, gtx, revealClick, label, false)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if trailing == nil {
						return layout.Dimensions{}
					}
					return trailing(gtx)
				}),
			)
		})
	})
}

func (st *View) layoutAuthLocationChoices(th *material.Theme, gtx layout.Context, auth *authEditorState, environmentEditor bool) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layoutCommandSeparator(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			focused := st.keyboardTargetFocused(gtx, keyRequestAuthLoc, 0)
			if environmentEditor {
				focused = st.keyboardTargetFocused(gtx, keyEnvAuthLocation, 0)
			}
			return st.layoutAuthChoiceFocused(th, gtx, &auth.headerClick, "Header", auth.apiKeyLocation() == httpclient.AuthInHeader, focused)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layoutCommandSeparator(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			focused := st.keyboardTargetFocused(gtx, keyRequestAuthLoc, 1)
			if environmentEditor {
				focused = st.keyboardTargetFocused(gtx, keyEnvAuthLocation, 1)
			}
			return st.layoutAuthChoiceFocused(th, gtx, &auth.queryClick, "Query", auth.apiKeyLocation() == httpclient.AuthInQuery, focused)
		}),
	)
}

func (st *View) layoutAuthMessageRow(th *material.Theme, gtx layout.Context, message string, click *widget.Clickable, action string) layout.Dimensions {
	return kit.FixedHeight(gtx, editableFieldHeight(th, gtx), func(gtx layout.Context) layout.Dimensions {
		return layoutConnectedRow(gtx, kit.Tool().Surface, kit.Tool().Rule, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					label := material.Body2(th, message)
					label.Font.Typeface = st.host.Face
					label.TextSize = kit.ThemeSp(th, 10)
					label.Color = kit.Tool().Hint
					return layout.Inset{Left: unit.Dp(9), Right: unit.Dp(9)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.CenteredLabel(gtx, label)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if click == nil || action == "" {
						return layout.Dimensions{}
					}
					return st.layoutAuthChoice(th, gtx, click, action, false)
				}),
			)
		})
	})
}
