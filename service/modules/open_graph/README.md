# Open Graph

用于给页面链接生成卡片式分享图片。

## 注意

`robots.txt` 有添加 `Allows` 规则，<https://cards-dev.x.com/validator> 警告的。

## 文字渲染

参考 fbiw，使用 `golang.org/x/image/font/opentype` 加载字体，通过实际字宽折行，按 ascent/descent 定位基线。使用方正楷体简体，通过 `opentype.ParseReaderAt` 按需读取字体，无需完整读入内存或修补字体表。底层文件随缓存的字体保持打开。

每张图片独立创建字体 face，只共享解析后的字体，支持并发生成。站点名限制一行，标题和摘要按可用高度截断并添加省略号；组合字符不会在折行时拆开。图片仍为 1200 × 630，修改排版后需递增 `Version` 使外部缓存失效。

## 字体来源

<https://wordshub.github.io/free-font/font.html?FangZhengKaiTi_Regular>

构建或测试前，需将 `方正楷体简体.ttf` 放在本目录，编译时会嵌入字体文件。字体文件通过 `.gitignore` 排除，需单独准备。
