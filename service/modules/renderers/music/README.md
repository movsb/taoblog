# 音乐乐谱

`music` 管理共享的乐谱 HTML、播放时间线、前端播放器、样式、按需加载和钢琴采样。两个后端分别位于：

- [`abc/`](abc/README.md)：abc2svg，处理 Markdown 的 `abc` 代码块。
- [`verovio/`](verovio/README.md)：Verovio WASM 经 wasm2go 转为 Go，处理 `![](score.mxl)` 引用的压缩 MusicXML 附件。

两个后端只生成 SVG 和 `Score` 数据，再交给 `music.WriteScore` 输出统一界面。Verovio 不依赖 abc2svg；共享播放器也不依赖任何记谱格式的解析器。

ABC 适合手写，继续使用代码块；MusicXML 从制谱软件导出为 `.mxl` 后上传，在文章中通过图片语法插入，不需要粘贴 XML 源码。

Verovio 虽支持 ABC 导入，但[官方列出的限制](https://book.verovio.org/toolkit-reference/input-formats.html#abc)包括连音组（tuplets）、用户自定义符号和多声部；6.2.0 实测还会提示速度定义尚未完整支持。因此 ABC 暂时继续交给 abc2svg，保留现有钢琴谱兼容性。

## 前端

统一使用 `.music-score`、`.music-notation`、`.music-hit`、`.music-controls`、`.music-play`，初始化标记为 `data-music-ready`，进度变量为 `--music-progress`。

- 样式通过 `dynamic.WithStyles` 合入页面样式，避免异步加载造成闪烁。全局脚本只包含轻量 `loader.js`，页面出现 `.music-score` 时才加载播放器 `script.js`，动态插入内容同样支持；脚本只加载一次。
- 单击只试听所点音符或 ABC 和弦；等待 250ms 区分双击。双击从所点位置播放。
- 播放按钮优先从选中位置开始；没有选中音符时从暂停位置继续。播放和暂停共用一个按钮，外圈指示进度。
- 不显示时间、底部状态或源码。最高 60vh，内部滚动，播放控件叠放在曲谱区域右下角，键盘在曲谱下面独占一行。
- 连续播放同步高亮；不同乐谱互斥播放；移除乐谱时停止播放。
- 纸张底部显示 A0–C8 的 88 键钢琴键盘，随播放时钟同步亮键，支持和弦、同音重叠和单音试听；暂停或停止时松开。键盘独占一行，不随曲谱滚动，窄屏可横向滚动。
- 按下钢琴白键或黑键即试听对应音高并亮键，通过 `pointerdown` 支持鼠标和触屏，不等松开，也不等待曲谱单击的 250ms；使用相同钢琴采样，试听约半秒，新的按键会中断之前的播放。
- Enter/空格试听，Shift+Enter/空格从该处连续播放。
- 点击触发冒泡的 `music-select` 事件，`detail` 为 `{ start, end }`。ABC 使用源码 UTF-16 偏移；MusicXML 使用内部音符编号。

`Score` 包含 SVG、音符事件、定位时间和单击试听数据。`data-events` 是使用单字母字段的 JSON，再以 Base64 编码。它是内部传输格式，不用于加密。

## 钢琴采样

使用 Alexander Holm 录制的 Yamaha C5（Salamander Grand Piano），来自 Tone.js 的网页 MP3 分发版，固定提交 `869b6f8d9cddb47d966238c012041480b1ce517a`。

30 个立体声采样覆盖 A0–C8，每三个半音一个采样，合计 2,012,677 字节（约 1.92 MiB）。播放时才加载当前曲段需要的采样，最多四个并发请求；解码后跨乐谱缓存复用，失败可重试，加载过程中可停止。

这是单力度层的网页采样，不包含原始音库的 16 力度层。不模拟其他乐器、力度或踏板控制器。录音自然衰减，不使用短循环；播放器应用增益和释放包络。

生成时校验固定提交的 Git blob 哈希与大小，下载后将 SHA-256 写入 `piano/piano.json`。样本地址包含固定提交前缀，由本站托管。许可为 CC BY 3.0，见 [`PIANO-LICENSE.md`](PIANO-LICENSE.md)，上游说明保存在生成的 `piano/README`。

## 生成与验证

```sh
go generate ./service/modules/renderers/music/...
go test ./service/modules/renderers/music/...
node --test service/modules/renderers/music/script.test.mjs
```

父目录的 `generate.go`（`//go:build ignore`）由 `go run generate.go` 执行，生成共享音源；随后 Sass 从 `style.scss` 生成压缩的 `style.css`。两个子目录各自维护后端资源的生成过程。生成文件被 Git 忽略；本地编写的 `loader.js`、`script.js` 直接维护。

字体分别由 `/v3/dynamic/music/abc/fonts/` 和 `/v3/dynamic/music/verovio/fonts/` 的模块处理器提供。它们使用带哈希的地址和独立字体名，避免在 SVG 中重复嵌入 Base64。

设置 `MUSIC_BROWSER_FIXTURE=/tmp/music.html` 运行 `TestSharedMusicUI` 可生成 ABC 与 MusicXML 同页的交互检查页面，并导出所需的本站资源。
