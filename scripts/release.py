#!/usr/bin/env python3
"""Prepare, build, push and record ENB releases. No implicit push/deploy."""
import argparse
import hashlib
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parents[1]
REPO = "docker.io/nodokaqwq/enb"
NODE_REPO = "docker.io/nodokaqwq/enb-node"
LOCAL_COMPONENTS = ("head",)
CATALOG_COMPONENTS = ("head", "node")
VERSION = re.compile(r"^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:\.(0|[1-9][0-9]*))?$")
DIGEST = re.compile(r"^sha256:[0-9a-f]{64}$")
HASH = re.compile(r"^[A-Za-z0-9._-]{7,100}$")
EASYTIER = "easytier/easytier@sha256:387f48e84d4ef0896ef4c1d9be03876535a59f0ebdf8251adf581ea39b950f20"


def command(args):
    return subprocess.check_output(args, cwd=ROOT, text=True).strip()


def version_tuple(value):
    if not isinstance(value, str) or not VERSION.fullmatch(value):
        raise ValueError("version must be numeric MAJOR.MINOR.PATCH")
    parts = tuple(map(int, value.split(".")))
    if max(parts) > 2**32 - 1:
        raise ValueError("version component too large")
    return parts + (0,) * (4 - len(parts))


def load(component):
    path = ROOT / "releases" / f"{component}-stable.json"
    return path, json.loads(path.read_text())


def validate(catalog, component):
    if (not isinstance(catalog, dict) or catalog.get("schema") != 1
            or catalog.get("component") != component or not isinstance(catalog.get("releases"), list)
            or not catalog["releases"]):
        raise ValueError("invalid release catalog")
    seen = set()
    for index, release in enumerate(catalog["releases"]):
        if not isinstance(release, dict):
            raise ValueError("release entries must be objects")
        if not isinstance(release.get("prerelease", False), bool):
            raise ValueError("prerelease must be a boolean")
        if not isinstance(release.get("deprecated", False), bool):
            raise ValueError("deprecated must be a boolean")
        version = release.get("version")
        version_tuple(version)
        line = release.get("line", "")
        license_name = release.get("license", "")
        if component == "head" and any(release.get(field) not in (None, "", False)
                                       for field in ("line", "license", "installable", "source_tag", "min_head")):
            raise ValueError("Head catalog cannot contain standalone Node metadata")
        if component == "node":
            if line != "gpl" or license_name != "GPL-3.0":
                raise ValueError("Node catalog requires the GPLv3 release line")
            if release.get("prerelease"):
                raise ValueError("Node stable catalog cannot contain previews")
            if release.get("source_tag") != f"node-v{release.get('version')}":
                raise ValueError("Node source_tag must match the component and version")
            if "min_head" not in release:
                raise ValueError("Node catalog requires min_head")
            version_tuple(release["min_head"])
        if "installable" in release and not isinstance(release["installable"], bool):
            raise ValueError("installable must be a boolean")
        if component == "node" and "installable" not in release:
            raise ValueError("Node catalog requires installable metadata")
        if release.get("installable") and release.get("deprecated"):
            raise ValueError("deprecated releases cannot be installable")
        if release.get("source_tag") and release["source_tag"] != f"{component}-v{release['version']}":
            raise ValueError("source_tag must match the component and version")
        if release.get("prerelease") and (index == 0 or component != "head"):
            raise ValueError("Head previews cannot be the default installation")
        platform = release.get("platform")
        key = (version, platform)
        if key in seen:
            raise ValueError("duplicate version/platform")
        seen.add(key)
        repository = REPO if component == "head" else NODE_REPO
        from_versions = release.get("from_versions")
        image = release.get("image", "")
        if (platform != "linux/amd64" or release.get("channel") != "stable"
                or not HASH.fullmatch(release.get("hash", ""))
                or image.count("@") != 1
                or not image.startswith(repository + "@")
                or not DIGEST.fullmatch(image.split("@", 1)[1])
                or release.get("rollback") != ("restore-data-v1" if component == "head" else "restore-nodemgt-v1")
                or not isinstance(from_versions, list)
                or not from_versions
                or not all(isinstance(v, str) and 0 < len(v) <= 100 and not any(c in v for c in "\r\n\x00") for v in from_versions)):
            raise ValueError("invalid release metadata")
        published_text = release.get("published_at")
        if not isinstance(published_text, str):
            raise ValueError("published_at must be an RFC3339 string")
        published_at = datetime.fromisoformat(published_text.replace("Z", "+00:00"))
        if published_at.tzinfo is None or published_at.utcoffset() is None:
            raise ValueError("published_at must include a timezone")

    default = catalog["releases"][0]
    if default.get("prerelease") or default.get("deprecated") or default.get("installable") is False:
        raise ValueError("catalog default must be an active stable release")
    default_version = version_tuple(default["version"])
    if any(not release.get("prerelease") and version_tuple(release["version"]) > default_version
           for release in catalog["releases"]):
        raise ValueError("catalog default must be the newest stable release")


