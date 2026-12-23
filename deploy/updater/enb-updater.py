#!/usr/bin/env python3
"""Root-managed ENB Head updater; accepts release IDs, never shell commands."""
import argparse
import fcntl
import hashlib
import grp
import http.server
import json
import os
from pathlib import Path
import re
import shutil
import socketserver
import subprocess
import tarfile
import threading
import time
import urllib.parse
import urllib.request
import uuid

IMAGE = re.compile(r"^docker\.io/nodokaqwq/enb@sha256:[0-9a-f]{64}$")
VERSION = re.compile(r"^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$")
HASH = re.compile(r"^[A-Za-z0-9._-]{7,100}$")
TERMINAL = {"succeeded", "failed", "rolled_back", "rollback_failed"}


def atomic_json(path, value):
    path = Path(path)
    temporary = path.with_suffix(".tmp")
    with open(temporary, "w", opener=lambda p, f: os.open(p, f, 0o600)) as stream:
        json.dump(value, stream)
        stream.flush()
        os.fsync(stream.fileno())
    os.replace(temporary, path)
    fd = os.open(path.parent, os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def secure_path(path):
    path = Path(path)
    if not path.is_absolute() or path.resolve() != path:
        raise ValueError("paths must be absolute without symlinks")
    return path


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *_args, **_kwargs):
        raise ValueError("redirects not allowed for release or readiness URLs")


def read_json_url(url, limit=1024 * 1024):
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    with opener.open(url, timeout=20) as response:
        content = response.read(limit + 1)
    if len(content) > limit:
        raise ValueError("response too large")
    return json.loads(content)


def copy_tree(source, destination):
    # shutil.copy2 preserves modes/times, but not uid/gid. SQLite data may be
    # owned by a non-root container user; restore must preserve that ownership.
    for path in [Path(source), *Path(source).rglob("*")]:
        if path.is_symlink() or not (path.is_file() or path.is_dir()):
            raise ValueError("unsupported snapshot file")
    def copy_file(src, dst):
        info = os.lstat(src)
        if not os.path.isfile(src) or os.path.islink(src):
            raise ValueError("unsupported file in stopped data snapshot")
        shutil.copy2(src, dst)
        os.chown(dst, info.st_uid, info.st_gid)
        return dst
    shutil.copytree(source, destination, copy_function=copy_file)
    for directory in [Path(source), *[p for p in Path(source).rglob("*") if p.is_dir()]]:
        if directory.is_symlink():
            raise ValueError("symlink in stopped data snapshot")
        info = directory.stat()
        os.chown(Path(destination) / directory.relative_to(source), info.st_uid, info.st_gid)


