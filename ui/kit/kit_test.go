// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package kit

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func testStyle() Style {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	return Style{Theme: th, Face: "Go"}
}

func testContext(router *input.Router, size image.Point) layout.Context {
	return layout.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(size),
		Now:         time.Unix(100, 0),
		Source:      router.Source(),
	}
}

func box(width, height int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(max(width, gtx.Constraints.Min.X), height)}
	}
}

func TestDialogIsCentredInItsArea(t *testing.T) {
	var body image.Point
	place := Dialog{Area: image.Rect(400, 0, 800, 600), Width: 200}.place(
		testContext(new(input.Router), image.Pt(800, 600)),
		func(gtx layout.Context) layout.Dimensions {
			body = gtx.Constraints.Max
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 84)}
		})
	if want := 200 - 2*int(DialogInset); body.X != want {
		t.Errorf("body is %d wide, want %d", body.X, want)
	}
	if got := place.rect; got.Dx() != 200 || got.Dy() != 84+2*int(DialogInset) {
		t.Errorf("dialog size %v", got.Size())
	}
	if got := place.rect; got.Min.X != 500 || got.Min.Y != (600-got.Dy())/2 {
		t.Errorf("dialog at %v, want it centred between 400 and 800", got.Min)
	}
}

func TestDialogNarrowsToItsAreaButStaysUsable(t *testing.T) {
	gtx := testContext(new(input.Router), image.Pt(500, 300))
	narrow := Dialog{Area: image.Rect(0, 0, 300, 300), Width: 390}.place(gtx, box(10, 40))
	if got := narrow.rect.Dx(); got != 300-2*int(DialogMargin) {
		t.Errorf("width %d in an area of 300", got)
	}
	least := Dialog{Area: image.Rect(0, 0, 120, 300), Width: 390, MinWidth: 220}.place(gtx, box(10, 40))
	if got := least.rect.Dx(); got != 220 {
		t.Errorf("width %d, want the minimum of 220", got)
	}
	if least.rect.Min.X < 0 {
		t.Errorf("dialog starts at %d, outside the window", least.rect.Min.X)
	}
}

func TestDialogTallerThanTheWindowStartsAtTheTop(t *testing.T) {
	place := Dialog{Width: 200}.place(testContext(new(input.Router), image.Pt(400, 100)), box(10, 500))
	if place.rect.Min.Y != 0 {
		t.Errorf("top at %d, want 0 so that the title stays visible", place.rect.Min.Y)
	}
}

func TestDialogBackdropKeepsClicksFromTheWindow(t *testing.T) {
	router := new(input.Router)
	var under, backdrop widget.Clickable
	frame := func() layout.Context {
		gtx := testContext(router, image.Pt(400, 300))
		under.Layout(gtx, box(400, 300))
		Dialog{Width: 200}.Layout(gtx, &backdrop, box(10, 40))
		router.Frame(gtx.Ops)
		return gtx
	}
	frame()
	router.Queue(
		pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(5, 5)},
		pointer.Event{Kind: pointer.Release, Position: f32.Pt(5, 5)},
	)
	gtx := testContext(router, image.Pt(400, 300))
	if under.Clicked(gtx) {
		t.Error("a click beside the dialog reached the window behind it")
	}
}

func TestActionsShareTheWidthWhenTheyDoNotFit(t *testing.T) {
	var a, b, c widget.Clickable
	actions := []Action{{Key: "a", Label: "Overwrite", Click: &a}, {Key: "b", Label: "Overwrite all of them", Click: &b}, {Key: "c", Label: "Abort", Click: &c}}
	gtx := testContext(new(input.Router), image.Pt(900, 40))
	gtx.Constraints.Min = image.Point{}
	style := testStyle()
	wide, _ := style.actionWidths(gtx, actions)
	if wide[1] <= wide[2] {
		t.Errorf("widths %v do not follow the labels", wide)
	}
	gtx.Constraints.Max.X = 200
	narrow, _ := style.actionWidths(gtx, actions)
	if narrow[0] != narrow[1] || narrow[1] != narrow[2] {
		t.Errorf("widths %v are not equal in a narrow dialog", narrow)
	}
	if total := narrow[0]*3 + 2*int(SpaceS); total > 200 {
		t.Errorf("buttons take %d of 200", total)
	}
}

func TestDisabledActionShowsNeitherDefaultNorHover(t *testing.T) {
	fill, line, _, ink := actionColors(Action{Default: true, Disabled: true}, 1, 1)
	if fill.A != 0 || line.A != 0 {
		t.Errorf("disabled button is drawn with fill %v and line %v", fill, line)
	}
	if ink != Colors().TextDisabled {
		t.Errorf("disabled label is %v", ink)
	}
	if fill, line, _, _ := actionColors(Action{Default: true}, 0, 0); fill.A == 0 || line.A == 0 {
		t.Error("the default button does not stand out")
	}
}