def validate_versions(versions, catalogs):
    if not isinstance(versions, dict) or any(component not in versions for component in CATALOG_COMPONENTS):
        raise ValueError("versions.json must contain Head and Node version cursors")
    for component in CATALOG_COMPONENTS:
        candidate = version_tuple(versions[component])
        published = [version_tuple(release["version"]) for release in catalogs[component]["releases"]]
        # Node's release cursor belongs to its standalone repository. The main
        # repository may receive new Node catalog entries independently.
        if component == "head" and candidate <= max(published):
            raise ValueError(f"{component} versions.json must be newer than every published release")


def validate_layout(versions, catalogs):
    source = (ROOT / "head/backend/utils/version.go").read_text()
    match = re.search(r'CurrentVersion\s*=\s*"([^"]+)"', source)
    if not match or match[1] != versions["head"]:
        raise ValueError("Head source version must match versions.json.head")
    dockerfile = (ROOT / "deploy/easytier/Dockerfile").read_text()
    match = re.search(r'^ARG ENB_VERSION=([^\s]+)', dockerfile, re.MULTILINE)
    if not match or match[1] != versions["head"]:
        raise ValueError("Head Dockerfile default must match versions.json.head")
    compose = (ROOT / "docker-compose.yaml").read_text()
    match = re.search(r'\$\{ENB_HEAD_IMAGE:-([^}]+)\}', compose)
    if not match or match[1] != catalogs["head"]["releases"][0]["image"]:
        raise ValueError("Compose fallback image must match the default stable Head")


def write(path, data):
    # Unique exclusive sibling: concurrent invocations cannot share a temp file,
    # and a stale/symlink .tmp can never redirect the catalog write.
    temporary = None
    try:
        with tempfile.NamedTemporaryFile(mode="w", dir=path.parent, prefix="." + path.name + ".",
                                         suffix=".tmp", delete=False) as stream:
            temporary = Path(stream.name)
            json.dump(data, stream, ensure_ascii=False, indent=2)
            stream.write("\n")
            stream.flush()
            os.fsync(stream.fileno())
        temporary.replace(path)
    finally:
        if temporary is not None:
            temporary.unlink(missing_ok=True)


def inspect_local_image(tag, component, version, revision):
    image, = json.loads(command(["docker", "image", "inspect", tag]))
    if (image["Os"], image["Architecture"]) != ("linux", "amd64") or not DIGEST.fullmatch(image["Id"]):
        raise ValueError("expected a linux/amd64 image with a sha256 image ID")
    labels = image["Config"].get("Labels") or {}
    expected = {"org.opencontainers.image.version": version,
                "org.opencontainers.image.revision": revision,
                "org.opencontainers.image.source": "https://github.com/NodokaQwQ/EasyNetworkBuilder",
                "io.enb.component": component}
    if any(labels.get(key) != value for key, value in expected.items()):
        raise ValueError("local image labels do not match the requested release metadata")
    return expected, image["Id"]


