package main

// The ActNow family's sound picker (v2, 10-20): a pop-up button with the
// chosen sound that opens a compact panel: on top a search field (names,
// descriptions, tags), the type menu (All, Suggested, each group of the
// family's sounds, macOS's system sounds) and the volume button (a menu of
// VolumeSteps, the current one checked; its icon muted, low or high);
// under them one line per sound: ▶ (Solar's turntable-music-note
// line-duotone, in the accent while it plays, a click again stops it),
// the name and its type in a lighter tone, ✓ on the chosen one. Clicking
// a name chooses and plays it; the panel stays open while the user tries
// sounds. The panel is soundPanelW wide; the type and volume buttons share
// one face. The same picker in every family app, in its own tokens.

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/actnowkit/sounds"
)

// soundPickerSpec is what a sound picker shows and does.
type soundPickerSpec struct {
	Name    string  // the button's accessible name ("Pick Sound")
	Width   float32 // the button's width in DIPs (0: soundPickerW)
	Event   sounds.Event
	Choice  string // the event's choice now
	Off     bool   // sounds are off: the button dims (the panel still opens)
	Volume  int    // percent
	Catalog *sounds.Catalog
	System  []string                   // macOS's system sounds
	Label   func(choice string) string // a choice's name
	Choose  func(choice string)
	Preview func(choice string)
	// Stop stops the preview (nil: none); Playing is the choice a preview
	// plays and how long it has left ("" none; nil: ▶ shows no state).
	Stop    func()
	Playing func() (choice string, left time.Duration)
	// SetVolume sets the volume (nil: the panel has no volume button).
	SetVolume func(percent int)
	// State holds the panel's open, filter and search signals across
	// parent rebuilds (nil: made per component).
	State      *soundPickerState
	menuMotion style.Attr
}

// soundPickerState is a picker's panel: open, the type (pickSuggested,
// pickAll, pickSystem or a group's id) and the search text.
type soundPickerState struct {
	open  *ui.Signal[bool]
	view  *ui.Signal[string]
	query *ui.Signal[string]
	rev   *ui.Signal[uint64]
}

func (st *soundPickerState) init() {
	if st.open == nil {
		st.open = ui.NewSignal(false)
	}
	if st.view == nil {
		st.view = ui.NewSignal(pickSuggested)
	}
	if st.query == nil {
		st.query = ui.NewSignal("")
	}
	if st.rev == nil {
		st.rev = ui.NewSignal[uint64](0)
	}
}

func (st *soundPickerState) bump() {
	if st.rev != nil {
		st.rev.Set(st.rev.Peek() + 1)
	}
}

const (
	pickSuggested = ""
	pickAll       = "*all"
	pickSystem    = "*macos"
)

// soundPicker is the button and its panel.
func (a *app) soundPicker(sp soundPickerSpec) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	label := sp.Label(sp.Choice)
	w := sp.Width
	if w == 0 {
		w = soundPickerW
	}
	st := sp.State
	if st == nil {
		st = &soundPickerState{}
	}
	st.init()
	sp.menuMotion = a.popupMotion()
	b := ui.ButtonBase().Key("btn").Style(
		style.Width(px(t, w)), style.Height(px(t, 26)),
		style.Padding(0, px(t, 8)), style.Gap(px(t, 6)),
		style.Align(style.Center), style.Radius(px(t, radiusControl)),
		style.Background(k.Hover),
		style.Hover(style.Background(k.Pressed)),
		style.NoShrink(true),
	).Label(sp.Name).Value(label).Tooltip(label)
	b.OnClick(func() {
		st.open.Set(!st.open.Peek())
	})
	b.Children(func() {
		v := ui.Text(label).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Grow(1))
		mark := k.Text2
		if sp.Off {
			v.Style(style.TextColor(k.Text3))
			mark = k.Text3
		}
		ui.Icon(icons.AltArrowDown.Linear).Style(style.Width(px(t, 13)), style.Height(px(t, 13)), style.TextColor(mark))
	})
	// Its rows sit sp2 in: radiusDialog keeps them concentric (ui_tokens.go).
	ui.PopoverBase(b, st.open, func(panel ui.Element) {
		panel.Key("panel").Style(
			a.panelMotion(st.open),
			style.Width(px(t, soundPanelW)),
			style.Padding(px(t, sp2)),
			style.Radius(px(t, radiusDialog)),
			style.Background(k.Bg),
			style.BorderWidth(1), style.BorderColor(k.Line),
			style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Color: style.RGBA(0, 0, 0, 0.18)}),
		).Label(i18n.T("Sounds")).Children(func() {
			ui.Column().Style(style.Gap(px(t, 6))).Children(func() { soundPanel(sp, st) })
		})
	})
}

