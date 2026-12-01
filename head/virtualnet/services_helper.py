"""Fixed ENB service-console transaction helper. No raw diagnostics on stdout.

This is a web accident guard, not a restriction on the SSH account. Configuration
contents and resolved environment values never leave the host except an explicitly
requested, reauthenticated source preview; no rendered Compose is persisted.
"""
import contextlib
import fcntl
import hashlib
import json
import os
import re
import select
import stat
import subprocess
import sys
import tempfile
import time
import uuid
import urllib.request


def run(args, cwd=None, ok=True):
    limit = 1024 * 1024
    deadline = time.monotonic() + 100
    proc = subprocess.Popen(args, cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    chunks = []
    total = 0
    try:
        fd = proc.stdout.fileno()
        while True:
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                proc.kill()
                proc.wait()
                raise subprocess.TimeoutExpired(args, 100)
            ready, _, _ = select.select([fd], [], [], min(remaining, 1.0))
            if ready:
                data = os.read(fd, 65536)
                if not data:
                    break
                total += len(data)
                if total > limit:
                    proc.kill()
                    proc.wait()
                    raise ValueError("oversized result")
                chunks.append(data)
            elif proc.poll() is not None:
                while True:
                    data = os.read(fd, 65536)
                    if not data:
                        break
                    total += len(data)
                    if total > limit:
                        raise ValueError("oversized result")
                    chunks.append(data)
                break
        remaining = max(0.1, deadline - time.monotonic())
        returncode = proc.wait(timeout=remaining)
    except Exception:
        if proc.poll() is None:
            proc.kill()
            proc.wait()
        raise
    finally:
        if proc.stdout is not None:
            proc.stdout.close()
    stdout = b"".join(chunks)
    if ok and returncode:
        raise ValueError("remote validation/operation failed")
    return subprocess.CompletedProcess(args, returncode, stdout=stdout)


def regular(path):
    # Refuse symlinks at ANY component, including ancestor directories.
    if not os.path.isabs(path) or os.path.normpath(path) != path:
        raise ValueError("absolute canonical path required")
    part = "/"
    for component in path.strip("/").split("/"):
        part = os.path.join(part, component)
        if stat.S_ISLNK(os.lstat(part).st_mode):
            raise ValueError("symlink source is read-only; select its real file")
    if not stat.S_ISREG(os.stat(path).st_mode):
        raise ValueError("regular file required")


def read(path, limit=262144):
    regular(path)
    with open(path, "rb") as f:
        b = f.read(limit + 1)
    if len(b) > limit:
        raise ValueError("file too large")
    return b.decode("utf-8")


def digest(files):
    return hashlib.sha256(json.dumps(files, sort_keys=True, ensure_ascii=False).encode()).hexdigest()


def protected_config(doc, inventory):
    protected = [c for c in inventory if c.get("protected")]
    protected_networks = {n for c in protected for n in (c.get("networks") or {})}
    protected_volumes = {m.get("Name") for c in protected for m in (c.get("mounts") or []) if m.get("Type") == "volume"}
    protected_binds = [m["Source"] for c in protected for m in (c.get("mounts") or []) if m.get("Type") == "bind"]
    banned = ("enb", "easynetworkbuilder", "easytier", "lite-plus", "komari")
    # Existing external resources that belong to other applications are not
    # destroyed by this module (no down/prune/remove-orphans). Shared control
    # resources and namespace joins are always refused in candidates.
    for name, s in doc.get("services", {}).items():
        identity = " ".join([name, s.get("image", ""), s.get("container_name", "")]).lower()
        if any(word in identity for word in banned):
            raise ValueError("protected component")
        if s.get("build") or s.get("privileged") or s.get("pid") or s.get("ipc") == "host" or s.get("uts") == "host" or s.get("cgroup") == "host" or s.get("network_mode") or s.get("devices") or s.get("volumes_from") or s.get("cap_add") or s.get("use_api_socket"):
            raise ValueError("high impact config requires CLI")
        if s.get("extends") or s.get("develop") or s.get("post_start") or s.get("pre_stop") or s.get("profiles") or s.get("secrets") or s.get("configs"):
            raise ValueError("external config/hooks require CLI")
        for v in s.get("volumes", []):
            if not isinstance(v, dict):
                raise ValueError("normalized volume expected")
            source = v.get("source", "")
            if v.get("type") == "bind":
                source = os.path.realpath(source)
                if source == "/" or any(source == x or source.startswith(x + "/") for x in ("/etc", "/proc", "/sys", "/dev", "/run", "/var/run", "/var/lib/docker")) or "docker.sock" in source or "/enb/" in source:
                    raise ValueError("sensitive mount")
                if any(source == x or source.startswith(x + "/") or x.startswith(source + "/") for x in protected_binds):
                    raise ValueError("shared protected storage")
            elif v.get("type") == "volume":
                volume = doc.get("volumes", {}).get(source, {})
                if volume.get("name", source) in protected_volumes or volume.get("driver_opts"):
                    raise ValueError("protected or host-backed volume")
        for n in s.get("networks", {}):
            network = doc.get("networks", {}).get(n, {})
            if network.get("name", n) in protected_networks:
                raise ValueError("shared control network is read-only")
    # Implicit default network is included in normalized Compose output.
    if not doc.get("services") or doc.get("include") or doc.get("secrets") or doc.get("configs"):
        raise ValueError("empty/external project")


def compose_args(t, replacements=None):
    a = ["docker", "compose", "--project-directory", t["directory"], "-p", t["name"]]
    for f in (t.get("env_files") or []):
        a += ["--env-file", (replacements or {}).get(f, f)]
    for f in t["files"]:
        a += ["-f", (replacements or {}).get(f, f)]
    return a


def validate_compose(t, paths, inventory):
    args = compose_args(t, paths)
    doc = json.loads(run(args + ["config", "--format", "json"], t["directory"]).stdout)
    protected_config(doc, inventory)
    return args


def resolved_context(t):
    # Hash only, never return rendered env values. Detect externally changed
    # env_file / secret / configuration inputs that Compose actually resolves.
    return hashlib.sha256(run(compose_args(t) + ["config", "--format", "json"], t["directory"]).stdout).hexdigest()


@contextlib.contextmanager
def staged(files):
    paths = {}
    try:
        for f in files:
            # Never use .conf: Nginx conf.d/*.conf must not accidentally load
            # the temporary candidate as an extra site alongside the bind mount.
            fd, tmp = tempfile.mkstemp(prefix=".enb-candidate-", suffix=".tmp", dir=os.path.dirname(f["path"]))
            paths[f["path"]] = tmp
            with os.fdopen(fd, "w", encoding="utf-8") as out:
                out.write(f["content"])
        yield paths
    finally:
        for tmp in paths.values():
            try:
                os.unlink(tmp)
            except FileNotFoundError:
                pass


def write_atomic(path, content):
    regular(path)
    st = os.stat(path)
    fd, tmp = tempfile.mkstemp(prefix=".enb-write-", dir=os.path.dirname(path))
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as out:
            out.write(content)
            out.flush()
            os.fsync(out.fileno())
            os.fchmod(out.fileno(), stat.S_IMODE(st.st_mode))
            os.fchown(out.fileno(), st.st_uid, st.st_gid)
        os.replace(tmp, path)
    finally:
        if os.path.exists(tmp):
            os.unlink(tmp)


def verify_nginx(content, policy):
    # Refuse files carrying the panel's configured domains and obvious control
    # upstreams. Ambiguous/shared/global files stay CLI-only in this first version.
    lower = content.lower()
    if any(s in lower for s in ("enb", "easytier", "lite-plus", "komari", "load_module", "lua_", "perl", "js_import")) or re.search(r"(^|[\s;{])include\s+", lower):
        raise ValueError("control/global Nginx configuration")
    for d in (policy.get("protected_domains") or []):
        if d.lower() in lower:
            raise ValueError("panel entry site is protected")


def nginx_command(t, args):
    if t["kind"] == "nginx-container":
        return ["docker", "exec", t["container_id"], "nginx"] + args
    return ["nginx"] + args


def nginx_validate(t, old, new):
    # Validate in a private mount namespace, binding ONLY the candidate site
    # over its real path. The live host configuration is never temporarily edited.
    # Container Nginx needs host-mapped source + path translation; until verified
    # this adapter deliberately stays read-only instead of validating wrong files.
    if t["kind"] == "nginx-container":
        raise ValueError("container Nginx configuration is inventory-only until namespace validation is verified")
    with staged(new) as paths:
        args = ["unshare", "--mount", "--propagation", "private", "sh", "-c",
                'mount --bind "$1" "$2" && exec nginx -t', "enb", paths[old[0]["path"]], old[0]["path"]]
        run(args)


def verify_nginx_mount(t):
    if t["kind"] != "nginx-container":
        return
    info = json.loads(run(["docker", "inspect", t["container_id"]]).stdout)[0]
    destination = t["container_config_path"]
    matches = []
    for m in info.get("Mounts", []):
        d = m["Destination"].rstrip("/")
        if m["Type"] == "bind" and (destination == d or destination.startswith(d + "/")):
            source = m["Source"] + destination[len(d):]
            matches.append((len(d), os.path.normpath(source)))
    if not matches or max(matches)[1] != t["files"][0]:
        raise ValueError("site file is not a verified bind mount")


def health(t):
    if not t.get("health_url"):
        return
    # Run from the target host. This URL is explicitly selected by a
    # reauthenticated host administrator, not an untrusted remote response.
    request = urllib.request.Request(t["health_url"], method="GET")
    with urllib.request.urlopen(request, timeout=10) as response:
        if not 200 <= response.status < 400:
            raise ValueError("application health check failed")


def main():
    q = json.load(sys.stdin)
    t, action = q["target"], q["action"]
    directory = t["directory"]
    # Canonical path policy is intentionally more conservative than CLI.
    if os.path.realpath(directory) != directory or not os.path.isdir(directory):
        raise ValueError("working directory changed")
    lockpath = os.path.join(directory, ".enb-services.lock")
    fd = os.open(lockpath, os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        verify_nginx_mount(t)
        files = [{"path": p, "content": read(p)} for p in t["files"]]
        # Hash env context without returning its secrets to the browser.
        context = [{"path": p, "content": read(p)} for p in (t.get("env_files") or [])]
        default_env = os.path.join(directory, ".env")
        if t["kind"] == "compose" and not t.get("env_files") and os.path.exists(default_env):
            context.append({"path": default_env, "content": read(default_env)})
        if sum(len(f["content"]) for f in files + context) > 262144:
            raise ValueError("configuration too large")
        resolved = resolved_context(t) if t["kind"] == "compose" else ""
        version = digest(files + context + [{"resolved": resolved}])
        result = {"files": files, "digest": version, "warnings": []}
        if action == "read":
            if t["kind"] == "compose":
                validate_compose(t, {}, q["inventory"])
            else:
                verify_nginx(files[0]["content"], q["policy"])
            print(json.dumps(result))
            return
        if action == "backup-read":
            bid = q["backup"]
            if not re.fullmatch(r"[a-f0-9]{32}", bid):
                raise ValueError("invalid backup")
            saved = json.loads(read(os.path.join(directory, ".enb-service-backups", bid + ".json"), limit=1024 * 1024))
            if saved["target"] != t["id"]:
                raise ValueError("wrong backup target")
            result["files"] = saved["files"]
            print(json.dumps(result))
            return
        if q["digest"] != version:
            raise ValueError("source changed; reload")
        candidates = q.get("files") or files
        if [f["path"] for f in candidates] != t["files"]:
            raise ValueError("candidate file list changed")
        if t["kind"] == "compose":
            validate_compose(t, {}, q["inventory"])
            with staged(candidates) as paths:
                validate_compose(t, paths, q["inventory"])
        else:
            verify_nginx(files[0]["content"], q["policy"])
            verify_nginx(candidates[0]["content"], q["policy"])
            nginx_validate(t, files, candidates)
            health(t)  # Verify the baseline before touching the live site.
        result["files"] = candidates
        result["warnings"] = ["Containers may be recreated; persistent application data is not rolled back."] if t["kind"] == "compose" else ["Nginx will reload after validation; only the selected site file is replaced."]
        if action == "validate":
            print(json.dumps(result))
            return
        if action not in ("apply", "start", "stop", "restart", "logs"):
            raise ValueError("unsupported operation")
        if t["kind"] != "compose" and action != "apply":
            raise ValueError("unsupported Nginx lifecycle operation")
        if action != "apply":
            args = compose_args(t)
            if action == "logs":
                # Logs may contain secrets: returned on explicit request, not saved.
                output = run(args + ["logs", "--no-color", "--tail", "100"], directory).stdout.decode("utf-8", "replace")
                result["files"] = []
                result["warnings"] = [output]
            else:
                run(args + [action], directory)
                if action in ("start", "restart"):
                    state = run(args + ["ps", "--all", "--format", "json"], directory).stdout.decode()
                    try:
                        records = json.loads(state)
                        if isinstance(records, dict):
                            records = [records]
                    except json.JSONDecodeError:
                        records = [json.loads(line) for line in state.splitlines() if line.strip()]
                    if not records or any(r.get("State") != "running" or r.get("Health") == "unhealthy" for r in records):
                        raise ValueError("service state is not healthy after lifecycle operation")
                    health(t)
                result["files"] = []
            print(json.dumps(result))
            return
        # Pull before replacing sources, but never build arbitrary local Dockerfiles.
        if t["kind"] == "compose":
            with staged(candidates) as paths:
                run(compose_args(t, paths) + ["pull"], directory)
        backupdir = os.path.join(directory, ".enb-service-backups")
        if not os.path.exists(backupdir):
            os.mkdir(backupdir, 0o700)
        if os.path.islink(backupdir) or stat.S_IMODE(os.stat(backupdir).st_mode) != 0o700:
            raise ValueError("unsafe backup directory")
        bid = uuid.uuid4().hex
        with open(os.path.join(backupdir, bid + ".json"), "x", encoding="utf-8") as out:
            os.chmod(out.name, 0o600)
            json.dump({"target": t["id"], "files": files}, out)
            out.flush()
            os.fsync(out.fileno())
        # Recheck immediately before first write; a CLI editor may bypass our lock.
        fresh_context = [{"path": f["path"], "content": read(f["path"])} for f in context]
        fresh_resolved = resolved_context(t) if t["kind"] == "compose" else ""
        if digest([{"path": p, "content": read(p)} for p in t["files"]] + fresh_context + [{"resolved": fresh_resolved}]) != version:
            raise ValueError("source changed during preflight")
        try:
            for f in candidates:
                write_atomic(f["path"], f["content"])
            if t["kind"] == "compose":
                run(compose_args(t) + ["up", "-d", "--no-build", "--wait", "--wait-timeout", "60"], directory)
            else:
                run(nginx_command(t, ["-t"]))
                run(nginx_command(t, ["-s", "reload"]))
            health(t)
        except Exception:
            # Restore configuration only. Do NOT down/delete volumes or pretend
            # restoring files restores database data / a partially recreated app.
            for f in files:
                write_atomic(f["path"], f["content"])
            if t["kind"] != "compose":
                run(nginx_command(t, ["-t"]), ok=False)
                run(nginx_command(t, ["-s", "reload"]), ok=False)
            print(json.dumps({"digest": version, "files": [], "failed": True, "backup_id": bid, "warnings": ["Apply failed; configuration restored. Inspect running services manually."]}))
            return
        print(json.dumps({"digest": version, "backup_id": bid, "files": [], "warnings": ["Applied; configuration backup retained on host."]}))


if __name__ == "__main__":
    try:
        main()
    except Exception:
        # Never expose config snippets, env, command output or Python tracebacks.
        sys.exit(1)
