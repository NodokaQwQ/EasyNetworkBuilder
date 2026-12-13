import hashlib
import importlib.util
import io
import json
from pathlib import Path
import shutil
import tarfile
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("native_updater", Path(__file__).with_name("enb-updater.py"))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class NativeTransactionTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="enb-native-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name).resolve()
        project = self.root / "install"
        project.mkdir()
        data = self.root / "app/data"
        data.mkdir(parents=True)
        (data / "lite.db").write_text("old database")
        (data / "lite.db").chmod(0o640)
        (project / "enb-head").write_bytes(b"old executable")
        (project / ".installed-version").write_text("0.2.23\n")
        self.calls = []
        self.running = True
        self.fail_new = False
        self.fail_old = False
        self.bad_checksum = False
        self.bad_version = False
        self.lingering_process = False
        self.archive = self.root / "release.tar.gz"
        self.make_archive()
        self.updater = module.NativeUpdater({
            "deployment": "linux", "project_dir": str(project), "data_dir": str(data),
            "state_dir": str(self.root / "updates"), "service": "enb-head.service",
            "health_url": "http://127.0.0.1:28777/api/version", "platform": "linux/amd64",
            "release_url": "https://releases.example/head.json", "health_timeout": 1,
            "local_sqlite_layout_confirmed": True,
        }, self.command)
        self.addCleanup(self.updater.lockfile.close)
        self.updater.process_matches = lambda state: self.running
        self.updater.health = self.health
        self.release = {"version": "0.2.24", "hash": "1234567-new", "from_versions": ["0.2.23"]}
        self.updater.task = {"id": "transaction", "target_version": "0.2.24", "target_hash": "1234567-new",
                             "release": self.release, "status": "running", "stage": "queued"}
        downloader = patch.object(module, "download_asset", side_effect=self.download)
        downloader.start()
        self.addCleanup(downloader.stop)
        # Exercise the real file/rename/snapshot paths without requiring root.
        for name in ("chown", "fchown", "sync"):
            mock = patch.object(module.os, name)
            mock.start()
            self.addCleanup(mock.stop)
        clock = patch.object(module.time, "sleep")
        clock.start()
        self.addCleanup(clock.stop)

    def make_archive(self, symlink=False):
        with tarfile.open(self.archive, "w:gz") as archive:
            member = tarfile.TarInfo("enb-head")
            if symlink:
                member.type = tarfile.SYMTYPE
                member.linkname = "/etc/passwd"
                archive.addfile(member)
            else:
                content = b"new executable"
                member.size = len(content)
                archive.addfile(member, io.BytesIO(content))

    def download(self, url, destination, limit):
        self.calls.append(["download", url])
        self.assertTrue(self.running, "downloads must complete before stopping Head")
        if url.endswith(".sha256"):
            checksum = "0" * 64 if self.bad_checksum else hashlib.sha256(self.archive.read_bytes()).hexdigest()
            destination.write_text(checksum + "  enb-head-linux-amd64.tar.gz\n")
        else:
            shutil.copyfile(self.archive, destination)

    def command(self, args):
        self.calls.append(args)
        if args[0] != "systemctl":
            return "wrong version" if self.bad_version else "0.2.24 (1234567-new)\n"
        self.assertEqual(args[2], "enb-head.service")
        if args[1] == "show":
            return (f'ActiveState={"active" if self.running else "inactive"}\n'
                    f'MainPID={123 if self.running or self.lingering_process else 0}\n'
                    f'ExecStart={{ path={self.updater.binary} ; argv[]=... }}\n')
        if args[1] == "stop":
            self.running = False
        elif args[1] == "start":
            self.running = True
            if self.updater.binary.read_bytes() == b"new executable":
                (self.updater.data / "lite.db").write_text("migrated database")
        return ""

    def health(self):
        new = self.updater.binary.read_bytes() == b"new executable"
        return {"version": "0.2.24" if new else "0.2.23", "hash": "1234567-new" if new else "oldhash1",
                "enb_update_ready": self.running and not (self.fail_new if new else self.fail_old)}

    def assert_old_restored(self):
        self.assertEqual(self.updater.task["status"], "rolled_back")
        self.assertEqual(self.updater.binary.read_bytes(), b"old executable")
        self.assertEqual(self.updater.marker.read_text(), "0.2.23\n")
        self.assertEqual((self.updater.data / "lite.db").read_text(), "old database")
        self.assertEqual((self.updater.data / "lite.db").stat().st_mode & 0o777, 0o640)

    def test_success_downloads_before_stop_and_preserves_snapshot(self):
        self.updater.execute()
        self.assertEqual(self.updater.task["status"], "succeeded")
        self.assertEqual(self.updater.binary.read_bytes(), b"new executable")
        self.assertEqual(self.updater.binary.stat().st_mode & 0o777, 0o755)
        self.assertEqual(self.updater.marker.read_text(), "0.2.24\n")
        self.assertEqual((self.updater.state / "transaction/data/lite.db").read_text(), "old database")
        self.assertEqual(self.updater.status()["deployment"], "linux")

    def test_checksum_failure_keeps_running_head_and_binary(self):
        self.bad_checksum = True
        self.updater.execute()
        self.assertEqual(self.updater.task["status"], "failed")
        self.assertTrue(self.running)
        self.assertEqual(self.updater.binary.read_bytes(), b"old executable")
        self.assertNotIn(["systemctl", "stop", "enb-head.service"], self.calls)

    def test_binary_version_hash_must_match_approved_release(self):
        self.bad_version = True
        self.updater.execute()
        self.assertEqual(self.updater.task["status"], "failed")
        self.assertTrue(self.running)

    def test_archive_symlink_is_rejected_without_stopping(self):
        self.make_archive(symlink=True)
        self.updater.execute()
        self.assertEqual(self.updater.task["status"], "failed")
        self.assertTrue(self.running)

    def test_health_failure_restores_binary_marker_database_and_mode(self):
        self.fail_new = True
        self.updater.execute()
        self.assert_old_restored()
        self.assertEqual((self.updater.data.parent / ".enb-failed-transaction/lite.db").read_text(), "migrated database")

    def test_crash_after_switch_recovers_from_persisted_journal(self):
        with patch.object(self.updater, "wait_health", side_effect=KeyboardInterrupt):
            with self.assertRaises(KeyboardInterrupt):
                self.updater.execute()
        config = self.updater.config
        self.updater.lockfile.close()
        self.updater = module.NativeUpdater(config, self.command)
        self.addCleanup(self.updater.lockfile.close)
        self.updater.process_matches = lambda state: self.running
        self.updater.health = self.health
        self.updater.recover()
        self.assert_old_restored()

    def test_partial_backup_failure_restarts_without_replacing_data(self):
        with patch.object(module, "copy_tree", side_effect=OSError("disk full")):
            self.updater.execute()
        self.assert_old_restored()

    def test_failed_rollback_blocks_future_updates(self):
        self.fail_new = True
        original = self.updater.wait_health
        def wait(version, version_hash):
            if version == "0.2.23":
                raise RuntimeError("old service failed")
            original(version, version_hash)
        self.updater.wait_health = wait
        self.updater.execute()
        self.assertEqual(self.updater.task["status"], "rollback_failed")
        self.assertFalse(self.updater.status()["supported"])
        with self.assertRaises(ValueError):
            self.updater.start("0.2.24", "1234567-new")

    def test_lingering_pid_prevents_snapshot_and_restore(self):
        self.lingering_process = True
        self.updater.execute()
        self.assertEqual(self.updater.task["status"], "rollback_failed")
        self.assertFalse((self.updater.state / "transaction/data").exists())
        self.assertEqual(self.updater.binary.read_bytes(), b"old executable")

    def test_installed_marker_mismatch_rejected_before_download(self):
        self.updater.marker.write_text("0.2.22\n")
        self.updater.execute()
        self.assertEqual(self.updater.task["status"], "failed")
        self.assertFalse(any(c[0] == "download" for c in self.calls))


if __name__ == "__main__":
    unittest.main()
