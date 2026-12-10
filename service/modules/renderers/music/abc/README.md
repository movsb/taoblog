# ABC 后端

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

输出使用父目录 [`music`](../README.md) 的共享 HTML、按需加载、样式和钢琴播放器。本目录只维护 ABC 解析与排版，不托管前端播放器或钢琴采样。

`render.js` 将 abc2svg 的 `text,tspan{white-space:pre}` 规则的两个分支都限定在对应乐谱的唯一字体类下，避免全局 `tspan` 选择器影响同页其他 SVG。否则 Verovio 文字中的缩进换行会成为真实换行，导致速度标记和指法等文字错位。

复用谱线的 `<use>` 同样带上 `slW` 类，让带文章作用域的描边规则直接作用于引用节点，再由影子树内的路径继承。仅在 `<defs>` 路径上带类时，Firefox 无法跨 `<use>` 的影子树匹配文章祖先选择器，会使第一行谱线消失。

和弦、多声部、反复、变速和延音由官方播放序列器处理。双击反复段落从该音符第一次出现的位置开始；延音线后续音符仍可从对应时刻定位。

限制：输入 64 KiB、20,000 个播放事件、30 分钟，执行超时 3 秒。输入中的 `%%`、`I:` 和 `[I:…]` 指令暂不开放，避免执行脚本、嵌入原始标记或读取外部文件；普通 ABC 字段及音符语法可用。

音乐字体从固定版本核心中解码一次，由 `music/abc` 模块的 `WithHandler` 提供带 SHA-256 的 `/music/abc/fonts/music-<hash>.ttf` 资源，浏览器长期缓存。

## 上游与生成

固定版本为官方 v1.23.7（2026-11-08），不是 GitHub 镜像或旧 npm 包。

- 源码：https://chiselapp.com/user/moinejf/repository/abc2svg/tarball/abc2svg.tar.gz?uuid=v1.23.7
- `abc2svg-1.js` 按顺序连接上游 `core/license core/abc2svg.js core/deco.js core/draw.js font.js core/format.js core/front.js core/music.js core/parse.js core/subs.js core/svg.js core/tune.js core/lyrics.js core/gchord.js core/tail.js core/modules.js version.txt`。
- `sndgen.js` 原样来自上游 `util/sndgen.js`，提供 `ToAudio` 和 `abc2svg.play_next`。
- 核心和播放序列器使用 LGPL-3.0-or-later，许可见 `COPYING`、`COPYING.LESSER`。

```sh
go generate ./service/modules/renderers/music/abc
go test ./service/modules/renderers/music/abc
```

`generate.go` 使用 `//go:build ignore`，由 `go run generate.go` 下载、校验并生成后端脚本与许可。`render.js` 是本地编写的接入代码，直接维护。共享钢琴音源与 SCSS 在父目录单独生成。

设置 `ABC_BROWSER_FIXTURE=/tmp/abc-preview.html` 运行测试可生成独立交互检查页面。