func TestActionLabelsAreReadableInEveryState(t *testing.T) {
	defer Use(Dark)
	for _, name := range Names() {
		Use(name)
		surface := Over(Colors().Window, Colors().Dialog)
		for _, action := range []Action{{}, {Default: true}, {Focused: true}, {Default: true, Focused: true}} {
			for _, hover := range []float32{0, 0.5, 1} {
				fill, _, _, ink := actionColors(action, hover, hover)
				if got := Contrast(Over(surface, fill), ink); got < readableText {
					t.Errorf("%s: %+v at hover %.1f has contrast %.2f", name, action, hover, got)
				}
			}
		}
	}
}

func TestTabLabelsAreReadableInEveryState(t *testing.T) {
	defer Use(Dark)
	for _, name := range Names() {
		Use(name)
		p := Colors()
		panel := Over(Over(p.Window, p.Dialog), p.Panel)
		for _, active := range []float32{0, 0.5, 1} {
			under := Over(panel, Fade(p.Segment, active))
			for _, tab := range []Tab{{Active: active}, {Active: active, Hover: 1}, {Active: active, Focus: 1}, {Active: active, Hover: 1, Pulse: 1, Focus: 1}} {
				fill, ink := tabColors(tab, active)
				if got := Contrast(Over(under, fill), ink); got < quietText {
					t.Errorf("%s: %+v has contrast %.2f", name, tab, got)
				}
			}
		}
	}
}

func TestTabWidthsFillANarrowStripExactly(t *testing.T) {
	gtx := testContext(new(input.Router), image.Pt(150, 30))
	tabs := []Tab{{Label: "Full mode"}, {Label: "Brief mode"}, {Label: "Status bar"}, {Label: "Other"}}
	total := 0
	for _, width := range testStyle().tabWidths(gtx, BodySize, tabs) {
		total += width
	}
	if total != 150 {
		t.Errorf("tabs take %d of 150", total)
	}
}

func TestAnimFadesBetweenTwoKeys(t *testing.T) {
	var anim Anim
	start := time.Unix(10, 0)
	anim.SetHover("a", start)
	if fill, moving := anim.Hover(start.Add(HoverDuration/2), "a"); !moving || fill < 0.4 || fill > 0.6 {
		t.Errorf("halfway in: %.2f, moving %v", fill, moving)
	}
	if fill, moving := anim.Hover(start.Add(HoverDuration), "a"); moving || fill != 1 {
		t.Errorf("at the end: %.2f, moving %v", fill, moving)
	}
	later := start.Add(time.Second)
	anim.SetHover("b", later)
	in, _ := anim.Hover(later.Add(HoverDuration/4), "b")
	out, _ := anim.Hover(later.Add(HoverDuration/4), "a")
	if in >= out {
		t.Errorf("early in the change the new key has %.2f and the old one %.2f", in, out)
	}
	anim.SetPulse("b", later)
	if fill, moving := anim.Pulse(later, "b"); !moving || fill != 1 {
		t.Errorf("pulse starts at %.2f, moving %v", fill, moving)
	}
	if fill, moving := anim.Pulse(later.Add(PulseDuration), "b"); moving || fill != 0 {
		t.Errorf("pulse ends at %.2f, moving %v", fill, moving)
	}
}

func TestStyleScalesTextWithTheInterfaceFont(t *testing.T) {
	style := testStyle()
	if got := style.Title("x").TextSize; got != TitleSize {
		t.Errorf("unscaled title is %v", got)
	}
	style.Scale = 1.5
	if got := style.Title("x").TextSize; got != TitleSize*1.5 {
		t.Errorf("scaled title is %v", got)
	}
	if got := style.Dp(100); got != 150 {
		t.Errorf("scaled width is %v", got)
	}
}

func TestChoiceGlidesFromTheOldValueToTheNew(t *testing.T) {
	var choice Choice
	keys := []string{"a", "b", "c"}
	value := "a"
	start := time.Unix(10, 0)
	if at, moving := choice.Position(start, value, keys); at != 0 || moving {
		t.Errorf("at rest: %.2f, moving %v", at, moving)
	}
	choice.Set(&value, "c", start)
	if value != "c" {
		t.Fatalf("value is %q", value)
	}
	middle := start.Add(SlideDuration / 2)
	if at, moving := choice.Position(middle, value, keys); !moving || at != 1 {
		t.Errorf("halfway: %.2f, moving %v", at, moving)
	}
	in, _ := choice.Fill(middle, value, "c")
	out, _ := choice.Fill(middle, value, "a")
	if in != 0.5 || out != 0.5 {
		t.Errorf("halfway the new value has %.2f and the old one %.2f", in, out)
	}
	if other, moving := choice.Fill(middle, value, "b"); other != 0 || !moving {
		t.Errorf("a value that is passed over has %.2f, moving %v", other, moving)
	}
	end := start.Add(SlideDuration)
	if at, moving := choice.Position(end, value, keys); at != 2 || moving {
		t.Errorf("at the end: %.2f, moving %v", at, moving)
	}
	if fill, moving := choice.Fill(end, value, "c"); fill != 1 || moving {
		t.Errorf("at the end the value has %.2f, moving %v", fill, moving)
	}
}

