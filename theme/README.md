# 主题

主题实现集中在 `skins/` 下。已注册 Blog 和 Paper，开发模式和正式模式均从 `theme.name` 配置选择主题，默认 Blog。

管理员可在后台个人资料页右上角点击“切换主题”，在弹出的自定义下拉列表选择主题，通过配置接口保存 `theme.name`，对全站生效，无需重启。主题样式和脚本 URL 包含主题名，页面 ETag 包含主题名，避免切换后复用旧主题缓存。

## 新增主题

公共业务脚本维护在 TypeScript 中，生成方式及类型检查见 [TypeScript 与前端资源生成](../docs/typescript.md)。

- 在 `skins/<主题名>/` 下创建独立的 Go 包，提供 `templates/` 和 `statics/`，在 `definition.go` 的 `definitions` 中登记嵌入文件系统和源目录。使用 `//go:embed statics templates/*` 包含以下划线开头的模板。
- 独立实现首页、文章、归档、碎念、标签和错误页。当前主题不会回退到其他主题的文件。
- 入口样式为 `statics/style.css`。使用 Sass 的主题设置 `scss` 并提供生成命令。开发时监听 `styles/style.scss`，正式构建前运行项目的生成步骤。
- 首页需要分类分组时设置 `homeCategories`，用户设置仍然生效。
- `/style.css` 和 `/script.js` 会合并当前主题资源、公共功能组件和站点配置。公共交互通过行为属性绑定。独立功能组件可通过模板函数输出完整结构，皮肤决定放置位置和外观。

## 主题独立性

- Blog 和 Paper 各自维护完整的模板、页面布局、字体默认值、配色及静态资源，不互相引用模板、样式或字体文件，也不提供跨主题回退。
- 前台共享搜索、评论及正文功能组件。后台在 admin 内独立管理模板、样式和后台专用脚本，仅复用公共功能组件和登录等公共脚本。组件通过 CSS 变量适配各自页面。
- 字体、字号和配色的默认值由各主题决定，后台 `theme.variables` 中的非空设置追加在主题样式之后，覆盖两套主题对应的公共变量。标题也使用 `--font-normal`，代码使用 `--font-mono`，基础字号使用 `--font-size`。
- 强调色、高亮色和文本选区色分别使用 `--accent-color`、`--highlight-color`、`--selection-background-color`。主题装饰色可以独立定义，不覆盖上述站点设置。
- 每个主题同时提供明暗模式的背景和前景变量，供后台预览使用，无需借用另一主题的配色。

## 样式归属

- 皮肤维护页面布局、排版、配色和 CSS 变量。公共组件通过变量使用当前皮肤的颜色、字体、间距和圆角。
- 后台模板与样式完全由 `admin` 管理，后台页面自行加载后台前缀下的 `style.css`，不包含在前台全局样式中，也不依赖皮肤样式。后台独立提供基础外观，再加载公共动态样式以复用功能组件和后台主题设置。评论样式在 `theme/share/comments/style.scss`，由公共动态资源模块合入页面。
- `theme/share/components/style.scss` 汇集通用控件、正文交互和工具类。
- 特定渲染器生成的结构由对应模块维护，例如长图滚动和触摸区域在 `service/modules/renderers/image/style.scss`。

## 公共 CSS 变量

皮肤在 `:root` 提供默认值，让正文、评论、后台页面和弹窗都能继承。下表中的示例用于说明值的格式，具体取值由皮肤决定。

### 站点可覆盖的变量

[站点配置](../cmd/config/site.go) 中的 `theme.variables` 由 [variables 模块](share/variables/variables.go) 转为 `:root` 声明，追加到皮肤样式之后。只输出非空配置项。皮肤应使用下列名称，并避免通过更高优先级的选择器覆盖站点设置。

| CSS 变量 | 相对 `theme.variables` 的配置键 | 用途 |
|---|---|---|
| `--accent-color` | `colors.accent` | 链接、焦点和控件强调色 |
| `--highlight-color` | `colors.highlight` | 评论定位等临时高亮的背景色 |
| `--selection-background-color` | `colors.selection` | `::selection` 文本选区背景色 |
| `--font-normal` | `font.family` | 正文字体列表 |
| `--font-mono` | `font.mono` | 代码和编辑器的等宽字体列表 |
| `--font-size` | `font.size` | 基础字号，使用长度值，如 `16px` |

### 公共模块读取的其他变量

| CSS 变量 | 用途与取值 |
|---|---|
| `--color-bg`、`--color-fg` | 当前模式的背景色和前景色，供后台、灯箱和正文组件使用 |
| `--color-bg-light`、`--color-fg-light` | [后台配置页](../admin/templates/config.html) 的日间预览色 |
| `--color-bg-dark`、`--color-fg-dark` | 同一配置页的夜间预览色。两组预览色应同时可用 |
| `--title-fg` | 标题和后台选中项的文字颜色 |
| `--code-bg` | 代码区及后台编辑器等区域的背景色 |
| `--border-color`、`--border-radius` | 控件边框颜色和圆角半径，如 `#ddd`、`8px` |
| `--table-border` | 表格边框的完整简写，如 `1px solid var(--border-color)` |
| `--line-height-tight` | 评论正文的紧凑行高，如 `1.5` |
| `--textarea-padding` | 编辑区内边距，如 `4px 8px` |
| `--image-filter` | 图片滤镜。需能与 `blur()` 连用，无额外效果时使用 `brightness(1)`，避免使用 `none` |

