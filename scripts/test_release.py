import copy
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("release", Path(__file__).with_name("release.py"))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class CatalogTests(unittest.TestCase):
    def setUp(self):
        self.release = {"version": "0.0.1", "hash": "abcdef123", "image": module.REPO + "@sha256:" + "a" * 64,
                        "platform": "linux/amd64", "channel": "stable", "rollback": "restore-nodemgt-v1",
                        "from_versions": ["0.2.1-enb-test"], "min_head": "0.0.1", "notes": "test",
                        "published_at": "2026-11-27T00:00:00Z"}

    def test_repo_catalogs_validate(self):
        for component in ("head", "node"):
            module.validate(module.load(component)[1], component)

    def test_reject_invalid_metadata(self):
        for field, value in [("image", module.REPO + ":node-latest"), ("platform", "linux/arm64"),
                             ("version", "v0.0.1"), ("hash", "bad"), ("from_versions", []),
                             ("image", module.REPO + "@tag@sha256:" + "b" * 64),
                             ("min_head", "unknown"), ("rollback", "none"), ("published_at", "invalid")]:
            with self.subTest(field=field):
                release = copy.deepcopy(self.release)
                release[field] = value
                with self.assertRaises(ValueError):
                    module.validate({"schema": 1, "component": "node", "releases": [release]}, "node")

    def test_no_duplicate_version(self):
        with self.assertRaises(ValueError):
            module.validate({"schema": 1, "component": "node", "releases": [self.release, self.release]}, "node")

    def test_head_preview_is_opt_in(self):
        stable = dict(self.release, rollback="restore-data-v1")
        preview = dict(stable, version="0.0.2", prerelease=True)
        catalog = {"schema": 1, "component": "head", "releases": [stable, preview]}
        module.validate(catalog, "head")
        with self.assertRaises(ValueError):
            module.validate(dict(catalog, releases=[preview, stable]), "head")
        with self.assertRaises(ValueError):
            module.validate(dict(catalog, releases=[stable, dict(preview, prerelease="false")]), "head")

    def test_deprecated_is_boolean(self):
        release = copy.deepcopy(self.release)
        release["deprecated"] = "true"
        with self.assertRaises(ValueError):
            module.validate({"schema": 1, "component": "node", "releases": [release]}, "node")

    def test_implementation_metadata_is_validated(self):
        for field, value in [("line", "gpl"), ("license", "AGPL"), ("installable", "true"),
                             ("source_tag", "bad\nline"), ("source_tag", "node-v0.0.2")]:
            with self.subTest(field=field):
                release = copy.deepcopy(self.release)
                release[field] = value
                with self.assertRaises(ValueError):
                    module.validate({"schema": 1, "component": "node", "releases": [release]}, "node")

    def test_line_and_license_must_match(self):
        for line, license_name in [("mit", "GPL-3.0"), ("lite", "MIT")]:
            with self.subTest(line=line):
                release = dict(self.release, line=line, license=license_name)
                with self.assertRaises(ValueError):
                    module.validate({"schema": 1, "component": "node", "releases": [release]}, "node")

    def test_new_node_metadata_is_valid(self):
        release = dict(self.release, version="0.3.0", line="mit", license="MIT", installable=True,
                       source_tag="node-v0.3.0")
        legacy = dict(self.release, line="lite", license="GPL-3.0", deprecated=True, installable=False)
        catalog = {"schema": 1, "component": "node", "releases": [release, legacy]}
        module.validate(catalog, "node")
        for invalid in [dict(release, deprecated=True), dict(legacy, deprecated=False, installable=True)]:
            with self.assertRaises(ValueError):
                module.validate(dict(catalog, releases=[invalid]), "node")

    def test_version_bounds_and_order(self):
        self.assertGreater(module.version_tuple("0.0.10"), module.version_tuple("0.0.2"))
        for value in ["00.0.1", "0.0.1-test", "4294967296.0.0"]:
            with self.assertRaises(ValueError):
                module.version_tuple(value)


class LocalRecordTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.output = Path(directory.name) / "node.local.json"
        self.version = json.loads((module.ROOT / "releases/versions.json").read_text())["node"]
        self.labels = {"org.opencontainers.image.version": self.version,
                       "org.opencontainers.image.revision": "local-dirty",
                       "org.opencontainers.image.source": "https://github.com/NodokaQwQ/EasyNetworkBuilder",
                       "org.opencontainers.image.licenses": "MIT", "io.enb.component": "node",
                       "io.enb.node.line": "mit", "io.enb.release.channel": "stable"}
        self.image = {"Id": "sha256:" + "a" * 64, "Os": "linux", "Architecture": "amd64",
                      "Config": {"Labels": self.labels}}
        self.argv = ["release.py", "record", "node", "--hash", "local-dirty", "--from-version", "0.2.21",
                     "--min-head", "0.3.0", "--notes", str(module.ROOT / "releases/node-0.3.0.md")]

    def record(self, *args):
        with patch.object(module.sys, "argv", self.argv + list(args)), \
             patch.object(module.subprocess, "check_output", return_value=json.dumps([self.image])) as inspect, \
             patch.object(module.subprocess, "run", side_effect=AssertionError("unexpected subprocess")):
            module.main()
            inspect.assert_called_once_with(["docker", "image", "inspect", f"{module.REPO}:node-v{self.version}"],
                                            cwd=module.ROOT, text=True)

    def test_local_candidate_is_not_a_feed_entry(self):
        stable = module.load("node")[0]
        before = stable.read_bytes()
        self.record("--local", "--output", str(self.output))
        self.assertEqual(before, stable.read_bytes())
        candidate = json.loads(self.output.read_text())
        self.assertEqual(candidate["source_tag"], f"node-v{self.version}")
        self.assertEqual(candidate["local_image_id"], self.image["Id"])
        self.assertEqual((candidate["line"], candidate["license"]), ("mit", "MIT"))
        for field in ("verified", "push", "deprecated"):
            self.assertFalse(candidate[field])
        self.assertTrue(candidate["installable"])
        for field in ("image", "published_at", "releases"):
            self.assertNotIn(field, candidate)

    def test_mismatched_image_is_not_recorded(self):
        for target, field, value in [(self.image, "Architecture", "arm64"), (self.image, "Id", "bad"),
                                     (self.labels, "org.opencontainers.image.licenses", "GPL-3.0"),
                                     (self.labels, "org.opencontainers.image.revision", "wronghash"),
                                     (self.labels, "io.enb.node.line", "lite")]:
            with self.subTest(field=field), patch.dict(target, {field: value}), self.assertRaises(ValueError):
                self.record("--local", "--output", str(self.output))
            self.assertFalse(self.output.exists())

    def test_reject_mixed_modes_and_catalog_output(self):
        for args in [("--local",), ("--local", "--output", str(module.load("node")[0])),
                     ("--local", "--output", str(self.output), "--digest", self.image["Id"]),
                     ("--output", str(self.output), "--digest", self.image["Id"], "--verified"),
                     ("--digest", self.image["Id"], "--verified")]:
            with self.subTest(args=args), patch.object(module, "command") as command, \
                 patch.object(module.subprocess, "check_output", side_effect=AssertionError("remote access")):
                with patch.object(module.sys, "argv", self.argv + list(args)), self.assertRaises(ValueError):
                    module.main()
                command.assert_not_called()


if __name__ == "__main__":
    unittest.main()
