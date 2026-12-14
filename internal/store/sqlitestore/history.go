package sqlitestore

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/store"
)

// historyRepo stores finished sessions (the history table: migration 001,
// rule_source 002, sent_ms 003, dsp and gain_db 004, audio_until 005,
// corrections 006, followups 007 (written by SetFollowUps only: Put keeps them);
// the app a result was inserted into rides in delivery, joinDelivery);
// its recordings folder and clean-up are in history_retention.go.
type historyRepo struct {
	db  *sqlite.DB
	dir string // the store's audio directory (DefaultAudioDir)

	audioChange sync.Mutex
	mu          sync.Mutex
	custom      string // the one SetAudioDir set; "" = dir
}

// historyColumns are the columns an Entry has, in scanEntry's order.
const historyColumns = `id, kind, created_at, status, error, app_bundle, app_name, url_host, rule_id, rule_name,
raw_text, source_text, prompt_text, result, target_lang, delivery, asr_provider, asr_model, llm_provider, llm_model,
audio_ms, asr_ms, llm_ms, total_ms, audio, rule_source, sent_ms, dsp, gain_db, audio_until, corrections`

var historyUpsert = func() string {
	cols := strings.Split(strings.ReplaceAll(historyColumns, "\n", " "), ",")
	var set []string
	for i := range cols {
		cols[i] = strings.TrimSpace(cols[i])
		if cols[i] != "id" {
			set = append(set, cols[i]+" = excluded."+cols[i])
		}
	}
	return `INSERT INTO history (` + strings.Join(cols, ", ") + `) VALUES (` + strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", ") + `)
ON CONFLICT(id) DO UPDATE SET ` + strings.Join(set, ", ")
}()

func (r *historyRepo) Put(ctx context.Context, e store.Entry) error {
	if err := validID(e.ID); err != nil {
		return err
	}
	if !slices.Contains(store.Kinds, e.Kind) {
		return fmt.Errorf("history %s: kind %q: %w", e.ID, e.Kind, core.ErrInvalid)
	}
	if e.Status == "" {
		e.Status = store.StatusDone
	}
	if e.Audio != "" && filepath.Base(e.Audio) != e.Audio {
		return fmt.Errorf("history %s: audio %q: %w", e.ID, e.Audio, core.ErrInvalid)
	}
	_, err := r.db.Execute(ctx, historyUpsert,
		e.ID, string(e.Kind), e.CreatedAt.UnixMilli(), string(e.Status), e.Error, e.AppBundle, e.AppName, e.URLHost, e.RuleID, e.RuleName,
		e.RawText, e.SourceText, e.PromptText, e.Result, e.TargetLang, joinDelivery(e), e.ASRProvider, e.ASRModel, e.LLMProvider, e.LLMModel,
		e.AudioMS, e.ASRMS, e.LLMMS, e.TotalMS, e.Audio, e.RuleSource, e.SentMS, e.DSP, e.GainDB, untilMS(e.AudioUntil), joinCorrections(e.Corrections))
	return wrap("history "+e.ID, err)
}

// FollowUps reads the entry's follow-ups; an unreadable column is none.
func (r *historyRepo) FollowUps(ctx context.Context, id string) ([]store.FollowUp, error) {
	rows, err := r.db.Query(ctx, `SELECT followups FROM history WHERE id = ?`, id)
	if err != nil {
		return nil, wrap("history "+id, err)
	}
	if len(rows.Values) == 0 {
		return nil, fmt.Errorf("history %s: %w", id, core.ErrNotFound)
	}
	var f []store.FollowUp
	if s := asString(rows.Values[0][0]); s != "" {
		_ = json.Unmarshal([]byte(s), &f)
	}
	return f, nil
}

// SetFollowUps replaces the entry's follow-ups (none: the column empty).
func (r *historyRepo) SetFollowUps(ctx context.Context, id string, f []store.FollowUp) error {
	col := ""
	if len(f) > 0 {
		b, err := json.Marshal(f)
		if err != nil {
			return fmt.Errorf("history %s: %w", id, err)
		}
		col = string(b)
	}
	res, err := r.db.Execute(ctx, `UPDATE history SET followups = ? WHERE id = ?`, col, id)
	if err != nil {
		return wrap("history "+id, err)
	}
	if res.Changes == 0 {
		return fmt.Errorf("history %s: %w", id, core.ErrNotFound)
	}
	return nil
}

// joinDelivery is the delivery column: Delivery, then the app the result
// was inserted into when it is not the entry's app, "insert|<bundle
// id>|<name>" (bundle ids have no "|"). No migration: an older VoxtMini
// reading it shows no delivery for that entry, nothing worse.
func joinDelivery(e store.Entry) string {
	if e.InsertedBundle == "" && e.InsertedName == "" {
		return e.Delivery
	}
	return e.Delivery + "|" + e.InsertedBundle + "|" + e.InsertedName
}

