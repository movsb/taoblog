import AppKit
import WebKit
import QuartzCore

@MainActor
private final class NotebookWebView: WKWebView {
	override func willOpenMenu(_ menu: NSMenu, with event: NSEvent) {
		super.willOpenMenu(menu, with: event)
		for item in menu.items where item.identifier?.rawValue == "WKMenuItemIdentifierOpenFrameInNewWindow" {
			menu.removeItem(item)
		}
	}
}

@MainActor
final class NotebookController: NSWindowController, NSWindowDelegate, NSMenuItemValidation, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler, WKDownloadDelegate {
	private let webView: WKWebView
	private var site: SiteAddress?
	private(set) var notebook: NotebookFolder?
	private var localServer: LocalNotebookServer?
	private var opening = false
	var onCreateNotebook: (() -> Void)?
	var onOpenNotebook: (() -> Void)?
	var onClose: ((NotebookController) -> Void)?
	private var dragRegions: [NSRect] = []
	private var dragExclusions: [NSRect] = []
	private var mouseMonitor: Any?
	private var titleObservation: NSKeyValueObservation?
	private var saving = false
	private var messageView: NSView?
	private var messageDismissal: DispatchWorkItem?
	private var downloads: [WKDownload] = []
	private var downloadPaths: [ObjectIdentifier: (temporary: URL, destination: URL)] = [:]

