package main

// Playing an entry's recording in its details (history_detail.go): play,
// pause, how far it is. MyGo's audio package streams the WAV from the
// disk as it plays (about a second ahead), so a long recording costs no
// memory; one recording plays at a time, and leaving the entry, closing
// the panel or deleting it stops it.

import (
	"fmt"
	"os"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/store"
)

// recPlayer is what plays a recording: MyGo's *audio.Player, a fake in
// tests. Safe from any goroutine.
type recPlayer interface {
	Play()
	Pause()
	Playing() bool
	Position() time.Duration
	Duration() time.Duration
	Close()
}

// recPlayback is the recording that plays (or is paused) in the details.
type recPlayback struct {
	id  string // the entry whose recording it is ("" none)
	p   recPlayer
	seq int // distinguishes two opens even for the same recording
	// open opens a recording's file, paused; nil is openRecording. Tests
	// set it.
	open func(path string) (recPlayer, error)
}

// openRecording streams the WAV at path.
func openRecording(path string) (recPlayer, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	p, err := audio.OpenStream(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	return p, nil
}

// playing reports whether the recording of entry id plays now.
func (r *recPlayback) playing(id string) bool {
	return r.id == id && r.p != nil && r.p.Playing()
}

// stop closes the recording that plays, if any.
func (a *app) stopRecording() {
	r := &a.hist.play
	if r.p != nil {
		r.p.Close()
	}
	r.seq++
	r.id, r.p = "", nil
}

// toggleRecording plays e's recording, or pauses it while it plays.
func (a *app) toggleRecording(e store.Entry) {
	r := &a.hist.play
	if r.id == e.ID {
		if r.p == nil {
			return // opening
		}
		if r.p.Playing() {
			r.p.Pause()
		} else {
			r.p.Play()
		}
		a.bumpLive()
		return
	}
	a.stopRecording()
	r.id = e.ID
	seq := r.seq
	open := r.open
	if open == nil {
		open = openRecording
	}
	hs := a.lib.store.History()
	a.async(func() {
		p, err := open(hs.AudioPath(e.Audio)) // AudioPath reads the disk
		a.dispatch(func() {
			if r.seq != seq {
				if p != nil {
					p.Close()
				}
				return
			}
			if err != nil {
				r.id = ""
				a.toast(i18n.T("Could not play the recording: %v", err))
				return
			}
			r.p = p
			p.Play()
			a.bumpLive()
		})
	})
}

// recordingRow is the play button, the progress and the times of e's
// recording (an entry with one).
func (a *app) recordingRow(e store.Entry) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	r := &a.hist.play
	// The progress and the time follow liveRev (live.go): the playback's
	// ticks do not make the window anew.
	times := func() (pos, dur time.Duration) {
		_ = a.liveRev.Get()
		if r.id == e.ID && r.p != nil {
			pos, dur = r.p.Position(), r.p.Duration()
		}
		if dur <= 0 {
			dur = time.Duration(e.AudioMS) * time.Millisecond
		}
		return pos, dur
	}
	frac := func() float64 {
		pos, dur := times()
		if dur <= 0 {
			return 0
		}
		return min(1, float64(pos)/float64(dur))
	}
	ui.Row().Key("hist-play").Style(style.Gap(px(t, sp3)), style.Align(style.Center)).Children(func() {
		// Only replace the button when playback changes. The last tick
		// at EOF restores Play; leaving the row cancels the timer.
		ui.DynamicOn(func() bool {
			_ = a.liveRev.Get()
			return r.playing(e.ID)
		}, func(playing bool) {
			playButton(playing, false, 28).Key("hist-play-btn").OnClick(func() { a.toggleRecording(e) })
			if playing && !a.winAway {
				ui.Dynamic(func() {
					_ = a.liveRev.Get()
					a.tickWhile(250*time.Millisecond, true)
				})
			}
		})
		ui.ProgressBar(frac).Label(i18n.T("Recording")).Style(style.Grow(1), style.MinWidth(0))
		ui.Text(func() string { pos, dur := times(); return clockTime(pos) + " / " + clockTime(dur) }).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text2), style.NoShrink(true))
	})
}

// clockTime is d as m:ss (h:mm:ss from an hour).
func clockTime(d time.Duration) string {
	s := int(d.Round(time.Second) / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
