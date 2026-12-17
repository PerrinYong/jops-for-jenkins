# Jenkins agent playbook

English | [简体中文](agent-playbook.zh-CN.md)

Pick one row. Default to read-only. Confirm the target and effects before writes. Commands omit the `jops` prefix. Substitute project inputs.

Use the CLI selected by the active Skill. Keep `--profile NAME` on every live profile command. For a new connection run `doctor --profile NAME JOB`. For Windows DPAPI use `tools/invoke-jops.ps1 -- <command>`. Pass only non-secret parameters.

## Find a build

| Known | Run | Check |
|---|---|---|
| Job, branch, version | `run find --param BRANCH=main --param VERSION=1.2 team/app` | `latest` is the newest match. Use `previousSuccess` only for history |
| Build number | `run report team/app 42` | Result, SCM, stage evidence and archive links |
| Failed run | `run diagnose --max-bytes 8192 team/app 42` | First failed stage and log tail. Check external receipts separately |
| Queue delay | `queue list` → `node doctor worker-1` | Reason, labels, offline status, executors |
| Interrupted client | `run watch --changes-only --file ticket.json` | Follow the original queueId. Never retrigger blindly |

## Build and deliver

1. Read the target Jenkinsfile. Establish compile, package or release intent. List repository writes, uploads and tags.
2. Check the Jenkinsfile branch, target SHA and submodule pins. Lock all nodes to one SHA.
3. `run preflight --node worker --param BRANCH=main --param VERSION=1.2 team/app` → Check job-wide `inQueue` and visible `running` builds. Verify scope, parameters and SHA before reuse. Empty results cannot rule out a previous trigger.
4. For an authorized new build use `run trigger --apply --follow --progress stages --out new-ticket.json --param BRANCH=main --param VERSION=1.2 team/app`. Supply explicit scope and release flags.
5. `run report --match '*manifest*.json' team/app 42` → Verify each checkout. Read back manifests, packages and symbols per project contract. Match batch, size, SHA-256, URL, repository revision, upload receipts and tags.

**Report**　Build URL · result · actual SHA · version/batch · artifact URL/size/hash · external writes · unverified items

## Configure and maintain

| Situation | Shortest path |
|---|---|
| Private network timeout or 502 | Check proxy with `connection inspect` → `connection test`. Use `--no-proxy` where permitted. Reconcile timed-out POSTs first |
| Login failure | `auth check team/app`. Prefer a protected API token. Check identity for 401 and permissions or crumb messages for 403. No token per agent |
| Missing parameter | Check `parameters` via `job inspect team/app`, then the SCM branch and parameter registration. Never release just to refresh parameters |
| Create or edit a job | Create with `job render-scm` or privately copy XML via `job export`. Run `job plan` → authorize → `job apply` → review readback. Snapshot before updates |
| Online node lacks a tool | Check service identity, PATH, versions and permissions on the executor. Test Git and SVN from each node |
| Configuration ownership | Tools on nodes, paths in pipelines, inputs in parameters, secrets in Credentials bound only when used |
| Restructure a pipeline | Split checkout, environment, platform builds, assembly, verification and delivery. Preserve dependencies and artifact identity |
| Slow multi-node build | Parallelize independent work. Serialize shared copies. Keep Git objects on rebuild, clear only dedicated stale outputs, verify hashes and time cold/warm checkouts |
| Success without packages | Check inputs → skipped packaging → archive rules → external manifest. Compilation alone proves no delivery |
| Partial release | Check commits, uploads and tags separately. Resume missing steps only. Stop on identity or hash mismatch |
| Release an accepted batch | Where supported, pin the original batch and repository revision. Verify original bytes. Never silently rebuild, overwrite or retag |

[Commands and recovery](operations.md) · [Authentication](authentication.md) · [Nodes and platforms](production-practices.md) · [Maintenance](maintenance.md) · [API](http-api.md)