	init() {
		let configuration = WKWebViewConfiguration()
		configuration.websiteDataStore = .nonPersistent()
		configuration.applicationNameForUserAgent = "TaoBlogNotebook/1.0"
		webView = NotebookWebView(frame: .zero, configuration: configuration)
		let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1180, height: 780), styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView], backing: .buffered, defer: false)
		super.init(window: window)
		window.title = "笔记本"
		window.titleVisibility = .hidden
		window.titlebarAppearsTransparent = true
		window.titlebarSeparatorStyle = .none
		window.isReleasedWhenClosed = false
		window.minSize = NSSize(width: 480, height: 360)
		window.collectionBehavior.insert(.fullScreenPrimary)
		window.backgroundColor = .windowBackgroundColor
		window.delegate = self
		if !window.setFrameUsingName("NotebookWindow") { window.center() }
		window.setFrameAutosaveName("NotebookWindow")
		let host = NSView()
		window.contentView = host
		webView.translatesAutoresizingMaskIntoConstraints = false
		host.addSubview(webView)
		NSLayoutConstraint.activate([
			webView.leadingAnchor.constraint(equalTo: host.leadingAnchor),
			webView.trailingAnchor.constraint(equalTo: host.trailingAnchor),
			webView.topAnchor.constraint(equalTo: host.topAnchor),
			webView.bottomAnchor.constraint(equalTo: host.bottomAnchor),
		])
		webView.navigationDelegate = self
		webView.uiDelegate = self
		if #available(macOS 13.3, *) {
			webView.isInspectable = true
		}
		webView.allowsBackForwardNavigationGestures = false
		webView.configuration.userContentController.add(self, name: "notebook")
		if let resource = Bundle.main.url(forResource: "Bridge", withExtension: "js") ?? Bundle.module.url(forResource: "Bridge", withExtension: "js"), let source = try? String(contentsOf: resource, encoding: .utf8) {
			webView.configuration.userContentController.addUserScript(WKUserScript(source: source, injectionTime: .atDocumentStart, forMainFrameOnly: true))
		}
		titleObservation = webView.observe(\.title, options: [.new]) { [weak self, weak window] webView, _ in
			let title = webView.title
			DispatchQueue.main.async {
				guard let self else { return }
				let article = (title ?? "").replacingOccurrences(of: " · 笔记本", with: "")
				window?.title = self.notebook.map { article.isEmpty || article == "笔记本" ? $0.name : "\(article) · \($0.name)" } ?? "笔记本"
			}
		}
		mouseMonitor = NSEvent.addLocalMonitorForEvents(matching: .leftMouseDown) { [weak self] event in
			guard let self, event.window === self.window else { return event }
			let point = self.webView.convert(event.locationInWindow, from: nil)
			let location = NSPoint(x: point.x, y: self.webView.isFlipped ? point.y : self.webView.bounds.height - point.y)
			// 系统窗口按钮始终交给 AppKit。
			if location.x < 82 && location.y < 37 { return event }
			guard self.dragRegions.contains(where: { $0.contains(location) }), !self.dragExclusions.contains(where: { $0.contains(location) }) else { return event }
			// 拖动区域会消费 mouseDown，先完成 AppKit 原本负责的窗口激活。
			if !NSApp.isActive { NSApp.activate(ignoringOtherApps: true) }
			if self.window?.isKeyWindow == false { self.window?.makeKeyAndOrderFront(nil) }
			if event.clickCount == 2 { self.window?.performZoom(nil) }
			else { self.window?.performDrag(with: event) }
			return nil
		}
	}

	required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

	func showWelcome(detail: String = "每个笔记本都是一个本地目录。\n新建一个笔记本，或打开已有目录。") {
		showMessage("笔记本", detail: detail)
	}

	func openNotebook(_ notebook: NotebookFolder) {
		guard !opening else { return }
		opening = true
		saveBeforeLeaving { [weak self] allowed in
			guard let self else { return }
			guard allowed else { self.opening = false; return }
			self.cancelMessageDismissal()
			self.webView.isHidden = true
			self.stopLocalServer { [self] in
				self.site = nil
				self.notebook = notebook
				self.window?.title = notebook.name
				self.window?.setFrameAutosaveName("NotebookWindow-" + notebook.id.uuidString)
				self.showMessage("正在打开笔记本…", detail: "", busy: true)
				let server = LocalNotebookServer(notebook: notebook)
				self.localServer = server
				server.onUnexpectedExit = { [weak self] in
					self?.showMessage("本地服务已停止", detail: "已保存的数据保留在笔记本目录中，可以重新打开目录继续使用。")
				}
				server.start { [weak self, weak server] result in
					guard let self, let server, self.localServer === server else { return }
					self.opening = false
					switch result {
						case .failure(let error): self.showMessage("无法打开笔记本", detail: error.localizedDescription)
						case .success(let address):
							self.site = address
							self.installBridge(for: notebook)
							let cookie = HTTPCookie(properties: [
								.name: "notebook-session", .value: server.token, .domain: "localhost", .path: "/",
								HTTPCookiePropertyKey("HttpOnly"): "TRUE", HTTPCookiePropertyKey("SameSite"): "Strict",
							])!
							self.webView.configuration.websiteDataStore.httpCookieStore.setCookie(cookie) { [weak self, weak server] in
								guard let self, let server, self.localServer === server else { return }
								self.webView.isHidden = false
								self.dragRegions = []
								self.dragExclusions = []
								self.webView.load(URLRequest(url: address.notebook))
								if let bookmark = try? notebook.bookmark() { UserDefaults.standard.set(bookmark, forKey: "lastNotebook") }
							}
					}
				}
			}
		}
	}

	private func installBridge(for notebook: NotebookFolder) {
		guard let resource = Bundle.main.url(forResource: "Bridge", withExtension: "js") ?? Bundle.module.url(forResource: "Bridge", withExtension: "js"),
			let source = try? String(contentsOf: resource, encoding: .utf8), let nameData = try? JSONEncoder().encode(notebook.name),
			let name = String(data: nameData, encoding: .utf8) else { return }
		let controller = webView.configuration.userContentController
		controller.removeAllUserScripts()
		let workspace = notebook.loadWorkspace().flatMap { try? JSONEncoder().encode($0) }.flatMap { String(data: $0, encoding: .utf8) } ?? "null"
		controller.addUserScript(WKUserScript(source: "window.TaoBlogNativeWorkspace = " + workspace + ";\nwindow.TaoBlogNativeNotebookName = " + name + ";\n" + source, injectionTime: .atDocumentStart, forMainFrameOnly: true))
	}

	func stopLocalServer(_ completion: @escaping () -> Void) {
		guard let server = localServer else { completion(); return }
		server.stop { [weak self] in
			if self?.localServer === server { self?.localServer = nil }
			completion()
		}
	}

	@objc func createNotebook(_ sender: Any?) { onCreateNotebook?() }
	@objc func chooseNotebook(_ sender: Any?) { onOpenNotebook?() }
	@objc func closeNotebook(_ sender: Any?) {
		guard let notebook, !opening else { return }
		opening = true
		saveBeforeLeaving { [weak self] allowed in
			guard let self else { return }
			guard allowed else { self.opening = false; return }
			self.stopLocalServer { [self] in
				self.site = nil
				self.notebook = nil
				self.opening = false
				self.dragRegions = []
				self.dragExclusions = []
				self.webView.isHidden = true
				self.webView.stopLoading()
				self.webView.configuration.userContentController.removeAllUserScripts()
				self.webView.loadHTMLString("", baseURL: nil)
				self.window?.title = "笔记本"
				let defaults = UserDefaults.standard
				if let bookmark = defaults.data(forKey: "lastNotebook"),
					(try? NotebookFolder.restore(bookmark))?.directory == notebook.directory {
					defaults.removeObject(forKey: "lastNotebook")
				}
				self.showWelcome()
			}
		}
	}

	func validateMenuItem(_ menuItem: NSMenuItem) -> Bool {
		if menuItem.action == #selector(closeNotebook(_:)) { return notebook != nil && !opening && !saving }
		return true
	}

	func saveBeforeLeaving(allowDiscard: Bool = true, _ completion: @escaping (Bool) -> Void) {
		guard !saving else { completion(false); return }
		guard site != nil, webView.url.map({ site!.contains($0) }) == true else { completion(true); return }
		saving = true
		// 加上超时，断网或 iframe 未加载完时仍可以取消关闭并继续编辑。
		webView.callAsyncJavaScript("""
			return await Promise.race([
				window.TaoBlogNativeFlush ? window.TaoBlogNativeFlush() : Promise.resolve(!document.querySelector('body.notebook')),
				new Promise(resolve => setTimeout(() => resolve(false), 10000))
			]);
			""", arguments: [:], in: nil, in: .page) { [weak self] result in
			guard let self else { completion(false); return }
			self.saving = false
			if case .success(let value) = result, value as? Bool == true { completion(true) }
			else {
				guard allowDiscard, let window = self.window else {
					self.showError("笔记保存失败，请重试。")
					completion(false)
					return
				}
				let alert = NSAlert()
				alert.alertStyle = .warning
				alert.messageText = "笔记保存失败，是否不保存并继续？"
				alert.informativeText = "未保存的修改将丢失。"
				alert.addButton(withTitle: "取消")
				alert.addButton(withTitle: "不保存并继续")
				alert.beginSheetModal(for: window) { completion($0 == .alertSecondButtonReturn) }
			}
		}
	}

	func windowShouldClose(_ sender: NSWindow) -> Bool {
		saveBeforeLeaving { allowed in if allowed { self.stopLocalServer { sender.close() } } }
		return false
	}

	@objc func save(_ sender: Any?) { saveBeforeLeaving(allowDiscard: false) { _ in } }
	@objc func newNote(_ sender: Any?) { if notebook == nil { onCreateNotebook?() } else { command("new") } }
	@objc func closeTab(_ sender: Any?) {
		if webView.url?.path == "/admin/notes" { command("close") }
		else { window?.performClose(nil) }
	}
	@objc func search(_ sender: Any?) { command("search") }
	@objc func toggleSidebar(_ sender: Any?) { command("sidebar") }
	@objc func reload(_ sender: Any?) {
		saveBeforeLeaving { [weak self] allowed in
			guard let self, allowed else { return }
			if self.webView.url != nil {
				self.messageView?.removeFromSuperview()
				self.messageView = nil
				self.webView.reload()
			} else if let notebook = self.notebook { self.openNotebook(notebook) }
		}
	}
	@objc func revealNotebook(_ sender: Any?) {
		if let directory = notebook?.directory { NSWorkspace.shared.activateFileViewerSelecting([directory]) }
	}

	func windowDidBecomeMain(_ notification: Notification) {
		if localServer != nil, site != nil, let bookmark = try? notebook?.bookmark() {
			UserDefaults.standard.set(bookmark, forKey: "lastNotebook")
		}
	}

	func windowWillClose(_ notification: Notification) {
		cancelMessageDismissal()
		if let monitor = mouseMonitor { NSEvent.removeMonitor(monitor); mouseMonitor = nil }
		titleObservation?.invalidate()
		webView.configuration.userContentController.removeScriptMessageHandler(forName: "notebook")
		onClose?(self)
	}

	private func command(_ name: String) {
		showWindow(nil)
		webView.callAsyncJavaScript("""
			if (!window.TaoBlogNotebook) { return false; }
			return await window.TaoBlogNotebook.command(command);
			""", arguments: ["command": name], in: nil, in: .page) { [weak self] result in
			if case .success(let value) = result, value as? Bool == true { return }
			if case .success(let value) = result, value as? Bool == false, name == "close" {
				self?.window?.performClose(nil)
				return
			}
			self?.showError("请先打开一个笔记本。")
		}
	}

	func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
		guard message.frameInfo.isMainFrame, let url = message.frameInfo.request.url, site?.contains(url) == true,
			let body = message.body as? [String: Any] else { return }
		if body["type"] as? String == "workspace" {
			guard let value = body["workspace"], let data = try? JSONSerialization.data(withJSONObject: value),
				let workspace = try? JSONDecoder().decode(NotebookFolder.Workspace.self, from: data) else { return }
			do {
				if let notebook {
					try notebook.saveWorkspace(workspace)
					// 刷新页面时也注入最新状态，而非首次打开时的快照。
					installBridge(for: notebook)
				}
			}
			catch { showError("无法保存标签页状态：\(error.localizedDescription)") }
			return
		}
		func rects(_ key: String) -> [NSRect] {
			(body[key] as? [[String: Double]] ?? []).compactMap { value in
				guard let x = value["x"], let y = value["y"], let width = value["width"], let height = value["height"],
					[x, y, width, height].allSatisfy({ $0.isFinite }), width >= 0, height >= 0 else { return nil }
				return NSRect(x: x, y: y, width: width, height: height)
			}
		}
		dragRegions = rects("regions")
		dragExclusions = rects("exclusions")
	}

	func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
		guard let url = action.request.url else { decisionHandler(.cancel); return }
		if url.fragment != nil, let source = action.sourceFrame.request.url,
			var destination = URLComponents(url: url, resolvingAgainstBaseURL: false),
			var original = URLComponents(url: source, resolvingAgainstBaseURL: false) {
			destination.fragment = nil
			original.fragment = nil
			if destination == original { decisionHandler(.allow); return }
		}
		if notebook == nil && url.absoluteString == "about:blank" { decisionHandler(.allow); return }
		if action.targetFrame == nil {
			if action.navigationType == .linkActivated { openExternal(url) }
			decisionHandler(.cancel)
			return
		}
		// 文章编辑器也在 iframe 中，外链点击必须先于子框架放行规则处理。
		if action.navigationType == .linkActivated, site?.contains(url) != true {
			openExternal(url)
			decisionHandler(.cancel)
			return
		}
		if action.targetFrame?.isMainFrame != true {
			if action.navigationType == .linkActivated, site?.contains(url) == true {
				webView.callAsyncJavaScript("return await window.TaoBlogNotebook?.openArticle(href) ?? false;", arguments: ["href": url.absoluteString], in: nil, in: .page) { result in
					if case .success(let value) = result, value as? Bool == true { decisionHandler(.cancel) }
					else { decisionHandler(.allow) }
				}
			} else { decisionHandler(.allow) }
			return
		}
		guard site?.contains(url) == true else {
			if action.navigationType == .linkActivated { openExternal(url) }
			decisionHandler(.cancel)
			return
		}
		if action.shouldPerformDownload { decisionHandler(.download); return }
		if action.navigationType == .linkActivated {
			saveBeforeLeaving { allowed in decisionHandler(allowed ? .allow : .cancel) }
		} else { decisionHandler(.allow) }
	}

	private func openExternal(_ url: URL) {
		if ["https", "http", "mailto", "tel"].contains(url.scheme?.lowercased() ?? "") { NSWorkspace.shared.open(url) }
	}

	func webView(_ webView: WKWebView, didStartProvisionalNavigation navigation: WKNavigation!) {
		cancelMessageDismissal()
		dragRegions = []
		dragExclusions = []
	}
	func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
		// didFinish 后保留加载图标 0.5 秒，为页面显示留出缓冲，避免切换时闪白。
		// 新导航、新提示或窗口关闭时取消旧任务，避免误隐藏后续提示。
		guard notebook != nil, let message = messageView else { return }
		cancelMessageDismissal()
		let dismissal = DispatchWorkItem { [weak self, weak message] in
			guard let self, let message, self.messageView === message else { return }
			message.removeFromSuperview()
			self.messageView = nil
			self.messageDismissal = nil
		}
		messageDismissal = dismissal
		DispatchQueue.main.asyncAfter(deadline: .now() + .milliseconds(500), execute: dismissal)
	}
	func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) { navigationFailed(error) }
	func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) { navigationFailed(error) }
	private func navigationFailed(_ error: Error) {
		if (error as NSError).code == NSURLErrorCancelled { return }
		showMessage("无法打开本地笔记本", detail: error.localizedDescription)
	}
	func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
		showMessage("网页进程已停止", detail: "重新加载可恢复已保存的笔记。尚未保存的内容可能无法恢复。")
	}

	// 分类重命名、新建分类等继续使用网页现有的原生 JavaScript 对话框。
	func webView(_ webView: WKWebView, runJavaScriptAlertPanelWithMessage message: String, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping () -> Void) {
		let alert = NSAlert()
		alert.messageText = message
		alert.addButton(withTitle: "好")
		guard let window else { completionHandler(); return }
		alert.beginSheetModal(for: window) { _ in completionHandler() }
	}
	func webView(_ webView: WKWebView, runJavaScriptConfirmPanelWithMessage message: String, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (Bool) -> Void) {
		let alert = NSAlert()
		alert.messageText = message
		alert.addButton(withTitle: "确定")
		alert.addButton(withTitle: "取消")
		guard let window else { completionHandler(false); return }
		alert.beginSheetModal(for: window) { completionHandler($0 == .alertFirstButtonReturn) }
	}
	func webView(_ webView: WKWebView, runJavaScriptTextInputPanelWithPrompt prompt: String, defaultText: String?, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (String?) -> Void) {
		let alert = NSAlert()
		alert.messageText = prompt
		alert.addButton(withTitle: "确定")
		alert.addButton(withTitle: "取消")
		let field = NSTextField(string: defaultText ?? "")
		field.frame = NSRect(x: 0, y: 0, width: 300, height: 26)
		alert.accessoryView = field
		alert.window.initialFirstResponder = field
		guard let window else { completionHandler(nil); return }
		alert.beginSheetModal(for: window) { completionHandler($0 == .alertFirstButtonReturn ? field.stringValue : nil) }
	}
	func webView(_ webView: WKWebView, runOpenPanelWith parameters: WKOpenPanelParameters, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void) {
		let panel = NSOpenPanel()
		panel.allowsMultipleSelection = parameters.allowsMultipleSelection
		panel.canChooseDirectories = parameters.allowsDirectories
		guard let window else { completionHandler(nil); return }
		panel.beginSheetModal(for: window) { completionHandler($0 == .OK ? panel.urls : nil) }
	}

	func webView(_ webView: WKWebView, decidePolicyFor response: WKNavigationResponse, decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void) {
		decisionHandler(response.canShowMIMEType ? .allow : .download)
	}
	func webView(_ webView: WKWebView, navigationAction: WKNavigationAction, didBecome download: WKDownload) { retainDownload(download) }
	func webView(_ webView: WKWebView, navigationResponse: WKNavigationResponse, didBecome download: WKDownload) { retainDownload(download) }
	private func retainDownload(_ download: WKDownload) { downloads.append(download); download.delegate = self }
	func download(_ download: WKDownload, decideDestinationUsing response: URLResponse, suggestedFilename: String, completionHandler: @escaping (URL?) -> Void) {
		let panel = NSSavePanel()
		panel.nameFieldStringValue = suggestedFilename
		guard let window else { completionHandler(nil); return }
		panel.beginSheetModal(for: window) { result in
			guard result == .OK, let url = panel.url else { completionHandler(nil); return }
			// 先下载到临时文件，下载完成前保留用户已有文件。
			let temporary = url.deletingLastPathComponent().appendingPathComponent(".\(UUID().uuidString).download")
			self.downloadPaths[ObjectIdentifier(download)] = (temporary, url)
			completionHandler(temporary)
		}
	}
	func downloadDidFinish(_ download: WKDownload) {
		downloads.removeAll { $0 === download }
		guard let paths = downloadPaths.removeValue(forKey: ObjectIdentifier(download)) else { return }
		do {
			if FileManager.default.fileExists(atPath: paths.destination.path) {
				_ = try FileManager.default.replaceItemAt(paths.destination, withItemAt: paths.temporary)
			} else { try FileManager.default.moveItem(at: paths.temporary, to: paths.destination) }
		} catch { showError("下载已完成，移动文件失败：\(error.localizedDescription)\n文件保留在 \(paths.temporary.path)") }
	}
	func download(_ download: WKDownload, didFailWithError error: Error, resumeData: Data?) {
		downloads.removeAll { $0 === download }
		if let paths = downloadPaths.removeValue(forKey: ObjectIdentifier(download)) { try? FileManager.default.removeItem(at: paths.temporary) }
		showError(error.localizedDescription)
	}

	private func showError(_ message: String) {
		guard let window, window.attachedSheet == nil else { return }
		let alert = NSAlert()
		alert.alertStyle = .warning
		alert.messageText = "笔记本"
		alert.informativeText = message
		alert.addButton(withTitle: "好")
		alert.beginSheetModal(for: window)
	}

	private func cancelMessageDismissal() {
		messageDismissal?.cancel()
		messageDismissal = nil
	}

	private func showMessage(_ title: String, detail: String, busy: Bool = false) {
		cancelMessageDismissal()
		guard let host = window?.contentView else { return }
		messageView?.removeFromSuperview()
		let backdrop = NSVisualEffectView()
		backdrop.material = .windowBackground
		backdrop.blendingMode = .withinWindow
		backdrop.translatesAutoresizingMaskIntoConstraints = false
		host.addSubview(backdrop)
		let heading = NSTextField(labelWithString: title)
		heading.font = .systemFont(ofSize: 20, weight: .semibold)
		let description = NSTextField(wrappingLabelWithString: detail)
		description.isHidden = detail.isEmpty
		description.textColor = .secondaryLabelColor
		description.alignment = .center
		let buttons = NSStackView(views: [
			NSButton(title: "新建笔记本…", target: self, action: #selector(createNotebook(_:))),
			NSButton(title: "打开笔记本…", target: self, action: #selector(chooseNotebook(_:))),
		])
		buttons.spacing = 8
		buttons.isHidden = busy
		let stack = NSStackView(views: [heading, description, buttons])
		if busy {
			for view in stack.arrangedSubviews { stack.removeArrangedSubview(view); view.removeFromSuperview() }
			let logo = NSImageView()
			logo.image = Bundle.main.url(forResource: "AppIcon", withExtension: "icns").flatMap { NSImage(contentsOf: $0) }
				?? NSImage(systemSymbolName: "book.closed", accessibilityDescription: nil)
			logo.imageScaling = .scaleProportionallyUpOrDown
			logo.setAccessibilityLabel("正在打开笔记本")
			logo.translatesAutoresizingMaskIntoConstraints = false
			logo.wantsLayer = true
			logo.layer?.opacity = 0.3
			NSLayoutConstraint.activate([logo.widthAnchor.constraint(equalToConstant: 112), logo.heightAnchor.constraint(equalToConstant: 112)])
			stack.addArrangedSubview(logo)
			if !NSWorkspace.shared.accessibilityDisplayShouldReduceMotion {
				let breathing = CABasicAnimation(keyPath: "opacity")
				breathing.fromValue = 0.15
				breathing.toValue = 0.4
				breathing.duration = 1.4
				breathing.autoreverses = true
				breathing.repeatCount = .infinity
				breathing.timingFunction = CAMediaTimingFunction(name: .easeInEaseOut)
				logo.layer?.add(breathing, forKey: "notebook-opening")
			}
		}
		stack.orientation = .vertical
		stack.spacing = 16
		stack.translatesAutoresizingMaskIntoConstraints = false
		backdrop.addSubview(stack)
		NSLayoutConstraint.activate([
			backdrop.leadingAnchor.constraint(equalTo: host.leadingAnchor), backdrop.trailingAnchor.constraint(equalTo: host.trailingAnchor),
			backdrop.topAnchor.constraint(equalTo: host.topAnchor), backdrop.bottomAnchor.constraint(equalTo: host.bottomAnchor),
			stack.centerXAnchor.constraint(equalTo: backdrop.centerXAnchor), stack.centerYAnchor.constraint(equalTo: backdrop.centerYAnchor),
			stack.widthAnchor.constraint(lessThanOrEqualToConstant: 380),
			stack.leadingAnchor.constraint(greaterThanOrEqualTo: backdrop.leadingAnchor, constant: 24),
			stack.trailingAnchor.constraint(lessThanOrEqualTo: backdrop.trailingAnchor, constant: -24),
		])
		messageView = backdrop
	}
}