// soundViewName names a type of the menu.
func soundViewName(sp soundPickerSpec, view, lang string) string {
	switch view {
	case pickAll:
		return i18n.T("All")
	case pickSuggested:
		return i18n.T("Suggested")
	case pickSystem:
		return i18n.T("macOS")
	}
	return sp.Catalog.GroupName(view, lang)
}

// soundPanel is the panel's content: the top line, then the list.
func soundPanel(sp soundPickerSpec, st *soundPickerState) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	lang := i18n.Locale()
	cat := sp.Catalog
	ui.Row().Key("top").Style(style.Gap(px(t, 6)), style.Align(style.Center)).Children(func() {
		// The field keeps its accessible name; its placeholder is short, so
		// that the top line fits soundPanelW.
		searchField("sound-q", st.query, i18n.T("Search sounds"), 0).Placeholder(i18n.T("Search")).AutoFocus() // type to search at once
		ui.Dynamic(func() {
			_ = st.view.Get()
			soundTypeMenu(sp, st, lang)
		})
		if sp.SetVolume != nil {
			soundVolumeMenu(sp)
		}
	})
	// One expiry per preview, independent of filtering. Replacing the
	// preview or closing the panel retires it. Only the changed play
	// buttons follow the selection; playback doesn't rebuild the list.
	current := ui.NewSignal("")
	if sp.Playing != nil {
		ui.Watch(st.rev.Get, func(_, _ uint64) {
			choice, left := sp.Playing()
			current.Set(choice)
			if choice != "" {
				ui.OnCleanup(c.After(left, st.bump))
			}
		})
	}
	playing := ui.NewSelector(current)
	ui.ScrollView().Key("list").Style(style.MaxHeight(px(t, 300))).Children(func() {
		ui.Dynamic(func() {
			view := st.view.Get()
			if cat == nil && view != pickSystem {
				view = pickSystem
			}
			q := strings.TrimSpace(st.query.Get())
			ui.Column().Style(style.Gap(px(t, 1))).Children(func() {
				rows := 0
				row := func(choice, name, kind string) {
					rows++
					soundRow(sp, st, choice, name, kind, playing)
				}
				switch {
				case view == pickSystem:
					lq := strings.ToLower(q)
					for _, n := range sp.System {
						if lq == "" || strings.Contains(strings.ToLower(n), lq) {
							row(sounds.System(n), n, i18n.T("macOS"))
						}
					}
				default:
					var list []sounds.Sound
					switch {
					case view == pickSuggested && q == "":
						row(sounds.None, i18n.T("None"), "")
						list = cat.Suggested(sp.Event)
					case view == pickAll || view == pickSuggested:
						if q == "" {
							row(sounds.None, i18n.T("None"), "")
						}
						list = cat.Filter(sounds.Filter{Query: q})
					default:
						list = cat.Filter(sounds.Filter{Group: view, Query: q})
					}
					for _, s := range list {
						row(s.ID, s.Name.In(lang), cat.GroupName(s.Group, lang))
					}
				}
				if rows == 0 {
					ui.Text(i18n.T("No sounds match")).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text3), style.Padding(px(t, 10), px(t, 8)))
				}
			})
		})
	})
}

// soundMenuButton is the face of the panel's two menu buttons, the type
// and the volume: the trigger's look (its fill, corners, height and
// padding), darker under the pointer and while pressed.
func soundMenuButton(key, label, value string) ui.Element {
	c := ui.Current()
	t := c.Theme()
	k := tok(t)
	return ui.ButtonBase().Key(key).Style(
		style.Height(px(t, 28)),
		style.Padding(0, px(t, 8)),
		style.Gap(px(t, 4)),
		style.Align(style.Center), style.Justify(style.Center),
		style.Radius(px(t, radiusControl)),
		style.Background(k.Hover),
		style.Hover(style.Background(k.Pressed)),
		style.Pressed(style.Background(k.Pressed)),
		style.NoShrink(true),
	).Label(label).Value(value).Tooltip(label + " " + value)
}

