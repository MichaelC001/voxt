@testable import VoxtMiniHelperKit
import XCTest

// Table-style tests of the recognizer with synthetic flag sequences.
final class HotkeyRecognizerTests: XCTestCase {
    let fn = RawFlags.secondaryFn
    let shift = RawFlags.shift | 0x2 // left shift device bit
    let ctrl = RawFlags.control | 0x1
    let rcmd = RawFlags.command | 0x10
    let lcmd = RawFlags.command | 0x8

    func defaults(_ extra: [Binding] = []) -> HotkeyConfig {
        HotkeyConfig(bindings: [
            Binding(id: "transcribe", modifiers: [.fn: .any], behavior: .tap),
            Binding(id: "translate", modifiers: [.fn: .any, .shift: .any], behavior: .tap),
            Binding(id: "rewrite", modifiers: [.fn: .any, .control: .any], behavior: .tap),
        ] + extra, doubleTapMs: 400, longPressMs: 300, tapMaxMs: 1000)
    }

    /// Feeds (t, keyCode, flags) flag events and ticks to `until`.
    func run(_ c: HotkeyConfig, _ seq: [(Double, UInt16, UInt64)], until: Double? = nil) -> [String] {
        var r = HotkeyRecognizer(config: c)
        var fired: [String] = []
        for (t, k, f) in seq {
            fired += r.handle(.flagsChanged(keyCode: k, flags: f, t: t)).events.map { "\($0.binding):\($0.phase.rawValue)" }
        }
        if let until { fired += r.tick(now: until).map { "\($0.binding):\($0.phase.rawValue)" } }
        return fired
    }

    func testFnTap() {
        XCTAssertEqual(run(defaults(), [(0, 63, fn), (80, 63, 0)]), ["transcribe:trigger"])
    }

    func testFnShiftIsTranslateNotTranscribe() {
        // fn down, shift down, fn up, shift up.
        XCTAssertEqual(run(defaults(), [(0, 63, fn), (40, 56, fn | shift), (120, 63, shift), (150, 56, 0)]), ["translate:trigger"])
    }

    func testShiftFirstThenFn() {
        XCTAssertEqual(run(defaults(), [(0, 56, shift), (30, 63, fn | shift), (100, 63, shift), (110, 56, 0)]), ["translate:trigger"])
    }

    func testFnCtrl() {
        XCTAssertEqual(run(defaults(), [(0, 63, fn), (40, 59, fn | ctrl), (90, 59, fn), (100, 63, 0)]), ["rewrite:trigger"])
    }

    func testFnWithOtherKeyIsSpoiled() {
        var r = HotkeyRecognizer(config: defaults())
        _ = r.handle(.flagsChanged(keyCode: 63, flags: fn, t: 0))
        _ = r.handle(.keyDown(keyCode: 124, flags: fn, isRepeat: false, t: 50)) // fn+→
        _ = r.handle(.keyUp(keyCode: 124, flags: fn, t: 80))
        XCTAssertTrue(r.handle(.flagsChanged(keyCode: 63, flags: 0, t: 100)).events.isEmpty)
    }

    func testLongHoldIsNoTap() {
        XCTAssertEqual(run(defaults(), [(0, 63, fn), (1500, 63, 0)]), [])
    }

    func testDoubleTapDefersTap() {
        let c = defaults([Binding(id: "dbl", modifiers: [.fn: .any], behavior: .doubleTap)])
        // single tap: fires after the window
        XCTAssertEqual(run(c, [(0, 63, fn), (60, 63, 0)], until: 459), [])
        XCTAssertEqual(run(c, [(0, 63, fn), (60, 63, 0)], until: 461), ["transcribe:trigger"])
        // double tap
        XCTAssertEqual(run(c, [(0, 63, fn), (60, 63, 0), (200, 63, fn), (260, 63, 0)], until: 2000), ["dbl:trigger"])
        // second tap too late: two taps
        XCTAssertEqual(run(c, [(0, 63, fn), (60, 63, 0), (600, 63, fn), (660, 63, 0)], until: 2000),
                       ["transcribe:trigger", "transcribe:trigger"])
    }

