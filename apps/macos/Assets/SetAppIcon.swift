import AppKit
import Darwin

// 本地安装使用 Finder 自定义图标，避免 macOS 为旧格式图标添加兼容底板。
let arguments = CommandLine.arguments
guard arguments.count == 3, let icon = NSImage(contentsOfFile: arguments[1]) else {
	fputs("无效的 App 图标参数\n", stderr)
	exit(1)
}
// 清掉系统缓存中的旧自定义图标，避免设置同一图片时被当成无须更新。
NSWorkspace.shared.setIcon(nil, forFile: arguments[2], options: [])
guard NSWorkspace.shared.setIcon(icon, forFile: arguments[2], options: []) else {
	fputs("设置 App 图标失败\n", stderr)
	exit(1)
}
var finderInfo = [UInt8](repeating: 0, count: 32)
let length = getxattr(arguments[2], "com.apple.FinderInfo", &finderInfo, finderInfo.count, 0, 0)
guard length == 32, finderInfo[8] & 0x04 != 0 else {
	fputs("App 自定义图标标记未生效\n", stderr)
	exit(1)
}
