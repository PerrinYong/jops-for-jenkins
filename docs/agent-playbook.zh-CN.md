# Jenkins 操作速查

[English](agent-playbook.md) | 简体中文

按需查一行。默认只读。写入前确认目标和副作用。下表省略 `jops` 前缀，示例值换成项目实参。

按当前 Skill 指引选择 CLI。使用命名连接时，每条在线命令都带 `--profile NAME`。首次连接用 `doctor --profile NAME JOB`，Windows DPAPI 用 `tools/invoke-jops.ps1 -- <command>`。参数只传非机密值。

## 查构建

| 已知 | 直接执行 | 看什么 |
|---|---|---|
| Job、分支、版本 | `run find --param BRANCH=main --param VERSION=1.2 team/app` | `latest` 看最新匹配，`previousSuccess` 仅供追溯 |
| 构建号 | `run report team/app 42` | 终态、SCM、阶段证据、归档链接 |
| 失败编号 | `run diagnose --max-bytes 8192 team/app 42` | 首个失败阶段、日志尾部。另查外部回执 |
| 卡在队列 | `queue list` → `node doctor worker-1` | 排队原因、标签、离线、执行槽 |
| 客户端中断 | `run watch --changes-only --file ticket.json` | 追原 queueId，禁止重发 |

## 构建与交付

1. 查目标提交的 Jenkinsfile。确认只编译、出包或发布，列清仓库写入、上传、标签。
2. 核对 Jenkinsfile 来源分支、目标 SHA 和子模块指针。多节点锁同一 SHA。
3. `run preflight --node worker --param BRANCH=main --param VERSION=1.2 team/app` → 查 Job 排队状态 `inQueue` 和可见窗口内的 `running`。复用前核对范围、参数、SHA。空结果不能证明未触发。
4. 已授权且需新建时执行 `run trigger --apply --follow --progress stages --out new-ticket.json --param BRANCH=main --param VERSION=1.2 team/app`。显式补齐项目范围和发布开关。
5. `run report --match '*manifest*.json' team/app 42` → 核实各节点实际检出。交付时按项目契约回读清单、包和符号，核对批次、大小、SHA-256、下载地址、仓库 revision、上传回执和标签。

**交付**　构建链接 · 结果 · 实际 SHA · 版本/批次 · 制品 URL/大小/哈希 · 外部写入 · 未验证项

## 配置与维护

| 场景 | 最短处理路径 |
|---|---|
| 私网超时或 502 | `connection inspect` → `connection test` 查代理。允许直连时加 `--no-proxy`。POST 超时先查写入结果 |
| 登录失败 | `auth check team/app`。优先复用受保护的 API Token。401 核对身份，403 查权限及 crumb 提示。无需为每个 Agent 新建 Token |
| 参数未出现 | `job inspect team/app` 看 `parameters` → 查 SCM 分支及参数注册位置。禁止为刷新参数误发生产包 |
| 新建或修改 Job | 新建用 `job render-scm`，更新用 `job export` 私存 XML 并改副本。执行 `job plan` → 授权后 `job apply` → 回读差异。更新须留快照 |
| 节点在线，构建缺工具 | 在实际执行节点核对服务账号、PATH、工具版本和目录权限。跨节点分别验证 Git、SVN 连通性 |
| 配置归属 | 工具链归节点，项目路径归流水线，可选输入归参数，秘密归 Credentials，仅在使用阶段绑定 |
| 调整流水线 | 按检出、环境、平台编译、组装、校验、交付拆 stage。保留依赖顺序和产物身份 |
| 多节点构建慢 | 独立任务并行，共享工作副本串行。全量重编时保留 Git 对象，仅清理专用工作区的旧输出，复核依赖哈希，比较冷、热检出耗时 |
| 成功却无包 | 查实际参数 → 跳过的组包阶段 → 归档规则 → 外部 manifest。仅编译成功不能交付 |
| 发布中断 | 先查提交、上传、标签各自结果。只续缺失步骤，身份或哈希不符即停 |
| 发布已验收批次 | 项目支持时固定原批次和仓库 revision，校验原包后发布。禁止静默重编、覆盖旧包或移动标签 |

[命令与恢复](operations.zh-CN.md) · [认证](authentication.zh-CN.md) · [节点与多平台](production-practices.zh-CN.md) · [配置维护](maintenance.zh-CN.md) · [深入 API](http-api.zh-CN.md)