    /// Real double tap on mac-air (10:45:28): releases 450 ms apart, but the
    /// second press began 303 ms after the first release. It is a double tap,
    /// and the deferred single tap must not fire while the second is down.
    func testDoubleTapJudgedBySecondPress() {
        let c = defaults([Binding(id: "dbl", modifiers: [.fn: .any], behavior: .doubleTap)])
        var r = HotkeyRecognizer(config: c)
        var fired: [String] = []
        _ = r.handle(.flagsChanged(keyCode: 63, flags: fn, t: 0))
        _ = r.handle(.flagsChanged(keyCode: 63, flags: 0, t: 155))
        _ = r.handle(.flagsChanged(keyCode: 63, flags: fn, t: 458))
        XCTAssertNil(r.nextDeadline) // no timer while the chord is down
        fired += r.tick(now: 560).map(\.binding) // past 155+400, second tap still down
        fired += r.handle(.flagsChanged(keyCode: 63, flags: 0, t: 605)).events.map(\.binding)
        fired += r.tick(now: 3000).map(\.binding)
        XCTAssertEqual(fired, ["dbl"])
    }

    func testActiveFiresTapAtOnce() {
        var c = defaults([Binding(id: "dbl", modifiers: [.fn: .any], behavior: .doubleTap)])
        c.active = true
        XCTAssertEqual(run(c, [(0, 63, fn), (60, 63, 0)]), ["transcribe:trigger"])
    }

    func testRightCommandLongPress() {
        let c = HotkeyConfig(bindings: [Binding(id: "ptt", modifiers: [.command: .right], behavior: .longPress)], longPressMs: 300)
        var r = HotkeyRecognizer(config: c)
        XCTAssertTrue(r.handle(.flagsChanged(keyCode: 54, flags: rcmd, t: 0)).events.isEmpty)
        XCTAssertEqual(r.nextDeadline, 300)
        XCTAssertEqual(r.tick(now: 300).map(\.phase), [.down])
        XCTAssertEqual(r.handle(.flagsChanged(keyCode: 54, flags: 0, t: 2000)).events.map(\.phase), [.up])
    }

    func testLeftCommandIsNotRightCommand() {
        let c = HotkeyConfig(bindings: [Binding(id: "rc", modifiers: [.command: .right], behavior: .tap)])
        XCTAssertEqual(run(c, [(0, 55, lcmd), (60, 55, 0)]), [])
        XCTAssertEqual(run(c, [(0, 54, rcmd), (60, 54, 0)]), ["rc:trigger"])
    }

    func testLongPressWaitsForMoreSpecific() {
        let c = HotkeyConfig(bindings: [
            Binding(id: "t", modifiers: [.fn: .any], behavior: .longPress),
            Binding(id: "tr", modifiers: [.fn: .any, .shift: .any], behavior: .tap),
        ], longPressMs: 300)
        var r = HotkeyRecognizer(config: c)
        _ = r.handle(.flagsChanged(keyCode: 63, flags: fn, t: 0))
        _ = r.handle(.flagsChanged(keyCode: 56, flags: fn | shift, t: 100))
        XCTAssertTrue(r.tick(now: 400).isEmpty)
        _ = r.handle(.flagsChanged(keyCode: 56, flags: fn, t: 450))
        XCTAssertEqual(r.handle(.flagsChanged(keyCode: 63, flags: 0, t: 500)).events.map(\.binding), ["tr"])
    }

    func testKeyBindingSwallowsDownAndUp() {
        let c = HotkeyConfig(bindings: [Binding(id: "paste", modifiers: [.control: .any, .command: .any], key: 9, behavior: .tap)])
        var r = HotkeyRecognizer(config: c)
        let d = r.handle(.keyDown(keyCode: 9, flags: RawFlags.control | RawFlags.command, isRepeat: false, t: 0))
        XCTAssertTrue(d.swallow)
        XCTAssertEqual(d.events.map(\.binding), ["paste"])
        XCTAssertTrue(r.handle(.keyUp(keyCode: 9, flags: RawFlags.control | RawFlags.command, t: 50)).swallow)
        // plain ⌘V passes
        XCTAssertFalse(r.handle(.keyDown(keyCode: 9, flags: RawFlags.command, isRepeat: false, t: 100)).swallow)
        XCTAssertFalse(r.handle(.keyUp(keyCode: 9, flags: RawFlags.command, t: 120)).swallow)
    }

