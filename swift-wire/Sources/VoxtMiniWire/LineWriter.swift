import Foundation

/// Writes protocol lines, one whole line at a time, to a sink (the
/// process's original stdout; a buffer in tests).
public final class LineWriter: @unchecked Sendable {
    private let logPrefix: String
    private let sink: @Sendable (Data) -> Void
    private let lock = NSLock()
    private let encoder = makeEncoder()

    public init(logPrefix: String, sink: @escaping @Sendable (Data) -> Void) {
        self.logPrefix = logPrefix
        self.sink = sink
    }

    private func send<P: Encodable>(_ message: Outgoing<P>) {
        guard var data = try? encoder.encode(message) else {
            FileHandle.standardError.write(Data("[\(logPrefix)] could not encode a \(message.method ?? "response") message\n".utf8))
            return
        }
        data.append(0x0A)
        lock.withLock { sink(data) }
    }

    public func result<P: Encodable>(_ id: String, _ value: P) { send(Outgoing.response(id, value)) }
    public func fail(_ id: String, _ error: RPCError) { send(Outgoing<Empty>.failure(id, error)) }
    public func notify<P: Encodable>(_ method: String, _ params: P) { send(Outgoing.notification(method, params)) }
}
