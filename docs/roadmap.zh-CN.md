# 路线图

[English](roadmap.md) | 简体中文

**JOps for Jenkins** 优先支持流水线建设和按需维护。研发方向参考[生态与需求调研](history/2026-09-05-ecosystem-and-demand.zh-CN.md)和实际使用反馈。优先解决跨项目重复出现、可验证的工程问题，日常构建监控优先级较低。

## 核心交付顺序

1. 安装和升级基础：固定 Core/JDK/插件，保留安全配置和恢复路径。
2. Controller/Node/环境：维护 JCasC 源，连接节点，在实际 executor 中验证指定工具和环境。
3. Job/Pipeline：从 Jenkinsfile 或既有 XML 创建和更新，编排任务依赖，应用前审阅、写后验证。
4. 按需执行与故障迭代：获取一次执行的结果、日志和测试证据，修正源配置，再执行验收。

优先复用 JCasC、官方 CLI 和已有部署工具；不要求每一种能力都有自研 CLI 子命令。不建设常驻 watcher、自动巡检平台或默认触发的监控任务。

## 本次已实现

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
- 源码工具在 Linux/macOS 上的实际运行及真实 Linux/macOS 节点验证；不要把编译通过当成运行验证。
- 企业代理、私有 CA、权限变化、Controller 重启和构建被删除的试点。
- 至少 3 个独立用户试用，测量安装到首个有效构建的时间、节点接入与环境变更耗时、流水线修复成功率和人工定位时间。
- 用户确认 LICENSE、公开 Release 和社区发帖账号/最终内容。

## 有证据才继续扩展

优先研究 JCasC live/source 差异和插件原生验证，补齐空集合、supplementary files、Secret Source 与 reload 的实际契约。当前 config.xml 的计划机制不等同于 JCasC 语义 diff，不能以简单文本比对替代。

节点远程命令、环境变量有效值推断、JJB provider、后台事件服务与 MCP adapter 延后；普通管理功能优先调用 jk/官方 CLI。对既有工具的通用缺陷优先准备可复现测试与上游贡献。

[历史社区参与草稿](history/2026-09-05-community-participation-drafts.zh-CN.md)在 `docs/history/`；所有对外能力描述必须以当前验证记录为准。