    func testEscapeOnlyWhenActive() {
        var c = defaults()
        var r = HotkeyRecognizer(config: c)
        XCTAssertFalse(r.handle(.keyDown(keyCode: 53, flags: 0, isRepeat: false, t: 0)).swallow)
        _ = r.handle(.keyUp(keyCode: 53, flags: 0, t: 10))
        c.active = true
        r.configure(c)
        let e = r.handle(.keyDown(keyCode: 53, flags: 0, isRepeat: false, t: 20))
        XCTAssertTrue(e.swallow)
        XCTAssertEqual(e.events.map(\.binding), ["escape"])
        XCTAssertTrue(r.handle(.keyUp(keyCode: 53, flags: 0, t: 30)).swallow)
        // "Escape cancels" off: it passes, reported to nobody.
        c.passEscape = true
        r.configure(c)
        let p = r.handle(.keyDown(keyCode: 53, flags: 0, isRepeat: false, t: 40))
        XCTAssertFalse(p.swallow)
        XCTAssertTrue(p.events.isEmpty)
        XCTAssertFalse(r.handle(.keyUp(keyCode: 53, flags: 0, t: 50)).swallow)
    }

    /// Seen on macOS 26 (synthetic events): fn's release after fn+⌃ never
    /// arrives. The next fn press must not be read as a continuation.
    func testMissedFnReleaseRecovers() {
        let c = defaults([Binding(id: "dbl", modifiers: [.fn: .any], behavior: .doubleTap)])
        var r = HotkeyRecognizer(config: c)
        var fired: [String] = []
        for (t, k, f) in [(0.0, UInt16(63), fn), (40, 59, fn | ctrl), (120, 59, fn), /* fn up lost */
                          (1500, 63, fn), (1570, 63, 0), (1690, 63, fn), (1760, 63, 0)] as [(Double, UInt16, UInt64)] {
            fired += r.handle(.flagsChanged(keyCode: k, flags: f, t: t)).events.map(\.binding)
        }
        fired += r.tick(now: 3000).map(\.binding)
        XCTAssertEqual(fired, ["dbl"])
        XCTAssertEqual(r.missedEvents, 1)
    }

    func testGlobeKeyEventsDoNotSpoilAndAreSwallowedWithSwallowFn() {
        var c = defaults()
        var r = HotkeyRecognizer(config: c)
        _ = r.handle(.flagsChanged(keyCode: 63, flags: fn, t: 0))
        _ = r.handle(.flagsChanged(keyCode: 63, flags: 0, t: 80))
        XCTAssertFalse(r.handle(.keyDown(keyCode: 179, flags: 0, isRepeat: false, t: 81)).swallow)
        c.swallowFn = true
        r = HotkeyRecognizer(config: c)
        XCTAssertTrue(r.handle(.keyDown(keyCode: 179, flags: 0, isRepeat: false, t: 81)).swallow)
        XCTAssertTrue(r.handle(.keyUp(keyCode: 179, flags: 0, t: 82)).swallow)
    }

    func testSwallowFn() {
        var c = defaults()
        c.swallowFn = true
        var r = HotkeyRecognizer(config: c)
        XCTAssertTrue(r.handle(.flagsChanged(keyCode: 63, flags: fn, t: 0)).swallow)
        XCTAssertFalse(r.handle(.flagsChanged(keyCode: 56, flags: fn | shift, t: 10)).swallow)
        XCTAssertTrue(r.handle(.flagsChanged(keyCode: 63, flags: shift, t: 20)).swallow)
    }