### 可选变量和组件内部变量

- [开关控件](share/components/toggle.scss) 的 `--ios-toggle-on-color`、`--ios-toggle-off-color` 可选。开启时默认优先使用强调色，关闭时按明暗模式取默认值。
- [后台编辑器](../admin/dynamic/style.scss) 自行定义 `--selection-bg`，用于列表选中项。它与文本选区的 `--selection-background-color` 用途不同，皮肤无需提供。
- 只在某个皮肤内部使用的变量（如页面宽度）由该皮肤自行命名和维护。

## 交互约定

### 文章、碎念和评论

页面先同步加载 `/script.js`，再调用模板函数。以下函数直接输出完整的脚本标签，调用处无需再包一层 `<script>`。如果脚本使用 `async` 或 `defer`，后面的内联初始化可能先执行。

| 模板函数 | 位置和作用 |
|---|---|
| `{{initPost .Data.Post}}` | 单篇文章或单条碎念的 `custom_header` 中调用一次。注册文章并设置当前编号 `TaoBlog.post_id` |
| `{{initTweet $p}}` | 碎念列表的循环中，每条调用一次。注册该条数据，保留当前编号不变 |
| `{{comments $}}` | 单篇页的 `article` 内、正文之后调用。传入根数据，在 `DOMContentLoaded` 前同步初始化评论 |

[模板函数](funcs.go) 只向 `TaoBlog.posts` 写入编号、发表时间、修改时间和作者编号，供评论和任务列表读取。不要把整篇文章对象写入脚本。

### 自动绑定的控件

以下行为在 `DOMContentLoaded` 时按属性绑定。模板只需输出对应标记。

| 功能 | 标记及行为 |
|---|---|
| [搜索](share/search/script.js) | `<form data-search action="/search">` 内使用 `<input name="q">`。URL 中的 `q` 非空时回填。在输入框上增加 `data-search-focus` 可同时聚焦 |
| [搜索对话框](share/search/script.js) | 导航容器标记 `data-search-nav`，首次点击搜索菜单时由脚本创建弹窗，后续复用，无需模板输出弹窗 HTML。组件提供表单、结果列表及[完整默认样式](share/search/style.scss)，通过公共 CSS 变量适配皮肤配色。回车立即搜索，停止输入 1 秒后自动搜索，结果来自 `/v3/search/posts?search=…`。点击外部或按 Esc 关闭。普通点击导航内的 `a[href="/search"]` 打开对话框，修饰键点击保留默认行为。菜单由站点配置提供，不自动添加。`/search` 仅作为导航的弹窗触发地址，不再提供整页搜索 |
| [归档排序](share/loaded/archive.js) | 容器使用 `data-post-sort`，列头使用 `data-sort`，可选 `id`、`title`、`date`、`page_view`、`comments`。点击同列切换方向，换列从升序开始 |
| [长碎念](share/loaded/script.js) | 每条用 `data-tweet` 包裹正文和 `data-tweet-toggle` 控件。控件初始设为 `hidden`，`aria-controls` 指向该条正文的唯一 ID。公共样式隐藏标记为 `.tweet-overflow` 的子元素 |
| [通行密钥登录](share/auth/login.js) | 使用 `<button type="button" data-login-reload>登录</button>`，成功后刷新当前页。需要更新昵称或跳转时，改用 `if (await TaoBlog.login()) { … }`，不要同时绑定两种行为 |

登录成功时公共脚本给 `body` 添加 `signed-in` 并返回 `true`。取消或失败返回 `false`，取消不弹窗。后台恢复会话时可传入 `{user_id: id}`。

### 推特同步

单篇碎念页用 `{{twitterPostActionHTML $}}` 输出操作入口。仅在 `{{if canSyncTwitterPost $}}` 内渲染一个 `<dialog data-twitter-dialog>`。已同步的碎念仅显示外链。

[同步脚本](share/twitter/script.js) 从入口读取 `data-twitter-post-id` 并核对当前文章编号。对话框需包含只读文本框 `data-twitter-preview`、媒体容器 `data-twitter-media`、错误提示 `data-twitter-error` 和 `type="button"` 的确认按钮 `data-twitter-confirm`。打开时只生成预览，确认后才发布。取消按钮可放在 `method="dialog"` 的表单中。

[对话框样式](share/twitter/style.scss) 定义媒体网格、预览尺寸和换行。皮肤可自行设置弹窗宽度、配色和间距。

### 公共展示规则

- [表单兼容规则](share/components/form.scss) 统一文本及日期时间输入框的盒模型，让复选框、单选框和滑块适应明暗模式。控件颜色、间距和焦点外观由皮肤控制。
- [加载图标](share/components/loading.scss) 通过 `.icon-loading::before` 显示。操作结束时移除该类，控件仍应提供文字说明。
- [媒体规则](share/components/media.scss) 限制媒体宽度、保持比例，并处理实况照片和 `.entry object.pdf`。居中、圆角和夜间亮度由皮肤决定。
- [代码规则](share/components/code.scss) 保留 `pre > code` 中的空白并避免自动断词。字体、配色和装饰由皮肤决定。

### 验证

在项目根目录运行 `node --test theme/interactions.test.mjs` 检查交互。测试使用模拟的登录和同步请求。按项目流程生成资源后，运行 `GOEXPERIMENT=simd go test ./theme/... ./admin ./service/modules/dynamic` 检查模板和资源加载。
