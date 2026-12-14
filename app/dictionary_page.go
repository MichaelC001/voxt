package main

// The Dictionary page (/dictionary): the user's terms, kept by hand.
// Each term has the spelling it must have, aliases (what speech
// recognition tends to hear instead), a note, a switch, a category and,
// optionally, the App enhancement group it is for. Terms go to the
// speech model as hints (dict.Hints, the most used first) and to the
// language model as a glossary (compose.Glossary); the switches at the
// top say where. Search, sort (A to Z or most used), add, edit, delete,
// categories (dictionary_cats.go), and import or export CSV and plain
// text (dictionary_io.go, internal/dict).
//
// The page keeps the terms of its search and the categories in memory,
// read in the background when it shows and after each change; sessions
// read the store themselves, so a change applies to the next one.

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/dict"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

// dictionaryState is the Dictionary page's view state.
type dictionaryState struct {
	dv dictView
}

type dictView struct {
	query string
	// list holds the terms read for listFor (the search), cats the
	// categories; seq numbers the reads: only the last one lands.
	list    []store.Term
	items   []dictItem // rebuilt only on read, sort or collapse; no translated labels
	cats    []store.Category
	listFor string
	read    bool
	seq     int
	loading bool
	err     string
	total   int // terms in the dictionary (the last read without a search)
	// byUse sorts each category's terms by use (the sort menu's "Most
	// used"); collapsed are the categories closed (by id, "" the
	// default one). Both for this run only.
	byUse     bool
	collapsed map[string]bool
	// Each dialog owns one draft until dismissed. A save may outlive it.
	edit   *termEdit
	cat    *catEdit
	delCat *store.Category
	// importing: an import runs.
	importing bool
}

// Test seams: the file dialogs of Import and Export.
var (
	chooseImportFile = func(a *app, then func(string)) {
		go func() {
			files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: i18n.T("Import terms"),
				Filters: []mygo.FileFilter{{Name: i18n.T("Dictionary (CSV or text)"), Extensions: []string{"csv", "txt"}}}})
			if err != nil || len(files) == 0 {
				return
			}
			a.post(func() { then(files[0]) })
		}()
	}
	chooseExportFile = func(a *app, name string, then func(string)) {
		go func() {
			dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, Title: i18n.T("Export terms"), DefaultPath: name,
				Filters: []mygo.FileFilter{{Name: strings.ToUpper(filepath.Ext(name)[1:]), Extensions: []string{filepath.Ext(name)[1:]}}}})
			if err != nil || dst == "" {
				return
			}
			a.post(func() { then(dst) })
		}()
	}
)

// dictShown runs when the router goes to the page (pageShown).
func (a *app) dictShown() { a.loadDict() }

// loadDict reads the terms of the search and the categories in the
// background.
func (a *app) loadDict() {
	d := &a.dv
	d.seq++
	d.loading = true
	seq, q := d.seq, strings.TrimSpace(d.query)
	repo := a.lib.store.Dictionary()
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		list, err := repo.List(ctx, q)
		var cats []store.Category
		if err == nil {
			cats, err = repo.Categories(ctx)
		}
		a.post(func() {
			d := &a.dv
			if seq != d.seq {
				return
			}
			d.loading, d.read, d.listFor = false, true, q
			d.items = nil
			if err != nil {
				d.err = err.Error()
				return
			}
			d.list, d.cats, d.err = list, cats, ""
			if q == "" {
				d.total = len(list)
			}
		})
	})
}

// writeDict runs a single edit or deletion off the UI thread.
func (a *app) writeDict(write func(context.Context, store.Dictionary) error, done func(error)) {
	repo := a.lib.store.Dictionary()
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := write(ctx, repo)
		a.post(func() { done(err) })
	})
}

// pageHeaderSwitch pairs a setting switch with its current state.
func (a *app) pageHeaderSwitch(key, label string, field *bool, set func(*settings.Settings, bool)) {
	state := i18n.T("Off")
	if *field {
		state = i18n.T("On")
	}
	caption(state).Style(style.SingleLine(true))
	a.settingSwitch(field, set).Key(key).Label(label).Tooltip(label)
}

