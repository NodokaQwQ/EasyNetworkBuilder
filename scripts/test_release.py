import copy
import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("release", Path(__file__).with_name("release.py"))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class CatalogTests(unittest.TestCase):
    def setUp(self):
        self.release = {"version": "0.0.1", "hash": "abcdef123", "image": module.REPO + "@sha256:" + "a" * 64,
                        "platform": "linux/amd64", "channel": "stable", "rollback": "restore-data-v1",
                        "from_versions": ["0.0.0"], "notes": "test",
                        "published_at": "2026-11-27T00:00:00Z"}

    def test_repo_catalog_validates(self):
        for component in module.CATALOG_COMPONENTS:
            module.validate(module.load(component)[1], component)

    def test_reject_invalid_metadata(self):
        for field, value in [("image", module.REPO + ":head-latest"), ("platform", "linux/arm64"),
                             ("version", "v0.0.1"), ("hash", "bad"), ("from_versions", []),
                             ("image", module.REPO + "@tag@sha256:" + "b" * 64),
                             ("rollback", "none"), ("published_at", "invalid")]:
            with self.subTest(field=field):
                release = copy.deepcopy(self.release)
                release[field] = value
                with self.assertRaises(ValueError):
                    module.validate({"schema": 1, "component": "head", "releases": [release]}, "head")

    def test_no_duplicate_version(self):
        with self.assertRaises(ValueError):
            module.validate({"schema": 1, "component": "head", "releases": [self.release, self.release]}, "head")

    def test_head_preview_is_opt_in(self):
        stable = dict(self.release)
        preview = dict(stable, version="0.0.2", prerelease=True)
        catalog = {"schema": 1, "component": "head", "releases": [stable, preview]}
        module.validate(catalog, "head")
        with self.assertRaises(ValueError):
            module.validate(dict(catalog, releases=[preview, stable]), "head")
        with self.assertRaises(ValueError):
            module.validate(dict(catalog, releases=[stable, dict(preview, prerelease="false")]), "head")

    def test_version_bounds_and_order(self):
        self.assertGreater(module.version_tuple("0.0.10"), module.version_tuple("0.0.2"))
        for value in ["00.0.1", "0.0.1-test", "0.0.1.2.3", "4294967296.0.0"]:
            with self.assertRaises(ValueError):
                module.version_tuple(value)
        self.assertGreater(module.version_tuple("0.4.9.1"), module.version_tuple("0.4.9"))

    def test_candidate_versions_must_be_newer_than_catalog(self):
        catalogs = {"head": {"releases": [{"version": "0.4.2"}]},
                    "node": {"releases": [{"version": "0.4.1"}]}}
        with self.assertRaises(ValueError):
            module.validate_versions({"head": "0.4.2", "node": "0.4.2"}, catalogs)
        module.validate_versions({"head": "0.4.3", "node": "0.4.2"}, catalogs)

    def test_node_catalog_requires_standalone_metadata(self):
        node = dict(self.release, component=None, image=module.NODE_REPO + "@sha256:" + "a" * 64,
                    line="gpl", license="GPL-3.0", installable=True,
                    source_tag="node-v0.0.1", min_head="0.0.1",
                    rollback="restore-nodemgt-v1")
        module.validate({"schema": 1, "component": "node", "releases": [node]}, "node")
        with self.assertRaises(ValueError):
            module.validate({"schema": 1, "component": "node", "releases": [dict(node, prerelease=True)]}, "node")


if __name__ == "__main__":
    unittest.main()
