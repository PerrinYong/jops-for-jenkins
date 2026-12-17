# JOps for Jenkins® privacy policy

English | [简体中文](PRIVACY.zh-CN.md)

[PerrinYong](https://github.com/PerrinYong) maintains JOps. The programs have no developer-operated backend, analytics or automatic crash reporting. The GitHub plugin and local bundles include the JOps CLI. The OpenAI directory candidate uses a separately installed CLI. Authentication stays with the CLI or the user's configured launcher.

| Feature | Data and purpose | Recipients and retention |
|---|---|---|
| Local design and review | Processes selected sanitized Jenkinsfiles, Pipeline XML, repository references, branch names and local paths. Creates configuration drafts and reports paths, flags and SHA-256 digests. | Local review makes no Jenkins requests. It uses process memory until exit. New XML files remain where you save them until removed. An inline draft contains the entire input script. |
| Live operations in all editions | May also use account identifiers, protected authentication material, controller addresses, configuration, build parameters, node names, logs and artifacts to perform requested operations. | Requests go to the selected Jenkins installation through the configured network route. The operator and any network intermediaries apply their own policies. Profiles store connection details and file paths. Credentials, receipts, snapshots and downloads remain under your control until removed or rotated. |
| Agent and support | File content, paths, command output and identifiers can enter the host application's conversation. Support reports may include a public username and diagnostic details. | Your agent provider and workspace settings govern processing and retention of conversations. Reports you submit to GitHub are retained under GitHub's policies and repository controls. Public issues are visible to everyone. |

Use only authorized, sanitized inputs. Do not paste secrets into chat or reports. Hashes and filenames can also identify private data. Limit access to the working directory, remove local copies when finished and use the host's controls for chat history. Uninstalling does not delete outputs or revoke Jenkins access. Revoke access at the controller and remove credentials and profiles separately.

For questions or removal requests, use [project support](https://github.com/PerrinYong/jops-for-jenkins/issues) with a public reference only. See [security reporting](SECURITY.md) for sensitive issues.

Jenkins® is a registered trademark of LF Charities Inc.
