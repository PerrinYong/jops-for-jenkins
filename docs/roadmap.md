# Roadmap

English | [简体中文](roadmap.zh-CN.md)

**JOps for Jenkins** prioritizes pipeline engineering and on-demand maintenance. [Ecosystem research](history/2026-09-05-ecosystem-and-demand.md) and user feedback guide development. Recurring, verifiable engineering tasks take priority over routine monitoring.

## Delivery order

1. Installation and upgrades. Pin Core, JDK and plugins. Preserve security settings and recovery paths.
2. Controllers, nodes and environments. Maintain JCasC, connect nodes and verify tools and environment in real executors.
3. Jobs and pipelines. Create and update from Jenkinsfile or existing XML, orchestrate dependencies, review before applying and verify after writing.
4. On-demand execution and repair. Collect results, logs and test evidence for one execution, correct the source and repeat acceptance.

Reuse JCasC, the official CLI and deployment tooling before adding subcommands. Exclude persistent watchers, inspection platforms and default monitoring jobs.

## Implemented

- Token-first launcher with a build cache, connection and identity checks, job preflight and offline diff, read-only node diagnosis, stage tracking, reports and SHA-256 checks for downloads.
- Bounded HTTP, path and redirect checks, explicit crumb retry and sensitive header filtering.
- Build tickets, checkpoints, queue 404 recovery and distinct result and timeout exit codes.
- Bounded log tails using server offsets. Diagnostic bundles indicate evidence availability.
- Job XML plan/apply/verify, creation, updates, snapshot recovery and normalization differences.
- `job render` for local Jenkinsfile to sandboxed inline Pipeline XML.
- `job render-scm` for constrained GitSCM Pipeline XML with credential ID, branch, Jenkinsfile path and optional recursive submodules.
- Offline private controller proxy inspection and explicit `--no-proxy` on HTTP workflows.
- Reusable controller/node JCasC, environment validation and downstream orchestration examples.
- Field-tested guidance on static nodes, service identities, GitSCM, release effects, artifact ownership and partial failure.
- Read-only node, queue and plugin queries. Experimental JCasC schema/check.
- Real Windows Jenkins LTS acceptance suite, plus protocol and CLI regression tests.

## Release acceptance gaps

- Real Multibranch SCM indexing, branch deletion and lifecycle. Inline/SCM Pipeline, JCasC, a separate Windows node and orchestration passed isolated acceptance. See the delivery record.
- Actual tool execution and real nodes on Linux and macOS. Compilation alone is insufficient.
- Enterprise proxies, private CAs, permission changes, controller restarts and deleted builds.
- At least three independent users. Measure time to first useful build, node onboarding, environment changes, pipeline repair success and manual diagnosis time.
- User confirmation of licensing, public release and final community posts and accounts.

## Expand only with evidence

Prioritize JCasC live/source drift, native validation, empty collections, supplementary files, Secret Source and reload semantics. The current config.xml plan cannot substitute for semantic JCasC comparison. Plain text comparison is insufficient.

Defer remote node commands, effective environment inference, a JJB provider, background events and an MCP adapter. Prefer jk or the official CLI for routine administration. Prepare reproducible cases and upstream contributions for general defects.

[Historical community drafts](history/2026-09-05-community-participation-drafts.md) live in `docs/history/`. Ground public capability claims in current verification records.
