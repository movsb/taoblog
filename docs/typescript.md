# TypeScript 与前端资源生成

自有业务脚本维护在 `.ts` / `.tsx` 中。浏览器和原生应用继续加载生成的 `.js`，URL、Go 嵌入路径和加载顺序不变。测试、工具配置和简单的第三方适配脚本仍使用原有格式；第三方库保留上游发布的 JS。

## 生成

完整构建沿用项目入口：

```sh
./make generate
```

只更新业务脚本时，可在项目根目录运行：

```sh
go generate -run 'build-typescript|build-editor|bun build lightbox.ts' ./theme/... ./admin ./service/modules/renderers/... ./cmd/tools/conv ./apps/macos/server
go generate ./admin/tldraw
```

| 源码 | 生成方式 |
| --- | --- |
| 主题、正文渲染器、后台动态脚本与页面脚本、转换工具、macOS 桥接 | 各 Go 包的 `go:generate` 调用 `build-typescript.sh`，显式指定源文件 |
| `theme/share/lightbox/lightbox.ts` | 对应包的 `go:generate` 生成独立 IIFE |
| `admin/editor/*.ts` | `build-editor.sh` 打包为 `admin/statics/editor.js` |
| `admin/tldraw/src/*.ts`、`*.tsx` | 对应包的 `go:generate` 安装锁定依赖、生成本地资源并构建白板 |

普通脚本保留全局名字，只压缩空白，不打包成独立闭包。通行密钥、评论、正文初始化、HTML 内联事件等功能依赖这些跨文件接口。

生成的业务 JS 与 CSS 一样不提交。修改 TS 后需要重新生成；开发服务现有的脚本监听会发现生成的 JS 更新。macOS 的 `build.sh` 会先生成桥接 JS，再复制资源。

`thumbhash/index.js` 和 PlantUML 的 `adapter.js` 保留为 JS。前者通过同目录的 `make` 构建，后者由对应 Go 包的 `go:generate` 拼接到引擎中；这些简单适配脚本不单独维护 TS 声明和检查配置。

## 检查

安装白板依赖后，统一运行业务脚本和白板的严格类型检查：

```sh
bun install --cwd admin/tldraw --frozen-lockfile
./setup/scripts/check-typescript.sh
```

也可运行 `./make typecheck`；`./make test` 会先执行同一检查，持续集成的原有构建流程因此也会检查 TS。

检查脚本固定使用 TypeScript 5.9.3，通过 Bun 的工具缓存运行，无需在根目录维护 npm 包。普通浏览器脚本和白板 TSX 分别使用适合其运行环境的配置。

根配置默认检查项目内所有 TS 文件，只排除依赖目录和使用独立配置的白板目录。新增普通业务脚本不需要修改路径清单。

生成资源后运行交互测试：

```sh
node --test theme/interactions.test.mjs theme/share/lightbox/lightbox.test.mjs admin/editor/*.test.mjs service/modules/renderers/music/script.test.mjs
bun test --cwd admin/tldraw ./src/assets.test.js
```

编辑器测试直接导入 TS，使用支持类型剥离的 Node.js，或改用 `bun test`。其余交互测试读取生成后的 JS，验证浏览器实际加载的内容。
