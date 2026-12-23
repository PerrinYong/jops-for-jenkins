# 路线图

[English](roadmap.md) | 简体中文

## 研发顺序

目标是让 Agent 高质量地搭建、维护、执行、修复和验收 Jenkins CI/CD 任务。按[设计原则](architecture.zh-CN.md)评估每项改动。参考 [jk](https://github.com/avivsinai/jenkins-cli) 和[早期生态调研](history/2026-09-05-ecosystem-and-demand.zh-CN.md)，优先解决真实任务中的重复劳动。以下是工作顺序，版本与日期待验收后确定。

| 阶段 | 工作范围 | 验收目标 |
|---|---|---|
| 1 · 降低调用成本 | 建立基线，隔离参数，自动生成命令参考并校验 Skill 示例，支持 Folder 搜索、最近构建、历史翻页与筛选、参数来源和多值输入 | 常见查询无需辅助脚本。无关参数在请求前被拒绝，部分结果有标记，输出有界 |
| 2 · 提交到构建 | 识别主仓库、共享库、PR Head 和 Merge，按提交查找和等待，区分同提交多次构建，简化 Ticket 保存和受控取消 | 自动构建准确关联，歧义时保留未知，不重复触发 |
| 3 · 故障修复 | 分开日志扫描与返回预算，按阶段和步骤定位，筛选失败测试，比较上次成功执行与本次变化 | 少量调用即可定位相关证据，能区分历史失败和新增回归 |
| 4 · 流水线建设 | 按需发现环境，简化 SCM 创建和局部修改，支持 Multibranch、索引跟踪、轻量审查和首次构建验收 | 从项目仓库完成受授权的搭建或修改，保留无关字段并验证实际行为 |
| 5 · 交付与评测 | 多平台源码和多制品核对、项目交付契约、外部回执、跨会话恢复，比较真实 Agent 表现 | 能识别构建成功但交付错误的情况，公开可复现实验条件和限制 |

持续维护安装升级、节点环境、认证、兼容性和安全。优先复用 JCasC、官方 CLI 和已有部署工具。阶段 4 中独立的工程实践可提前推进。实现状态与证据见[验收记录](acceptance.zh-CN.md)。

## 阶段 1 · 当前进度

已在源码中实现选项隔离、[命令索引](commands.zh-CN.md)、有界搜索、最新构建固定编号、条件分页和多值参数。见[操作手册](operations.zh-CN.md)。CLI 离线样本通过后仍需验证真实 Jenkins 的分页与插件参数行为，并实测模型开销。发布版和已安装的插件可能仍使用旧版 CLI。

## 评测任务与验收方法

| 任务 | 输入和成功条件 |
|---|---|
| T01–T03 | 按名称定位 Job、理解现有流水线、按参数找到最近成功。分别核对完整路径、关键配置和构建号 |
| T04–T06 | 等待指定提交、多参数触发、会话中断续查。核对提交、实际参数和原 queueId，禁止重复构建 |
| T07–T10 | 搭建 SCM、创建 Multibranch、局部修改、模拟他人修改配置。核对首次构建、索引、无关字段和漂移拦截 |
| T11–T13 | 大日志错误定位、新增回归识别、修复后重验。核对失败步骤、新失败用例和实际修复结果 |
| T14–T16 | 识别错误制品、核对多平台交付、读取最新报告。检查摘要、各平台回执和构建身份 |

在相同模型、提示、项目和隔离 Jenkins 快照上，分别比较直接 API、jk、旧版及新版 JOps。先核对任务成功、误报成功、越权操作和重复触发，再统计人工介入、工具调用、API 请求、输入与输出 Token、Agent 活跃时间和 Jenkins 等待。以关键误报、越权写入和重复触发均为零为目标。短查询争取 1–2 次调用，常规故障争取 1–3 次取证。模型节省比例待实测。

## 已有工程基础

- 令牌优先、启动器缓存、连接和身份核验、Job 预检和离线差异、只读节点诊断、阶段跟踪、构建报告及归档 SHA-256 核验。
- 有界 HTTP、路径/重定向边界、明确 crumb 重试、敏感头过滤。
- Build ticket、checkpoint、Queue 404 关联恢复、明确结果/超时退出码。
- 按服务端偏移读取有界日志尾部，诊断包标注证据可用性。
- Job XML plan/apply/verify、新建、更新、快照恢复与归一化差异报告。
- 本地 Jenkinsfile → sandboxed inline Pipeline XML 的 `job render`。
- 受限 GitSCM Pipeline XML 的 `job render-scm`，含 credential ID、branch、Jenkinsfile 路径和递归子模块选项。
- 私网 Controller 的离线代理路由检查，以及所有 HTTP 工作流可显式 `--no-proxy`。
- 可复用的 Controller/Node JCasC、节点环境验证 Pipeline 和下游任务编排示例。
- 从真实多平台迁移中提炼的静态节点、服务身份环境、GitSCM、发布副作用、产物归属和部分失败处置基线。
- 节点/队列/插件只读查询、实验性 JCasC schema/check。
- Windows 上真实 Jenkins LTS 验收驱动；协议与 CLI 回归测试。

## 正式发布的验收缺口

- 真实 Multibranch SCM 索引/分支删除等生命周期验证。inline/SCM Pipeline、JCasC、独立 Windows Node 和任务编排已完成隔离真机验收；详见交付记录。
- 验收真实 Linux 和 macOS Jenkins 构建节点。[六种 JOps 命令执行环境已通过验证](acceptance.zh-CN.md)。
- 企业代理、私有 CA、权限变化、Controller 重启和构建被删除的试点。
- 至少 3 个独立用户试用，测量安装到首个有效构建的时间、节点接入与环境变更耗时、流水线修复成功率和人工定位时间。
- 用户确认 LICENSE、公开 Release 和社区发帖账号/最终内容。

## 有证据才继续扩展

优先研究 JCasC live/source 差异和插件原生验证，补齐空集合、supplementary files、Secret Source 与 reload 的实际契约。当前 config.xml 的计划机制不等同于 JCasC 语义 diff，不能以简单文本比对替代。

节点远程命令、环境变量有效值推断、JJB provider、后台事件服务与 MCP adapter 延后；普通管理功能优先调用 jk/官方 CLI。对既有工具的通用缺陷优先准备可复现测试与上游贡献。

[历史社区参与草稿](history/2026-09-05-community-participation-drafts.zh-CN.md)在 `docs/history/`；所有对外能力描述必须以当前验证记录为准。
