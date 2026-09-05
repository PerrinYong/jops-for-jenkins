# Roadmap

路线按可验证价值排序，不按 Jenkins 页面数量排序。

## P0：已初始化

- Capability Registry 与 `jops capabilities`。
- 只依赖 Go 标准库的 Jenkins HTTP Client。
- API Token preemptive Basic Auth。
- 相对 URL 与 Jenkins reverse-proxy base path。
- 关闭自动重定向，识别 SSO/login 类响应。
- 写请求 `403` 后自适应 crumb + session cookie 重试。
- `jops discover` 与 `jops api`。
- 可复用 `jenkins-ops` Skill。

## P0：下一个里程碑

- Context 与 OS keychain；环境变量继续作为 CI fallback。
- 自定义 CA、proxy、timeout/retry/backoff。
- Job folder path 编码工具。
- Trigger -> Queue -> Build 状态机、progressive log、取消与超时。
- Failure Bundle：失败 stage、相关日志、测试报告、artifact 元数据。
- Jenkins LTS/Weekly 一次性容器契约测试。

## P1：配置变更引擎

- 统一 `inspect -> plan -> diff -> apply -> re-fetch -> verify -> rollback`。
- Expected SHA 防止并发覆盖。
- JCasC adapter：schema、export 脱敏、validate、reload、verify。
- Job adapter：优先 Jenkinsfile/JJB，必要时 `config.xml`。
- Node 与环境变量作用域模型。
- 跨平台 Node Doctor diagnostic pipeline。

## P2：受控高权限能力

- Plugin inventory 与 upgrade plan；默认不运行时安装。
- Credential metadata 与 stdin/file secret input；不提供 secret 读取。
- Curated Groovy catalog；每个脚本带权限、风险、输入输出 schema 和兼容版本。
- 可选 event daemon；只有存在真实协议用户后才考虑 MCP adapter。

## 研究与复用

1. `avivsinai/jenkins-cli` (`jk`)：运行时操作、结构化输出、context、日志和 artifact。
2. Jenkins Configuration as Code：全局确定性配置，不重写。
3. Jenkins Job Builder：外部 Job 定义编译与 `test/update` 工作流。

默认策略是组合、贡献上游或作为 adapter；只有许可证、维护状态或路线冲突被事实证明后才 fork。
