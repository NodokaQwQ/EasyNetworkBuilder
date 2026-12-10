#!/usr/bin/env python3
"""Check a release executable from an empty working directory using loopback only."""
import argparse
import json
from pathlib import Path
import re
import secrets
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.request


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    binary = parser.parse_args().binary.resolve()
    version = json.loads(subprocess.check_output([binary, "version", "--json"]))

    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        port = listener.getsockname()[1]
    address = f"127.0.0.1:{port}"
    origin = f"http://{address}"

    def read(path):
        with urllib.request.urlopen(origin + path, timeout=2) as response:
            return response.read()

    with tempfile.TemporaryDirectory(prefix="enb-head-smoke-") as workdir, tempfile.TemporaryFile() as log:
        with subprocess.Popen([binary, "server", "--listen", address], cwd=workdir, stdout=log, stderr=log) as process:
            def wait_for(path):
                deadline = time.monotonic() + 30
                while process.poll() is None and time.monotonic() < deadline:
                    try:
                        return json.loads(read(path))["data"]
                    except OSError:
                        time.sleep(0.2)
                raise RuntimeError(f"Head did not serve {path}")

            try:
                assert wait_for("/api/install/status")["required"] is True
                page = read("/install")
                asset = re.search(rb'<script[^>]+src="(/system-assets/assets/entry-[^"]+\.js)"', page)
                assert asset and read(asset[1].decode()), "embedded frontend is missing"

                setup = urllib.request.Request(
                    origin + "/api/install/complete",
                    data=json.dumps({
                        "username": "smoke-admin",
                        "password": "Aa1-" + secrets.token_urlsafe(24),
                        "sitename": "ENB Smoke Test",
                        "metric_dsn": "./data/metrics.db",
                    }).encode(),
                    headers={"Content-Type": "application/json", "Origin": origin},
                )
                with urllib.request.urlopen(setup, timeout=10) as response:
                    assert json.load(response)["status"] == "success"

                reported = wait_for("/api/version")
                assert reported["version"] == version["version"] and reported["hash"] == version["hash"]
                assert b"/system-assets/" in read("/admin")
            except urllib.error.HTTPError as error:
                raise RuntimeError(f"{error}: {error.read().decode()}") from error
            finally:
                if process.poll() is None:
                    process.terminate()
                    try:
                        process.wait(timeout=10)
                    except subprocess.TimeoutExpired:
                        process.kill()
                        process.wait()
                if process.returncode != 0:
                    log.seek(0)
                    print(log.read().decode(errors="replace"))

    print(f"Head {version['version']}: embedded UI, first-run setup and revision verified")


if __name__ == "__main__":
    main()
