# Repository guidance

English | [简体中文](AGENTS.zh-CN.md)

**JOps for Jenkins** is an agent-first toolkit for Jenkins engineering and operations. Use **JOps** as the short name, `jops-for-jenkins` for the repository and Skill, and `jops` for the CLI.

## 1. Operating Jenkins (Using This Tool)

- Route operational tasks from root [`SKILL.md`](SKILL.md) and [`docs/agent-playbook.md`](docs/agent-playbook.md). Skip full controller inventory when the target job or build number is already known.
- On Windows use `tools/invoke-jops.ps1 -- <command>` with an approved DPAPI-protected `PSCredential` and authenticate per invocation. Prefer `TokenCredentialPath`. Retain approved password support without automatic fallback or per-agent token creation. Cross-platform, run `go run ./tools/jops <command>` with `--token-file` or `JENKINS_TOKEN`. For exact exit codes `0..4` use the launcher or a compiled binary (`go build -o .local/build/jops ./tools/jops`). Options precede positional arguments. See [authentication](docs/authentication.md).
- Default to read-only. Obtain explicit human confirmation of the exact target and external side effects before passing `--apply` or executing Jenkins writes, jobs with unknown effects, credential changes, plugin installations, restarts, deletes, or Script Console calls.
- Read secrets only from environment variables, stdin, or protected local files. Never ask users to paste secrets in chat, and exclude secrets from CLI arguments, logs, diffs, plans, fixtures, and snapshots.
- Never retrigger blindly on timeout (`exit 4`) or an empty `run find` window; reconcile `ticket.json` and `queue list` first. Never infer delivery from `SUCCESS` alone—verify commit SHA, artifacts, checksums, and truncation markers.

## 2. Integrating External Projects

- Keep project-specific parameters, node inventories, internal URLs, real host paths, credential IDs, artifact formats, and release policies in the project repository or organization records—never inside `jops-for-jenkins`. Follow [`docs/project-integration.md`](docs/project-integration.md) and [`docs/architecture.md`](docs/architecture.md).

## 3. Developing This Repository

- Communicate in Chinese by default. Keep code, commands, logs, and Jenkins terminology in English.
- Give agents deterministic tools for stable Jenkins APIs; neither MCP nor browser automation is required. Turn recurring cross-project work into short commands returning just enough evidence for the next decision while preserving full queries and advanced configuration.
- Capability precedence: official Remote API > JCasC > Jenkinsfile > `config.xml` > official CLI > documented plugin APIs > curated Groovy. Never depend on internal Stapler UI endpoints as stable APIs.
- Root [SKILL.md](SKILL.md) is the single skill source. Use the [distribution flow](docs/distribution.md) for CLI, standalone Skill and Codex Plugin bundles. Never maintain duplicate skills or command registries, or bundle local settings.
- Keep one source of truth per topic: `README.md` for overview and onboarding, topic guides in `docs/` for decisions, and [`docs/acceptance.md`](docs/acceptance.md) for evidence. Maintain English `name.md` and Chinese `name.zh-CN.md` together, linked bidirectionally and pointing internal guide links to the reader's language.
- Keep outputs machine-readable. Update [`tests/contracts/workflows.schema.json`](tests/contracts/workflows.schema.json) and contract tests whenever output fields change.
- After Go changes, run `gofmt -w ./tools/jops`, `go test ./...`, `go vet ./...`, and `go build -o .local/build/jops ./tools/jops` (the build verifies compilation; users need no prebuilt binary).
