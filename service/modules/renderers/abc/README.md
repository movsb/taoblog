# ABC 乐谱

在 Markdown 中使用 `abc` 围栏代码块：

````markdown
```abc
X:1
T:示例
M:4/4
L:1/4
Q:1/4=120
K:C
CDEF|GABc|
```
````

后端在项目已有的 Go JavaScript 运行时中执行 abc2svg，生成 SVG、音符与源码的映射及播放时间线，不需要 Node.js、jsdom 或浏览器。
前端只加载交互脚本，使用 Web Audio 播放本地托管的 Tone.js Salamander MP3 钢琴采样，不加载 ABC 解析或排版引擎。首次播放只加载所需音区，采样解码后缓存复用，加载失败可重试，加载过程中也可停止。

- 纸张内部右下角依次显示“当前时间 / 总时长”和播放/暂停图标按钮，按钮外圈指示播放进度，不显示底部状态文字。
- 单击音符只试听该音符，双击从该处继续播放，并同步高亮。单击等待 250ms 以区分双击；和弦试听只包含所选符号的音，不混入其他声部。
- 键盘 Enter/空格试听所选音符，Shift+Enter/空格从该处继续播放。
- 和弦同时播放；反复、变速、延音由官方播放序列器处理。
- 双击反复段落时从该音符第一次出现的位置开始；双击延音线后续音符时从延音中的对应时刻开始。
- 不同乐谱互斥播放；动态插入的文章或预览也会初始化，移除乐谱时停止播放。
- 不向前端输出 ABC 源码或源码元素，仅保留音符位置映射；点击音符后触发冒泡的 `abc-select` 事件，`detail` 包含 `start` 和 `end`，偏移为 JavaScript UTF-16 索引。
- 禁用 JavaScript 时仍可直接查看后端生成的乐谱。

当前统一使用钢琴音色，不模拟其他 MIDI 乐器和控制器。不支持拖动编辑。
乐谱限制为 64 KiB、20,000 个播放事件和 30 分钟；后端执行超时为 3 秒。
输入中的 `%%`、`I:` 和 `[I:…]` 指令暂不开放，避免执行脚本、嵌入原始标记或读取外部文件；普通 ABC 字段及音符语法可用。

## 上游源码与许可证

固定版本为官方 v1.23.7（2026-11-08），不是 GitHub 镜像或旧 npm 包。

- 源码：https://chiselapp.com/user/moinejf/repository/abc2svg/tarball/abc2svg.tar.gz?uuid=v1.23.7
- `abc2svg-1.js` 是以下上游文件按顺序连接，未压缩或修改：
  `core/license core/abc2svg.js core/deco.js core/draw.js font.js core/format.js core/front.js core/music.js core/parse.js core/subs.js core/svg.js core/tune.js core/lyrics.js core/gchord.js core/tail.js core/modules.js version.txt`。
- `sndgen.js` 原样来自上游 `util/sndgen.js`，提供 `ToAudio` 和 `abc2svg.play_next`。
- 上游核心和 `sndgen.js` 使用 LGPL-3.0-or-later，许可文本保留于 `COPYING` 和 `COPYING.LESSER`。其余接入代码遵循项目许可证。

## 验证

`go test ./service/modules/renderers/abc`

设置 `ABC_BROWSER_FIXTURE=/tmp/abc-preview.html` 运行测试可生成独立页面，用浏览器检查点击与音频交互。

## 钢琴采样

使用 Alexander Holm 录制的 Yamaha C5（Salamander Grand Piano），来自 Tone.js 的网页 MP3 分发版。
30 个立体声采样覆盖 A0–C8，每三个半音一个采样，合计 2,012,677 字节（约 1.92 MiB）。
播放单个音符只加载一个 MP3；连续播放只加载当前曲段用到的采样，最多四个并发请求。
录音自然衰减，不使用原先的短循环；播放器保留暂停、选中处续播和进度环。
这是单力度层的网页采样，不是原始 16 力度层完整音库。

固定来源提交：`869b6f8d9cddb47d966238c012041480b1ce517a`。
生成时校验 Git blob 哈希和大小，下载后将 SHA-256 写入 `piano/piano.json`。
样本地址包含固定提交前缀，运行时完全由本站提供。
许可为 CC BY 3.0，作者、来源与修改说明见 `PIANO-LICENSE.md`，上游 README 保存在 `piano/README`。

样式在 `style.scss` 中维护，由 Sass 生成被 Git 忽略的 `style.css`。

## 生成上游资源

运行 `go generate ./service/modules/renderers/abc`，需要 Go 和 Sass。
`generate.go`（带 `//go:build ignore`，由 `go run generate.go` 执行） 下载固定的官方 v1.23.7 源码包，校验核心、播放模块的 SHA-256，并校验固定提交的 Tone.js 采样哈希，再生成：

- `abc2svg-1.js`：拼接上游核心源码。
- `sndgen.js`：复制上游播放序列器。
- `piano/salamander-<commit>/*.mp3`、`piano/piano.json`、`piano/README`：下载和索引网页钢琴采样。
- `COPYING`、`COPYING.LESSER`：保留上游许可证。

随后 Sass 从 `style.scss` 生成 `style.css`。
`render.js`、`script.js` 是本地编写的接入代码，直接维护，不从上游生成。

`data-events` 使用单字母字段名的 JSON，再以 Base64 编码；前端解码后恢复可读字段名。它是内部传输格式，不用于加密。

音乐字体从固定版本核心中解码一次，经 `WithHandler` 提供带 SHA-256 的 `/abc/fonts/music-<hash>.ttf` 动态资源。SVG 使用短 URL 和独立字体名，浏览器长期缓存，不再在每段 SVG 中重复内嵌 Base64 字体。

播放按钮在有选中音符时从选中处开始；没有选择时从暂停位置续播。试听或等待单击判定期间点击播放按钮，也会直接从选中处连续播放。

全局仅包含轻量 `loader.js` 检测入口；页面首次出现 `.abc-score` 时才请求独立的样式和播放器脚本。动态插入的评论/预览同样支持，音源仍在播放时按需加载。
