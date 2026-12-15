# Operations

English | [简体中文](operations.zh-CN.md)

Examples use `jops` as shorthand. Windows agents should use `tools/invoke-jops.ps1 -- <command>`. Otherwise run `go run ./tools/jops` at the repository root with a protected environment or `--auth-secret-file`. See [Jenkins authentication](authentication.md). Options precede positional arguments.

## Start with what you know

For a known run, use `jops run inspect team/app 42` for archives or `jops run diagnose --max-bytes 8192 team/app 42` for failure evidence. Missing tests, stages, plugins or permissions cannot establish success.

### Find a build

```sh
jops run find --param BRANCH=main --param CHANNEL=candidate team/app
```

One read-only query scans the latest 25 builds by default. Set `--limit 1..100` to adjust. Without filters, the request excludes historical parameter values. Filters match each non-secret name and value exactly. Use `true` or `false` for booleans. Output excludes parameter values.

- `latest` identifies the highest matching build number, including failed or unfinished runs. If it has yet to succeed, `previousSuccess` shows an earlier matching success in the window when available. Summaries include up to five archive links. For `moreArtifacts`, use `run inspect` for the complete list.
- `buildable`, `inQueue`, `queueId` and `parameterNames` describe the job. `running` covers all active runs in the window. Online parameter names can lag behind the target Jenkinsfile. Unavailable status fields are null.
- `latest=null` means the visible window has no confirmed match. `unverified` counts missing parameters and values that cannot be compared. A lookup provides no concurrency lock. After an interruption or timeout, reconcile the ticket. Never retrigger from an empty result. Verify source SHA, checksums and external release status against the project contract.

### Run after authorization

```sh
jops run trigger --apply --follow --out ticket.json --checkpoint events.jsonl --wait 20m --param BRANCH=main team/app
```

Confirm the source, nodes, parameters and external write authorization. Use Credentials Binding inside the job for secrets. Reserve new files before triggering. Save the ticket to disk before tracking the same queueId. Omit `--follow` and `--checkpoint` to stop after saving the ticket.

`--follow` and `run watch --changes-only` report state changes with build details in `summary`. Only the first queue reason appears. Check the journal for countdowns and later changes. For every event and the complete `build`, use regular `run watch` or specify a new `--checkpoint` file, which syncs every event.

- Resume with `jops run watch --changes-only --file ticket.json` or `jops run watch --changes-only --resume events.jsonl`. On queue 404, match only the queueId within the last 100 builds of the same job.
- Exit 3 means a final result other than SUCCESS. Exit 4 means the client timed out or stopped. Jenkins might still be running. The Windows launcher and binary preserve exit codes. `go run` maps nonzero exits to 1.
- On disconnect, invalid Location or ticket persistence failure, retain any known queueId and check the queue and history before doing anything else. Never trigger again automatically.

### Investigate further

Request only missing evidence. Use `jops node inspect worker-1` for an offline node and `jops queue list` for blocked work. Select Remote API fields directly when needed. This query retrieves the duration of the last completed build.

```sh
jops api 'job/team/job/app/lastCompletedBuild/api/json?tree=number,result,duration'
```

Save large responses to protected local files and read selectively. See [HTTP API](http-api.md) and [safety](safety.md) for deeper configuration through Jenkinsfile, JCasC, the official CLI and plugins.

## Job configuration

`job export --sensitive-output --out <private.xml> <job>` saves raw XML privately. Edit a copy minimally and preserve unknown plugin fields. You can also use Jenkins Job Builder `test` XML as input without implementing another job DSL.

`job plan --file desired.xml --out plan.json <job>` reads current configuration. Add `--create` for a new job under an existing folder. Plans report field paths, additions, deletions, changes and digests without sensitive values.

After review run `job apply --apply --file plan.json --snapshot <private-before.xml>`. Drift blocks changes. Use a single writer because a race remains between GET and POST. Jenkins defaults and other changes can produce verification-required. Review the differences and read back the actual configuration before accepting with `job verify --expected-sha <reviewed-actualSha> <job>`.

To recover, plan again using before.xml and apply the reviewed plan. Avoid blind snapshot uploads. Never automatically delete a newly created job as rollback.

[Maintenance](maintenance.md) owns installation, node onboarding and environment configuration. See [production practices](production-practices.md) for static multi-platform nodes, SCM and releases. This guide covers implemented `jops` job and build workflows.
