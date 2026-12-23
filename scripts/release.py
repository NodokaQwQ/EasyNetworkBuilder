#!/usr/bin/env python3
"""Prepare, build, push and record ENB releases. No implicit push/deploy."""
import argparse
import hashlib
from datetime import datetime, timezone
import json
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
REPO = "docker.io/nodokaqwq/enb"
VERSION = re.compile(r"^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$")
DIGEST = re.compile(r"^sha256:[0-9a-f]{64}$")
HASH = re.compile(r"^[A-Za-z0-9._-]{7,100}$")
NODE_LINE = "lite"  # The Dockerfile still builds the GPL Lite-Plus-derived node/.
NODE_LICENSES = {"lite": "GPL-3.0", "mit": "MIT"}
EASYTIER = "easytier/easytier@sha256:387f48e84d4ef0896ef4c1d9be03876535a59f0ebdf8251adf581ea39b950f20"


def command(args):
    return subprocess.check_output(args, cwd=ROOT, text=True).strip()


def version_tuple(value):
    if not isinstance(value, str) or not VERSION.fullmatch(value):
        raise ValueError("version must be numeric MAJOR.MINOR.PATCH")
    parts = tuple(map(int, value.split(".")))
    if max(parts) > 2**32 - 1:
        raise ValueError("version component too large")
    return parts


def load(component):
    path = ROOT / "releases" / f"{component}-stable.json"
    return path, json.loads(path.read_text())


def validate(catalog, component):
    if catalog.get("schema") != 1 or catalog.get("component") != component or not isinstance(catalog.get("releases"), list):
        raise ValueError("invalid release catalog")
    seen = set()
    for index, release in enumerate(catalog["releases"]):
        if not isinstance(release.get("prerelease", False), bool):
            raise ValueError("prerelease must be a boolean")
        if not isinstance(release.get("deprecated", False), bool):
            raise ValueError("deprecated must be a boolean")
        line = release.get("line", "")
        license_name = release.get("license", "")
        if line not in ("", *NODE_LICENSES):
            raise ValueError("line must be mit or lite")
        if license_name not in ("", *NODE_LICENSES.values()):
            raise ValueError("license must be MIT or GPL-3.0")
        if line and license_name != NODE_LICENSES[line]:
            raise ValueError("line and license do not match")
        if "installable" in release and not isinstance(release["installable"], bool):
            raise ValueError("installable must be a boolean")
        if release.get("installable") and (release.get("deprecated") or line == "lite"):
            raise ValueError("deprecated or Lite releases cannot be installable")
        if "source_tag" in release and release["source_tag"] != f"{component}-v{release['version']}":
            raise ValueError("source_tag must match the component and version")
        if release.get("prerelease") and (index == 0 or component != "head"):
            raise ValueError("Head previews cannot be the default installation")
        version_tuple(release["version"])
        key = (release["version"], release["platform"])
        if key in seen:
            raise ValueError("duplicate version/platform")
        seen.add(key)
        if (release["platform"] != "linux/amd64" or release["channel"] != "stable"
                or not HASH.fullmatch(release["hash"])
                or not release["image"].startswith(REPO + "@")
                or not DIGEST.fullmatch(release["image"].split("@", 1)[1])
                or release["rollback"] != ("restore-data-v1" if component == "head" else "restore-nodemgt-v1")
                or not release["from_versions"] or not all(isinstance(v, str) and 0 < len(v) <= 100 for v in release["from_versions"])):
            raise ValueError("invalid release metadata")
        datetime.fromisoformat(release["published_at"].replace("Z", "+00:00"))
        if component == "node":
            version_tuple(release["min_head"])


def write(path, data):
    temporary = path.with_suffix(".tmp")
    temporary.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n")
    temporary.replace(path)


def node_metadata(version):
    return {"deprecated": False, "line": NODE_LINE, "license": NODE_LICENSES[NODE_LINE],
            "installable": NODE_LINE != "lite", "source_tag": f"node-v{version}"}


