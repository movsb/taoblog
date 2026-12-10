# MXL 乐谱附件

从制谱软件导出压缩 MusicXML（`.mxl`），上传到文章附件，在 Markdown 中通过图片语法插入：

```markdown
![夜曲 Op.9 No.2](nocturne.mxl)
```

文件管理器的“插入”操作已经使用这一语法。后端通过文章附件文件系统读取文件，按 `META-INF/container.xml` 指定的主乐谱路径读取 MusicXML（`score-partwise`），不会解压到磁盘。支持相对路径、本站绝对地址和 URL 查询参数。

入口仅注册 `.mxl`，不再注册 `musicxml` 围栏代码块。内部排版测试使用[双谱表钢琴示例](testdata/piano.musicxml)。

后端使用 Verovio 6.4.1 官方 WASM，经 goccy/wasm2go v0.7.0 转换为 Go 后编译进服务。不依赖 Node.js、浏览器、CGO 或运行时 WASM 引擎；部署镜像不用增加软件包。字体是官方 WASM 内嵌资源，仅通过内存中的只读文件系统提供给 Verovio，无法访问宿主文件或网络。

后端输出 SVG、播放事件和音符映射，不输出 MusicXML 源码。排版页宽约 835px，所有页面纵向排列。音符字形使用 SVG 路径，速度标记等文字中的音乐字形使用本站缓存的 WOFF2 字体；无需前端下载 Verovio。

SVG 内嵌的 Base64 字体会被提取，改为带 SHA-256 的 `/music/verovio/fonts/music-<hash>.woff2` 动态资源，由 `WithHandler` 精确匹配路径并提供长期缓存。字体名称独立；文章 HTML 缓存命中后，即使服务刚重启也能从 WASM 内嵌资源恢复字体。

前端使用父目录 `music` 的共享纸张样式、按需加载器、播放器及 Tone.js Salamander 钢琴采样：

- 单击试听所点音符，250ms 区分双击；双击从该处播放。
- 选中音符后点播放按钮，从选中处播放；未选中时从暂停位置继续。
- 按钮切换播放/暂停，外圈表示进度，不显示时间或底部状态。
- 最高 60vh，曲谱内部滚动，按钮固定在纸张右下角。
- 支持播放高亮、不同乐谱互斥播放、动态插入内容。
- 和弦、多声部、变速、反复由 Verovio 时间线提供；延音线由转换后的 MEI 映射合并为持续音，后续音符仍可试听和定位。
- 单击试听和连续播放直接使用 Verovio 6.4.1 的 `GetMIDIValuesForElement` 音高输出。生产渲染不预处理 MusicXML 音高，不补充音符 ID，也不覆盖工具包返回的音高。

点击区域由前端根据 SVG 音符的实际边界绑定。`music-select` 事件使用统一接口，但 MusicXML 的 `start`/`end` 是内部音符编号，不是 XML 源码偏移。

当前统一使用钢琴音色，不模拟 MusicXML 中的其他乐器、力度和踏板。支持范围以 Verovio 的 MusicXML 导入器为准。

限制：MXL 压缩文件 4 MiB、主 MusicXML 文档解压后 1 MiB、64 页、20,000 个播放事件、30 分钟；单次排版超时 10 秒，并限制生成代码的执行步数和内存扩展。渲染器串行复用已初始化的模块，失败后重新创建实例。

## 生成

```sh
go generate ./service/modules/renderers/music/verovio
```

`generate.go` 使用 `//go:build ignore`，由 `go run generate.go` 执行。它下载固定版本的官方 npm 包，校验 SHA-256，从官方包装代码提取 WASM 并还原被压缩的 C API 名称，再运行固定版本 wasm2go。生成的 `internal/vrv/` 被 Git 忽略；约 75 MiB 的 Go 源码不需要手工维护。采用纯 Go 后端，避免当前汇编生成器对该模块跳转表的兼容问题。

离线或复用已下载工具时：

```sh
cd service/modules/renderers/music/verovio
go run generate.go -archive /path/to/verovio-6.4.1.tgz -compiler /path/to/wasm2go
```

官方包：https://registry.npmjs.org/verovio/-/verovio-6.4.1.tgz

SHA-256：`a8acee77326eca2494f917ea67ded0dce53f14892355ae0c1685128bbcd3ac02`

## 验证

```sh
go test ./service/modules/renderers/music/verovio ./service/modules/renderers/music/abc
```

设置 `VEROVIO_BROWSER_FIXTURE=/tmp/verovio.html` 运行测试可输出交互检查页面，资源地址仍指向本站的 `/v3/dynamic/music/`。

