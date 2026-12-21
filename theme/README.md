# 主题

主题实现集中在 `skins/` 下。开发模式和正式模式均使用 `skins/blog/`。

## 新增主题

- 在 `skins/<主题名>/` 下创建独立的 Go 包，提供 `templates/` 和 `statics/`，在 `definition.go` 的 `definitions` 中登记嵌入文件系统和源目录。使用 `//go:embed statics templates/*` 包含以下划线开头的模板。
- 独立实现首页、文章、归档、碎念、标签、搜索和错误页。当前主题不会回退到其他主题的文件。
- 入口样式为 `statics/style.css`。使用 Sass 的主题设置 `scss` 并提供生成命令。开发时监听 `styles/style.scss`，正式构建前运行项目的生成步骤。
- 首页需要分类分组时设置 `homeCategories`，用户设置仍然生效。
- `/style.css` 和 `/script.js` 会合并当前主题资源、公共功能组件和站点配置。公共交互通过行为属性绑定，主题自行决定标签和样式。

## 交互约定

- 归档表格使用 `data-post-sort` 和列上的 `data-sort`，渲染后调用 `TaoBlog.bindPostSort(table)`。
- 长碎念使用 `data-tweet` 包裹正文和 `data-tweet-toggle` 按钮，按钮的 `aria-controls` 指向正文 ID。主题负责隐藏被标记为 `.tweet-overflow` 的子元素。
- 推特同步仅在允许同步时调用 `TaoBlog.bindTwitterPost(action, dialog)`。对话框通过 `data-twitter-preview`、`data-twitter-media`、`data-twitter-error` 和 `data-twitter-confirm` 指定控件。
