import Foundation

// 地址只能来自 App 内置服务的启动握手。
struct SiteAddress: Equatable {
	let origin: URL
	var notebook: URL { origin.appendingPathComponent("admin/notes") }

	init(_ input: String) throws {
		guard let parts = URLComponents(string: input), parts.scheme == "http", parts.host == "localhost",
			let port = parts.port, (1...65535).contains(port), parts.user == nil, parts.password == nil,
			parts.query == nil, parts.fragment == nil, parts.path.isEmpty, let origin = parts.url
		else { throw LocalNotebookServerAddressError.invalid }
		self.origin = origin
	}

	func contains(_ url: URL) -> Bool {
		url.scheme == origin.scheme && url.host == origin.host && url.port == origin.port
	}
}

enum LocalNotebookServerAddressError: LocalizedError {
	case invalid
	var errorDescription: String? { "内置服务返回了无效的本机地址。" }
}
