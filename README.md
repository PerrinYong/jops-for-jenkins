# Jenkins Harness — Deterministic Jenkins CLI (Go) & AI Agent Skill

English | [简体中文](README.zh-CN.md)

[![Validate](https://github.com/PerrinYong/jenkins-harness/actions/workflows/ci.yml/badge.svg)](https://github.com/PerrinYong/jenkins-harness/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/PerrinYong/jenkins-harness)](https://github.com/PerrinYong/jenkins-harness/releases)
[![Go 1.24+](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![Agent Skill](https://img.shields.io/badge/Agent_Skill-SKILL.md-6E56CF)](SKILL.md)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

**Jenkins Harness** turns fragile, asynchronous Jenkins maintenance into **deterministic, resumable, schema-validated state transitions** for both terminal engineers and AI Coding Agents (`Claude Code`, `OpenCode`, `Codex`).

It pairs a zero-dependency Go CLI (`jops`) with a root [`SKILL.md`](SKILL.md) routing contract and operational handbooks (`docs/`) to close the full CI/CD maintenance loop—**without browser automation, arbitrary Groovy Script Console execution, or continuous background daemons**:

`Discover -> Locate config owner -> Export / Plan (SHA drift check) -> Review & Confirm -> Apply (with snapshot) -> Read-back XML verification -> Trigger / Watch / Bounded failure diagnosis`

---

## Why Jenkins Harness? (4 Real Failure Modes Solved)

Giving an AI agent raw `curl`, Groovy Script Console access, or a naive REST wrapper against a live Jenkins Controller fails in predictable, dangerous ways:

| Real Jenkins Failure Mode | What Usually Goes Wrong | Deterministic Contract in `jops` |
| --- | --- | --- |
| **1. Vanishing Queue Items** (`JENKINS-31039`) | Queue URLs return `404` ~30s after execution starts; naive clients lose the queue-to-build link or dangerously guess `lastBuild`. | **Pre-allocated build ticket** (`ticket.json`) + checkpointed watcher that recovers the exact build from bounded history by `queueId` (or returns explicit `ambiguous`, never guessing). |
| **2. Multi-Hundred-MB Console Logs** | `300MB+` build logs crash SSE streams, blow up LLM context windows, or silently truncate early while the actual failure sits at the tail. | **Server byte-cursor pagination** (`run diagnose --max-bytes 65536`) producing a bounded, schema-validated `evidence.json` bundle with explicit truncation markers. |
| **3. Silent XML Normalization & Config Drift** | Posting a template `config.xml` wipes unknown plugin fields; Jenkins fills defaults and returns `HTTP 200`, masking drift or partial failure. | **`export -> SHA-bound plan -> non-overwriting snapshot -> confirmed apply -> XML 1.1-compatible read-back check`**, returning `verification-required` when server normalization differs. |
| **4. Secrets Leaked in CLI Flags & Agent Logs** | Tokens or passwords passed as literal CLI arguments end up in shell history, process lists, and LLM conversation transcripts. | **Zero secret-literal flags**: `jops` only reads secrets from `--auth-secret-file`, protected env vars, or an optional Windows DPAPI `PSCredential` launcher. |

## How It Compares to Existing Jenkins Tools

Jenkins Harness does **not** reinvent Jenkins itself or clone broad administrative CLIs. It reuses official Jenkins Remote APIs and JCasC endpoints while adding the deterministic state, safety, and evidence layer missing for autonomous or human-reviewed operations:

| Tool | Primary Strength | Boundary & Why Jenkins Harness Exists |
| --- | --- | --- |
| **Official Jenkins CLI / Remote API** | Built-in endpoints for triggering builds, streaming logs, and reading/writing `config.xml`. | Low-level transport primitives; does not provide persisted queue-to-build recovery tickets, SHA-bound config `plan/apply/verify`, or bounded JSON failure bundles. |
| **[`avivsinai/jenkins-cli` (`jk`)](https://github.com/avivsinai/jenkins-cli)** | Broad human/agent CLI covering contexts, keychains, jobs, nodes, credentials, and plugins. | `jenkins-harness` avoids duplicating a general-purpose admin CLI; it focuses narrowly on **drift-checked config changes, non-2xx truth guarantees, and bounded failure evidence**. |
| **[`ysmaoui/jkit`](https://github.com/ysmaoui/jkit)** | Clean terminal workflow for build trigger/wait and byte-paginated stage logs. | Inspires bounded log pagination, while `jenkins-harness` extends the contract to `config.xml` / JCasC `plan -> apply -> read-back verify`, offline proxy diagnosis, and strict JSON schemas. |
| **Jenkins MCP Server Plugin** | Official MCP protocol surface hosted inside Jenkins (`2.541.3+`). | Requires installing a controller-side plugin (often blocked on legacy/enterprise LTS controllers) and exposes raw protocol calls rather than client-side plan/snapshot/ticket safety rails. |

---

## Quick Start

### Option 1: Prebuilt `jops` Binary or Go Source (Linux / macOS / Windows)

Download a prebuilt `jops` binary for Linux, macOS, or Windows from **[Releases](https://github.com/PerrinYong/jenkins-harness/releases)**, or run directly from source with **Go 1.24+** (zero external runtime dependencies):

```bash
export JENKINS_URL="https://jenkins.example.com/jenkins"
export JENKINS_USER="automation-user"

# Secret can be an API Token or controller-supported password stored in a protected file
go run ./tools/jops discover --auth-secret-file /path/to/jenkins-secret.txt
go run ./tools/jops node list --auth-secret-file /path/to/jenkins-secret.txt
go run ./tools/jops plugin inventory --auth-secret-file /path/to/jenkins-secret.txt
```

When internal controllers sit behind corporate proxies that hijack private subnets, inspect routing **offline** (sends zero network requests) and bypass proxy per call:

```bash
go run ./tools/jops connection inspect --url http://jenkins.internal.example:8080
go run ./tools/jops discover --url http://jenkins.internal.example:8080 --no-proxy --auth-secret-file /path/to/jenkins-secret.txt
```

### Option 2: Install as an AI Agent Skill (`Claude Code` / `OpenCode` / `Codex`)

Point your coding agent to this repository (or symlink/copy it into `~/.claude/skills/jenkins-harness` or `~/.codex/skills/jenkins-harness`). [`SKILL.md`](SKILL.md) routes the agent by maintenance scenario so it inspects live controller state, generates a read-only `plan.json`, asks for explicit human confirmation before any write, and verifies build evidence.

### Option 3: Windows Protected-Credential Launcher (DPAPI `PSCredential`)

On Windows workstations where multiple agent sessions share an approved operator account without minting per-agent tokens, use `tools/invoke-jops.ps1` with a DPAPI-encrypted `Export-Clixml` credential referenced in `.local/jenkins-connection.psd1` (gitignored):

```powershell
@{
    JenkinsUrl     = 'https://jenkins.example.com/'
    CredentialPath = 'C:\private\jenkins-admin.credential.xml'
}
```

```powershell
tools/invoke-jops.ps1 -- discover --no-proxy
tools/invoke-jops.ps1 -- node inspect --no-proxy windows-native
```

See [Authentication & Credential Boundaries](docs/authentication.md) for enterprise CA (`--ca-file`), proxy variables, and secret redaction rules.

---

## High-Frequency Deterministic Workflows

[Agent quick reference](docs/agent-playbook.md)

### 1. Create or Modify a Pipeline Job (`export -> plan -> apply`)

```bash
# Render a new single-branch Pipeline-from-SCM XML (references Jenkins credential ID only—never raw git secrets)
go run ./tools/jops job render-scm \
  --scm-url ssh://git@git.example.com/team/repository.git \
  --credentials-id team-git-ssh \
  --branch '*/main' \
  --script-path ci/Jenkinsfile \
  --recursive-submodules \
  --parent-credentials \
  --out desired.xml

# Or export an existing Job first so unknown plugin fields, triggers, and properties are preserved
go run ./tools/jops job export --sensitive-output --out current.xml team/app

# Build a SHA-bound plan (checks controller, job identity, current SHA, and target SHA)
go run ./tools/jops job plan --file desired.xml --out plan.json team/app

# After human review of plan.json, apply with an automatic non-overwriting pre-change snapshot
go run ./tools/jops job apply --apply --file plan.json --snapshot before.xml
```

### 2. Find an existing build or follow one authorized trigger

```bash
# Read-only. Omit the filter to look up any run of this job.
go run ./tools/jops run find --param BRANCH=main team/app

# Only after authorization. Use a fresh ticket for each new build.
go run ./tools/jops run trigger --apply --follow --out ticket.json --wait 20m --param BRANCH=main team/app

# After interruption, continue observing the original build.
go run ./tools/jops run watch --changes-only --file ticket.json
```

`run find` reports the latest match and a distinct earlier success when relevant. Use `run inspect team/app 42` for the complete archive list and `run diagnose --max-bytes 8192 team/app 42` for failure evidence. See [operations](docs/operations.md) for bounded history, checkpoints and side effects.

For automation use the Windows launcher or a compiled binary to preserve exit codes. `go run` collapses nonzero codes to 1.

- `0` Request completed. A followed build finished successfully.
- `1` Request or verification error
- `2` CLI usage error
- `3` Build ended with a non-success result
- `4` Client wait interrupted or timed out. The server build may still be running.

---

## Repository Architecture

```text
SKILL.md              Single Agent Skill entry point routing by maintenance scenario
docs/                 Operational handbooks: API, auth, safety, production nodes, acceptance
tools/jops/           Zero-dependency Go CLI implementation and unit/protocol regression tests
examples/             Adaptable JCasC controller-node YAML and Pipeline Jenkinsfiles
tests/e2e/            Isolated loopback Jenkins LTS controller + 62-plugin locked E2E harness
tests/contracts/      Draft 2020-12 JSON Schemas validating machine-readable CLI outputs
```

### Documentation Map

- [Repository guidance](AGENTS.md) · [Agent playbook](docs/agent-playbook.md)
- **Contract & Onboarding:** [`docs/project-integration.md`](docs/project-integration.md)
- **Lifecycle & Node Operations:** [`docs/maintenance.md`](docs/maintenance.md) · [`docs/production-practices.md`](docs/production-practices.md)
- **Auth, HTTP & Safety Rails:** [`docs/authentication.md`](docs/authentication.md) · [`docs/http-api.md`](docs/http-api.md) · [`docs/operations.md`](docs/operations.md) · [`docs/safety.md`](docs/safety.md)
- **Architecture, Acceptance & Roadmap:** [`docs/architecture.md`](docs/architecture.md) · [`docs/acceptance.md`](docs/acceptance.md) · [`docs/roadmap.md`](docs/roadmap.md)

---

## Verification & Honest Acceptance Boundary

Run unit tests, static checks, contract validation, and the isolated real-Jenkins E2E fixture:

```powershell
gofmt -w ./tools/jops
go test ./...
go vet ./...
python -m pip install jsonschema==4.26.0
python tests/validate_contracts.py

# Spins up an isolated loopback Jenkins LTS controller with synthetic credentials (never touches user Jenkins)
powershell -NoProfile -ExecutionPolicy Bypass -File tests/e2e/test-real-jenkins.ps1
powershell -NoProfile -ExecutionPolicy Bypass -File tests/e2e/test-real-jenkins.ps1 -WithPlugins
```

> **Evidence & Scope Boundary (see [`docs/acceptance.md`](docs/acceptance.md)):**
> - **Verified against a real isolated Jenkins LTS 2.568.3 controller** (Windows x64, Temurin JRE 21, `/jenkins/` subpath, JCasC + 62 SHA-256-locked plugins, WebSocket inbound agent, 516 JSON Schema-validated output records) plus multi-OS (`ubuntu`, `macos`, `windows`) Go CI unit/race suites.
> - **Explicitly not yet claimed as production-verified:** live Linux/macOS build agents (cross-compiled CLI binaries are provided for convenience), enterprise OIDC/SSO front-doors, live multibranch SCM checkouts, concurrent multi-writer controller locks, or automatic transactional rollback. JCasC commands remain marked `experimental`.

## Engineering Deep Dives (on `pystone.net`)

This repository is paired with production CI/CD and Jenkins internals notes published on **[pystone.net](https://www.pystone.net/)**:

- [CI Tool Selection in the Agent Era: Woodpecker CI vs. Jenkins under Native Multi-OS & Agent API Constraints](https://www.pystone.net/en/notes/agent-era-ci-tool-selection/) ([中文版](https://www.pystone.net/notes/agent-era-ci-tool-selection/))
- [Jenkins Architecture and Execution Internals: Executors, Workspaces, and `@tmp` Durable Tasks](https://www.pystone.net/en/notes/jenkins-architecture-internals/) ([中文版](https://www.pystone.net/notes/jenkins-architecture-internals/))
- [Jenkins Script Invocation & Exit Codes Across C#, Batch, and Shell Stages](https://www.pystone.net/en/notes/jenkins-cross-language-integration/) ([中文版](https://www.pystone.net/notes/jenkins-cross-language-integration/))

## License

Licensed under the [Apache License 2.0](LICENSE). A [Simplified Chinese translation](LICENSE.zh-CN.md) is available for reference.
