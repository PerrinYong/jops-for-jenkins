# JOps for Jenkins 生态与需求调研（2026-09-05）

[English](2026-09-05-ecosystem-and-demand.md) | 简体中文

> 定位校正：以下保留首轮公共调研结论作为历史证据。用户随后明确核心需求是 CI/CD 安装、配置、节点/环境、任务/流水线编排及按需故障迭代，而非日常监督。watcher 不再是产品主线；当前研发顺序见 [roadmap](../roadmap.zh-CN.md)，实际能力见 [验收记录](../acceptance.zh-CN.md)。公共 issue 的数量不能代替目标用户的需求。

## 结论

JOps for Jenkins 当前最值得做的不是继续扩充命令面，而是先把“结果可信”和“失败后可恢复”做成确定性契约。调研支持以下三个、且仅三个近期研发闭环：

1. 完成 HTTP 安全与真实性基线：严格处理非 2xx、限制响应体、约束重试与 crumb 行为、稳定机器输出。
2. 实现可恢复的 `Trigger → Queue → Build → Failure bundle`：持久化关联状态，正确处理 queue item 消失，按字节分页读取超大日志，并输出有界诊断包。
3. 实现 JCasC 的只读 `plan`，再增加需明确确认的 `apply + verify`：复用插件原生校验、导出和 reload 能力，不自造 Jenkins 配置 schema。

这批证据证明了若干具体工程痛点，但不能证明已经存在大规模商业需求。11 个去重问题簇中，可从公开作者身份确认至少 13 位不同报告者；其中多数问题只有一位报告者。Star、点赞、投票、watcher 和插件安装率只作为兴趣或采用度指标，不计作独立用户验证。

## 范围与方法

- 观察日期：2026-09-05。
- 本地事实来自调研当时工作树的 `README.md`、架构/路线文档、CLI、Jenkins client 和旧 Skill 包，以及私有项目构想笔记。旧路径已在后续架构收敛中移除，当前入口为仓库根 `SKILL.md`。
- 外部事实优先使用 Jenkins 官方文档、插件站、上游仓库、release、issue/PR 和 Jenkins 社区原帖。
- 版本号、commit 和安装率是观察日快照，不应当作永久事实。
- 私有笔记中的市场、版本和竞争判断只作为待验证假设，不作为证据。

证据强度定义：

- **A**：至少两位独立用户报告相同问题，或有可复现数据/上游明确确认。
- **B**：一位用户提供具体环境、症状或复现路径。
- **C**：发布说明、维护者陈述或兴趣指标，仅能证明能力/方向，不能证明需求规模。

## 调研开始时的实现基线

主任务后续已在独立 Jenkins 2.568.3 / Temurin 21 / Windows 环境验收配置和构建闭环；最终支持范围以仓库根 `SKILL.md`、README、命令帮助和测试记录为准。以下描述保留调研开始时的快照，不代表当前代码结构。

以下是当前仓库可验证的实现范围，而不是路线图中的计划能力：

- `jops capabilities`：调研时曾输出 capability registry；后续改由根 `SKILL.md` 和命令帮助维护唯一能力入口。
- `jops discover`：发现 Jenkins 实例信息。
- `jops api`：调用相对 Jenkins API 路径。
- 通用 HTTP client 与基础 JSON/文本输出。

尚未看到已实现的 context/keychain、build watcher、日志分页与 failure bundle、JCasC plan/apply、Node Doctor、环境变量解释或事件守护进程。因此社区材料不得把这些能力写成现有功能。

同日主任务的在途实测提供了两条实现约束，但相关改动尚未完成验收，不能写成已发布能力：

- 在 Windows loopback 的 Jenkins 2.568.3 + Temurin 21 环境中，`config.xml`/XStream 响应实际出现 XML 1.1；Go 标准 `encoding/xml` 直接拒绝。解析层需要显式兼容，同时保留原始字节的 SHA，不能先规范化再假装验证了原响应。
- `createItem` 后 Jenkins 会补充默认字段并归一化 `config.xml`。因此“写后字节相等”不是可靠验收条件；当前正确结果应是 `verification-required`，直到实现语义级 normalize/compare 并完成真实实例故障注入测试。

