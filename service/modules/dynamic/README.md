# dynamic

存放的是给 renders/* 注册用的代码，不想放在 renderers 目录下和常规的代码混写。

模块名只在注册时指定，回调中的 `Module` 自动将配置绑定到该模块：

```go
dynamic.RegisterInit(`lightbox`, func(mod *dynamic.Module) {
	mod.WithRoots(nil, nil, _embed, _root)
	mod.WithStyles(`style.css`)
	mod.WithScripts(`lightbox.js`)
})
```

先设置 `WithRoots`，再设置样式和脚本。需要动态处理请求时，使用
`mod.WithHandler(handler)`；公开文件优先匹配，未匹配的请求交给 handler。
同一模块可以多次注册，例如在运行时补充处理器，不会清空已有资源配置。
回调在首次初始化时执行，首次初始化之后的注册会立即执行。
