"""Install each bundle outside the checkout. Optionally probe local agents or a disposable Jenkins."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import shutil
import subprocess
import sys
import tempfile
import time
import unicodedata
import xml.etree.ElementTree as ET
import zipfile

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "tools"))
from package import NAME, VERSION, TARGETS, build, bundles, directory_files, github_files, unix_launcher

EXE = "jops.exe" if os.name == "nt" else "jops"
ARCH = {"x86_64": "amd64", "aarch64": "arm64"}.get(platform.machine().lower(), platform.machine().lower())
HOST = f"{platform.system().lower()}-{ARCH}"
MARKET = "jops-local"
# Keep the trusted install source independent of the publisher and Skill ID.
GITHUB = "PerrinYong/jops-for-jenkins"
PROJECT_URL = f"https://github.com/{GITHUB}"
JOB = "jops-isolated-fixture"


def check(ok, message):
    if not ok:
        raise RuntimeError(message)


def check_listing(files):
    manifest = json.loads(files["plugin.json"])
    check(manifest["$schema"] == "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json", "Portable schema")
    check(manifest["name"] == NAME == "jops-for-jenkins" and len(NAME)*2+1 <= 64, "Plugin and skill identity")
    check(manifest["version"] == VERSION and len(VERSION) <= 64 and
          re.fullmatch(r"\d+\.\d+\.\d+(?:-[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*)?", VERSION), "Version")
    check(not {"apps", "hooks", "mcpServers"}.intersection(manifest), "Unexpected integration")
    ext = manifest["extensions"]["com.openai"]
    check(set(ext) == {"requires_local_executor", "onboardingSkill", "interface", "publication"} and
          ext["requires_local_executor"] is True, "Desktop-only extension")
    check(ext["onboardingSkill"] == f"./skills/{NAME}/SKILL.md" and ext["onboardingSkill"][2:] in files,
          "Invalid setup Skill")
    listing = ext["interface"]
    check(listing["category"] == "Developer Tools", "Listing category")

    def field(value, limit):
        check(isinstance(value, str) and value.strip() and len(value) <= limit and
              all(c.isprintable() or (limit == 4000 and c == "\n") for c in value),
              f"Invalid listing text (limit {limit})")

    for key, limit in (("displayName", 30), ("shortDescription", 30), ("longDescription", 4000), ("developerName", 80)):
        field(listing[key], limit)
    field(manifest["description"], 1024)
    for translation in ext["publication"]["translations"].values():
        field(translation["subtitle"], 30)
        field(translation["description"], 1024)
    prompts = listing["defaultPrompt"]
    check(len(prompts) <= 3 and len({" ".join(unicodedata.normalize("NFKC", p).split()) for p in prompts}) == len(prompts),
          "Too many or duplicate prompts")
    for prompt in prompts:
        field(prompt, 128)
        check("@" not in prompt, "Prompt mention")
        check(not re.search(r"[\u4e00-\u9fff]", prompt), "Chinese text in English prompt")
    check(len(listing["capabilities"]) <= 20, "Capability count")
    for capability in listing["capabilities"]:
        field(capability, 120)
    author_url = "https://github.com/PerrinYong"
    check(manifest["author"]["name"] == listing["developerName"] == "PerrinYong" and
          manifest["author"]["url"] == author_url, "Publisher identity mismatch")
    homepage = PROJECT_URL
    check(manifest["homepage"] == manifest["repository"] == homepage, "Project URL mismatch")
    for key, suffix in {"websiteURL": "", "supportURL": "/issues", "privacyPolicyURL": "/blob/main/PRIVACY.md",
                        "termsOfServiceURL": "/blob/main/TERMS.md"}.items():
        check(listing[key] == homepage + suffix, f"Unexpected {key}")
    for key in ("logo", "composerIcon"):
        check(listing[key] == "./assets/icon.svg", "Missing icon reference")
    svg = files["assets/icon.svg"]
    _, _, width, height = map(float, ET.fromstring(svg).attrib["viewBox"].split())
    check(width == height and width >= 48 and len(svg) <= 5*1024**2, "Icon dimensions")


def audit_catalogs():
    for path in ("packaging/plugin.json", "plugin.json", ".codex-plugin/plugin.json",
                 ".claude-plugin/plugin.json", ".cursor-plugin/plugin.json"):
        manifest = json.loads((ROOT / path).read_bytes())
        check(manifest["name"] == NAME and manifest["repository"] == manifest["homepage"] == PROJECT_URL,
              f"Project identity mismatch in {path}")
        if "documentationUrl" in manifest:
            check(manifest["documentationUrl"] == PROJECT_URL + "/blob/main/docs/distribution.md",
                  f"Documentation URL mismatch in {path}")
    catalog = json.loads((ROOT / ".agents/plugins/marketplace.json").read_bytes())
    item, = catalog["plugins"]
    source = item["source"]
    check(catalog["name"] == "jops" and item["name"] == NAME and
          source["source"] == "url" and source["url"] == PROJECT_URL + ".git" and
          re.fullmatch("[0-9a-f]{40}", source["sha"]), "Expected a pinned GitHub plugin")
    claude = json.loads((ROOT / ".claude-plugin/marketplace.json").read_bytes())
    entry, = claude["plugins"]
    check(claude["name"] == catalog["name"] and entry["name"] == NAME and
          entry["source"] == dict(source, ref="codex-plugin") and entry["strict"] is False,
          "Claude Code and Codex must install the same pinned GitHub tree")


def audit_directory(folder):
    path = folder / f"{NAME}-{VERSION}-directory.zip"
    check(path.stat().st_size <= 100_000_000, "ZIP exceeds 100 MB")
    digest = hashlib.sha256(path.read_bytes()).hexdigest()
    check((folder / "SHA256SUMS").read_text().strip() == f"{digest}  {path.name}", "Directory checksum")
    files = directory_files()
    check_listing(files)
    invalid = json.loads(files["plugin.json"])
    invalid["extensions"]["com.openai"]["interface"]["shortDescription"] = "x" * 31
    try:
        check_listing(dict(files, **{"plugin.json": json.dumps(invalid)}))
    except RuntimeError as exc:
        check("limit 30" in str(exc), "Unexpected listing rejection")
    else:
        raise RuntimeError("Accepted an overlong subtitle")
    base = f"skills/{NAME}/"
    check([name for name in files if name.endswith("/SKILL.md")] == [base+"SKILL.md"], "Expected one Skill")
    check(all(name in ("plugin.json", "LICENSE", "assets/icon.svg") or
              name.endswith((".md", ".Jenkinsfile", ".yaml")) for name in files), "Unexpected runtime or config")
    for name, data in files.items():
        if name.endswith(".md"):
            for link in re.findall(r"\]\(([^) #]+)\)", data.decode()):
                if "://" not in link:
                    check(os.path.normpath(Path(name).parent / link).replace("\\", "/") in files, f"Broken link {name} -> {link}")
        if name.startswith(base + "SKILL"):
            description = data.decode().partition("description: ")[2].partition("\n")[0]
            check(bool(re.search(r"[\u4e00-\u9fff]", description)) == name.endswith(".zh-CN.md"),
                  f"Skill description language mismatch in {name}")
            check(data.startswith(f"---\nname: {NAME}\ndescription: ".encode()) and
                  f"doctor --offline --expect-version {VERSION}" in data.decode() and
                  all(k in data for k in (b"`external`", b"doctor --profile", b"run preflight", b"run trigger --apply",
                                          b"run diagnose", b"run report", b"node doctor", b"job review", b"job diff")),
                  "Missing full CLI workflow")
    with zipfile.ZipFile(path) as z:
        check(sorted(z.namelist()) == sorted(files), "Unexpected directory ZIP inventory")
        check(len(z.infolist()) <= 5000 and sum(i.file_size for i in z.infolist()) <= 512*1024**2 and
              all(i.file_size <= 100*1024**2 and len(i.filename.split("/")) <= 20 for i in z.infolist()), "ZIP limits")
        for name, data in files.items():
            check(z.read(name) == data, f"Directory file drift {name}")
            check(z.getinfo(name).external_attr >> 16 == 0o100644, "Expected regular non-executable files")
    print(f"Verified desktop Skill, {path.stat().st_size} bytes, SHA256 {digest}", flush=True)
    return path


def smoke_directory(exe, cwd, example):
    from jsonschema import Draft202012Validator
    schema = json.loads((ROOT / "tests/contracts/workflows.schema.json").read_text(encoding="utf-8"))
    validator = Draft202012Validator(schema)
    env = {k: v for k, v in os.environ.items() if k in ("SystemRoot", "SYSTEMROOT", "TEMP", "TMP")}
    env.update(PATH="", JOPS_CONFIG_DIR=str(cwd / 'empty-config'), JOPS_PROFILE="absent", JENKINS_URL="invalid")

    def invoke(*args):
        result = json.loads(run(env, cwd, exe, *args))
        validator.validate(result)
        return result

    doctor = invoke("doctor", "--offline", "--expect-version", VERSION)
    check(doctor["ok"] and doctor["offline"] and doctor["platform"] == HOST, "Directory doctor")
    node = invoke("node", "render", "--remote-fs", "/srv/ci/worker-1", "--out", "node.xml", "worker-1")
    check(node["kind"] == "jenkins.node.render" and b"<mode>EXCLUSIVE</mode>" in (cwd / "node.xml").read_bytes(), "Node draft")
    plan = invoke("node", "create", "--file", "node.xml", "worker-1")
    check(plan["status"] == "planned" and plan["draftSHA256"] == node["sha256"], "Offline node preview")
    (cwd / "Jenkinsfile").write_bytes(example)
    draft = invoke("job", "render", "--file", "Jenkinsfile", "--out", "inline.xml")
    review = invoke("job", "review", "inline.xml")
    check(review["sandbox"] and review["sha256"] == draft["sha256"], "Inline review")
    scm = invoke("job", "render-scm", "--scm-url", "https://example.org/repo.git", "--out", "scm.xml")
    check(invoke("job", "review", "scm.xml")["definition"] == "scm", "SCM review")
    diff = invoke("job", "diff", "inline.xml", "scm.xml")
    check(diff["changes"] and diff["afterSha"] == scm["sha256"] and "example.org" not in str(diff), "Local diff")
    run(env, cwd, exe, "doctor", "--offline", "--expect-version", "old", code=2)
    run(env, cwd, exe, "doctor", "--profile", "absent", code=2)


def cli_binary(folder, target, version):
    with zipfile.ZipFile(folder / f"{NAME}-{version}-cli-{target}.zip") as archive:
        return archive.read("bin/jops.exe" if target.startswith("windows-") else "bin/jops")


def audit(folder, version, targets):
    audit_catalogs()
    names = {f"{NAME}-{version}-{kind}-{t}.zip" for t in targets for kind in ("cli", "skill", "plugin")}
    checksums = (folder / "SHA256SUMS").read_text().splitlines()
    sums = {name: digest for digest, name in (row.split("  ") for row in checksums)}
    check(len(sums) == len(checksums) and sums.keys() == names, "Unexpected checksum inventory")
    check({p.name for p in folder.iterdir()} == names | {"SHA256SUMS"}, "Unexpected release files")
    for target in targets:
        binary = cli_binary(folder, target, version)
        with tempfile.TemporaryDirectory() as tmp:
            executable = Path(tmp) / ("jops.exe" if target.startswith("windows-") else "jops")
            executable.write_bytes(binary)
            info = subprocess.check_output(["go", "version", "-m", executable], encoding="utf-8")
            os_, arch = target.split("-")
            check(all(field in info for field in ("GOOS=" + os_, "GOARCH=" + arch, "CGO_ENABLED=0")),
                  "Wrong target " + target)
        for kind, files in bundles(target, version, binary):
            if kind == "cli":
                for suffix in (".md", ".zh-CN.md"):
                    guide = files["docs/authentication" + suffix]
                    check(f"]({PROJECT_URL}/blob/main/docs/node-registration{suffix}".encode() in guide,
                          f"Wrong CLI handbook link in authentication{suffix}")
            path = folder / f"{NAME}-{version}-{kind}-{target}.zip"
            check(hashlib.sha256(path.read_bytes()).hexdigest() == sums[path.name], "SHA-256 mismatch")
            with zipfile.ZipFile(path) as archive:
                check(sorted(archive.namelist()) == sorted(files), "Unexpected ZIP inventory")
                for entry in archive.infolist():
                    name = entry.filename
                    check(archive.read(entry) == files[name], "Bundle drift " + name)
                    check(not re.search(r"(^|/)(\.local|\.git|tests|__pycache__)/|\.xml$|\.log$|\.pem$|\.key$", name),
                          "Unexpected private file")
                    if name.endswith(("/jops", "/jops.exe", "/invoke-jops.sh")):
                        check(entry.external_attr >> 16 & 0o111, "Missing executable bit")
                    if name.endswith("/invoke-jops.sh"):
                        check(f"\nlayout={target}\n".encode() in files[name], "Incorrect launcher target")
                    if name.endswith(".md"):
                        for link in re.findall(r"\]\(([^) #]+)\)", files[name].decode()):
                            if "://" not in link:
                                check(os.path.normpath(os.path.join(os.path.dirname(name), link)).replace("\\", "/") in files,
                                      f"Broken link {name} -> {link}")
    print(f"Audit passed for {len(sums)} ZIPs", flush=True)


def run(env, cwd, *cmd, code=0):
    p = subprocess.run(cmd, cwd=cwd, env=env, capture_output=True, timeout=100, encoding="utf-8", errors="replace")
    if p.returncode != code:
        raise RuntimeError(f"{Path(cmd[0]).name} {cmd[1]} exit {p.returncode} (expected {code})\n{p.stderr[:500]}")
    if code == 1:
        check("requires --apply" in p.stderr, "Unexpected rejection")
    return p.stdout


def discover(env, cwd, expected):
    # Only local metadata via stdio. No prompt, account, or model call.
    reqs = [("initialize", {"clientInfo": {"name": "jops-install-test", "version": "1"}}),
            ("initialized", {}), ("skills/list", {"cwds": [str(cwd)], "forceReload": True})]
    with subprocess.Popen(["codex", "app-server"], cwd=cwd, env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL, encoding="utf-8") as p:
        import threading
        timer = threading.Timer(40, p.kill)
        timer.start()
        try:
            for i, (method, params) in enumerate(reqs):
                msg = {"jsonrpc": "2.0", "method": method, "params": params}
                if i != 1:
                    msg["id"] = i
                print(json.dumps(msg), file=p.stdin, flush=True)
                if i != 1:
                    for line in p.stdout:
                        response = json.loads(line)
                        if response.get("id") == i:
                            break
                    else:
                        raise RuntimeError("No Codex response")
            skills = [s for row in response["result"]["data"] for s in row["skills"] if NAME in s["name"]]
            check(len(skills) == 1 and skills[0]["enabled"] and Path(skills[0]["path"]).samefile(expected),
                  f"Expected one enabled Skill at {expected}, found {skills}")
            print("Codex discovered", skills[0]["name"], flush=True)
        finally:
            timer.cancel()
            p.stdin.close()
            try:
                p.wait(timeout=5)
            except subprocess.TimeoutExpired:
                p.terminate()


def install_plugin(env, cwd, market, version):
    run(env, cwd, "codex", "plugin", "marketplace", "add", str(market))
    return add_plugin(env, cwd, version, MARKET)


def add_plugin(env, cwd, version, name):
    plugin_id = NAME + "@" + name
    run(env, cwd, "codex", "plugin", "add", plugin_id)
    state = json.loads(run(env, cwd, "codex", "plugin", "list", "--marketplace", name, "--json"))
    installed = [x for x in state["installed"] if x["pluginId"] == plugin_id and x["enabled"]]
    check(len(installed) == 1, "Expected one enabled plugin")
    # Codex 0.146 uses 'local' as the cache version even with a versioned portable manifest.
    cache = installed[0]["version"]
    check(cache in (version, "local"), "Unexpected plugin cache version")
    plugin = Path(env["CODEX_HOME"]) / "plugins/cache" / name / NAME / cache
    manifest = json.loads((plugin / "plugin.json").read_text(encoding="utf-8"))
    check(manifest["version"] == version and manifest["name"] == NAME, "Wrong installed plugin")
    discover(env, cwd, plugin / "skills" / NAME / "SKILL.md")
    return plugin


def remove_plugin(env, cwd, name=MARKET):
    run(env, cwd, "codex", "plugin", "remove", NAME + "@" + name)
    run(env, cwd, "codex", "plugin", "marketplace", "remove", name)


def check_launcher(base, env, cwd, version):
    isolated = dict(env, PATH="")
    if os.name == "nt":
        # With -File, omit the separator. No DPAPI credential is needed offline.
        shell = shutil.which("pwsh") or shutil.which("powershell")
        check(shell, "Missing PowerShell for the Windows launcher test")
        entry = [shell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
                 "-File", base / "tools/invoke-jops.ps1"]
    else:
        entry = [base / "tools/invoke-jops.sh", "--"]
    doctor = json.loads(run(isolated, cwd, *entry, "doctor", "--offline", "--expect-version", version))
    check(doctor["ok"] and doctor["platform"] == HOST, "Launcher selected the wrong platform")
    print(f"Native launcher OK: {doctor['platform']} {doctor['version']}", flush=True)
    run(isolated, cwd, *entry, "doctor", "--offline", "--expect-version", "wrong", code=2)
    if os.name != "nt":
        run(isolated, cwd, *entry, "run", "trigger", "--profile", "test", JOB, code=1)
        route = json.loads(run(isolated, cwd, *entry, "connection", "inspect", "--profile", "test"))
        check(route["mode"] == "direct", "Profile not passed to launcher")


def test_unix_layouts(root, env, cwd, binary):
    # Exercise the GitHub layout on native-only CI jobs, including missing binaries.
    base = root / "native plugin"
    launcher = base / "tools/invoke-jops.sh"
    launcher.parent.mkdir(parents=True)
    launcher.write_bytes(unix_launcher("github"))
    launcher.chmod(0o755)
    exe = base / "bin" / HOST / "jops"
    exe.parent.mkdir(parents=True)
    shutil.copy2(binary, exe)
    check_launcher(base, env, cwd, VERSION)
    output = "node & worker.xml"
    remote = r"D:\CI Work\节点"
    run(env, cwd, launcher, "node", "render", "--remote-fs", remote, "--out", output, "worker-1")
    check(ET.parse(cwd / output).findtext("remoteFS") == remote, "Lost quoting or caller directory")
    exe.rename(base / "bin/jops")
    run(dict(env, PATH=str(base / "bin")), cwd, launcher, "version", code=2)
    other = "linux-arm64" if HOST != "linux-arm64" else "linux-amd64"
    launcher.write_bytes(unix_launcher(other))
    run(env, cwd, launcher, "version", code=2)
    source = ROOT / "tools/invoke-jops.sh"
    info = json.loads(run(env, cwd, "/bin/sh", source, "doctor", "--offline"))
    check(info["platform"] == HOST and info["ok"], "Source launcher")


def verify_github(plugin, folder, env, cwd):
    expected = github_files(lambda target, version: cli_binary(folder, target, version))
    paths = {p.relative_to(plugin).as_posix() for p in plugin.rglob("*") if p.is_file() and ".git" not in p.parts}
    paths.discard(".codex-plugin/plugin.json")  # Synthesized by Codex 0.146.
    check(paths == expected.keys(), f"Unexpected GitHub inventory: {paths ^ expected.keys()}")
    for name, data in expected.items():
        path = plugin / name
        check(not path.is_symlink(), "Linked plugin file " + name)
        actual = path.read_bytes()
        if "/bin/" not in name:
            actual = actual.replace(b"\r\n", b"\n")
        check(actual == data, "GitHub plugin drift " + name)
        if path.name in ("jops", "invoke-jops.sh") and os.name != "nt":
            check(os.access(path, os.X_OK), "Missing execute permission " + name)
    exe = plugin / "skills" / NAME / "bin" / HOST / EXE
    result = json.loads(run(dict(env, PATH=""), cwd, exe, "doctor", "--offline", "--expect-version", VERSION))
    check(result["ok"] and result["platform"] == HOST, "GitHub CLI mismatch")
    print(f"GitHub plugin verified, six matching binaries, ran {HOST} {VERSION}", flush=True)
    return exe


def install(folder, root, version, env, codex):
    dest = root / version
    project = dest / "project"
    project.mkdir(parents=True)
    cli = dest / "cli"
    skill = project / ".agents/skills"
    market = dest / "market"
    for kind, directory in (("cli", cli), ("skill", skill), ("plugin", market)):
        with zipfile.ZipFile(folder / f"{NAME}-{version}-{kind}-{HOST}.zip") as z:
            z.extractall(directory)
            for entry in z.infolist():
                if entry.external_attr >> 16 & 0o111:
                    (directory / entry.filename).chmod(0o755)
    plugin = market / "plugins" / NAME
    if codex:
        run(env, project, "git", "init", "-q")
        discover(env, project, skill / NAME / "SKILL.md")
        plugin = install_plugin(env, root / "caller", market, version)
    return [cli, skill / NAME, plugin / "skills" / NAME]


def probe_skills(agents, skill, env):
    """Exercise the installed CLIs' loaders without sending prompts or using model accounts."""
    home = Path(env["HOME"])
    isolated = {k: v for k, v in env.items() if not k.startswith(
        ("ANTHROPIC_", "CLAUDE_", "COPILOT_", "OPENCODE_", "PI_", "GITHUB_", "GH_"))}
    isolated.update(CLAUDE_CONFIG_DIR=str(home / "claude"), CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1",
                    COPILOT_HOME=str(home / "copilot"), PI_CODING_AGENT_DIR=str(home / "pi"),
                    XDG_CACHE_HOME=str(home / "cache"), XDG_DATA_HOME=str(home / "data"),
                    XDG_STATE_HOME=str(home / "state"), OPENCODE_DISABLE_MODELS_FETCH="true",
                    OPENCODE_DISABLE_AUTOUPDATE="true", OPENCODE_DISABLE_DEFAULT_PLUGINS="true")
    expected = (skill / "SKILL.md").read_text(encoding="utf-8").split("---\n", 2)[1]
    for agent in dict.fromkeys(agents):
        # OpenCode and Copilot can also see .claude/skills and may prefer that copy.
        project = home / "claude-project" if agent == "claude" else skill.parents[2]
        project.mkdir(exist_ok=True)
        exe = shutil.which(agent)
        check(exe, f"{agent} CLI not found")

        def request(*args, payload=None):
            p = subprocess.run([exe, *args], cwd=project, env=isolated, timeout=60, check=True,
                               input=json.dumps(payload) + "\n" if payload else "",
                               capture_output=True, encoding="utf-8", errors="replace")
            return p.stdout

        if agent == "claude":
            request("plugin", "validate", str(ROOT / ".claude-plugin/marketplace.json"), "--strict")
            # Claude Code reads .claude/skills. Only copy our known test bundle.
            dest = project / ".claude/skills" / NAME
            shutil.copytree(skill, dest)
            raw = request("-p", "--no-session-persistence", "--input-format", "stream-json",
                          "--output-format", "stream-json", "--verbose",
                          payload={"type": "control_request", "request_id": "init",
                                   "request": {"subtype": "initialize"}})
            response, = [r["response"]["response"] for r in map(json.loads, raw.splitlines())
                         if r["type"] == "control_response"]
            check(sum(c["name"] == NAME for c in response["commands"]) == 1, "Claude Skill missing")
            run(dict(isolated, PATH=""), project, dest / "bin" / EXE,
                "doctor", "--offline", "--expect-version", VERSION)
            print("Claude Code discovered", NAME, flush=True)
            continue
        if agent == "opencode":
            item, = [s for s in json.loads(request("debug", "skill")) if s["name"] == NAME]
            path = Path(item["location"])
        elif agent == "copilot":
            item, = [s for s in json.loads(request("skill", "list", "--json")) if s["name"] == NAME]
            check(item["enabled"] and item["source"] == "project", "Copilot project Skill disabled")
            path = Path(item["path"]) / "SKILL.md"
        elif agent == "pi":
            raw = request("--mode", "rpc", "--no-session", "--offline", "--approve", "--no-extensions",
                          payload={"type": "get_commands"})
            item, = [s for s in json.loads(raw)["data"]["commands"] if s["name"] == "skill:" + NAME]
            path = Path(item["sourceInfo"]["path"])
        check(path.samefile(skill / "SKILL.md") and item["description"] and item["description"] in expected,
              f"{agent} loaded a different Skill")
        print(agent, "discovered", NAME, flush=True)


