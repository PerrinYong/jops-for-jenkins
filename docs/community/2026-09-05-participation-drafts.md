# JenkinsHarness 社区参与方案与草稿（2026-09-05）

## 草稿状态

这些是研究期间形成的未发布草稿。主任务随后已完成 Windows 上 Jenkins 2.568.3 的配置/构建闭环验收；公开发布前应根据 README 的最终支持矩阵更新 implemented/tested 表述。尚不能声称生产环境或所有插件/平台已经验证。

## 结论

近期应以“提供复现、交叉证据和设计问题”为主，不应发布独立产品推广帖。当前仓库只实现 capability listing、instance discovery 和相对 Remote API 调用，安全加固仍在进行；watcher、failure bundle 和 JCasC planner 尚未交付。提前宣传未实现能力会损害可信度。

任何外部发帖、issue/comment、邮件或 PR 都是外部写入。本文件只准备草稿；实际发布前必须由用户确认**目标页面、最终文本和使用的账号**。不要向 Agent 提供密码、API token 或 session cookie。

## 社区规则与身份披露

- Jenkins 社区 [FAQ](https://community.jenkins.io/faq) 要求先搜索已有讨论、选择正确分类、避免 cross-post/spam 和无内容推广；帖子公开且可被搜索引擎索引。
- Jenkins [Code of Conduct](https://www.jenkins.io/project/conduct/)要求友善、诚实、尊重，并以建设性反馈为目标。
- `jk` 的 [CONTRIBUTING.md](https://github.com/avivsinai/jenkins-cli/blob/main/CONTRIBUTING.md)欢迎 issue/PR，但大型改动应先讨论，变更需同步 docs/tests 并运行 lint/unit/e2e。
- JJB 不通过 GitHub PR 接收补丁；[OpenDev 仓库](https://opendev.org/jjb/jenkins-job-builder)指向 Gerrit、Storyboard、邮件列表和 IRC/OFTC。
- 每次参与都应披露：“I maintain an early-stage project called JenkinsHarness”，并准确说明现状。不要把调研、设计或计划写成已经发布的功能。
- 不把私有笔记、controller URL、组织名、Job 名、用户名、日志、凭据或内部拓扑贴到公开页面。

## 推荐顺序

1. 先在 MCP 大日志 issue 和 jkit 社区帖提供有用的交叉证据/问题；这两处最接近近期 watcher 研发。
2. 再向 JCasC 和 Jenkins core 维护者询问稳定契约；回答会直接影响实现边界。
3. watcher 通过真实 Jenkins 验收、仓库具备明确 LICENSE/发布方式后，再考虑独立介绍帖。

## 草稿 1：回复 jkit 的 Jenkins 社区帖

- 目标：[jkit — a small Jenkins CLI for the terminal-driven workflow](https://community.jenkins.io/t/jkit-a-small-jenkins-cli-for-the-terminal-driven-workflow/36859)
- 目的：承认已有实现，验证可恢复 queue/build 关联、输出契约和 secret storage 的真实需求，寻找互补/上游合作点。
- 所需账号/权限：可在 Jenkins Discourse 发言的账号；发布前确认该账号允许公开披露与 JenkinsHarness 的关系。
- 风险：不要暗示已经运行过 jkit 测试；目前只审阅了 v0.6.0 的公开文档、代码设计和 release。

建议英文回复：

> Thanks for sharing this. I reviewed the v0.6.0 docs and the large-log work in PR #9. The byte-based progressive-log paging and bounded tail/head/grep behavior address a failure mode that is easy for automation to miss.
>
> Disclosure: I maintain an early-stage project called JenkinsHarness. Its current repository implements capability listing, instance discovery, and relative Jenkins Remote API calls; build watch/diagnose is not shipped yet. I am researching whether the missing layer is a durable, machine-readable state contract rather than another broad Jenkins CLI.
>
> I would value your experience on three points:
>
> 1. Have users needed to resume a watch after the client exits, especially after the queue item has disappeared but before the build number was persisted?
> 2. Would a small shared result envelope — terminal state, queue/build identity, next log byte offset, truncation reason, and capability metadata — be useful across tools, or has jkit's current JSON output been sufficient?
> 3. The configuration docs show the token in a mode-0600 YAML file. Is OS keyring support on the roadmap, or has file permission isolation been adequate for your users?
>
> I would prefer to contribute generic Jenkins behavior or test cases upstream where possible and keep JenkinsHarness focused on orchestration and policy, so pointers to overlap are welcome.

发帖前检查：

- 将 “reviewed” 保持为 “reviewed”，除非发布前确实运行并记录了 jkit 验证。
- 若作者已在后续回复回答这些问题，删去重复内容，只补充新的复现。
- 不附项目链接，除非仓库已有明确 LICENSE、公开 URL 且用户确认要公开。

## 草稿 2：回复 Jenkins MCP Server 超大日志 issue

- 目标：[mcp-server-plugin#92 — ERROR on getting console logs for extremely long running Jenkins Jobs](https://github.com/jenkinsci/mcp-server-plugin/issues/92)
- 目的：提供独立项目中的 395 MB 复现作为交叉证据，建议稳定的分页/截断契约；不推广另一个 MCP server。
- 所需账号/权限：可在 `jenkinsci/mcp-server-plugin` 发 issue comment 的 GitHub 账号。
- 风险：当前插件已有默认/硬性行数上限；发帖前应再次确认最新 issue/release 是否已经实现等价 cursor，避免重复建议。

建议英文评论：

> There is a useful independent reproduction of the same class of failure in jkit PR #9: a completed build had a 395 MB console log, and the previous reader silently stopped after the first 10 MB, missing the actual failure near the end. Their fix advances the progressive-log offset by the number of bytes actually read, continues while Jenkins reports more data (or unread bytes remain), and makes unfiltered output bounded by default.
>
> Would the MCP tool contract be able to expose explicit pagination state, for example `{ nextOffset, more, truncated, limitReason }`, and accept bounded selectors such as `startByte`, `maxBytes`, or `tailLines`? That would let clients distinguish “complete log” from “safe partial result” without relying on an interrupted SSE connection or prose in the response.
>
> Disclosure: I maintain an early-stage Jenkins orchestration project called JenkinsHarness. I am not proposing another MCP implementation here; I am using this issue as a compatibility case for a deterministic log-reading contract and would be happy to contribute a focused fixture or documentation change if that is useful.

发帖前检查：

- 打开最新插件文档，确认字段名未被实现；若已有 cursor，只提交可复现测试建议。
- 若没有可公开的 395 MB fixture，不承诺上传原日志；可以贡献生成器或合成 fixture。
- 不声称 JenkinsHarness 已实现分页。

## 草稿 3：在 JCasC drift issue 询问稳定契约

- 目标：[configuration-as-code-plugin#2689 — Catch config drift and block restart](https://github.com/jenkinsci/configuration-as-code-plugin/issues/2689)
- 目的：确认机器可消费的 live-vs-source 对比、export round-trip 和 normalized effective config 是否有上游契约，避免 JenkinsHarness 自造 schema。
- 所需账号/权限：可在 `jenkinsci/configuration-as-code-plugin` 评论的 GitHub 账号。若仓库限制新 issue，应先在已有 issue、Jenkins 社区或项目指定支持渠道讨论。
- 风险：不要用评论“宣布”未实现的 JCasC planner；问题应服务上游设计。

建议英文评论：

> I am researching a read-only external `plan` workflow for JCasC and want to avoid inventing a second configuration schema. This issue appears to capture the key safety problem: live UI changes may be valid now but disappear on the next reload or restart.
>
> Is there a maintainer-recommended, machine-consumable way to compare the currently effective configuration with the loaded JCasC sources? In particular:
>
> - Can an export be treated as a stable round-trip representation, or should callers assume it is diagnostic only? Issue #2811 suggests omitted empty values can be semantically significant.
> - Could `check-configuration` expose a normalized effective representation or source revision/hash without applying it?
> - Is there an existing concurrency token or revision that an external tool should check between plan and reload?
> - Would a focused API/documentation contribution in this area be welcome?
>
> Disclosure: I maintain an early-stage project called JenkinsHarness. It currently has discovery and relative Remote API primitives; the JCasC planner described above is research, not a shipped feature. The intended boundary is to reuse JCasC validation/reload semantics and add orchestration, confirmation, and post-apply verification outside the plugin.

发帖前检查：

- 搜索 issue 的最新 comments、linked PR 和 release notes；若维护者已给出推荐方法，改为总结验证结果而不是重复提问。
- 只有在可提供上游测试/文档时才写 “happy to contribute”；不要承诺尚未获准的代码工作。

## 草稿 4：在 Jenkins core queue issue 询问恢复契约

- 目标：[JENKINS-31039 / jenkins#21493](https://github.com/jenkinsci/jenkins/issues/21493)
- 目的：确认 queue item 消失后的官方关联路径，为可恢复 watcher 设计明确边界。
- 所需账号/权限：可在 `jenkinsci/jenkins` 评论的 GitHub 账号；老 issue 可能被锁定或由 Jira 同步，发布前需确认当前可评论状态及项目偏好的讨论渠道。
- 风险：这是长期 blocker，避免只发 “+1” 或重复问题；必须带具体客户端状态模型或可复现结果。

建议英文评论：

> I am designing a resumable API client for the trigger → queue → build transition and want to verify the current supported correlation contract before implementing heuristics.
>
> The client can correlate retained builds through their `queueId`, rather than guessing from `lastBuild`. Is there a maintainer-recommended direct lookup or retention contract for this mapping after a queue item expires? A bounded history scan can report an explicit unknown outcome if the matching build was deleted or falls outside the scan window. I would like to verify whether that is the appropriate fallback contract before expanding it.
>
> I can prepare a focused integration fixture covering client restart before and after queue expiry. Before doing that, it would be helpful to know whether core intends to retain a tombstone/mapping or whether consumers should treat the current expiration behavior as a permanent compatibility constraint.
>
> Disclosure: I maintain an early-stage project called JenkinsHarness. The resumable watcher is planned work, not a currently shipped capability.

发帖前检查：

- 先在当前 LTS 复现并记录 queue item 的实际保留时间、响应字段和权限；没有新数据时暂不评论。
- 不贴真实 Job 参数或 controller URL；使用 disposable Jenkins fixture。

## 暂缓草稿：独立项目介绍帖

当前不建议发布。至少满足以下条件后再准备 Jenkins “Showcase/Using Jenkins” 类帖子：

- 仓库有明确 LICENSE、公开 release 和安装校验方式。
- HTTP 安全基线与 watcher 验收通过，README 与实际 capability registry 一致。
- 有一个可公开、可重复的 end-to-end demo，且不包含 secret。
- 至少 3 个独立真实 controller 试用，能区分“确实节省人工反馈时间”和“只是命令包装”。
- 清楚说明与官方 CLI、`jk`、jkit、JCasC、官方 MCP Server 的边界。

满足条件后的标题草案：

> JenkinsHarness: a resumable, bounded Jenkins feedback loop for automation

正文应包含可复现失败场景、schema 示例、限制和寻求的具体反馈，不应只列功能或使用“AI-native”等无法验证的宣传词。

## 发布确认清单

每次外部写入前，逐项确认：

- [ ] 用户明确指定目标页面和最终文本。
- [ ] 用户明确指定使用哪个已登录账号，并确认可公开披露维护者关系。
- [ ] 重新读取目标的最新状态、贡献规则和已有回复。
- [ ] 所有“implemented/tested/released”表述都有当前证据。
- [ ] 文本不包含 secret、内部 URL、组织/Job 身份或私有笔记内容。
- [ ] 不 cross-post；同一证据只投到最相关的一个讨论，其他位置用链接引用。
- [ ] 不承诺未经授权的 roadmap、发布日期、PR 或维护责任。

## 账号与权限准备

| 渠道 | 最小准备 | 本次状态 |
| --- | --- | --- |
| Jenkins Discourse | 可公开发言的 Jenkins 社区账号；确认公开身份/项目关系 | 未提供账号，未发布 |
| GitHub `jenkinsci/*` / 其他上游仓库 | 可评论的 GitHub 账号；遵守仓库贡献规则；必要时先讨论再 PR | 未提供账号，未评论 |
| JJB | OpenDev/Gerrit 工作流所需账号；提 bug 使用项目当前指定的 tracker；讨论可用邮件列表 | 未提供账号，且当前无足够理由发 JJB 提案 |
| 项目独立发布 | 公共仓库 URL、LICENSE、release artifact/checksum、维护联系方式 | 尚未满足，暂缓 |
