# Jenkins Harness

面向 LLM Agent 的 Jenkins CI/CD 维护能力库：用文档说明边界，用 API、声明式配置和确定性工具完成安装、配置、编排及按需故障迭代，用 Skill 跨项目复用。

主要工作流是：了解现状 → 修改配置/流水线 → 确认后执行 → 根据结果分析 → 修正并验证。不是 Agent 常驻监督平台；日常调度和告警仍由 Jenkins 及已有系统承担。只有本次任务需要等待结果时才使用 `run watch`。

安装、Controller/节点环境、Job/Pipeline 创建与任务编排从 [维护手册](skills/jenkins-ops/references/maintenance.md) 开始。[生产实践基线](docs/production-practice-baseline.md) 总结了静态跨平台节点、私有 SCM、代理、插件、发布副作用和产物所有权的实战约束。HTTP 错误被误判为成功、配置漂移和失败证据不完整是维护时需要解决的问题；[公共调研](docs/research/2026-09-05-ecosystem-and-demand.md) 是证据来源，不代替用户对产品用途的定义。

## 可以使用的闭环

- `discover`：查询身份、Core 版本、插件清单；权限不足返回 unknown/inaccessible，不猜测功能不存在。
- `job render`：在本地将 Jenkinsfile 转为 sandboxed inline Pipeline XML，不连接 Jenkins；配合 `job plan/apply` 创建任务。SCM-backed Job 继续编辑其仓库中的 Jenkinsfile，不应被转换成 inline Job。
- `job render-scm`：在本地生成受限的 Pipeline-from-SCM GitSCM XML，支持 credential ID、branch、Jenkinsfile 路径和递归子模块；仍通过 `job plan/apply/verify` 写入。
- `connection inspect` / `--no-proxy`：离线检查代理选择，或让当前请求显式直连；用于识别私网 Controller 被主机代理截获的故障。
- `run trigger/watch`：触发前预留 ticket 文件，保存 queueId；JSONL checkpoint 可恢复到同一 build。Queue 404 时在最近 100 次构建中按 queueId 查找，找不到则报告未知，绝不猜 lastBuild。
- `run diagnose`：直接按服务器字节位置读取日志尾部；默认 64 KiB，附构建结果、artifact 元数据、可用的测试和 stage 证据。每项来源明确 available/unavailable/inaccessible/truncated/unknown。
- `job plan/apply/verify`：支持创建与更新。计划绑定 Controller、Job、原配置 SHA 和目标文件 SHA；应用前检查漂移，更新前保存快照，写后读取并比较 XML 结构。
- `api`：有界 HTTP 调用；支持文件/stdin 请求体、自定义 CA、代理环境变量、超时、只读请求有限重试。写操作必须显式 `--apply`。

