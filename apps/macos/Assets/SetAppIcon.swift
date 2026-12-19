import AppKit

// 本地安装使用 Finder 自定义图标，避免 macOS 为旧格式图标添加兼容底板。
let arguments = CommandLine.arguments
guard arguments.count == 3, let icon = NSImage(contentsOfFile: arguments[1]),
	NSWorkspace.shared.setIcon(icon, forFile: arguments[2], options: []) else {
	fputs("设置 App 图标失败\n", stderr)
	exit(1)
}
