"""Keep component names, licensing boundaries and release inputs in sync."""
from pathlib import Path
import json
import re
import unittest

ROOT = Path(__file__).resolve().parents[1]
MODULE_PREFIX = "github.com/NodokaQwQ/EasyNetworkBuilder"
HEAD_BACKEND = "head/backend"
HEAD_FRONTEND = "head/frontend"


class ComponentLayoutTests(unittest.TestCase):
    def test_component_paths_and_modules(self):
        for directory in (HEAD_BACKEND, HEAD_FRONTEND):
            self.assertTrue((ROOT / directory).is_dir(), directory)
        for directory in ("head-web", "lite-plus", "lite-plus-web", "lite-plus-agent", "node"):
            self.assertFalse((ROOT / directory).exists(), directory)
        self.assertFalse((ROOT / "head/go.mod").exists())
        for component in (HEAD_BACKEND,):
            module = (ROOT / component / "go.mod").read_text().splitlines()[0]
            self.assertEqual(module, f"module {MODULE_PREFIX}/{component}")

    def test_no_cross_component_implementation_imports(self):
        for path in (ROOT / HEAD_BACKEND).rglob("*.go"):
            self.assertNotRegex(path.read_text(), r'(?m)^\s*(?:[\w.]+\s+)?"github\.com/nuomiiiii/lite(?:-agent)?(?:/[^"\n]*)?"\s*$', str(path))

    def test_license_map_does_not_relicense_upstream(self):
        for component in (HEAD_BACKEND, HEAD_FRONTEND):
            license_text = (ROOT / component / "LICENSE").read_text()
            self.assertIn("SPDX-License-Identifier: LicenseRef-MITNC-1.0", license_text)
        licensing = (ROOT / "LICENSE").read_text()
        self.assertIn("SPDX-License-Identifier: LicenseRef-MITNC-1.0", licensing)
        mitnc = (ROOT / "LICENSES/MITNC.txt").read_text()
        self.assertIn("MIT + NO CLAUDE License (MITNC-1.0)", mitnc)
        self.assertIn("SPDX-License-Identifier: LicenseRef-MITNC-1.0", mitnc)

    def test_official_dockerfiles_use_current_inputs(self):
        for name, component, directory in (("Dockerfile", "head", HEAD_BACKEND),):
            text = (ROOT / "deploy/easytier" / name).read_text()
            self.assertRegex(text, rf"(?m)^COPY {directory}/ \./?$")
            self.assertIn(f"{MODULE_PREFIX}/{directory}/", text)
            self.assertIn(f"/app/{component}", text)
            for source in re.findall(r"^COPY (?!.*--from=)(\S+)", text, re.MULTILINE):
                if "*" not in source:
                    self.assertTrue((ROOT / source).exists(), source)
            self.assertNotIn("COPY lite-plus", text)
        text = (ROOT / "deploy/easytier/Dockerfile").read_text()
        self.assertIn(f"COPY {HEAD_FRONTEND}/ ./", text)
        self.assertIn(f"COPY {HEAD_FRONTEND}/package*.json ./", text)

    def test_frontend_and_theme_paths(self):
        for filename in ("package.json", "package-lock.json"):
            data = json.loads((ROOT / HEAD_FRONTEND / filename).read_text())
            self.assertEqual(data["name"], "enb-head-web")
        packager = (ROOT / "enb-theme/script/package-theme.mjs").read_text()
        self.assertRegex(packager, r'"head",\s*"backend",\s*"web",')


if __name__ == "__main__":
    unittest.main()
