import Foundation
import VoxtMiniWire

// Helper protocol 1 between VoxtMini (Go) and voxtmini-helper: the Swift
// mirror of internal/helper/proto. The spec is docs/helper-protocol.md;
// the golden transcripts in helper/Fixtures are decoded by both sides
// (Tests/VoxtMiniHelperKitTests/FixtureTests.swift here, go test
// ./internal/helper/proto there), so a field added on one side and not
// the other fails a test.
//
// One JSON object per line. Requests {id, method, params} go app → helper;
// responses {id, result | error} and notifications {method, params} go
// helper → app. Ids and error codes are strings. Unknown members are
// ignored; missing optional members take their defaults. A Go field with
// omitempty is a Swift optional, left nil when zero; a Go field without
// it is a Swift non-optional, always written.

public let protocolVersion = 1

// Keep the kit's public names for clients that import only this module.
public typealias JSONValue = VoxtMiniWire.JSONValue
public typealias RPCError = VoxtMiniWire.RPCError
public typealias Incoming = VoxtMiniWire.Incoming
public typealias Outgoing<P: Encodable> = VoxtMiniWire.Outgoing<P>
public typealias Empty = VoxtMiniWire.Empty
public typealias LineWriter = VoxtMiniWire.LineWriter
public let maxLine = VoxtMiniWire.maxLine
public func makeEncoder() -> JSONEncoder { VoxtMiniWire.makeEncoder() }
public func errorMessage(_ error: Error) -> String { VoxtMiniWire.errorMessage(error) }
public func monotonicMs() -> Double { VoxtMiniWire.monotonicMs() }

public enum Method {
    public static let hello = "helper.hello"
    public static let shutdown = "helper.shutdown"
    public static let jobCancel = "job.cancel"
    public static let permissionsStatus = "permissions.status"
    public static let permissionsRequest = "permissions.request"
    public static let captureDevices = "capture.devices"
    public static let captureStart = "capture.start"
    public static let captureStop = "capture.stop"
    public static let hotkeyConfigure = "hotkey.configure"
    public static let hotkeyStatus = "hotkey.status"
    public static let appFrontmost = "app.frontmost"
    public static let textFocus = "textio.focus"
    public static let textSelection = "textio.selection"
    public static let textPaste = "textio.paste"
    public static let appList = "app.list"
    public static let appConfigure = "app.configure"
    public static let appIcons = "app.icons"
    public static let browserURL = "browser.url"
    public static let outputWatch = "output.watch"
    public static let outputMute = "output.mute"
    public static let outputRelease = "output.release"
    public static let outputRecover = "output.recover"
    public static let appleStatus = "apple.status"
    public static let appleInstall = "apple.install"
    public static let appleSpeech = "apple.speech"
    public static let appleSpeechAudio = "apple.speech.audio"
    public static let appleSpeechFinish = "apple.speech.finish"
    public static let appleChat = "apple.chat"
    // Notifications, helper → app.
    public static let captureStarted = "capture.started"
    public static let captureLevel = "capture.level"
    public static let capturePCM = "capture.pcm"
    public static let captureRestarted = "capture.restarted"
    public static let devicesChanged = "capture.devices.changed"
    public static let hotkeyEvent = "hotkey.event"
    public static let hotkeyState = "hotkey.state"
    public static let appActivated = "app.activated"
    public static let outputChanged = "output.changed"
    public static let outputReleased = "output.released"
    public static let appleProgress = "apple.progress"
    public static let appleStarted = "apple.speech.started"
    public static let applePartial = "apple.partial"
    public static let appleDelta = "apple.delta"
    public static let log = "log"

    /// Every request, in the order hello lists them.
    public static let requests = [
        hello, shutdown, jobCancel, permissionsStatus, permissionsRequest,
        captureDevices, captureStart, captureStop, hotkeyConfigure, hotkeyStatus,
        appFrontmost, appList, appConfigure, appIcons, textFocus, textSelection, textPaste,
        browserURL, outputWatch, outputMute, outputRelease, outputRecover,
        appleStatus, appleInstall, appleSpeech, appleSpeechAudio, appleSpeechFinish, appleChat,
    ]
    public static let notifications = [
        captureStarted, captureLevel, capturePCM, captureRestarted, hotkeyEvent, hotkeyState, appActivated,
        outputChanged, outputReleased, devicesChanged, appleProgress, appleStarted, applePartial, appleDelta, log,
    ]

    /// Long-running, cancellable requests (job.cancel; notifications name them in "job").
    public static func isJob(_ method: String) -> Bool {
        [captureStart, appleInstall, appleSpeech, appleChat].contains(method)
    }
}

public enum Code {
    public static let badRequest = RPCError.badRequestCode
    public static let methodNotFound = "method_not_found"
    public static let notInitialized = "not_initialized"
    public static let protocolMismatch = "protocol_mismatch"
    public static let busy = "busy"
    public static let cancelled = "cancelled"
    public static let permissionDenied = "permission_denied"
    public static let deviceUnavailable = "device_unavailable"
    public static let unsupported = "unsupported"
    public static let timeout = "timeout"
    public static let `internal` = "internal"
    public static let contextLength = "context_length"
    public static let refused = "refused"

    public static let all: Set<String> = [
        badRequest, methodNotFound, notInitialized, protocolMismatch, busy, cancelled,
        permissionDenied, deviceUnavailable, unsupported, timeout, `internal`, contextLength, refused,
    ]
}

extension RPCError {
    /// permission_denied for permission (PermissionName).
    public static func denied(_ permission: String, _ message: String) -> RPCError {
        RPCError(Code.permissionDenied, message, data: .object(["permission": .string(permission)]))
    }

    /// unsupported, naming the capability (Capability).
    public static func unsupported(_ capability: String, _ message: String) -> RPCError {
        RPCError(Code.unsupported, message, data: .object(["capability": .string(capability)]))
    }
}