def verify_native_assets(version, revision):
    # A draft Release is not downloadable through this public URL. Verify the
    # public native identity before making a target discoverable to installers.
    name = "enb-head-linux-amd64.tar.gz"
    base = f"https://github.com/NodokaQwQ/EasyNetworkBuilder/releases/download/head-v{version}"
    with tempfile.TemporaryDirectory(prefix="enb-release-") as temporary:
        root = Path(temporary)
        for asset in (name, name + ".sha256"):
            subprocess.run(["curl", "--proto", "=https", "--proto-redir", "=https", "-fsSL",
                            "--max-time", "180", "--max-filesize", str(256 * 1024 * 1024),
                            base + "/" + asset, "-o", str(root / asset)], check=True)
        checksum = re.fullmatch(r"([0-9a-f]{64})[ \t]+enb-head-linux-amd64\.tar\.gz\s*",
                                (root / (name + ".sha256")).read_text())
        with (root / name).open("rb") as stream:
            hasher = hashlib.sha256()
            while chunk := stream.read(1024 * 1024):
                hasher.update(chunk)
            digest = hasher.hexdigest()
        if not checksum or digest != checksum[1]:
            raise ValueError("public native archive checksum mismatch")
        required = {"enb-head", "enb-head.service", "enb-updater.py", "enb-native-updater.service"}
        with tarfile.open(root / name, "r:gz") as archive:
            members = archive.getmembers()
            for required_name in required:
                matches = [m for m in members if m.name == required_name]
                if len(matches) != 1 or not matches[0].isreg() or matches[0].size > 256 * 1024 * 1024:
                    raise ValueError("public native archive is missing a unique regular payload")
            binary = root / "enb-head"
            with archive.extractfile("enb-head") as source, binary.open("xb") as destination:
                while chunk := source.read(1024 * 1024):
                    destination.write(chunk)
        binary.chmod(0o755)
        actual = subprocess.check_output([str(binary), "version"], cwd=root, text=True, timeout=15).strip()
        if actual != f"{version} ({revision})":
            raise ValueError("public native executable version/hash does not match the Docker release")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="action", required=True)
    sub.add_parser("validate")
    for action in ("build", "push", "record"):
        item = sub.add_parser(action)
        item.add_argument("component", choices=LOCAL_COMPONENTS)
        item.add_argument("--hash", help="Exact build identifier; build requires clean Git unless explicitly overridden")
        if action == "build":
            item.add_argument("--allow-dirty", action="store_true")
        if action == "record":
            item.add_argument("--digest", help="Remote OCI index digest")
            item.add_argument("--from-version", action="append", required=True)
            item.add_argument("--notes", type=Path, required=True)
            item.add_argument("--preview", action="store_true", help="Offer a Head preview without changing the default installer version")
            item.add_argument("--verified", action="store_true", help="Operator attests image, migrations and rollback have passed isolated acceptance")
            item.add_argument("--withdraw-version", action="append", default=[],
                              help="Withdraw an old discoverable Head target after replacement acceptance; never removes it from the new source allowlist")
    args = parser.parse_args()
    versions = json.loads((ROOT / "releases/versions.json").read_text())
    catalogs = {}
    for component in CATALOG_COMPONENTS:
        catalogs[component] = load(component)[1]
        validate(catalogs[component], component)
    validate_versions(versions, catalogs)
    validate_layout(versions, catalogs)
    head_max = max(version_tuple(release["version"]) for release in catalogs["head"]["releases"])
    for release in catalogs["node"]["releases"]:
        if version_tuple(release["min_head"]) > head_max:
            raise ValueError("Node min_head cannot require a future Head release")
    if args.action == "validate":
        print("ENB release catalogs valid")
        return
    version = versions[args.component]
    tag = f"{REPO}:{args.component}-v{version}"
    if args.action == "build":
        dirty = bool(command(["git", "status", "--porcelain"]))
        if dirty and not args.allow_dirty:
            raise ValueError("working tree is dirty; commit/review first (or explicit --allow-dirty with --hash for tests)")
        revision = args.hash or command(["git", "rev-parse", "HEAD"])
        if dirty and not args.hash:
            raise ValueError("dirty test builds require an explicit non-release --hash")
        if not HASH.fullmatch(revision):
            raise ValueError("invalid build hash")
        cmd = ["docker", "buildx", "build", "--platform", "linux/amd64", "--load", "-f", "deploy/easytier/Dockerfile",
               "--build-arg", f"ENB_VERSION={version}", "--build-arg", f"ENB_REVISION={revision}", "-t", tag]
        cmd += ["--build-arg", f"EASYTIER_IMAGE={EASYTIER}"]
        subprocess.run(cmd + ["."], cwd=ROOT, check=True)
        print(f"Built {tag}; hash={revision}. Not pushed, not added to feed.")
    elif args.action == "push":
        # A separate explicit action. Never move latest or publish a feed here.
        if command(["git", "status", "--porcelain"]):
            raise ValueError("refusing release push from a dirty working tree")
        _, catalog = load(args.component)
        if any(r["version"] == version for r in catalog["releases"]):
            raise ValueError("version already published; bump versions.json")
        inspect_local_image(tag, args.component, version, command(["git", "rev-parse", "HEAD"]))
        # Fail closed on registry/network errors. Only a definite absent tag
        # permits publishing, otherwise an existing release could be overwritten.
        check = subprocess.run(["docker", "buildx", "imagetools", "inspect", tag], cwd=ROOT, capture_output=True, text=True)
        if check.returncode == 0:
            raise ValueError("remote version tag already exists; do not overwrite")
        if "manifest unknown" not in check.stderr.lower() and "not found" not in check.stderr.lower():
            raise ValueError("could not establish remote tag absence; inspect registry access")
        subprocess.run(["docker", "push", tag], cwd=ROOT, check=True)
        subprocess.run(["docker", "buildx", "imagetools", "inspect", tag], cwd=ROOT, check=True)
        print("Copy the verified remote digest into record after acceptance. latest unchanged.")
    elif args.action == "record":
        if not args.hash or not re.fullmatch(r"[0-9a-f]{40}", args.hash):
            raise ValueError("Head record requires the full 40-character source commit hash")
        if command(["git", "rev-parse", f"head-v{version}^{{commit}}"]) != args.hash:
            raise ValueError("Head release tag must point directly to the recorded source commit")
        if not args.verified or not args.digest or not DIGEST.fullmatch(args.digest):
            raise ValueError("remote record requires --verified and an immutable --digest")
        path, catalog = load(args.component)
        if any(version_tuple(r["version"]) >= version_tuple(version) for r in catalog["releases"]):
            raise ValueError("bump versions.json first; released versions cannot be overwritten")
        withdrawn = set(args.withdraw_version)
        known = {r["version"] for r in catalog["releases"]}
        if withdrawn - known or not withdrawn.issubset(set(args.from_version)):
            raise ValueError("withdrawn targets must exist and be accepted upgrade sources for the replacement")
        if args.preview and withdrawn:
            raise ValueError("a preview cannot withdraw stable upgrade targets")
        # The updater compares /api/version with the release hash. Verify the
        # image that was built and pushed carries the exact same identity.
        inspect_local_image(tag, args.component, version, args.hash)
        # Require the immutable version tag to resolve to the supplied digest.
        raw_bytes = subprocess.check_output(["docker", "buildx", "imagetools", "inspect", "--raw", tag], cwd=ROOT)
        if "sha256:" + hashlib.sha256(raw_bytes).hexdigest() != args.digest:
            raise ValueError("remote version tag does not match supplied digest")
        verify_native_assets(version, args.hash)
        release = {"version": version, "hash": args.hash, "image": REPO + "@" + args.digest,
                   "platform": "linux/amd64", "channel": "stable", "rollback": "restore-data-v1",
                   "from_versions": args.from_version, "published_at": datetime.now(timezone.utc).isoformat().replace("+00:00", "Z"),
                   "notes": args.notes.read_text()}
        # Existing installers use the first item. Updaters sort compatible versions themselves.
        if args.preview:
            release["prerelease"] = True
        catalog["releases"] = [r for r in catalog["releases"] if r["version"] not in withdrawn]
        catalog["releases"].insert(1 if args.preview else 0, release)
        validate(catalog, args.component)
        write(path, catalog)
        print(f"Recorded {path.relative_to(ROOT)}. Before validate/commit, advance the Head cursor and source/Dockerfile defaults together, and sync Compose to the default stable digest. No Git push performed.")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, KeyError, OSError, subprocess.CalledProcessError) as error:
        sys.exit(str(error))
