---
name: jops-for-jenkins
description: Use JOps for Jenkins to design and maintain pipelines, inspect nodes, configure jobs, track builds, diagnose failures and verify artifacts. Use for controller installation and upgrades, Jenkinsfile orchestration, JCasC, config.xml, Remote API and official CLI workflows.
---

# JOps for Jenkins

English | [简体中文](SKILL.zh-CN.md)

Start with one row. For recurring build, delivery and configuration decisions, use the [agent playbook](docs/agent-playbook.md). Skip inventory when the job or run is known.

Resolve `bin/jops` (Windows `bin/jops.exe`) relative to this file and invoke by absolute path from the caller’s directory. On first use or upgrade run `doctor --offline`, then `doctor --profile NAME [JOB]`. Stop and [reinstall](docs/distribution.md) on missing packaged files or a version mismatch. Source checkout only: `go run ./tools/jops`. For Windows DPAPI use the bundled `tools/invoke-jops.ps1 -- <args>`. Omit the standalone `--` with `-File`. Put options before the job. Use `--no-proxy` only for approved direct routes. See [authentication](docs/authentication.md) for setup. Keep secrets out of arguments, output and plans.

| Need | First action |
|---|---|
| Before a new build | `run preflight --node worker --param BRANCH=main team/app`. Verify inputs, SCM, nodes, queue and recent matches. |
| Collect evidence | `run report --match '*manifest*.json' team/app 42` to download and hash. For files alone use `artifact fetch --match '*.json' team/app 42`. |
| Access or configuration | `auth check team/app`, `connection test`, `node doctor --all`, `job inspect team/app`, offline `job diff before.xml after.xml`. |
| Latest run, prior success, queue, active builds, parameter names or artifact links | `run find --param BRANCH=main team/app`. Omit or repeat non-secret filters. A missing match in the visible window proves neither absence nor safety to retrigger. |
| Known build or failure | `run inspect team/app 42` for all archive links, `run diagnose --max-bytes 8192 team/app 42` for failure evidence. |
| Authorized build and result | Verify project inputs and side effects. `run trigger --apply --follow --progress stages --out NEW.json --param BRANCH=main team/app`. Omit `--follow` to return after ticket sync. |
| Interrupted wait | `run watch --changes-only --file NEW.json` or `--resume events.jsonl`. Never replay an ambiguous write. Check queue and history. |
| New project or environment | [Project integration](docs/project-integration.md), project AGENTS, target Jenkinsfile and scripts. Keep project semantics and site inventory outside this tool. |
| Unknown controller, node or plugin | `connection inspect` offline, then only the required `discover`, `node inspect`, `queue list` or `plugin inventory`. |
| Edit or create jobs | [Operations](docs/operations.md). Export existing XML privately or render inline/SCM XML. Plan, confirm, apply with recovery snapshot, re-fetch and verify. |
| Controller, nodes, upgrades or orchestration | [Maintenance](docs/maintenance.md), [production practices](docs/production-practices.md), [JCasC](examples/controller-node.yaml), [Pipeline](examples/orchestrate.Jenkinsfile). |
| Deeper configuration or missing command | [API](docs/http-api.md) and [safety](docs/safety.md). Use targeted `api` requests, JCasC, Jenkinsfile, config.xml, official CLI or documented plugin APIs. Keep unknown plugin fields. |
| Evaluate support | [Acceptance](docs/acceptance.md), [architecture](docs/architecture.md). |

Default to read-only. Require explicit authorization for the exact target and effects before writes, triggers, plugin or credential changes, restarts, deletes, Script Console or arbitrary node commands. Never infer delivery from SUCCESS alone. Check project evidence and mark unknown, inaccessible or truncated results. Observe on demand only.
