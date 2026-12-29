// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package httpview

import (
	"image"
	"image/color"
	"sort"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"hexone/httpclient"
	"hexone/ui/kit"
)

func (st *View) addEnvironment() bool {
	if st == nil || st.file == nil {
		return false
	}
	name := "environment"
	for suffix := 2; ; suffix++ {
		exists := false
		for _, environment := range st.file.Environments {
			if strings.EqualFold(environment.Name, name) {
				exists = true
				break
			}
		}
		if !exists {
			break
		}
		name = "environment-" + strconv.Itoa(suffix)
	}
	st.file.Environments = append(st.file.Environments, httpclient.Environment{Name: name, Variables: map[string]string{}})
	st.environment = len(st.file.Environments) - 1
	st.dirty = true
	st.status = "added " + name
	return true
}

func (st *View) openEnvironmentEditor(index int, focusName bool) bool {
	if st == nil || st.file == nil || index < 0 || index >= len(st.file.Environments) {
		return false
	}
	st.finishTreeRename(false)
	environment := st.file.Environments[index]
	st.environment = index
	st.envEditorIndex = index
	st.envEditorNameEd.SetText(environment.Name)
	st.envEditorVarsEd.SetText(formatEnvironmentVariables(environment.Variables))
	st.environmentAuth.set(environment.Auth, false)
	st.envEditorOpen = true
	st.envMenuOpen = false
	st.methodMenuOpen = false
	st.envEditorFocus = "variables"
	st.keyboardTarget = httpKeyboardTarget{kind: keyEnvVariables}
	if focusName {
		st.envEditorNameEd.SetCaret(0, st.envEditorNameEd.Len())
		st.envEditorFocus = "name"
		st.keyboardTarget = httpKeyboardTarget{kind: keyEnvName}
	}
	return true
}

func (st *View) closeEnvironmentEditor() {
	if st == nil {
		return
	}
	st.envEditorOpen = false
	st.envEditorFocus = ""
	st.keyboardTarget = httpKeyboardTarget{kind: keyEnvironmentGroup}
}

func (st *View) saveEnvironmentEditor() bool {
	if st == nil || !st.envEditorOpen || st.file == nil || st.envEditorIndex < 0 || st.envEditorIndex >= len(st.file.Environments) {
		return false
	}
	environment := &st.file.Environments[st.envEditorIndex]
	name := strings.TrimSpace(st.envEditorNameEd.Text())
	if name == "" {
		name = environment.Name
	}
	variables := parseEnvironmentVariables(st.envEditorVarsEd.Text())
	auth := st.environmentAuth.value(false)
	changed := environmentEditorDirty(st)
	auth.CredentialID = environment.Auth.CredentialID
	environment.Name = name
	environment.Variables = variables
	environment.Auth = auth
	st.environment = st.envEditorIndex
	st.closeEnvironmentEditor()
	if changed {
		st.dirty = true
		st.status = "saved environment " + name
		_ = st.saveCollections()
	}
	return changed
}

func environmentEditorDirty(st *View) bool {
	if st == nil || !st.envEditorOpen || st.file == nil || st.envEditorIndex < 0 || st.envEditorIndex >= len(st.file.Environments) {
		return false
	}
	environment := st.file.Environments[st.envEditorIndex]
	name := strings.TrimSpace(st.envEditorNameEd.Text())
	if name == "" {
		name = environment.Name
	}
	variables := parseEnvironmentVariables(st.envEditorVarsEd.Text())
	auth := st.environmentAuth.value(false)
	return environment.Name != name ||
		formatEnvironmentVariables(environment.Variables) != formatEnvironmentVariables(variables) ||
		!authEditorValueEqual(environment.Auth, auth)
}

func formatEnvironmentVariables(variables map[string]string) string {
	if len(variables) == 0 {
		return ""
	}
	keys := make([]string, 0, len(variables))
	for key := range variables {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		lines = append(lines, key+"="+variables[key])
	}
	return strings.Join(lines, "\n")
}

func parseEnvironmentVariables(text string) map[string]string {
	variables := make(map[string]string)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			continue
		}
		variables[key] = strings.TrimSpace(value)
	}
	return variables
}

