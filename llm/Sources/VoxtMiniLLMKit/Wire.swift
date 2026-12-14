import Foundation
import VoxtMiniWire

// LLM protocol 1 between VoxtMini (Go) and voxtmini-llm: the Swift mirror of
// internal/llmrt/wire. The spec is docs/llm-protocol.md; the golden
// transcripts in llm/Fixtures are decoded by both sides
// (Tests/VoxtMiniLLMKitTests/FixtureTests.swift here, go test
// ./internal/llmrt/wire there), so a field added on one side and not the
// other fails a test.
//
// One JSON object per line. Requests {id, method, params} go app → process;
// responses {id, result | error} and notifications {method, params} go
// process → app. A Go field with omitempty is a Swift optional, left nil
// when zero; a Go field without it is a Swift non-optional, always written.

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
    public static let hello = "llm.hello"
    public static let shutdown = "llm.shutdown"
    public static let jobCancel = "job.cancel"
    public static let load = "model.load"
    public static let unload = "model.unload"
    public static let status = "model.status"
    public static let chat = "chat"
    // Notifications, process → app.
    public static let chatDelta = "chat.delta"
    public static let log = "log"

    /// Every request, in the order hello lists them.
    public static let requests = [hello, shutdown, jobCancel, load, unload, status, chat]
    public static let notifications = [chatDelta, log]

    /// Long-running, cancellable requests.
    public static func isJob(_ method: String) -> Bool { method == chat }
}

public enum Code {
    public static let badRequest = RPCError.badRequestCode
    public static let methodNotFound = "method_not_found"
    public static let notInitialized = "not_initialized"
    public static let protocolMismatch = "protocol_mismatch"
    public static let cancelled = "cancelled"
    public static let loadFailed = "load_failed"
    public static let contextLength = "context_length"
    public static let `internal` = "internal"

    public static let all: Set<String> = [
        badRequest, methodNotFound, notInitialized, protocolMismatch, cancelled, loadFailed, contextLength, `internal`,
    ]
}

extension JSONValue {
    /// The value as a chat template takes it (Jinja's context).
    public var sendable: any Sendable {
        switch self {
        case .null: return Optional<String>.none as any Sendable
        case .bool(let b): return b
        case .int(let i): return Int(i)
        case .double(let d): return d
        case .string(let s): return s
        case .array(let a): return a.map(\.sendable)
        case .object(let o): return o.mapValues(\.sendable)
        }
    }
}

/// error as the wire's: a cancellation is `cancelled`, an unknown error
/// `internal`.
public func rpcError(_ error: Error) -> RPCError {
    if let e = error as? RPCError { return e }
    if error is CancellationError { return RPCError(Code.cancelled, "The chat was cancelled") }
    return RPCError(Code.internal, errorMessage(error))
}