// splitDelivery reads joinDelivery's column into e.
func splitDelivery(e *store.Entry, col string) {
	delivery, rest, _ := strings.Cut(col, "|")
	e.Delivery = delivery
	if bundle, name, ok := strings.Cut(rest, "|"); ok {
		e.InsertedBundle, e.InsertedName = bundle, name
	}
}

func scanEntry(row []any) store.Entry {
	str := func(i int) string { return asString(row[i]) }
	e := store.Entry{
		ID: str(0), Kind: store.Kind(str(1)), CreatedAt: fromMS(row[2]), Status: store.Status(str(3)), Error: str(4),
		AppBundle: str(5), AppName: str(6), URLHost: str(7), RuleID: str(8), RuleName: str(9),
		RawText: str(10), SourceText: str(11), PromptText: str(12), Result: str(13), TargetLang: str(14),
		ASRProvider: str(16), ASRModel: str(17), LLMProvider: str(18), LLMModel: str(19),
		AudioMS: asInt(row[20]), ASRMS: asInt(row[21]), LLMMS: asInt(row[22]), TotalMS: asInt(row[23]), Audio: str(24),
		RuleSource: str(25), SentMS: asInt(row[26]), DSP: str(27), GainDB: asFloat(row[28]),
		AudioUntil: untilTime(row[29]), Corrections: splitCorrections(row[30]),
	}
	splitDelivery(&e, str(15))
	return e
}

// joinCorrections is the corrections column: a JSON array, "" for none.
func joinCorrections(cs []store.Correction) string {
	if len(cs) == 0 {
		return ""
	}
	data, _ := json.Marshal(cs)
	return string(data)
}

// splitCorrections reads joinCorrections's column (nil for none or a
// column it cannot read).
func splitCorrections(v any) []store.Correction {
	if v == "" {
		return nil
	}
	var cs []store.Correction
	if json.Unmarshal(asBytes(v), &cs) != nil || len(cs) == 0 {
		return nil
	}
	return cs
}

// untilMS is AudioUntil as stored: Unix ms, 0 for none.
func untilMS(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// untilTime is untilMS's inverse.
func untilTime(v any) time.Time {
	if ms := asInt(v); ms > 0 {
		return time.UnixMilli(ms)
	}
	return time.Time{}
}

func (r *historyRepo) Get(ctx context.Context, id string) (store.Entry, error) {
	rows, err := r.db.Query(ctx, `SELECT `+historyColumns+` FROM history WHERE id = ?`, id)
	if err != nil {
		return store.Entry{}, wrap("history "+id, err)
	}
	if len(rows.Values) == 0 {
		return store.Entry{}, fmt.Errorf("history %s: %w", id, core.ErrNotFound)
	}
	return scanEntry(rows.Values[0]), nil
}

func (r *historyRepo) List(ctx context.Context, q store.HistoryQuery) ([]store.Entry, error) {
	var where []string
	var args []any
	if s := strings.TrimSpace(q.Search); s != "" {
		if useFTS(s) {
			where = append(where, `seq IN (SELECT rowid FROM history_fts WHERE history_fts MATCH ?)`)
			args = append(args, ftsPhrase(s))
		} else {
			p := likePattern(s)
			where = append(where, `(raw_text LIKE ? ESCAPE '\' OR source_text LIKE ? ESCAPE '\' OR prompt_text LIKE ? ESCAPE '\' OR result LIKE ? ESCAPE '\')`)
			args = append(args, p, p, p, p)
		}
	}
	if q.Kind != "" {
		where, args = append(where, `kind = ?`), append(args, string(q.Kind))
	}
	if q.WithAudio {
		where = append(where, `audio != ''`)
	}
	sql := `SELECT ` + historyColumns + ` FROM history`
	if len(where) > 0 {
		sql += ` WHERE ` + strings.Join(where, ` AND `)
	}
	sql += ` ORDER BY created_at DESC, id DESC`
	sql, args = page(sql, args, q.Limit, q.Offset)
	return queryList(ctx, r.db, "history", scanEntry, sql, args...)
}

func (r *historyRepo) AudioNames(ctx context.Context) ([]string, error) {
	const sql = `SELECT audio FROM history WHERE audio != '' ORDER BY created_at DESC, id DESC`
	return queryList(ctx, r.db, "history", func(row []any) string { return asString(row[0]) }, sql)
}

// Delete removes the row, then the audio file (a missing file is fine).
func (r *historyRepo) Delete(ctx context.Context, id string) error {
	rows, err := r.db.Query(ctx, `DELETE FROM history WHERE id = ? RETURNING audio`, id)
	if err != nil {
		return wrap("history "+id, err)
	}
	if len(rows.Values) == 0 {
		return fmt.Errorf("history %s: %w", id, core.ErrNotFound)
	}
	return r.removeAudio(asString(rows.Values[0][0]))
}

func (r *historyRepo) DeleteAll(ctx context.Context, kind store.Kind) (int, error) {
	if kind != "" {
		return r.deleteEntries(ctx, "history", ` WHERE kind = ?`, string(kind))
	}
	return r.deleteEntries(ctx, "history", "")
}
