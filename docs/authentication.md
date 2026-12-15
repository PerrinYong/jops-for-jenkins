# Jenkins authentication

English | [简体中文](authentication.zh-CN.md)

This guide owns authentication defaults for `jenkins-harness`. Other documents refer here.

## Default login

On Windows, reuse the approved shared Jenkins credential through `tools/invoke-jops.ps1`.

1. Save the PowerShell `PSCredential` with `Export-Clixml` in a DPAPI-encrypted file.
2. Keep `.local/jenkins-connection.psd1` outside Git. Store only the Jenkins URL and credential path there.
3. Each invocation reads the credential, starts a new `jops` process and passes the secret temporarily via `JENKINS_AUTH_SECRET`.
4. The launcher restores the environment afterward. It retains no plaintext password, HTTP cookie or crumb.

Example `.local/jenkins-connection.psd1`

```powershell
@{
    JenkinsUrl = 'https://jenkins.example.com/'
    CredentialPath = 'C:\private\jenkins-shared.credential.xml'
}
```

Example calls

```powershell
tools/invoke-jops.ps1 -- discover --no-proxy
tools/invoke-jops.ps1 -- node inspect --no-proxy windows-native
```

Keep the standalone `--` in an interactive PowerShell call. Omit `--` when another process invokes `powershell.exe -File` or `pwsh -File`, as in `pwsh -File tools/invoke-jops.ps1 run find --no-proxy team/app`. Relative output paths resolve from the Harness root.

The launcher builds a temporary executable from the current source before passing it the secret. It restores the environment and removes the executable afterward. No manual binary installation or upgrade is needed.

DPAPI normally ties decryption to the original Windows account and machine. For a new account or host, provision the protected credential again. Never transfer the secret in plaintext.

## Authentication secrets

`jops` uses preemptive Basic Auth with a Jenkins username and one of the following secrets.

- An account password allowed by controller policy for the Remote API.
- An API token.

API tokens are optional in `jenkins-harness`. A successful web login does not establish Remote API password support. Verify access with a read-only command first. Consider a dedicated API token if the controller rejects the shared password, the runtime cannot safely use the existing `PSCredential`, or policy requires a token. Creating, rotating or revoking a token requires explicit authorization.

## Cross-platform and direct use

Without the PowerShell DPAPI launcher, supply the secret through a protected environment or an ACL-controlled file.

```powershell
$env:JENKINS_URL = 'https://jenkins.example.com/'
$env:JENKINS_USER = 'automation-user'
$env:JENKINS_AUTH_SECRET = Get-Content C:\private\jenkins-auth-secret.txt -Raw
go run ./tools/jops discover
```

Alternatively use `--auth-secret-file`.

```powershell
go run ./tools/jops discover `
  --url https://jenkins.example.com/ `
  --user automation-user `
  --auth-secret-file C:\private\jenkins-auth-secret.txt
```

`JENKINS_TOKEN` and `--token-file` are compatibility aliases for existing callers. Use the generic inputs in new scripts, documentation and automation. Conflicting legacy and current inputs are rejected.

## Safety boundaries

- Keep password and token literals out of command text, URLs, arguments, plans, messages, logs, fixtures and diffs.
- Trusted execution identities can reuse the approved protected credential. Avoid creating a token for each agent or task.
- Never commit `PSCredential` files, secret files or `.local/` configuration.
- Never display, inspect or compare secret contents. Test authentication with low-risk read-only endpoints and identity metadata.
- Avoid web form login and browser automation as the default Jenkins workflow.

## Crumbs and sessions

Each `invoke-jops.ps1` invocation starts a fresh client without sharing previous HTTP sessions. Modern Jenkins usually exempts API tokens from CSRF crumbs. Password exemptions depend on the instance. Only an explicit `No valid crumb was included in the request` response to a write makes `jops` fetch a cookie and crumb and retry once. Never blindly replay other `403` writes.
