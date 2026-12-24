package main

// Standard MyGo controls with VoxtMini's unified control corner radius.
//
// Pinned MyGo's built-in Button, PrimaryButton, TextInput, TextArea, Select,
// and Segmented hardcode style.Radius(6) (and style.Radius(4) on segments)
// instead of reading Theme.Radius. Every non-test view in app/ constructs
// these controls through the thin wrappers below so they consistently use
// px(t, radiusControl), while callers can still override the radius with a
// subsequent .Style(style.Radius(...)).

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func controlRadius() s.Attr {
	return s.Radius(px(curTheme(ui.Current()), radiusControl))
}

func uiButton[V ui.StringValue](label V) ui.Element {
	return ui.Button(label).Style(controlRadius())
}

func uiPrimaryButton[V ui.StringValue](label V) ui.Element {
	return ui.PrimaryButton(label).Style(controlRadius())
}

func uiTextInput(value *ui.Signal[string]) *ui.TextInputElement {
	el := ui.TextInput(value)
	el.Style(controlRadius())
	return el
}

func uiTextArea(value *ui.Signal[string]) *ui.TextAreaElement {
	el := ui.TextArea(value)
	el.Style(controlRadius())
	return el
}

func uiSelect[V ui.ListValue[string]](selected *ui.Signal[string], options V) ui.Element {
	return ui.Select(selected, options).Style(controlRadius())
}

func uiSegmented(selected *ui.Signal[int], labels ...string) *ui.ChoiceElement {
	t := curTheme(ui.Current())
	ch := ui.Segmented(selected, labels...)
	ch.Style(s.Radius(px(t, radiusControl)))
	inner := s.Radius(px(t, nestedRadius(radiusControl, 2)))
	for i := range labels {
		ch.Choice(i).Style(inner)
	}
	return ch
}
