# Operations

此 Skill 可独立分发；下列命令假设 jops 已在 PATH。选项放在位置参数前。凭据来自进程环境或 --token-file。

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

## 安装、节点与环境变量：复用既有工具

- Controller 安装按 [官方安装文档](https://www.jenkins.io/doc/book/installing/) 选 WAR、Docker 或包管理器。固定 Core/JDK/插件版本并校验下载；主机部署是独立于 Jenkins API 的步骤。发布环境保留认证、TLS、备份并把 Controller executors 设为 0；仓库 tests/e2e fixture 只用于 loopback 临时实例。
- 插件由 [Plugin Installation Manager](https://github.com/jenkinsci/plugin-installation-manager-tool) 或已有部署系统管理。先用 `plugin inventory` 记录现状，再审阅 plugins.txt 的变更；安装/重启前确认。jops 没有运行时插件安装引擎。
- 静态 Node、globalNodeProperties 和工具配置优先使用 [JCasC](https://github.com/jenkinsci/configuration-as-code-plugin)。`jcasc schema` 与 `jcasc check --file jenkins.yaml` 依赖具体插件版本，属于实验接口，check 不是 apply。
- 节点主机上的软件安装、服务和文件权限交给 SSH/WinRM/配置管理工具；Node 的 Jenkins 连接与在线状态用 `node inspect <name>` 验证。不要以 Controller 文件路径推断 Windows/macOS Node 的工具链。
- 环境变量至少区分：Controller 进程、Jenkins 全局、Node 属性、Jenkinsfile environment/withEnv、Build parameters、Credentials Binding。Jenkinsfile 可以动态覆盖，静态扫描不能可靠给出最终来源；需要实际诊断 Pipeline 在授权的 Node 上检查选定非机密值。
- 凭据优先使用已有 secret provider、JCasC secret reference 或 [jk](https://github.com/avivsinai/jenkins-cli) 的已支持命令。只查 ID/type/scope 等 metadata，不尝试经 Script Console 解密。
- 官方 [Jenkins CLI](https://www.jenkins.io/doc/book/managing/cli/) 提供其它运维命令。先从对应实例获取 help，再按所需权限和副作用执行；jops 不应通过猜测内部 UI endpoint 扩充功能表。
