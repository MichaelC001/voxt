// Package store is VoxtMini's persistence contract: a repository for each
// kind of record. The app uses internal/store/sqlitestore (SQLite through
// the MyGo plugin github.com/egoist/mygo/plugins/sqlite; schema in its
// migrations/*.sql).
//
// Rules:
//   - Repositories are goroutine-safe and may block on I/O: never call
//     them from a MyGo build pass.
//   - Values in, values out: a repository copies what it is given and
//     returns copies.
//   - Not found is an error wrapping core.ErrNotFound.
//   - Blobs (a history entry's audio) are files under the store's
//     directory, referenced by name; the store deletes them with the record.
//
// There is no job queue: a session lives in memory (internal/session)
// and writes one history entry when it ends.
//
// Imports: core.
package store

import (
	"context"
	"time"
)

// Store is the whole database.
type Store interface {
	// Documents holds small JSON documents by key: "settings:app" (the
	// settings), "appctx:rules" (app enhancement), "notifications".
	Documents() Documents
	History() History
	Dictionary() Dictionary
	MCPCalls() MCPCalls
	Close() error
}

// Documents is a key → JSON store for small documents.
type Documents interface {
	// Get returns the document and whether it exists.
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Put(ctx context.Context, key string, doc []byte) error
	Delete(ctx context.Context, key string) error
}

// Kind is the feature that made a history entry.
type Kind string

const (
	KindTranscribe Kind = "transcribe"
	KindTranslate  Kind = "translate"
	KindRewrite    Kind = "rewrite"
)

// Kinds lists the kinds, in the History page's order.
var Kinds = []Kind{KindTranscribe, KindTranslate, KindRewrite}

// Status is how a session ended.
type Status string

const (
	StatusDone      Status = "done"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
)

// Entry is one finished session: what was heard or selected, what the
// model made of it, where it went and how long each stage took.
type Entry struct {
	ID        string
	Kind      Kind
	CreatedAt time.Time
	Status    Status
	Error     string // why it failed, in English; "" when done

	// Context: the app in front when the shortcut was pressed, the host of
	// its tab (a browser), and the app enhancement group that matched.
	AppBundle string
	AppName   string
	URLHost   string
	RuleID    string
	RuleName  string // as it was named then
	// RuleSource is how the group matched: "url", "browserApp" or "app"
	// (appctx.Source); "" for none.
	RuleSource string

	// RawText is the recognised speech; SourceText the selected text
	// (translate, rewrite); PromptText the spoken instruction (rewrite);
	// Result what was delivered; TargetLang the translation's target.
	RawText    string
	SourceText string
	PromptText string
	Result     string
	TargetLang string
	// Delivery: "insert" (pasted where the cursor was), "copy" or "card"
	// (shown in the answer card).
	Delivery string
	// InsertedBundle and InsertedName are the app the result was pasted
	// into when that was not AppBundle's (the user moved to another app
	// before it was inserted); "" otherwise. AppBundle stays the app the
	// app enhancement group was chosen for. Kept with Delivery, without a
	// column of their own (sqlitestore).
	InsertedBundle, InsertedName string

	ASRProvider, ASRModel string
	LLMProvider, LLMModel string

	// Stage times, in milliseconds: the recording, recognition after the
	// stop, the language model, and the whole session. SentMS is how much
	// of the recording the speech model got, without the silence left
	// out (0: unknown, or none was sent).
	AudioMS, ASRMS, LLMMS, TotalMS int64
	SentMS                         int64

	// DSP is the sound processing the speech model's copy of the
	// recording went through (internal/dsp): "highpass", "level" or
	// "highpass+level"; "" for none (off, older entries, nothing sent).
	// GainDB is the gain the level stage gave the speech (a stream: at
	// its end). The recording kept (Audio) is the original either way.
	DSP    string
	GainDB float64

	// Audio is the recording kept with the entry, a file name in
	// History.AudioDir(); "" when none was kept.
	Audio string
	// AudioUntil: the recording is kept only until then (zero: as long as
	// the entry): recognition failed or found no text while the settings
	// keep no recordings, so it stays for a retry (session.Retry,
	// behavior.md 5.23a). ExpireAudio deletes it after.
	AudioUntil time.Time

	// Corrections are what the dictionary wrote for what recognition
	// heard (an alias replaced by its term, dict.Replace), each pair
	// once, in order.
	Corrections []Correction
}

// Correction is a replacement the dictionary made: From as recognised,
// To the term written instead.
type Correction struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// FollowUp is a question asked about a history entry and its answer.
type FollowUp struct {
	Question string    `json:"q"`
	Answer   string    `json:"a"`
	At       time.Time `json:"at"`
}

// HistoryQuery selects history entries: the zero value is every entry,
// newest first.
type HistoryQuery struct {
	Kind   Kind   // "" = every kind
	Search string // full text over the texts; under 3 characters a substring match
	Limit  int    // 0 = no limit
	Offset int
	// WithAudio selects only the entries with a recording kept.
	WithAudio bool
}

// Retention is what the history keeps (its automatic clean-up): the
// entries since Before (zero: of any age) and the newest PerKind of each
// kind (0: any number). The zero value keeps everything.
type Retention struct {
	Before  time.Time
	PerKind int
}

// Zero reports whether r keeps everything.
func (r Retention) Zero() bool { return r.Before.IsZero() && r.PerKind <= 0 }

