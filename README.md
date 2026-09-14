# Jenkins Harness

Jenkins 配置、构建和维护能力库。它由一份根 [SKILL.md](SKILL.md) 统一路由，用维护文档提供决策信息，用确定性工具调用 Jenkins API、JCasC、Jenkinsfile、`config.xml` 和官方 CLI。

项目服务于一次完整的维护闭环：了解现状 → 找到配置所有者 → 生成或最小修改配置 → 审阅并确认 → 执行 → 回读验证 → 根据真实构建证据迭代。它不是常驻监督平台，也不要求 MCP 或浏览器自动化。

## 结构

```text
SKILL.md              唯一能力入口；根据维护情景路由
docs/                 唯一知识源：维护、API、安全、生产实践与证据
tools/jops/           Jenkins 确定性操作工具及其单元测试
examples/             可按实际实例改造的 JCasC 和 Jenkinsfile
tests/e2e/            隔离 Jenkins fixture、插件锁和真实验收
tests/contracts/      机器可读输出契约
```

目录按用途分类，不再按“CLI 产品”“Skill 分发包”和“打包产物”维护三套结构。命令帮助与 `SKILL.md` 是能力入口；不再另设需要同步维护的 capability registry。

## 首选：从受保护的 PSCredential 调用

Windows 本机 Agent 首选使用 `tools/invoke-jops.ps1`。它从 `Export-Clixml` 保存的 DPAPI 加密 `PSCredential` 读取共享 Jenkins 登录凭据，每次操作重新认证，调用结束后恢复环境。API Token 不是默认要求，也不需要为每个 Agent 单独创建。

在不提交的 `.local/jenkins-connection.psd1` 中配置连接信息：

```powershell
@{
    JenkinsUrl = 'https://jenkins.example.com/'
    CredentialPath = 'C:\private\jenkins-admin.credential.xml'
}
```

调用时只传普通命令参数，不在命令中设置密码或 Token：

```powershell
tools/invoke-jops.ps1 -- discover --no-proxy
tools/invoke-jops.ps1 -- node inspect --no-proxy windows-native
```

也可以通过 `-JenkinsUrl`、`-CredentialPath` 或环境变量 `JENKINS_URL`、`JENKINS_CREDENTIAL_PATH` 覆盖本地连接文件。完整的凭据类型、跨平台后备方案和安全边界见 [Jenkins 认证](docs/authentication.md)。

## 直接使用源码

需要 Go 1.24 或更新版本，但不要求预先构建、安装或打包。无法使用 Windows DPAPI 启动器时，从受保护环境提供通用认证秘密：

```powershell
$env:JENKINS_URL = "https://jenkins.example.com/jenkins"
$env:JENKINS_USER = "automation-user"
$env:JENKINS_AUTH_SECRET = Get-Content C:/private/jenkins-auth-secret.txt -Raw

go run ./tools/jops discover
go run ./tools/jops node list
go run ./tools/jops plugin inventory
```

也可以对每次调用使用 `--auth-secret-file`。该秘密可以是 Controller 支持的账号密码或 API Token；工具不提供接受秘密字面值的参数。`JENKINS_TOKEN` 和 `--token-file` 只保留向后兼容。企业 CA 使用 `--ca-file` 或 `JENKINS_CA_FILE`；代理使用 `HTTP_PROXY`、`HTTPS_PROXY` 和 `NO_PROXY`。

私网访问异常时先离线检查路由；它不会发送网络请求：

```powershell
go run ./tools/jops connection inspect --url http://jenkins.internal.example:8080
go run ./tools/jops discover --url http://jenkins.internal.example:8080 --no-proxy
```

## 高频闭环

### 创建 Pipeline