class Updater:
    def __init__(self, config, runner=None):
        self.config = config
        self.deployment = config.get("deployment", "docker")
        if self.deployment not in {"docker", "linux"}:
            raise ValueError("unsupported deployment")
        self.project = secure_path(config["project_dir"])
        self.data = secure_path(config["data_dir"])
        self.state = secure_path(config["state_dir"])
        self.compose_file = secure_path(config["compose_file"]) if self.deployment == "docker" else None
        if not config.get("local_sqlite_layout_confirmed"):
            raise ValueError("operator must confirm the supported local SQLite layout")
        if self.data == self.project or self.data == Path("/"):
            raise ValueError("unsafe data directory")
        if self.state == self.data or self.data in self.state.parents:
            raise ValueError("state must be outside application data")
        if self.deployment == "docker" and not re.fullmatch(r"[a-z0-9][a-z0-9_-]*", config["project_name"]):
            raise ValueError("invalid Compose project")
        if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.-]*", config["service"]):
            raise ValueError("invalid Compose service")
        self.override = secure_path(config.get("override_file", str(self.project / "enb-update.override.json")))
        if self.override.parent != self.project:
            raise ValueError("override must be in the project directory")
        health = urllib.parse.urlparse(config["health_url"])
        if (health.scheme != "http" or health.hostname not in {"127.0.0.1", "::1"}
                or health.path != "/api/version" or health.username or health.password):
            raise ValueError("health URL must be loopback HTTP /api/version")
        feed = urllib.parse.urlparse(config["release_url"])
        if feed.scheme != "https" or not feed.hostname or feed.username or feed.password:
            raise ValueError("release URL must use HTTPS")
        if config["platform"] not in {"linux/amd64", "linux/arm64"}:
            raise ValueError("unsupported platform")
        self.state.mkdir(mode=0o700, parents=True, exist_ok=True)
        self.lockfile = (self.state / "updater.lock").open("a")
        try:
            fcntl.flock(self.lockfile, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except Exception:
            self.lockfile.close()
            raise
        self.runner = runner or self.run
        self.mutex = threading.Lock()
        journal = self.state / "task.json"
        self.task = json.loads(journal.read_text()) if journal.exists() else None

    def run(self, args):
        # Do not expose Docker output: it can contain environment secrets.
        result = subprocess.run(args, cwd=self.project, capture_output=True, timeout=600)
        if result.returncode:
            raise RuntimeError("Update operation failed; inspect host deployment")
        return result.stdout.decode()

    def compose(self, *args):
        command = ["docker", "compose", "--project-directory", str(self.project),
                   "-p", self.config["project_name"], "-f", str(self.compose_file)]
        if self.override.exists():
            command += ["-f", str(self.override)]
        return self.runner(command + list(args))

    def save(self, status, stage, **fields):
        with self.mutex:
            self.task.update(status=status, stage=stage, updated_at=time.time(), **fields)
            atomic_json(self.state / "task.json", self.task)

    def status(self):
        with self.mutex:
            public = None
            if self.task:
                public = {key: self.task.get(key) for key in
                          ("id", "status", "stage", "target_version", "target_hash", "message")}
            blocked = self.task and self.task["status"] == "rollback_failed"
            return {"deployment": self.deployment, "supported": not bool(blocked),
                    "reason": "host_recovery_required" if blocked else "", "last_result": public}

    def releases(self):
        feed = read_json_url(self.config["release_url"])
        if feed.get("schema") != 1 or feed.get("component") != "head" or not isinstance(feed.get("releases"), list):
            raise ValueError("invalid ENB feed")
        if len(feed["releases"]) > 200:
            raise ValueError("too many releases")
        releases = []
        seen = set()
        for item in feed["releases"]:
            if (not isinstance(item, dict) or not VERSION.fullmatch(item.get("version", ""))
                    or not HASH.fullmatch(item.get("hash", ""))
                    or not IMAGE.fullmatch(item.get("image", ""))
                    or item.get("platform") != self.config["platform"]
                    or item.get("channel") != "stable"
                    or item.get("rollback") != "restore-data-v1"
                    or not isinstance(item.get("from_versions"), list)
                    or not all(isinstance(v, str) for v in item["from_versions"])):
                continue
            key = (item["version"], item["platform"])
            if key in seen:
                raise ValueError("duplicate release version/platform")
            seen.add(key)
            releases.append(item)
        return sorted(releases, key=lambda r: tuple(int(v) for v in r["version"].split(".")), reverse=True)

    def health(self):
        body = read_json_url(self.config["health_url"], 65536)
        return body.get("data", body)

    def start(self, version, version_hash):
        with self.mutex:
            if self.task and (self.task["status"] not in TERMINAL
                              or self.task["status"] == "rollback_failed"):
                raise ValueError("update already running or host recovery required")
            release = next((r for r in self.releases()
                            if r["version"] == version and r["hash"] == version_hash), None)
            if not release:
                raise ValueError("release not in approved ENB channel")
            self.task = {"id": uuid.uuid4().hex, "target_version": version,
                         "target_hash": version_hash, "release": release,
                         "status": "running", "stage": "queued"}
            atomic_json(self.state / "task.json", self.task)
            result = {"id": self.task["id"], "target_version": version}
            threading.Thread(target=self.execute, daemon=True).start()
            return result

    def inspect(self):
        ids = self.compose("ps", "-a", "-q", self.config["service"]).split()
        if len(ids) != 1:
            raise ValueError("exactly one Head container required")
        return json.loads(self.runner(["docker", "inspect", ids[0]]))[0]

    def preflight(self):
        if self.override.name == "docker-compose.override.yaml":
            if any((self.project / name).exists() for name in (
                    "docker-compose.override.yml", "compose.override.yaml", "compose.override.yml")):
                raise ValueError("move custom Compose overrides into the base file before enabling the default updater")
            if self.override.exists():
                # This auto-loaded file is reserved for the effective image.
                # Never overwrite an operator's unrelated Compose settings.
                existing = json.loads(self.override.read_text())
                if (set(existing) != {"services"} or set(existing["services"]) != {self.config["service"]}
                        or set(existing["services"][self.config["service"]]) != {"image"}):
                    raise ValueError("custom Compose override requires manual migration")
        model = json.loads(self.compose("config", "--format", "json"))
        if model["services"][self.config["service"]].get("build"):
            raise ValueError("Head must use a released image, not Compose build")
        container = self.inspect()
        if not container["State"]["Running"]:
            raise ValueError("Head must be running")
        mounts = container.get("Mounts", [])
        data_mounts = [m for m in mounts if m["Destination"] == "/app/data"]
        if (len(data_mounts) != 1 or data_mounts[0]["Type"] != "bind"
                or data_mounts[0]["Source"] != str(self.data) or not data_mounts[0]["RW"]):
            raise ValueError("configured bind mount at /app/data required")
        if any(m.get("RW") and m["Destination"] != "/app/data" for m in mounts):
            raise ValueError("additional writable mounts not supported")
        if container["HostConfig"].get("Privileged"):
            raise ValueError("privileged Head not supported")
        if not self.data.is_dir() or self.data.is_symlink():
            raise ValueError("invalid data directory")
        observed = self.check_data_and_release()
        old_image = container["Image"]
        if not re.fullmatch(r"sha256:[0-9a-f]{64}", old_image):
            raise ValueError("invalid running image ID")
        self.save("running", "preflight", old_image=old_image, old_version=observed)

    def check_data_and_release(self):
        if not self.data.is_dir() or self.data.is_symlink() or os.path.ismount(self.data):
            raise ValueError("invalid data directory")
        size = 0
        for path in self.data.rglob("*"):
            if path.is_symlink() or not (path.is_file() or path.is_dir()):
                raise ValueError("data contains symlinks or special files")
            if path.is_file():
                size += path.stat().st_size
        if shutil.disk_usage(self.state).free < size * 2 + 256 * 1024 * 1024:
            raise ValueError("insufficient backup disk space")
        if shutil.disk_usage(self.data.parent).free < size + 256 * 1024 * 1024:
            raise ValueError("insufficient restore disk space")
        observed = self.health()
        if not observed.get("enb_update_ready"):
            raise ValueError("Head does not confirm supported data layout and database readiness")
        if observed.get("version") not in self.task["release"]["from_versions"]:
            raise ValueError("release does not support this source version")
        current = observed.get("version", "")
        target = self.task["release"]["version"]
        stable = r"^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$"
        if not re.fullmatch(stable, target):
            raise ValueError("stable target must be an ENB numeric version")
        if re.fullmatch(stable, current) and tuple(map(int, target.split("."))) <= tuple(map(int, current.split("."))):
            raise ValueError("same-version update or downgrade is not allowed")
        return observed

    def set_image(self, image):
        atomic_json(self.override, {"services": {self.config["service"]: {"image": image}}})

    def stop(self):
        self.compose("stop", "-t", "30", self.config["service"])
        ids = self.compose("ps", "-a", "-q", self.config["service"]).split()
        if len(ids) > 1:
            raise RuntimeError("multiple Head containers")
        if ids and json.loads(self.runner(["docker", "inspect", ids[0]]))[0]["State"]["Running"]:
            raise RuntimeError("Head still running; refusing live data restore")

    def up(self):
        self.compose("up", "-d", "--no-deps", "--force-recreate", "--pull", "never", self.config["service"])

    def wait_health(self, version, version_hash):
        deadline = time.monotonic() + self.config.get("health_timeout", 120)
        while time.monotonic() < deadline:
            try:
                observed = self.health()
                container = self.inspect()
                expected = self.task["old_image"] if self.task["stage"] == "rolling_back" else self.task.get("target_image_id")
                health = container["State"].get("Health", {}).get("Status", "healthy")
                if (container["State"]["Running"] and health == "healthy"
                        and container["Image"] == expected
                        and observed.get("enb_update_ready")
                        and observed.get("version") == version and observed.get("hash") == version_hash):
                    return
            except Exception:
                pass
            time.sleep(2)
        raise RuntimeError("Head failed readiness/version check")

    def prepare_release(self):
        self.save("running", "pulling")
        image = self.task["release"]["image"]
        self.runner(["docker", "pull", "--platform", self.config["platform"], image])
        info = json.loads(self.runner(["docker", "image", "inspect", image]))[0]
        if info["Os"] + "/" + info["Architecture"] != self.config["platform"]:
            raise ValueError("image platform mismatch")
        self.save("running", "pulling", target_image_id=info["Id"])

    def backup_runtime(self, backup):
        shutil.copy2(self.compose_file, backup / "compose.original")
        if self.override.exists():
            shutil.copy2(self.override, backup / "override.original")

    def activate_release(self):
        self.set_image(self.task["release"]["image"])
        self.up()

    def restore_runtime(self):
        self.set_image(self.task["old_image"])
        self.up()

    def execute(self):
        try:
            self.preflight()
            self.prepare_release()
            self.save("running", "stopping", stopped=True)
            self.stop()
            backup = self.state / self.task["id"]
            backup.mkdir(mode=0o700)
            self.backup_runtime(backup)
            self.save("running", "backing_up")
            copy_tree(self.data, backup / "data")
            os.sync()
            self.save("running", "switching", backup_complete=True)
            self.activate_release()
            self.save("running", "health_check")
            self.wait_health(self.task["target_version"], self.task["target_hash"])
            self.save("succeeded", "complete", message="Head updated; backup retained")
        except Exception:
            if self.task.get("stopped"):
                self.rollback()
            else:
                self.save("failed", "preflight", message="Update preflight/download failed; old Head unchanged")

    def rollback(self):
        try:
            self.save("running", "rolling_back")
            self.stop()
            if self.task.get("backup_complete"):
                backup = self.state / self.task["id"]
                restored = self.data.parent / (".enb-restore-" + self.task["id"])
                failed = self.data.parent / (".enb-failed-" + self.task["id"])
                if not self.task.get("restore_ready"):
                    if restored.exists():
                        raise RuntimeError("partial restore requires host recovery")
                    copy_tree(backup / "data", restored)
                    os.sync()
                    self.save("running", "rolling_back", restore_ready=True)
                if not failed.exists():
                    os.rename(self.data, failed)
                if restored.exists():
                    os.rename(restored, self.data)
                if not self.data.is_dir():
                    raise RuntimeError("restore directory missing")
            self.restore_runtime()
            observed = self.task["old_version"]
            self.wait_health(observed["version"], observed["hash"])
            self.save("rolled_back", "complete", message="Previous version and consistent data restored")
        except Exception:
            self.save("rollback_failed", "manual_recovery", message="Host recovery required; backup and failed data retained")

    def recover(self):
        if self.task and self.task["status"] not in TERMINAL:
            if self.task.get("stopped"):
                self.rollback()
            else:
                self.save("failed", "interrupted", message="Interrupted before stopping Head")


class ReleaseRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        target = urllib.parse.urlparse(newurl)
        if (target.scheme != "https" or target.hostname not in {"github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com"}
                or target.username or target.password):
            raise ValueError("untrusted release asset redirect")
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def download_asset(url, destination, limit):
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), ReleaseRedirect())
    with opener.open(url, timeout=120) as response, open(destination, "xb") as stream:
        size = 0
        while chunk := response.read(1024 * 1024):
            size += len(chunk)
            if size > limit:
                raise ValueError("release asset too large")
            stream.write(chunk)
        stream.flush()
        os.fsync(stream.fileno())


