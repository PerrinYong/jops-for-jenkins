# Install JOps for Jenkins

English | [简体中文](distribution.zh-CN.md)

Choose one ZIP for the **machine running your agent or CLI**. Each bundle works without Go, Python, daemons or additional Jenkins plugins. Codex runs the plugin locally. Online operations need an existing account and a route to Jenkins.

| Bundle | Install | Entry |
|---|---|---|
| CLI | Extract to a private versioned directory. Add `bin` to PATH or invoke directly. | `jops` or `jops.exe` |
| Skill | Extract into a project's `.agents/skills/` or a supported user directory such as `~/.agents/skills/`. | `jops-for-jenkins/SKILL.md` and adjacent `bin/` |
| Codex Plugin | Keep the complete extracted ZIP including `.agents/` in a stable private folder. Register it below. | One managed skill with its own `bin/` |

Look for `jops-for-jenkins-<version>-<cli|skill|plugin>-<windows|darwin|linux>-<amd64|arm64>.zip`. Choose amd64 for x64 and arm64 for native Apple silicon or Windows on ARM. Verify the exact filename and SHA-256 against trusted `SHA256SUMS` before extracting. Use `Get-FileHash FILE.zip -Algorithm SHA256`, `sha256sum FILE.zip` or `shasum -a 256 FILE.zip`. A matching checksum alone cannot establish publisher identity. On Unix use `unzip` to preserve executable permissions. Enable only one skill entry per session.

## Local Codex installation

Use a Codex CLI supporting `plugin`. Substitute the absolute path of the extracted root containing both `.agents` and `plugins`.

```sh
codex plugin marketplace add "/absolute/path/to/extracted-root"
codex plugin add jops-for-jenkins@jops-local
codex plugin list --marketplace jops-local --json
```

Check the installed version and enabled state. Start a new session and ask JOps for its local version. Resolve the program relative to the loaded SKILL.md. No public listing, MCP server or Jenkins controller change is required.

## First connection

Here `jops` denotes the selected installed binary. Put the API token file outside the installation and worktree. Restrict its ACL or use Unix mode 0600. Substitute the controller URL, account, absolute path and job. Use `--no-proxy` during profile creation only for approved direct routes.

```sh
jops doctor --offline
jops profile add --url https://jenkins.example.com/ --user ci-agent --token-file /private/jenkins-token team
jops profile list
jops doctor --profile team folder/job
jops run preflight --profile team folder/job
```

Offline checks need no credentials. Online checks are read-only. Verify the identity and job before considering a trigger. For an existing encrypted Windows credential use the [DPAPI launcher](authentication.md) separately from named profiles.

Profiles under `profiles/<name>.json` store connection settings and the credential file path. Existing names cannot be overwritten. Use lowercase names starting with a letter. The default configuration directory is `%APPDATA%\JOps`, `~/Library/Application Support/JOps` or `$XDG_CONFIG_HOME/JOps` (default `~/.config/JOps`). Override with an absolute `JOPS_CONFIG_DIR`. Select with `--profile` per command or set `JOPS_PROFILE` for the intended process only.

## Upgrade and rollback

Keep the previous verified ZIP. Prepare a fresh directory, run `doctor --offline --expect-version VERSION`, switch PATH or the skill directory and repeat read-only checks. For the local plugin run `codex plugin remove jops-for-jenkins@jops-local` and `codex plugin marketplace remove jops-local` before registering the new folder. Register the old version to roll back. Removing this dedicated marketplace affects all its plugins. Keep receipts and settings outside the installation. Never mix skills and programs across versions.

## Build and audit from source

Maintainers need Go 1.24+ and Python 3.10+. The version in `packaging/plugin.json` drives the CLI, plugin and skill compatibility check. Run from the repository root and replace VERSION accordingly. The destination must be new.

```sh
python3 tools/package.py
python3 tests/distribution.py dist/VERSION --all --codex --upgrade
```

For a single target pass e.g. `--target windows-amd64` to the builder and omit `--all` from the test. On Windows use `py -3`. The test installs into temporary paths with a private Codex home when using `--codex`. Upgrade testing uses a synthetic previous version built from the same sources. Use `tests/e2e/test-real-jenkins.ps1 -DistributionDir dist/VERSION -WithCodex -WithPlugins` for Windows loopback acceptance. Only the temporary fixture creates jobs and triggers builds. The distribution workflow stages artifacts and supports an explicitly requested GitHub draft on a matching version tag. Public distribution is separate.
