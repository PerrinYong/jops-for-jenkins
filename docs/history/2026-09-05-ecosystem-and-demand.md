# JOps for Jenkins ecosystem and needs assessment (2026-09-05)

English | [简体中文](2026-09-05-ecosystem-and-demand.zh-CN.md)

> Historical snapshot. After this initial study, the user clarified priorities around CI/CD installation, configuration, nodes, environments, job and pipeline orchestration, and on-demand repair. Watching daily builds is now secondary. See the [roadmap](../roadmap.md) for current priorities and [acceptance records](../acceptance.md) for verified capabilities. Public issue volume cannot replace target user feedback.

## Findings

The strongest near-term opportunity was to make results trustworthy and failures recoverable through deterministic contracts. The study supported exactly three workstreams.

1. Establish HTTP safety and accuracy through strict non-2xx handling, bounded bodies, constrained retries and crumb handling, and stable machine-readable output.
2. Build a recoverable `Trigger → Queue → Build → Failure bundle` workflow. Persist correlations, handle disappearing queue items, page large logs by byte and bound diagnostic output.
3. Implement read-only JCasC `plan`, then explicitly confirmed `apply + verify`. Reuse native plugin validation, export and reload. Avoid a separate Jenkins configuration schema.

These reports identify concrete engineering problems. Commercial demand remains unproven. The 11 deduplicated clusters identify at least 13 distinct public reporters. Most clusters have one reporter. Stars, likes, votes, watchers and plugin install rates measure interest or adoption only.

## Scope and methods

- Observation date was 2026-09-05.
- Local evidence included the then-current `README.md`, architecture and roadmap, CLI, Jenkins client, former skill package and private concept notes. Later restructuring removed the old paths. Start at root `SKILL.md` today.
- External research prioritized official Jenkins documentation, plugin pages, upstream repositories, releases, issues, PRs and original community posts.
- Versions, commits and installation rates reflect the observation date.
- Private market, version and competitive assumptions were hypotheses only.

Evidence grades

- **A** Two independent users reported the same problem, or reproducible data or upstream confirmation exists.
- **B** One user supplied concrete environment, symptoms or reproduction steps.
- **C** Release notes, maintainer statements or interest signals show capabilities or direction only. Demand size remains unknown.

## Implementation at the start of the study

Subsequent work verified configuration and builds on isolated Jenkins 2.568.3 with Temurin 21 on Windows. For current support consult root `SKILL.md`, README, command help and tests. This section preserves the earlier snapshot.

The following capabilities could be verified at that time.

- `jops capabilities` printed a registry. Root `SKILL.md` and command help later replaced it.
- `jops discover` retrieved instance information.
- `jops api` called relative Jenkins endpoints.
- A general HTTP client provided basic JSON and text output.

We found no implemented context/keychain support, build watcher, log pagination, failure bundles, JCasC plan/apply, Node Doctor, environment explanation or event daemon. Community posts should avoid claiming these features.

Concurrent testing that day revealed two constraints. Related fixes still awaited acceptance.

- Jenkins 2.568.3 with Temurin 21 on Windows loopback returned XML 1.1 declarations in `config.xml` through XStream. Go’s `encoding/xml` rejected them. The parser needed explicit compatibility and an original-byte SHA separate from normalized data.
- After `createItem`, Jenkins adds defaults and normalizes `config.xml`. Byte equality is an unreliable acceptance test. Return `verification-required` pending semantic normalization, comparison and failure injection on a real instance.

## Ecosystem snapshot