func (st *View) handleEnvironmentEditor(gtx layout.Context) {
	if st == nil || !st.envEditorOpen {
		return
	}
	previousAuthType := st.environmentAuth.typeName
	previousAuthLocation := st.environmentAuth.apiKeyLocation()
	if handleAuthEditorClicks(gtx, &st.environmentAuth, false) {
		switch {
		case previousAuthType != st.environmentAuth.typeName:
			st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyEnvAuthTab})
		case previousAuthLocation != st.environmentAuth.apiKeyLocation():
			st.focusKeyboardTarget(gtx, httpKeyboardTarget{kind: keyEnvAuthLocation})
		}
	}
	for st.envEditorAddClick.Clicked(gtx) {
		appendEditorLine(&st.envEditorVarsEd, "key=value")
		st.envEditorFocus = "variables"
		st.keyboardTarget = httpKeyboardTarget{kind: keyEnvVariables}
		gtx.Execute(op.InvalidateCmd{})
	}
	for st.envEditorSaveClick.Clicked(gtx) {
		st.saveEnvironmentEditor()
		gtx.Execute(key.FocusCmd{})
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	for st.envEditorCancelClick.Clicked(gtx) {
		st.closeEnvironmentEditor()
		gtx.Execute(key.FocusCmd{})
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	for {
		eventValue, ok := st.envEditorNameEd.Update(gtx)
		if !ok {
			break
		}
		if _, ok := eventValue.(widget.SubmitEvent); ok {
			st.envEditorFocus = "variables"
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	for {
		if _, ok := st.envEditorVarsEd.Update(gtx); !ok {
			break
		}
	}
	anyMods := ^key.Modifiers(0)
	editors := []*widget.Editor{
		&st.envEditorNameEd,
		&st.envEditorVarsEd,
		&st.environmentAuth.usernameEd,
		&st.environmentAuth.passwordEd,
		&st.environmentAuth.tokenEd,
		&st.environmentAuth.apiKeyNameEd,
		&st.environmentAuth.apiKeyValueEd,
	}
	filters := make([]event.Filter, 0, len(editors)*4)
	for _, editor := range editors {
		filters = append(filters,
			key.Filter{Focus: editor, Name: key.NameEscape, Optional: anyMods},
			key.Filter{Focus: editor, Name: key.NameEnter, Required: key.ModCtrl, Optional: anyMods},
			key.Filter{Focus: editor, Name: key.NameReturn, Required: key.ModCtrl, Optional: anyMods},
		)
	}
	for {
		eventValue, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		keyEvent, ok := eventValue.(key.Event)
		if !ok || keyEvent.State != key.Press {
			continue
		}
		if keyEvent.Name == key.NameEscape {
			st.closeEnvironmentEditor()
		} else {
			st.saveEnvironmentEditor()
		}
		gtx.Execute(key.FocusCmd{})
		gtx.Execute(op.InvalidateCmd{})
		return
	}
}

func appendEditorLine(editor *widget.Editor, line string) {
	if editor == nil || line == "" {
		return
	}
	text := strings.TrimRight(editor.Text(), "\n")
	if text != "" {
		text += "\n"
	}
	editor.SetText(text + line)
}

func (st *View) layoutEnvironmentLine(th *material.Theme, gtx layout.Context, typeface font.Typeface, environmentName string) layout.Dimensions {
	return layoutCollectionWirePanel(gtx, kit.Tool().Panel, kit.Tool().Rule, false, -1, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(19), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			controlHeight := min(gtx.Constraints.Max.Y, max(gtx.Dp(unit.Dp(22)), gtx.Sp(kit.ThemeSp(th, 10))+gtx.Dp(unit.Dp(8))))
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.FixedHeight(gtx, controlHeight, func(gtx layout.Context) layout.Dimensions {
						return st.layoutEnvironmentChooser(th, gtx, typeface, environmentName)
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 1)}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.FixedHeight(gtx, controlHeight, func(gtx layout.Context) layout.Dimensions {
						return st.layoutWireActionTooltipFocused(th, gtx, typeface, &st.addCollectionClick, "[ + ]", "New collection", st.keyboardTargetFocused(gtx, keyEnvironmentGroup, 2))
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.FixedHeight(gtx, controlHeight, func(gtx layout.Context) layout.Dimensions {
						return st.layoutWireActionTooltipFocused(th, gtx, typeface, &st.addRequestClick, "[ + ]", "New request", st.keyboardTargetFocused(gtx, keyEnvironmentGroup, 3))
					})
				}),
			)
		})
	})
}

func (st *View) layoutEnvironmentChooser(th *material.Theme, gtx layout.Context, typeface font.Typeface, environmentName string) layout.Dimensions {
	bg := kit.Tool().Panel
	segment := func(click *widget.Clickable, text string, focused bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			segmentBG := bg
			textColor := kit.Tool().Text
			if click.Hovered() {
				segmentBG = kit.Tool().Hover
				textColor = kit.Tool().Accent
			}
			return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				pointer.CursorPointer.Add(gtx.Ops)
				dimensions := kit.Fill(gtx, segmentBG, func(gtx layout.Context) layout.Dimensions {
					label := material.Body2(th, text)
					label.Font.Typeface = typeface
					label.Font.Weight = font.Medium
					label.TextSize = kit.ThemeSp(th, 10)
					label.Color = textColor
					return layout.Inset{Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.InkCenteredLabel(gtx, label)
					})
				})
				if focused {
					drawKeyboardFocusIndicator(gtx, dimensions.Size)
				}
				return dimensions
			})
		}
	}
	literal := func(text string, textColor color.NRGBA) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			label := material.Body2(th, text)
			label.Font.Typeface = typeface
			label.Font.Weight = font.Medium
			label.TextSize = kit.ThemeSp(th, 10)
			label.Color = textColor
			return kit.Fill(gtx, bg, func(gtx layout.Context) layout.Dimensions {
				return kit.InkCenteredLabel(gtx, label)
			})
		})
	}
	dimensions := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		literal("[", kit.Tool().Text),
		layout.Rigid(segment(&st.envClick, "ENV: "+environmentName+" ▾", st.keyboardTargetFocused(gtx, keyEnvironmentGroup, 0))),
		literal("|", kit.Tool().Rule),
		layout.Rigid(segment(&st.addEnvironmentClick, "+", st.keyboardTargetFocused(gtx, keyEnvironmentGroup, 1))),
		literal("]", kit.Tool().Text),
	)
	if st.envClick.Hovered() {
		st.deferActionTooltip(th, gtx, dimensions.Size, "Double-click to edit")
	} else if st.addEnvironmentClick.Hovered() {
		st.deferActionTooltip(th, gtx, dimensions.Size, "New environment")
	}
	return dimensions
}