普通 context/keychain、凭据、插件管理等优先复用 [jk](https://github.com/avivsinai/jenkins-cli) 和官方工具。没有新建 MCP、后台服务或任意 Groovy 执行层。完整命令以 `jops capabilities` 和子命令 `-h` 为准。

## 构建与连接

安装 Go 后在仓库根目录执行：

```powershell
go build -o bin/jops.exe ./cmd/jops
$env:JENKINS_URL = "https://jenkins.example.com/jenkins"
$env:JENKINS_USER = "automation-user"
# 在当前进程环境或受保护文件中提供 API Token；不要把真实 Token 写入历史、文档或聊天。
./bin/jops.exe discover --token-file C:/private/jenkins-token.txt
```

也支持 `JENKINS_TOKEN`。不提供命令行 `--token`。自签/企业 CA 使用 `--ca-file` 或 `JENKINS_CA_FILE`；代理使用 Go 标准 `HTTPS_PROXY/HTTP_PROXY/NO_PROXY`。显式改变 `--url` 时确认当前凭据属于该 Controller。所有选项必须放在位置参数之前。

私网连接异常时先检查路由，不会发出网络请求：

```powershell
./bin/jops.exe connection inspect --url http://jenkins.internal.example:8080
./bin/jops.exe discover --url http://jenkins.internal.example:8080 --no-proxy
```

## 触发、恢复与诊断

确认 Job 的部署/发布副作用后执行：

```powershell
./bin/jops.exe run trigger --apply --out ticket.json --param BRANCH=main team/app
./bin/jops.exe run watch --file ticket.json --checkpoint events.jsonl --wait 20m

# 进程中断后读取最后一个完整 checkpoint；不会重新触发构建。
./bin/jops.exe run watch --resume events.jsonl --checkpoint resumed.jsonl

# 已知构建号时可直接监听和收集证据。
./bin/jops.exe run watch team/app 128
./bin/jops.exe run diagnose --max-bytes 65536 --out evidence.json team/app 128
./bin/jops.exe run log --start 0 --max-bytes 4096 team/app 128
```

`--out`、`--checkpoint` 和 `--snapshot` 只创建新文件，已有文件不会覆盖。日志 `next` 采用 Jenkins 的服务端字节游标；超过预算时保留原 `start` 并标记 truncated，不能把 `serverEnd` 当作“已经消费的位置”。诊断包主动读取尾部，`start > 0` 表示省略了前文。它不是全量日志归档器。

退出码：0 完成；1 请求/验证错误；2 用法错误；3 构建以非 SUCCESS 结果完成；4 监听超时或被中断。监听超时不会停止服务器上的构建。触发后发生网络错误可能意味着结果未知，不要自动重试触发。

## 配置计划与恢复

```powershell
# 从 Jenkinsfile 创建 inline Pipeline：只生成文件，尚未创建 Job。
./bin/jops.exe job render --file Jenkinsfile --out new-pipeline.xml
./bin/jops.exe job plan --create --file new-pipeline.xml --out create-plan.json team/new-app

# 从 SCM 加载 Jenkinsfile；凭据只引用 Jenkins credential ID。
./bin/jops.exe job render-scm --scm-url ssh://git@git.example.com/team/repository.git --credentials-id team-git-ssh --branch '*/main' --script-path ci/Jenkinsfile --recursive-submodules --parent-credentials --out new-scm-pipeline.xml
./bin/jops.exe job plan --create --file new-scm-pipeline.xml --out scm-create-plan.json team/new-scm-app

# 原始 XML 可能包含敏感配置，只导出到自己管理的私密目录。
./bin/jops.exe job export --sensitive-output --out C:/private/current.xml team/app
# 编辑副本 desired.xml，或使用 JJB 等工具生成它。
./bin/jops.exe job plan --file C:/private/desired.xml --out plan.json team/app
./bin/jops.exe job apply --apply --file plan.json --snapshot C:/private/before.xml

# 新建 Job：父 Folder 必须已存在。
./bin/jops.exe job plan --create --file C:/private/new-job.xml --out another-create-plan.json team/another-app
./bin/jops.exe job apply --apply --file another-create-plan.json

# 恢复也是一项新变更，重新读取当前状态再生成计划。
./bin/jops.exe job plan --file C:/private/before.xml --out recovery.json team/app
./bin/jops.exe job apply --apply --file recovery.json --snapshot C:/private/pre-recovery.xml
```

计划只展示字段路径、增删改和内容摘要，不输出 XML 明文。恢复快照保留原始 XML，因此必须保护目录 ACL，不能提交到仓库。Jenkins 可能补默认字段、改写插件版本或归一化配置，此时返回 `verification-required` 和差异，**不是成功**。检查真实配置并认可归一化后，用 `job verify --expected-sha <已审阅的 actualSha> <job>` 校验。

SHA 检查不是服务端原子锁：最后一次 GET 与 POST 之间仍存在并发窗口。不要并行运行多个配置写入者。工具不承诺事务、自动回滚或识别所有插件语义。

## 插件与环境操作

`node list/inspect`、`queue list`、`plugin inventory` 提供只读现场信息。`jcasc schema/check` 已通过 JCasC 2121.v86fe99d4b_b_a_b_ 的真实测试，仍按版本相关的实验性适配管理。`check` 需要 Administer，不会 reload；不能将它当成已支持的 JCasC plan/apply 或任意插件无副作用保证。

安装、Node、环境变量和凭据的现有工具路径见 [操作手册](skills/jenkins-ops/references/operations.md)。不要根据静态配置推断动态 Jenkinsfile 的最终环境变量值。

## 验证与支持范围

```powershell
go test ./...
go vet ./...
go build ./cmd/jops
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/test-real-jenkins.ps1
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/test-real-jenkins.ps1 -WithPlugins
```

真实验收脚本下载并校验 JRE 和 Jenkins WAR，使用随机 loopback 端口、独立 JENKINS_HOME，运行后停止自己启动的进程；只针对有专用 fixture 标记的 Controller 写入。证据目录保留于已忽略的 `.local/`。

已实测：Windows、Temurin 21、Jenkins 2.568.3、子路径、Core Freestyle Job 的创建/更新/漂移拒绝/恢复、SUCCESS 和 FAILURE、Queue→Build、日志及缺失插件。
插件组合已实测：62 个固定版本插件；JCasC 创建独立 Windows Node、Controller executors=0、WebSocket 接入、全局/节点/Job 环境、inline 与 SCM Pipeline 创建/更新、失败分析/修复复跑、JUnit/artifacts/stages、单 executor 上下游任务编排。
契约测试覆盖：Queue 404 恢复、395 MiB 虚拟日志尾部失败、截断游标、重定向、路径逃逸、写入不重放、输出脱敏、checkpoint 断行。

尚未验证：真实 Multibranch SCM 索引、macOS/Linux Jenkins 节点、企业 SSO/front-door、生产负载和真实用户节省的时间。当前是维护场景可复现验收的候选版本，不宣称上述场景已达到生产成熟度。

技术基线、决策及已知限制见 [架构](docs/architecture.md)、[交付记录](docs/acceptance.md)、[路线](docs/roadmap.md)。`skills/jenkins-ops` 包可独立分发，工具需要另外构建并放到 PATH。

项目尚未选定开源许可证；正式开源发布前需要补充 LICENSE。尚未发布 Release 或自动发布社区消息。