| Project | Observed state | Implication for JOps for Jenkins |
| --- | --- | --- |
| Jenkins | [LTS 2.568.3 and weekly 2.580](https://www.jenkins.io/download/). LTS 2.568.3 shipped on 2026-09-02 and requires JDK 21 or 25 | Include the observed LTS in protocol and plugin compatibility tests |
| Jenkins Remote API | [Official Remote API](https://www.jenkins.io/doc/book/using/remote-access-api/) supports JSON/XML, triggering, creating/copying jobs, depth and API token auth | Reuse the API. Focus `jops` on orchestration, deterministic errors and policy |
| Jenkins CLI | [Official CLI](https://www.jenkins.io/doc/book/managing/cli/) `build` supports parameters, wait, follow, logs and exit status. `console` supports follow/tail | Ordinary `run` and `log -f` alone add little |
| `avivsinai/jenkins-cli` (`jk`) | [v0.0.36](https://github.com/avivsinai/jenkins-cli/releases/tag/v0.0.36), 2026-08-11. Tag `18e1c06a440cf339f4047678500ce85225919387`, observed `main` at `6f7302851537b11fe7d31b64a61dbfc3e0376215` | Covers contexts, keychains, runs, logs, queue, jobs, nodes, credentials, plugins and an agent skill. Avoid duplicating a broad CLI |
| `ysmaoui/jkit` | [v0.6.0](https://github.com/ysmaoui/jkit/releases/tag/v0.6.0), 2026-07-23. Tag `4b244fa169f08a6486f98b4a58886dfe229ea7e0`, observed `main` at `c9630d06f9081f11239a1c9e2f484bd2c1594073` | Focuses on terminal and agent trigger, wait, stage logs and diagnosis. Study its log pagination |
| JCasC | Plugin [2121.v86fe99d4b_b_a_b_](https://plugins.jenkins.io/configuration-as-code/), 2026-08-30. Requires Jenkins 2.541.1. Installed on 14.5% of controllers. Release `86fe99d4bbab596883e25f5558507231a2e7c760` | Preferred configuration upstream. Adapt native `items`, reload, validation and export |
| Jenkins Job Builder | [6.5.0](https://pypi.org/project/jenkins-job-builder/6.5.0/), 2026-05-23. Tag `69287fa168a23565fb15b7f10a7f0c660ddd82bf`, observed `master` at `b77652aebc9077275b610a331079ad41cca24df0` | Active job definition compiler. Evaluate gaps in JCasC items, Job DSL and `config.xml` before a JJB provider |
| Jenkins MCP Server plugin | [0.203.v12a_6f2a_01d72](https://plugins.jenkins.io/mcp-server/), 2026-09-03. Requires Jenkins 2.541.3. Installation rate 0.012%. Release/main `12a6f2a01d726bb1a46adb7cc96c6dc72f817d24` | The official plugin covers MCP. Low adoption neither rules out demand nor justifies immediate adapter work |
| Codex agent skills | [Official Skills documentation](https://learn.chatgpt.com/docs/build-skills) describes reusable instructions, resources and optional scripts with progressive disclosure. Plugins are preferred for reusable distribution | Initial recommendation was a thin skill package. The project now uses only root `SKILL.md` without separate packaging |

JCasC also supported native `items` and `actionOnUndeclaredItems`, per the [official jobs demo](https://github.com/jenkinsci/configuration-as-code-plugin/blob/master/demos/jobs/README.md). This weakened the earlier assumption that JCasC managed only global configuration and JJB deserved a top-three priority.

## Evidence from 11 distinct issue clusters

| # | Problem and evidence | Independent reporters | Reproduction or handling | Grade | Project implication |
| --- | --- | ---: | --- | --- | --- |
| 1 | Clients lose queue-to-build mapping when entries expire [JENKINS-31039 / jenkins#21493](https://github.com/jenkinsci/jenkins/issues/21493) | 1, excluding 13 votes and 28 watchers | Queue URL returned 404 about 30 seconds after execution began, before slow clients could correlate. Reopened/blocker | A | Save ID, URL and state. Capture `executable` early and handle 404 |
| 2 | Silent log truncation or connection failure [jkit#9](https://github.com/ysmaoui/jkit/pull/9), [mcp-server#92](https://github.com/jenkinsci/mcp-server-plugin/issues/92) | 2 | jkit read only the first 10 MB of a 395 MB log and missed the failure. A 3,195,040-line log broke SSE for an MCP user. jkit now advances by bytes read with bounded tail, head and streaming grep | A | Page by consumed bytes, expose `more/truncated/nextOffset` and label partial output |
| 3 | Agents need human help to complete CI feedback [jkit community post](https://community.jenkins.io/t/jkit-a-small-jenkins-cli-for-the-terminal-driven-workflow/36859) | 1, excluding 2 likes | The author manually followed trigger → wait → failed stage log → diagnosis. jkit addresses this | C | Validate with a prototype and interviews. Sample too weak for market estimates |
| 4 | False zero-valued successes on HTTP and auth errors [jenkins-cli#101](https://github.com/avivsinai/jenkins-cli/issues/101) | 1 | Jenkins 2.541.x, Windows, wrong username and valid token produced `Run #0 SUCCESS` on 401/403/404. Fixed in `jk` v0.0.35 | B | Require strict non-2xx handling, typed status and no fabricated successes |
| 5 | SSO, OIDC, gateway and token combinations vary [jenkins-cli#77](https://github.com/avivsinai/jenkins-cli/issues/77), [mcp-server#3](https://github.com/jenkinsci/mcp-server-plugin/issues/3) | 2 | `jk` documents browser login followed by a Jenkins token and possible bearer gateways for service accounts. OIDC discovery failed before MCP initialization | A | Model authentication layers and explicit errors. Basic or token support cannot establish universal SSO compatibility |
| 6 | Root, folder and multibranch discovery differ [mcp-server#136](https://github.com/jenkinsci/mcp-server-plugin/issues/136) | 1 | A root Pipeline visible through REST was missing in MCP. Fixed upstream | B | Test all three layouts. Distinguish absent, forbidden and unlisted |
| 7 | Drift between live Jenkins and JCasC can erase UI changes on restart [configuration-as-code#2689](https://github.com/jenkinsci/configuration-as-code-plugin/issues/2689) | 1 | User requested pre-restart warnings or blocking on differences. No stable one-step workflow | B | Read-only plan with source revision, live snapshot, expected hash and machine-readable risk |
| 8 | JCasC export may lose meaning [configuration-as-code#2811](https://github.com/jenkinsci/configuration-as-code-plugin/issues/2811) | 1 | Omitted empty `sids: []` caused problems after a nullability change. Related reports counted once | B | Treat export as evidence. Normalize, redact, validate and test round trips before relying on it |
| 9 | JCasC reload tokens, user auth and crumb routes cause 401/403 [configuration-as-code#2553](https://github.com/jenkinsci/configuration-as-code-plugin/issues/2553), [#2524](https://github.com/jenkinsci/configuration-as-code-plugin/issues/2524), [#2463](https://github.com/jenkinsci/configuration-as-code-plugin/issues/2463) | 3 | Three users reported token or auth path failures. Official docs describe both token and authenticated crumb endpoints | A | Discover versions and endpoints first. Record the auth route. Never switch protocols or replay on 403 blindly |
| 10 | MCP negotiation fails at initialize [mcp-server#184](https://github.com/jenkinsci/mcp-server-plugin/issues/184) | 1 | Python MCP SDK 1.27 sent `sampling.tools` and was rejected. Downgrading or omitting the field worked around it | B | MCP needs a separate matrix. Defer adapter work |
| 11 | Audit records may say only `Started` without the caller [mcp-server#51](https://github.com/jenkinsci/mcp-server-plugin/issues/51) | 1 | Cause and attribution differed between direct API and MCP streamable calls. Upstream classified this as enhancement | B | Treat actor, cause and request ID as audit requirements for writes |

Clusters 2 and 3 share the `jkit` author. Clusters 6 and 7 share one reporter. Visible usernames indicate at least 13 distinct people. Silent users, internal tickets and multiple accounts per person could not be assessed.

## Three proposed workstreams

### 1. HTTP safety and truthful results (immediate)

**Goal**　Agents distinguish success, Jenkins operation failure, authentication or authorization failure, protocol incompatibility, truncation and unknown outcomes.

**Reuse**　Go standard library, Jenkins HTTP semantics and documented token crumb exemptions. Fetch crumbs only on explicit evidence. Never replay arbitrary 403 writes.

**Implement locally**

- Strict status, content type and body limits.
- Retry classification and idempotency rules. Avoid automatic retries for writes with unknown effects.
- Header allowlists and redaction of sessions, tokens and internal proxy information.
- Synchronized schema, registry and skill tests. The registry was later removed. Output schemas and behavior tests remain.

**Acceptance criteria**

- Fixtures for 2xx JSON, 2xx text, HTML login, 401, 403, 404, 429, 5xx, oversized bodies and disconnected clients.
- No success objects for non-2xx. Explicit limits and bounded memory.
- Tests demonstrate that unsafe methods and crumb retries cannot unconditionally duplicate writes.
- No secrets in arguments, model-visible logs or diffs. Store sensitive raw XML recovery snapshots privately, away from models and public channels.
- Go changes pass `gofmt`, `go test ./...`, `go vet ./...` and build at the relevant paths. The current entry is `./tools/jops`.

### 2. Resumable watcher and bounded failure bundle

**Goal**　Recover build tracking and actionable, bounded failure evidence after a CLI or agent interruption, queue expiry or huge log.

**Reuse**　Official Remote API and progressive console endpoint. Study jkit’s byte offsets, `X-More-Data` and remaining-byte checks, tail, head and streaming grep. Report general issues upstream to Jenkins, jkit or MCP.

**Implement locally**

- Persistent checkpoint with controller ID, full job name, queue ID/URL, public parameter or cause fingerprint, trigger time, known executable, log byte offset and schema version.
- States `triggered → queued → executable-known → running → terminal`, plus `auth-failed`, `queue-expired`, `ambiguous` and `truncated`.
- Bounded bundle with result, available failed stage or step, selected logs, test summary, artifact metadata, URLs, provenance and truncation markers.
- Recover from verified Jenkins data only. Return `ambiguous` for multiple candidates.

**Acceptance criteria**

- Trigger parameterized and unparameterized jobs on disposable Jenkins LTS. Stop clients while queued and running. Resume the same build from checkpoints.
- Simulate queue 404 before and after capturing the executable. Prove recovery or consistently return `ambiguous`.
- Use a log over 50 MB with multibyte UTF-8 and a late failure. Verify no skipped or duplicate bytes, bounded memory and output, and explicit truncation.
- Test success, failure, cancellation, timeout, permissions changes, controller restart and multibranch full names.
- Keep stdout schema-based, progress on stderr and exit codes aligned to terminal state.

### 3. JCasC `plan → confirmed apply → verify`

**Goal**　Preview changes and applicability of submitted YAML read-only, obtain explicit confirmation, apply and verify readback.

**Reuse**　JCasC check/validate, export, reload, native `items`, supplementary file and conflict rules. [Reload documentation](https://github.com/jenkinsci/configuration-as-code-plugin/blob/master/docs/features/configurationReload.md) distinguishes reload-token endpoints from auth plus crumb and discourages Groovy reload.

**Implement locally**

- Instance-aware discovery of Core and plugin versions, endpoints, authentication and unsupported features with reasons.
- A plan containing source revision/hash, redacted normalized differences, validation diagnostics, risk, approvals and expected verification conditions.
- Compare expected live and source hashes before applying. Stop on drift.
- Read back and verify after applying. Withhold success if verification is unavailable.

**Excluded**　A complete custom Jenkins schema, automatic Script Console, silent changes to unknown plugin fields, deleting undeclared items by default, automatic plugin installation and restarts.

**Acceptance criteria**

- Fixtures for supplementary conflicts, empty lists, secret redaction, unknown plugin attributes, native items, UI drift, plugin version mismatches and concurrent edits.
- Accept XML 1.1 in `config.xml`. Keep original SHA separate from parsed and normalized semantics. Exercise defaults inserted after writing.
- Stable `plan` schemas for changes and no changes. Identical input and instance state yield deterministic output.
- Explicit authorization for `apply`. No blind retries on 403/409/5xx. Preserve actionable evidence and fail if verification fails.
- Generate and validate manual recovery materials initially. Claim automatic rollback only after real failure injection tests.

## Deferred or rejected options

| Option | Decision | Rationale |
| --- | --- | --- |
| MCP adapter/server | Defer | Official plugin evolves quickly. Installation at 0.012% and isolated issues give little justification for another protocol layer |
| Broad administration CLI | No near-term work | Official CLI and `jk` cover runs, logs, jobs, nodes, credentials and plugins |
| Arbitrary Groovy or Script Console | Exclude by default | High impact, difficult audit and idempotency, conflicts with stable API priority |
| Browser automation and internal Stapler endpoints | Reject | Unstable and inconsistent with architecture |
| JJB provider | Defer | JCasC supports native items. Quantify Job DSL and JJB gaps through plan pilots |
| Node Doctor, environment explanation, event daemon | Defer | Evidence weaker than for watcher or JCasC. Prioritize state and output contracts |
| Context, keychain and standard `run/log -f` parity | Defer as support | Existing implementations in `jk` and official CLI. Reuse OS keyring design as needed |
| Fork or rewrite `jk`, jkit, JCasC or JJB | Reject | Contribute generic fixes and docs upstream. Keep orchestration, policy and stable contracts here |

## Reuse, upstream contributions and local work

- **Reuse**　Official Jenkins API and CLI semantics, JCasC validation, reload, export and native items, proven jkit pagination and OS secret stores.
- **Contribute upstream first**　Endpoint inconsistencies, JCasC export round-trip defects, official MCP log pagination and cursors, public docs and reusable tests.
- **Build here**　Recoverable cross-request state, capability and risk registry, strict error and truncation schemas, approval policy, multi-source failure bundles and JCasC orchestration.

Upstream projects own Jenkins semantics. JOps for Jenkins converts asynchronous calls with uncertain outcomes and external effects into state transitions agents can verify. This was the gap that aligned with the project’s goals.

## Next validation round

Minimum research before announcing direction or expanding implementation

1. Pilot the watcher with 3–5 controller administrators. Record queue loss, log sizes, folders or multibranch layouts, SSO or gateways and diagnosis time. Count each organization once.
2. Pilot read-only JCasC planning on at least three setups covering one file, multiple supplementary files, and native items or Job DSL. Record export round trips, plugin and version differences and human decisions.
3. Link feedback to a fixture or document where it could not be reproduced. Avoid roadmap commitments based on unsupported opinions.

## Main sources

- Jenkins [Downloads and versions](https://www.jenkins.io/download/), [LTS changelog](https://www.jenkins.io/changelog-stable/), [Remote API](https://www.jenkins.io/doc/book/using/remote-access-api/), [CLI](https://www.jenkins.io/doc/book/managing/cli/)
- `jk` [Repository](https://github.com/avivsinai/jenkins-cli), [releases](https://github.com/avivsinai/jenkins-cli/releases), [skill](https://github.com/avivsinai/jenkins-cli/blob/main/skills/jk/SKILL.md), [contributing](https://github.com/avivsinai/jenkins-cli/blob/main/CONTRIBUTING.md)
- jkit [Repository](https://github.com/ysmaoui/jkit), [design](https://github.com/ysmaoui/jkit/blob/main/docs/DESIGN.md), [configuration](https://github.com/ysmaoui/jkit/blob/main/docs/configuration.md), [contributing](https://github.com/ysmaoui/jkit/blob/main/CONTRIBUTING.md)
- JCasC [Plugin page](https://plugins.jenkins.io/configuration-as-code/), [release](https://github.com/jenkinsci/configuration-as-code-plugin/releases/tag/2121.v86fe99d4b_b_a_b_), [reload](https://github.com/jenkinsci/configuration-as-code-plugin/blob/master/docs/features/configurationReload.md), [native items demo](https://github.com/jenkinsci/configuration-as-code-plugin/blob/master/demos/jobs/README.md)
- JJB [OpenDev repository](https://opendev.org/jjb/jenkins-job-builder), [6.5.0 PyPI](https://pypi.org/project/jenkins-job-builder/6.5.0/), [documentation](https://jenkins-job-builder.readthedocs.io/en/stable/index.html), [changelog](https://jenkins-job-builder.readthedocs.io/en/latest/changelog.html)
- Jenkins MCP Server [Plugin page](https://plugins.jenkins.io/mcp-server/), [release](https://github.com/jenkinsci/mcp-server-plugin/releases/tag/0.203.v12a_6f2a_01d72)
- Agent skills [Build skills](https://learn.chatgpt.com/docs/build-skills)
