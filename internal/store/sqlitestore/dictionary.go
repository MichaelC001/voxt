package sqlitestore

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/store"
)

// dictionaryRepo stores the user's terms (dictionary_terms: migration
// 001; category, group_id, uses, last_used_at 006) and their categories
// (dictionary_categories, 006).
type dictionaryRepo struct {
	db *sqlite.DB

	// Sessions read all terms, often changing only usage between reads.
	// Serialize that snapshot and the writes that affect it together,
	// including the SQL, with the same cancellable wait as the plugin.
	gate    chan struct{}
	all     []store.Term
	version int64
}

func (r *dictionaryRepo) lock(ctx context.Context) error {
	select {
	case r.gate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *dictionaryRepo) unlock() { <-r.gate }

const termColumns = `id, term, aliases, note, enabled, created_at, updated_at, category, group_id, uses, last_used_at`

func (r *dictionaryRepo) Put(ctx context.Context, t store.Term) error {
	if err := validID(t.ID); err != nil {
		return err
	}
	t.Term = strings.TrimSpace(t.Term)
	if t.Term == "" {
		return fmt.Errorf("term %s: empty: %w", t.ID, core.ErrInvalid)
	}
	aliases := []string{}
	for _, a := range t.Aliases {
		if a = strings.TrimSpace(a); a != "" && !slices.Contains(aliases, a) {
			aliases = append(aliases, a)
		}
	}
	data, err := json.Marshal(aliases)
	if err != nil {
		return err
	}
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now()
	}
	if t.UpdatedAt.IsZero() {
		t.UpdatedAt = t.CreatedAt
	}
	if err := r.lock(ctx); err != nil {
		return err
	}
	defer r.unlock()
	r.all = nil
	// A stored term keeps its uses: only RecordUses counts them.
	_, err = r.db.Execute(ctx, `INSERT INTO dictionary_terms (`+termColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET term = excluded.term, aliases = excluded.aliases, note = excluded.note,
  enabled = excluded.enabled, created_at = excluded.created_at, updated_at = excluded.updated_at,
  category = excluded.category, group_id = excluded.group_id`,
		t.ID, t.Term, string(data), t.Note, t.Enabled, t.CreatedAt.UnixMilli(), t.UpdatedAt.UnixMilli(),
		t.Category, t.Group, max(t.Uses, 0), untilMS(t.LastUsed))
	return wrap("term "+t.Term, err)
}

func scanTerm(row []any) store.Term {
	t := store.Term{ID: asString(row[0]), Term: asString(row[1]), Note: asString(row[3]), Enabled: asInt(row[4]) != 0,
		CreatedAt: fromMS(row[5]), UpdatedAt: fromMS(row[6]),
		Category: asString(row[7]), Group: asString(row[8]), Uses: int(asInt(row[9])), LastUsed: untilTime(row[10])}
	if row[2] != "[]" {
		var aliases []string
		_ = json.Unmarshal(asBytes(row[2]), &aliases)
		if len(aliases) > 0 {
			t.Aliases = aliases
		}
	}
	return t
}

func (r *dictionaryRepo) Get(ctx context.Context, id string) (store.Term, error) {
	rows, err := r.db.Query(ctx, `SELECT `+termColumns+` FROM dictionary_terms WHERE id = ?`, id)
	if err != nil {
		return store.Term{}, wrap("term "+id, err)
	}
	if len(rows.Values) == 0 {
		return store.Term{}, fmt.Errorf("term %s: %w", id, core.ErrNotFound)
	}
	return scanTerm(rows.Values[0]), nil
}

func (r *dictionaryRepo) List(ctx context.Context, search string) ([]store.Term, error) {
	const selectTerms = `SELECT ` + termColumns + ` FROM dictionary_terms`
	const order = ` ORDER BY term COLLATE NOCASE, id`
	if s := strings.TrimSpace(search); s != "" {
		p := likePattern(s)
		const filter = ` WHERE term LIKE ? ESCAPE '\' OR aliases LIKE ? ESCAPE '\' OR note LIKE ? ESCAPE '\'`
		return queryList(ctx, r.db, "terms", scanTerm, selectTerms+filter+order, p, p, p)
	}
	if err := r.lock(ctx); err != nil {
		return nil, err
	}
	defer r.unlock()
	// data_version detects commits on *other* connections. Read before
	// loading: a concurrent external commit can at worst cost a reload.
	rows, err := r.db.Query(ctx, `PRAGMA data_version`)
	if err != nil {
		return nil, wrap("terms", err)
	}
	if len(rows.Values) != 1 { // an SQLite build without this pragma
		r.all = nil
		return queryList(ctx, r.db, "terms", scanTerm, selectTerms+order)
	}
	version := asInt(rows.Values[0][0])
	if r.all == nil || r.version != version {
		r.all = nil
		terms, err := queryList(ctx, r.db, "terms", scanTerm, selectTerms+order)
		if err != nil || !cacheableTerms(terms) {
			return terms, err
		}
		r.all, r.version = terms, version
	}
	// As with a fresh query, callers own both the terms and their aliases.
	out := slices.Clone(r.all)
	for i := range out {
		out[i].Aliases = slices.Clone(out[i].Aliases)
	}
	return out, nil
}

