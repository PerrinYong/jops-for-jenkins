"""Install each bundle outside the checkout. Optionally use Codex and a disposable Jenkins."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import subprocess
import sys
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "tools"))
from package import NAME, VERSION, TARGETS, build, bundles

EXE = "jops.exe" if os.name == "nt" else "jops"
ARCH = {"x86_64": "amd64", "aarch64": "arm64"}.get(platform.machine().lower(), platform.machine().lower())
HOST = f"{platform.system().lower()}-{ARCH}"
MARKET = "jops-local"
PLUGIN = NAME + "@" + MARKET
JOB = "jops-isolated-fixture"


def check(ok, message):
    if not ok:
        raise RuntimeError(message)


def audit(folder, version, targets):
    names = {f"{NAME}-{version}-{kind}-{t}.zip" for t in targets for kind in ("cli", "skill", "plugin")}
    checksums = (folder / "SHA256SUMS").read_text().splitlines()
    sums = {name: digest for digest, name in (row.split("  ") for row in checksums)}
    check(len(sums) == len(checksums) and sums.keys() == names, "Unexpected checksum inventory")
    check({p.name for p in folder.iterdir()} == names | {"SHA256SUMS"}, "Unexpected release files")
    for target in targets:
        cli = folder / f"{NAME}-{version}-cli-{target}.zip"
        with zipfile.ZipFile(cli) as archive:
            binary = archive.read("bin/jops.exe" if target.startswith("windows-") else "bin/jops")
        with tempfile.TemporaryDirectory() as tmp:
            executable = Path(tmp) / ("jops.exe" if target.startswith("windows-") else "jops")
            executable.write_bytes(binary)
            info = subprocess.check_output(["go", "version", "-m", executable], encoding="utf-8")
            os_, arch = target.split("-")
            check(all(field in info for field in ("GOOS=" + os_, "GOARCH=" + arch, "CGO_ENABLED=0")),
                  "Wrong target " + target)
        for kind, files in bundles(target, version, binary):
            path = folder / f"{NAME}-{version}-{kind}-{target}.zip"
            check(hashlib.sha256(path.read_bytes()).hexdigest() == sums[path.name], "SHA-256 mismatch")
            with zipfile.ZipFile(path) as archive:
                check(sorted(archive.namelist()) == sorted(files), "Unexpected ZIP inventory")
                for entry in archive.infolist():
                    name = entry.filename
                    check(archive.read(entry) == files[name], "Bundle drift " + name)
                    check(not re.search(r"(^|/)(\.local|\.git|tests|__pycache__)/|\.xml$|\.log$|\.pem$|\.key$", name),
                          "Unexpected private file")
                    if name.endswith(("/jops", "/jops.exe")):
                        check(entry.external_attr >> 16 & 0o111, "Missing executable bit")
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
            p.terminate()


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
        cwd = root / "caller"
        run(env, cwd, "codex", "plugin", "marketplace", "add", str(market))
        run(env, cwd, "codex", "plugin", "add", PLUGIN)
        state = json.loads(run(env, cwd, "codex", "plugin", "list", "--marketplace", MARKET, "--json"))
        check(any(x["pluginId"] == PLUGIN and x["version"] == version and x["enabled"]
                  for x in state["installed"]), "Plugin is not enabled")
        plugin = Path(env["CODEX_HOME"]) / "plugins/cache" / MARKET / NAME / version
        discover(env, cwd, plugin / "skills" / NAME / "SKILL.md")
    return [cli, skill / NAME, plugin / "skills" / NAME]


def smoke(folder, root, args):
    cwd = root / "caller"
    cwd.mkdir()
    env = {k: v for k, v in os.environ.items() if not k.startswith(("JOPS_", "CODEX_", "JENKINS_", "OPENAI_"))}
    env.update(HOME=str(root), USERPROFILE=str(root), CODEX_HOME=str(root / "codex"),
               JOPS_CONFIG_DIR=str(root / "config"), XDG_CONFIG_HOME=str(root / "xdg"))
    Path(env["CODEX_HOME"]).mkdir()
    url, token = "https://jenkins.invalid", root / "unused-token"
    if not args.fixture:
        token.write_text("offline-fixture-only")
    if args.fixture:
        url, token = os.environ["JOPS_E2E_URL"], Path(os.environ["JOPS_E2E_TOKEN_FILE"])
        check(re.fullmatch(r"http://127\.0\.0\.1:\d+/jenkins/", url) and token.samefile(
            Path(os.environ["JENKINS_HOME"]) / "test-api-token"), "Expected a disposable loopback fixture")

    def invoke(bin_path, *cmd, code=0):
        output = run(dict(env, PATH=""), cwd, bin_path, *cmd, code=code)
        if args.fixture:
            check(token.read_text().strip() not in output, "Secret in stdout")
            if code == 0 and cmd[0] in ("profile", "doctor"):
                with open(os.environ["JOPS_E2E_RECORDS"] + ".distribution", "a", encoding="utf-8") as fp:
                    fp.write(output.strip() + "\n")
        return output

    versions = [VERSION]
    if args.upgrade:
        versions.insert(0, "0.0.0-upgrade-test")
        build(root / "older", versions[0], [HOST])
        audit(root / "older", versions[0], [HOST])
    for i, version in enumerate(versions):
        if i and args.codex:
            run(env, cwd, "codex", "plugin", "remove", PLUGIN)
            run(env, cwd, "codex", "plugin", "marketplace", "remove", MARKET)
        paths = install(folder if version == VERSION else root / "older", root, version, env, args.codex)
        executables = [d / "bin" / EXE for d in paths]
        check(len({hashlib.sha256(p.read_bytes()).digest() for p in executables}) == 1, "Different CLI bytes")
        if i == 0:
            invoke(executables[0], "profile", "add", "--url", url, "--user", "jops-test", "--token-file", str(token),
                   "--no-proxy", "test")
            profile_data = (root / "config/profiles/test.json").read_bytes()
        for exe in executables:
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
        result = invoke(executables[2], "run", "trigger", "--profile", "test", "--apply", "--follow",
                        "--out", "ticket.json", "--interval", "500ms", "--wait", "70s", JOB)
        summary = json.loads(result.splitlines()[-1])["summary"]
        check(summary["result"] == "SUCCESS" and (cwd / "ticket.json").is_file(), "Fixture build")
        for i, exe in enumerate(executables):
            name = "artifacts-" + str(i)
            report = json.loads(invoke(exe, "run", "report", "--profile", "test", "--match", "*.txt",
                                       "--dir", name, JOB, str(summary["number"])))
            check((cwd / name / "evidence.txt").read_bytes().strip() == b"verified", "Artifact content")
            check(report["summary"]["result"] == "SUCCESS", "Run report")
        print(f"Loopback {JOB} #{summary['number']} SUCCESS, verified via three installations", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--all", action="store_true", help="require all 18 bundles")
    parser.add_argument("--codex", action="store_true")
    parser.add_argument("--upgrade", action="store_true")
    parser.add_argument("--fixture", action="store_true", help="only from the disposable Jenkins runner")
    args = parser.parse_args()
    audit(args.folder, VERSION, TARGETS if args.all else [HOST])
    with tempfile.TemporaryDirectory(prefix="jops install ") as tmp:
        smoke(args.folder, Path(tmp), args)