// soundTypeMenu is the type menu: All, Suggested, each group, macOS; as
// wide as its value.
func soundTypeMenu(sp soundPickerSpec, st *soundPickerState, lang string) {
	c := ui.Current()
	t := c.Theme()
	k := tok(t)
	cur := soundViewName(sp, st.view.Peek(), lang)
	b := soundMenuButton("type", i18n.T("Type"), cur).Style(style.MaxWidth(px(t, 112)))
	b.Children(func() {
		ui.Text(cur).Style(style.FontSize(px(t, fsCaption)), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
		ui.Icon(icons.AltArrowDown.Linear).Style(style.Width(px(t, 12)), style.Height(px(t, 12)), style.TextColor(k.Text2))
	})
	b.Menu(func(m *ui.Menu) {
		m.Style(sp.menuMotion)
		var views []string
		if sp.Catalog != nil {
			views = append(views, pickAll, pickSuggested)
			for _, g := range sp.Catalog.Groups {
				views = append(views, g.ID)
			}
		}
		if len(sp.System) > 0 {
			views = append(views, pickSystem)
		}
		for i, v := range views {
			v := v
			if i == 2 || v == pickSystem {
				m.Separator()
			}
			m.Item(soundViewName(sp, v, lang)).Checked(v == st.view.Peek()).OnClick(func() {
				st.view.Set(v)
			})
		}
	})
}

// soundVolumeMenu is the volume button, in the type menu's face: its icon
// says the level, its menu lists VolumeSteps loudest first, the current
// one checked.
func soundVolumeMenu(sp soundPickerSpec) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	cur := sounds.NearestVolumeStep(sp.Volume)
	ic := icons.VolumeLoud
	switch sounds.VolumeLevel(cur) {
	case 0:
		ic = icons.VolumeCross
	case 1:
		ic = icons.VolumeSmall
	}
	b := soundMenuButton("volume", i18n.T("Volume"), fmt.Sprintf("%d%%", cur))
	b.Children(func() {
		ui.Icon(ic.Linear).Style(style.Width(px(t, 16)), style.Height(px(t, 16)), style.TextColor(k.Text2))
	})
	b.Menu(func(m *ui.Menu) {
		m.Style(sp.menuMotion)
		for i := len(sounds.VolumeSteps) - 1; i >= 0; i-- {
			v := sounds.VolumeSteps[i]
			label := fmt.Sprintf("%d%%", v)
			if v == 0 {
				label = i18n.T("Mute")
			}
			m.Item(label).Checked(v == cur).OnClick(func() {
				sp.SetVolume(v)
			})
		}
	})
}

// soundRow is one choice on one line: ▶ plays it (stops it while it
// plays); its name chooses and plays it; its type follows in a lighter
// tone; ✓ marks the chosen one.
func soundRow(sp soundPickerSpec, st *soundPickerState, choice, name, kind string, current *ui.Selector[string]) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	chosen := choice == sp.Choice
	ui.Row().Key("row-"+choice).Style(style.Gap(px(t, 2)), style.Align(style.Center)).Children(func() {
		if choice != sounds.None {
			playing := func() bool { return current.Is(choice) }
			tip := func() string {
				if playing() {
					return i18n.T("Stop %s", name)
				}
				return i18n.T("Play %s", name)
			}
			p := ghostBase().Key("play").Style(
				style.Width(px(t, 26)), style.Height(px(t, 26)),
				style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
				style.TextColor(k.Text2),
				style.Hover(style.TextColor(k.Text)),
				style.When(playing, style.Background(k.AccentSoft), style.TextColor(k.AccentInk)),
			).Label(tip).Tooltip(tip).Selected(playing)
			p.Children(func() {
				ui.Icon(icons.TurntableMusicNoteLineDuotone.Linear).Style(style.Width(px(t, 15)), style.Height(px(t, 15)))
			})
			p.OnClick(func() {
				if playing() && sp.Stop != nil {
					sp.Stop()
				} else {
					sp.Preview(choice)
				}
				st.bump()
			})
		} else {
			ui.Box().Style(style.Width(px(t, 26)), style.Height(px(t, 26)), style.NoShrink(true))
		}
		r := ui.ButtonBase().Key("pick").Style(
			style.Grow(1), style.MinWidth(0),
			style.Height(px(t, 26)),
			style.Padding(0, px(t, 8)), style.Gap(px(t, 6)),
			style.Align(style.Center), style.Radius(px(t, radiusControl)),
			style.Hover(style.Background(k.Hover)),
		).Label(name).Selected(chosen)
		if chosen {
			r.Style(style.Background(k.Pressed))
		}
		r.OnClick(func() {
			sp.Choose(choice)
			if choice != sounds.None {
				sp.Preview(choice)
			}
			st.bump()
		})
		r.Children(func() {
			ui.Text(name).Style(style.TextColor(k.Text), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1))
			if kind != "" {
				ui.Text(kind).Style(style.FontSize(px(t, fsMicro)), style.TextColor(k.Text3), style.SingleLine(true), style.NoShrink(true))
			}
			ui.Box().Style(style.Grow(1))
			if chosen {
				ui.Icon(icons.Check.Linear).Style(style.Width(px(t, 14)), style.Height(px(t, 14)), style.TextColor(k.AccentInk))
			}
		})
	})
}

// soundPanelW is the panel's width in DIPs, the same in every family app,
// measured (10-20): the widest top line is the search field at its least
// (120, with its short placeholder), the type menu showing "Suggested"
// (97) and the volume button (32), with the gaps, the padding and the
// border: 279. The longest sound with its type ("Downlink Progress",
// "大功告成 进度") needs 194.
const soundPanelW = 280

// soundPickerW is the picker button's width.
const soundPickerW = 176