    /// Fn+Space is not Space: the bare key types, and only fn's fires.
    func testFnKeyBindingNeedsFn() {
        var r = HotkeyRecognizer(config: HotkeyConfig(bindings: [
            Binding(id: "fnSpace", modifiers: [.fn: .any], key: 49, behavior: .tap),
            Binding(id: "fnMouse", modifiers: [.fn: .any], mouseButton: 2, behavior: .tap),
            Binding(id: "f6", modifiers: [:], key: 97, behavior: .tap),
        ], swallowFn: true))
        let bare = feed(&r, [.keyDown(keyCode: 49, flags: 0, isRepeat: false, t: 0), .keyUp(keyCode: 49, flags: 0, t: 40),
                             .mouseButton(button: 2, down: true, flags: 0, t: 100), .mouseButton(button: 2, down: false, flags: 0, t: 140)])
        XCTAssertEqual(bare.fired, [])
        XCTAssertFalse(bare.swallowed.contains(true))
        let held = feed(&r, [.flagsChanged(keyCode: 63, flags: fn, t: 200), .keyDown(keyCode: 49, flags: fn, isRepeat: false, t: 240),
                             .keyUp(keyCode: 49, flags: fn, t: 280), .mouseButton(button: 2, down: true, flags: fn, t: 300),
                             .mouseButton(button: 2, down: false, flags: fn, t: 340), .flagsChanged(keyCode: 63, flags: 0, t: 400)])
        XCTAssertEqual(held.fired, ["fnSpace", "fnMouse"])
        XCTAssertEqual(held.swallowed, [false, true, true, true, true, false])
        // An F-key's own fn flag does not matter to a binding without fn.
        XCTAssertEqual(feed(&r, [.keyDown(keyCode: 97, flags: fn, isRepeat: false, t: 500)]).fired, ["f6"])
    }

    // MARK: fn bound only in chords (FB-1015)

    /// Translate on fn+⇧, nothing on fn alone.
    func chordsOnly() -> HotkeyRecognizer {
        HotkeyRecognizer(config: HotkeyConfig(bindings: [
            Binding(id: "transcribe", modifiers: [.option: .right], behavior: .tap),
            Binding(id: "translate", modifiers: [.fn: .any, .shift: .any], behavior: .tap),
        ], swallowFn: true))
    }

    /// Feeds inputs; what fired and which were swallowed.
    func feed(_ r: inout HotkeyRecognizer, _ inputs: [KeyInput]) -> (fired: [String], swallowed: [Bool]) {
        let res = inputs.map { r.handle($0) }
        return (res.flatMap(\.events).map(\.binding), res.map(\.swallow))
    }

    func globe(_ t: Double, flags: UInt64 = 0) -> [KeyInput] {
        [.keyDown(keyCode: 179, flags: flags, isRepeat: false, t: t), .keyUp(keyCode: 179, flags: flags, t: t + 1)]
    }

    func testFnAlonePassesWhenOnlyChordsAreBound() {
        var r = chordsOnly()
        let tap = feed(&r, [.flagsChanged(keyCode: 63, flags: fn, t: 0), .flagsChanged(keyCode: 63, flags: 0, t: 80)] + globe(81))
        XCTAssertEqual(tap.fired, [])
        XCTAssertEqual(tap.swallowed, [false, false, false, false])
    }

    func testGlobeAfterBoundChordIsSwallowed() {
        // ⇧ released first, fn last.
        var r = chordsOnly()
        let a = feed(&r, [.flagsChanged(keyCode: 63, flags: fn, t: 0), .flagsChanged(keyCode: 56, flags: fn | shift, t: 40),
                          .flagsChanged(keyCode: 56, flags: fn, t: 100), .flagsChanged(keyCode: 63, flags: 0, t: 120)] + globe(121))
        XCTAssertEqual(a.fired, ["translate"])
        XCTAssertEqual(a.swallowed, [false, false, false, false, true, true])
        // fn alone right after it is macOS's again.
        let b = feed(&r, [.flagsChanged(keyCode: 63, flags: fn, t: 200), .flagsChanged(keyCode: 63, flags: 0, t: 260)] + globe(261))
        XCTAssertEqual(b.swallowed, [false, false, false, false])
        // fn released first: 🌐 comes while ⇧ is still down.
        let c = feed(&r, [.flagsChanged(keyCode: 63, flags: fn, t: 1000), .flagsChanged(keyCode: 56, flags: fn | shift, t: 1040),
                          .flagsChanged(keyCode: 63, flags: shift, t: 1100)] + globe(1101, flags: shift)
                     + [.flagsChanged(keyCode: 56, flags: 0, t: 1150)])
        XCTAssertEqual(c.fired, ["translate"])
        XCTAssertEqual(c.swallowed, [false, false, false, true, true, false])
    }

