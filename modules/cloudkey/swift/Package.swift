// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Cloudkey",
    platforms: [.macOS(.v13)],
    products: [.library(name: "Cloudkey", type: .dynamic, targets: ["Cloudkey"])],
    dependencies: [],
    targets: [
        .target(name: "Cloudkey"),
    ],
    swiftLanguageModes: [.v5]
)