def smoke(folder, root, args):
    cwd = root / "caller"
    cwd.mkdir()
    env = {k: v for k, v in os.environ.items() if not k.startswith(("JOPS_", "CODEX_", "JENKINS_", "OPENAI_"))}
    env.update(HOME=str(root), USERPROFILE=str(root), CODEX_HOME=str(root / "codex"),
               JOPS_CONFIG_DIR=str(root / "config"), XDG_CONFIG_HOME=str(root / "xdg"))
    Path(env["CODEX_HOME"]).mkdir()
    url, cred_file = "https://jenkins.invalid", root / "unused-fixture"
    if not args.fixture:
        cred_file.write_text("offline-fixture-only")
    if args.fixture:
        url, cred_file = os.environ["JOPS_E2E_URL"], Path(os.environ["JOPS_E2E_TOKEN_FILE"])
        check(re.fullmatch(r"http://127\.0\.0\.1:\d+/jenkins/", url) and cred_file.samefile(
            Path(os.environ["JENKINS_HOME"]) / "test-api-token"), "Expected a disposable loopback fixture")

    def invoke(bin_path, *cmd, code=0):
        output = run(dict(env, PATH=""), cwd, bin_path, *cmd, code=code)
        if args.fixture:
            check(cred_file.read_text().strip() not in output, "Secret in stdout")
            if code == 0 and cmd[0] in ("profile", "doctor"):
                with open(os.environ["JOPS_E2E_RECORDS"] + ".distribution", "a", encoding="utf-8") as fp:
                    fp.write(output.strip() + "\n")
        return output

    if args.directory:
        market = root / "desktop"
        directory = market / "plugins" / NAME
        archive = audit_directory(args.directory)
        with zipfile.ZipFile(archive) as z:
            z.extractall(directory)
        if args.codex:
            # Register the unmodified extracted candidate using a temporary local catalog.
            catalog = market / ".agents/plugins/marketplace.json"
            catalog.parent.mkdir(parents=True)
            catalog.write_bytes((ROOT / "packaging/marketplace.json").read_bytes())
            installed = install_plugin(env, cwd, market, VERSION)
            check(not (installed / "skills" / NAME / "bin").exists(), "Unexpected bundled CLI")
            remove_plugin(env, cwd)

    versions = [VERSION]
    if args.upgrade:
        versions.insert(0, "0.0.0-upgrade-test")
        build(root / "older", versions[0], [HOST])
        audit(root / "older", versions[0], [HOST])
    for i, version in enumerate(versions):
        if i and args.codex:
            remove_plugin(env, cwd)
        paths = install(folder if version == VERSION else root / "older", root, version, env, args.codex)
        if version == VERSION and args.harness:
            probe_skills(args.harness, paths[1], env)
        executables = [d / "bin" / EXE for d in paths]
        if version == VERSION and (args.github or args.github_tree):
            if args.codex:
                remove_plugin(env, cwd)
            if args.github_tree:
                plugin = args.github_tree.resolve()
                verify_github(plugin, folder, env, cwd)
                if args.codex:
                    market = root / "github"
                    shutil.copytree(plugin, market / "plugins" / NAME, ignore=shutil.ignore_patterns(".git"))
                    catalog = market / ".agents/plugins/marketplace.json"
                    catalog.parent.mkdir(parents=True)
                    shutil.copyfile(ROOT / "packaging/marketplace.json", catalog)
                    plugin = install_plugin(env, cwd, market, VERSION)
            else:
                run(env, cwd, "codex", "plugin", "marketplace", "add", GITHUB)
                verify_github(add_plugin(env, cwd, VERSION, "jops"), folder, env, cwd)
                run(env, cwd, "codex", "plugin", "marketplace", "upgrade", "jops")
                plugin = add_plugin(env, cwd, VERSION, "jops")
            executables[-1] = verify_github(plugin, folder, env, cwd)
        check(len({hashlib.sha256(p.read_bytes()).digest() for p in executables}) == 1, "Different CLI bytes")
        if args.directory and version == VERSION:
            guide = directory / "skills" / NAME
            local = paths[1]
            for path in guide.rglob("*"):
                if path.is_file():
                    expected = (local / path.relative_to(guide)).read_bytes()
                    if path.name.startswith("SKILL"):
                        expected = expected.replace(b"`bundled`", b"`external`", 1)
                    check(path.read_bytes() == expected, f"Skill drift {path.name}")
            if not args.fixture:
                smoke_directory(executables[0], cwd, (guide / "examples/orchestrate.Jenkinsfile").read_bytes())
        if i == 0:
            invoke(executables[0], "profile", "add", "--url", url, "--user", "jops-test", "--token-file", str(cred_file),
                   "--no-proxy", "test")
            profile_data = (root / "config/profiles/test.json").read_bytes()
        if os.name != "nt" and version == VERSION:
            test_unix_layouts(root, env, cwd, executables[0])
        for exe in executables:
            base = exe.parents[2] if exe.parent.name == HOST else exe.parents[1]
            check_launcher(base, env, cwd, version)
            check(json.loads(invoke(exe, "doctor", "--offline", "--expect-version", version))["ok"], "Offline doctor")
            invoke(exe, "doctor", "--expect-version", "wrong", code=2)
            check(json.loads(invoke(exe, "profile", "list"))["profiles"] == ["test"], "Profile list")
            check(json.loads(invoke(exe, "connection", "inspect", "--profile", "test"))["mode"] == "direct", "Route")
            invoke(exe, "run", "trigger", "--profile", "test", JOB, code=1)
            if args.fixture:
                check(json.loads(invoke(exe, "doctor", "--profile", "test", JOB))["connection"]["jobReadable"], "Doctor")
                pre = json.loads(invoke(exe, "run", "preflight", "--profile", "test", JOB))
                check(pre["config"], "Missing job config")
        check((root / "config/profiles/test.json").read_bytes() == profile_data, "Profile changed")
        print(f"Installed {version}, CLI/Skill/Plugin OK", flush=True)
    if args.fixture:
        result = invoke(executables[-1], "run", "trigger", "--profile", "test", "--apply", "--follow",
                        "--out", "ticket.json", "--interval", "500ms", "--wait", "70s", JOB)
        summary = json.loads(result.splitlines()[-1])["summary"]
        check(summary["result"] == "SUCCESS" and (cwd / "ticket.json").is_file(), "Fixture build")
        for i, exe in enumerate(executables):
            name = "artifacts-" + str(i)
            report = json.loads(invoke(exe, "run", "report", "--profile", "test", "--match", "*.txt",
                                       "--dir", name, JOB, str(summary["number"])))
            check((cwd / name / "evidence.txt").read_bytes().strip() == b"verified", "Artifact content")
            check(report["summary"]["result"] == "SUCCESS", "Run report")
        print(f"Loopback {JOB} #{summary['number']} SUCCESS, verified via {len(executables)} installations", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--directory", type=Path, help="also verify the desktop ZIP with the separately installed CLI")
    parser.add_argument("--all", action="store_true", help="require all 18 bundles")
    parser.add_argument("--codex", action="store_true")
    parser.add_argument("--harness", nargs="+", choices=["claude", "opencode", "copilot", "pi"],
                        help="check standalone Skill discovery with installed CLIs (no model calls)")
    github = parser.add_mutually_exclusive_group()
    github.add_argument("--github", action="store_true", help="install and refresh from public GitHub")
    github.add_argument("--github-tree", type=Path, help="verify the staged GitHub plugin")
    parser.add_argument("--upgrade", action="store_true")
    parser.add_argument("--fixture", action="store_true", help="only from the disposable Jenkins runner")
    args = parser.parse_args()
    if args.github and not args.codex:
        parser.error("--github requires --codex")
    if (args.github or args.github_tree) and not args.all:
        parser.error("GitHub plugin verification requires --all for all six binaries")
    audit(args.folder, VERSION, TARGETS if args.all else [HOST])
    with tempfile.TemporaryDirectory(prefix="jops install ") as tmp:
        try:
            smoke(args.folder, Path(tmp), args)
        finally:
            if args.codex and os.name == "nt":
                # Codex helpers briefly retain the caller directory after CLI exit on Windows.
                time.sleep(4)
