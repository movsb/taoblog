# 后台资源

`style.scss` 通过 `base.scss` 提供后台自己的基础外观和控件样式，编译为 `style.css`，仅由后台页面通过后台前缀下的 `style.css` 加载，不追加到全站样式中。模板全部由 `admin/templates` 管理，不引用皮肤模板或样式。

后台样式入口在自有样式后追加公共动态样式，复用功能组件，并应用 `theme.variables` 中的字体、字号和颜色设置。默认外观独立于 Blog 和 Paper，切换前台主题不改变后台默认外观。

`cookies.js`、`utils.js`、`script.js` 和 `login.js` 仍由公共脚本入口提供，供评论登录等前后台共用功能使用。