func TestChoiceMayBeTheEmptyValue(t *testing.T) {
	var choice Choice
	value := "any"
	start := time.Unix(10, 0)
	choice.Set(&value, "", start)
	if fill, moving := choice.Fill(start.Add(SlideDuration/2), value, "any"); fill != 0.5 || !moving {
		t.Errorf("the old value has %.2f, moving %v", fill, moving)
	}
	if fill, moving := choice.Fill(start.Add(SlideDuration), value, ""); fill != 1 || moving {
		t.Errorf("the empty value has %.2f, moving %v", fill, moving)
	}
}

func TestChoiceDrawsNoFramesAtRest(t *testing.T) {
	router := new(input.Router)
	style := testStyle()
	var choice Choice
	var clicks [2]widget.Clickable
	value := "a"
	options := []Option{{Key: "a", Label: "One", Click: &clicks[0]}, {Key: "b", Label: "Two", Click: &clicks[1]}}
	wakes := func(now time.Time) bool {
		gtx := testContext(router, image.Pt(400, 300))
		gtx.Constraints.Min = image.Point{}
		gtx.Now = now
		style.Choose(gtx, &choice, 22, BodySize, value, true, options)
		style.Nav(gtx, &choice, value, true, options)
		router.Frame(gtx.Ops)
		_, wake := router.WakeupTime()
		return wake
	}
	start := time.Unix(10, 0)
	if wakes(start) {
		t.Error("a strip at rest asks for another frame")
	}
	choice.Set(&value, "b", start)
	if !wakes(start.Add(SlideDuration / 2)) {
		t.Error("a moving strip does not ask for another frame")
	}
	if wakes(start.Add(SlideDuration)) {
		t.Error("the strip keeps drawing after it has arrived")
	}
}

func TestDialogNeverLeavesANarrowWindow(t *testing.T) {
	gtx := testContext(new(input.Router), image.Pt(200, 300))
	place := Dialog{Width: 390, MinWidth: 220}.place(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	if place.rect.Min.X < 0 || place.rect.Max.X > 200 {
		t.Errorf("the dialog covers %v of a window 200 wide", place.rect)
	}
}

func TestColumnWithoutActionsHasNoFooter(t *testing.T) {
	style := Style{Theme: material.NewTheme()}
	height := func(actions layout.Widget) int {
		gtx := testContext(new(input.Router), image.Pt(300, 300))
		gtx.Constraints.Min.Y = 0
		return style.Column(gtx, "Help", nil, actions).Size.Y
	}
	none := height(nil)
	empty := height(func(layout.Context) layout.Dimensions { return layout.Dimensions{} })
	if none >= empty {
		t.Errorf("without buttons the column is %d high, with a footer %d", none, empty)
	}
}

func TestWhenLeavesNoSpaceForWhatIsNotShown(t *testing.T) {
	row := func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(10, 10)}
	}
	height := func(show bool) int {
		gtx := testContext(new(input.Router), image.Pt(300, 300))
		gtx.Constraints.Min = image.Point{}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, When(show, SpaceS, row)).Size.Y
	}
	if got := height(false); got != 0 {
		t.Errorf("a hidden row takes %d", got)
	}
	if got := height(true); got != 14 {
		t.Errorf("a shown row with its gap takes %d, want 14", got)
	}
}

func TestColumnPutsItsButtonsAtTheRightEnd(t *testing.T) {
	router := new(input.Router)
	var save widget.Clickable
	size := image.Pt(500, 200)
	style := testStyle()
	frame := func() (clicked bool, height int) {
		gtx := testContext(router, size)
		gtx.Constraints.Min = image.Point{}
		clicked = save.Clicked(gtx)
		dims := style.Column(gtx, "Settings", nil, style.Actions(new(Anim), Action{Key: "save", Label: "Save", Click: &save}))
		router.Frame(gtx.Ops)
		return clicked, dims.Size.Y
	}
	_, height := frame()
	at := f32.Pt(495, float32(height-5))
	router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	if clicked, _ := frame(); !clicked {
		t.Error("the button is not at the right end")
	}
}