func (a *app) dictionaryPage() {
	c := ui.Current()
	t := curTheme(c)
	d := &a.dv
	if !d.read && !d.loading {
		a.loadDict()
	}
	pageHeaderTip(i18n.T("Dictionary"), i18n.T("Recognition and clean-up write these as spelled here."), func() {
		if d.total > 0 {
			caption(i18n.N(d.total, "%d term", "%d terms", d.total)).Style(style.SingleLine(true))
		}
		a.pageHeaderSwitch("dict-on", i18n.T("Use the dictionary"), &a.prefs.Dictionary.Enabled,
			func(s *settings.Settings, on bool) { s.Dictionary.Enabled = on })
		a.moreMenu("", func(m *ui.Menu) {
			m.Item(i18n.T("New category")).OnClick(func() {
				a.openCategory(store.Category{})
			})
			m.Item(i18n.T("Import")).OnClick(a.importTerms)
			m.Item(i18n.T("Export as CSV")).OnClick(func() {
				a.exportTerms(dict.CSV)
			})
			m.Item(i18n.T("Export as text")).OnClick(func() {
				a.exportTerms(dict.Text)
			})
		}).Key("dict-more")
		primaryIconButton(icons.Add, i18n.T("Add term")).Key("dict-add").OnClick(func() {
			a.openTerm(store.Term{Enabled: true})
		})
	})
	ui.Column().Style(style.Padding(px(t, sp1), px(t, sp6), px(t, sp2)), style.Gap(px(t, sp2)), style.NoShrink(true)).Children(func() {
		ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center), style.Wrap(true)).Children(func() {
			qSig := bindSig(a, &d.query)
			searchField("dict-search", qSig, i18n.T("Search terms"), px(t, 320)).OnChange(func() {
				d.query = qSig.Peek()
				a.loadDict()
			}).Label(i18n.T("Search the dictionary"))
			a.dictSort()
			a.dictSwitches()
		})
		if !a.prefs.Dictionary.Enabled {
			notice("dict-off", noticeInfo, i18n.T("The dictionary is off."), "", nil, nil)
		}
		if d.err != "" {
			notice("dict-err", noticeError, i18n.T("Could not read the dictionary."), d.err, func() {
				ghostButton(i18n.T("Try again")).Key("dict-err-retry").OnClick(a.loadDict)
			}, nil)
		}
	})
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		switch {
		case !d.read:
		case len(d.list) == 0 && len(d.cats) == 0:
			a.dictEmpty()
		default:
			ui.List(a.dictItems(), dictItem.key, func(it dictItem, _ ui.ListRow) {
				if it.term != nil {
					a.termRow(*it.term)
				} else {
					a.catHeader(it)
				}
			}).Key("dict-list").TrackScroll(a.scrollOf("page/dict-list")).Style(style.Grow(1), style.MinHeight(0), style.Gap(px(t, 2)), style.Padding(0, 0, px(t, sp4)))
		}
	})
	a.termDialog()
	a.categoryDialogs() // dictionary_cats.go
}

// dictSort is the sort menu: A to Z, or the most used first.
func (a *app) dictSort() {
	c := ui.Current()
	t := curTheme(c)
	d := &a.dv
	az, used := i18n.T("A to Z"), i18n.T("Most used")
	sel := az
	if d.byUse {
		sel = used
	}
	selSig := ui.NewSignal(sel)
	ui.Select(selSig, []string{az, used}).Key("dict-sort").Label(i18n.T("Sort terms")).Style(style.Width(px(t, 140))).OnChange(func() {
		d.byUse = selSig.Peek() == used
		d.items = nil
		a.bump()
	})
}

// dictSwitches say where the terms go.
func (a *app) dictSwitches() {
	c := ui.Current()
	t := curTheme(c)
	off := !a.prefs.Dictionary.Enabled
	ui.Row().Style(style.Gap(px(t, sp3)), style.Align(style.Center), style.Wrap(true)).Children(func() {
		hintsSig := bindSig(a, &a.prefs.Dictionary.ASRHints)
		ui.Checkbox(hintsSig, i18n.T("Speech hints")).Key("dict-hints").Disabled(off).
			Tooltip(i18n.T("Sent to the speech model as words to expect. It keeps a limited number: the most used terms go first.")).OnChange(func() {
			v := hintsSig.Peek()
			a.prefs.Dictionary.ASRHints = v
			a.updateSettings(func(s *settings.Settings) { s.Dictionary.ASRHints = v })
		})
		glSig := bindSig(a, &a.prefs.Dictionary.Glossary)
		ui.Checkbox(glSig, i18n.T("Glossary for the language model")).Key("dict-glossary").Disabled(off).
			Tooltip(i18n.T("Clean-up writes the terms as spelled here, also when recognition heard them a little differently. A dictionary of up to 30 terms goes in whole; a larger one only with the terms found in what you said.")).OnChange(func() {
			v := glSig.Peek()
			a.prefs.Dictionary.Glossary = v
			a.updateSettings(func(s *settings.Settings) { s.Dictionary.Glossary = v })
		})
	})
}

