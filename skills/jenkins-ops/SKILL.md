---
name: jenkins-ops
description: Use Jenkins through stable HTTP APIs and the jops CLI for discovery, status, builds, logs, jobs, nodes, configuration, and diagnostics. Apply when an agent must inspect or operate Jenkins without browser automation; do not use for designing generic CI/CD systems that do not involve Jenkins.
---

# Jenkins Ops

Use Jenkins as the deterministic execution system and the agent as the planner and diagnostician. Prefer the repository's `jops` binary when it implements the operation; otherwise call an official Jenkins API directly. Do not use browser automation.

## Workflow

1. Find `jops` in `PATH` or build it from this repository with `go build ./cmd/jops`.
2. Run `jops capabilities` to learn what this binary actually implements.
3. Set `JENKINS_URL`, `JENKINS_USER`, and `JENKINS_TOKEN`, then run `jops discover`. Never place a token in command arguments, logs, plans, or messages.
4. Inspect current state before selecting an operation. Do not infer installed plugins or permissions from a generic Jenkins version.
5. Prefer official Remote API, then JCasC/Jenkinsfile, object `config.xml`, official Jenkins CLI, documented plugin APIs, tested internal endpoints, and finally curated Groovy.
6. Return the observed result and verification evidence. Distinguish facts from assumptions and unavailable data.

Read [references/http-api.md](references/http-api.md) when using `jops api` or implementing a missing HTTP operation. Read [references/safety.md](references/safety.md) before any operation that can mutate Jenkins or trigger a Job.

## Boundaries

- Read-only discovery is safe by default. External writes, build triggers with unknown side effects, deletes, overwrites, restarts, credential/plugin changes, and Script Console execution require explicit authorization immediately before execution.
- A GUI request observed in browser developer tools is not automatically a supported API. Treat undocumented Stapler endpoints as version-coupled internals.
- Script Console requires `Administer` and is controller/agent remote code execution. Do not use it as an ordinary fallback.
- Keep high-level changes deterministic: inspect, plan, validate, apply, re-fetch, verify, and retain a recoverable snapshot where supported.
