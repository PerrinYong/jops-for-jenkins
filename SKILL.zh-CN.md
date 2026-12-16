---
name: jops-for-jenkins
description: 使用 JOps for Jenkins 设计与维护 Jenkins 流水线、检查节点、配置 Job、跟踪构建、诊断故障和核验制品。适用于 Controller 安装升级、Jenkinsfile 编排、JCasC、config.xml、Remote API 和官方 CLI 操作。
---

# JOps for Jenkins

[English](SKILL.md) | 简体中文

按任务选一行。常用构建、交付和配置决策见 [Agent 操作速查](docs/agent-playbook.zh-CN.md)。已知 Job 或构建号时跳过全量盘点。

以本文件目录为基准，使用绝对路径调用 `bin/jops`（Windows 用 `bin/jops.exe`）。首次运行或升级后先执行 `doctor --offline`，再用 `doctor --profile NAME [JOB]` 验证连接。保留调用方工作目录。安装包缺文件或版本不符时停止并[重新安装](docs/distribution.zh-CN.md)。仅源码检出可用 `go run ./tools/jops`。Windows DPAPI 使用同目录下的 `tools/invoke-jops.ps1 -- <args>`，用 `-File` 时省略独立的 `--`。选项放在 Job 前。仅在允许直连时用 `--no-proxy`。配置或登录异常查[认证](docs/authentication.zh-CN.md)。参数、输出、计划均不得含秘密。

| 目标 | 先做什么 |
|---|---|
| 新构建预检 | `run preflight --node worker --param BRANCH=main team/app`。核实参数、SCM、节点、队列和最近匹配记录。 |
| 构建交付 | `run report --match '*manifest*.json' team/app 42` 同时下载和计算摘要。只取文件用 `artifact fetch --match '*.json' team/app 42`。 |
| 登录或配置排错 | `auth check team/app`、`connection test`、`node doctor --all`、`job inspect team/app`、离线 `job diff before.xml after.xml`。 |
| 最新构建、历史成功、排队、运行中任务、参数名、制品链接 | `run find --param BRANCH=main team/app`。非机密过滤条件可省略或重复指定。窗口内无匹配，不能据此认定未触发或安全重发。 |
| 已知构建号或失败记录 | `run inspect team/app 42` 查完整归档链接，`run diagnose --max-bytes 8192 team/app 42` 查失败证据。 |
| 已授权构建并取结果 | 核实输入和副作用。执行 `run trigger --apply --follow --progress stages --out NEW.json --param BRANCH=main team/app`。省略 `--follow` 后保存 ticket 即返回。 |
| 等待中断 | `run watch --changes-only --file NEW.json` 或 `--resume events.jsonl`。先查队列和历史，写入结果不明时禁止重发。 |
| 接手项目或环境 | 读[项目接入](docs/project-integration.zh-CN.md)、项目 AGENTS、目标 Jenkinsfile 和脚本。项目语义和设备清单由项目与组织维护。 |
| Controller、节点、插件未知 | 离线 `connection inspect`，再按需选 `discover`、`node inspect`、`queue list` 或 `plugin inventory`。 |
| 新建或修改 Job | 见[操作手册](docs/operations.zh-CN.md)。私存已有 XML 或生成 inline/SCM XML。计划、确认、留快照后应用、回读、验证。 |
| Controller、节点、升级或编排 | [维护](docs/maintenance.zh-CN.md)、[生产实践](docs/production-practices.zh-CN.md)、[JCasC](examples/controller-node.yaml)、[流水线](examples/orchestrate.Jenkinsfile)。 |
| 深入配置或缺少命令 | 查 [API](docs/http-api.zh-CN.md) 和[安全边界](docs/safety.zh-CN.md)。按需用 `api`、JCasC、Jenkinsfile、config.xml、官方 CLI 或有文档的插件 API。保留未知插件字段。 |
| 判断支持程度 | [验收](docs/acceptance.zh-CN.md)、[架构](docs/architecture.zh-CN.md)。 |

默认只读。写入、触发、变更插件或凭据、重启、删除、Script Console 和任意节点命令须先明确授权目标及影响。仅凭 SUCCESS 无法确认交付。核对项目证据，标明未知、不可访问或截断的结果。按需跟踪。
