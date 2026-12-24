#!/usr/bin/env python3
"""Install local release assets on a disposable Linux/systemd CI runner."""
import importlib.util
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import tempfile
import time
import urllib.request


def main():
    if os.geteuid() != 0 or os.uname().sysname != "Linux":
        raise RuntimeError("This smoke check requires a disposable root Linux CI runner")
    assets = Path(sys.argv[1]).resolve()
    version = sys.argv[2]
    revision = sys.argv[3]
    for path in ("/opt/enb-head", "/var/lib/enb-head", "/etc/systemd/system/enb-head.service",
                 "/etc/systemd/system/enb-native-updater.service", "/var/lib/enb-native-updater", "/run/enb-updater"):
        if os.path.lexists(path):
            raise RuntimeError("Existing installation found; refusing CI installation")
    with tempfile.TemporaryDirectory(prefix="enb-install-fixture-", dir="/opt") as temporary:
        # A tag build must pass before its assets can be released or catalogued.
        # Serve the candidate identity only to this isolated installer's curl.
        catalog = Path(temporary) / "head-stable.json"
        candidate = {"version": version, "hash": revision, "channel": "stable", "platform": "linux/amd64",
                     "rollback": "restore-data-v1"}
        catalog.write_text(json.dumps({"schema": 1, "component": "head", "releases": [candidate]}))
        wrapper = Path(temporary) / "curl"
        wrapper.write_text('''#!/usr/bin/python3
import os, pathlib, shutil, sys
args = sys.argv[1:]
if 'https://raw.githubusercontent.com/NodokaQwQ/EasyNetworkBuilder/master/releases/head-stable.json' in args:
    catalog = pathlib.Path(__file__).with_name('head-stable.json')
    if '-o' in args:
        shutil.copyfile(catalog, args[args.index('-o') + 1])
    else:
        sys.stdout.buffer.write(catalog.read_bytes())
    sys.exit(0)
base = 'https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/download/head-v' + os.environ['ENB_SMOKE_VERSION'] + '/'
for name in ('enb-head-linux-amd64.tar.gz', 'enb-head-linux-amd64.tar.gz.sha256'):
    if base + name in args:
        shutil.copyfile(pathlib.Path(os.environ['ENB_SMOKE_ASSETS']) / name, args[args.index('-o') + 1])
        sys.exit(0)
os.execv('/usr/bin/curl', ['/usr/bin/curl', *args])
''')
        wrapper.chmod(0o755)
        environment = dict(os.environ, PATH=str(wrapper.parent) + ":" + os.environ["PATH"],
                           ENB_SMOKE_ASSETS=str(assets), ENB_SMOKE_VERSION=version)
        command = ["bash", str(assets / "install-head.sh")]
        subprocess.run(command, env=environment, check=True)
        # Same-version retry must retain the database and both services.
        subprocess.run(command + ["--version", version], env=environment, check=True)

    origin = "http://127.0.0.1:28777"
    request = urllib.request.Request(origin + "/api/install/complete", data=json.dumps({
        "username": "native-smoke", "password": "Aa1-" + secrets.token_urlsafe(24),
        "sitename": "Native updater smoke", "metric_dsn": "./data/metrics.db",
    }).encode(), headers={"Content-Type": "application/json", "Origin": origin})
    with urllib.request.urlopen(request, timeout=10) as response:
        assert json.load(response)["status"] == "success"
    deadline = time.monotonic() + 30
    while True:
        try:
            with urllib.request.urlopen(origin + "/api/version", timeout=2) as response:
                ready = json.load(response)["data"]
            if ready.get("enb_update_ready"):
                break
        except OSError:
            pass
        if time.monotonic() > deadline:
            raise RuntimeError("Native Head did not become ready")
        time.sleep(0.2)
    assert ready["deployment"] == "linux" and ready["version"] == version and ready["hash"] == revision

    # Check the same DynamicUser + supplementary group access used by Head.
    probe = """import http.client, socket
c = http.client.HTTPConnection('localhost', timeout=5)
c.sock = socket.socket(socket.AF_UNIX)
c.sock.connect('/run/enb-updater/control.sock')
c.request('GET', '/status')
r = c.getresponse()
assert r.status == 200, r.read()
"""
    subprocess.run(["systemd-run", "--quiet", "--wait", "--pipe", "-p", "DynamicUser=yes",
                    "-p", "SupplementaryGroups=enb-updater", "/usr/bin/python3", "-c", probe], check=True)
    subprocess.run(["systemctl", "stop", "enb-native-updater"], check=True)
    spec = importlib.util.spec_from_file_location("updater", "/opt/enb-head/enb-updater.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    config = json.loads(Path("/opt/enb-head/enb-native-updater.json").read_text())
    module.validate_controlled_paths(config)
    updater = module.NativeUpdater(config)
    try:
        # Verify real systemd PID/executable/cwd and canonical DynamicUser data.
        parts = version.split(".")
        target = ".".join(parts[:2] + [str(int(parts[2]) + 1)])
        updater.task = {"id": "ci-preflight", "status": "running", "stage": "queued",
                        "target_version": target, "target_hash": ready["hash"],
                        "release": {"version": target, "from_versions": [version]}}
        updater.preflight()
        updater.recover()
    finally:
        updater.lockfile.close()
        subprocess.run(["systemctl", "start", "enb-native-updater"], check=True)
    subprocess.run(["systemd-analyze", "verify", "/etc/systemd/system/enb-head.service",
                    "/etc/systemd/system/enb-native-updater.service"], check=True)
    print("Native install: both services, retry, DynamicUser socket access and real preflight verified")


if __name__ == "__main__":
    main()
