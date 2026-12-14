package main

// The Dictionary page's categories (dictionary_page.go): a header per
// category that opens and closes it, New category…, Rename… and
// Delete… (its terms move to the default one). The default category is
// not stored and can be neither renamed nor deleted.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/store"
)

type catEdit struct {
	dictEdit
	cat store.Category
}

// catHeader is a category's row: open or close it, its count, and for
// one of the user's, Rename and Delete.
func (a *app) catHeader(it dictItem) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	d := &a.dv
	cat := *it.cat
	if cat.ID == "" {
		cat.Name = i18n.T("Default")
	}
	open := !d.collapsed[cat.ID] || d.listFor != ""
	row := ui.Row().Key("cat-"+cat.ID).Style(
		s.Padding(px(t, 6), px(t, sp2)),
		s.Margin(px(t, sp2), px(t, sp4), 0),
		s.Radius(px(t, radiusControl)),
		s.Gap(px(t, sp2)),
		s.Align(s.Center),
		s.Hover(s.Background(k.Hover)),
	).Label(i18n.T("Category %s", cat.Name))
	row.OnClick(func() {
		if d.listFor == "" {
			if d.collapsed == nil {
				d.collapsed = map[string]bool{}
			}
			d.collapsed[cat.ID] = open
			d.items = nil
			a.bump()
		}
	})
	row.Children(func() {
		rot := float32(90)
		if !open {
			rot = 0
		}
		ui.Icon(icons.AltArrowRight.Linear).Style(s.Width(px(t, 14)), s.Height(px(t, 14)), s.TextColor(k.Text2), s.Rotate(rot))
		ui.Text(cat.Name).Style(s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
		caption(i18n.N(it.count, "%d term", "%d terms", it.count)).Style(s.SingleLine(true))
		ui.Spacer()
		if cat.ID == "" {
			return
		}
		a.moreMenu(i18n.T("Actions of %s", cat.Name), func(m *ui.Menu) {
			m.Item(i18n.T("Rename")).OnClick(func() {
				a.openCategory(cat)
			})
			m.Item(i18n.T("Delete")).OnClick(func() {
				d.delCat = &cat
				a.bump()
			})
		}).Key("cat-more-" + cat.ID)
	})
}

// openCategory opens the category dialog on cat (a new one without an
// id).
func (a *app) openCategory(cat store.Category) {
	a.dv.cat = &catEdit{dictEdit: newDictEdit(cat.Name), cat: cat}
	a.bump()
}

// categoryDialogs are the category dialog and Delete's confirmation.
func (a *app) categoryDialogs() {
	d := &a.dv
	if e := d.cat; e != nil {
		title := i18n.T("New category")
		if e.cat.ID != "" {
			title = i18n.T("Rename category")
		}
		open := draftDialogOpen(func() { d.cat = nil })
		save := func() { a.saveCategory(e) }
		a.dialogFrame("cat-dlg", open, title, "", 400, func() {
			e.input(a, save).Placeholder(i18n.T("Work")).Key("cat-name").Label(i18n.T("Category name")).AutoFocus()
			if e.err != "" {
				warnLine(e.err)
			}
		}, func() {
			e.actions("cat", open, save)
		})
	}
	if cat := d.delCat; cat != nil {
		open := draftDialogOpen(func() { d.delCat = nil })
		a.dialogFrame("cat-del", open, i18n.T("Delete “%s”?", cat.Name), "", 400, func() {
			if d.listFor != "" || slices.ContainsFunc(d.list, func(t store.Term) bool { return t.Category == cat.ID }) {
				ui.Text(i18n.T("Its terms move to Default."))
			} else {
				ui.Text(i18n.T("It has no terms."))
			}
		}, func() {
			ui.Spacer()
			ui.Button(i18n.T("Cancel")).Key("cat-del-cancel").AutoFocus().OnClick(func() { open.Set(false) })
			recordButton(i18n.T("Delete")).Key("cat-del-ok").OnClick(func() {
				open.Set(false)
				a.deleteCategory(*cat)
			})
		})
	}
}

// saveCategory checks and saves the dialog's category.
func (a *app) saveCategory(e *catEdit) {
	if e.saving.Peek() {
		return
	}
	cat := e.cat
	cat.Name = strings.Join(strings.Fields(e.name.Peek()), " ")
	switch {
	case cat.Name == "":
		e.err = i18n.T("Type a name.")
		a.bump()
		return
	case strings.EqualFold(cat.Name, i18n.T("Default")):
		e.err = i18n.T("A category with this name exists already.")
		a.bump()
		return
	}
	if cat.ID == "" {
		cat.ID, cat.CreatedAt = core.NewID(time.Now()), time.Now()
	}
	e.saving.Set(true)
	a.writeDict(func(ctx context.Context, repo store.Dictionary) error {
		return repo.PutCategory(ctx, cat)
	}, func(err error) {
		if err != nil {
			e.saving.Set(false)
			if errors.Is(err, core.ErrExists) {
				e.err = i18n.T("A category with this name exists already.")
			} else {
				e.err = i18n.T("Could not save the category: %v", err)
			}
			return
		}
		if a.dv.cat == e {
			a.dv.cat = nil
		}
		a.loadDict()
	})
}

// deleteCategory deletes a category; its terms move to the default one.
func (a *app) deleteCategory(cat store.Category) {
	a.writeDict(func(ctx context.Context, repo store.Dictionary) error {
		return repo.DeleteCategory(ctx, cat.ID)
	}, func(err error) {
		if err != nil && !errors.Is(err, core.ErrNotFound) {
			a.toast(i18n.T("Could not delete the category: %v", err))
			return
		}
		delete(a.dv.collapsed, cat.ID)
		a.dv.items = nil
		a.toast(i18n.T("Deleted “%s”", cat.Name))
		a.loadDict()
	})
}
