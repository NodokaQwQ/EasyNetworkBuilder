import importlib.util
import json
import os
import pathlib
import tempfile
import unittest
import io
import contextlib
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("helper", pathlib.Path(__file__).with_name("services_helper.py"))
helper = importlib.util.module_from_spec(spec)
spec.loader.exec_module(helper)


class ServiceHelperTests(unittest.TestCase):
    def test_sensitive_mounts_and_shared_networks(self):
        for source in ("/", "/etc", "/var/run/docker.sock", "/srv/enb/node"):
            with self.assertRaises(ValueError):
                helper.protected_config({"services": {"app": {"image": "redis:7", "volumes": [{"type": "bind", "source": source}]}}}, [])
        inventory = [{"protected": "head", "networks": {"control": {}}, "mounts": []}]
        with self.assertRaises(ValueError):
            helper.protected_config({"services": {"app": {"networks": {"x": {}}}}, "networks": {"x": {"name": "control"}}}, inventory)

    def test_unknown_harmless_fields_are_not_dropped(self):
        helper.protected_config({"services": {"app": {"image": "redis:7", "labels": {"custom": "keep"}, "restart": "unless-stopped"}}}, [])

    def test_privilege_and_build_require_cli(self):
        for key, value in (("privileged", True), ("network_mode", "host"), ("build", "."), ("cap_add", ["SYS_ADMIN"]), ("post_start", [{"command": "reboot"}])):
            with self.assertRaises(ValueError):
                helper.protected_config({"services": {"app": {key: value}}}, [])

    def test_multi_file_env_order(self):
        target = {"directory": "/srv/app", "name": "app", "files": ["/srv/app/base.yaml", "/srv/app/override.yaml"], "env_files": ["/srv/app/a.env", "/srv/app/b.env"]}
        args = helper.compose_args(target, {"/srv/app/override.yaml": "/srv/app/candidate.yaml"})
        self.assertEqual(args[-4:], ["-f", "/srv/app/base.yaml", "-f", "/srv/app/candidate.yaml"])
        self.assertLess(args.index("/srv/app/a.env"), args.index("/srv/app/b.env"))

    def test_nginx_control_and_site_policy(self):
        for text in ("server_name panel.example.test;", "proxy_pass http://enb-head;", "include /etc/nginx/nginx.conf;"):
            with self.assertRaises(ValueError):
                helper.verify_nginx(text, {"protected_domains": ["panel.example.test"]})
        helper.verify_nginx("server { listen 80; server_name app.example.test; }", {"protected_domains": ["panel.example.test"]})

    def test_atomic_sources_preserve_permissions_and_refuse_symlink(self):
        with tempfile.TemporaryDirectory(prefix="enb-services-", dir="/tmp/opencode") as directory:
            f = pathlib.Path(directory) / "compose.yaml"
            f.write_text("old")
            f.chmod(0o640)
            helper.write_atomic(str(f), "new")
            self.assertEqual(f.read_text(), "new")
            self.assertEqual(f.stat().st_mode & 0o777, 0o640)
            link = pathlib.Path(directory) / "alias.yaml"
            link.symlink_to(f)
            with self.assertRaises(ValueError):
                helper.read(str(link))

    def test_staging_never_changes_live_source(self):
        with tempfile.TemporaryDirectory(prefix="enb-services-", dir="/tmp/opencode") as directory:
            f = pathlib.Path(directory) / "compose.yaml"
            f.write_text("old")
            with helper.staged([{"path": str(f), "content": "new"}]) as paths:
                self.assertEqual(f.read_text(), "old")
                temp = paths[str(f)]
                self.assertEqual(pathlib.Path(temp).read_text(), "new")
                self.assertEqual(os.stat(temp).st_mode & 0o777, 0o600)
            self.assertFalse(os.path.exists(temp))

    def test_nginx_validation_private_namespace_only(self):
        with tempfile.TemporaryDirectory(prefix="enb-services-", dir="/tmp/opencode") as directory:
            f = pathlib.Path(directory) / "site.conf"
            f.write_text("old")
            target = {"kind": "nginx"}
            with patch.object(helper, "run") as run:
                helper.nginx_validate(target, [{"path": str(f), "content": "old"}], [{"path": str(f), "content": "new"}])
                args = run.call_args[0][0]
                self.assertEqual(args[:4], ["unshare", "--mount", "--propagation", "private"])
                self.assertEqual(f.read_text(), "old")

    def test_json_null_env_and_read_digest(self):
        with tempfile.TemporaryDirectory(prefix="enb-services-", dir="/tmp/opencode") as directory:
            f = pathlib.Path(directory) / "compose.yaml"
            f.write_text("services:\n  app:\n    image: redis:7\n")
            t = {"id": "target", "kind": "compose", "name": "app", "directory": directory, "files": [str(f)], "env_files": None}
            q = {"target": t, "action": "read", "inventory": [], "policy": {}}
            out = io.StringIO()
            with patch.object(helper.sys, "stdin", io.StringIO(json.dumps(q))), patch.object(helper, "resolved_context", return_value="hash"), patch.object(helper, "validate_compose"), contextlib.redirect_stdout(out):
                helper.main()
            result = json.loads(out.getvalue())
            self.assertEqual(result["files"][0]["content"], f.read_text())
            self.assertEqual(len(result["digest"]), 64)

    def test_failed_apply_restores_source_and_retains_backup(self):
        with tempfile.TemporaryDirectory(prefix="enb-services-", dir="/tmp/opencode") as directory:
            f = pathlib.Path(directory) / "compose.yaml"
            old = "services:\n  app:\n    image: redis:7\n"
            f.write_text(old)
            files = [{"path": str(f), "content": old}]
            t = {"id": "target", "kind": "compose", "name": "app", "directory": directory, "files": [str(f)], "env_files": None}
            q = {"target": t, "action": "apply", "inventory": [], "policy": {}, "files": [{"path": str(f), "content": old.replace("redis:7", "redis:8")}], "digest": helper.digest(files + [{"resolved": "hash"}])}
            def command(args, *a, **kw):
                if "up" in args:
                    self.assertIn("redis:8", f.read_text())
                    raise ValueError("health failure")
                return type("Result", (), {"stdout": b"", "returncode": 0})()
            out = io.StringIO()
            with patch.object(helper.sys, "stdin", io.StringIO(json.dumps(q))), patch.object(helper, "resolved_context", return_value="hash"), patch.object(helper, "validate_compose"), patch.object(helper, "run", side_effect=command), contextlib.redirect_stdout(out):
                helper.main()
            result = json.loads(out.getvalue())
            self.assertTrue(result["failed"])
            self.assertEqual(f.read_text(), old)
            backup = pathlib.Path(directory) / ".enb-service-backups" / (result["backup_id"] + ".json")
            self.assertEqual(json.loads(backup.read_text())["files"], files)
            self.assertEqual(backup.stat().st_mode & 0o777, 0o600)


if __name__ == "__main__":
    unittest.main()
