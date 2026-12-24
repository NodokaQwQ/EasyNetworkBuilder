#!/usr/bin/env python3
"""Linux CI: real Docker pull, updater container, Head migration and rollback."""
import json
import os
from pathlib import Path
import secrets
import shutil
import subprocess
import tempfile
import time
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
# Exercise the checkout's catalog even on pull requests. Only catalog I/O is
# stubbed; the updater still pulls the real digest and checks the running Head.
UPDATER_ENTRY = """
import importlib.util, json, os, pathlib
spec = importlib.util.spec_from_file_location('updater', '/usr/local/lib/enb-updater/enb-updater.py')
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)
feed_url = module.container_config()['release_url']
fetch = module.read_json_url
def read(url, *args, **kwargs):
    if url == feed_url:
        return json.loads((pathlib.Path(os.environ['ENB_PROJECT_DIR']) / 'head-stable.json').read_text())
    return fetch(url, *args, **kwargs)
module.read_json_url = read
module.main()
"""
SOCKET_HTTP = """
import http.client, json, socket, sys
request = json.load(sys.stdin)
connection = http.client.HTTPConnection('localhost', timeout=30)
connection.sock = socket.socket(socket.AF_UNIX)
connection.sock.settimeout(30)
connection.sock.connect('/run/enb-updater/control.sock')
connection.request(request['method'], request['path'], json.dumps(request.get('body', {})), {'Content-Type': 'application/json'})
response = connection.getresponse()
body = response.read()
assert response.status < 300, body
print(body.decode())
"""


def run(args, **kwargs):
    result = subprocess.run(args, capture_output=True, text=True, timeout=600, **kwargs)
    if result.returncode:
        # Docker configuration and logs may contain credentials.
        raise RuntimeError(f"Command failed: {args[:3]}")
    return result.stdout


def api(path, body=None):
    origin = "http://127.0.0.1:28777"
    request = urllib.request.Request(origin + path, data=json.dumps(body).encode() if body is not None else None,
                                     headers={"Content-Type": "application/json", "Origin": origin})
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    with opener.open(request, timeout=10) as response:
        return json.load(response)["data"]


def eventually(action, timeout=240):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        try:
            result = action()
            if result:
                return result
        except (OSError, ValueError, RuntimeError, KeyError):
            pass
        time.sleep(2)
    raise RuntimeError("Updater smoke check timed out")


def smoke(target, old, fail_health):
    with tempfile.TemporaryDirectory(prefix="enb-updater-smoke-", dir="/opt") as temporary:
        project = Path(temporary)
        name = project.name
        environment = dict(os.environ, ENB_PROJECT_DIR=str(project), COMPOSE_PROJECT_NAME=name,
                           ENB_HEAD_IMAGE=old["image"])
        model = json.loads(run(["docker", "compose", "-f", str(ROOT / "docker-compose.yaml"),
                                "config", "--format", "json"], env=environment))
        shutil.copytree(ROOT / "deploy/updater", project / "deploy/updater")
        shutil.copyfile(ROOT / "releases/head-stable.json", project / "head-stable.json")
        model["services"]["updater"]["build"]["context"] = str(project / "deploy/updater")
        model["services"]["updater"]["entrypoint"] = ["python3", "-c", UPDATER_ENTRY]
        model["services"]["updater"]["command"] = ["--container"]
        head = model["services"]["head"]
        data_mount, = [mount for mount in head["volumes"] if mount["target"] == "/app/data"]
        data_mount["source"] = str(project / "data")
        head["healthcheck"].update(interval="1s", timeout="2s", retries=1, start_period="1s")
        if fail_health:
            # The new version really starts and migrates; only its health fails.
            head["healthcheck"]["test"] = ["CMD-SHELL", "wget -qO- http://127.0.0.1:28777/api/version | grep -Fq '\"version\":\"" + old["version"] + "\"'"]
        (project / "data").mkdir(mode=0o700)
        (project / "docker-compose.yaml").write_text(json.dumps(model))
        # CI runners can inherit umask 000; the updater requires root-only writes.
        (project / "docker-compose.yaml").chmod(0o600)
        compose = ["docker", "compose", "--project-directory", str(project), "-p", name]

        def control(method, path, body=None):
            return json.loads(run(compose + ["exec", "-T", "updater", "python3", "-c", SOCKET_HTTP],
                                  input=json.dumps({"method": method, "path": path, "body": body})))

        try:
            run(compose + ["up", "-d", "--build"])
            eventually(lambda: api("/api/install/status"))
            api("/api/install/complete", {"username": "updater-smoke", "password": "Aa1-" + secrets.token_urlsafe(24),
                                          "sitename": "Updater smoke", "metric_dsn": "./data/metrics.db"})
            eventually(lambda: api("/api/version").get("enb_update_ready"))
            eventually(lambda: control("GET", "/status").get("supported"))
            updater_id = run(compose + ["ps", "-q", "updater"]).strip()
            marker = project / "data/snapshot-marker"
            marker.write_text("before upgrade")
            marker.chmod(0o640)
            task = control("POST", "/start", {"version": target["version"], "version_hash": target["hash"]})

            def finished():
                result = control("GET", "/status").get("last_result")
                if result and result["id"] == task["id"] and result["status"] != "running":
                    return result
                return None

            result = eventually(finished, timeout=600)
            assert result["status"] == ("rolled_back" if fail_health else "succeeded"), result
            expected = old if fail_health else target
            observed = api("/api/version")
            assert (observed["version"], observed["hash"]) == (expected["version"], expected["hash"])
            assert marker.read_text() == "before upgrade" and marker.stat().st_mode & 0o777 == 0o640
            assert updater_id == run(compose + ["ps", "-q", "updater"]).strip(), "Head update recreated its updater"
            if fail_health:
                assert list(project.glob(".enb-failed-*")), "failed data was not retained"
            # Ordinary Compose commands must keep the effective version after an update.
            effective = json.loads(run(compose + ["config", "--format", "json"]))
            if not fail_health:
                assert effective["services"]["head"]["image"] == target["image"]
            run(compose + ["restart", "updater"])
            assert eventually(lambda: control("GET", "/status").get("last_result"))["status"] == result["status"]
            print(f"Compose updater: {old['version']} -> {target['version']}: {result['status']}")
        finally:
            run(compose + ["down", "--volumes", "--remove-orphans"])


def main():
    if os.geteuid() != 0 or os.uname().sysname != "Linux":
        raise RuntimeError("Run this isolated smoke check as root on a Linux CI runner")
    releases = json.loads((ROOT / "releases/head-stable.json").read_text())["releases"]
    target = releases[0]
    old = next((r for r in releases if r["version"] in target["from_versions"]
                and r["version"] != target["version"] and not r.get("prerelease")
                and not r.get("deprecated") and r.get("installable", True)), None)
    if not old:
        raise RuntimeError("No published stable source for the selected Head upgrade")
    smoke(target, old, False)
    smoke(target, old, True)


if __name__ == "__main__":
    main()
