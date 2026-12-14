package models

// What VoxtMini tells the family about its models: claims (it uses a
// model: keep it), and deletions that follow the family's rules (family
// spec §7.3, §7.6).

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	fammodels "github.com/hehehai/actnowkit/models"
)

// Decide is what deleting model id would do: who else uses it (Users,
// LoadedBy: the dialog's "Remove from VoxtMini" or "Delete for all
// apps…"), what it frees. It reads the family's files: off the main
// thread.
func (m *Manager) Decide(id string) (fammodels.Decision, error) {
	mod, ok := m.Lookup(id)
	if !ok {
		return fammodels.Decision{}, fmt.Errorf("%w: %q", ErrUnknown, id)
	}
	return m.store.Decide(mod.Ref(m.Status(id).Revision))
}

// Delete stops model id's download and removes it from VoxtMini (scope
// fammodels.ThisApp: its claim, and the files only when no other app
// claims or loads them; fammodels.AllApps: the files whoever uses them,
// with a tombstone for the others). A partial download goes the same way.
// A repo lock held elsewhere (another app downloads it) fails at once
// with a *fammodels.BusyError. It blocks on the disk: off the main
// thread.
func (m *Manager) Delete(ctx context.Context, id string, scope fammodels.Scope) ([]fammodels.Result, error) {
	mod, ok := m.Lookup(id)
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknown, id)
	}
	m.Cancel(id)
	m.claimSiblings(ctx, mod)
	m.mu.Lock()
	client, rev := m.client, m.status[id].Revision
	s := m.status[id]
	s.Err = nil
	m.status[id] = s
	m.mu.Unlock()
	res, err := client.Delete(ctx, mod.Entry(rev), scope)
	m.Refresh()
	if !m.Status(id).OnDisk {
		m.dropLinks(id)
	}
	return res, err
}

// claimSiblings claims VoxtMini's other installed models that share an
// auxiliary repo with mod and are not claimed yet (installed by hand, or
// before the claims): the auxiliary claim then names them too, and
// deleting mod only releases its name from it.
func (m *Manager) claimSiblings(ctx context.Context, mod Model) {
	var ids []string
	for _, o := range m.catalog {
		if o.ID == mod.ID || !m.Installed(o.ID) || m.Status(o.ID).Mine {
			continue
		}
		if slices.ContainsFunc(o.Aux, func(a Aux) bool {
			return slices.ContainsFunc(mod.Aux, func(b Aux) bool { return a.Repo == b.Repo && a.Revision == b.Revision })
		}) {
			ids = append(ids, o.ID)
		}
	}
	if len(ids) > 0 {
		_ = m.claim(ctx, fammodels.OriginReused, ids)
	}
}

// Use claims the installed models ids for VoxtMini (origin "reused"):
// "Use them" on the setup guide's reuse card, "Use it" for an
// alternative, and a session opening a model nobody claimed for VoxtMini
// yet. A model not on disk is skipped. Disk and family files: off the
// main thread.
func (m *Manager) Use(ctx context.Context, ids ...string) error {
	return m.claim(ctx, fammodels.OriginReused, ids)
}

// Migrate claims, with origin "migrated", the catalogue's models that are
// on disk and no other app claims (not the borrowed ones): the first
// start with the family's protocol (spec §15.2 step 3). Another app's
// models are VoxtMini's when the user uses them (the setup guide's reuse
// card). Disk only, no network; idempotent.
func (m *Manager) Migrate(ctx context.Context) error {
	var ids []string
	for _, mod := range m.catalog {
		if s := m.Status(mod.ID); !mod.Borrowed && len(s.Users) == 0 {
			ids = append(ids, mod.ID)
		}
	}
	return m.claim(ctx, fammodels.OriginMigrated, ids)
}