```powershell
# Inline Pipeline
go run ./tools/jops job render --file Jenkinsfile --out desired.xml

# 单分支 Pipeline from SCM；只引用 Jenkins credential ID
go run ./tools/jops job render-scm --scm-url ssh://git@git.example.com/team/repository.git --credentials-id team-git-ssh --branch '*/main' --script-path ci/Jenkinsfile --recursive-submodules --parent-credentials --out desired.xml

go run ./tools/jops job plan --create --file desired.xml --out plan.json team/app
# 审阅计划并确认目标副作用后：
go run ./tools/jops job apply --apply --file plan.json
```

`render-scm` 只生成受限的单分支 GitSCM XML，不测试凭据、不执行 checkout、不安装插件、不创建父 Folder。已有 Job 必须 export 后做最小修改，不能用模板覆盖未知 plugin fields、triggers 和 properties。

### 修改并恢复 Job

```powershell
go run ./tools/jops job export --sensitive-output --out C:/private/current.xml team/app
go run ./tools/jops job plan --file C:/private/desired.xml --out plan.json team/app
go run ./tools/jops job apply --apply --file plan.json --snapshot C:/private/before.xml
```

Plan 绑定 Controller、Job、原配置 SHA 和目标文件 SHA。应用前检查漂移，更新前创建不覆盖的快照，写后回读比较 XML 结构。Jenkins 归一化配置时返回 `verification-required`，不能仅凭 HTTP 2xx 宣称成功。SHA 检查不是服务端原子锁，配置写入应保持单写者。

### 执行与按需诊断

```powershell
go run ./tools/jops run trigger --apply --out ticket.json --param BRANCH=main team/app
go run ./tools/jops run watch --file ticket.json --checkpoint events.jsonl --wait 20m
go run ./tools/jops run diagnose --max-bytes 65536 --out evidence.json team/app 128
```

触发前先预留 ticket；Queue 过期后按 `queueId` 在有界历史中恢复关联，绝不猜 `lastBuild`。日志按 Jenkins 服务端字节游标有界读取；截断时不会把未消费位置当成完成。已有失败直接 `run diagnose`，无需先启动 watch。

退出码：0 完成；1 请求或验证错误；2 用法错误；3 Jenkins 构建以非 SUCCESS 结束；4 客户端观察超时或中断。退出码 4 不会取消服务器构建。

## 文档路由

- [项目接入契约](docs/project-integration.md)：区分通用能力、组织基础设施与项目专属配置，并给出新会话接管清单。
- [维护生命周期](docs/maintenance.md)：安装、升级、节点、环境、Job 和任务编排。
- [Jenkins 认证](docs/authentication.md)：共享凭据、DPAPI 启动器、认证秘密类型和跨平台后备方案。
- [操作闭环](docs/operations.md)：配置 plan/apply、Build ticket、恢复和诊断。
- [HTTP API](docs/http-api.md)：认证、Crumb、路径、代理、日志和 Queue 状态。
- [安全边界](docs/safety.md)：写入分级、Secret 和 Script Console 边界。
- [生产实践](docs/production-practices.md)：静态多平台节点、SCM、产物和部分发布失败。
- [架构](docs/architecture.md)、[验收证据](docs/acceptance.md)、[路线](docs/roadmap.md)：能力边界和未验证场景；`docs/history/` 保存历史调研和社区草稿。

## 验证

```powershell
gofmt -w ./tools/jops
go test ./...
go vet ./...
go build -o .local/build/jops ./tools/jops
python -m pip install jsonschema==4.26.0
python tests/validate_contracts.py

# 隔离真实 Jenkins；联网下载并校验 JRE、WAR 和可选插件。
powershell -NoProfile -ExecutionPolicy Bypass -File tests/e2e/test-real-jenkins.ps1
powershell -NoProfile -ExecutionPolicy Bypass -File tests/e2e/test-real-jenkins.ps1 -WithPlugins
```

真实验收只连接脚本创建的 loopback Controller，并要求 fixture 标记。当前已验证范围和未验证边界以 [验收证据](docs/acceptance.md) 为准，不能从单元测试推断企业 SSO、真实私有 SCM、Linux/macOS 节点或生产负载已经成熟。

项目尚未选定开源许可证，也未发布 Release 或自动发布社区消息。