    func testGlobePassesAfterOtherChords() {
        var r = chordsOnly()
        // fn+⌃ is not bound.
        let a = feed(&r, [.flagsChanged(keyCode: 63, flags: fn, t: 0), .flagsChanged(keyCode: 59, flags: fn | ctrl, t: 40),
                          .flagsChanged(keyCode: 59, flags: fn, t: 100), .flagsChanged(keyCode: 63, flags: 0, t: 120)] + globe(121))
        XCTAssertEqual(a.swallowed, [false, false, false, false, false, false])
        // fn+⇧+→ selects text: the chord is spoiled.
        let b = feed(&r, [.flagsChanged(keyCode: 63, flags: fn, t: 1000), .flagsChanged(keyCode: 56, flags: fn | shift, t: 1040),
                          .keyDown(keyCode: 124, flags: fn | shift, isRepeat: false, t: 1060), .keyUp(keyCode: 124, flags: fn | shift, t: 1080),
                          .flagsChanged(keyCode: 56, flags: fn, t: 1100), .flagsChanged(keyCode: 63, flags: 0, t: 1120)] + globe(1121))
        XCTAssertEqual(b.fired, [])
        XCTAssertFalse(b.swallowed.contains(true))
        // A 🌐 event long after the chord is not its own.
        let c = feed(&r, [.flagsChanged(keyCode: 63, flags: fn, t: 2000), .flagsChanged(keyCode: 56, flags: fn | shift, t: 2040),
                          .flagsChanged(keyCode: 56, flags: fn, t: 2100), .flagsChanged(keyCode: 63, flags: 0, t: 2120)] + globe(3000))
        XCTAssertEqual(c.swallowed.suffix(2), [false, false])
    }

    /// fn alone bound in any behaviour is VoxtMini's, chords beside it or not.
    func testFnAloneBoundIsSwallowed() {
        for b in [Behavior.tap, .doubleTap, .longPress] {
            var r = HotkeyRecognizer(config: HotkeyConfig(bindings: [
                Binding(id: "fn", modifiers: [.fn: .any], behavior: b),
                Binding(id: "translate", modifiers: [.fn: .any, .shift: .any], behavior: .tap),
            ], swallowFn: true))
            let tap = feed(&r, [.flagsChanged(keyCode: 63, flags: fn, t: 0), .flagsChanged(keyCode: 63, flags: 0, t: 80)] + globe(81))
            XCTAssertEqual(tap.swallowed, [true, true, true, true], "\(b)")
        }
    }
}

final class PCMFramerTests: XCTestCase {
    func testFramesAndLevels() {
        var f = PCMFramer(sampleRate: 16000, frameMs: 100, levelHz: 20)
        let r = f.push([Float](repeating: 0.5, count: 3300))
        XCTAssertEqual(r.frames.map(\.seq), [0, 1])
        XCTAssertEqual(r.frames.map(\.offset), [0, 1600])
        XCTAssertEqual(r.frames[0].pcm.count, 3200)
        XCTAssertEqual(r.levels.count, 4)
        XCTAssertEqual(r.levels[0].rms, -6.0, accuracy: 0.1)
        let last = f.flush()
        XCTAssertEqual(last?.pcm.count, 200)
        XCTAssertEqual(last?.offset, 3200)
        // 0.5 → 16383 little-endian
        XCTAssertEqual(r.frames[0].pcm[0], 0xFF)
        XCTAssertEqual(r.frames[0].pcm[1], 0x3F)
    }
}
