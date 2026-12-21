# 主题

主题实现集中在 `skins/` 下。开发模式和正式模式均使用 `skins/blog/`。

## 新增主题

- 在 `skins/<主题名>/` 下创建独立的 Go 包，提供 `templates/` 和 `statics/`，在 `definition.go` 的 `definitions` 中登记嵌入文件系统和源目录。使用 `//go:embed statics templates/*` 包含以下划线开头的模板。
- 独立实现首页、文章、归档、碎念、标签、搜索和错误页。当前主题不会回退到其他主题的文件。
- 入口样式为 `statics/style.css`。使用 Sass 的主题设置 `scss` 并提供生成命令。开发时监听 `styles/style.scss`，正式构建前运行项目的生成步骤。
- 首页需要分类分组时设置 `homeCategories`，用户设置仍然生效。
- `/style.css` 和 `/script.js` 会合并当前主题资源、公共功能组件和站点配置。公共交互通过行为属性绑定，主题自行决定标签和样式。

## 样式归属

- 皮肤维护页面布局、排版、配色和 CSS 变量。公共组件通过变量使用当前皮肤的颜色、字体、间距和圆角。
- 后台样式在 `admin/dynamic/style.scss`，评论样式在 `theme/share/comments/style.scss`。各模块独立注册脚本和样式，由动态资源模块合入页面。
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

- 归档表格使用 `data-post-sort` 和列上的 `data-sort`，渲染后调用 `TaoBlog.bindPostSort(table)`。
- 长碎念使用 `data-tweet` 包裹正文和 `data-tweet-toggle` 按钮，按钮的 `aria-controls` 指向正文 ID。公共样式负责隐藏被标记为 `.tweet-overflow` 的子元素。
- 推特同步仅在允许同步时调用 `TaoBlog.bindTwitterPost(action, dialog)`。对话框通过 `data-twitter-preview`、`data-twitter-media`、`data-twitter-error` 和 `data-twitter-confirm` 指定控件。
