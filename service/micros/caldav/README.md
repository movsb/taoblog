# CalDAV 提醒事项

独立 HTTP 服务模块，与博客共用进程、HTTPS 和文章 SQLite 数据库。只接收 VTODO，复用 `arran4/golang-ical`，没有新增第三方依赖。

构造函数接收 `*taorm.DB`。常规读写使用模型和 JSON Scanner/Valuer，事务使用 `TxCall`；复合主键记录写入和变更聚合查询也通过 taorm 执行。

## 接入选项

`server.NewServer()` 默认不接入此服务；需要的宿主显式传入 `server.WithCalDAV()`，才会注册 DAV 与发现路由。博客的 `taoblog server` 命令显式启用；macOS 笔记本未传入选项，因此不提供这些接口。数据库的通用版本迁移仍会创建空表。

## 账户与地址

iPhone 添加 CalDAV 账户时填写：

- 服务器地址：`https://你的域名/v3/dav/`
- 用户名：博客用户编号
- 密码：该用户的登录密码
- 使用 SSL

服务使用 HTTP Basic Auth，每次请求校验凭证。游客、系统账户不可登录；不同用户的数据相互隔离。博客的 `Authorization: token …` 和登录 Cookie 不用于 CalDAV 登录。

发现入口 `/.well-known/caldav` 重定向到 `/v3/dav/`。只保留这个具体地址，`/.well-known/` 下其他根文件继续由原有 roots Handler 提供；同名根文件不能覆盖 CalDAV 发现入口。

资源地址：

```text
/v3/dav/
/v3/dav/principals/{userID}/
/v3/dav/calendars/{userID}/
/v3/dav/calendars/{userID}/{calendar}/
/v3/dav/calendars/{userID}/{calendar}/{filename}.ics
```

用户编号来自认证结果。创建清单的地址标识和待办文件名由客户端生成，与显示名称无关；清单改名使用 PROPPATCH，地址保持不变。初始账户没有预置清单，可在客户端新建列表。

## 存储与同步

完整结构统一保存在 `setup/data/caldav.sql`：新数据库初始化时执行一次，已有 v76 数据库通过 v77 迁移执行一次，创建以下三张表：

- `caldav_calendars`：用户、清单路径、显示名称、版本及时间戳；`properties` JSON 列保存颜色、排序、时区及扩展属性，结构为 `[{"namespace":"…","name":"…","value_xml":"…"}]`。
- `caldav_objects`：资源文件名、UID、完整 ICS 原文、ETag、版本及时间戳。
- `caldav_changes`：清单编号、版本、文件名及删除标记，用于按版本查询资源变更。

同一清单内文件名和 UID 分别唯一。同一 UID 的重复待办及其例外允许放在同一资源中。ICS 校验后按原始字节保存，保留 VALARM、时区、重复规则及 Apple 扩展字段；提醒由客户端执行，服务器不发送提醒通知。

清单提供 `DAV:sync-token` 属性，并在 supported-report-set 中声明 `DAV:sync-collection`。客户端首次使用空 token 获取现存成员；之后使用返回的 token 获取新增、修改和删除。每个 URI 只返回最后状态，删除成员返回 404，删除后重建返回现存资源。也保留 Depth 1 PROPFIND、getctag 和 calendar-multiget，供全量同步使用。sync-token 需要显式查询（或 allprop + include），不包含在默认 allprop 中。

token 由清单独立的随机同步标识和持久化版本组成。跨清单、无效或超前的 token 返回 `403 DAV:valid-sync-token`，客户端应清空 token 重新同步。重建同一路径的清单会生成新的同步标识。历史记录随数据库持久化，目前不自动清理；删除整个清单时一并清理其历史。新建清单时生成独立的同步标识。

If-Match/If-None-Match 检查、资源写入、清单版本递增和变更记录位于同一数据库事务；冲突返回 412。支持将 sync-token 用在 WebDAV If 请求头中，作为清单状态前置条件。同步数据、删除记录和返回 token 使用同一个事务快照，响应在提交成功后发送。

sync-collection 请求支持 Depth 0（省略时默认 0），并兼容 Apple 提醒事项实际发送的 Depth 1；同步范围始终由 sync-level 决定，可为 1 或 infinite，当前清单没有子集合，二者结果相同。支持客户端指定 limit/nresults；结果超出上限时返回 `507 DAV:number-of-matches-within-limits`，不截断、不推进 token，客户端可提高或移除上限后重试。

## 协议范围

支持 OPTIONS、PROPFIND（Depth 0/1、prop/allprop/propname）、MKCALENDAR、PROPPATCH、GET/HEAD、PUT、DELETE，以及 calendar-query、calendar-multiget、sync-collection。

集合的扩展 XML 属性保留命名空间和嵌套结构。PROPPATCH 的 set/remove 按请求顺序执行，任何属性失败时全部不写入，其余属性返回 424。

calendar-query 支持组件过滤、属性存在/不存在和 text-match（i;ascii-casemap / i;octet）。暂不支持 time-range、参数过滤、重复展开和 calendar-data 投影，收到这些请求会明确拒绝。未实现锁、共享、邀请、日历事件、服务端提醒和推送；只声明实际支持的 REPORT。

请求正文限制 512 KiB，XML 嵌套限制 32 层。

## Nginx

Nginx 仅负责反向代理，不需要 DAV 模块。现有默认代理配置可直接转发这些方法；若部署环境另有限制方法或缓存的规则，为此路径配置：

```nginx
location ^~ /v3/dav/ {
	proxy_pass http://127.0.0.1:2564;
	proxy_set_header Host $host;
	proxy_set_header X-Forwarded-Proto $scheme;
	proxy_set_header X-Forwarded-For $remote_addr;
	proxy_cache off;
	proxy_intercept_errors off;
}
```

后端端口按实际配置修改。proxy_pass 的端口后不加斜杠，以保留完整路径；允许 Authorization、Depth、If-Match、If-None-Match 请求头和 XML/ICS 正文通过。发现入口由 Go Handler 提供，无需接管整个 `/.well-known/`。

## 验证

```sh
go test ./service/micros/caldav ./setup/migration
go test ./tests -run TestCalDAV
```

覆盖发现与路径规范、扩展属性、原子修改、原文保存、重建服务、并发 ETag、UID 冲突、资源删除、查询与重复实例；增量同步覆盖删除/重建、无效 token、结果上限、事务回滚、数据库重新打开及并发写入后的快照一致性，并验证 v76 升级后与新建数据库的表结构一致，重复启动不会再次建表。

旧原型的 JSON 文件不会自动导入，也不会修改原型服务。新服务使用正式博客凭证和新地址；上线后仍需 iPhone 真机验收，包括创建、重命名、完成、恢复、删除，以及多个设备的离线同步。
