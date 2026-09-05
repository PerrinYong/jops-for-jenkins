# Architecture

## 产品边界

Jenkins Harness 不是 Jenkins 的第二套控制平面，也不是 MCP Server。它只补齐 Agent 使用 Jenkins 时最缺少的三层：

1. 可检索的、只包含非显然决策信息的知识；
2. 跨平台、结构化、可审计的确定性 CLI；
3. 将前两者包装为可复用 Skill 的薄层。

核心 CLI 不嵌入 LLM，不要求 Jenkins 安装伴随插件，不通过浏览器驱动页面。

## 接口优先级

```text
Remote API
  -> JCasC / Jenkinsfile 等声明式配置
  -> Job、Node 等对象的 config.xml
  -> Jenkins 官方 CLI
  -> 插件明确公开的 API
  -> 经过版本兼容测试的 Stapler endpoint
  -> curated Script Console Groovy（最后手段）
```

“页面能操作”只证明存在 HTTP 请求，不证明该请求是稳定公开 API。内部 endpoint 必须记录 Jenkins Core/Plugin 版本，并由契约测试覆盖。

## 模块

- `capabilities/`：已实现能力的机器可读事实源。
- `cmd/jops`：CLI 入口，不承载业务逻辑。
- `internal/jenkins`：HTTP、认证、crumb、URL 与响应边界。
- `internal/cli`：参数、输出和退出码。
- `skills/jenkins-ops`：Agent 决策说明，细节按需加载。
- `schemas/`：稳定输出与能力描述契约。

## 安全不变量

- URL endpoint 只能相对于配置的 Jenkins base path，不能逃逸到其他 host 或父路径。
- Basic Auth 从首个请求发出；不把 API Token 放进 CLI 参数。
- 禁止隐式跟随重定向，以便把 SSO/login HTML 与 API 响应区分开。
- API Token 正常情况下不需要 crumb；收到写请求 `403` 后才尝试获取 crumb，并保留 session cookie。
- `jops api` 是显式 escape hatch，其风险由 HTTP method 和目标 endpoint 决定，不能被当成默认的安全高层能力。
- Script Console 等同 Jenkins Controller 远程代码执行，未来只能进入 R4 通道。

## 输出约定

高层命令输出带 `schemaVersion` 与 `kind` 的 JSON。原始 `jops api` 默认保留响应 body，便于组合；HTTP 非 2xx 返回非零退出码。Secret、crumb、cookie 和 Authorization 不进入输出。功能发现用 `available`、`absent`、`inaccessible` 或 `unknown` 保留无法访问与不存在之间的区别。