// dictEmpty is the list's empty state.
func (a *app) dictEmpty() {
	d := &a.dv
	if q := strings.TrimSpace(d.listFor); q != "" {
		emptyState(icons.Magnifer, i18n.T("No term matches “%s”", q), i18n.T("The search looks in terms, aliases and notes."), func() {
			ghostButton(i18n.T("Clear the search")).OnClick(func() {
				d.query = ""
				a.loadDict()
			})
		})
		return
	}
	emptyState(dictionaryIcon, i18n.T("Names and terms you use"),
		i18n.T("Names, products and jargon you say: recognised and written as you spell them here."), func() {
			ghostIconButton(icons.Add, i18n.T("Add term")).OnClick(func() {
				a.openTerm(store.Term{Enabled: true})
			})
			ghostIconButton(icons.Import, i18n.T("Import")).Label(i18n.T("Import terms")).OnClick(a.importTerms)
		})
}

// dictItem is a row of the list: a category's header (term nil) or a
// term.
type dictItem struct {
	term  *store.Term
	cat   *store.Category // the header's; ID "" for the default one
	count int             // the header's terms (of the search)
}

func (it dictItem) key() string {
	if it.term != nil {
		return it.term.ID
	}
	return "cat:" + it.cat.ID
}

// dictItems are the list's rows: the terms in their categories (the
// default one first, then A to Z), each category under its header unless
// it is the only one; a closed category shows its header only (not while
// searching), and a search shows the categories it found terms in.
func (a *app) dictItems() []dictItem {
	d := &a.dv
	if d.items != nil {
		return d.items
	}
	byCat := dict.ByCategory(d.list, d.cats, d.byUse)
	cats := append([]store.Category{{}}, d.cats...)
	searching := d.listFor != ""
	out := make([]dictItem, 0, len(d.list)+len(cats))
	for i := range cats {
		cat := &cats[i]
		terms := byCat[cat.ID]
		if len(d.cats) > 0 {
			if searching && len(terms) == 0 {
				continue
			}
			out = append(out, dictItem{cat: cat, count: len(terms)})
			if d.collapsed[cat.ID] && !searching {
				continue
			}
		}
		for _, term := range terms {
			out = append(out, dictItem{term: term})
		}
	}
	d.items = out
	return out
}

// termRow is a term in the list: its switch, the term, its aliases and
// note, its group and uses, Edit and Delete.
func (a *app) termRow(term store.Term) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	row := ui.Row().Key("term-"+term.ID).Style(
		style.Padding(px(t, 6), px(t, sp2)),
		style.Margin(0, px(t, sp4)),
		style.Radius(px(t, radiusControl)),
		style.Gap(px(t, sp2)),
		style.Align(style.Center),
		style.Hover(style.Background(k.Hover)),
	)
	row.Children(func() {
		onSig := ui.NewSignal(term.Enabled)
		ui.Switch(onSig, "").Key("on").Label(i18n.T("Use %s", term.Term)).OnChange(func() {
			tm := term
			tm.Enabled = onSig.Peek()
			a.saveTerm(tm, nil)
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(px(t, 2))).Children(func() {
			ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
				tx := ui.Text(term.Term).Style(style.FontWeight(600), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1))
				if !term.Enabled {
					tx.Style(style.TextColor(k.Text3))
				}
				if g, ok := a.aeRules.Group(term.Group); ok && g.Name != "" {
					tagChip(g.Name).Tooltip(i18n.T("Only in the App enhancement group “%s”", g.Name))
				}
				if len(term.Aliases) > 0 {
					truncText(i18n.T("heard as %s", strings.Join(term.Aliases, i18n.T(", ")))).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text2), style.Grow(1))
				}
			})
			if term.Note != "" {
				truncText(term.Note).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text3))
			}
		})
		if term.Uses > 0 {
			caption(i18n.N(term.Uses, "%d use", "%d uses", term.Uses)).Style(style.SingleLine(true), style.NoShrink(true)).
				Tooltip(i18n.T("Last used %s", i18n.DateTime(term.LastUsed)))
		}
		iconButton(icons.Pen2, i18n.T("Edit %s", term.Term)).OnClick(func() {
			a.openTerm(term)
		})
		iconButton(icons.TrashBinMinimalistic, i18n.T("Delete %s", term.Term)).OnClick(func() {
			a.deleteTerm(term)
		})
	})
}
