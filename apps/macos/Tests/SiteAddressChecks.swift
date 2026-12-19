import Foundation

@main
struct NotebookChecks {
	static func main() throws {
		let address = try SiteAddress("http://localhost:32100")
		precondition(address.notebook.absoluteString == "http://localhost:32100/admin/notes")
		precondition(address.contains(URL(string: "http://localhost:32100/v3/posts/1")!))
		precondition(!address.contains(URL(string: "http://localhost:32101/")!))
		for input in ["https://example.com", "http://localhost", "http://localhost:0", "http://localhost:65536", "http://user:password@localhost:32100", "http://localhost:32100/path", "http://127.0.0.1:32100"] {
			do { _ = try SiteAddress(input); fatalError("Invalid local address accepted: \(input)") }
			catch LocalNotebookServerAddressError.invalid {}
		}

		let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString, isDirectory: true)
		try FileManager.default.createDirectory(at: root, withIntermediateDirectories: false)
		defer { try? FileManager.default.removeItem(at: root) }
		let first = try NotebookFolder.create(at: root.appendingPathComponent("个人笔记", isDirectory: true))
		let second = try NotebookFolder.create(at: root.appendingPathComponent("工作笔记", isDirectory: true))
		precondition(first.name == "个人笔记" && first.id != second.id)
		let reopened = try NotebookFolder.open(first.directory)
		precondition(reopened == first)
		let restored = try NotebookFolder.restore(first.bookmark())
		precondition(restored == first)
		do { _ = try NotebookFolder.create(at: first.directory); fatalError("Existing directory overwritten") }
		catch NotebookFolder.Failure.alreadyExists {}
		do { _ = try NotebookFolder.open(root); fatalError("Non-notebook directory accepted") }
		catch NotebookFolder.Failure.invalidNotebook {}
		precondition(first.loadWorkspace() == nil)
		let workspace = NotebookFolder.Workspace(version: 1, tabs: [
			.init(id: 12, editor: true, preview: false),
			.init(id: 7, editor: false, preview: true),
		], selected: 12)
		try first.saveWorkspace(workspace)
		let workspaceReopened = try NotebookFolder.open(first.directory)
		precondition(workspaceReopened.loadWorkspace() == workspace)
		precondition(second.loadWorkspace() == nil)
		try first.saveWorkspace(.init(version: 1, tabs: [.init(id: 12, editor: false, preview: false)], selected: 12))
		precondition(first.loadWorkspace() == workspace)
		try Data("invalid json".utf8).write(to: second.directory.appendingPathComponent("workspace.json"))
		precondition(second.loadWorkspace() == nil)
		try first.saveWorkspace(.init(version: 1, tabs: [], selected: nil))
		precondition(first.loadWorkspace()?.tabs.isEmpty == true)
		let renamed = root.appendingPathComponent("重命名后的笔记本", isDirectory: true)
		try FileManager.default.moveItem(at: first.directory, to: renamed)
		let moved = try NotebookFolder.open(renamed)
		precondition(moved.id == first.id && moved.name == "重命名后的笔记本")
		print("Notebook checks passed: local origin, creation, directory isolation, reopen, bookmark, rename and overwrite protection.")
	}
}
