# Jenkins HTTP API

仅在需要直接调用 HTTP 或实现新能力时读取。

## Authentication and CSRF

- 使用 Jenkins username + API token 的 preemptive Basic Auth。Jenkins 通常不会用 `401` 协商认证，而会直接返回 `403`。
- API token 请求在现代 Jenkins 中免 CSRF crumb。不要每次 POST 前固定请求 crumb。
- 若受支持的写请求返回 `403`，可请求 `/crumbIssuer/api/json`，保存其 `Set-Cookie`，把 `crumbRequestField: crumb` 与 cookie 一起重试一次。仍失败则停止并报告，不循环重试。
- 遇到 `3xx`、HTML 登录页或外部 IdP URL，报告认证/代理问题，不跟随页面流程。

## Stable endpoints

```text
GET  /api/json
GET  /whoAmI/api/json
GET  /computer/api/json
GET  /queue/api/json
GET  /job/<folder>/job/<name>/api/json
POST /job/<folder>/job/<name>/build
POST /job/<folder>/job/<name>/buildWithParameters
GET  /queue/item/<id>/api/json
GET  /job/<path>/<number>/api/json
GET  /job/<path>/<number>/logText/progressiveText?start=<offset>
GET  /job/<path>/<number>/testReport/api/json
GET  /job/<path>/config.xml
```

Folder 中每一级都必须编码为 `/job/<segment>`；单独 URL encode 每个 segment，不要对整个路径一次性编码。使用 `tree` 缩小 JSON 响应，只有确有需要时才增加 `depth`。

## Build state machine

触发请求成功后读取 `Location` 指向的 queue item。轮询 queue item，直到得到 `executable.number`、被取消，或超过明确 timeout；随后轮询 build，直到 `building=false` 并读取 `result`。网络超时不等于 Jenkins Build 失败，重试触发操作前必须先用 queue/build 证据排除重复提交。

Progressive log 使用响应头 `X-Text-Size` 作为下一 offset，并在 `X-More-Data` 不再为 true 后停止。对日志设置字节上限，优先提取失败 stage 和相邻上下文，不把无限日志整体交给模型。

## Sources

- https://www.jenkins.io/doc/book/using/remote-access-api/
- https://www.jenkins.io/doc/book/system-administration/authenticating-scripted-clients/
- https://www.jenkins.io/doc/book/security/csrf-protection/
