"""Assemble JOps ZIPs or a GitHub plugin tree from explicit inputs. No installs or network calls."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
META = json.loads((ROOT / "packaging/plugin.json").read_text(encoding="utf-8"))
NAME = META["name"]
VERSION = META["version"]
REPOSITORY = META["repository"]
TARGETS = [f"{os_}-{arch}" for os_ in ("windows", "darwin", "linux") for arch in ("amd64", "arm64")]
GUIDES = "agent-playbook commands architecture http-api maintenance node-registration operations production-practices project-integration safety acceptance".split()
EXAMPLES = "controller-node.yaml maintenance.Jenkinsfile orchestrate.Jenkinsfile".split()


def source(path):
    file = ROOT / path
    if file.resolve() != file.absolute():
        raise ValueError(f"Unexpected linked input {path}")
    return file.read_bytes().replace(b"\r\n", b"\n")


def unix_launcher(layout):
    script = source("tools/invoke-jops.sh")
    if script.count(b"\nlayout=source\n") != 1:
        raise ValueError("Missing launcher layout")
    return script.replace(b"\nlayout=source\n", f"\nlayout={layout}\n".encode())


def zip_bundle(path, files):
    with zipfile.ZipFile(path, "x") as out:
        for name, data in sorted(files.items()):
            entry = zipfile.ZipInfo(name)
            entry.create_system = 3
            executable = name.endswith(("/jops", "/jops.exe", "/invoke-jops.sh"))
            entry.external_attr = (0o100755 if executable else 0o100644) << 16
            out.writestr(entry, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=6)
    with zipfile.ZipFile(path) as archive:
        if sorted(archive.namelist()) != sorted(files) or any(archive.read(k) != v for k, v in files.items()):
            raise ValueError(f"Archive mismatch {path}")
    return hashlib.sha256(path.read_bytes()).hexdigest()


def skill_files(version, runtime):
    files = {}
    for suffix in (".md", ".zh-CN.md"):
        path = "SKILL" + suffix
        text = source(path).decode()
        if text.count("doctor --offline") != 1 or text.count("`source`") != 1:
            raise ValueError(f"Missing CLI selection or version check in {path}")
        files[path] = text.replace("`source`", f"`{runtime}`").replace(
            "doctor --offline", "doctor --offline --expect-version " + version).encode()
        for name in [*GUIDES, "distribution", "authentication"]:
            path = "docs/" + name + suffix
            files[path] = source(path)
    for name in EXAMPLES:
        path = "examples/" + name
        files[path] = source(path)
    return files


def bundles(target, version, binary):
    exe = "bin/jops.exe" if target.startswith("windows-") else "bin/jops"
    common = {exe: binary, "LICENSE": source("LICENSE")}
    if target.startswith("windows-"):
        common["tools/invoke-jops.ps1"] = source("tools/invoke-jops.ps1")
        common["examples/jenkins-connection.psd1"] = source("examples/jenkins-connection.psd1")
    else:
        common["tools/invoke-jops.sh"] = unix_launcher(target)
    for suffix in (".md", ".zh-CN.md"):
        for name in ("distribution", "authentication"):
            path = "docs/" + name + suffix
            common[path] = source(path)
    # The CLI ZIP only carries setup guides. Keep links to the full handbook usable.
    for path in ("docs/authentication.md", "docs/authentication.zh-CN.md"):
        common[path] = common[path].replace(
            b"](node-registration.", f"]({REPOSITORY}/blob/main/docs/node-registration.".encode())
    yield "cli", common

    skill = {**common, **skill_files(version, "bundled")}
    yield "skill", {f"{NAME}/{k}": v for k, v in skill.items()}

    manifest = dict(META, version=version)
    base = f"plugins/{NAME}/"
    marketplace = source("packaging/marketplace.json")
    item = json.loads(marketplace)["plugins"][0]
    if item["name"] != NAME or item["source"]["path"] != "./" + base.rstrip("/"):
        raise ValueError("Marketplace does not match plugin")
    plugin = {".agents/plugins/marketplace.json": marketplace,
              base + "plugin.json": (json.dumps(manifest, indent=2) + "\n").encode(),
              base + "assets/icon.svg": source("packaging/icon.svg")}
    plugin.update({base + f"skills/{NAME}/{k}": v for k, v in skill.items()})
    yield "plugin", plugin


def compile_cli(target, version):
    os_, arch = target.split("-")
    with tempfile.TemporaryDirectory() as tmp:
        binary = Path(tmp) / ("jops.exe" if os_ == "windows" else "jops")
        subprocess.run(["go", "build", "-trimpath", "-buildvcs=false",
                        "-ldflags", f"-s -w -X main.version={version}",
                        "-o", binary, "./tools/jops"], cwd=ROOT, check=True,
                       env=dict(os.environ, GOOS=os_, GOARCH=arch, CGO_ENABLED="0", GOWORK="off", GOFLAGS=""))
        return binary.read_bytes()


def directory_files(runtime="external"):
    """Portable plugin with one Skill shared by the directory and GitHub."""
    files = {"plugin.json": source("packaging/plugin.json"), "assets/icon.svg": source("packaging/icon.svg"),
             "LICENSE": source("LICENSE")}
    files.update({f"skills/{NAME}/{k}": v for k, v in skill_files(VERSION, runtime).items()})
    for suffix in (".md", ".zh-CN.md"):
        for topic in ("PRIVACY", "TERMS", "SECURITY"):
            files[topic + suffix] = source(topic + suffix)
    return files


def github_files(binary=compile_cli):
    files = directory_files("github")
    base = f"skills/{NAME}/"
    files[base + "tools/invoke-jops.sh"] = unix_launcher("github")
    for path in ("tools/invoke-jops.ps1", "examples/jenkins-connection.psd1"):
        files[base + path] = source(path)
    for target in TARGETS:
        exe = "jops.exe" if target.startswith("windows-") else "jops"
        files[f"{base}bin/{target}/{exe}"] = binary(target, VERSION)
    return files


def build_github(output):
    output.mkdir(parents=True, exist_ok=False)
    for name, data in github_files().items():
        path = output / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
        if path.name in ("jops", "invoke-jops.sh"):
            path.chmod(0o755)
    print(output)


def build_directory(output):
    if output.exists():
        raise FileExistsError(output)
    files = directory_files()
    output.mkdir(parents=True, exist_ok=False)
    path = output / f"{NAME}-{VERSION}-directory.zip"
    digest = zip_bundle(path, files)
    (output / "SHA256SUMS").write_bytes(f"{digest}  {path.name}\n".encode())
    print(path)


def build(output, version, targets):
    if not re.fullmatch(r"\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?", version):
        raise ValueError("Expected a SemVer version")
    if len(set(targets)) != len(targets):
        raise ValueError("Duplicate platform")
    output.mkdir(parents=True, exist_ok=False)
    hashes = []
    for target in targets:
        binary = compile_cli(target, version)
        for kind, files in bundles(target, version, binary):
            path = output / f"{NAME}-{version}-{kind}-{target}.zip"
            hashes.append(f"{zip_bundle(path, files)}  {path.name}\n")
        print(f"{target} CLI, Skill, Plugin verified", flush=True)
    (output / "SHA256SUMS").write_bytes("".join(sorted(hashes)).encode())
    print(output)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--target", action="append", choices=TARGETS)
    mode.add_argument("--directory", action="store_true", help="build a desktop public directory candidate")
    mode.add_argument("--github", action="store_true", help="stage the GitHub plugin with all six native CLIs")
    parser.add_argument("--out", type=Path)
    args = parser.parse_args()
    if args.github:
        build_github((args.out or ROOT/"dist"/"github"/VERSION).resolve())
    elif args.directory:
        build_directory((args.out or ROOT/"dist"/"directory"/VERSION).resolve())
    else:
        build((args.out or ROOT/"dist"/VERSION).resolve(), VERSION, args.target or TARGETS)
