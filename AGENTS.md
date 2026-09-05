# Repository guidance

- 默认使用中文沟通；代码、命令、日志与 Jenkins 术语保持英文。
- 项目目标是让 Agent 通过稳定 API 和确定性工具操作 Jenkins，不以 MCP 或浏览器自动化为前提。
- 新能力优先级：官方 Remote API / JCasC / Jenkinsfile / `config.xml` / 官方 CLI / 已记录的插件 API / curated Groovy。不得把 UI 内部 Stapler endpoint 当作稳定 API。
- 默认只读。任何 Jenkins 外部写入、触发未知副作用的 Job、凭据变更、插件安装、重启、删除或 Script Console 执行，均需在执行前获得明确确认。
- Secret 只从环境变量、标准输入或受保护文件读取；不得进入参数、日志、diff、fixture 或测试快照。
- 保持 CLI 输出可被程序解析；新增或修改输出字段时同步更新 schema、capability registry 与测试。
- 修改 Go 代码后至少运行 `gofmt`、`go test ./...`、`go vet ./...` 和 `go build ./cmd/jops`。
