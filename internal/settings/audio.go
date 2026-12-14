package settings

import ()

// Audio: the microphone and the sounds around a recording.
type Audio struct {
	// Devices are capture device ids in the user's order of preference;
	// the first one present records, else the system's default input.
	// DeviceNames are their names when they were last seen, to show the
	// ones that are not connected.
	Devices     []string          `json:"devices,omitempty"`
	DeviceNames map[string]string `json:"deviceNames,omitempty"`
	// MuteOutput mutes the default output device while recording (after
	// the start cue, until the recording stops), unmuting only what
	// VoxtMini muted (internal/outmute, Auralink's, 10-17). Nil until the
	// user chooses: on (MuteOn), for older documents too, without a
	// migration (no version wrote it: the P1 placeholder's false was
	// omitted). Sounds plays a cue when recording starts and another when
	// it stops. StartSound and StopSound are those cues, as choices of
	// actnowkit's sounds package: "" the default (one of the ActNow
	// family's sounds), "none", "system:<name>" for a macOS system sound,
	// or a family sound's id (10-20). SoundVolume is their volume in
	// percent (0: DefaultSoundVolume; negative: muted). SoundPreset was the
	// pair before, by Voxt's preset IDs (10-17): Migrate turns it into StartSound and
	// StopSound and never writes it again.
	MuteOutput  *bool  `json:"muteOutput,omitempty"`
	Sounds      bool   `json:"sounds"`
	StartSound  string `json:"startSound,omitempty"`
	StopSound   string `json:"stopSound,omitempty"`
	SoundVolume int    `json:"soundVolume,omitempty"`
	SoundPreset string `json:"soundPreset,omitempty"`
	// VAD is the local voice activity detection a recording goes
	// through before a speech model hears it (10-15).
	VAD VAD `json:"vad,omitzero"`
	// Clean is the light sound processing of the speech model's copy
	// of a recording (10-16).
	Clean Clean `json:"clean,omitzero"`
}

// MuteOn reports whether recordings mute the system's output: the user's
// choice, else on.
func (a Audio) MuteOn() bool { return a.MuteOutput == nil || *a.MuteOutput }

// Clean tunes the sound processing of what a speech model gets of a
// recording (internal/dsp, pure DSP, no model): a high-pass filter (80
// Hz) takes out hum and rumble, and the level stage raises a quiet voice
// (measured on the speech only), lowers a very loud one a little, and
// limits the peaks so nothing clips. The recording kept in the history is
// the original. On unless Off, so older documents read as on without a
// migration. Zero fields take dsp.Defaults; there is no UI for them but
// Off (Settings → Audio → Optimize sound).
type Clean struct {
	// Off sends the recording as it was captured.
	Off bool `json:"off,omitempty"`
	// HighPassOff and LevelOff turn one stage off (troubleshooting).
	HighPassOff bool `json:"highPassOff,omitempty"`
	LevelOff    bool `json:"levelOff,omitempty"`
	// HighPassHz is the filter's corner.
	HighPassHz float64 `json:"highPassHz,omitempty"`
	// TargetDB is the speech level (dBFS) a quiet voice is raised to, by
	// at most MaxGainDB; speech over LoudDB is lowered to it, by at most
	// MaxCutDB; the noise floor is never raised over NoiseCeilDB; the
	// limiter keeps every sample under CeilingDB.
	TargetDB    float64 `json:"targetDB,omitempty"`
	MaxGainDB   float64 `json:"maxGainDB,omitempty"`
	LoudDB      float64 `json:"loudDB,omitempty"`
	MaxCutDB    float64 `json:"maxCutDB,omitempty"`
	NoiseCeilDB float64 `json:"noiseCeilDB,omitempty"`
	CeilingDB   float64 `json:"ceilingDB,omitempty"`
}

// VAD tunes the local voice activity detection (internal/vad, energy
// over an adaptive noise floor, no model): a whole recording gets to the
// speech model without its leading and trailing silence and with long
// pauses shortened, a live stream gets nothing before the speech
// starts, and a recording without speech is not sent at all. Zero fields
// take vad.Defaults (conservative: rather send a little silence than cut
// a word); there is no UI for them but Off (Settings → Audio).
type VAD struct {
	// Off sends every recording whole.
	Off bool `json:"off,omitempty"`
	// Thresholds above the noise floor (dB) to start and to stay in
	// speech, and the level (dBFS) under which nothing is speech.
	OnsetDB    float64 `json:"onsetDB,omitempty"`
	OffsetDB   float64 `json:"offsetDB,omitempty"`
	MinLevelDB float64 `json:"minLevelDB,omitempty"`
	// HangoverMS of quiet end speech; LeadMS and TailMS are kept around
	// it; a pause over LongGapMS is shortened to GapKeepMS.
	HangoverMS int `json:"hangoverMS,omitempty"`
	LeadMS     int `json:"leadMS,omitempty"`
	TailMS     int `json:"tailMS,omitempty"`
	LongGapMS  int `json:"longGapMS,omitempty"`
	GapKeepMS  int `json:"gapKeepMS,omitempty"`
	// A stream gets PreRollMS from before the speech, and starts anyway
	// after MaxHoldMS without it (a stream is never held back for long).
	PreRollMS int `json:"preRollMS,omitempty"`
	MaxHoldMS int `json:"maxHoldMS,omitempty"`
}

// DefaultSoundVolume is the cues' volume until the user sets one.
const DefaultSoundVolume = 70

// SoundVolumeOrDefault is the cues' volume in percent: SoundVolume, or
// DefaultSoundVolume when unset (0); a negative one is muted.
func (a Audio) SoundVolumeOrDefault() int {
	switch {
	case a.SoundVolume == 0:
		return DefaultSoundVolume
	case a.SoundVolume < 0:
		return 0
	}
	return min(a.SoundVolume, 100)
}

// SetSoundVolume keeps v (percent) as the cues' volume; 0 is stored as
// muted (-1), as 0 is unset.
func (a *Audio) SetSoundVolume(v int) {
	if v <= 0 {
		a.SoundVolume = -1
		return
	}
	a.SoundVolume = min(v, 100)
}
