# Roadmap

English | [简体中文](roadmap.zh-CN.md)

## Development sequence

Help agents build, maintain, run, repair and verify Jenkins pipelines. Apply the [design principles](architecture.md) to recurring work, informed by [jk](https://github.com/avivsinai/jenkins-cli) and [earlier research](history/2026-09-05-ecosystem-and-demand.md). These phases describe priorities. Versions and dates depend on acceptance.

| Phase | Scope | Acceptance goal |
|---|---|---|
| 1 · Efficient calls | Establish a baseline, scope flags, generate references and check Skill examples, add folder search, latest builds, filtered history pages, parameter sources and list inputs | Common reads need no helper scripts. Reject irrelevant flags before requests, signal incomplete results and bound output |
| 2 · Commit to build | Identify the primary source, libraries, PR head and merge revisions. Find and watch commits, disambiguate reruns, simplify tickets and controlled cancellation | Correlate automatic builds accurately, surface uncertainty and prevent duplicate triggers |
| 3 · Repair | Separate scan and output budgets, isolate stage and step logs, filter failed tests and compare against prior success | Locate evidence in few calls and distinguish new regressions from existing failures |
| 4 · Pipeline engineering | Discover relevant capabilities, simplify SCM creation and focused edits, cover Multibranch, indexing, lightweight review and first-build checks | Create or modify an authorized pipeline from a repository, preserve unrelated fields and verify behavior |
| 5 · Delivery and evaluation | Verify multi-platform sources, artifacts, project contracts and external receipts. Test recovery across sessions and compare real agents | Detect incorrect delivery after successful builds and publish reproducible conditions and limitations |

Maintain upgrades, node environments, authentication, compatibility and security throughout. Reuse JCasC, the official CLI and deployment tools. Independent phase 4 engineering guides can advance earlier. See [acceptance](acceptance.md) for evidence.

## Phase 1 status

Source now includes scoped options, the [command index](commands.md), bounded discovery, pinned latest reads, filtered pages and list parameters. See [operations](operations.md). Offline CLI samples still need follow-up with real Jenkins pagination, plugin parameter behavior and model costs. Published and installed plugins may use older binaries.

## Evaluation tasks and method

| Tasks | Inputs and success conditions |
|---|---|
| T01–T03 | Find a named job, understand its pipeline and locate the latest parameter-matched success. Check exact path, configuration and build number |
| T04–T06 | Wait for a commit, trigger with multiple inputs and resume after interruption. Verify source, actual inputs and original queueId without duplicate builds |
| T07–T10 | Create SCM and Multibranch jobs, edit one field and simulate concurrent changes. Check first build, indexing, unrelated fields and drift rejection |
| T11–T13 | Locate a failure in a large log, isolate regressions and verify a repair. Check the step, new failures and actual outcome |
| T14–T16 | Detect incorrect artifacts, verify multi-platform delivery and read the latest report. Check digests, receipts and build identity |

Hold model, prompt, project and isolated Jenkins snapshot constant across direct API, jk, prior and current JOps. Measure success, false success, unauthorized actions and duplicate triggers before comparing human intervention, tool calls, API requests, input/output tokens, agent active time and Jenkins waiting. Target zero critical false positives, unauthorized writes and duplicate triggers. Aim for 1–2 calls on simple reads and 1–3 for routine failure evidence. Model savings require measurement.

## Existing engineering capabilities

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
- Exercise all six native launch paths and verify real Linux and macOS Jenkins workers separately. See the [acceptance records](acceptance.md) for host coverage.
- Enterprise proxies, private CAs, permission changes, controller restarts and deleted builds.
- At least three independent users. Measure time to first useful build, node onboarding, environment changes, pipeline repair success and manual diagnosis time.
- User confirmation of licensing, public release and final community posts and accounts.

## Expand only with evidence

Prioritize JCasC live/source drift, native validation, empty collections, supplementary files, Secret Source and reload semantics. The current config.xml plan cannot substitute for semantic JCasC comparison. Plain text comparison is insufficient.

Defer remote node commands, effective environment inference, a JJB provider, background events and an MCP adapter. Prefer jk or the official CLI for routine administration. Prepare reproducible cases and upstream contributions for general defects.

[Historical community drafts](history/2026-09-05-community-participation-drafts.md) live in `docs/history/`. Ground public capability claims in current verification records.
