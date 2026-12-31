# JOps for Jenkins®

[English](README.md) | 简体中文

[![Validate](https://github.com/PerrinYong/jops-for-jenkins/actions/workflows/ci.yml/badge.svg)](https://github.com/PerrinYong/jops-for-jenkins/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/PerrinYong/jops-for-jenkins)](https://github.com/PerrinYong/jops-for-jenkins/releases)
[![Go 1.24+](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![Agent Skill](https://img.shields.io/badge/Agent_Skill-SKILL.md-6E56CF)](SKILL.zh-CN.md)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Jenkins.io Blog](https://img.shields.io/badge/jenkins.io%2Fblog-Guest_Post-D24939?logo=jenkins&logoColor=white)](https://www.jenkins.io/blog/2026/12/23/why-ai-agents-still-need-jenkins/)
[![HOL Guard](https://hol.org/api/registry/badges/plugin?slug=perrinyong%2Fjops-for-jenkins&metric=release&format=svg)](https://hol.org/registry/plugins/perrinyong%2Fjops-for-jenkins?utm_source=hol_marketplace&utm_medium=plugins_badge&utm_campaign=plugins&utm_content=perrinyong%2Fjops-for-jenkins&ref=plugin-author-2e7b0773)
[![GitHub Stars](https://img.shields.io/github/stars/PerrinYong/jops-for-jenkins?style=social)](https://github.com/PerrinYong/jops-for-jenkins/stargazers)

**面向 AI Agent 的 Jenkins CI/CD 工程 Skill。**

**JOps** 帮助 Agent 搭建和维护流水线、执行构建、定位故障、验证交付。在保证工程质量、授权边界和结果正确的前提下，尽量减少操作步骤、等待时间和模型 Token 消耗。Agent 按项目约定编写 Jenkinsfile 和构建脚本，`jops` 负责重复操作，默认返回下一步需要的证据。详见[设计原则](docs/architecture.zh-CN.md)和[研发路线图](docs/roadmap.zh-CN.md)。

- **Codex Plugin** 可[从 GitHub 安装](#通过-codex-安装)，也可使用[本地插件 ZIP](docs/distribution.zh-CN.md#本地安装-codex-插件)。两者都内置 Skill、文档和 `jops`。
- **Agent Skill** 通过 [SKILL.md](SKILL.zh-CN.md) 和 [操作速查](docs/agent-playbook.zh-CN.md) 帮助 Claude Code、Codex 和 OpenCode 等助手按任务选择最短操作路径。
- **`jops` CLI** 仅依赖 Go 标准库。工程师和自动化脚本都可以独立调用它，追踪排队回执、核对配置差异、下载并校验制品。
- **[工程指南](docs/project-integration.zh-CN.md)与[示例](examples/)** 覆盖节点环境、认证、流水线编排和故障恢复。复杂维护仍可使用 Jenkins Remote API、`config.xml`、JCasC 和官方 CLI。

常用操作无需浏览器自动化、MCP 服务或新增 Jenkins 插件。插件专属功能依赖实例已有的插件和权限。命令默认只读。修改配置或触发构建前，先确认目标和影响，再显式传入 `--apply`。

![JOps 最短路径构建跟踪与有界失败诊断实机输出](docs/assets/jops-terminal-follow-diagnose.png)

> **手头暂时没有待排查的 Jenkins 构建？** 不妨先给本仓库点个右上角 ⭐ **[Star 收藏备查](https://github.com/PerrinYong/jops-for-jenkins)**，也可以拿现有构建做一次[零写入的 60 秒只读试用](#60-秒只读试用与真实场景反馈共创-v020)并告诉我们哪里还不够顺手。设计背景见 [Jenkins 官方社区博客客座文章（`jenkins.io/blog`）](https://www.jenkins.io/blog/2026/12/23/why-ai-agents-still-need-jenkins/)。

---

## 通过 Codex 安装

先注册 GitHub 插件市场，再安装插件。

```sh
codex plugin marketplace add PerrinYong/jops-for-jenkins
codex plugin add jops-for-jenkins@jops
```

插件内置 Windows、macOS、Linux 的 x64 和 ARM64 版本，无需单独安装 CLI 或配置 PATH。打开新会话即可[描述你的任务](#对-agent-说什么)。操作 Jenkins 时使用[已授权的连接](docs/distribution.zh-CN.md#首次连接)。

在 macOS、Linux（含 WSL）上，Skill 用 `/bin/sh "<技能目录>/tools/invoke-jops.sh" -- doctor --offline` 自动选择本机程序。三种系统都支持[命名连接](docs/authentication.zh-CN.md)，只有可选的 DPAPI 凭据助手依赖 Windows。

更新时先刷新市场，再重新安装插件。Skill、文档和工具会同步更新，打开新会话即可使用。

```sh
codex plugin marketplace upgrade jops
codex plugin add jops-for-jenkins@jops
```

## Claude Code、OpenCode、GitHub Copilot CLI 和 Pi

在项目根目录**任选一条**。第一条安装到 Claude Code，第二条为 OpenCode、Copilot CLI 和 Pi 安装一份共享的项目 Skill。两条命令均从分发分支获取文档和六个平台的内置工具。

```sh
npx skills@1.11.0 add https://github.com/PerrinYong/jops-for-jenkins/tree/codex-plugin/skills/jops-for-jenkins -a claude-code
npx skills@1.11.0 add https://github.com/PerrinYong/jops-for-jenkins/tree/codex-plugin/skills/jops-for-jenkins -a opencode github-copilot pi
```

新开会话，直接问“帮我看看昨天为什么打包失败了，只排查”。[安装指南](docs/distribution.zh-CN.md#其他-agent)提供 Claude Code 原生市场、更新、离线 ZIP 和加载验证方法。同一会话只启用一份。


## Jenkins 需要安装哪些插件？

触发现有任务、跟踪队列、读取控制台和下载归档制品只用 Jenkins 核心接口。要从**交错的并行日志**中找到失败阶段和步骤独立日志，建议在 Controller 上启用 [Pipeline: REST API](https://plugins.jenkins.io/pipeline-rest-api/)。其他插件按需安装。

| 功能 | Controller 插件 ID | 缺少时怎么办 |
| --- | --- | --- |
| Pipeline 阶段、并行分支和步骤日志 | `pipeline-rest-api` | 先查控制台尾部和已有测试报告。读不到阶段不能说明没有失败步骤。 |
| JUnit 测试结果 | `junit` | 查控制台或归档报告。即使装了插件，构建也需要发布测试结果。 |
| 部署内联脚本或 SCM Pipeline 任务 | `workflow-job`、`workflow-cps`。Git SCM 还需要 `git` 和 `git-client` | 仍可离线生成 XML。补齐依赖后再应用计划。 |
| JCasC Schema 和配置校验 | `configuration-as-code` | 可在本地审阅 YAML，无法确认 Controller 是否接受。 |

Jenkinsfile 可能另有依赖，例如声明式流水线需要 `pipeline-model-definition`。JOps 只检查能从任务定义中识别的依赖，无法推断所有脚本步骤。

**0.2.0-rc.8 新增**插件依赖检测和[授权安装流程](docs/operations.zh-CN.md#缺少-jenkins-插件时)。先让 Agent 诊断指定构建。若 `sources.stages.plugin.state` 为 `absent`，可用 `jops plugin install pipeline-rest-api` 只读预览。

## 对 Agent 说什么

用你习惯的语言说清楚想得到什么结果，无需点名工具或照抄示例。Agent 会结合你的目标和项目实际的构建、交付方式，判断哪个环节适合用 JOps。下表展示几种可能的处理方式。

| 你可以这样说 | Agent 会做什么 | 你拿到什么 |
|---|---|---|
| 帮我搭建 CI/CD 系统。 | 查脚本、已有 CI、执行环境和交付对象。先确定最小可用方案，选用 Jenkins 时先打通不发布的构建。 | [接入方案](docs/project-integration.zh-CN.md)、适用的脚本或 Jenkinsfile、复现命令和验收清单 |
| 帮我看看昨天为什么打包失败了。 | 找到实际打包入口。若由 Jenkins 打包，按项目时区锁定构建，对比同类成功记录。 | [失败步骤与证据](docs/agent-playbook.zh-CN.md)、修复建议和复验方法。只查不重跑 |
| 把 Windows 包扩到 macOS，先给方案。 | 对照两端工具链、节点和签名条件，设计同一提交的并行构建。 | 阶段依赖、隔离条件和各平台验收清单 |
| 这个包能发吗？ | 查实际提交、测试、制品摘要和发布回执。 | 可核验证据、阻塞项和未知项。不会直接发布 |

**同一句“帮我打个包”有不同做法。** 原型只想试运行，就走本地脚本。测试同学要拿指定版本，而团队已有 Jenkins 任务，就优先用 JOps 找可复用的包，必要时经确认再构建。其他平台负责的任务沿用原平台。

如果无法区分两个候选，Agent 只需问“要本地试跑，还是交给测试同学的签名包？”用户无需判断该调用哪个工具。

## 常见使用场景与命令示例

单页速查见[操作速查](docs/agent-playbook.zh-CN.md)。示例使用包内 `jops`，Windows DPAPI 用户可用 `tools/invoke-jops.ps1 --`。

### 三步构建与交付

先[配置 API Token](docs/authentication.zh-CN.md)。按项目替换参数和节点。检查预检结果。仅在确认需要新构建且已授权时执行第二条。已知构建号可直接执行第三条，把 42 换成实际编号。

```sh
jops run preflight --node worker --param BRANCH=main team/app
jops run trigger --apply --follow --progress stages --out ticket.json --param BRANCH=main team/app
jops run report --match '*manifest*.json' --dir evidence-42 team/app 42
```

### 1. 按分支或版本参数查找已有构建与制品（避免盲目重跑）

在重跑流水线或发版前，用一条只读命令同时查清：任务是否在排队、是否有正在运行的构建、同参数最新一次结果，以及上一次成功构建的制品链接：

```bash
# 在最近 25 次构建中按非机密参数精确匹配
jops run find --param BRANCH=main --param VERSION=1.2.0 team/app

# 省略 --param 可查看该 Job 最新构建、排队状态、运行中编号与已注册参数名
jops run find team/app
```

如果最新匹配记录失败或尚未跑完，`run find` 会同时单列出窗口内较早的同参数成功记录（`previousSuccess`）及最多 5 条归档链接，方便直接比对或回溯。

### 2. 触发构建、低噪跟踪与断线恢复（绕开队列 30 秒 404）

Jenkins 的队列项在任务开跑约 30 秒后就会变成 `404`（`JENKINS-31039`）；而让 AI 盯着一个跑 20 分钟的任务每两秒刷一行状态，又会把上下文迅速塞满。`run trigger` 会在发请求前先在本地预留 `ticket.json`，拿到 `queueId` 立即落盘；配合 `--follow` **只在状态真正变化时才向标准输出打印记录**：

```bash
# 确认副作用后触发构建，并以精简状态变化模式跟踪结果
jops run trigger --apply --follow --progress stages --out ticket.json --wait 20m --param BRANCH=main team/app

# 可选：标准输出保持精简，同时把每次完整轮询落盘到 checkpoint 文件备查
jops run trigger --apply --follow --progress stages --out ticket.json --checkpoint events.jsonl --wait 20m --param BRANCH=main team/app

# 若终端断开或等待超时，凭原 ticket 继续追踪同一次构建（绝不盲目重发）
jops run watch --progress stages --file ticket.json
```

在隔离真实 Jenkins LTS 的端到端测试中，`--follow` 将一次受控失败构建的标准输出从 63 条轮询记录（`17,839` 字节）压缩到了 5 条状态变化记录（`1,685` 字节），送入模型上下文的 JSONL 体积减少约 **90%**。

### 3. 从数百 MB 控制台日志中按字节预算提取失败证据

C++、Unity、Unreal 或大型多模块仓库一次构建打出 `100MB~300MB+` 日志并不罕见。全量拉取容易断流或撑爆大模型上下文，只截开头几 MB 又会漏掉真正位于尾部的链接或签名报错：

```bash
# 查看失败步骤、独立日志、JUnit 结果和控制台尾部，日志预算共 8 KiB
jops run diagnose --max-bytes 8192 team/app 42

# 查看指定构建号的完整归档制品列表与运行元数据
jops run inspect team/app 42

# 需要翻查更多日志时，按服务端精确字节偏移量分页读取
jops run log --start 0 --max-bytes 65536 team/app 42
```

所有限额读取都会显式标注是否发生截断（`truncated: true`）以及下一段字节游标，不会把半截日志伪装成完整结果。

### 4. 新建或修改 Job 配置（保留未知插件字段，写后回读校验）

把手工编写或 AI 生成的 `config.xml` 直接 POST 到存量 Job 上，很容易抹掉原有的未知插件字段和触发器；Jenkins 服务端还会自动补默认字段并返回 `HTTP 200`，造成“接口返回成功、配置其实已丢”的假象。`jops` 将新建与存量修改分开，并在写入后回读校验服务端实际保存的 XML：

```bash
# 场景 A：新建单分支 Pipeline-from-SCM 任务（只引用 Jenkins Credential ID，绝不写入代码库私钥）
jops job render-scm \
  --scm-url ssh://git@git.example.com/team/repository.git \
  --credentials-id team-git-ssh \
  --branch '*/main' \
  --script-path ci/Jenkinsfile \
  --recursive-submodules \
  --parent-credentials \
  --out desired.xml

jops job plan --create --file desired.xml --out plan.json team/new-service
jops job apply --apply --file plan.json
```

```bash
# 场景 B：修改存量 Job，完整保留未建模的插件配置与触发器
jops job export --sensitive-output --out current.xml team/app
# 对副本 desired.xml 做最小修改后，生成绑定原配置 SHA 的字段级差异计划（敏感值自动脱敏）
jops job diff current.xml desired.xml
jops job plan --file desired.xml --out plan.json team/app

# 人工确认 plan.json 后写入：拦截并发漂移、自动保存修改前快照，并回读比对 XML
jops job apply --apply --file plan.json --snapshot before.xml
```

当 Jenkins 写后自动补充了默认字段或发生归一化差异时，`job apply` 会如实返回 `verification-required` 和写后真实摘要，而不是只看 `200` 就报告一致。

### 5. 排查内网代理 502、阻塞队列、离线节点与 JCasC 配置

新增节点或排查官方 CLI 故障，见[节点登记](docs/node-registration.zh-CN.md)。日常构建与节点检查走 Remote API，JOps 客户端不需要 Java。

```bash
# 纯离线检查本机 HTTP_PROXY / HTTPS_PROXY 是否错误接管了内网 Jenkins 地址（不发任何网络包）
jops connection inspect --url http://jenkins.internal.example:8080

# 本次调用显式直连内网实例，不改动系统全局代理环境变量
jops discover --url http://jenkins.internal.example:8080 --no-proxy

# 排查任务卡在队列的原因，或检查指定构建节点的在线状态与执行槽
jops queue list
jops node doctor --all
jops node inspect windows-builder-01

# 在不触发重载的前提下，对照当前已装插件校验 JCasC YAML（experimental）
jops jcasc check --file examples/controller-node.yaml
```

---

## 为什么不直接裸调 `curl`、点网页或开 Script Console？

把存量生产 Jenkins 直接交给脚本或 AI Agent 操作时，最容易在以下四个地方翻车：

| 常见故障场景 | 裸调 API / 普通脚本容易出的问题 | `jops` 的处理方式 |
| --- | --- | --- |
| **队列项 30 秒消失（`JENKINS-31039`）** | 构建启动约 30 秒后 Queue URL 即返回 `404`；脚本丢掉关联后去猜 `lastBuild`，在共用 Job 上极易盯错别人的构建。 | 发请求前先落盘 `ticket.json`，Queue `404` 后按同 Job 最近构建的 `queueId` 精确找回；无法唯一确认时返回 `ambiguous`，绝不猜测。 |
| **并行构建日志交错** | 一个分支已经报错，其他分支还在刷屏。 | [`run diagnose`](docs/operations.zh-CN.md#并行构建失败) 直接读取失败步骤的独立日志。Jenkins 提供分支关联时，一并返回分支名。 |
| **数百 MB 超大构建日志** | `300MB+` 控制台输出拉爆连接或塞满模型上下文；只读前几 MB 又会漏掉真正位于尾部的报错。 | 按服务端字节游标分页读取（`--max-bytes`），安全探测日志尾部，输出带明确截断标记的结构化 JSON。 |
| **`config.xml` 盲写丢配置与 `XML 1.1`** | 模板覆盖会抹掉老插件字段且接口照样返回 `200`；Jenkins XStream 还会输出 `XML 1.1` 声明导致 Go 标准 `encoding/xml` 直接报错。 | 兼容 XStream `XML 1.1`，导出保留未知字段，写入前核对原配置 SHA 并留存快照，写后重新拉取 XML 核验。 |
| **命令行泄密与内网代理 `502`** | 命令行直接传 Token 会留在终端历史、进程参数和聊天记录里；开发机挂代理访问私网 Jenkins 常报超时或 `502`。 | 拒绝任何明文密码参数（仅从受保护文件、环境变量或 Windows DPAPI 凭据读取），响应脱敏，并提供离线代理路由检查。 |

---

## 快速开始

[选择 ZIP](docs/distribution.zh-CN.md) 时，脚本用户选 **CLI**，已有技能目录选 **Skill**，本地安装 Codex 插件选 **Plugin**。三种包内置相同的可执行文件，先执行 `jops doctor --offline`。只有从源码编译需要 Go。

### 1. 可选的源码接入

`jops` 仅使用 Go 1.24+ 标准库，没有任何第三方 Go 依赖或后台常驻服务。

**跨平台源码运行或本地编译：**

```bash
git clone https://github.com/PerrinYong/jops-for-jenkins.git
cd jops-for-jenkins

export JENKINS_URL="https://jenkins.example.com/jenkins"
export JENKINS_USER="ci-operator"

# 优先从受保护文件读取 API Token，命令行不出现任何明文密钥
go run ./tools/jops discover --token-file ~/.secrets/jenkins-token.txt

# 自动化脚本需要区分具体非零退出码（0..4）时，可编译单文件可执行程序
go build -o jops ./tools/jops
./jops run find --token-file ~/.secrets/jenkins-token.txt team/app
```

> 下载前确认目标版本包含需要的 ZIP 和 SHA256SUMS。历史版本的制品清单可能不同。

**Windows 本机共享 DPAPI 凭据启动器（`tools/invoke-jops.ps1`）：**

将 `jenkins-connection.psd1` 放在 `%APPDATA%\JOps`，指向通过 `Export-Clixml` 私下保存的 DPAPI 凭据。

```powershell
@{
    JenkinsUrl     = 'https://jenkins.example.com/'
    TokenCredentialPath = 'C:\private\jenkins-token.credential.xml'
}
```

```powershell
./tools/invoke-jops.ps1 -- discover --no-proxy
./tools/invoke-jops.ps1 -- run find --no-proxy team/app
```

企业自签 CA（`--ca-file`）、`JENKINS_TOKEN` 与代理环境变量说明详见 **[Jenkins 认证](docs/authentication.zh-CN.md)**。

#### 退出码约定（供脚本与 Agent 判断分支）

自动化可直接使用本机二进制、macOS/Linux 的 `/bin/sh tools/invoke-jops.sh -- <参数>` 或 Windows DPAPI 的 `tools/invoke-jops.ps1`。三者均保留 CLI 退出码。`go run` 会把非零退出码折叠为 `1`。

| 退出码 | 含义 |
| --- | --- |
| `0` | 请求成功（若使用了 `--follow` / `watch`，表示构建以 `SUCCESS` 结束）。 |
| `1` | HTTP 请求、认证失败或写后校验未通过。 |
| `2` | 命令参数用法错误，或写操作缺少必需的 `--apply` 确认。 |
| `3` | 跟踪的构建已结束，但终态不是 `SUCCESS`（如 `FAILURE`、`ABORTED`、`UNSTABLE`）。 |
| `4` | 客户端等待超时或被中断；Jenkins 服务端构建可能仍在继续运行。 |

### 2. 一句话交给你的 AI 编程助手接入（`Claude Code` / `Codex` / `OpenCode`）

安装 Plugin 或独立 Skill 后，可以这样告诉 Agent。

```text
看一下这个项目怎么出测试包，检查现有流水线能不能跑。只读，不要触发。缺少连接时告诉我在本机准备什么，不在聊天中索取秘密。
```

---

## 与其他 Jenkins 工具怎么配合或取舍

JOps 重点支持配置漂移检查、断线后的构建跟踪和按需提取失败证据。下表说明这些能力如何与现有工具配合。

| 工具 / 方案 | 擅长场景 | 与 JOps 的配合方式 |
| --- | --- | --- |
| **Jenkins 官方 CLI / Remote API** | 每台 Jenkins 自带的底层接口，支持触发构建、流式日志与 `config.xml` 读写。 | `jops` 直接构建在这些官方接口之上，补齐了本地 `queueId` 恢复凭据、带 SHA 检查的 `plan/apply`、`XML 1.1` 兼容与有界 JSON 输出。 |
| **[`avivsinai/jenkins-cli` (`jk`)](https://github.com/avivsinai/jenkins-cli)** | 类似 `gh` 的全功能管理 CLI，覆盖多上下文、系统密钥链、凭据、节点与插件管理。 | 需要广谱管理命令时可直接用 `jk`；需要严控 `export -> plan -> snapshot -> verify` 配置改动与低 Token 消耗的 Agent 操作规范时用本项目。 |
| **[`ysmaoui/jkit`](https://github.com/ysmaoui/jkit)** | 面向终端的轻量构建触发、等待与阶段日志分页工具。 | 本项目吸收了其字节游标分页思路，并进一步覆盖了 `config.xml` / JCasC 校验、按参数查重（`run find`）、离线代理诊断与 JSON Schema 输出契约。 |
| **Jenkins MCP Server 官方插件** | 运行在现代 Jenkins Controller 内部的官方 MCP 协议服务端（需 `2.541.3+`）。 | 许多企业的存量 LTS 实例不允许随便加装新插件；且 MCP 仅负责暴露调用协议，客户端侧的快照、漂移拦截和日志预算仍需工具层兜底。 |

---

## AI Agent 接入与执行契约（供 AI 直接读取）

当用户将本仓库链接或目录路径交给 `Claude Code`、`Codex`、`OpenCode` 等智能体时，请严格按以下契约执行：

1. 按[安装指南](docs/distribution.zh-CN.md)选择一种入口。先执行 `doctor --offline`，再用 `doctor --profile NAME JOB` 检查指定连接。API Token 只通过受保护文件或 Windows DPAPI 使用，不在聊天中传递。
2. **省上下文路由规则**：接入完成后**停止反复通读 `README`**。执行具体 Jenkins 任务时直接从根目录 **[`SKILL.md`](SKILL.zh-CN.md)** 与 **[`docs/agent-playbook.zh-CN.md`](docs/agent-playbook.zh-CN.md)** 按行命中指令；配合业务项目仓库操作时，同时读取业务仓自身的 `AGENTS.md`、`Jenkinsfile` 及本仓 **[`docs/project-integration.zh-CN.md`](docs/project-integration.zh-CN.md)**；修改本仓库源码或文档时遵守 **[`AGENTS.zh-CN.md`](AGENTS.zh-CN.md)**。
3. **默认只读与人工确认门禁**：所有操作默认只读。执行任何 `--apply`（触发构建、写入配置、非只读 `api` 请求）前，必须先向用户列明目标 Controller、Job、参数及外部副作用（上传、打标、发布），获得明确确认后方可执行。
4. **精准直查与退出码保真**：命令行选项必须置于位置参数（如 `<job>`）之前。已知 Job 或构建号时直接调用 `run find`、`run inspect` 或 `run diagnose --max-bytes 8192`，跳过全量 `discover` 盘点。需按退出码 `0..4` 判断分支时，使用 `tools/invoke-jops.ps1 -- <args>`（Windows）或本地编译二进制 `go build -o .local/build/jops ./tools/jops`（`go run` 会将所有非零退出码折叠为 `1`）。
5. **禁止盲目重发与交付核验**：遇到退出码 `4`（等待超时/中断）、网络异常或 `run find` 返回 `latest=null` 时，必须先核对现有 `ticket.json` 与 `queue list`，严禁盲目重发触发请求。不得仅凭 `SUCCESS` 推断交付成功，须按项目契约核对源码 SHA、制品哈希、外部回执及输出截断标记 `truncated`。

---

## 仓库结构与运维手册导航

```text
SKILL.md              唯一技能源
packaging/            插件和本地插件目录元数据
tools/package.py      生成 CLI、Skill 和 Plugin
docs/                 分主题运维手册（操作速查、Job/构建闭环、认证、多平台节点、安全与验收记录）
tools/jops/           零外部依赖的 Go CLI 源码及单元、协议回归测试
tools/invoke-jops.ps1 保留精确退出码的 Windows DPAPI 共享凭据启动器
tools/invoke-jops.sh  macOS 和 Linux 启动器，支持源码和内置工具
examples/             可按实际环境改造的 JCasC 节点配置与 Jenkinsfile 样板
tests/e2e/            一次性隔离本机 Jenkins LTS + 62 个 SHA-256 锁定插件的端到端验收套件
tests/contracts/      校验 CLI 机器可读输出的 Draft 2020-12 JSON Schema
```

### 文档索引

- **上手必读：** [仓库协作约定（`AGENTS.zh-CN.md`）](AGENTS.zh-CN.md) · [Jenkins 操作速查](docs/agent-playbook.zh-CN.md) · [Job 与构建操作手册](docs/operations.zh-CN.md)
- **项目与节点运维：** [项目接入契约](docs/project-integration.zh-CN.md) · [维护生命周期](docs/maintenance.zh-CN.md) · [多平台静态节点生产实践](docs/production-practices.zh-CN.md)
- **认证、接口与安全：** [Jenkins 认证](docs/authentication.zh-CN.md) · [HTTP API 与稳定性分层](docs/http-api.zh-CN.md) · [安全边界](docs/safety.zh-CN.md)
- **设计与验收证据：** [系统架构](docs/architecture.zh-CN.md) · [验收记录与边界](docs/acceptance.zh-CN.md) · [路线图](docs/roadmap.zh-CN.md)

---

## 测试验证与当前适用边界

每次代码推送都会在 Linux、macOS、Windows 上运行 Go 单元测试（含 Linux `-race` 并发检查与 JSON Schema 校验），并在 Windows Action 环境拉起**隔离的真实 Jenkins LTS 实例**跑完核心与 62 插件两套端到端验收：

```powershell
gofmt -w ./tools/jops
go test ./...
go vet ./...
go build -o .local/build/jops ./tools/jops

python -m pip install jsonschema==4.26.0
python tests/validate_contracts.py

# 在本机随机 Loopback 端口拉起一次性隔离 Jenkins LTS 实例测试（使用临时凭据，不触碰任何业务 Jenkins）
powershell -NoProfile -ExecutionPolicy Bypass -File tests/e2e/test-real-jenkins.ps1
powershell -NoProfile -ExecutionPolicy Bypass -File tests/e2e/test-real-jenkins.ps1 -WithPlugins
```

**已验证范围与尚未宣称的边界（完整记录见 [`docs/acceptance.zh-CN.md`](docs/acceptance.zh-CN.md)）：**

- **已实测验证：** Windows x64 上的隔离真实 Jenkins LTS `2.568.3`（Temurin JRE 21、`/jenkins/` 子路径、JCasC 挂载 62 个 SHA-256 锁定插件、独立 WebSocket 构建节点、参数查重、精简 `--follow` 跟踪、`config.xml` 漂移拦截与恢复，全部输出通过 Draft 2020-12 JSON Schema 校验），以及三平台 Go 单元与协议回归测试。
- **尚未做生产级验证：** 真实 Linux / macOS 构建节点、企业复杂 SSO/OIDC 前置登录网关、真实私有仓库 Multibranch 检出，以及多写者并发锁（客户端 SHA 核对用于防止误覆盖，并非服务端原子事务锁）；`jcasc` 相关命令仍标为 `experimental`。

---

## 延伸阅读（`perrinyong.com` 设计长文与生产实践系列）

本仓库的设计思路与 CI/CD、Jenkins 底层机制配套笔记发布在 **[石心博客 · perrinyong.com](https://perrinyong.com/)**：

- [为什么编程 Agent 仍需要 Jenkins：构建 JOps for Jenkins](https://perrinyong.com/notes/why-coding-agents-still-need-jenkins/)（[English](https://perrinyong.com/en/notes/why-coding-agents-still-need-jenkins/) · [Jenkins 官方博客客座文章](https://www.jenkins.io/blog/2026/12/23/why-ai-agents-still-need-jenkins/) · [HOL 社区博客](https://hol.org/blog/why-coding-agents-still-need-jenkins-building-jops-for-jenkins)）
- [我是怎样构建 JOps for Jenkins 的](https://perrinyong.com/notes/building-jops-for-jenkins/)（[English](https://perrinyong.com/en/notes/building-jops-for-jenkins/)）
- [AI Agent 已经可以执行构建了，为什么还需要 Jenkins？——谈谈 JOps for Jenkins 的设计](https://perrinyong.com/notes/jenkins-build-identity-blog/)（[English](https://perrinyong.com/en/notes/jenkins-build-identity-blog/)）
- [不装插件、不用点网页：用 JOps for Jenkins 让 AI Agent 安全接手日常 Jenkins 构建与排障](https://perrinyong.com/notes/jops-for-jenkins-cli-and-agent-skill-guide/)（[English](https://perrinyong.com/en/notes/jops-for-jenkins-cli-and-agent-skill-guide/)）
- [Agent 时代 CI 工具选型：原生多平台节点与 Agent API 约束下的 Woodpecker CI 与 Jenkins 对照](https://perrinyong.com/notes/agent-era-ci-tool-selection/)（[English](https://perrinyong.com/en/notes/agent-era-ci-tool-selection/)）
- [【Jenkins】底层架构和逻辑相关：Executor、并发工作区与 `@tmp` 控制文件机制](https://perrinyong.com/notes/jenkins-architecture-internals/)（[English](https://perrinyong.com/en/notes/jenkins-architecture-internals/)）
- [【Jenkins】脚本调用与退出码：跨 Pipeline、Batch、Shell 与 C# 进程的环境变量及错误传播](https://perrinyong.com/notes/jenkins-cross-language-integration/)（[English](https://perrinyong.com/en/notes/jenkins-cross-language-integration/)）

- **相关精选目录**：已收录于 [Awesome CLI for Agents](https://github.com/PerrinYong/awesome-cli-for-agents)（[在线标签筛选目录](https://perrinyong.github.io/awesome-cli-for-agents/)），汇集 90+ 款专为 AI 编程 Agent 筛选的 `--json`、非交互与低 Token 命令行及无头工具。

## 60 秒只读试用与真实场景反馈（共创 `v0.2.0`）

JOps 的迭代直接来自真实 Jenkins 环境下的试用反馈：例如 [`community.jenkins.io`](https://community.jenkins.io/t/jops-for-jenkins-an-agent-skill-and-zero-dependency-go-cli-for-building-and-operating-jenkins-ci-cd-with-coding-agents/38036) 上的使用者反馈直接推动了 `v0.2.0-rc.7` 的并行分支独立步骤日志提取，以及 `v0.2.0-rc.8` 对 `pipeline-rest-api` 插件缺失与接口不可达的显式区分诊断。

无需在 Jenkins 服务端安装任何插件，也**不会产生任何写操作或触发构建**（不传 `--apply` 时全程严格只读），即可在现有任务上花 1 分钟验证效果：

1. 安装 [Codex 插件](#通过-codex-安装)、[项目级 Skill](#claude-codeopencodegithub-copilot-cli-和-pi) 或[独立 CLI](#快速开始)；
2. 对你的编程 Agent 说：*“帮我看看 `<任务名>` 最近一次失败的原因，只读排查，不要重跑或改配置。”*（或直接运行 `jops run diagnose --max-bytes 8192 <job> <build>`）；
3. 欢迎把试用中的卡点或需求告诉我们，尤其是以下三类真实场景：
   - **Agent 理解偏差**：Agent 在哪一步仍然猜错了前提、绕了远路或需要人工额外提示？
   - **企业网络与权限边界**：反向代理、非根子路径、SSO/OIDC 网关或受限账号 `403` 权限下的表现；
   - **复杂流水线形态**：多仓库检出（`Multi-SCM`）、全局 Shared Library、大规模并行/矩阵构建，或你希望封装的高频 CI/CD 流程。

👉 **[提交 30 秒试用反馈单](https://github.com/PerrinYong/jops-for-jenkins/issues/new?template=01-trial-feedback.yml)** · **[提出 CI/CD 场景或功能需求](https://github.com/PerrinYong/jops-for-jenkins/issues/new?template=02-workflow-request.yml)** · **[参与 GitHub Discussions 交流](https://github.com/PerrinYong/jops-for-jenkins/discussions)**

如果 JOps 帮你节省了排障时间或模型 Token，也欢迎点亮右上角 ⭐ **[GitHub Star](https://github.com/PerrinYong/jops-for-jenkins)**，帮助更多维护 Jenkins 的工程师和 Agent 开发者发现本项目。

## 开源许可证

[隐私政策](PRIVACY.zh-CN.md) · [使用条款](TERMS.zh-CN.md) · [安全报告](SECURITY.zh-CN.md) · [用户支持](https://github.com/PerrinYong/jops-for-jenkins/issues)

JOps 是由 [PerrinYong](https://github.com/PerrinYong) 维护的独立项目，与 Jenkins 项目或 OpenAI 无隶属或背书关系。Jenkins® 是 LF Charities Inc. 的注册商标。

本项目采用 [Apache License 2.0 英文原文](LICENSE) 授权，另附[简体中文参考译文](LICENSE.zh-CN.md)。
