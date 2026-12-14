package main

// The Dictionary page's term dialog, and saving and deleting a term
// (dictionary_page.go).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/dict"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/store"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// Each term or category draft owns its signals, outside bindSig's
// persistent cache. Enter and Save both read the same draft.
type dictEdit struct {
	name   *ui.Signal[string]
	saving *ui.Signal[bool]
	err    string
}

func newDictEdit(name string) dictEdit {
	return dictEdit{name: ui.NewSignal(name), saving: ui.NewSignal(false)}
}

func (e *dictEdit) input(a *app, save func()) *ui.TextInputElement {
	return ui.TextInput(e.name).OnSubmit(save).OnChange(func() {
		if e.err != "" {
			e.err = ""
			a.bump()
		}
	})
}

func (e *dictEdit) actions(key string, open *ui.Signal[bool], save func()) {
	ui.Spacer()
	ui.Button(i18n.T("Cancel")).Key(key + "-cancel").OnClick(func() { open.Set(false) })
	primaryButton(i18n.T("Save")).Key(key + "-save").Disabled(e.saving).OnClick(save)
}

type termEdit struct {
	dictEdit
	term          store.Term
	aliases, note *ui.Signal[string]
	enabled       *ui.Signal[bool]
}

// openTerm opens the term dialog on term (a new one without an id).
func (a *app) openTerm(term store.Term) {
	a.dv.edit = &termEdit{
		dictEdit: newDictEdit(term.Term),
		term:     term,
		aliases:  ui.NewSignal(strings.Join(term.Aliases, ", ")),
		note:     ui.NewSignal(term.Note),
		enabled:  ui.NewSignal(term.Enabled),
	}
	a.bump()
}

// choice is a select's options and the ids behind them: labels made
// unique.
type choice struct {
	labels []string
	ids    []string
}

func (ch *choice) add(id, label string) {
	l := label
	for n := 2; slices.Contains(ch.labels, l); n++ {
		l = fmt.Sprintf("%s (%d)", label, n)
	}
	ch.labels, ch.ids = append(ch.labels, l), append(ch.ids, id)
}

// pick shows a select of ch bound to the id *id (an unknown id shows the
// first option).
func (ch *choice) pick(key, label string, id *string) {
	c := ui.Current()
	t := curTheme(c)
	i := max(slices.Index(ch.ids, *id), 0)
	selSig := ui.NewSignal(ch.labels[i])
	ui.Select(selSig, ch.labels).Key(key).Label(label).Style(s.Width(px(t, 260))).OnChange(func() {
		*id = ch.ids[max(slices.Index(ch.labels, selSig.Peek()), 0)]
	})
}

func (a *app) termDialog() {
	c := ui.Current()
	t := curTheme(c)
	d := &a.dv
	e := d.edit
	if e == nil {
		return
	}
	title := i18n.T("Add term")
	if e.term.ID != "" {
		title = i18n.T("Edit term")
	}
	open := draftDialogOpen(func() { d.edit = nil })
	save := func() { a.submitTerm(e) }
	a.dialogFrame("term-dlg", open, title, "", 460, func() {
		fieldInfo(i18n.T("Term"), "", func() {
			e.input(a, save).Placeholder("VoxtMini").Key("term-term").Label(i18n.T("Term as written")).AutoFocus()
		})
		fieldInfo(i18n.T("Aliases"), i18n.T("Misrecognitions to replace, separated by commas: Vox Tunew, 沃克斯牛."), func() {
			ui.TextInput(e.aliases).Placeholder(i18n.T("Vox Tunew, 沃克斯牛")).Key("term-aliases").Label(i18n.T("Aliases of the term"))
		})
		fieldInfo(i18n.T("Note"), i18n.T("For you only: it is sent nowhere."), func() {
			ui.TextArea(e.note).Key("term-note").Label(i18n.T("Note on the term")).Style(s.MinHeight(px(t, 56)))
		})
		if len(d.cats) > 0 {
			var ch choice
			ch.add("", i18n.T("Default"))
			for _, cat := range d.cats {
				ch.add(cat.ID, cat.Name)
			}
			fieldInfo(i18n.T("Category"), "", func() { ch.pick("term-cat", i18n.T("Category of the term"), &e.term.Category) })
		}
		if groups := a.aeRules.Groups; len(groups) > 0 {
			var ch choice
			ch.add("", i18n.T("All apps"))
			for _, g := range groups {
				ch.add(g.ID, g.Name)
			}
			fieldInfo(i18n.T("Used in"), i18n.T("A group's term applies only in that group's apps."), func() {
				ch.pick("term-group", i18n.T("Where the term is used"), &e.term.Group)
			})
		}
		ui.Checkbox(e.enabled, i18n.T("Use this term")).Key("term-enabled")
		if e.err != "" {
			warnLine(e.err)
		}
	}, func() {
		if e.term.ID != "" {
			ghostButton(i18n.T("Delete")).Key("term-del").OnClick(func() {
				open.Set(false)
				a.deleteTerm(e.term)
			})
		}
		e.actions("term", open, save)
	})
}

// submitTerm checks and saves the dialog's term.
func (a *app) submitTerm(e *termEdit) {
	if e.saving.Peek() {
		return
	}
	term := e.term
	term.Term = e.name.Peek()
	term.Aliases = dict.SplitAliases(e.aliases.Peek())
	term.Note = e.note.Peek()
	term.Enabled = e.enabled.Peek()
	term = dict.Clean(term)
	if err := dict.Check(term); err != nil {
		e.err = uitext.TermErrorText(err)
		a.bump()
		return
	}
	e.saving.Set(true)
	a.saveTerm(term, e)
}

// saveTerm writes a term from its dialog or the row's switch (e nil).
func (a *app) saveTerm(term store.Term, e *termEdit) {
	if term.ID == "" {
		term.ID = core.NewID(time.Now())
	}
	if term.CreatedAt.IsZero() {
		term.CreatedAt = time.Now()
	}
	term.UpdatedAt = time.Now()
	a.writeDict(func(ctx context.Context, repo store.Dictionary) error {
		return repo.Put(ctx, term)
	}, func(err error) {
		if e == nil {
			if err != nil {
				a.toast(uitext.TermErrorText(err))
			}
		} else if err != nil {
			e.saving.Set(false)
			e.err = uitext.TermErrorText(err)
			return
		} else if a.dv.edit == e {
			a.dv.edit = nil
		}
		a.loadDict()
	})
}

// deleteTerm deletes a term.
func (a *app) deleteTerm(term store.Term) {
	a.writeDict(func(ctx context.Context, repo store.Dictionary) error {
		return repo.Delete(ctx, term.ID)
	}, func(err error) {
		if err != nil && !errors.Is(err, core.ErrNotFound) {
			a.toast(i18n.T("Could not delete the term: %v", err))
			return
		}
		a.toast(i18n.T("Deleted “%s”", term.Term))
		a.loadDict()
	})
}
