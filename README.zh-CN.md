# Jenkins Harness — 面向 AI Agent 与终端工程师的确定性 Jenkins 运维工具（Go CLI + Agent Skill）

[English](README.md) | 简体中文

[![Validate](https://github.com/PerrinYong/jenkins-harness/actions/workflows/ci.yml/badge.svg)](https://github.com/PerrinYong/jenkins-harness/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/PerrinYong/jenkins-harness)](https://github.com/PerrinYong/jenkins-harness/releases)
[![Go 1.24+](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![Agent Skill](https://img.shields.io/badge/Agent_Skill-SKILL.md-6E56CF)](SKILL.zh-CN.md)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

**Jenkins Harness** 将易出错、异步且带副作用的 Jenkins 配置、构建与排障操作，收敛为 **可恢复、可校验、机器输出受 JSON Schema 约束的确定性状态转换**，同时服务于终端工程师与 AI 编程智能体（`Claude Code`、`OpenCode`、`Codex`）。

仓库由零外部运行时依赖的 Go 命令行工具 `jops`、根级统一能力路由 [`SKILL.md`](SKILL.zh-CN.md) 以及经过实测校核的维护手册 `docs/` 组成——**不依赖脆弱的浏览器自动化、不默认开放高风险 Groovy Script Console、也不要求常驻后台守护进程**：

`了解现状 (Discover) -> 定位配置所有者 -> 导出或最小修改 -> 生成带 SHA 漂移检查的 Plan -> 人工审阅确认 -> 带快照 Apply -> 写后回读 XML 校验 -> 触发 / 可恢复监听 / 有界失败诊断`

---

## 为什么需要 Jenkins Harness？（解决 4 类真实生产故障）

让 AI Agent 直接裸调 `curl`、拼接 `config.xml` 或通过无状态包装器操作真实 Jenkins Controller，极易触发以下四类严重问题：

| 真实 Jenkins 运维痛点 | 裸调 API / 普通脚本的典型翻车方式 | `jops` 的确定性契约 |
| --- | --- | --- |
| **1. 构建队列快速消失**（`JENKINS-31039`） | 任务开跑约 30 秒后 Queue URL 即返回 `404`；客户端极易丢失 `queue -> build` 映射，甚至危险地去猜 `lastBuild`。 | **触发前预留持久化 `ticket.json`** + `checkpoint` 断点恢复：Queue 过期后按 `queueId` 在有界构建历史中精确找回同一构建（无法唯一确认时显式返回 `ambiguous`，绝不猜测）。 |
| **2. 数百 MB 超大控制台日志** | `300MB+` 构建日志直接拉爆 SSE 连接与大模型上下文窗口，或只截前几 MB 漏掉真正位于尾部的编译报错。 | **按服务端字节游标有界分页读取**（`run diagnose --max-bytes 65536`），输出带显式截断标记与测试/阶段摘要的 `evidence.json` 诊断包。 |
| **3. 盲写覆盖与 `HTTP 200` 假成功** | 用模板直接覆盖已有 Job 会抹掉未知插件字段与触发器；Jenkins 写后自动补默认字段并返回 `200`，掩盖配置漂移。 | **`export -> SHA 绑定 plan -> 不覆盖快照 -> 确认后 apply -> 兼容 XML 1.1 的写后回读比对`**；服务端发生归一化差异时返回 `verification-required`，绝不仅凭 `2xx` 谎报成功。 |
| **4. 命令行参数泄露凭据** | 把密码或 API Token 直接写在命令行字面量中，导致密钥进入终端历史、进程列表与 Agent 对话日志。 | **零明文密钥参数设计**：仅接受 `--auth-secret-file`、受保护环境变量或可选的 Windows DPAPI 加密凭据启动器。 |

## 与现有 Jenkins 工具的生态边界对比

本项目不重复造“大而全的 Jenkins 管理 CLI”，而是在官方 Remote API 与 JCasC 之上补齐**面向自动化与 Agent 审阅的确定性状态机与安全护栏**：

| 工具 / 方案 | 核心优势 | 边界差异与本项目定位 |
| --- | --- | --- |
| **Jenkins 官方 CLI / Remote API** | 原生提供触发构建、流式日志与 `config.xml` 读写接口。 | 属底层传输原语；不包含跨进程持久化构建 Ticket、带 SHA 漂移拦截的 `plan/apply/verify` 闭环及有界 JSON 诊断包。 |
| **[`avivsinai/jenkins-cli` (`jk`)](https://github.com/avivsinai/jenkins-cli)** | 覆盖上下文、密钥链、Job、节点、凭据与插件的广谱管理 CLI。 | 本项目不复制广谱管理面，专注聚焦于 **配置变更前后的漂移校验、严格非 2xx 错误语义与有界失败证据提取**。 |
| **[`ysmaoui/jkit`](https://github.com/ysmaoui/jkit)** | 面向终端构建触发、等待与字节分页日志的轻量工具。 | 吸收了有界日志游标思路，并进一步扩展至 `config.xml` / JCasC 的 `plan -> apply -> read-back verify`、离线代理排障与严格输出 Schema。 |
| **Jenkins MCP Server 官方插件** | Controller 端原生托管的 MCP 协议插件（要求 `Jenkins 2.541.3+`）。 | 许多存量企业 LTS 实例无法随意加装新插件，且 MCP 仅提供协议暴露，仍缺少客户端侧的快照、漂移比对与有界诊断契约。 |

---

## 快速开始

### 方式一：预编译跨平台二进制或 Go 源码直接运行（Linux / macOS / Windows）

可直接在 **[Releases](https://github.com/PerrinYong/jenkins-harness/releases)** 下载 `linux`、`darwin`、`windows` 单文件可执行程序 `jops`，或在安装 **Go 1.24+** 的环境中零构建直接运行源码：

```bash
export JENKINS_URL="https://jenkins.example.com/jenkins"
export JENKINS_USER="automation-user"

# 从受保护文件读取 API Token 或账号密码，命令中不出现任何秘密字面量
go run ./tools/jops discover --auth-secret-file /path/to/jenkins-secret.txt
go run ./tools/jops node list --auth-secret-file /path/to/jenkins-secret.txt
go run ./tools/jops plugin inventory --auth-secret-file /path/to/jenkins-secret.txt
```

当内网 Jenkins 因系统代理劫持出现连接异常时，可先**纯离线诊断路由**（不发送任何网络请求），再按需显式直连：

```bash
go run ./tools/jops connection inspect --url http://jenkins.internal.example:8080
go run ./tools/jops discover --url http://jenkins.internal.example:8080 --no-proxy --auth-secret-file /path/to/jenkins-secret.txt
```

### 方式二：作为 AI Agent Skill 挂载（`Claude Code` / `OpenCode` / `Codex`）

将本仓库克隆或软链接至 Agent 的技能目录（如 `~/.claude/skills/jenkins-harness` 或 `~/.codex/skills/jenkins-harness`）。根目录 [`SKILL.md`](SKILL.zh-CN.md) 会按具体运维场景引导 Agent 先探测现状、输出只读 `plan.json` 供人类确认副作用，再执行变更并回读校验构建证据。

### 方式三：Windows 本机受保护凭据启动器（DPAPI `PSCredential` 可选增强）

在 Windows 工作站上，若多个本机 Agent 会话需复用已审批的共享运维凭据（无需为每个 Agent 单独签发 Token），可使用 `tools/invoke-jops.ps1` 读取 `Export-Clixml` 保存的 DPAPI 加密凭据（连接文件 `.local/jenkins-connection.psd1` 不入库）：

```powershell
@{
    JenkinsUrl     = 'https://jenkins.example.com/'
    CredentialPath = 'C:\private\jenkins-admin.credential.xml'
}
```

```powershell
tools/invoke-jops.ps1 -- discover --no-proxy
tools/invoke-jops.ps1 -- node inspect --no-proxy windows-native
```

企业自签 CA（`--ca-file`）、代理环境变量与跨平台凭据边界详见 [Jenkins 认证说明](docs/authentication.zh-CN.md)。

---

## 高频确定性闭环

[Agent 操作速查](docs/agent-playbook.zh-CN.md)

### 1. 创建或最小化修改 Job（`export -> plan -> apply`）

```bash
# 生成受约束的单分支 Pipeline-from-SCM 配置（仅引用 Jenkins Credential ID，不接触代码库私钥）
go run ./tools/jops job render-scm \
  --scm-url ssh://git@git.example.com/team/repository.git \
  --credentials-id team-git-ssh \
  --branch '*/main' \
  --script-path ci/Jenkinsfile \
  --recursive-submodules \
  --parent-credentials \
  --out desired.xml

# 修改已有 Job 时：先导出原始配置做最小修改，避免覆盖未知插件字段与触发器
go run ./tools/jops job export --sensitive-output --out current.xml team/app

# 生成绑定 Controller、Job 与原配置 SHA 的变更计划
go run ./tools/jops job plan --file desired.xml --out plan.json team/app

# 审阅 plan.json 确认无误后执行写入（自动保存不覆盖的修改前快照并执行写后回读校验）
go run ./tools/jops job apply --apply --file plan.json --snapshot before.xml
```

### 2. 查已有构建，或跟踪一次已授权的构建

```bash
# 只读。省略过滤条件可查看此 Job 的最新构建
go run ./tools/jops run find --param BRANCH=main team/app

# 获得授权后执行一次，每次使用新 ticket
go run ./tools/jops run trigger --apply --follow --out ticket.json --wait 20m --param BRANCH=main team/app

# 仅在等待中断后恢复原构建的跟踪
go run ./tools/jops run watch --changes-only --file ticket.json
```

`run find` 分开列出最新匹配记录和必要时可参考的较早成功记录。完整归档用 `run inspect team/app 42`，失败诊断用 `run diagnose --max-bytes 8192 team/app 42`。查询范围、断点和副作用见[操作手册](docs/operations.zh-CN.md)。

自动化使用 Windows 启动器或编译后的程序保留退出码。`go run` 将非零退出码统一返回为 1。

- `0` 请求完成。跟踪到终态时表示构建成功。
- `1` 请求或校验失败
- `2` 命令用法错误
- `3` 构建终态非 SUCCESS
- `4` 等待中断或超时，服务端可能仍在执行

---

## 目录与文档路由

```text
SKILL.md              唯一 Agent Skill 能力入口；按运维情景路由
docs/                 维护生命周期、HTTP API、认证、安全边界、生产节点实践与验收证据
tools/jops/           Jenkins 确定性操作 Go CLI 源码及单元/协议回归测试
examples/             可按实际环境改造的 JCasC 与 Jenkinsfile 样板
tests/e2e/            隔离 Loopback 真实 Jenkins LTS + 62 插件锁定验收套件
tests/contracts/      Draft 2020-12 JSON Schema 机器输出契约校验
```

### 文档索引

- [仓库协作约定](AGENTS.zh-CN.md) · [Agent 操作速查](docs/agent-playbook.zh-CN.md)
- [项目接入契约](docs/project-integration.zh-CN.md) · [维护生命周期](docs/maintenance.zh-CN.md) · [操作闭环](docs/operations.zh-CN.md)
- [Jenkins 认证](docs/authentication.zh-CN.md) · [HTTP API](docs/http-api.zh-CN.md) · [安全边界](docs/safety.zh-CN.md) · [多平台节点生产实践](docs/production-practices.zh-CN.md)
- [系统架构](docs/architecture.zh-CN.md) · [验收证据与边界](docs/acceptance.zh-CN.md) · [演进路线](docs/roadmap.zh-CN.md)

## 本地验证与诚实验收边界

```powershell
gofmt -w ./tools/jops
go test ./...
go vet ./...
python -m pip install jsonschema==4.26.0
python tests/validate_contracts.py

# 启动隔离的本机 Loopback 真实 Jenkins LTS 实例执行端到端验收（不触碰任何真实业务 Jenkins）
powershell -NoProfile -ExecutionPolicy Bypass -File tests/e2e/test-real-jenkins.ps1
powershell -NoProfile -ExecutionPolicy Bypass -File tests/e2e/test-real-jenkins.ps1 -WithPlugins
```

> **已验证范围与未验证边界（详见 [验收记录](docs/acceptance.zh-CN.md)）**：
> - **已完成真实隔离 Jenkins LTS 2.568.3 端到端验收**（Windows x64 + Temurin JRE 21 + `/jenkins/` 子路径 + JCasC + 62 个 SHA-256 锁定插件 + WebSocket 独立节点，共 516 条记录通过 JSON Schema 校验）以及三平台（Linux / macOS / Windows）Go 单元与并发竞态 CI 检查。
> - **明确尚未宣称生产级验证的场景**：Release 中的 Linux/macOS 二进制为交叉编译提供便捷命令行分发，尚未在真实 Linux/macOS 构建节点、企业级复杂 SSO/OIDC 网关、真实多分支私有仓库检出或高并发多写者环境下做生产成熟度承诺；SHA 检查非服务端原子锁，JCasC 相关命令仍标注为 `experimental`。

## 延伸工程阅读（`pystone.net` 同源实践系列）

本仓库与作者在 **[石心博客 · pystone.net](https://www.pystone.net/)** 上持续维护的 CI/CD 与 Jenkins 底层机制文章互为配套：

- [Agent 时代 CI 工具选型：原生多平台节点与 Agent API 约束下的 Woodpecker CI 与 Jenkins 对照](https://www.pystone.net/notes/agent-era-ci-tool-selection/)（[English](https://www.pystone.net/en/notes/agent-era-ci-tool-selection/)）
- [【Jenkins】底层架构和逻辑相关：Executor、并发工作区与 `@tmp` 控制文件机制](https://www.pystone.net/notes/jenkins-architecture-internals/)（[English](https://www.pystone.net/en/notes/jenkins-architecture-internals/)）
- [【Jenkins】脚本调用与退出码：跨 Pipeline、Batch、Shell 与 C# 进程的环境变量及错误传播](https://www.pystone.net/notes/jenkins-cross-language-integration/)（[English](https://www.pystone.net/en/notes/jenkins-cross-language-integration/)）

## 开源许可证

本项目采用 [Apache License 2.0 英文原文](LICENSE)。另附[中文参考译文](LICENSE.zh-CN.md)。