func (st *View) layoutEnvironmentEditor(th *material.Theme, gtx layout.Context) layout.Dimensions {
	return kit.Fill(gtx, kit.Tool().Surface, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.FixedHeight(gtx, st.host.LayoutStripHeight(gtx), func(gtx layout.Context) layout.Dimensions {
					dimensions, _ := layoutWireLinePanel(gtx, kit.Tool().Surface, kit.Tool().Rule, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layoutWireLabelTight(th, gtx, st.host.Face, "[ ENVIRONMENT ]", kit.Tool().Accent, kit.Tool().Surface)
								}),
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 1)}
								}),
							)
						})
					})
					return dimensions
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.FixedHeight(gtx, editableFieldHeight(th, gtx), func(gtx layout.Context) layout.Dimensions {
					return layoutConnectedRow(gtx, kit.Tool().Field, kit.Tool().Rule, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								label := material.Body2(th, "NAME")
								label.Font.Typeface = st.host.Face
								label.Font.Weight = font.Medium
								label.TextSize = kit.ThemeSp(th, 10)
								label.Color = kit.Tool().Accent
								return layout.Inset{Left: unit.Dp(9), Right: unit.Dp(9)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return kit.InkCenteredLabel(gtx, label)
								})
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if st.envEditorFocus == "name" {
									st.envEditorFocus = ""
									gtx.Execute(key.FocusCmd{Tag: &st.envEditorNameEd})
								}
								gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
								return layoutURLField(gtx, gtx.Focused(&st.envEditorNameEd), func(gtx layout.Context) layout.Dimensions {
									return layoutSingleLineEditor(th, gtx, st, "http-environment-name", &st.envEditorNameEd, "environment name")
								})
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layoutCommandSeparator(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return st.layoutFlatCommandButton(th, gtx, "env-editor-cancel", &st.envEditorCancelClick, "CANCEL", unit.Dp(64), kit.Tool().Text, false)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layoutCommandSeparator(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return st.layoutFlatSaveButton(gtx, "env-editor-save", &st.envEditorSaveClick, environmentEditorDirty(st))
							}),
						)
					})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				fieldRows := 1
				if st.environmentAuth.typeName == httpclient.AuthBasic || st.environmentAuth.typeName == httpclient.AuthAPIKey {
					fieldRows = 2
				}
				height := inlineTabHeight(th, gtx) + fieldRows*editableFieldHeight(th, gtx)
				return kit.FixedHeight(gtx, height, func(gtx layout.Context) layout.Dimensions {
					return st.layoutAuthEditor(th, gtx, &st.environmentAuth, false, st.envEditorNameEd.Text(), "environment-auth")
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				count := len(parseEnvironmentVariables(st.envEditorVarsEd.Text()))
				return kit.FixedHeight(gtx, max(gtx.Dp(unit.Dp(26)), gtx.Sp(kit.ThemeSp(th, 10))+gtx.Dp(unit.Dp(10))), func(gtx layout.Context) layout.Dimensions {
					dimensions, _ := layoutWireLinePanel(gtx, kit.Tool().Surface, kit.Tool().Rule, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layoutWireLabelTight(th, gtx, st.host.Face, "[ VARIABLES: "+strconv.Itoa(count)+" ]", kit.Tool().Accent, kit.Tool().Surface)
								}),
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 1)}
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return st.layoutWireActionTooltip(th, gtx, st.host.Face, &st.envEditorAddClick, "[ + ]", "Add parameter")
								}),
							)
						})
					})
					return dimensions
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if st.envEditorFocus == "variables" {
					st.envEditorFocus = ""
					gtx.Execute(key.FocusCmd{Tag: &st.envEditorVarsEd})
				}
				return layoutMultilineEditor(th, gtx, st, "http-environment-variables", &st.envEditorVarsEd, &st.envEditorScrollbar, "base_url=https://api.example.test\ntoken=secret", false)
			}),
		)
	})
}