def replace_binary(source, destination):
    destination = Path(destination)
    temporary = destination.with_name(".enb-head-replacement")
    with open(source, "rb") as src, open(temporary, "wb") as dst:
        shutil.copyfileobj(src, dst)
        os.fchmod(dst.fileno(), 0o755)
        os.fchown(dst.fileno(), 0, 0)
        dst.flush()
        os.fsync(dst.fileno())
    os.replace(temporary, destination)
    fd = os.open(destination.parent, os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


class NativeUpdater(Updater):
    """Independent systemd worker for the official native Head layout."""

    def __init__(self, config, runner=None):
        super().__init__(config, runner)
        if self.deployment != "linux" or config["service"] != "enb-head.service" or config["platform"] != "linux/amd64":
            raise ValueError("unsupported native service/platform")
        self.binary = self.project / "enb-head"
        self.marker = self.project / ".installed-version"

    def service_state(self):
        result = self.runner(["systemctl", "show", self.config["service"],
                              "--property=ActiveState,MainPID,WorkingDirectory,ExecStart"])
        return dict(line.split("=", 1) for line in result.splitlines() if "=" in line)

    def process_matches(self, state):
        pid = state.get("MainPID", "0")
        return (pid.isdigit() and int(pid) > 0 and
                os.path.samefile(f"/proc/{pid}/exe", self.binary) and
                Path(f"/proc/{pid}/cwd").resolve() == self.data.parent)

    def preflight(self):
        state = self.service_state()
        if (state.get("ActiveState") != "active" or not self.process_matches(state)
                or f"path={self.binary} ;" not in state.get("ExecStart", "")):
            raise ValueError("native Head service does not match the managed executable/data")
        observed = self.check_data_and_release()
        if self.marker.read_text().strip() != observed["version"]:
            raise ValueError("installed version does not match running Head")
        self.save("running", "preflight", old_version=observed)

    def prepare_release(self):
        self.save("running", "downloading")
        staged = self.state / ("download-" + self.task["id"])
        staged.mkdir(mode=0o700)
        name = "enb-head-linux-amd64.tar.gz"
        base = "https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/download/head-v" + self.task["target_version"]
        download_asset(base + "/" + name + ".sha256", staged / "checksum", 4096)
        checksum = re.fullmatch(r"([0-9a-f]{64})[ \t]+enb-head-linux-amd64\.tar\.gz\s*", (staged / "checksum").read_text())
        if not checksum:
            raise ValueError("invalid native checksum file")
        download_asset(base + "/" + name, staged / name, 256 * 1024 * 1024)
        with (staged / name).open("rb") as stream:
            digest = hashlib.sha256()
            while chunk := stream.read(1024 * 1024):
                digest.update(chunk)
            actual = digest.hexdigest()
        if actual != checksum[1]:
            raise ValueError("native archive checksum mismatch")
        # Extract only the executable, never paths, links, units or updater code.
        with tarfile.open(staged / name, "r:gz") as archive:
            binaries = [m for m in archive.getmembers() if m.name == "enb-head"]
            if len(binaries) != 1 or not binaries[0].isreg() or binaries[0].size > 256 * 1024 * 1024:
                raise ValueError("invalid native executable in archive")
            with archive.extractfile(binaries[0]) as src, (staged / "enb-head").open("xb") as dst:
                shutil.copyfileobj(src, dst)
                dst.flush()
                os.fsync(dst.fileno())
        os.chmod(staged / "enb-head", 0o755)
        expected = f'{self.task["target_version"]} ({self.task["target_hash"]})'
        if self.runner([str(staged / "enb-head"), "version"]).strip() != expected:
            raise ValueError("native executable version/hash mismatch")

    def stop(self):
        self.runner(["systemctl", "stop", self.config["service"]])
        state = self.service_state()
        if state.get("MainPID") != "0" or state.get("ActiveState") not in {"inactive", "failed"}:
            raise RuntimeError("native Head still running; refusing live snapshot/restore")

    def up(self):
        self.runner(["systemctl", "start", self.config["service"]])

    def backup_runtime(self, backup):
        shutil.copy2(self.binary, backup / "enb-head")
        shutil.copy2(self.marker, backup / "installed-version")

    def activate_release(self):
        replace_binary(self.state / ("download-" + self.task["id"]) / "enb-head", self.binary)
        self.write_marker(self.task["target_version"])
        self.up()

    def write_marker(self, version):
        temporary = self.marker.with_suffix(".tmp")
        with temporary.open("w") as stream:
            stream.write(version + "\n")
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(temporary, self.marker)

    def restore_runtime(self):
        if self.task.get("backup_complete"):
            replace_binary(self.state / self.task["id"] / "enb-head", self.binary)
            self.write_marker(self.task["old_version"]["version"])
        self.up()

    def wait_health(self, version, version_hash):
        deadline = time.monotonic() + self.config.get("health_timeout", 120)
        while time.monotonic() < deadline:
            try:
                state = self.service_state()
                observed = self.health()
                if (state.get("ActiveState") == "active" and self.process_matches(state)
                        and observed.get("enb_update_ready") and observed.get("version") == version
                        and observed.get("hash") == version_hash):
                    return
            except Exception:
                pass
            time.sleep(2)
        raise RuntimeError("native Head failed readiness/version check")


class UnixServer(socketserver.ThreadingMixIn, socketserver.UnixStreamServer):
    daemon_threads = True
    max_concurrent_requests = 16
    request_timeout = 10

    def __init__(self, server_address, RequestHandlerClass):
        self._slots = threading.BoundedSemaphore(self.max_concurrent_requests)
        super().__init__(server_address, RequestHandlerClass)

    def process_request(self, request, client_address):
        if not self._slots.acquire(blocking=False):
            self.shutdown_request(request)
            return
        try:
            request.settimeout(self.request_timeout)
            super().process_request(request, client_address)
        except Exception:
            self._slots.release()
            raise

    def process_request_thread(self, request, client_address):
        try:
            super().process_request_thread(request, client_address)
        finally:
            self._slots.release()


def serve(updater, path, gid):
    class Handler(http.server.BaseHTTPRequestHandler):
        timeout = 10

        def log_message(self, *_):
            pass

        def do_GET(self):
            try:
                if self.path == "/status":
                    self.respond(200, updater.status())
                elif self.path == "/releases":
                    self.respond(200, updater.releases())
                else:
                    self.respond(404, {"error": "not found"})
            except Exception:
                self.respond(503, {"error": "ENB updater unavailable; inspect host configuration"})

        def do_POST(self):
            try:
                length = int(self.headers.get("Content-Length", "0"))
                if self.path != "/start" or length < 1 or length > 4096:
                    self.respond(400, {"error": "invalid request"})
                    return
                self.connection.settimeout(10)
                body = json.loads(self.rfile.read(length))
                self.respond(202, updater.start(body["version"], body["version_hash"]))
            except ValueError as error:
                self.respond(409, {"error": str(error)})
            except Exception:
                self.respond(409, {"error": "Update rejected: unavailable release, active task or recovery required"})

        def respond(self, code, body):
            data = json.dumps(body).encode()
            self.send_response(code)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

    path = Path(path)
    if path.exists():
        if not path.is_socket():
            raise ValueError("refusing to replace non-socket")
        path.unlink()
    with UnixServer(str(path), Handler) as server:
        os.chown(path, 0, gid)
        os.chmod(path, 0o660)
        updater.recover()
        server.serve_forever()


def container_config():
    project = secure_path(os.environ["ENB_PROJECT_DIR"])
    return {
        "project_dir": str(project), "project_name": os.environ["ENB_PROJECT_NAME"],
        "compose_file": str(project / "docker-compose.yaml"),
        "override_file": str(project / "docker-compose.override.yaml"), "service": "head",
        "data_dir": str(project / "data"), "state_dir": "/var/lib/enb-updater",
        "socket": "/run/enb-updater/control.sock", "socket_gid": 0, "platform": "linux/amd64",
        "health_url": "http://127.0.0.1:28777/api/version", "health_timeout": 180,
        "release_url": "https://raw.githubusercontent.com/NodokaQwQ/EasyNetworkBuilder/master/releases/head-stable.json",
        "local_sqlite_layout_confirmed": True,
    }


def validate_controlled_paths(config):
    paths = [config["project_dir"], config["state_dir"]]
    if config.get("deployment", "docker") == "docker":
        paths.append(config["compose_file"])
        paths.append(str(Path(config["project_dir"]) / ".env"))
        paths.append(config.get("override_file", str(Path(config["project_dir"]) / "enb-update.override.json")))
    else:
        paths.extend([str(Path(config["project_dir"]) / "enb-head"),
                      "/etc/systemd/system/enb-head.service"])
    for value in paths:
        path = secure_path(value)
        for entry in (path, *path.parents):
            if entry.exists():
                info = entry.stat()
                if info.st_uid != 0 or info.st_mode & 0o022:
                    raise ValueError("deployment and state paths must be root-controlled")


def main():
    parser = argparse.ArgumentParser()
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--config")
    source.add_argument("--container", action="store_true")
    source.add_argument("--native-config", action="store_true")
    args = parser.parse_args()
    if os.geteuid() != 0:
        raise ValueError("updater and configuration must be root-controlled")
    os.umask(0o077)
    if args.native_config:
        # systemd DynamicUser moves StateDirectory under /var/lib/private.
        state = Path("/var/lib/enb-head").resolve()
        if state not in {Path("/var/lib/enb-head"), Path("/var/lib/private/enb-head")}:
            raise ValueError("unexpected systemd state directory")
        config = {
            "deployment": "linux", "project_dir": "/opt/enb-head", "service": "enb-head.service",
            "data_dir": str(state / "data"), "state_dir": "/var/lib/enb-native-updater",
            "socket": "/run/enb-updater/control.sock", "socket_gid": grp.getgrnam("enb-updater").gr_gid,
            "platform": "linux/amd64", "health_url": "http://127.0.0.1:28777/api/version",
            "release_url": "https://raw.githubusercontent.com/NodokaQwQ/EasyNetworkBuilder/master/releases/head-stable.json",
            "local_sqlite_layout_confirmed": True,
        }
        atomic_json("/opt/enb-head/enb-native-updater.json", config)
        return
    if args.container:
        config = container_config()
    else:
        config_path = secure_path(args.config)
        stat = config_path.stat()
        if stat.st_uid != 0 or stat.st_mode & 0o022:
            raise ValueError("configuration must be root-controlled")
        config = json.loads(config_path.read_text())
    validate_controlled_paths(config)
    updater = NativeUpdater(config) if config.get("deployment") == "linux" else Updater(config)
    serve(updater, config["socket"], config["socket_gid"])


if __name__ == "__main__":
    main()
