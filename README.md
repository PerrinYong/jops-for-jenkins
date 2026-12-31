# JOps for Jenkins®

English | [简体中文](README.zh-CN.md)

[![Validate](https://github.com/PerrinYong/jops-for-jenkins/actions/workflows/ci.yml/badge.svg)](https://github.com/PerrinYong/jops-for-jenkins/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/PerrinYong/jops-for-jenkins)](https://github.com/PerrinYong/jops-for-jenkins/releases)
[![Go 1.24+](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![Agent Skill](https://img.shields.io/badge/Agent_Skill-SKILL.md-6E56CF)](SKILL.md)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Jenkins.io Blog](https://img.shields.io/badge/jenkins.io%2Fblog-Guest_Post-D24939?logo=jenkins&logoColor=white)](https://www.jenkins.io/blog/2026/12/23/why-ai-agents-still-need-jenkins/)
[![HOL Guard](https://hol.org/api/registry/badges/plugin?slug=perrinyong%2Fjops-for-jenkins&metric=release&format=svg)](https://hol.org/registry/plugins/perrinyong%2Fjops-for-jenkins?utm_source=hol_marketplace&utm_medium=plugins_badge&utm_campaign=plugins&utm_content=perrinyong%2Fjops-for-jenkins&ref=plugin-author-2e7b0773)
[![GitHub Stars](https://img.shields.io/github/stars/PerrinYong/jops-for-jenkins?style=social)](https://github.com/PerrinYong/jops-for-jenkins/stargazers)

**An agent-first Skill for Jenkins CI/CD engineering.**

**JOps** helps agents build and maintain pipelines, run builds, diagnose failures and verify delivery. We aim to reduce steps, elapsed time and model tokens while preserving correctness, authorization and engineering quality. Agents write Jenkinsfiles and build scripts using project conventions. The `jops` CLI handles repeatable work and returns the evidence needed for the next decision. See the [design principles](docs/architecture.md) and [roadmap](docs/roadmap.md).

- **Codex Plugin** — [Install from GitHub](#install-with-codex) or use the [local plugin ZIP](docs/distribution.md#local-codex-installation). Both include the Skill, guides and `jops`.
- **Agent Skill** — [SKILL.md](SKILL.md) and the [agent playbook](docs/agent-playbook.md) guide Claude Code, Codex, OpenCode, and other agents to the shortest workflow for each task.
- **`jops` CLI** — Engineers and scripts can use this standalone Go command to track queue receipts, compare configurations, and download and verify artifacts. It uses only the Go standard library.
- **[Engineering guides](docs/project-integration.md) and [examples](examples/)** cover node environments, authentication, pipeline orchestration, and recovery. Advanced workflows retain access to the Jenkins Remote API, `config.xml`, JCasC, and the official CLI.

Common operations require no browser automation, MCP server, or additional Jenkins plugins. Plugin-specific features depend on the installed plugins and permissions. Commands default to read-only. Review the target and side effects before passing `--apply` to change configuration or trigger a build.

![JOps shortest-path build tracking and bounded failure diagnosis](docs/assets/jops-terminal-follow-diagnose.png)

> **Not debugging a Jenkins build right now?** Give [this repository a ⭐ Star](https://github.com/PerrinYong/jops-for-jenkins) to bookmark it for your next CI/CD setup or broken pipeline, or [run a 60-second read-only check on an existing build](#try-a-60-second-read-only-check--shape-v020) and tell us where your agent got stuck. Design background: [Why AI Agents Still Need Jenkins (`jenkins.io/blog`)](https://www.jenkins.io/blog/2026/12/23/why-ai-agents-still-need-jenkins/).

---

## Install with Codex

Register the GitHub marketplace, then install the plugin.

```sh
codex plugin marketplace add PerrinYong/jops-for-jenkins
codex plugin add jops-for-jenkins@jops
```

The plugin includes `jops` for Windows, macOS and Linux on x64 and ARM64. No separate CLI install or PATH changes are needed. Start a new session and [describe your task](#what-to-ask-your-agent). For live operations use an [authorized Jenkins connection](docs/distribution.md#first-connection).

On macOS and Linux (including WSL), the Skill selects the native binary with `/bin/sh "<skill>/tools/invoke-jops.sh" -- doctor --offline`. Use a [named profile](docs/authentication.md) on any platform. Only the optional DPAPI credential helper requires Windows.

To update the Skill, guides and binaries together, refresh the catalog and reinstall the plugin. Start a new session.

```sh
codex plugin marketplace upgrade jops
codex plugin add jops-for-jenkins@jops
```

## Claude Code, OpenCode, GitHub Copilot CLI and Pi

From the project root, choose **one** command. The first installs for Claude Code. The second installs a single project Skill shared by OpenCode, Copilot CLI and Pi. Both fetch the guides and six native tools from the packaged branch.

```sh
npx skills@1.11.0 add https://github.com/PerrinYong/jops-for-jenkins/tree/codex-plugin/skills/jops-for-jenkins -a claude-code
npx skills@1.11.0 add https://github.com/PerrinYong/jops-for-jenkins/tree/codex-plugin/skills/jops-for-jenkins -a opencode github-copilot pi
```

Open a new session and ask “Why did packaging fail yesterday? Check only.” For [Claude Code marketplace setup, updates, ZIPs and discovery checks](docs/distribution.md#other-agents), see the installation guide. Avoid loading the same Skill twice.


## Which Jenkins plugins do I need?

Triggering an existing job, following the queue, reading console output and downloading archived artifacts use Jenkins core. For **parallel failures**, enable [Pipeline: REST API](https://plugins.jenkins.io/pipeline-rest-api/) on the controller to get stage and individual step logs. Install only what the workflow needs.

| Feature | Controller plugin IDs | If unavailable |
| --- | --- | --- |
| Pipeline stages, parallel branches and step logs | `pipeline-rest-api` | Use the bounded console tail and any published tests. A missing stage response says nothing about which step failed. |
| JUnit results | `junit` | Use console output or archived reports. The build must also publish results. |
| Pipeline job from inline script or SCM | `workflow-job`, `workflow-cps`. Git SCM also needs `git` and `git-client` | Render XML offline. Resolve missing plugins before applying the plan. |
| JCasC schema and validation | `configuration-as-code` | Review YAML locally. Controller validation remains unconfirmed. |

Jenkinsfiles can need additional plugins such as `pipeline-model-definition` for Declarative Pipeline. JOps checks recognized job definitions, not every step in your code.

**New in 0.2.0-rc.8** · JOps checks plugin dependencies and supports [installation after approval](docs/operations.md#missing-jenkins-plugins). Ask your agent to diagnose a specific build first. If `sources.stages.plugin.state` is `absent`, `jops plugin install pipeline-rest-api` previews the change without installing anything.

## What to ask your agent

Describe the outcome in your own words, in any language. You can leave out the tool name. The agent uses your goal and the project's build and delivery process to decide where Jenkins can help. The examples below illustrate that judgment.

| Ask | The agent will | You get |
|---|---|---|
| Set up CI/CD for this project. | Check scripts, existing CI, workers and recipients. Choose a minimal path. If Jenkins fits, start without publishing. | [Integration plan](docs/project-integration.md), scripts or Jenkinsfile, reproduction steps and acceptance checks |
| Why did packaging fail yesterday? | Identify the actual packaging system. For Jenkins, use the project time zone, pin the run and compare a similar passing build. | [Failed step and evidence](docs/agent-playbook.md), suggested fix and verification. No rerun |
| Plan macOS packaging alongside Windows. | Compare tools, workers and signing requirements. Plan parallel builds of one revision. | Stage dependencies, isolation requirements and per-platform checks |
| Can we ship this package? | Check the actual revision, tests, artifact hashes and release receipts. | Evidence, blockers and unknowns. No publication |

**“Build me a package” depends on context.** Use the local script for a prototype. For a QA handoff from an existing Jenkins job, use JOps to look for a matching package before requesting approval for a fresh build. Keep other CI tasks on their existing provider.

If two paths remain plausible, ask “Is this for a local trial or a signed QA handoff?” The user can answer without choosing a tool.

## Common Workflows & Use Cases

Use the [agent playbook](docs/agent-playbook.md) for a one-page lookup. The examples use the bundled `jops` command. For Windows DPAPI use `tools/invoke-jops.ps1 --`.

### Build and collect evidence in three steps

[Configure an API token](docs/authentication.md). Substitute the project inputs and node. Review preflight. Run the second command only for an authorized new build. For a known build go straight to the third command, replacing 42 with the actual number.

```sh
jops run preflight --node worker --param BRANCH=main team/app
jops run trigger --apply --follow --progress stages --out ticket.json --param BRANCH=main team/app
jops run report --match '*manifest*.json' --dir evidence-42 team/app 42
```

### 1. Check Whether a Branch or Version Already Built (Before Retriggering)

Before starting a duplicate build or overwriting release artifacts, check the job's queue state, active runs, latest matching build, and last passing build in one read-only call:

```bash
# Scan the latest 25 runs for exact non-secret parameter matches
jops run find --param BRANCH=main --param VERSION=1.2.0 team/app

# Omit --param to inspect the latest runs, active builds, queue state, and parameter names
jops run find team/app
```

If the newest matching run failed or is still running, `run find` also reports `previousSuccess` (when present in the scan window) along with up to 5 artifact URLs so you can compare against the last known-good build.

### 2. Trigger, Follow, and Resume a Build Across Queue 404s

Jenkins queue items expire roughly 30 seconds after execution begins (`JENKINS-31039`), and polling a 20-minute build every few seconds can flood an AI agent's context window. `run trigger` reserves a local `ticket.json` before sending the `POST`, syncs the `queueId` immediately, and with `--follow` prints **only state changes**:

```bash
# Trigger once after confirming job side effects; emit compact state-change JSONL
jops run trigger --apply --follow --progress stages --out ticket.json --wait 20m --param BRANCH=main team/app

# Optional: keep every raw poll on disk while keeping stdout compact
jops run trigger --apply --follow --progress stages --out ticket.json --checkpoint events.jsonl --wait 20m --param BRANCH=main team/app

# If your terminal or agent session disconnects, resume tracking the exact same build
jops run watch --progress stages --file ticket.json
```

In our real Jenkins LTS end-to-end test, `--follow` reduced stdout volume from 63 raw poll records (`17,839` bytes) to 5 state-change records (`1,685` bytes)—about **90% less JSONL output** entering model context.

### 3. Diagnose Failed Builds When Console Logs Are Hundreds of Megabytes

Large C++, Unity, Unreal, or monorepo builds routinely produce `100MB–300MB+` console logs that break streaming connections or blow past LLM token limits while the real error sits near the end:

```bash
# Inspect failed steps, their logs, JUnit results and the console tail (8 KiB log budget)
jops run diagnose --max-bytes 8192 team/app 42

# List all archived artifacts and build metadata for a known build number
jops run inspect team/app 42

# Page through progressive console output by exact server byte offset when needed
jops run log --start 0 --max-bytes 65536 team/app 42
```

Every bounded response marks whether data was truncated (`truncated: true`) and reports the next byte cursor instead of pretending partial output is complete.

### 4. Create or Edit Jenkins Jobs Without Wiping Plugin Fields

Posting a handwritten or LLM-generated `config.xml` directly to an existing Jenkins job often strips unknown plugin blocks and triggers while Jenkins fills defaults and still returns `HTTP 200`. `jops` separates creation from minimal updates and verifies the server's read-back XML:

```bash
# Case A: Create a new single-branch Pipeline-from-SCM job (stores Jenkins credential ID only, never raw Git secrets)
jops job render-scm \
  --scm-url ssh://git@git.example.com/team/repository.git \
  --credentials-id team-git-ssh \
  --branch '*/main' \
  --script-path ci/Jenkinsfile \
  --recursive-submodules \
  --parent-credentials \
  --out desired.xml

jops job plan --create --file desired.xml --out plan.json team/new-service
jops job apply --apply --file plan.json
```

```bash
# Case B: Modify an existing job while preserving unknown plugin settings and triggers
jops job export --sensitive-output --out current.xml team/app
# Edit a copy (desired.xml) minimally, then generate a SHA-bound field diff (secrets redacted)
jops job diff current.xml desired.xml
jops job plan --file desired.xml --out plan.json team/app

# Apply after review: rejects concurrent SHA drift, saves a non-overwriting snapshot, and re-fetches XML
jops job apply --apply --file plan.json --snapshot before.xml
```

When Jenkins normalizes XML or injects default fields on write, `job apply` returns `verification-required` with the exact post-write digest instead of silently reporting clean parity.

### 5. Troubleshoot Corporate Proxy 502s, Blocked Queues, Nodes, and JCasC

For a new worker or a failing official CLI, see [node registration](docs/node-registration.md). Routine builds and node checks use the Remote API without Java on the JOps client.

```bash
# Check offline whether HTTP_PROXY / HTTPS_PROXY is hijacking a private Jenkins URL (sends zero network packets)
jops connection inspect --url http://jenkins.internal.example:8080

# Connect directly for this call without altering global proxy variables
jops discover --url http://jenkins.internal.example:8080 --no-proxy

# Check why builds are stuck in queue or whether an executor node went offline
jops queue list
jops node doctor --all
jops node inspect windows-builder-01

# Validate JCasC YAML against the controller's live plugins without reloading Jenkins (experimental)
jops jcasc check --file examples/controller-node.yaml
```

---

## Why Not Just Use `curl`, Browser Automation, or Groovy?

Connecting an AI agent or shell script directly to a production Jenkins controller usually breaks in four places:

| Common Jenkins Trap | What Happens with Raw Scripts / Naive Wrappers | How `jops` Handles It |
| --- | --- | --- |
| **Queue items vanish (`JENKINS-31039`)** | Queue URLs return `404` ~30s after a build starts. Scripts lose track or guess `lastBuild`, picking up someone else's run on shared jobs. | Pre-reserves `ticket.json` before `POST`, then recovers the run from recent build history by `queueId` (or reports `ambiguous`—never guesses). |
| **Interleaved parallel builds** | One branch fails while another keeps writing to the console. | [`run diagnose`](docs/operations.md#parallel-build-failures) reads the failed step’s own log and identifies its branch when Jenkins exposes the link. |
| **Multi-hundred-MB console logs** | `300MB+` logs drop connections, exhaust LLM context windows, or truncate the first few MB while the actual linker/signing error sits at the tail. | Reads logs by server byte cursor (`--max-bytes`), probes log tails safely, and emits schema-validated JSON with explicit truncation flags. |
| **Silent `config.xml` drift & `HTTP 200`** | Overwriting `config.xml` drops unmodeled plugin tags; Jenkins XStream also emits `XML 1.1` headers that standard Go `encoding/xml` rejects. | Handles XStream `XML 1.1`, preserves unknown fields on export, checks live SHA before write, saves a recovery snapshot, and re-reads stored XML. |
| **Leaked credentials & proxy `502`s** | Passing tokens on CLI flags exposes them in shell history, `ps`, and chat transcripts; corporate proxies intercept internal controllers with `502` timeouts. | Refuses inline secret flags (`--token-file`, env vars, or Windows DPAPI `PSCredential`), redacts sensitive JSON/headers, and inspects proxy routing offline. |

---

## Quick start

For [ZIP installs](docs/distribution.md), choose **CLI** for scripts, **Skill** for a skills directory, or **Plugin** for a local Codex installation. All three archives ship the same executable. Run `jops doctor --offline` first. Only source builds need Go.

### 1. Optional source setup

`jops` uses only the Go 1.24+ standard library—no third-party Go modules or runtime daemons.

**Cross-platform (`go run` or compiled binary):**

```bash
git clone https://github.com/PerrinYong/jops-for-jenkins.git
cd jops-for-jenkins

export JENKINS_URL="https://jenkins.example.com/jenkins"
export JENKINS_USER="ci-operator"

# Authenticate via a protected file (prefer an API token and keep secrets out of CLI arguments)
go run ./tools/jops discover --token-file ~/.secrets/jenkins-token.txt

# Or build a local binary when scripts need exact non-zero exit codes (0..4)
go build -o jops ./tools/jops
./jops run find --token-file ~/.secrets/jenkins-token.txt team/app
```

> Confirm the selected version includes the required ZIP and SHA256SUMS. Older releases can have different contents.

**Windows workstation with shared DPAPI credentials (`tools/invoke-jops.ps1`):**

Keep `jenkins-connection.psd1` in `%APPDATA%\JOps`. Point it to a DPAPI credential exported privately with `Export-Clixml`.

```powershell
@{
    JenkinsUrl     = 'https://jenkins.example.com/'
    TokenCredentialPath = 'C:\private\jenkins-token.credential.xml'
}
```

```powershell
./tools/invoke-jops.ps1 -- discover --no-proxy
./tools/invoke-jops.ps1 -- run find --no-proxy team/app
```

See **[Authentication & Credential Boundaries](docs/authentication.md)** for custom enterprise CAs (`--ca-file`), `JENKINS_TOKEN`, and proxy setup.

#### Exit Codes for Scripts & Agents

Use the native binary, `/bin/sh tools/invoke-jops.sh -- <args>` on macOS/Linux or `tools/invoke-jops.ps1` for Windows DPAPI. All preserve the CLI exit code. `go run` folds non-zero exit codes into `1`.

| Exit Code | Meaning |
| --- | --- |
| `0` | Command succeeded (or a followed build finished with `SUCCESS`). |
| `1` | HTTP, authentication, or post-write verification error. |
| `2` | CLI usage error or missing required confirmation (`--apply`). |
| `3` | Followed build completed with a non-`SUCCESS` result (`FAILURE`, `ABORTED`, `UNSTABLE`). |
| `4` | Client wait timed out or was interrupted; the build may still be running on Jenkins. |

### 2. Hand Off Setup to Your AI Agent (`Claude Code` / `Codex` / `OpenCode`)

After installing the plugin or standalone skill, give your agent this request.

```text
Find how this project produces a test package. Check whether the existing pipeline can run. Read only, no triggers. If the connection is missing, explain what to prepare locally. Never request secrets in chat.
```

---

## Choosing the Right Jenkins Tool

JOps focuses on configuration drift checks, resumable build tracking, and bounded failure evidence. The table shows how it complements other Jenkins tools.

| Tool | Best For | How JOps Complements It |
| --- | --- | --- |
| **Official Jenkins CLI / Remote API** | Built-in endpoints on every Jenkins controller for triggering jobs, streaming logs, and reading/writing `config.xml`. | `jops` builds on these official endpoints, adding durable `queueId` recovery tickets, SHA-checked `plan/apply`, XML 1.1 handling, and bounded JSON outputs. |
| **[`avivsinai/jenkins-cli` (`jk`)](https://github.com/avivsinai/jenkins-cli)** | Full-featured day-to-day Jenkins CLI with contexts, OS keychains, credential management, nodes, and plugins. | Use `jk` when you want broad `gh`-style admin coverage; use JOps when you want strict `export -> plan -> snapshot -> verify` rails and low-token agent playbooks. |
| **[`ysmaoui/jkit`](https://github.com/ysmaoui/jkit)** | Lightweight terminal workflow for triggering builds and paging stage logs. | Inspired our byte-cursor log pagination; JOps adds `config.xml` / JCasC checks, parameter run lookup (`run find`), offline proxy inspection, and JSON Schema contracts. |
| **Jenkins MCP Server Plugin** | Native MCP protocol endpoint hosted inside modern Jenkins controllers (`2.541.3+`). | Requires installing a plugin on the controller (often restricted on enterprise LTS instances) and still leaves client-side drift checks, snapshots, and log budgets to the caller. |

---

## For AI Coding Agents (Onboarding & Execution Contract)

If a user pointed you (`Claude Code`, `Codex`, `OpenCode`, or another coding agent) to this repository or URL, follow these rules verbatim:

1. Start from one [installation](docs/distribution.md). Run `doctor --offline`, then `doctor --profile NAME JOB` for a named connection. Keep API tokens in protected files or Windows DPAPI, never in chat.
2. **Stop Re-reading `README.md` After Setup:** For daily Jenkins tasks, route directly from root **[`SKILL.md`](SKILL.md)** and **[`docs/agent-playbook.md`](docs/agent-playbook.md)** to minimize context tokens. When working on a business repository, read that project's `AGENTS.md` + `Jenkinsfile` and follow **[`docs/project-integration.md`](docs/project-integration.md)**. When modifying JOps itself, read **[`AGENTS.md`](AGENTS.md)**.
3. **Read-Only Default & Human Confirmation Gate:** Never pass `--apply` (triggers, config writes, mutating `api` calls) until you state the exact controller, job, parameters, and external side effects (uploads, tags, releases) and receive explicit human approval.
4. **Targeted Queries & Exact Exit Codes:** Options must precede positional arguments. When job or build number is known, call `run find`, `run inspect`, or `run diagnose --max-bytes 8192` directly and skip full `discover`. Use `tools/invoke-jops.ps1 -- <args>` (Windows) or a compiled binary (`go build -o .local/build/jops ./tools/jops`) when branching on exit codes `0..4` (`go run` collapses non-zero codes to `1`).
5. **No Blind Retriggers & Verify Real Delivery:** On `exit 4` (timeout/interruption), network errors, or `latest=null`, reconcile `ticket.json` and `queue list` before acting—never retrigger blindly. Never infer artifact delivery from `SUCCESS` alone; check commit SHA, artifacts, checksums, and `truncated` markers.

---

## Repository Layout & Guides

```text
SKILL.md              Single skill source
packaging/            Plugin and local marketplace metadata
tools/package.py      CLI, Skill and Plugin generator
docs/                 Focused operational guides (playbook, operations, auth, nodes, safety, acceptance)
tools/jops/           Zero-dependency Go CLI source and unit / protocol regression tests
tools/invoke-jops.ps1 Windows DPAPI credential launcher preserving exact CLI exit codes
tools/invoke-jops.sh  macOS and Linux launcher for source and bundled tools
examples/             Reference JCasC controller-node YAML and Pipeline Jenkinsfiles
tests/e2e/            Disposable local Jenkins LTS + 62 SHA-256-locked plugin E2E suite
tests/contracts/      Draft 2020-12 JSON Schemas validating CLI machine outputs
```

### Documentation Map

- **Start Here:** [Repository Guidance (`AGENTS.md`)](AGENTS.md) · [Task-First Agent Playbook](docs/agent-playbook.md) · [Job & Build Operations](docs/operations.md)
- **Project & Node Operations:** [Project Integration](docs/project-integration.md) · [Maintenance Lifecycle](docs/maintenance.md) · [Multi-Platform Node Production Practices](docs/production-practices.md)
- **Auth, API & Safety:** [Authentication](docs/authentication.md) · [HTTP API & Stability Tiers](docs/http-api.md) · [Safety Rails](docs/safety.md)
- **Design & Evidence:** [System Architecture](docs/architecture.md) · [Acceptance Records](docs/acceptance.md) · [Roadmap](docs/roadmap.md)

---

## Verification & Current Scope Boundaries

Every push runs Go unit tests across Linux, macOS, and Windows (including `-race` and JSON Schema validation on Linux) plus an isolated **real Jenkins LTS controller E2E suite** on Windows (`core` and `62 pinned plugins`):

```powershell
gofmt -w ./tools/jops
go test ./...
go vet ./...
go build -o .local/build/jops ./tools/jops

python -m pip install jsonschema==4.26.0
python tests/validate_contracts.py

# Launches a disposable loopback Jenkins LTS controller with synthetic credentials (never touches your Jenkins)
powershell -NoProfile -ExecutionPolicy Bypass -File tests/e2e/test-real-jenkins.ps1
powershell -NoProfile -ExecutionPolicy Bypass -File tests/e2e/test-real-jenkins.ps1 -WithPlugins
```

**What is verified vs. not yet claimed (full details in [`docs/acceptance.md`](docs/acceptance.md)):**

- **Verified:** Real isolated Jenkins LTS `2.568.3` on Windows x64 (Temurin JRE 21, `/jenkins/` subpath, JCasC with 62 SHA-256-pinned plugins, separate WebSocket inbound executor node, parameter lookup, compact `--follow` tracking, `config.xml` drift/recovery, and hundreds of Draft 2020-12 schema-validated JSONL records) plus 3-OS Go unit and protocol regression suites.
- **Not yet production-verified:** Live Linux or macOS build nodes, complex enterprise SSO/OIDC login gateways, live private multibranch SCM checkouts, or concurrent multi-writer controller locks (SHA checks guard against accidental drift, not atomic server-side transactions). `jcasc` commands remain marked `experimental`.

---

## Related Jenkins & CI Engineering Notes

Design essays and companion engineering articles on **[perrinyong.com](https://perrinyong.com/en/)**:

- [Why Coding Agents Still Need Jenkins: Building JOps for Jenkins](https://perrinyong.com/en/notes/why-coding-agents-still-need-jenkins/) ([中文版](https://perrinyong.com/notes/why-coding-agents-still-need-jenkins/) · [Jenkins.io Guest Post](https://www.jenkins.io/blog/2026/12/23/why-ai-agents-still-need-jenkins/) · [HOL Blog](https://hol.org/blog/why-coding-agents-still-need-jenkins-building-jops-for-jenkins))
- [How I Built JOps for Jenkins](https://perrinyong.com/en/notes/building-jops-for-jenkins/) ([中文版](https://perrinyong.com/notes/building-jops-for-jenkins/))
- [AI Agents Can Already Run Builds, So Why Do We Still Need Jenkins? Designing JOps for Jenkins](https://perrinyong.com/en/notes/jenkins-build-identity-blog/) ([中文版](https://perrinyong.com/notes/jenkins-build-identity-blog/))
- [Operating Existing Jenkins Safely with AI Agents: JOps CLI & Agent Skill Guide](https://perrinyong.com/en/notes/jops-for-jenkins-cli-and-agent-skill-guide/) ([中文版](https://perrinyong.com/notes/jops-for-jenkins-cli-and-agent-skill-guide/))
- [CI Tool Selection in the Agent Era: Comparing Woodpecker CI and Jenkins under Native Multi-OS & Agent API Constraints](https://perrinyong.com/en/notes/agent-era-ci-tool-selection/) ([中文版](https://perrinyong.com/notes/agent-era-ci-tool-selection/))
- [Jenkins Architecture and Execution Internals: Executors, Workspaces, and `@tmp` Control Files](https://perrinyong.com/en/notes/jenkins-architecture-internals/) ([中文版](https://perrinyong.com/notes/jenkins-architecture-internals/))
- [Jenkins Script Invocation & Exit Codes Across Pipeline, Batch, Shell, and C# Processes](https://perrinyong.com/en/notes/jenkins-cross-language-integration/) ([中文版](https://perrinyong.com/notes/jenkins-cross-language-integration/))

- **Related**: Listed in [Awesome CLI for Agents](https://github.com/PerrinYong/awesome-cli-for-agents) ([searchable web directory](https://perrinyong.github.io/awesome-cli-for-agents/)), a curated catalog and `SKILL.md` of 90+ `--json`, non-interactive, token-lean CLI tools for AI coding agents.

## Try a 60-Second Read-Only Check & Shape `v0.2.0`

JOps is actively shaped by real controller trials—community feedback on [`community.jenkins.io`](https://community.jenkins.io/t/jops-for-jenkins-an-agent-skill-and-zero-dependency-go-cli-for-building-and-operating-jenkins-ci-cd-with-coding-agents/38036) directly drove parallel branch step-log isolation in `v0.2.0-rc.7` and explicit `pipeline-rest-api` capability gap diagnosis in `v0.2.0-rc.8`.

You can evaluate JOps safely against an existing Jenkins controller with **zero writes and zero server-side plugins** (nothing mutates or triggers unless `--apply` is passed):

1. Install the [Codex plugin](#install-with-codex), [project Skill](#claude-code-opencode-github-copilot-cli-and-pi), or [standalone CLI](#quick-start).
2. Ask your coding agent: *"Why did `<job>` fail recently? Read-only check only—do not trigger or modify anything."* (or run `jops run diagnose --max-bytes 8192 <job> <build>`).
3. Tell us what happened—especially if you hit any of these real-world scenarios:
   - **Agent friction:** Where did your coding agent still make a wrong assumption or need extra manual hints?
   - **Enterprise topology:** Reverse proxies, custom subpaths, SSO/OIDC headers, or restricted `403` permission boundaries.
   - **Complex pipelines:** Multi-repo (`Multi-SCM`) checkouts, Global Shared Libraries, matrix/parallel stages, or missing workflow primitives.

👉 **[Submit a 30-Second Trial Feedback Report](https://github.com/PerrinYong/jops-for-jenkins/issues/new?template=01-trial-feedback.yml)** · **[Request a CI/CD Workflow](https://github.com/PerrinYong/jops-for-jenkins/issues/new?template=02-workflow-request.yml)** · **[Join GitHub Discussions](https://github.com/PerrinYong/jops-for-jenkins/discussions)**

If JOps saves you tokens or debugging time, please also consider giving it a ⭐ **[Star on GitHub](https://github.com/PerrinYong/jops-for-jenkins)** so other Jenkins engineers and agent builders can find it.

## License

[Privacy](PRIVACY.md) · [Terms](TERMS.md) · [Security reporting](SECURITY.md) · [Support](https://github.com/PerrinYong/jops-for-jenkins/issues)

JOps is an independent project maintained by [PerrinYong](https://github.com/PerrinYong). It is not affiliated with or endorsed by the Jenkins project or OpenAI. Jenkins® is a registered trademark of LF Charities Inc.

Licensed under the [Apache License 2.0](LICENSE). A [Simplified Chinese reference translation](LICENSE.zh-CN.md) is also included.