## 生态快照

| 对象 | 观察到的当前状态 | 对 JOps for Jenkins 的含义 |
| --- | --- | --- |
| Jenkins | [LTS 2.568.3、weekly 2.580](https://www.jenkins.io/download/)，LTS 2.568.3 于 2026-09-02 发布，要求 JDK 21 或 25 | 测试矩阵至少覆盖当前 LTS；协议与插件兼容性不能只依据旧版本经验 |
| Jenkins Remote API | [官方 Remote API](https://www.jenkins.io/doc/book/using/remote-access-api/) 已覆盖 JSON/XML、触发构建、创建/复制 Job、depth 和 API token auth | 优先复用官方 API；`jops` 的价值应在状态编排、确定性错误和策略层，而不是重复包装 endpoint |
| Jenkins CLI | [官方 CLI](https://www.jenkins.io/doc/book/managing/cli/) 的 `build` 已支持参数、等待、跟随、日志和构建退出状态；`console` 支持 follow/tail | 普通 `run`/`log -f` 本身不是差异化能力 |
| `avivsinai/jenkins-cli`（`jk`） | [v0.0.36](https://github.com/avivsinai/jenkins-cli/releases/tag/v0.0.36)，2026-08-11；tag commit `18e1c06a440cf339f4047678500ce85225919387`；观察时 `main` 为 `6f7302851537b11fe7d31b64a61dbfc3e0376215` | 已覆盖 context/keychain、运行/日志/队列、Job、节点、凭据、插件和 Agent skill。不要复制一个更小的广谱管理 CLI |
| `ysmaoui/jkit` | [v0.6.0](https://github.com/ysmaoui/jkit/releases/tag/v0.6.0)，2026-07-23；tag commit `4b244fa169f08a6486f98b4a58886dfe229ea7e0`；观察时 `main` 为 `c9630d06f9081f11239a1c9e2f484bd2c1594073` | 明确聚焦 terminal/Agent 的 trigger、wait、stage log 和 diagnose；其日志分页实现是可复用的工程参考 |
| JCasC | 插件 [2121.v86fe99d4b_b_a_b_](https://plugins.jenkins.io/configuration-as-code/)，2026-08-30，要求 Jenkins 2.541.1，插件站显示安装于 14.5% controller；release commit `86fe99d4bbab596883e25f5558507231a2e7c760` | 是配置闭环的首选上游。原生 `items` 和 reload/validate/export 能力意味着应先做适配器与编排，不应自造配置系统 |
| Jenkins Job Builder | [6.5.0](https://pypi.org/project/jenkins-job-builder/6.5.0/)，2026-05-23；tag commit `69287fa168a23565fb15b7f10a7f0c660ddd82bf`；观察时 `master` 为 `b77652aebc9077275b610a331079ad41cca24df0` | 活跃但定位是 Job 定义编译器。先验证 native JCasC items、Job DSL 和 `config.xml` 的缺口，再决定是否增加 JJB provider |
| Jenkins MCP Server plugin | [0.203.v12a_6f2a_01d72](https://plugins.jenkins.io/mcp-server/)，2026-09-03，要求 Jenkins 2.541.3；插件站显示安装率 0.012%；release/main commit `12a6f2a01d726bb1a46adb7cc96c6dc72f817d24` | 官方插件已经承担 MCP 协议层。低安装率不能证明“没有需求”，但不足以支持 JOps for Jenkins 立即投入 MCP adapter |
| Codex Agent skills | [官方 Skills 文档](https://learn.chatgpt.com/docs/build-skills) 将 skill 定义为指令、资源和可选脚本的可复用包，并采用渐进披露；可复用分发优先考虑 plugin | 当时建议薄 Skill 包；当前按项目定位收敛为仓库根唯一 `SKILL.md`，不再单独打包 |

补充事实：JCasC 当前支持原生 `items`，并提供 `actionOnUndeclaredItems` 策略，见[官方 jobs demo](https://github.com/jenkinsci/configuration-as-code-plugin/blob/master/demos/jobs/README.md)。因此，“JCasC 只管理全局配置、JJB 必须是近期前三优先级”的旧假设已经不稳固。

## 需求证据：11 个去重问题簇

| # | 问题簇与公开证据 | 已确认独立报告者 | 复现/现有处理 | 强度 | 对本项目的判断 |
| --- | --- | ---: | --- | --- | --- |
| 1 | 构建触发后 queue item 很快消失，客户端会丢失 queue→build 映射：[JENKINS-31039 / jenkins#21493](https://github.com/jenkinsci/jenkins/issues/21493) | 1；另有 13 votes、28 watchers，不按独立复现计数 | issue 描述 queue URL 在开始执行约 30 秒后变 404，API 客户端若未及时轮询便无法关联 build；仍为 reopened/blocker | A | watcher 必须持久化 queue ID/URL 和观察状态，尽早捕获 `executable`，并为 404 设计恢复路径 |
| 2 | 超大 console log 会被静默截断或令连接失败：[jkit#9](https://github.com/ysmaoui/jkit/pull/9)、[mcp-server#92](https://github.com/jenkinsci/mcp-server-plugin/issues/92) | 2 | jkit 用 395 MB 日志复现“只读前 10 MB、真实失败被漏掉”；MCP 用户报告 3,195,040 行日志导致 SSE 中断。jkit 已按实际读取字节推进 offset，并提供 tail/head/streaming grep 与默认上限 | A | 日志必须按实际 byte count 分页，暴露 `more/truncated/nextOffset`，默认有界，禁止把截断结果伪装成完整结果 |
| 3 | Agent 无法独立闭合 CI 反馈回路，需要人持续代查状态和失败日志：[Jenkins 社区 jkit 原帖](https://community.jenkins.io/t/jkit-a-small-jenkins-cli-for-the-terminal-driven-workflow/36859) | 1；2 likes 不计独立用户 | 作者明确描述 trigger→wait→failed stage log→diagnose 的人工 babysitting；已有 jkit 提供针对性实现 | C | 需求方向成立但样本弱。应通过 watcher 原型和社区访谈继续验证，不应把帖子当作市场规模证明 |
| 4 | CLI 在认证/HTTP 错误时伪造零值成功对象：[jenkins-cli#101](https://github.com/avivsinai/jenkins-cli/issues/101) | 1 | Jenkins 2.541.x、Windows、错误用户名/有效 token；401/403/404 时输出 `Run #0 SUCCESS`。已在 `jk` v0.0.35 修复 | B | 严格非 2xx、typed status 和“绝不补造成功字段”是所有高级能力的发布门槛 |
| 5 | SSO/OIDC/front-door 与 Jenkins API token 的组合因客户端而异：[jenkins-cli#77](https://github.com/avivsinai/jenkins-cli/issues/77)、[mcp-server#3](https://github.com/jenkinsci/mcp-server-plugin/issues/3) | 2 | `jk` 文档补充浏览器登录后用 Jenkins API token，并提示 service account 可能需 bearer front door；MCP 客户端因 OIDC discovery 在 initialize 前失败 | A | 认证应分层建模并明确错误，不要把“支持 Basic/API token”等价成“支持所有 SSO 部署” |
| 6 | root-level 与 folder/multibranch Job 的发现语义容易不一致：[mcp-server#136](https://github.com/jenkinsci/mcp-server-plugin/issues/136) | 1 | 同一个 root Pipeline 在 REST API 可见，但 MCP 工具未发现；上游已关闭修复 | B | discovery contract 应用 fixture 覆盖 root、folder、multibranch，并区分“不存在、无权限、未被枚举” |
| 7 | 当前 live Jenkins 配置与 JCasC source 漂移，重启可能覆盖 UI 修改：[configuration-as-code#2689](https://github.com/jenkinsci/configuration-as-code-plugin/issues/2689) | 1 | 用户请求可检测 diff 并在重启前 warn/block；没有稳定的一键闭环 | B | 首先做只读 plan，并把 source revision、live snapshot、预期 hash 和风险呈现为机器可读结果 |
| 8 | JCasC export 不一定能无损表达当前语义：[configuration-as-code#2811](https://github.com/jenkinsci/configuration-as-code-plugin/issues/2811) | 1 | export 省略空 `sids: []`，在 nullability 改动后产生配置问题；关联 issue 来自同一报告者，不重复计数 | B | export 只能作为证据输入，不能直接当 canonical desired state；需 normalize、redact、validate 与 round-trip fixture |
| 9 | JCasC reload token、用户认证和 crumb endpoint 的使用容易产生 401/403：[configuration-as-code#2553](https://github.com/jenkinsci/configuration-as-code-plugin/issues/2553)、[#2524](https://github.com/jenkinsci/configuration-as-code-plugin/issues/2524)、[#2463](https://github.com/jenkinsci/configuration-as-code-plugin/issues/2463) | 3 | 三位用户分别报告 reload token/认证路径失败；官方文档同时存在 reload-token endpoint 与需 auth/crumb 的 endpoint | A | adapter 要先发现插件版本和可用 endpoint，清楚记录所选 auth path；不能对 403 自动盲目换协议或重复写入 |
| 10 | MCP 客户端/服务端协议能力变化会在 initialize 阶段失败：[mcp-server#184](https://github.com/jenkinsci/mcp-server-plugin/issues/184) | 1 | 官方 Python MCP SDK 1.27 发送 `sampling.tools` 后被拒；用户通过降协议/移除字段绕过 | B | MCP 是独立兼容矩阵。当前不应把核心时间投入另一层 MCP adapter |
| 11 | 通过工具触发构建时，审计记录可能只显示通用 `Started`，缺少真实调用者：[mcp-server#51](https://github.com/jenkinsci/mcp-server-plugin/issues/51) | 1 | direct API 与 MCP streamable path 的 cause/attribution 不一致；上游按 enhancement 处理 | B | 每个写操作都应有可审计 actor/cause/request ID；这属于安全契约，不只是展示字段 |

公开作者去重说明：问题簇 2 与 3 共享 `jkit` 作者，问题簇 6 与 7 共享同一位报告者；按页面可见用户名去重后至少 13 位。无法验证沉默用户、企业内部工单或同一人使用不同账号的情况。

## 三个研发闭环

### 1. HTTP 安全与真实性基线（立即完成）

**目标**：任何响应都能被 Agent 正确区分为成功、Jenkins 业务失败、认证/授权失败、协议不兼容、被截断或未知状态。

**复用**：Go 标准库、Jenkins Remote API 的 HTTP 语义、Jenkins API token 免 crumb 的官方约定。crumb 只在满足明确条件时获取，不能把任意 403 解释为 crumb 缺失并盲目重放写请求。

**自己实现**：

- 严格的 status/content-type/body-limit contract。
- 重试分类和幂等策略；默认不重试未知副作用写操作。
- header allowlist/redaction，不把 session、token 或内部代理信息写入输出。
- JSON schema、当时的 capability registry 和 Skill 同步测试；当前 registry 已移除，输出 schema 与行为测试继续保留。

**验收门槛**：

- 2xx JSON、2xx text、HTML login page、401、403、404、429、5xx、超限 body 和中断连接均有 fixture。
- 非 2xx 不生成成功对象；超限结果显式标记，进程内存不随响应无限增长。
- 对 unsafe method 的 retry/crumb 行为有测试证明不会无条件二次写入。
- Secret 不进入参数、模型可见日志或 diff；恢复用原始 XML 快照可能包含敏感配置，必须私密保存、不能发给模型或公开。
- Go 改动通过当时路径的 `gofmt`、`go test ./...`、`go vet ./...` 和 build；当前源码入口为 `./tools/jops`。

### 2. 可恢复 watcher 与有界 failure bundle

**目标**：Agent 触发构建后，即使 CLI/Agent 进程中断、queue item 消失或日志巨大，也能恢复追踪并得到足以行动的、体积有界的失败证据。

**复用**：官方 Remote API 与 progressive console endpoint；参考 jkit 的“按实际读取字节推进 offset + `X-More-Data`/剩余字节判断 + tail/head/streaming grep”算法。上游通用 endpoint 或插件缺陷应提交给 Jenkins/jkit/MCP 项目，而不是私有 workaround。

**自己实现**：

- 持久化 checkpoint：controller identity、job full name、queue ID/URL、参数/可公开 cause 指纹、触发时间、已知 executable、log byte offset 和 schema version。
- 明确状态机：`triggered → queued → executable-known → running → terminal`，以及 `auth-failed`、`queue-expired`、`ambiguous`、`truncated`。
- 有界 failure bundle：最终 result、失败 stage/step（能力可用时）、选定日志窗口、test summary、artifact metadata、相关 URL 与每项来源/截断标记。
- 恢复只能依据可验证的 Jenkins 数据；候选 build 不唯一时返回 `ambiguous`，不得猜测。

**验收门槛**：

- 在 disposable Jenkins 当前 LTS 上触发参数化与非参数化 Job；分别在 queue、running 阶段终止进程，再从 checkpoint 恢复到同一 build。
- 模拟 queue URL 在 executable 捕获前后变 404；能恢复则给出证据，不能唯一恢复则稳定返回 `ambiguous`。
- 用大于 50 MB、包含多字节 UTF-8 且 failure 位于尾部的日志验证：无 byte skip/duplication、内存有界、默认不全量输出、截断显式。
- 测试成功、失败、取消、超时、权限变化、controller 重启和 multibranch full name。
- stdout 保持 schema 化；进度写 stderr；退出码和 terminal state 一一对应。

### 3. JCasC `plan → confirmed apply → verify`

**目标**：先回答“提交的 YAML 会改变什么、是否可应用”，再在明确确认后应用，最后重新读取并验证结果；默认只读。

**复用**：JCasC 的 check/validate、export、reload 和 native `items`；插件文档的 supplementary file/conflict 规则。JCasC [reload 文档](https://github.com/jenkinsci/configuration-as-code-plugin/blob/master/docs/features/configurationReload.md)明确区分 reload-token endpoint 与 auth+crumb endpoint，并不推荐 Groovy reload。

**自己实现**：

- instance-aware capability discovery：Jenkins core、JCasC 和相关插件版本，endpoint/auth path，以及不支持原因。
- plan envelope：输入 source revision/hash、redacted normalized diff、validation diagnostics、风险级别、所需确认和预计 verify 条件。
- apply 前比较 expected live/source hash，防止计划后并发漂移；出现冲突时停止。
- apply 后重新读取/验证；不能验证时不得返回 success。

**明确不做**：自建全量 Jenkins schema、自动执行 Script Console、静默修复未知插件字段、默认删除 undeclared items、自动安装插件或重启 Jenkins。

**验收门槛**：

- fixture 覆盖 supplementary file 冲突、空列表、secret redaction、unknown plugin attribute、native items、UI drift、插件版本不匹配和 plan 后并发修改。
- `config.xml` 兼容 XML 1.1；同时保留原始 SHA 与解析/规范化后的语义表示，并用 Jenkins 写后补默认字段的 fixture 验证二者不会被混淆。
- `plan` 对无变更与有变更给出稳定 schema；输入相同且实例状态相同则输出确定。
- `apply` 必须有显式确认；403/409/5xx 不自动盲重放；verify 失败返回失败并保留可操作证据。
- rollback 初期可以是“生成/验证人工恢复材料”，但不能宣称自动回滚，直到真实故障注入验证通过。

## 推迟或取消的方向

| 方向 | 决策 | 依据 |
| --- | --- | --- |
| MCP adapter/server | 推迟 | 官方 MCP Server plugin 已存在且仍在快速演化；0.012% 安装率和单点 issue 不支持现在投入第二套协议层 |
| 广谱 Jenkins 管理 CLI | 取消近期投入 | 官方 CLI 与 `jk` 已覆盖 run/log/job/node/credential/plugin 等大量能力；重复包装不能形成确定性优势 |
| 任意 Groovy / Script Console | 取消默认能力 | 高副作用、难审计、难做幂等；与项目的稳定 API 优先级相反 |
| browser/UI automation、内部 Stapler endpoint | 取消 | 不稳定且不符合仓库既定架构原则 |
| JJB provider | 推迟 | JCasC 已有 native items，Job DSL/JJB 的真实缺口尚未量化；先通过 plan 试点收集实例数据 |
| Node Doctor、env explain、事件守护进程 | 推迟 | 有零散问题但证据弱于 watcher/JCasC；先完成核心状态与输出契约 |
| context/keychain 与普通 `run/log -f` parity | 推迟为支撑项 | 对可用性重要，但 `jk` 和官方 CLI 已有成熟实现，不应作为产品主卖点；需要时可复用 OS keyring 设计 |
| fork/重写 `jk`、jkit、JCasC 或 JJB | 不做 | 优先上游贡献通用缺陷与文档，JOps for Jenkins 只实现跨能力编排、策略和稳定契约 |

## 复用、上游贡献、自建的边界

- **复用**：Jenkins 官方 API/CLI 行为、JCasC validation/reload/export/native items、jkit 已验证的日志分页思路、OS 原生 secret store。
- **优先上游贡献**：endpoint/插件返回不一致、JCasC export round-trip 缺陷、官方 MCP 日志 pagination/cursor、公共文档和可复用测试用例。
- **JOps for Jenkins 自建**：跨请求可恢复状态机、能力与风险 registry、严格错误/截断 schema、确认策略、跨来源 failure bundle、JCasC plan/apply/verify 编排。

第一性原则是：上游负责 Jenkins 自身语义，JOps for Jenkins 负责把不稳定、异步、可产生副作用的调用变成 Agent 可验证的状态转换。只有后者是当前生态没有完整提供、且与本项目目标一致的差异化层。

## 下一轮需求验证

在宣布产品方向或扩大实现前，建议完成以下最小验证：

1. 用 watcher 原型访谈/试用 3–5 个真实 Jenkins controller 管理者，记录 queue 丢失、日志规模、folder/multibranch、SSO/front-door 和失败定位耗时；同一组织只计一个独立样本。
2. 用只读 JCasC plan 在至少 3 种配置形态上试跑：单文件、多 supplementary files、包含 native items/Job DSL；记录 export 是否可 round-trip、插件/version 差异和人工判断点。
3. 将每个反馈关联到可复现 fixture 或明确的“不复现环境”；没有 fixture 的意见不能直接升级为 roadmap 承诺。

## 主要来源

- Jenkins：[下载与版本](https://www.jenkins.io/download/)、[LTS changelog](https://www.jenkins.io/changelog-stable/)、[Remote API](https://www.jenkins.io/doc/book/using/remote-access-api/)、[CLI](https://www.jenkins.io/doc/book/managing/cli/)
- `jk`：[仓库](https://github.com/avivsinai/jenkins-cli)、[releases](https://github.com/avivsinai/jenkins-cli/releases)、[skill](https://github.com/avivsinai/jenkins-cli/blob/main/skills/jk/SKILL.md)、[contributing](https://github.com/avivsinai/jenkins-cli/blob/main/CONTRIBUTING.md)
- jkit：[仓库](https://github.com/ysmaoui/jkit)、[design](https://github.com/ysmaoui/jkit/blob/main/docs/DESIGN.md)、[configuration](https://github.com/ysmaoui/jkit/blob/main/docs/configuration.md)、[contributing](https://github.com/ysmaoui/jkit/blob/main/CONTRIBUTING.md)
- JCasC：[插件页](https://plugins.jenkins.io/configuration-as-code/)、[release](https://github.com/jenkinsci/configuration-as-code-plugin/releases/tag/2121.v86fe99d4b_b_a_b_)、[reload](https://github.com/jenkinsci/configuration-as-code-plugin/blob/master/docs/features/configurationReload.md)、[native items demo](https://github.com/jenkinsci/configuration-as-code-plugin/blob/master/demos/jobs/README.md)
- JJB：[OpenDev 仓库](https://opendev.org/jjb/jenkins-job-builder)、[6.5.0 PyPI](https://pypi.org/project/jenkins-job-builder/6.5.0/)、[文档](https://jenkins-job-builder.readthedocs.io/en/stable/index.html)、[changelog](https://jenkins-job-builder.readthedocs.io/en/latest/changelog.html)
- Jenkins MCP Server：[插件页](https://plugins.jenkins.io/mcp-server/)、[release](https://github.com/jenkinsci/mcp-server-plugin/releases/tag/0.203.v12a_6f2a_01d72)
- Agent skills：[Build skills](https://learn.chatgpt.com/docs/build-skills)
