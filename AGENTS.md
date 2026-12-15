# Repository guidance

English | [简体中文](AGENTS.zh-CN.md)

- Communicate in Chinese by default. Keep code, commands, logs and Jenkins terminology in English.
- Give agents deterministic tools for stable Jenkins APIs. Neither MCP nor browser automation is required.
- Turn recurring work across projects into short commands. Return just enough evidence for the next decision by default. Preserve full queries and advanced configuration. Project and site owners define parameters, nodes, artifact formats and release policies. See [tool boundaries](docs/architecture.md).
- Prefer the official Remote API, JCasC, Jenkinsfile, `config.xml`, official CLI, documented plugin APIs and curated Groovy, in that order. Never depend on internal Stapler UI endpoints as stable APIs.
- Default to read-only. Obtain explicit confirmation before Jenkins writes, jobs with unknown effects, credential changes, plugin installation, restarts, deletes or Script Console execution.
- Read secrets only from environment variables, stdin or protected files. Exclude them from arguments, logs, diffs, fixtures and test snapshots.
- Follow `docs/authentication.md`. On Windows use `tools/invoke-jops.ps1` with a shared DPAPI-protected `PSCredential` and authenticate anew per operation. Never require tokens by default or create one per agent. If the launcher is unavailable, use `JENKINS_AUTH_SECRET` or `--auth-secret-file`. A token is one possible secret type.
- The root `SKILL.md` is the sole capability entry point. Route by task to `docs/`, `tools/`, `examples/` and `tests/`. Avoid extra `skills/` wrappers, duplicate inventories and distribution structures.
- Keep one source of truth per topic. Use README for navigation, topic guides for decisions and `docs/acceptance.md` for evidence. Maintain English `name.md` and Chinese `name.zh-CN.md` together. Link each translation to its counterpart and to guides in the reader’s language.
- Keep output machine-readable. Update `tests/contracts/workflows.schema.json` and tests when adding or changing fields.
- Prefer `tools/invoke-jops.ps1 -- <command>`. Cross-platform, use `go run ./tools/jops`. After Go changes run at least `gofmt -w ./tools/jops`, `go test ./...`, `go vet ./...` and `go build -o .local/build/jops ./tools/jops`. The build checks the code. Users need no prebuilt binary.
