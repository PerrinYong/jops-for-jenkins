# 仓库协作约定

[English](AGENTS.md) | 简体中文

**JOps for Jenkins** 是面向 AI Agent 的 Jenkins 工程与运维工具包。产品简称 **JOps**，仓库与 Skill 使用 `jops-for-jenkins`，命令行程序使用 `jops`。

## 1. 使用本仓库操作 Jenkins

- 执行具体 Jenkins 查询、构建、排障或配置任务时，统一从根 [`SKILL.md`](SKILL.zh-CN.md) 与 [`docs/agent-playbook.zh-CN.md`](docs/agent-playbook.zh-CN.md) 按行进入；已知目标 Job 或构建号时跳过全量盘点。
- Windows 优先通过 `tools/invoke-jops.ps1 -- <command>` 复用 DPAPI 保护的 `PSCredential`，每次重新认证。优先配置 `TokenCredentialPath`，保留已授权密码方式，不自动降级，不为每个 Agent 单独创建 Token。跨平台用 `go run ./tools/jops <command>` 和 `--token-file` 或 `JENKINS_TOKEN`。精确退出码 `0..4` 使用启动器或编译后的程序。选项放在位置参数前。见[认证指南](docs/authentication.zh-CN.md)。
- 默认只读。任何 `--apply` 写入、触发未知副作用的 Job、凭据变更、插件安装、重启、删除或 Script Console 执行，均须在执行前向人工说明确切目标与影响并获得明确确认。
- Secret 只从环境变量、标准输入或本机受保护文件读取；严禁要求用户在聊天对话中粘贴密码或 Token，严禁将秘密写入命令行参数、日志、diff、计划、fixture 或测试快照。
- 等待超时（退出码 `4`）或 `run find` 可见窗口无匹配时，先核对 `ticket.json` 与 `queue list`，严禁盲目重发触发请求；不得仅凭 `SUCCESS` 认定交付完成，须核实源码 SHA、制品校验值与截断标记。

## 2. 跨仓库接入边界

- 具体业务项目的参数含义、节点清单、公司内网地址、真实主机路径、项目 Credential ID、制品格式和发布策略归项目仓库或组织基础设施资料维护，不得写进 `jops-for-jenkins`。接入规范见 [`docs/project-integration.zh-CN.md`](docs/project-integration.zh-CN.md) 与 [`docs/architecture.zh-CN.md`](docs/architecture.zh-CN.md)。

## 3. 开发与维护本仓库

- 默认使用中文沟通；代码、命令、日志与 Jenkins 术语保持英文。
- 项目目标是让 Agent 通过稳定 API 和确定性工具操作 Jenkins，不以 MCP 或浏览器自动化为前提。优先把跨项目重复操作做成短命令，默认只返回足够做下一步决策的证据，同时保留完整查询和深入配置入口。
- 新能力优先级：官方 Remote API > JCasC > Jenkinsfile > `config.xml` > 官方 CLI > 已记录的插件公开 API > 受审阅参数化 Groovy；不得把页面内部 Stapler endpoint 当作稳定 API。
- 根 [SKILL.md](SKILL.zh-CN.md) 是唯一技能源。通过 [分发流程](docs/distribution.zh-CN.md) 从同一批受控输入生成 CLI、独立 Skill 和 Codex Plugin。禁止维护技能副本、重复命令清单或随包分发本机配置。
- 文档只保留一个事实来源：`README` 负责项目概览与接入导航，详细决策写入对应 `docs/` 主题文档，验收事实写入 [`docs/acceptance.zh-CN.md`](docs/acceptance.zh-CN.md)。同步维护英文 `name.md` 与中文 `name.zh-CN.md`，双向切换，站内文档链接优先指向同语言版本。
- 保持工具输出可被程序解析；新增或修改输出字段时同步更新 [`tests/contracts/workflows.schema.json`](tests/contracts/workflows.schema.json) 与相关测试。
- 修改 Go 代码后至少运行 `gofmt -w ./tools/jops`、`go test ./...`、`go vet ./...` 和 `go build -o .local/build/jops ./tools/jops`（编译仅用于代码校验，不作为用户使用前置步骤）。