// Import brings the catalogue's models (at the pinned and accepted
// commits) over from the Hugging Face caches into the library, once
// (family spec v1.0.9: the library moved to
// ~/Library/Application Support/ActNow/models/hub): hard links, nothing
// downloaded, the caches untouched. VoxtMini's previous claims are made
// again there; the others are left to Migrate and the reuse card. It
// returns how many models it brought and their bytes.
func (m *Manager) Import(ctx context.Context, backup bool) (n int, bytes int64, err error) {
	var want []fammodels.Claim
	for _, mod := range m.catalog {
		for _, rev := range append([]string{mod.Revision}, mod.Accept...) {
			if fammodels.IsCommit(rev) {
				want = append(want, mod.Claim(rev, fammodels.OriginImported))
			}
		}
		want = append(want, mod.AuxClaims(fammodels.OriginImported)...)
	}
	res, err := m.store.Import(ctx, fammodels.LegacyHubs(m.store.Hub), backup, want...)
	for _, r := range res {
		if r.Action == fammodels.ImportImported {
			n++
			bytes += r.Linked + r.Copied
		}
	}
	// Already handled refs produce no results on subsequent launches.
	// Only rescan if Import tried something: even "present" can restore a
	// claim, and an error can leave a partial import. The app still does
	// a full Refresh after discovering the other apps.
	if len(res) != 0 || err != nil {
		m.Refresh()
	}
	return n, bytes, err
}

func (m *Manager) claim(ctx context.Context, origin string, ids []string) error {
	var claims []fammodels.Claim
	for _, id := range ids {
		mod, ok := m.Lookup(id)
		if !ok {
			continue
		}
		if rev := find(m.store.Hub, mod); rev != "" {
			claims = append(claims, mod.Claim(rev, origin))
			claims = append(claims, mod.AuxClaims(origin)...)
		}
	}
	var err error
	if len(claims) > 0 {
		err = m.store.Claim(ctx, claims...)
	}
	m.Refresh()
	return err
}

// EnsureClaimed claims model id when it is installed and VoxtMini does
// not claim it yet (a session is about to open it): cheap when it does.
func (m *Manager) EnsureClaimed(ctx context.Context, id string) error {
	s := m.Status(id)
	if !s.OnDisk || s.Mine {
		return nil
	}
	return m.Use(ctx, id)
}

// Found is a model of the catalogue already on this Mac, for the setup
// guide's reuse card: who installed it (other apps' names, "" none).
type Found struct {
	ID       string
	Bytes    int64
	By       []string
	revision string // the snapshot the survey found (Refresh)
}

// Survey lists which of ids are on disk, and which other apps claim them
// (family spec §7.10.1). Off the main thread.
func (m *Manager) Survey(ids ...string) []Found {
	var list []Model
	for _, id := range ids {
		if mod, ok := m.Lookup(id); ok {
			list = append(list, mod)
		}
	}
	survey, _ := m.survey(list)
	var out []Found
	for _, id := range ids {
		if f, ok := survey[id]; ok {
			out = append(out, f)
		}
	}
	return out
}

// mayExist only rules out a missing directory. Leave every other case
// (including errors) to the family's checks.
func mayExist(dir string) bool {
	_, err := os.Stat(dir)
	return !os.IsNotExist(err)
}

// survey uses the family's disk check for both discovery and Refresh.
// Most repos are absent. Check once per model, not once per accepted
// revision and again for partial downloads. Don't cache across refreshes.
func (m *Manager) survey(list []Model) (found map[string]Found, repos map[string]bool) {
	repos = map[string]bool{}
	var want []fammodels.Claim
	for _, mod := range list {
		if !mayExist(fammodels.RepoDir(m.store.Hub, mod.Repo)) {
			continue
		}
		repos[mod.ID] = true
		want = append(want, mod.Claim("", ""))
		for _, rev := range mod.Accept {
			want = append(want, mod.Claim(rev, ""))
		}
	}
	if len(want) == 0 {
		return nil, repos
	}
	// Survey returns installed snapshots in request order: pinned first.
	found = map[string]Found{}
	for _, f := range m.store.Survey(want...) {
		id := f.Want.Model
		if _, ok := found[id]; ok {
			continue
		}
		mod, _ := m.Lookup(id)
		if !auxInstalled(m.store.Hub, mod) {
			continue
		}
		x := Found{ID: id, revision: f.Want.Revision, Bytes: f.Status.Bytes}
		for _, u := range f.By {
			x.By = append(x.By, u.Name)
		}
		found[id] = x
	}
	return found, repos
}

// Usage is the disk space of VoxtMini's claimed models: only VoxtMini's,
// and shared with other ActNow apps (blobs counted once).
func (m *Manager) Usage() (fammodels.Usage, error) { return m.store.Usage() }

// Busy reports a delete's or a claim's failure because another app holds
// the model's lock (it downloads the model): its bundle id.
func Busy(err error) (bundleID string, ok bool) {
	var b *fammodels.BusyError
	if !errors.As(err, &b) {
		return "", false
	}
	if b.Owner == nil {
		return "", true
	}
	return b.Owner.BundleID, true
}
