# Blur Image

目前使用 ThumbHash。后台每 30 秒扫描更新的附件，计算 JPEG、PNG、AVIF
以及 H.264 视频首帧的 Hash，存入附件元数据。视频支持 MP4/M4V/MOV、
Matroska、AVI 和 FLV 容器；其他视频编码不支持。视频读取上限为 101 MiB，
首帧解码上限为 5000 万像素，不应用容器中的旋转信息。

页面渲染时，站内图片使用 Hash 作为加载期间的背景；没有非空 `poster`
的视频（包括使用 `<source>` 的视频）会在浏览器中将 Hash 还原为 Data URL，
设置为 `poster`。已有封面和 `.static` 元素保持原样。启用视频支持后首次扫描
会补算历史附件，已有 Hash 的附件会跳过。

`testdata/red.mp4` 是用 FFmpeg 的纯红色源生成的 32×24 H.264 测试视频，
用于验证真实容器解析、首帧颜色和裁剪尺寸。

基于 [blurhash] 实现的在（大）图片加载成功前显示模糊缩略图效果。

[blurhash]: https://github.com/woltapp/blurhash "woltapp/blurhash: A very compact representation of a placeholder for an image."

考虑到 blurhash 已经有其它竞争产品[^th]，所以暂时不直接用它作为目录名字，后面可能考虑替换。

[^th]: [ThumbHash: A very compact representation of an image placeholder](https://evanw.github.io/thumbhash/)

## 相关阅读

- [How we made Blurhash 128x faster | Uploadcare](https://uploadcare.com/blog/faster-blurhash/)
