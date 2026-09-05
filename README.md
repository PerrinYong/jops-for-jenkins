# Jenkins Harness

面向 LLM Agent 的 Jenkins 运维知识与工具库。核心边界很简单：文档提供决策所需的信息，`jops` 通过 Jenkins HTTP API 提供确定性工具，Skill 负责可选的复用包装。

项目不要求 MCP，也不使用浏览器自动化操作 Jenkins。

## 当前最小闭环

- `jops capabilities`：输出机器可读的能力注册表。
- `jops discover`：探测 Jenkins 版本、身份、Remote API 与 Crumb Issuer。
- `jops api`：调用任意相对 HTTP endpoint；预先发送 Basic Auth，拒绝隐式重定向，并在需要时自适应获取 crumb。
- `skills/jenkins-ops`：供 Codex 等 Agent 复用的操作与安全知识。

首版刻意不包含 Job/Node/JCasC 写入、凭据管理、插件安装和任意 Groovy。它们需要先建立统一的 `plan -> apply -> verify -> rollback` 语义。

## 快速开始

```powershell
go build -o bin/jops.exe ./cmd/jops

$env:JENKINS_URL = "https://jenkins.example.com"
$env:JENKINS_USER = "automation-user"
$env:JENKINS_TOKEN = "<api-token>"

./bin/jops.exe discover
./bin/jops.exe capabilities
./bin/jops.exe api '/api/json?tree=nodeName,mode,numExecutors'
```

Token 只能通过 `JENKINS_TOKEN` 或 `--token-file` 提供，CLI 不提供 `--token`，避免 Secret 出现在进程参数和 shell history 中。匿名可读实例可以只设置 `JENKINS_URL`。

通用请求示例：

```powershell
# 读取节点状态
./bin/jops.exe api '/computer/api/json?tree=computer[displayName,offline,temporarilyOffline]'

# POST 属于外部写入；确认目标 Job 的副作用后再执行
./bin/jops.exe api --method POST '/job/example/build'
```

## 设计原则

接口选择顺序：官方 Remote API，声明式配置（JCasC/Jenkinsfile），对象 `config.xml`，官方 Jenkins CLI，插件公开 API，经过兼容测试的内部 endpoint，最后才是 Script Console。

高层能力必须比原始 HTTP 更安全，而不是仅把 endpoint 换一个名字。配置型能力必须具备 plan、并发修订检查、apply 后重新读取验证和可恢复快照。

架构边界见 [docs/architecture.md](docs/architecture.md)，研发顺序见 [docs/roadmap.md](docs/roadmap.md)。

## 已核验技术基线（2026-09-05）

- Jenkins 当前 LTS 为 `2.568.3`（2026-09-02）；官方 Remote API 支持 JSON/XML、构建触发、Job 创建/复制及 `depth` 查询。
- Jenkins 官方建议脚本客户端使用 API Token；Basic Auth 必须从第一次请求就发送。API Token 请求免 CSRF crumb，用户名密码请求通常需要 crumb 与 session cookie。
- 优先研究而非立即 fork 的三个项目：[`avivsinai/jenkins-cli` (`jk`) v0.0.36](https://github.com/avivsinai/jenkins-cli)、[Jenkins Configuration as Code](https://github.com/jenkinsci/configuration-as-code-plugin)、[`jenkins-job-builder` 6.5.0](https://pypi.org/project/jenkins-job-builder/6.5.0/)。

依据：Jenkins [Remote Access API](https://www.jenkins.io/doc/book/using/remote-access-api/)、[scripted client authentication](https://www.jenkins.io/doc/book/system-administration/authenticating-scripted-clients/)、[CSRF protection](https://www.jenkins.io/doc/book/security/csrf-protection/)、[Script Console](https://www.jenkins.io/doc/book/managing/script-console/) 与 [LTS changelog](https://www.jenkins.io/changelog-stable/)。

## 开发

```powershell
gofmt -w .
go test ./...
go vet ./...
go build ./cmd/jops
```

当前未代替项目所有者选择开源许可证；对外发布前必须补充明确的 `LICENSE`。
