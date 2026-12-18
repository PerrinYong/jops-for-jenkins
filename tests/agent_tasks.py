"""Offline CLI task measurements. The fixture is synthetic, with no live Jenkins or model."""
import argparse
import json
import os
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
import subprocess
import threading
from urllib.parse import parse_qs, urlsplit

parser = argparse.ArgumentParser()
parser.add_argument("binary", type=Path)
parser.add_argument("--baseline", action="store_true", help="use the 79d2b78 CLI paths")
parser.add_argument("--records", type=Path, help="create a contract JSONL file")
args = parser.parse_args()
records = []
requests = []
build = dict(number=42, queueId=8, building=False, result="SUCCESS", artifacts=[], timestamp=1700000000000)
history = [dict(build, actions=[dict(parameters=[dict(name="BRANCH", value="main")])])]
jobs = [dict(name=f"app-{i}", _class="org.jenkinsci.plugins.workflow.job.WorkflowJob", buildable=True)
        for i in range(30)]


class Fixture(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        url = urlsplit(self.path)
        requests.append(url.path)
        tree = parse_qs(url.query).get("tree", [""])[0]
        if url.path == "/job/team/api/json":
            data = dict(jobs=jobs if "_class" in tree else [dict(name=j["name"], buildable=True) for j in jobs])
        elif url.path == "/job/team/job/app-12/api/json":
            key = "allBuilds" if "allBuilds[" in tree else "builds"
            data = dict(buildable=True, inQueue=False, property=[dict(parameterDefinitions=[dict(name="BRANCH")])])
            data[key] = history if "parameters[" in tree else [build]
        elif url.path.endswith("/wfapi/describe"):
            data = dict(stages=[dict(id="1", name="Compile", status="SUCCESS")])
        elif url.path.endswith("/42/api/json") and tree.startswith("actions"):
            data = dict(actions=[])
        elif url.path.endswith(("/42/api/json", "/lastBuild/api/json")):
            data = build
        else:
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(json.dumps(data).encode())


def run(*cmd):
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith(("JENKINS_", "JOPS_"))}
    env.update(JENKINS_URL=f"http://127.0.0.1:{server.server_port}/", NO_PROXY="127.0.0.1")
    raw = subprocess.check_output([args.binary.resolve(), *cmd], env=env, timeout=10)
    calls.append(len(raw))
    data = json.loads(raw)
    if cmd[0] != "api":
        records.append(data)
    return data


def measure(task, expected_calls, expected_requests):
    if (len(calls), len(requests)) != (expected_calls, expected_requests):
        raise AssertionError((task, calls, requests))
    print(json.dumps(dict(task=task, calls=len(calls), requests=len(requests), stdoutBytes=sum(calls))))
    calls.clear()
    requests.clear()


calls = []
with HTTPServer(("127.0.0.1", 0), Fixture) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    job = "team/app-12"
    if args.baseline:
        items = run("api", "job/team/api/json?tree=jobs[name,buildable]")["jobs"]
        matches = ["team/" + item["name"] for item in items if "app-12" in item["name"]]
    else:
        matches = [item["job"] for item in run("job", "search", "--folder", "team", "app-12")["matches"]]
    if matches != [job]:
        raise AssertionError(matches)
    measure("T01", 1, 1)
    found = run("run", "find", "--param", "BRANCH=main", job)
    if found["latest"]["number"] != 42 or "main" in json.dumps(found):
        raise AssertionError("incorrect or verbose history")
    measure("T03", 1, 1)
    number = [str(run("run", "find", job)["latest"]["number"])] if args.baseline else []
    report = run("run", "report", job, *number)
    if report["summary"]["number"] != 42 or report["summary"]["result"] != "SUCCESS":
        raise AssertionError("wrong build")
    measure("T16", 2 if args.baseline else 1, 4 if args.baseline else 3)
    if not args.baseline:
        result = run("run", "params", "--source", "history", job)
        if result["parameters"] != [{"name": "BRANCH", "runs": 1}]:
            raise AssertionError(result)
        page = run("run", "find", "--limit", "1", "--result", "SUCCESS", job)
        if "nextCursor" not in page:
            raise AssertionError(page)
    server.shutdown()
if args.records:
    with args.records.open("x", encoding="utf8") as out:
        for item in records:
            print(json.dumps(item), file=out)
