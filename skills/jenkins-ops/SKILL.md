---
name: jenkins-ops
description: Install, configure and maintain Jenkins CI/CD through official APIs, JCasC, Jenkinsfile, CLI and deterministic jops tools. Use for controller/node setup, environment configuration, job and pipeline creation/orchestration, on-demand execution, failure analysis and repair without browser automation. Not a continuous monitoring service or a generic non-Jenkins CI/CD designer.
---

# Jenkins Ops

Use Jenkins as the deterministic execution system and the agent as an on-demand CI/CD maintainer. Prefer the repository's `jops` binary when it implements the operation; otherwise reuse JCasC, Jenkinsfile, official CLI or APIs. Do not use browser automation or establish ongoing monitoring unless explicitly requested.

## Workflow

1. Find `jops` in `PATH`. When working from the source repository, build it with `go build ./cmd/jops`; a standalone copy of this Skill does not contain the CLI sources.
2. Run `jops capabilities` to learn what this binary actually implements.
3. Set `JENKINS_URL`, `JENKINS_USER`, and `JENKINS_TOKEN`, then run `jops discover`. Never place a token in command arguments, logs, plans, or messages.
4. Inspect current state before selecting an operation. Do not infer installed plugins or permissions from a generic Jenkins version.
5. Prefer official Remote API, then JCasC/Jenkinsfile, object `config.xml`, official Jenkins CLI, documented plugin APIs, tested internal endpoints, and finally curated Groovy.
6. Return the observed result and verification evidence. Distinguish facts from assumptions and unavailable data.

Read [references/http-api.md](references/http-api.md) when using `jops api` or implementing a missing HTTP operation. Read [references/safety.md](references/safety.md) before any operation that can mutate Jenkins or trigger a Job.

For installation, node onboarding, environment changes, creating and orchestrating pipelines, read [references/maintenance.md](references/maintenance.md). Use its assets only after adapting them to the actual controller and node; examples do not authorize writes or credential access.

For static Windows/macOS agents, private SCM, multi-platform releases, service-environment mismatches, proxy interception or partially completed publishing, read [references/production-practices.md](references/production-practices.md). These rules are derived from production maintenance; they remain subordinate to the target project's own configuration ownership and release policy.

For build tickets/checkpoints, bounded diagnostics, config plans/recovery and existing installation/node/environment tooling, read [references/operations.md](references/operations.md). Prefer these implemented workflows over hand-written polling. Do not infer full platform/plugin support from a successful unit test; ask for or inspect the relevant acceptance evidence.

## Boundaries

- Read-only discovery is safe by default. External writes, build triggers with unknown side effects, deletes, overwrites, restarts, credential/plugin changes, and Script Console execution require explicit authorization immediately before execution.
- A GUI request observed in browser developer tools is not automatically a supported API. Treat undocumented Stapler endpoints as version-coupled internals.
- Script Console requires `Administer` and is controller/agent remote code execution. Do not use it as an ordinary fallback.
- Keep high-level changes deterministic: inspect, plan, validate, apply, re-fetch, verify, and retain a recoverable snapshot where supported.
