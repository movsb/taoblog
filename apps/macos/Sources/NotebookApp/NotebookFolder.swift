import Foundation

struct NotebookFolder: Equatable {
	private struct Manifest: Codable {
		let format: String
		let version: Int
		let id: UUID
	}

	let directory: URL
	let id: UUID
	var name: String { directory.lastPathComponent }

	static func create(at url: URL) throws -> NotebookFolder {
		let directory = url.standardizedFileURL
		guard !directory.lastPathComponent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { throw Failure.invalidName }
		guard !FileManager.default.fileExists(atPath: directory.path) else { throw Failure.alreadyExists }
		try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
		let manifest = Manifest(format: "taoblog-notebook", version: 1, id: UUID())
		try JSONEncoder().encode(manifest).write(to: directory.appendingPathComponent("notebook.json"), options: .atomic)
		return try open(directory)
	}

	static func open(_ url: URL) throws -> NotebookFolder {
		let directory = url.resolvingSymlinksInPath().standardizedFileURL
		guard (try directory.resourceValues(forKeys: [.isDirectoryKey])).isDirectory == true else { throw Failure.invalidNotebook }
		let data: Data
		do { data = try Data(contentsOf: directory.appendingPathComponent("notebook.json")) }
		catch { throw Failure.invalidNotebook }
		guard let manifest = try? JSONDecoder().decode(Manifest.self, from: data), manifest.format == "taoblog-notebook", manifest.version == 1 else { throw Failure.invalidNotebook }
		return NotebookFolder(directory: directory, id: manifest.id)
	}

	func bookmark() throws -> Data { try directory.bookmarkData(options: .minimalBookmark, includingResourceValuesForKeys: nil, relativeTo: nil) }
	static func restore(_ data: Data) throws -> NotebookFolder {
		var stale = false
		let url = try URL(resolvingBookmarkData: data, options: [.withoutUI, .withoutMounting], relativeTo: nil, bookmarkDataIsStale: &stale)
		return try open(url)
	}

	enum Failure: LocalizedError {
		case invalidName, alreadyExists, invalidNotebook
		var errorDescription: String? {
			switch self {
				case .invalidName: return "请输入笔记本名称。"
				case .alreadyExists: return "该目录已存在。请选择新的名称，或使用“打开笔记本”访问现有目录。"
				case .invalidNotebook: return "此目录不是笔记本。请选择包含 notebook.json 的笔记本目录。"
			}
		}
	}
}