def inspect_local_image(tag, component, version, revision):
    image, = json.loads(command(["docker", "image", "inspect", tag]))
    if (image["Os"], image["Architecture"]) != ("linux", "amd64") or not DIGEST.fullmatch(image["Id"]):
        raise ValueError("expected a linux/amd64 image with a sha256 image ID")
    labels = image["Config"].get("Labels") or {}
    expected = {"org.opencontainers.image.version": version,
                "org.opencontainers.image.revision": revision,
                "org.opencontainers.image.source": "https://github.com/NodokaQwQ/EasyNetworkBuilder",
                "io.enb.component": component}
    if component == "node":
        meta = node_metadata(version)
        expected.update({"org.opencontainers.image.licenses": meta["license"],
                         "io.enb.line": meta["line"], "io.enb.source_tag": meta["source_tag"]})
    if any(labels.get(key) != value for key, value in expected.items()):
        raise ValueError("local image labels do not match the requested release metadata")
    return expected, image["Id"]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="action", required=True)
    sub.add_parser("validate")
    for action in ("build", "push", "record"):
        item = sub.add_parser(action)
        item.add_argument("component", choices=["head", "node"])
        item.add_argument("--hash", help="Exact build identifier; build requires clean Git unless explicitly overridden")
        if action == "build":
            item.add_argument("--allow-dirty", action="store_true")
        if action == "record":
            item.add_argument("--digest", help="Remote OCI index digest; required unless --local is used")
            item.add_argument("--local", action="store_true", help="Record a local Node candidate without changing the stable feed")
            item.add_argument("--output", type=Path, help="New file outside the repository for --local")
            item.add_argument("--from-version", action="append", required=True)
            item.add_argument("--notes", type=Path, required=True)
            item.add_argument("--preview", action="store_true", help="Offer a Head preview without changing the default installer version")
            item.add_argument("--min-head", help="Required for Node")
            item.add_argument("--verified", action="store_true", help="Operator attests image, migrations and rollback have passed isolated acceptance")
    args = parser.parse_args()
    versions = json.loads((ROOT / "releases/versions.json").read_text())
    for component in ("head", "node"):
        version_tuple(versions[component])
        validate(load(component)[1], component)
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
        dockerfile = "Dockerfile" if args.component == "head" else "Node.Dockerfile"
        cmd = ["docker", "buildx", "build", "--platform", "linux/amd64", "--load", "-f", f"deploy/easytier/{dockerfile}",
               "--build-arg", f"ENB_VERSION={version}", "--build-arg", f"ENB_REVISION={revision}", "-t", tag]
        if args.component == "head":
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
        if not args.hash or not HASH.fullmatch(args.hash):
            raise ValueError("record requires an exact build hash")
        if args.component == "node":
            version_tuple(args.min_head)
            if args.preview or any(not v.strip() or len(v) > 100 for v in args.from_version):
                raise ValueError("Node requires explicit source versions and does not support --preview")
        if args.local:
            if args.component != "node" or args.digest is not None or not args.output:
                raise ValueError("local Node record requires --output and does not accept --digest")
            if args.output.resolve().is_relative_to(ROOT):
                raise ValueError("local output must be outside the repository")
            labels, image_id = inspect_local_image(tag, args.component, version, args.hash)
            candidate = {"schema": 1, "component": "node", "version": version, **node_metadata(version),
                         "hash": args.hash, "tag": tag, "local_image_id": image_id,
                         "labels": labels, "platform": "linux/amd64", "from_versions": args.from_version,
                         "min_head": args.min_head, "notes": args.notes.read_text(), "verified": args.verified,
                         "push": False, "recorded_at": datetime.now(timezone.utc).isoformat().replace("+00:00", "Z")}
            with args.output.open("x") as output:
                output.write(json.dumps(candidate, ensure_ascii=False, indent=2) + "\n")
            print(f"Recorded local candidate {args.output}; stable feed unchanged and nothing pushed.")
            return
        if args.output or not args.verified or not args.digest or not DIGEST.fullmatch(args.digest):
            raise ValueError("remote record requires --verified and an immutable --digest; --output is local only")
        if args.component == "node" and not node_metadata(version)["installable"]:
            raise ValueError("cannot make a non-installable Node line the default stable release")
        path, catalog = load(args.component)
        if any(version_tuple(r["version"]) >= version_tuple(version) for r in catalog["releases"]):
            raise ValueError("bump versions.json first; released versions cannot be overwritten")
        # Require the immutable version tag to resolve to the supplied digest.
        raw_bytes = subprocess.check_output(["docker", "buildx", "imagetools", "inspect", "--raw", tag], cwd=ROOT)
        if "sha256:" + hashlib.sha256(raw_bytes).hexdigest() != args.digest:
            raise ValueError("remote version tag does not match supplied digest")
        release = {"version": version, "hash": args.hash, "image": REPO + "@" + args.digest,
                   "platform": "linux/amd64", "channel": "stable",
                   "rollback": "restore-data-v1" if args.component == "head" else "restore-nodemgt-v1",
                   "from_versions": args.from_version, "published_at": datetime.now(timezone.utc).isoformat().replace("+00:00", "Z"),
                   "notes": args.notes.read_text()}
        if args.component == "node":
            release["min_head"] = args.min_head
            release.update(node_metadata(version))
        # Existing installers use the first item. Updaters sort compatible versions themselves.
        if args.preview:
            release["prerelease"] = True
        catalog["releases"].insert(1 if args.preview else 0, release)
        validate(catalog, args.component)
        write(path, catalog)
        print(f"Recorded {path.relative_to(ROOT)}. Review and commit/push the catalog to publish discovery. No Git push performed.")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, KeyError, OSError, subprocess.CalledProcessError) as error:
        sys.exit(str(error))
