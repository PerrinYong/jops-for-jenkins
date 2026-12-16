# Integrate a project with JOps for Jenkins

English | [简体中文](project-integration.zh-CN.md)

This guide separates the general Jenkins capabilities in `jops-for-jenkins` from project-owned build and release contracts. New agents and maintainers can start from the repositories without prior conversations.

## 1. Three sources of truth

| Owner | Maintain here | Keep elsewhere |
|---|---|---|
| JOps for Jenkins | Remote API, authentication, jobs, nodes, execution, diagnosis, safety and reusable multi-node practices | Internal addresses, real node paths, project package names and credential IDs |
| Organization infrastructure records | Controllers, nodes, labels, remote roots, tool versions, node variables, device state and verification time | Passwords, tokens, private keys, project pipeline details |
| Project repository | Jenkinsfile, scripts, parameter semantics, stage dependencies, artifacts, release contracts and credential IDs | Credential values and undocumented machine-local state |

Give each fact one owner. Elsewhere, link to it, note dependencies and record the last check. Typical precedence is target `Jenkinsfile` and scripts, live configuration, project documentation, then history.

## 2. Minimum project contract

The project’s `AGENTS.md` or equivalent should direct an agent to these details.

1. Reading order and precedence of CI sources.
2. Job name, Jenkinsfile location, SCM mode and node labels. Link to internal records for the controller address.
3. Parameters and safe defaults, especially for release, deployment, deletion and signing.
4. Each stage’s inputs, outputs, prerequisites, retry policy and cross-node artifact transfer.
5. Tool variables supplied by nodes. Define project directories, working copies and release context in jobs or Jenkinsfile.
6. Credential IDs, types, purpose and binding stages. Never document secret values.
7. Artifact revision, version, batch, checksums, archive and external destinations.
8. Static tests, prebuilds and production acceptance required after Jenkinsfile or script changes.
9. Recovery decisions for client interruption, offline nodes, failed builds and uploads followed by a failed commit.

Link operations, environment contracts and architecture decisions from one `AGENTS.md` entry. Avoid conflicting copies in READMEs, personal notes and job descriptions.

## 3. Environment variable scope

- Node variables describe reusable capabilities such as `JAVA_HOME`, `ANDROID_NDK_HOME` and versioned Unity or UE paths.
- Job or Jenkinsfile variables identify source roots, dedicated working copies, package output and release batches. Use a clear project prefix.
- Store passwords, keys, certificates and sensitive configuration in Credentials. Bind only in the stages that use them.
- Parameters capture per-run choices. Keep secrets out of them and verify versions against source.

Prefer the same variable name with platform-specific values on different nodes. Include versions when several coexist on one node. Avoid vague names like `win_project` and `mac_svn`.

## 4. Start a new session

1. Consult `SKILL.md` and follow the task route to authentication, operations, maintenance or production practices.
2. Read the project’s `AGENTS.md` and CI entry point. Check the branch and local changes.
3. Read the target Jenkinsfile and invoked scripts. Avoid relying on screenshots or memory.
4. Use [run find](operations.md) for a known job’s visible history, parameter names, queue and active builds. Go straight to inspect or diagnose for a known number. Query connections, nodes and configuration only for missing evidence.
5. Check paths, tool variables and verification dates against infrastructure records. Timestamp live observations.
6. Before a change or trigger, identify external effects and follow `inspect -> plan -> confirm -> apply -> re-fetch -> verify`.

See [authentication](authentication.md) for Windows and direct connection examples.

## 5. Keep records current

| Change | Update |
|---|---|
| JOps commands, authentication or safety | Repository `SKILL.md`, relevant `docs/`, tools and tests |
| Controller, node, tools or node variables | Organization infrastructure records and verification date |
| Project parameters, stages, scripts, artifacts or releases | Jenkinsfile, scripts, project CI documentation and contract tests |
| Live SCM branch, disablement or permissions | Jenkins configuration source. Record only the observed result and time in project docs |

Verify migrations by reading back live configuration and testing the target revision according to risk. For release jobs, also verify final artifacts, checksums and all external writes.