设置 `VEROVIO_PITCH_AUDIT_MXL=/path/to/score.mxl` 并运行 `go test ./service/modules/renderers/music/verovio -run TestRawMusicXMLPitchAudit -v -count=1`，可逐音比较 MusicXML 与工具包 `GetMIDIValuesForElement` 的原始输出。此检查不调用 `render`，不应用音高替换；仅在测试内给匿名音符补充 ID 以便对应，记录每个偏差的小节、谱表、期望值和原始值，存在偏差即失败。目前该诊断针对不含 `transpose` 的实际音高谱（如本次钢琴谱）。

## MusicXML 音高诊断（2026-12-10）

样本为 `chopin-nocturne-op-9-no-2-e-flat-major.mxl`（肖邦夜曲 Op.9 No.2）。逐一比较原始 MusicXML 的 `pitch` 与当时集成的 Verovio 6.2.0 返回的 MIDI 音高；比较对象是未经 `sourcePitches` 修正的 Verovio 输出。

共检查 1,253 个有音高的音符，发现 44 处偏差，均未显式写出 `accidental`：

| MusicXML 音高 | 该类音符总数 | 错误数量 | 所在小节 |
|---|---:|---:|---|
| B♭ | 175 | 21 | 6、14、22、28、31 |
| E♭ | 275 | 12 | 11、12、19、20 |
| A♭ | 86 | 6 | 13、21、24 |
| D♮ | 92 | 5 | 16 |

其余音符未发现偏差。按小节展开：

| 小节 | 错误变化 | 数量 |
|---|---|---:|
| 6 | B♭ → B♮ | 4 |
| 11 | E♭ → E♮ | 2 |
| 12 | E♭ → E♮ | 4 |
| 13 | A♭ → A♮ | 2 |
| 14 | B♭ → B♮ | 4 |
| 16 | D♮ → D♭ | 5 |
| 19 | E♭ → E♮ | 2 |
| 20 | E♭ → E♮ | 4 |
| 21 | A♭ → A♮ | 2 |
| 22 | B♭ → B♮ | 4 |
| 24 | A♭ → A♮ | 2 |
| 28 | B♭ → B𝄫 | 6 |
| 31 | B♭ → B𝄫 | 3 |

第 14 小节的具体偏差包括 B♭5（MIDI 82 → 83）、B♭3（58 → 59，两处）、B♭4（70 → 71）。同小节前面存在 B4 的还原记号；第 11 小节存在 E2、E3 的还原记号，后面的 E♭4 被还原；第 28 小节存在 B5 的重降记号，后面其他八度和谱表中的部分 B♭ 被重降。

这些结果指向临时变音被错误传播到其他八度或谱表，并非降 E 大调的调号整体失效。原始 MusicXML 的 `alter` 正确，但导出的 MEI 和 MIDI 音高已经错误；尚未定位 Verovio 内部具体出错的代码，也未在独立的原生构建中复核。

修复提交 `6c14bf8d` 统一以 MusicXML 原始音高生成试听和连续播放数据。修复后核对了全部 1,253 个音符试听和 1,246 个播放事件，均与原始 MusicXML 匹配，上述 44 处一并纠正。

### 升级到 6.4.1 后的原始输出复核

使用同一个 MXL、相同的排版选项和固定的 wasm2go v0.7.0 重新生成后，工具包自报版本为 `6.4.1-fbe8f46`。通过 `TestRawMusicXMLPitchAudit` 直接读取 `GetMIDIValuesForElement`：1,253 个音符、0 处偏差，旧版本记录的 44 处偏差均不再出现，包括第 14 小节的 B♭5、B♭3 和 B♭4。

该复核不调用 `render`，未应用我们自己的音高替换。输入只补充了用于逐音关联的 ID，未改写任何 `pitch` 或 `accidental`。因此可以确认，当前 6.4.1 集成的原始输出已正确，无需依靠音高替换才能通过这份谱的检查。升级后已删除自定义音高解析、输入 ID 补充及音高覆盖，生产渲染直接使用 Verovio 输出；保留跨八度、跨谱表、匿名音符和反复播放的回归测试。尚未定位 6.2.0 与 6.4.1 之间具体哪项上游或工具链变化消除了偏差，不能仅据旧结果断言最新版 Verovio 仍有导入缺陷。

## 上游与许可

Verovio 由 Laurent Pugin 及其他贡献者开发，使用 LGPL-3.0-or-later。许可文本见 `COPYING` 和 `COPYING.LESSER`。

- 源码版本：https://github.com/rism-digital/verovio/tree/version-6.4.1
- 官方 WASM 包含上游音乐字体和资源，生成过程中保留其数据；字体与其他第三方资源许可见上游 `data/`、`fonts/` 及 `libmei/` 等对应目录。
- 生成修改：提取 WASM、恢复导入导出名称、通过 wasm2go 转换成 Go；没有更改排版或演奏算法。
- wasm2go 编译器：https://github.com/goccy/wasm2go/tree/v0.7.0 （MIT，见 `WASM2GO-LICENSE`）。
