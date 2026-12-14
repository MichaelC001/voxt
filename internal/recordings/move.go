// Package recordings is what the History settings dialog does with the
// history's recordings as files: how much room they take, moving them to
// another folder, and exporting them under readable names. The entries
// name their recording by file name only (store.Entry.Audio), so a move
// changes no row: it copies, checks, switches the folder
// (store.History.SetAudioDir and the setting, through commit) and only
// then deletes the originals.
//
// Imports: store, datadir.
package recordings

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/hehehai/VoxtMini/internal/datadir"
	"github.com/hehehai/VoxtMini/internal/store"
)

// copyFile copies a file and checks the copy (a test seam: a failure on
// the n-th file).
var copyFile = datadir.CopyVerified

// Usage is how many recordings the history keeps and their size.
func Usage(ctx context.Context, hs store.History) (files int, bytes int64, err error) {
	names, err := hs.AudioNames(ctx)
	if err != nil {
		return 0, 0, err
	}
	for _, name := range names {
		if fi, err := os.Stat(hs.AudioPath(name)); err == nil && fi.Mode().IsRegular() {
			files++
			bytes += fi.Size()
		}
	}
	return files, bytes, nil
}

// MoveResult is what a move did: the recordings moved, and those an
// entry names that were not found (deleted by hand, or on a drive that
// is not connected).
type MoveResult struct {
	Moved, Missing int
}

// CheckTarget refuses to move the recordings from the folder from to to:
// the same folder, or one inside it.
func CheckTarget(from, to string) error {
	from, to = filepath.Clean(from), filepath.Clean(to)
	if from == to {
		return errors.New("the recordings are there already")
	}
	if rel, err := filepath.Rel(from, to); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		return errors.New("the new folder cannot be inside the current one")
	}
	return nil
}

// Move moves every recording an entry names to the folder to. It copies
// each one there and checks the copy, then calls commit, which makes to
// the folder in use (hs.AudioDir() must be to after it), copies what was
// kept in the old folder meanwhile, and only then deletes the originals.
// A failure or a cancel before commit deletes the copies it made and
// leaves everything as it was; after commit, an original that could not
// be deleted stays (a file left over, never an entry without its
// recording). progress gets the recordings done and their number.
func Move(ctx context.Context, hs store.History, to string, commit func() error, progress func(done, total int)) (MoveResult, error) {
	unlock := hs.LockAudioChange()
	defer unlock()
	var res MoveResult
	from, def := hs.AudioDir(), hs.DefaultAudioDir()
	if err := CheckTarget(from, to); err != nil {
		return res, err
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return res, err
	}
	names, err := hs.AudioNames(ctx)
	if err != nil {
		return res, err
	}
	var made []string      // the copies made, deleted on a rollback
	var originals []string // the files copied, deleted at the end
	done := map[string]bool{}
	rollback := func(err error) (MoveResult, error) {
		for _, p := range made {
			os.Remove(p)
		}
		return MoveResult{}, err
	}
	// place copies a recording from src into to.
	place := func(name, src string, source fs.FileInfo) error {
		dst := filepath.Join(to, name)
		// A symlink to the original would break when we delete it.
		if fi, err := os.Lstat(dst); err == nil {
			if !fi.Mode().IsRegular() || (!os.SameFile(source, fi) && !sameFile(src, dst)) {
				return fmt.Errorf("%s holds another %s already", to, name)
			}
			// Same name in the same directory (including directory aliases):
			// the fallback or late recording is already at its destination.
			// A hard link in another directory still needs its old name removed.
			fromDir, err := os.Stat(filepath.Dir(src))
			if err != nil {
				return err
			}
			toDir, err := os.Stat(to)
			if err != nil {
				return err
			}
			if os.SameFile(fromDir, toDir) {
				done[name] = true
				return nil
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		} else {
			tmp := dst + ".part"
			if _, err := copyFile(src, tmp); err != nil {
				os.Remove(tmp)
				return err
			}
			if err := os.Rename(tmp, dst); err != nil {
				os.Remove(tmp)
				return err
			}
			made = append(made, dst)
		}
		originals = append(originals, src)
		done[name] = true
		return nil
	}
	for i, name := range names {
		if err := ctx.Err(); err != nil {
			return rollback(err)
		}
		if progress != nil {
			progress(i, len(names))
		}
		if done[name] || filepath.Base(name) != name {
			continue
		}
		src := hs.AudioPath(name)
		fi, err := os.Stat(src)
		if err != nil {
			res.Missing++
			continue
		}
		if err := place(name, src, fi); err != nil {
			return rollback(err)
		}
		res.Moved++
	}
	if progress != nil {
		progress(len(names), len(names))
	}
	if err := ctx.Err(); err != nil {
		return rollback(err)
	}
	if err := commit(); err != nil {
		return rollback(err)
	}
	if got := hs.AudioDir(); filepath.Clean(got) != filepath.Clean(to) {
		// Not switched after all: keep both copies.
		return res, fmt.Errorf("the recordings folder is %s, not %s", got, to)
	}
	// A recording kept while the copies were made went to the old folder.
	if later, err := hs.AudioNames(context.WithoutCancel(ctx)); err == nil {
		for _, name := range later {
			if done[name] || filepath.Base(name) != name {
				continue
			}
			for _, dir := range []string{from, def} {
				src := filepath.Join(dir, name)
				fi, err := os.Stat(src)
				if err != nil {
					continue
				}
				if err := place(name, src, fi); err != nil {
					log.Printf("recordings: %s stays in %s: %v", name, dir, err)
				} else {
					res.Moved++
				}
				break
			}
		}
	}
	for _, p := range originals {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("recordings: the original %s stays: %v", p, err)
		}
	}
	return res, nil
}

// sameFile reports whether two files hold the same bytes.
func sameFile(a, b string) bool {
	fa, err1 := os.Stat(a)
	fb, err2 := os.Stat(b)
	if err1 != nil || err2 != nil || fa.Size() != fb.Size() {
		return false
	}
	// Compare the actual bytes, but never hold two complete recordings.
	x, err := os.Open(a)
	if err != nil {
		return false
	}
	defer x.Close()
	y, err := os.Open(b)
	if err != nil {
		return false
	}
	defer y.Close()
	var left, right [16 << 10]byte
	for {
		n, err := io.ReadFull(x, left[:])
		m, other := io.ReadFull(y, right[:])
		if n != m || !bytes.Equal(left[:n], right[:m]) {
			return false
		}
		if err != nil || other != nil {
			return err == other && (err == io.EOF || err == io.ErrUnexpectedEOF)
		}
	}
}
