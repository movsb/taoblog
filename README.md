# taoblog

我为自己编写的博客系统。

## 功能与特点

* 零依赖、零配置、跨平台、单二进制、高覆盖率的端到端测试；
* 嵌入式SQLite数据库(无CGO)，所有资源文件也存数据库，自动升级数据库；
* 统一接口：一份GRPC API，同时支持前端、本地客户端、手机客户端(没续费已下架)调用；
* 一键本地增量备份、定时整站备份、自动同步资源到对象存储（私有文章资源加密后存储）；
* 用户名密码登录（支持一次性验证）、通行密钥登录（人脸识别、指纹识别）；
* 多用户系统、文章权限支持：公开、私有、站内分享、草稿；
* 自带搜索引擎：可检测文章标题、文章内容、图片内容（考虑支持中）；
* 严格兼容CommonMark、GitHub Flavored Markdown（表格、脚注等）；
* 支持各种图表(PlantUML、Tldraw(站内直接编辑)、DrawIO(站内直接编辑)、ECharts、GraphViz)；
* 支持数学公式（后端渲染），支持化学式（后端渲染），支持五线谱（可播放）；
* 微信九宫格照片、照片Exif信息展示、实况照片、自动模糊预加载、自动边框；
* 支持日历：纪念日、提醒事项、行程记录、课程表、公历/农历生日提醒、文章周期提醒回顾；
* 自带评论：发表、回复、编辑、删除、转移(到其它文章）、邮件通知、手机即时通知；
* 图片直接本地上传、自动高质量压缩，自动同步到第三方图床，自动按国家取外链；
* 自动 git 同步：文章内容修改会自动增量提交到 git 仓库；
* 自动检测域名过期状态、自动检测证书过期状态（临期提醒）；
* 完全的主题能力开放、自定义主题编写功能；
* 自动生成 OpenGraph、X/Twitter/推特分享图片；
* 一键导入推特数据，其它平台后期考虑支持；
* 支持作为独立的原生笔记App使用；

## 关于项目

主要目的是为了学习前端与后端知识，我非常喜欢折腾，目的算是达到了。另外一个原因是：我之前用过 WordPress，但我发现它的功能太过复杂完善，快要不适合我了。

我不是前端开发者，这个项目主要是我零碎时间学习前、后端知识的时候顺带写成。
博客程序后端最开始完全由 PHP 写成，后使用 Go 语言完全重构。（PHP 依旧是世界上最好的语言，是我不够好。）
前端由纯JavaScript + Go语言模板写成，与 React/Vue 等框架无关。（主要原因是作为长期项目，稳定为主，跟不上它们的节奏。）

很感谢你们对此项目的 watch，star 与 fork。
如果你们跟我一样不是前端开发者，但同样对前端有比较浓厚的兴趣，我希望你们加我为好友，一起来学习。
如果你也有兴趣来编写一套你自己的（或是对大家的）博客系统，或任何与之相关的话题，非常高兴能与你讨论。

## 如果你想试一下

可以一句话就启动起来我的博客系统（需要 Docker 哦！）：

```bash
$ docker run -it --rm --name=taoblog -p 2564:2564 taocker/taoblog:amd64-latest
```

然后打开：<http://localhost:2564>。

### Docker Compose

将下面的内容保存为 `compose.yaml`。

```yaml
services:
  taoblog:
    image: taocker/taoblog:amd64-latest
    volumes:
      - /etc/timezone:/etc/timezone:ro
      - /etc/localtime:/etc/localtime:ro
      - ./data:/workspace
      - /var/cache/taoblog:/var/cache/taoblog
      - /tmp/:/tmp/
    ports:
      - 127.0.0.1:2564:2564
    restart: always
```

在 `compose.yaml` 所在目录运行：

```bash
mkdir -p data
docker compose up -d
```

## 本地开发

依赖的工具：

|工具|描述|地址|
|---|---|---|
|`go`|Go语言编译工具链（1.27 或更高版本）|[All releases - The Go Programming Language](https://go.dev/dl/)|
|`protoc`|用来编译Protocol Buffers。|[Protocol Buffer Compiler Installation \| Protocol Buffers Documentation](https://protobuf.dev/installation/)|
|`bun`|Bun JavaScript运行时，用来打包。|[Bun — A fast all-in-one JavaScript runtime](https://bun.sh/)|
|`sass`|用来预编译 SCSS 样式文件。|[Sass: Install Sass](https://sass-lang.com/install/)|
|`avifenc`|AVIF编码工具。|[AOMediaCodec/libavif: libavif - Library for encoding and decoding .avif files](https://github.com/AOMediaCodec/libavif)|

不依赖 cgo。

图片元数据通过内嵌的 ExifTool 处理，无需单独安装 Perl 或 `exiftool`。

### 克隆项目到本地

```bash
$ git clone https://github.com/movsb/taoblog
```

### 首次编译

建议完整跑一遍：

```bash
$ ./make protos generate test build
```

四个 protobuf 代码生成插件由 `go.mod` 的 `tool` 指令管理，`./make protos` 通过 `go tool` 调用项目指定版本，无需全局安装插件。

### 日常开发

使用开发入口启动服务：

```bash
$ ./make dev
```

临时全新内存环境：`./make dev --demo`。`dev` 后面的参数会传给 `server`。

开发进程不检测文件变化。在运行 `./make dev` 的终端按 **Ctrl+R**，即可重新打包编辑器、编译 Go 并重启服务，无需回车；**Ctrl+C** 退出并恢复终端设置。

开发进程也会打印 PID，供编码代理等外部进程发送 `SIGUSR1` 触发同一操作。

编辑器构建只打包本地脚本，不下载第三方资源。

编译使用 `./make build`，同样会先构建编辑器再编译 Go 程序。直接执行 `go build` 或 `go run` 不会构建编辑器脚本。

## 目录结构

代码目录结构：

|文件名|文件描述|
|------|--------|
|admin/      | 后台目录|
|cmd/        | 命令入口|
|gateway/    | 网关接口|
|modules/    | 公共模块|
|protocols/  | 协议定义|
|service/    | 服务实现|
|setup/      | 安装管理|
|theme/      | 主题目录|
|tests/      | 集成测试|
|apps/       | 独立应用|
|main.go     | 入口程序|

运行时目录结构：

```bash
taoblog $ tree 
.
├── access.log
├── cache.db
├── files.db
└── posts.db

1 directory, 4 files
```
