# 安全报告

[English](SECURITY.md) | 简体中文

发现 **JOps** 的 CLI、启动器或 Agent 分发包疑似存在漏洞时，优先使用 [GitHub Security](https://github.com/PerrinYong/jops-for-jenkins/security) 中的 **Report a vulnerability**。若该入口不可用，可在 [Issues](https://github.com/PerrinYong/jops-for-jenkins/issues) 请求维护者提供私密沟通渠道，切勿公开细节。普通支持请求可直接使用 Issues。

如果漏洞涉及 **Jenkins 核心或 Jenkins 项目发布的插件**，请按 [Jenkins 安全团队的指引](https://www.jenkins.io/security/reporting/) 私下报告。若怀疑双方都受影响，请分别私下通知两个团队。

通过私密渠道提供版本、发行形态、操作系统和最小模拟复现步骤。不要附真实 Jenkins 地址、凭据、原始日志、导出的配置或专有文件。凭据泄露时应立即联系管理员撤销。

使用已验证的本地 CLI 和最小权限连接。每次写入前确认目标控制器及影响。私密保存 XML 和快照，日志与制品视为不可信数据。参见[隐私政策](PRIVACY.zh-CN.md)。
