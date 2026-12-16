# 安装 JOps for Jenkins

[English](distribution.md) | 简体中文

按**运行 Agent 或 CLI 的机器**选择一个 ZIP。安装包无需 Go、Python、常驻服务或额外的 Jenkins 插件。Codex 插件在本机执行，在线操作需要已有 Jenkins 账号和可用的网络路径。

| 形态 | 安装 | 入口 |
|---|---|---|
| CLI | 解压到独立版本目录，将其中的 `bin` 加入 PATH 或直接使用绝对路径 | `jops` 或 `jops.exe` |
| 独立 Skill | 解压到项目的 `.agents/skills/` 或支持的用户技能目录，如 `~/.agents/skills/` | `jops-for-jenkins/SKILL.md` 及同级 `bin/` |
| Codex Plugin | 保留隐藏的 `.agents/`，完整解压到稳定的私有目录，按下文注册 | Codex 启用一份技能，使用该技能自带的 `bin/` |

文件名为 `jops-for-jenkins-<版本>-<cli|skill|plugin>-<windows|darwin|linux>-<amd64|arm64>.zip`。x64 选 amd64，原生 Apple 芯片或 ARM Windows 选 arm64。解压前按文件名对照可信来源的 `SHA256SUMS`，用 `Get-FileHash FILE.zip -Algorithm SHA256`、`sha256sum FILE.zip` 或 `shasum -a 256 FILE.zip` 核验。摘要一致本身不能证明发布者身份。Unix 建议用 `unzip` 保留执行权限。同一会话只启用一个技能入口。

## 本地安装 Codex 插件

从可信目录使用支持 `plugin` 命令的 Codex CLI。把路径替换为同时包含 `.agents` 和 `plugins` 的解压根目录绝对路径。

```sh
codex plugin marketplace add "/absolute/path/to/extracted-root"
codex plugin add jops-for-jenkins@jops-local
codex plugin list --marketplace jops-local --json
```

确认版本和启用状态，打开新会话让 JOps 检查本机版本。程序位置以实际加载的 SKILL.md 为准。无需官方市场上架、启动 MCP 服务或修改 Jenkins 控制器。

## 首次连接

下文 `jops` 指所选包的程序。将 API Token 单独放在安装目录和工作树之外，限制文件 ACL 或使用 Unix 权限 0600。替换示例中的地址、账号、绝对路径和 Job。仅在允许直连时为创建配置的命令加 `--no-proxy`。

```sh
jops doctor --offline
jops profile add --url https://jenkins.example.com/ --user ci-agent --token-file /private/jenkins-token team
jops profile list
jops doctor --profile team folder/job
jops run preflight --profile team folder/job
```

离线自检无需凭据，在线检查只读。核对身份和 Job 后再决定是否触发构建。已有 Windows 加密凭据可以单独使用 [DPAPI 启动器](authentication.zh-CN.md)，不与命名连接混用。

配置目录下的 `profiles/<名称>.json` 仅记录连接信息和凭据文件路径，同名拒绝覆盖。使用小写字母开头的名称。默认目录分别为 `%APPDATA%\JOps`、`~/Library/Application Support/JOps`、`$XDG_CONFIG_HOME/JOps`（默认 `~/.config/JOps`）。可通过绝对路径 `JOPS_CONFIG_DIR` 指定。每次用 `--profile` 选择，或仅给目标进程设置 `JOPS_PROFILE`。

## 升级与回滚

保留已核验的上一版 ZIP。在新目录准备完整版本，执行 `doctor --offline --expect-version VERSION`，再切换 PATH 或技能目录，重新进行只读检查。本地插件先执行 `codex plugin remove jops-for-jenkins@jops-local` 和 `codex plugin marketplace remove jops-local`，再注册新版目录。回滚时重新注册旧版。移除专用插件目录的注册会影响其中的所有插件。项目回执和用户配置保留在安装目录外，禁止跨版本混用技能与程序。

## 从源码生成和审计

维护者需要 Go 1.24+ 和 Python 3.10+。`packaging/plugin.json` 中的版本统一用于 CLI、插件和技能兼容检查。在仓库根执行，将 VERSION 替换为该版本。输出目录必须是新目录。

```sh
python3 tools/package.py
python3 tests/distribution.py dist/VERSION --all --codex --upgrade
```

只生成当前平台时可给打包命令加 `--target windows-amd64` 等目标，测试去掉 `--all`。Windows 使用 `py -3`。安装测试使用临时目录，`--codex` 通过独立 Codex 环境验收。升级测试使用同源码生成的模拟旧版本。Windows 本机 Jenkins 验收使用 `tests/e2e/test-real-jenkins.ps1 -DistributionDir dist/VERSION -WithCodex -WithPlugins`，仅在临时实例创建任务、触发构建。分发工作流生成制品，显式请求时可在匹配版本标签上创建 GitHub 草稿。公开发布另行操作。
