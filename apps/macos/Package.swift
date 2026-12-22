// swift-tools-version: 5.9
import PackageDescription

let package = Package(
	name: "TaoBlogNotebook",
	platforms: [.macOS(.v13)],
	products: [.executable(name: "TaoBlogNotebook", targets: ["NotebookApp"])],
	targets: [
		.executableTarget(name: "NotebookApp", exclude: ["Resources/Bridge.ts"], resources: [.copy("Resources/Bridge.js")]),
	]
)
