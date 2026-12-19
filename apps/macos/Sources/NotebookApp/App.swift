import AppKit

@main
struct NotebookApp {
	@MainActor
	static func main() {
		let application = NSApplication.shared
		let delegate = AppDelegate()
		application.setActivationPolicy(.regular)
		application.delegate = delegate
		withExtendedLifetime(delegate) { application.run() }
	}
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
	private var notebooks: [NotebookController] = []
	private var active: NotebookController? {
		(NSApp.keyWindow?.windowController as? NotebookController) ?? (NSApp.mainWindow?.windowController as? NotebookController) ?? notebooks.last
	}

	func applicationDidFinishLaunching(_ notification: Notification) {
		buildMenu()
		let controller = makeWindow()
		NSApp.activate(ignoringOtherApps: true)
		let arguments = ProcessInfo.processInfo.arguments
		if let index = arguments.firstIndex(of: "--notebook"), arguments.indices.contains(index + 1) {
			do { controller.openNotebook(try NotebookFolder.open(URL(fileURLWithPath: arguments[index + 1]))) }
			catch { controller.showWelcome(detail: error.localizedDescription) }
		} else if let bookmark = UserDefaults.standard.data(forKey: "lastNotebook") {
			do { controller.openNotebook(try NotebookFolder.restore(bookmark)) }
			catch { controller.showWelcome(detail: "找不到上次使用的笔记本。可以打开其他目录，或新建一个笔记本。") }
		}
	}

	@discardableResult
	private func makeWindow() -> NotebookController {
		let controller = NotebookController()
		controller.onCreateNotebook = { [weak self] in self?.createNotebook(nil) }
		controller.onOpenNotebook = { [weak self] in self?.openNotebook(nil) }
		controller.onClose = { [weak self] closed in self?.notebooks.removeAll { $0 === closed } }
		notebooks.append(controller)
		controller.showWindow(nil)
		controller.showWelcome()
		return controller
	}

