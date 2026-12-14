// swift-tools-version:6.0
import PackageDescription

// Each process builds its own copy of the codec. No runtime library to stage,
// and the helper never needs to resolve the language model dependencies.
let package = Package(
    name: "VoxtMiniWire",
    platforms: [.macOS(.v15)],
    products: [
        .library(name: "VoxtMiniWire", type: .static, targets: ["VoxtMiniWire"]),
    ],
    targets: [.target(name: "VoxtMiniWire")]
)
