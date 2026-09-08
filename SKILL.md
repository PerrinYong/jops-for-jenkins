---
name: jenkins-harness
description: Configure, build, operate and repair Jenkins CI/CD systems through stable APIs, JCasC, Jenkinsfile, config.xml, official CLI and repository tools. Use for Controller installation or upgrade, node and environment setup, Job/Pipeline creation and orchestration, build execution, evidence collection and maintenance iteration without browser automation or continuous Agent monitoring.
---

# Jenkins Harness

Treat this repository as one Jenkins maintenance system: this file routes the task, `docs/` holds the maintained knowledge, `tools/` performs deterministic operations, `examples/` supplies adaptable configuration, and `tests/` records what has actually been verified.

Run the tool from source at the repository root:

```sh
go run ./tools/jops <command>
```

Set `JENKINS_URL`, `JENKINS_USER`, and `JENKINS_TOKEN`, or use `--token-file`. Never put secrets in arguments, plans, logs, fixtures, diffs, or messages.

## Route by maintenance situation

- **Unknown Controller or connection failure:** Read [HTTP and authentication](docs/http-api.md). Run `connection inspect`, then `discover`; use `node list`, `queue list`, and `plugin inventory` only for the state needed by the task.
- **Install, upgrade, add nodes, or configure environments:** Read [maintenance lifecycle](docs/maintenance.md), then the relevant sections of [production practices](docs/production-practices.md). Adapt [Controller/Node JCasC](examples/controller-node.yaml) and verify the actual service identity and executor environment.
- **Create or change a Job/Pipeline:** Read [operations](docs/operations.md). Prefer the repository-owned Jenkinsfile. For a new inline or single-branch SCM Job, use `job render` or `job render-scm`, then `job plan`, explicit confirmation, `job apply`, re-fetch, and `job verify`.
- **Orchestrate multiple jobs or platforms:** Read the pipeline and artifact sections in [production practices](docs/production-practices.md). Adapt [orchestration example](examples/orchestrate.Jenkinsfile); pass one immutable revision or artifact identity through the whole build.
- **Trigger, inspect, or repair a build:** Read [operations](docs/operations.md). Trigger only after confirming side effects and reserving a ticket. Use `run watch` only while the current task must wait. For an existing failure, go directly to `run diagnose`, fix the owning source, and rerun a controlled verification.
- **Need an operation not implemented by `jops`:** Read [API guidance](docs/http-api.md) and [safety boundaries](docs/safety.md). Prefer official Remote API, JCasC/Jenkinsfile, object `config.xml`, official CLI, and documented plugin APIs in that order. Do not infer a stable API from a browser request.
- **Evaluate support or plan further work:** Read [acceptance evidence](docs/acceptance.md), [architecture](docs/architecture.md), and [roadmap](docs/roadmap.md). Historical research and community drafts are under `docs/history/`; they are evidence, not current product routing.

## Invariants

- Read-only inspection is the default. Any Jenkins write, build with unknown side effects, credential/plugin change, restart, delete, Script Console action, or arbitrary node command requires explicit authorization for the exact target immediately before execution.
- Keep changes attributable and recoverable: inspect → plan → confirm → apply → re-fetch → verify. Preserve a protected snapshot where supported.
- Never replay an ambiguous write. A timeout or 502 after triggering may mean Jenkins accepted it; reconcile queue/build state first.
- Report unavailable, inaccessible, truncated, and unknown evidence as such. Do not manufacture success from missing data.
- This is an on-demand maintenance capability, not an Agent-hosted scheduler, background monitor, MCP requirement, or replacement for Jenkins itself.
