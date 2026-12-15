# Jenkins 认证

[English](authentication.md) | 简体中文

本文是 `jenkins-harness` 的认证方案事实源。其他文档只引用这里，不另行定义一套默认路径。

## 默认方案

Windows 本机 Agent 默认复用经批准的共享 Jenkins 登录凭据，并通过 `tools/invoke-jops.ps1` 执行操作：

1. 登录凭据以 PowerShell `PSCredential` 保存到 `Export-Clixml` 生成的 DPAPI 加密文件中。
2. 不提交的 `.local/jenkins-connection.psd1` 只记录 Jenkins URL 和凭据文件路径，不保存密码。
3. 启动器在每次调用时读取凭据，启动一个新的 `jops` 进程，并通过 `JENKINS_AUTH_SECRET` 临时传递认证秘密。
4. 调用完成后恢复进程环境，不持久化明文密码、HTTP Cookie 或 Crumb。

`.local/jenkins-connection.psd1` 示例：

```powershell
@{
    JenkinsUrl = 'https://jenkins.example.com/'
    CredentialPath = 'C:\private\jenkins-shared.credential.xml'
}
```

调用示例：

```powershell
tools/invoke-jops.ps1 -- discover --no-proxy
tools/invoke-jops.ps1 -- node inspect --no-proxy windows-native
```

在 PowerShell 会话中直接调用脚本时保留上面的 `--`。若从其他进程使用 `powershell.exe -File` 或 `pwsh -File`，省略独立的 `--`，例如 `pwsh -File tools/invoke-jops.ps1 run find --no-proxy team/app`。相对输出路径从 Harness 根目录解析。

启动器按当前源码生成独立的临时程序，构建成功后才将认证秘密传给该程序。执行结束恢复环境并清理临时程序。无需预先安装或更新 jops 二进制文件。

DPAPI 文件通常只能由创建它的 Windows 用户在原机器上解密。自动化运行账户不同或迁移机器时，应为该运行身份重新安全部署凭据文件，而不是复制明文秘密。

## 认证秘密的类型

`jops` 使用 Jenkins username 和认证秘密执行 preemptive Basic Auth。认证秘密可以是：

- Controller 策略允许用于 Remote API 的账号密码；
- Jenkins API Token。

API Token 是一种可选的秘密类型，不是 `jenkins-harness` 的唯一认证路径，也不是默认要求。网页登录成功不能证明账号密码可用于 Remote API；首次接入应先执行只读命令验证。如果共享账号密码不被 Controller 接受、运行环境无法安全使用现有 `PSCredential`，或安全策略明确要求 Token，再评估使用专用 API Token。创建、轮换或撤销 Token 属于 Jenkins 凭据变更，必须先获得明确授权。

## 跨平台与直接调用

无法使用 PowerShell DPAPI 启动器时，可从受保护环境或 ACL 受控文件提供通用认证秘密：

```powershell
$env:JENKINS_URL = 'https://jenkins.example.com/'
$env:JENKINS_USER = 'automation-user'
$env:JENKINS_AUTH_SECRET = Get-Content C:\private\jenkins-auth-secret.txt -Raw
go run ./tools/jops discover
```

也可以使用 `--auth-secret-file`：

```powershell
go run ./tools/jops discover `
  --url https://jenkins.example.com/ `
  --user automation-user `
  --auth-secret-file C:\private\jenkins-auth-secret.txt
```

`JENKINS_TOKEN` 和 `--token-file` 仅为已有调用保留兼容性。新脚本、新文档和新自动化不得把它们作为主路径；同时提供新旧值且内容不一致时，工具会拒绝执行。

## 安全边界

- 不在命令文本、URL、参数、计划、消息、日志、fixture 或 diff 中写入密码或 Token 字面值。
- 不因新的 Agent 或任务重复创建 Token；可信运行身份可以复用同一份受保护共享凭据。
- 不把 `PSCredential` 文件、秘密文件或 `.local/` 配置提交到 Git。
- 不输出、检查或比较秘密正文。验证认证时只使用低风险的只读接口及 Jenkins 返回的身份元数据。
- 不将 Web 表单登录或浏览器自动化作为 Jenkins 自动化主路径。

## Crumb 与会话

每次 `invoke-jops.ps1` 调用都创建新的客户端进程，不复用上一操作的 HTTP 会话。API Token 请求在现代 Jenkins 中通常免 CSRF Crumb；账号密码是否免 Crumb 取决于实例配置。`jops` 只在写请求收到明确的 `No valid crumb was included in the request` 响应后获取 Cookie/Crumb 并重试一次，不对其他 `403` 盲目重放写操作。
