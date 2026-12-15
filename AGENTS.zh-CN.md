# 仓库协作约定

[English](AGENTS.md) | 简体中文

- 默认使用中文沟通；代码、命令、日志与 Jenkins 术语保持英文。
- 项目目标是让 Agent 通过稳定 API 和确定性工具操作 Jenkins，不以 MCP 或浏览器自动化为前提。
- 优先把跨项目重复操作做成短命令，默认只返回足够做下一步决策的证据，保留完整查询和深入配置入口。项目的参数含义、节点清单、制品格式和发布策略留在项目或组织侧。详见 [工具边界](docs/architecture.zh-CN.md)。
- 新能力优先级：官方 Remote API / JCasC / Jenkinsfile / `config.xml` / 官方 CLI / 已记录的插件 API / curated Groovy。不得把 UI 内部 Stapler endpoint 当作稳定 API。
- 默认只读。任何 Jenkins 外部写入、触发未知副作用的 Job、凭据变更、插件安装、重启、删除或 Script Console 执行，均需在执行前获得明确确认。
- Secret 只从环境变量、标准输入或受保护文件读取；不得进入参数、日志、diff、fixture 或测试快照。
- Jenkins 认证以 `docs/authentication.md` 为事实源。Windows 本机默认通过 `tools/invoke-jops.ps1` 复用 DPAPI 保护的共享 `PSCredential`，每次操作重新认证；不得默认要求或为每个 Agent 创建 API Token。无法使用启动器时使用通用 `JENKINS_AUTH_SECRET` / `--auth-secret-file`，Token 仅是 Controller 可接受的一种秘密类型。
- 根 `SKILL.md` 是唯一能力入口：按场景路由 `docs/`、`tools/`、`examples/` 和 `tests/`。不要新增 `skills/` 包装、重复能力清单或打包分发结构。
- 文档只保留一个事实来源；README 负责项目导航，详细决策写入对应主题文档，验收事实写入 `docs/acceptance.md`。 同步维护英文 `name.md` 与中文 `name.zh-CN.md`，双向切换，站内文档链接优先指向同语言版本。
- 保持工具输出可被程序解析；新增或修改输出字段时同步更新 `tests/contracts/workflows.schema.json` 与相关测试。
- 工具默认通过 `tools/invoke-jops.ps1 -- <command>` 调用，跨平台时从源码运行 `go run ./tools/jops`。修改 Go 代码后至少运行 `gofmt -w ./tools/jops`、`go test ./...`、`go vet ./...` 和 `go build -o .local/build/jops ./tools/jops`；build 仅用于验证，不是使用或分发前置步骤。