// History stores finished sessions.
type History interface {
	// Put inserts or replaces an entry (by ID); its audio file, if any,
	// must already be in AudioDir. It keeps the entry's follow-ups.
	Put(ctx context.Context, e Entry) error
	// FollowUps are the questions asked about an entry in its details
	// and their answers, oldest first; SetFollowUps replaces them. Put
	// leaves them alone, Delete deletes them with the entry.
	FollowUps(ctx context.Context, id string) ([]FollowUp, error)
	SetFollowUps(ctx context.Context, id string, f []FollowUp) error
	Get(ctx context.Context, id string) (Entry, error)
	List(ctx context.Context, q HistoryQuery) ([]Entry, error)
	// Delete removes the entry and its audio file.
	Delete(ctx context.Context, id string) error
	// DeleteAll removes every entry of kind ("" = all) and their audio,
	// and reports how many went.
	DeleteAll(ctx context.Context, kind Kind) (int, error)
	// Prune removes, in one transaction, the entries r does not keep, then
	// their audio, and reports how many went; CountPrune counts them
	// without removing anything.
	Prune(ctx context.Context, r Retention) (int, error)
	CountPrune(ctx context.Context, r Retention) (int, error)
	// LockAudioChange serializes moving the recordings folder (from the
	// first inventory through cleanup) with retiring a retry recording
	// (from writing its result through removing the file). Call the
	// returned function to release it. AudioDir and SetAudioDir never
	// wait for this lock.
	LockAudioChange() (unlock func())
	// AudioNames returns the nonempty recording names, one per entry in
	// List order, without loading the entries' texts or checking the files.
	AudioNames(ctx context.Context) ([]string, error)
	// DeleteAudio removes every entry's recording and keeps the entries
	// (their Audio becomes ""), and reports how many entries had one.
	DeleteAudio(ctx context.Context) (int, error)
	// AudioDir is the directory new recordings go to: the one SetAudioDir
	// set, else DefaultAudioDir. Memory only.
	AudioDir() string
	// DefaultAudioDir is the store's own audio directory. Pure.
	DefaultAudioDir() string
	// SetAudioDir makes dir the directory new recordings go to; "" is
	// DefaultAudioDir.
	SetAudioDir(dir string)
	// AudioPath is the file of a recording (an Entry.Audio): in AudioDir,
	// else in DefaultAudioDir when it is there (a recording kept while
	// the other folder was missing), else where it would be in AudioDir.
	// It reads the disk.
	AudioPath(name string) string
	// ExpireAudio deletes the recordings kept until now or before
	// (Entry.AudioUntil) and clears them from their entries; it reports
	// how many went.
	ExpireAudio(ctx context.Context, now time.Time) (int, error)
}

// Term is an entry of the user's dictionary: a name or a word of jargon
// the speech model should expect and the language model should keep as
// written.
type Term struct {
	ID   string
	Term string // as it must be written: "VoxtMini", "Kubernetes"
	// Aliases are what speech recognition tends to make of it ("aura
	// link"), for the glossary's "write X for Y".
	Aliases   []string
	Note      string // the user's note; not sent anywhere
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
	// Category is the id of the term's Category; "" (or one that no
	// longer exists) is the default category.
	Category string
	// Group scopes the term to an app enhancement group (appctx.Group's
	// ID): a session uses it only when that group matched. "" (or a group
	// that no longer exists): every session.
	Group string
	// Uses counts the sessions whose result had the term, LastUsed the
	// last one (zero: never). Only RecordUses changes them: Put keeps a
	// stored term's.
	Uses     int
	LastUsed time.Time
}

// Category is a group of terms on the Dictionary page. The default
// category is not stored: its terms have Category "".
type Category struct {
	ID        string
	Name      string
	CreatedAt time.Time
}

// Dictionary stores the user's terms and their categories.
type Dictionary interface {
	// Put inserts or replaces a term (by ID); another term with the same
	// spelling (ignoring case) is core.ErrExists.
	Put(ctx context.Context, t Term) error
	Get(ctx context.Context, id string) (Term, error)
	// List returns the terms matching search ("" = all), A to Z.
	List(ctx context.Context, search string) ([]Term, error)
	Delete(ctx context.Context, id string) error
	// RecordUses adds a use at `at` to each of the terms ids (unknown
	// ones are skipped).
	RecordUses(ctx context.Context, ids []string, at time.Time) error

	// Categories returns the categories, A to Z.
	Categories(ctx context.Context) ([]Category, error)
	// PutCategory inserts or renames a category (by ID); another with the
	// same name (ignoring case) is core.ErrExists.
	PutCategory(ctx context.Context, c Category) error
	// DeleteCategory deletes a category and moves its terms to the
	// default one, at once.
	DeleteCategory(ctx context.Context, id string) error
}

// MCPCall is one audited MCP tool call or refused connection.
// It never stores user text, audio content, prompts, or API keys.
type MCPCall struct {
	ID         int64
	At         time.Time
	ClientKey  string
	ClientName string
	Tool       string
	Scope      string
	Count      int
	Result     string // "ok", "refused", or error code
	DurationMS int64
	Bytes      int
}

// MCPCallQuery filters audited MCP calls.
type MCPCallQuery struct {
	ClientKey string
	Tool      string
	Result    string
	Limit     int
	Offset    int
}

// MCPCalls stores the content-free MCP audit log (retaining at most 30 days
// or 5000 rows).
type MCPCalls interface {
	Record(ctx context.Context, c MCPCall) error
	List(ctx context.Context, q MCPCallQuery) ([]MCPCall, error)
	Clear(ctx context.Context) error
}