// Keep at most 20K term structs and 5 MiB of strings and alias slices.
// The limits only affect retention, never which terms List returns.
func cacheableTerms(terms []store.Term) bool {
	if len(terms) > 20000 {
		return false
	}
	budget := 5 << 20
	for i := range terms {
		t := &terms[i]
		budget -= len(t.ID) + len(t.Term) + len(t.Note) + len(t.Category) + len(t.Group) + 16*cap(t.Aliases)
		for _, a := range t.Aliases {
			budget -= len(a)
		}
		if budget < 0 {
			return false
		}
	}
	return true
}

func (r *dictionaryRepo) Delete(ctx context.Context, id string) error {
	if err := r.lock(ctx); err != nil {
		return err
	}
	defer r.unlock()
	r.all = nil
	res, err := r.db.Execute(ctx, `DELETE FROM dictionary_terms WHERE id = ?`, id)
	if err != nil {
		return wrap("term "+id, err)
	}
	if res.Changes == 0 {
		return fmt.Errorf("term %s: %w", id, core.ErrNotFound)
	}
	return nil
}

func (r *dictionaryRepo) RecordUses(ctx context.Context, ids []string, at time.Time) error {
	var stmts []sqlite.Statement
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		stmts = append(stmts, sqlite.Statement{SQL: `UPDATE dictionary_terms SET uses = uses + 1, last_used_at = ? WHERE id = ?`,
			Args: []any{at.UnixMilli(), id}})
	}
	if len(stmts) == 0 {
		return nil
	}
	if err := r.lock(ctx); err != nil {
		return err
	}
	defer r.unlock()
	if _, err := r.db.Transaction(ctx, stmts); err != nil {
		r.all = nil
		return wrap("term uses", err)
	}
	// Mirror the committed batch once per known ID, at SQLite precision.
	last := untilTime(at.UnixMilli())
	for i := range r.all {
		t := &r.all[i]
		if seen[t.ID] {
			if t.Uses == math.MaxInt || t.Uses < 0 { // SQLite promotes overflowing sums to REAL.
				r.all = nil
				break
			}
			t.Uses++
			t.LastUsed = last
		}
	}
	return nil
}

func (r *dictionaryRepo) Categories(ctx context.Context) ([]store.Category, error) {
	const sql = `SELECT id, name, created_at FROM dictionary_categories ORDER BY name COLLATE NOCASE, id`
	return queryList(ctx, r.db, "categories", func(row []any) store.Category {
		return store.Category{ID: asString(row[0]), Name: asString(row[1]), CreatedAt: fromMS(row[2])}
	}, sql)
}

func (r *dictionaryRepo) PutCategory(ctx context.Context, c store.Category) error {
	if err := validID(c.ID); err != nil {
		return err
	}
	c.Name = strings.Join(strings.Fields(c.Name), " ")
	if c.Name == "" {
		return fmt.Errorf("category %s: empty: %w", c.ID, core.ErrInvalid)
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now()
	}
	_, err := r.db.Execute(ctx, `INSERT INTO dictionary_categories (id, name, created_at) VALUES (?, ?, ?)
ON CONFLICT(id) DO UPDATE SET name = excluded.name`, c.ID, c.Name, c.CreatedAt.UnixMilli())
	return wrap("category "+c.Name, err)
}

func (r *dictionaryRepo) DeleteCategory(ctx context.Context, id string) error {
	if err := r.lock(ctx); err != nil {
		return err
	}
	defer r.unlock()
	r.all = nil
	res, err := r.db.Transaction(ctx, []sqlite.Statement{
		{SQL: `UPDATE dictionary_terms SET category = '' WHERE category = ?`, Args: []any{id}},
		{SQL: `DELETE FROM dictionary_categories WHERE id = ?`, Args: []any{id}},
	})
	if err != nil {
		return wrap("category "+id, err)
	}
	if len(res) == 2 && res[1].Changes == 0 {
		return fmt.Errorf("category %s: %w", id, core.ErrNotFound)
	}
	return nil
}
