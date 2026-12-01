"""Keep component names, licensing boundaries and release inputs in sync."""
from pathlib import Path
import json
import re
import unittest

ROOT = Path(__file__).resolve().parents[1]


class ComponentLayoutTests(unittest.TestCase):
    def test_component_paths_and_modules(self):
        for name in ("head", "head-web", "node"):
            self.assertTrue((ROOT / name).is_dir(), name)
        for name in ("lite-plus", "lite-plus-web", "lite-plus-agent"):
            self.assertFalse((ROOT / name).exists(), name)
        for name in ("head", "node"):
            module = (ROOT / name / "go.mod").read_text().splitlines()[0]
            self.assertEqual(module, f"module github.com/NodokaQwQ/EasyNetworkBuilder/{name}")

    def test_no_cross_component_implementation_imports(self):
        for component, other in (("head", "node"), ("node", "head")):
            for path in (ROOT / component).rglob("*.go"):
                self.assertNotIn(f'"github.com/NodokaQwQ/EasyNetworkBuilder/{other}/', path.read_text(), str(path))
                self.assertNotRegex(path.read_text(), r'(?m)^\s*(?:[\w.]+\s+)?"github\.com/nuomiiiii/lite(?:-agent)?(?:/[^"\n]*)?"\s*$', str(path))

    def test_license_map_does_not_relicense_upstream(self):
        self.assertTrue((ROOT / "head/LICENSE").read_text().startswith("MIT License"))
        self.assertIn("GNU GENERAL PUBLIC LICENSE", (ROOT / "node/LICENSE").read_text())
        licensing = (ROOT / "LICENSE").read_text()
        self.assertIn("head-web/LICENSING.md", licensing)
        self.assertIn("not a project offered in its entirety", licensing)
        self.assertIn("requires confirmation", licensing)

    def test_official_dockerfiles_use_current_inputs(self):
        for name, component in (("Dockerfile", "head"), ("Node.Dockerfile", "node")):
            text = (ROOT / "deploy/easytier" / name).read_text()
            self.assertIn(f"COPY {component}/", text)
            self.assertIn(f"github.com/NodokaQwQ/EasyNetworkBuilder/{component}/", text)
            self.assertIn(f"/app/{component}", text)
            for source in re.findall(r"^COPY (?!.*--from=)(\S+)", text, re.MULTILINE):
                if "*" not in source:
                    self.assertTrue((ROOT / source).exists(), source)
            self.assertNotIn("COPY lite-plus", text)

    def test_frontend_and_theme_paths(self):
        for filename in ("package.json", "package-lock.json"):
            data = json.loads((ROOT / "head-web" / filename).read_text())
            self.assertEqual(data["name"], "enb-head-web")
        packager = (ROOT / "enb-theme/script/package-theme.mjs").read_text()
        self.assertIn('"head",', packager)
        self.assertNotIn('"lite-plus",', packager)


if __name__ == "__main__":
    unittest.main()
