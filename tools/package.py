"""Assemble versioned JOps ZIPs from explicit inputs. No installs or network calls."""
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
TARGETS = [f"{os_}-{arch}" for os_ in ("windows", "darwin", "linux") for arch in ("amd64", "arm64")]
GUIDES = "agent-playbook architecture http-api maintenance operations production-practices project-integration safety acceptance".split()
EXAMPLES = "controller-node.yaml maintenance.Jenkinsfile orchestrate.Jenkinsfile".split()


def source(path):
    file = ROOT / path
    if file.resolve() != file.absolute():
        raise ValueError(f"Unexpected linked input {path}")
    return file.read_bytes().replace(b"\r\n", b"\n")


def zip_bundle(path, files):
    with zipfile.ZipFile(path, "x") as out:
        for name, data in sorted(files.items()):
            entry = zipfile.ZipInfo(name)
            entry.create_system = 3
            entry.external_attr = (0o100755 if name.endswith(("/jops", "/jops.exe")) else 0o100644) << 16
            out.writestr(entry, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=6)
    with zipfile.ZipFile(path) as archive:
        if sorted(archive.namelist()) != sorted(files) or any(archive.read(k) != v for k, v in files.items()):
            raise ValueError(f"Archive mismatch {path}")
    return hashlib.sha256(path.read_bytes()).hexdigest()


def bundles(target, version, binary):
    exe = "bin/jops.exe" if target.startswith("windows-") else "bin/jops"
    common = {exe: binary, "LICENSE": source("LICENSE")}
    if target.startswith("windows-"):
        common["tools/invoke-jops.ps1"] = source("tools/invoke-jops.ps1")
    for suffix in (".md", ".zh-CN.md"):
        for name in ("distribution", "authentication"):
            path = "docs/" + name + suffix
            common[path] = source(path)
    common["examples/jenkins-connection.psd1"] = source("examples/jenkins-connection.psd1")
    yield "cli", common

    skill = common.copy()
    for suffix in (".md", ".zh-CN.md"):
        path = "SKILL" + suffix
        text = source(path)
        if text.count(b"doctor --offline") != 1:
            raise ValueError("Missing Skill version check")
        skill[path] = text.replace(b"doctor --offline", b"doctor --offline --expect-version " + version.encode())
        for name in GUIDES:
            path = "docs/" + name + suffix
            skill[path] = source(path)
    for name in EXAMPLES:
        path = "examples/" + name
        skill[path] = source(path)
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


def build(output, version, targets):
    if not re.fullmatch(r"\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?", version):
        raise ValueError("Expected a SemVer version")
    if len(set(targets)) != len(targets):
        raise ValueError("Duplicate platform")
    output.mkdir(parents=True, exist_ok=False)
    hashes = []
    with tempfile.TemporaryDirectory() as tmp:
        for target in targets:
            os_, arch = target.split("-")
            binary = Path(tmp) / ("jops.exe" if os_ == "windows" else "jops")
            subprocess.run(["go", "build", "-trimpath", "-buildvcs=false",
                            "-ldflags", f"-s -w -X main.version={version}",
                            "-o", binary, "./tools/jops"], cwd=ROOT, check=True,
                           env=dict(os.environ, GOOS=os_, GOARCH=arch, CGO_ENABLED="0", GOWORK="off", GOFLAGS=""))
            for kind, files in bundles(target, version, binary.read_bytes()):
                path = output / f"{NAME}-{version}-{kind}-{target}.zip"
                hashes.append(f"{zip_bundle(path, files)}  {path.name}\n")
            print(f"{target} CLI, Skill, Plugin verified", flush=True)
    (output / "SHA256SUMS").write_bytes("".join(sorted(hashes)).encode())
    print(output)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--target", action="append", choices=TARGETS)
    parser.add_argument("--out", type=Path, default=ROOT/"dist"/VERSION)
    args = parser.parse_args()
    build(args.out.resolve(), VERSION, args.target or TARGETS)
