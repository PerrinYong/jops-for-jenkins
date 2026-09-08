# Production-derived practices

Read this reference for static Windows/macOS agents, private SCM, multi-platform release pipelines, or failures that differ between an interactive shell and Jenkins. The examples are intentionally project-neutral.

## Fast decisions

- For a private Controller timeout or 502, run `jops connection inspect --url <controller>` before declaring Jenkins unavailable. If a private target is routed through a proxy, set a scoped `NO_PROXY` or use `--no-proxy` for the current diagnostic call.
- Use API tokens for Remote API automation. A password that works in the browser is not evidence that Basic API authentication is supported.
- Model externally managed physical machines and long-lived VMs as Permanent Agents. Remote root is an Agent workspace root, not a project checkout directory.
- Start static release nodes at one executor when builds share tools, fixed working copies, signing state, devices, ports or output directories. Add executors only after isolation and concurrency tests.
- Configure the Agent launcher with a compatible Java when the host's interactive default is too old. Do not infer the Jenkins service environment from an SSH shell.
- Keep checkout in Jenkins GitSCM, credentials in Jenkins Credentials, recursive submodules explicit, and record the exact commit SHA.
- Prefer one orchestration Pipeline for one coordinated multi-platform release. Keep compilation, packaging, signing and upload behavior in versioned project scripts.
- Default release side effects off. Disable conflicting concurrent releases, set timeouts, and propagate platform failures.
- Use `stash/unstash` only for transient data inside one Pipeline. Keep durable artifacts in the project's existing artifact repository or object store.
- Treat a failed release as potentially partially committed. Inspect side effects before retrying and normally use a new batch identity.
- Test upload signing and URI canonicalization on the actual Agent runtime. Implement protocol-defined encoding explicitly instead of trusting runtime-specific URL escaping.

## SCM Pipeline bootstrap

Generate a new Pipeline-from-SCM Job without contacting Jenkins:

```sh
jops job render-scm \
  --scm-url ssh://git@git.example.com/team/repository.git \
  --credentials-id team-git-ssh \
  --branch '*/main' \
  --script-path ci/Jenkinsfile \
  --recursive-submodules \
  --parent-credentials \
  --out desired.xml

jops job plan --create --file desired.xml --out plan.json team/build
```

Review the plan and obtain explicit authorization before `job apply --apply`. The renderer does not validate credentials, install plugins, create parent folders, or execute the Jenkinsfile. For an existing Job, preserve its unknown fields and use export/plan/apply rather than replacing it with this minimal template.

## Privileged bootstrap boundary

Node installation before an Agent is online belongs to SSH/WinRM or the host-management system. Script Console and Remoting are controller/agent remote code execution; use them only for an explicitly authorized, bounded bootstrap or recovery when stable interfaces cannot perform the task. Record what changed and move durable state into JCasC, Jenkinsfile, Job XML or host configuration. Do not add arbitrary Groovy/remote-command helpers to this Harness.

The expanded rationale, evidence model and acceptance matrix are in the repository document `docs/production-practice-baseline.md`.
