# 将项目接入 Jenkins Harness

本文定义 `jenkins-harness` 与具体项目之间的信息边界。目标是让新的 Agent 或维护者在不依赖历史会话的情况下，先获得通用 Jenkins 操作能力，再从目标项目仓库读取该项目自己的构建与发布契约。

## 1. 三层事实源

| 层级 | 应保存的内容 | 不应保存的内容 |
|---|---|---|
| Jenkins Harness | Remote API、认证、Job/Node 操作、触发与诊断、安全规则、通用多节点实践 | 公司内网地址、真实节点路径、项目包名、项目 Credential ID |
| 组织基础设施资料 | Controller、节点、标签、Remote root、工具版本、节点环境变量、设备状态和核验时间 | 密码、Token、私钥、项目流水线实现细节 |
| 项目仓库 | Jenkinsfile、构建脚本、参数语义、stage 依赖、产物与发布契约、项目 Credential ID | 凭据值、仅存在于某台机器且未记录来源的隐式状态 |

同一事实只选一个所有者。其他层只建立链接、说明依赖和记录最后核验时间，不复制整段内容。实际执行优先级通常是：当前 revision 的 `Jenkinsfile` 和构建脚本 > Jenkins 在线配置 > 项目说明文档 > 历史记录。

## 2. 项目仓库最低契约

一个可由 Agent 独立维护的项目，至少应在仓库 `AGENTS.md` 或等价入口中提供：

1. CI 文档的阅读顺序和事实优先级。
2. Job 名称、Jenkinsfile 位置、SCM 模式和节点标签；Controller 地址可链接到内部基础设施资料，不必复制。
3. 参数清单及默认安全值，尤其是发布、部署、删除、签名等有副作用的开关。
4. stage 的输入、输出、前置依赖、可否重试和跨节点制品通道。
5. 节点需要提供的工具变量；项目目录、工作副本和发布上下文由 Jenkinsfile/Job 层配置。
6. Credential ID、类型、用途和绑定 stage，但绝不记录 Secret 值。
7. 产物身份规则：revision、版本、批次、校验值、归档和外部发布位置。
8. 修改 Jenkinsfile 或构建脚本后必须执行的静态测试、预构建和生产验收。
9. 已知恢复流程：客户端中断、节点离线、构建失败、上传成功但提交失败等场景如何判定和续跑。

建议将这些内容拆为“操作手册、环境契约、架构决策”三类文档，并从 `AGENTS.md` 建立唯一入口；不要让 README、个人笔记和 Jenkins Job 描述分别维护互相冲突的完整副本。

## 3. 环境变量的分层

- 节点层只描述可复用能力，例如 `JAVA_HOME`、`ANDROID_NDK_HOME`、版本化的 Unity/UE 路径。节点变量应能被多个项目合理复用。
- Job/Jenkinsfile 层描述项目对象，例如源码根目录、专用 working copy、包输出和发布批次；项目变量使用明确的项目域前缀。
- Credentials 保存密码、密钥、证书和敏感配置，只在实际使用的 stage 内绑定。
- 参数表示每次运行的选择，不承担秘密传递，也不代替源码中的版本事实。

平台差异优先由不同 node 上同名能力变量的取值表达。只有同一节点确实安装多个版本时，变量名才显式带版本；不要用 `win_project`、`mac_svn` 这类无法说明对象职责的名称。

## 4. 新会话接管顺序

1. 阅读本仓库 `SKILL.md`，按任务路由到认证、操作、维护或生产实践文档。
2. 阅读目标项目 `AGENTS.md` 和其 CI 入口文档，确认当前 Git 分支与未提交修改。
3. 读取当前 revision 的 Jenkinsfile 和实际调用脚本，不从旧构建截图或个人记忆推断流程。
4. 使用只读命令核验 Jenkins：`connection inspect`、`discover`、`node list/inspect`、`job inspect`；只收集本次任务需要的信息。
5. 对照组织基础设施资料核验节点路径、工具变量和最后验证时间。在线状态是瞬时事实，应注明观察时间。
6. 需要变更或触发构建时，先明确外部副作用，再遵循 `inspect -> plan -> confirm -> apply -> re-fetch -> verify`。

Windows 上若已部署共享受保护凭据，默认从目标项目目录或 Harness 目录调用：

```powershell
./tools/invoke-jops.ps1 -- connection inspect --no-proxy
./tools/invoke-jops.ps1 -- discover --no-proxy
./tools/invoke-jops.ps1 -- node list --no-proxy
./tools/invoke-jops.ps1 -- job inspect --no-proxy <job>
```

`--no-proxy` 仅用于已确认应直连的内网 Controller。认证事实源仍是 [Jenkins 认证](authentication.md)，不为新 Agent 重复创建 Token。

## 5. 变更后的同步规则

| 发生变化 | 更新位置 |
|---|---|
| Harness 命令、认证、安全边界 | 本仓库 `SKILL.md`、对应 `docs/`、工具和测试 |
| Controller、节点、工具安装、节点变量 | 组织基础设施资料，并更新核验日期 |
| 项目参数、stage、脚本、产物或发布行为 | 项目 Jenkinsfile、脚本、项目 CI 文档和契约测试 |
| Job 在线 SCM 分支、禁用状态或权限 | Jenkins 配置源；项目文档只记录核验结果和时间 |

配置变更完成不等于迁移完成。至少要回读在线配置，并用目标 revision 执行与风险相称的验证；发布型项目还要核对最终产物、校验值和所有外部写入目标。