	func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
		if let active { active.showWindow(nil) }
		else {
			let controller = makeWindow()
			if let bookmark = UserDefaults.standard.data(forKey: "lastNotebook"), let notebook = try? NotebookFolder.restore(bookmark) { controller.openNotebook(notebook) }
		}
		return true
	}

	func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
		let windows = notebooks
		func save(_ index: Int) {
			guard index < windows.count else {
				let group = DispatchGroup()
				for controller in windows {
					group.enter()
					controller.stopLocalServer { group.leave() }
				}
				group.notify(queue: .main) { sender.reply(toApplicationShouldTerminate: true) }
				return
			}
			windows[index].saveBeforeLeaving { allowed in
				if allowed { save(index + 1) }
				else { sender.reply(toApplicationShouldTerminate: false) }
			}
		}
		save(0)
		return .terminateLater
	}

	func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
		return true
	}

	@objc func createNotebook(_ sender: Any?) {
		let controller = active ?? makeWindow()
		guard let window = controller.window, window.attachedSheet == nil else { return }
		let panel = NSSavePanel()
		panel.title = "新建笔记本"
		panel.prompt = "创建"
		panel.nameFieldLabel = "笔记本名称："
		panel.nameFieldStringValue = "未命名笔记本"
		panel.canCreateDirectories = true
		let root = FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent("笔记本", isDirectory: true)
		do { try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700]) }
		catch { showError(error, on: controller); return }
		panel.directoryURL = root
		panel.beginSheetModal(for: window) { [weak self] response in
			guard let self, response == .OK, let url = panel.url else { return }
			do { self.open(try NotebookFolder.create(at: url), in: controller, newWindow: false) }
			catch { self.showError(error, on: controller) }
		}
	}

	@objc func openNotebook(_ sender: Any?) { chooseNotebook(newWindow: false) }
	@objc func openNotebookInNewWindow(_ sender: Any?) { chooseNotebook(newWindow: true) }
	private func chooseNotebook(newWindow: Bool) {
		let controller = active ?? makeWindow()
		guard let window = controller.window, window.attachedSheet == nil else { return }
		let panel = NSOpenPanel()
		panel.title = newWindow ? "在新窗口打开笔记本" : "打开／切换笔记本"
		panel.prompt = "打开"
		panel.canChooseDirectories = true
		panel.canChooseFiles = false
		panel.allowsMultipleSelection = false
		panel.directoryURL = controller.notebook?.directory.deletingLastPathComponent() ?? FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent("笔记本", isDirectory: true)
		panel.beginSheetModal(for: window) { [weak self] response in
			guard let self, response == .OK, let url = panel.url else { return }
			do { self.open(try NotebookFolder.open(url), in: controller, newWindow: newWindow) }
			catch { self.showError(error, on: controller) }
		}
	}

	private func open(_ notebook: NotebookFolder, in controller: NotebookController, newWindow: Bool) {
		if let existing = notebooks.first(where: { $0.notebook?.directory == notebook.directory }) {
			existing.showWindow(nil)
			return
		}
		let destination = newWindow && controller.notebook != nil ? makeWindow() : controller
		destination.openNotebook(notebook)
	}

	private func showError(_ error: Error, on controller: NotebookController) {
		guard let window = controller.window else { return }
		let alert = NSAlert()
		alert.messageText = "无法打开笔记本"
		alert.informativeText = error.localizedDescription
		alert.addButton(withTitle: "好")
		alert.beginSheetModal(for: window)
	}

	private func buildMenu() {
		let menu = NSMenu()
		NSApp.mainMenu = menu
		func section(_ name: String) -> NSMenu {
			let item = NSMenuItem()
			let submenu = NSMenu(title: name)
			item.submenu = submenu
			menu.addItem(item)
			return submenu
		}
		func item(_ menu: NSMenu, _ title: String, _ action: Selector, _ key: String = "", target: AnyObject? = nil, modifiers: NSEvent.ModifierFlags = [.command]) {
			let item = NSMenuItem(title: title, action: action, keyEquivalent: key)
			item.target = target
			item.keyEquivalentModifierMask = modifiers
			menu.addItem(item)
		}
		let app = section("笔记本")
		item(app, "关于笔记本", #selector(NSApplication.orderFrontStandardAboutPanel(_:)), target: NSApp)
		app.addItem(.separator())
		let services = NSMenu(title: "服务")
		let servicesItem = NSMenuItem(title: "服务", action: nil, keyEquivalent: "")
		servicesItem.submenu = services
		app.addItem(servicesItem)
		NSApp.servicesMenu = services
		app.addItem(.separator())
		item(app, "隐藏笔记本", #selector(NSApplication.hide(_:)), "h", target: NSApp)
		item(app, "隐藏其他", #selector(NSApplication.hideOtherApplications(_:)), "h", target: NSApp, modifiers: [.command, .option])
		item(app, "显示全部", #selector(NSApplication.unhideAllApplications(_:)), target: NSApp)
		app.addItem(.separator())
		item(app, "退出笔记本", #selector(NSApplication.terminate(_:)), "q", target: NSApp)

		let file = section("文件")
		item(file, "新建笔记本…", #selector(createNotebook(_:)), "n", target: self, modifiers: [.command, .shift])
		item(file, "打开／切换笔记本…", #selector(openNotebook(_:)), "o", target: self)
		item(file, "在新窗口打开笔记本…", #selector(openNotebookInNewWindow(_:)), "o", target: self, modifiers: [.command, .shift])
		item(file, "关闭笔记本", #selector(NotebookController.closeNotebook(_:)))
		file.addItem(.separator())
		item(file, "新建笔记", #selector(NotebookController.newNote(_:)), "n", target: nil)
		item(file, "保存", #selector(NotebookController.save(_:)), "s", target: nil)
		item(file, "关闭标签", #selector(NotebookController.closeTab(_:)), "w", target: nil)
		item(file, "关闭窗口", #selector(NSWindow.performClose(_:)), "w", modifiers: [.command, .shift])

		let edit = section("编辑")
		item(edit, "撤销", Selector(("undo:")), "z")
		item(edit, "重做", Selector(("redo:")), "z", modifiers: [.command, .shift])
		edit.addItem(.separator())
		item(edit, "剪切", #selector(NSText.cut(_:)), "x")
		item(edit, "复制", #selector(NSText.copy(_:)), "c")
		item(edit, "粘贴", #selector(NSText.paste(_:)), "v")
		item(edit, "全选", #selector(NSText.selectAll(_:)), "a")
		edit.addItem(.separator())
		item(edit, "搜索笔记", #selector(NotebookController.search(_:)), "p", target: nil)

		let view = section("显示")
		item(view, "显示／隐藏侧栏", #selector(NotebookController.toggleSidebar(_:)), "b", target: nil)
		item(view, "重新加载", #selector(NotebookController.reload(_:)), "r", target: nil)
		item(view, "在 Finder 中显示笔记本", #selector(NotebookController.revealNotebook(_:)), target: nil)
		view.addItem(.separator())
		item(view, "进入／退出全屏", #selector(NSWindow.toggleFullScreen(_:)), "f", modifiers: [.command, .control])

		let window = section("窗口")
		item(window, "最小化", #selector(NSWindow.performMiniaturize(_:)), "m")
		item(window, "缩放", #selector(NSWindow.performZoom(_:)))
		window.addItem(.separator())
		item(window, "全部置于前面", #selector(NSApplication.arrangeInFront(_:)), target: NSApp)
		NSApp.windowsMenu = window
	}
}
