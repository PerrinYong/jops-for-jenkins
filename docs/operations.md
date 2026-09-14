# Operations

以下示例将工具缩写为 `jops`。Windows 本机 Agent 首选通过 `tools/invoke-jops.ps1 -- <command>` 调用；无法使用启动器时，在仓库根目录使用 `go run ./tools/jops`，通过受保护环境或 `--auth-secret-file` 提供通用认证秘密。认证方案见 [Jenkins 认证](authentication.md)。选项放在位置参数前。

## 闭合构建反馈

1. 用 `discover`、`queue list`、`node list` 确认能访问实例及执行资源；读不到插件清单不等于没安装插件。
2. 确认目标 Job 副作用后：`jops run trigger --apply --out ticket.json team/app`。非机密参数用 `--param NAME=VALUE`，Secret 用 Job 内的 Credentials Binding，不通过 CLI 参数传。
3. `jops run watch --file ticket.json --checkpoint events.jsonl --wait 20m`。中断后用 `--resume events.jsonl`。新的 checkpoint 使用新文件名。
4. Exit 3 表示 Jenkins 构建非 SUCCESS；exit 4 仅代表客户端超时/中断，服务器上的构建仍可能运行。
5. `jops run diagnose --max-bytes 65536 team/app 128` 收集日志尾部、测试、stage 和 artifact 元数据。来源 unavailable 可能是插件缺失、无报告或路径不可见，不等于“测试通过”。

Ticket 写入失败、Location 不合法或提交时断网：先查询 queue/build，不能自动再次 trigger。Queue 记录消失时，只按同一 Job 的 queueId 恢复；最近 100 个构建中无匹配则返回未知。

## Job 配置

`job export --sensitive-output --out <private.xml> <job>` 将原始 XML 保存在私密文件。对副本做最小编辑，保留未知插件字段；也可把 Jenkins Job Builder 的 `test` 输出 XML 作为输入，避免再开发一套 Job DSL。

`job plan --file desired.xml --out plan.json <job>` 只读当前配置。新建加 `--create`，父 Folder 需已经存在。计划提供字段路径、增删改和摘要，不回显敏感值。

审阅后 `job apply --apply --file plan.json --snapshot <private-before.xml>`。变更前发生漂移会被拒绝，GET 与 POST 之间的并发窗口仍存在，需单写者。Jenkins 补默认值等变化会返回 verification-required；检查差异、读取真实结果后，才可用 `job verify --expected-sha <已审阅的 actualSha> <job>` 确认。

恢复用 before.xml 重新生成计划，再 apply。不要直接盲目上传旧快照，也不要对创建操作自动 delete 作为“回滚”。

安装、节点接入和环境变量的配置所有权与操作流程只在[维护生命周期](maintenance.md)维护；静态多平台节点、SCM 和发布约束见[生产实践](production-practices.md)。本页只定义 `jops` 已实现的 Job 与 Build 闭环，避免形成第二套手册。
