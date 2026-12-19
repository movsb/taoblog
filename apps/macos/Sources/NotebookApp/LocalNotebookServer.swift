import Foundation

@MainActor
final class LocalNotebookServer {
	let token = UUID().uuidString + UUID().uuidString
	let notebook: NotebookFolder
	var onUnexpectedExit: (() -> Void)?
	private let process = Process()
	private let input = Pipe()
	private let output = Pipe()
	private var buffer = Data()
	private var starting: ((Result<SiteAddress, Error>) -> Void)?
	private var timeout: DispatchWorkItem?
	private var stopping = false
	private var stopped: [() -> Void] = []
	private var log: FileHandle?

	init(notebook: NotebookFolder) { self.notebook = notebook }

	func start(_ completion: @escaping (Result<SiteAddress, Error>) -> Void) {
		starting = completion
		guard let executable = Bundle.main.url(forAuxiliaryExecutable: "NotebookServer") else {
			finish(.failure(Failure.message("App 缺少内置服务，请重新构建应用。")))
			return
		}
		process.executableURL = executable
		process.currentDirectoryURL = notebook.directory
		process.standardInput = input
		process.standardOutput = output
		let logURL = notebook.directory.appendingPathComponent("server.log")
		if !FileManager.default.fileExists(atPath: logURL.path) { FileManager.default.createFile(atPath: logURL.path, contents: nil, attributes: [.posixPermissions: 0o600]) }
		do {
			log = try FileHandle(forWritingTo: logURL)
			try log?.seekToEnd()
			process.standardError = log
			process.terminationHandler = { [weak self] _ in DispatchQueue.main.async { self?.didExit() } }
			output.fileHandleForReading.readabilityHandler = { [weak self] handle in
				let data = handle.availableData
				if data.isEmpty { handle.readabilityHandler = nil; return }
				DispatchQueue.main.async { self?.receive(data) }
			}
			try process.run()
			let request: [String: String] = ["directory": notebook.directory.path, "token": token]
			var data = try JSONEncoder().encode(request)
			data.append(10)
			try input.fileHandleForWriting.write(contentsOf: data)
			let timeout = DispatchWorkItem { [weak self] in
				self?.finish(.failure(Failure.message("本地服务启动超时。可重新打开笔记本，日志位于笔记本目录的 server.log。")))
				self?.stop()
			}
			self.timeout = timeout
			DispatchQueue.main.asyncAfter(deadline: .now() + 30, execute: timeout)
		} catch {
			finish(.failure(error))
			stop()
		}
	}

	private func receive(_ data: Data) {
		buffer.append(data)
		while let newline = buffer.firstIndex(of: 10) {
			let line = Data(buffer[..<newline])
			buffer.removeSubrange(...newline)
			guard let response = try? JSONDecoder().decode([String: String].self, from: line) else { continue }
			if let message = response["error"] { finish(.failure(Failure.message(message))); stop(); return }
			if let origin = response["origin"] {
				do { finish(.success(try SiteAddress(origin))) }
				catch { finish(.failure(error)); stop() }
			}
		}
	}

	private func finish(_ result: Result<SiteAddress, Error>) {
		timeout?.cancel()
		timeout = nil
		let completion = starting
		starting = nil
		completion?(result)
	}

	func stop(_ completion: @escaping () -> Void = {}) {
		stopping = true
		timeout?.cancel()
		timeout = nil
		guard process.isRunning else { cleanup(); completion(); return }
		stopped.append(completion)
		// 管道 EOF 通知服务正常关闭，等待 SQLite 连接退出后再切换目录。
		try? input.fileHandleForWriting.close()
	}

	private func didExit() {
		let unexpected = !stopping
		finish(.failure(Failure.message("本地服务未能运行，请查看笔记本目录中的 server.log。")))
		cleanup()
		let completions = stopped
		stopped.removeAll()
		completions.forEach { $0() }
		if unexpected { onUnexpectedExit?() }
	}

	private func cleanup() {
		output.fileHandleForReading.readabilityHandler = nil
		try? input.fileHandleForWriting.close()
		try? log?.close()
		log = nil
	}

	enum Failure: LocalizedError {
		case message(String)
		var errorDescription: String? { if case .message(let message) = self { return message }; return nil }
	}
}
