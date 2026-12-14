import Foundation

// The helper and LLM protocols use the same JSON-lines envelope. Method
// names, payloads and protocol versions belong to the individual kits.

/// Longest line either protocol allows, in bytes.
public let maxLine = 4 << 20

// MARK: - Arbitrary JSON (error data)

/// Any JSON value; integers stay integers.
public enum JSONValue: Codable, Equatable, Sendable {
    case null
    case bool(Bool)
    case int(Int64)
    case double(Double)
    case string(String)
    case array([JSONValue])
    case object([String: JSONValue])

    public init(from decoder: Decoder) throws {
        let c = try decoder.singleValueContainer()
        if c.decodeNil() {
            self = .null
        } else if let b = try? c.decode(Bool.self) {
            self = .bool(b)
        } else if let i = try? c.decode(Int64.self) {
            self = .int(i)
        } else if let d = try? c.decode(Double.self) {
            self = .double(d)
        } else if let s = try? c.decode(String.self) {
            self = .string(s)
        } else if let a = try? c.decode([JSONValue].self) {
            self = .array(a)
        } else {
            self = .object(try c.decode([String: JSONValue].self))
        }
    }

    public func encode(to encoder: Encoder) throws {
        var c = encoder.singleValueContainer()
        switch self {
        case .null: try c.encodeNil()
        case .bool(let b): try c.encode(b)
        case .int(let i): try c.encode(i)
        case .double(let d): try c.encode(d)
        case .string(let s): try c.encode(s)
        case .array(let a): try c.encode(a)
        case .object(let o): try c.encode(o)
        }
    }
}

// MARK: - Envelope

public struct RPCError: Codable, Error, Sendable, LocalizedError {
    public static let badRequestCode = "bad_request"

    public var code: String
    public var message: String
    public var data: JSONValue?

    public init(_ code: String, _ message: String, data: JSONValue? = nil) {
        self.code = code
        self.message = message
        self.data = data
    }

    public var errorDescription: String? { message }
}

/// The text of an error for the app: the error's own words, not Cocoa's
/// generic "The operation couldn’t be completed".
public func errorMessage(_ error: Error) -> String {
    if let e = error as? LocalizedError, let d = e.errorDescription, !d.isEmpty {
        return d
    }
    if type(of: error) is NSError.Type {
        return (error as NSError).localizedDescription
    }
    let d = String(describing: error)
    return d.isEmpty ? (error as NSError).localizedDescription : d
}

/// A decoded line. Params and result stay raw JSON until the method is known.
public struct Incoming: Sendable {
    public var id: String?
    public var method: String?
    public var params: Data?
    public var result: Data?
    public var error: RPCError?

    public init(id: String? = nil, method: String? = nil, params: Data? = nil) {
        self.id = id
        self.method = method
        self.params = params
    }

    public enum Kind { case request, notification, response, invalid }

    public var kind: Kind {
        let m = !(method ?? "").isEmpty, i = !(id ?? "").isEmpty
        if m && result == nil && error == nil { return i ? .request : .notification }
        if !m && i && ((result == nil) != (error == nil)) { return .response }
        return .invalid
    }

    /// Skips blank lines and returns nil at EOF. Each server decides how
    /// to handle a malformed line and when to stop reading.
    public static func readNonemptyLine() -> String? {
        while let line = readLine(strippingNewline: true) {
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if !trimmed.isEmpty { return trimmed }
        }
        return nil
    }

    /// Parses one line; fails on malformed JSON or a non-object.
    public static func decode(_ line: Data) throws -> Incoming {
        guard let obj = try JSONSerialization.jsonObject(with: line, options: [.fragmentsAllowed]) as? [String: Any] else {
            throw RPCError(RPCError.badRequestCode, "A message must be a JSON object")
        }
        var m = Incoming()
        m.id = obj["id"] as? String
        m.method = obj["method"] as? String
        if let p = obj["params"], !(p is NSNull) {
            m.params = try JSONSerialization.data(withJSONObject: p, options: [.fragmentsAllowed])
        }
        if let r = obj["result"], !(r is NSNull) {
            m.result = try JSONSerialization.data(withJSONObject: r, options: [.fragmentsAllowed])
        }
        if let e = obj["error"], !(e is NSNull) {
            let data = try JSONSerialization.data(withJSONObject: e, options: [.fragmentsAllowed])
            m.error = try JSONDecoder().decode(RPCError.self, from: data)
        }
        return m
    }

    /// Decodes params as T; absent params decode from {}. A failure is a
    /// bad_request.
    public func decodeParams<T: Decodable>(_ type: T.Type) throws -> T {
        do {
            return try JSONDecoder().decode(T.self, from: params ?? Data("{}".utf8))
        } catch {
            throw RPCError(RPCError.badRequestCode, "Bad params for \(method ?? "?"): \(error)")
        }
    }

    public func decodeResult<T: Decodable>(_ type: T.Type) throws -> T {
        try JSONDecoder().decode(T.self, from: result ?? Data("{}".utf8))
    }
}

/// An outgoing message. Exactly one of the shapes: see Incoming.Kind.
public struct Outgoing<P: Encodable>: Encodable {
    public var id: String?
    public var method: String?
    public var params: P?
    public var result: P?
    public var error: RPCError?

    public init(id: String? = nil, method: String? = nil, params: P? = nil, result: P? = nil, error: RPCError? = nil) {
        self.id = id
        self.method = method
        self.params = params
        self.result = result
        self.error = error
    }

    public static func notification(_ method: String, _ params: P) -> Outgoing {
        Outgoing(method: method, params: params)
    }

    public static func response(_ id: String, _ result: P) -> Outgoing {
        Outgoing(id: id, result: result)
    }
}

extension Outgoing where P == Empty {
    public static func failure(_ id: String, _ error: RPCError) -> Outgoing {
        Outgoing(id: id, error: error)
    }
}

public func makeEncoder() -> JSONEncoder {
    let e = JSONEncoder()
    e.outputFormatting = [.withoutEscapingSlashes]
    return e
}

/// Params or result of methods that take or return nothing.
public struct Empty: Codable, Sendable {
    public init() {}
}

/// Milliseconds of a monotonic clock (CLOCK_UPTIME_RAW).
public func monotonicMs() -> Double {
    Double(clock_gettime_nsec_np(CLOCK_UPTIME_RAW)) / 1e6
}
