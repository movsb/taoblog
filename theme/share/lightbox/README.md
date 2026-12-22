# LightBox（灯箱）

[差点以为 js 没有能用/好用的图片预览库…… - 陪她去流浪](https://blog.twofei.com/1676/)

修改 `lightbox.ts` 或 `style.scss` 后，在项目根目录生成浏览器资源：

```sh
go generate ./theme/share/lightbox
```

需要已安装 Bun 和 Sass。生成的 `lightbox.js`、`style.css` 不提交，也不要手工修改。

类型检查和交互回归：

```sh
tsc -p tsconfig.json
node --test theme/share/lightbox/lightbox.test.mjs admin/editor/content-init.test.mjs
```

类型检查需要 TypeScript；Bun 仅负责生成 JS。测试读取生成的 JS，运行前先执行生成命令。

