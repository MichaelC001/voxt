# voxtmini-helper

The small Swift process VoxtMini runs beside its window, for what MyGo cannot do from Go:

- **capture**: record the microphone (AVAudioEngine) and stream mono PCM16 to the app (`capture.*`), falling back along the user's devices to the default input, with a watchdog for inputs that start without audio;
- **hotkeys**: watch the keyboard with a CGEventTap, so that `fn`, a single modifier, chords, double taps and long presses can be shortcuts, deciding on the tap's thread whether to swallow each key (`hotkey.*`);
- **text in and out**: what is focused in the app in front, its selected text (Accessibility, else ⌘C when the app allows), and pasting through the clipboard with keys after it and the clipboard put back (`textio.*`);
- **the app in front**: kept from NSWorkspace and told to the app (`app.frontmost`, `app.activated`, and `front` in each `hotkey.event`);
- **browser URLs**: the front tab's URL from the Accessibility tree only, with no Automation consent to ask (`browser.url`), and the apps to pick from for app enhancement (`app.list`) with their icons (`app.icons`);
- **permissions**: the Microphone and Accessibility as the helper sees them, and macOS's prompts (`permissions.*`);
- **the output's mute**: the default output device's mute while VoxtMini records (`output.*`), the mutes it made kept in a journal and undone when the app goes away, before sleep, or by the next helper;
- **Apple's on-device models**: Apple Speech (SpeechAnalyzer on macOS 26, else SFSpeechRecognizer on-device) fed the app's audio, and Apple Intelligence (FoundationModels, macOS 26) streaming its answers (`apple.*`, [apple-models.md](../docs/apple-models.md)). The macOS 26 parts build only with its SDK (`#if canImport(FoundationModels)`); without it the helper reports them unavailable.

It speaks [helper protocol 1](../docs/helper-protocol.md) over stdin and stdout; `internal/helper` supervises it (handshake, restarts, stderr to `~/Library/Logs/VoxtMini/helper.log`, call timings). The helper keeps no settings: Go decides (which device, when ⌘C may run, the delays, the keys) and passes it in the params. Its shapes come from the M0 spikes on a Mac (the project's `research/spikes.md`).

macOS checks the helper's permissions against VoxtMini.app, its responsible process: the prompts and System Settings name VoxtMini, and a helper outside the bundle (`VOXTMINI_HELPER`) has the app's grants too. That is why only development builds honour `VOXTMINI_HELPER` (and `VOXTMINI_LLM`, `VOXTMINI_OMNI_RUNTIME`, `VOXTMINI_DEV_LLM`); a published build, one with an update feed, runs only what it ships (`dev_overrides.go`).

## Layout

```
swift-wire/                  local Swift package: JSON lines, shared with voxtmini-llm and linked statically
helper/
  Package.swift              Swift 6, macOS 15, no third-party dependencies
  Sources/VoxtMiniHelperKit/ pure logic, tested without permissions:
    Wire.swift, WireTypes.swift   the protocol (mirror of internal/helper/proto)
    HotkeyRecognizer.swift        chords, taps, double taps, long presses, swallowing
    PCMFramer.swift               PCM16 frames and levels
    CaptureSource.swift           downmix and resampling; the test-only file input
    Apps.swift                    app.list's merge; app.icons' sizes; the web area around the focus
    ManualAccessibility.swift     which apps get AXManualAccessibility, once per process
    OutputMute.swift              the output's claims and their journal (MuteClaims), the watch's changes
    WireApple.swift, AppleKit.swift  apple.*'s types; a recogniser's text, PCM16 to floats, a chat's messages as a transcript
  Sources/VoxtMiniHelper/    the executable:
    main.swift, Server.swift      stdin/stdout, hello, routing, the capture job, slow-request lines
    Capture.swift                 AVAudioEngine, devices, watchdog
    Hotkey.swift                  the event tap
    FrontApps.swift               the app in front, AXManualAccessibility (Electron apps, app.configure's browsers)
    TextIO.swift                  focus, selection, paste
    Browser.swift                 browser URLs (AX), app.list
    AppIcons.swift                app.icons: apps' icons as PNGs
    Permissions.swift             Microphone, Accessibility, Speech Recognition
    Apple.swift                   apple.*: the jobs, Speech Recognition's permission
    AppleSpeech.swift             SFSpeechRecognizer and SpeechAnalyzer engines, locales, Apple's downloads
    AppleChat.swift               Apple Intelligence: availability, one streamed answer per apple.chat
    Output.swift                  Core Audio's output devices, their listeners, undoing on exit and sleep
  Tests/VoxtMiniHelperKitTests/  FixtureTests (helper/Fixtures), the recognizer, the framer, the file input, ManualAccessibility, OutputMute, AppleKit
  Fixtures/                  golden transcripts, shared with Go; audio/ for the file input's tests
  Support/                   Info.plist (linked into the binary), helper.entitlements
```

## Build and test

On a Mac with Xcode (from Linux through `scripts/mac.sh`):

```sh
scripts/build-helper.sh                  # release build, signed, into resources/darwin-arm64/helper/
scripts/build-helper.sh --out DIR        # elsewhere: a helper outside the app (VOXTMINI_HELPER)
cd helper && swift test                  # the Kit: fixtures, recognizer, framer
```

`go tool mygo build` ships `resources/darwin-arm64/helper/voxtmini-helper` as `VoxtMini.app/Contents/Resources/helper/voxtmini-helper`, signed with `Support/helper.entitlements` (mygo.json `macos.helperEntitlements`: the microphone under the hardened runtime). The version in `Support/Info.plist` follows mygo.json's (the build script checks).

Without Xcode, the fake helper stands in (it records a tone): `go build -o /tmp/fakehelper ./internal/helper/helpertest/cmd/fakehelper`, then `VOXTMINI_HELPER=/tmp/fakehelper`.

## Recording a file instead of the microphone (tests only)

`VOXTMINI_HELPER_CAPTURE_FILE=<audio file>` makes `capture.start` play that file (any rate and channels) through the capture path a microphone takes — downmix, resampling, framing, `capture.level` and `capture.pcm`, the same endings — at a microphone's pace (`VOXTMINI_HELPER_CAPTURE_SPEED=4` plays it four times as fast), then silence until `capture.stop`. The microphone is never asked for, so it runs on a Mac nobody sits at, from an ssh session. It exists for the headless Mac tests (`scripts/mac-e2e.sh`, `mac_e2e_test.go`; docs/helper-protocol.md §4); the app never sets it.

```sh
printf '%s\n' '{"id":"1","method":"helper.hello","params":{"protocol":1,"app":"cli"}}' \
  '{"id":"s1","method":"capture.start","params":{"maxSeconds":2}}' \
  | VOXTMINI_HELPER_CAPTURE_FILE=testdata/speech/sample-zh-en.wav helper/.build/debug/voxtmini-helper | cut -c1-120
```

## Trying it by hand

The helper answers on a terminal too (its permissions are then the terminal's, not VoxtMini's):

```sh
printf '%s\n' '{"id":"1","method":"helper.hello","params":{"protocol":1,"app":"cli"}}' \
  '{"id":"2","method":"capture.devices"}' '{"id":"3","method":"browser.url","params":{"bundleId":"com.google.Chrome"}}' \
  | helper/.build/debug/voxtmini-helper
```

In the app, the shortcuts work as soon as the helper is ready: fn (or what Transcribe's page binds) records, and the logs panel (source helper, debug level) lists each event with the app in front.
