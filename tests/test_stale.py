import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from PIL import Image, ImageDraw

REPO_ROOT = Path(__file__).resolve().parent.parent
STALE_PY = REPO_ROOT / "payload" / "skill" / "scripts" / "stale.py"


def run_stale(root: Path, *args: str) -> subprocess.CompletedProcess:
    return subprocess.run(
        [sys.executable, str(STALE_PY), *args, "--root", str(root)],
        capture_output=True,
        text=True,
        encoding="utf-8",
    )


class TestStaleRegression(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.ui = self.root / "docs" / "ui-inventory"
        (self.ui / "screens").mkdir(parents=True)
        (self.ui / "states").mkdir(parents=True)
        (self.root / "src" / "pages").mkdir(parents=True)
        (self.root / "src" / "pages" / "Login.tsx").write_text("export const Login = () => null;\n", encoding="utf-8")
        (self.ui / "facts.json").write_text('{"persona.name": "林雅婷"}\n', encoding="utf-8")
        (self.ui / "playwright.config.ts").write_text(
            "const VIEWPORT = {\n  height: 800,\n  width: 1280,\n};\n",
            encoding="utf-8",
        )

    def tearDown(self):
        self.tmp.cleanup()

    def test_validate_rejects_url_entry_and_invalid_kind(self):
        manifest = {
            "version": 1,
            "checkpoints": {"C0": {"provides": ["登入"]}},
            "screens": [
                {
                    "id": "01-01-login",
                    "chapter": 1,
                    "caption": "登入頁",
                    "kind": "static",
                    "stability": "stable",
                    "entry": "/login（未登入）",
                    "checkpoint": "C0",
                }
            ],
        }
        (self.ui / "manifest.json").write_text(json.dumps(manifest, ensure_ascii=False), encoding="utf-8")
        res = run_stale(self.root, "validate")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("非法 kind", res.stderr)
        self.assertIn("entry 不是存在的前端原始檔", res.stderr)

        rec = run_stale(self.root, "record")
        self.assertNotEqual(rec.returncode, 0)

    def test_record_detects_manifest_change_and_annotate_multiline_viewport(self):
        manifest = {
            "version": 1,
            "checkpoints": {"C0": {"provides": ["登入"]}},
            "screens": [
                {
                    "id": "01-01-login",
                    "chapter": 1,
                    "caption": "登入頁",
                    "kind": "main",
                    "stability": "stable",
                    "entry": "src/pages/Login.tsx",
                    "checkpoint": "C0",
                    "needs": ["登入", "persona.name"],
                }
            ],
        }
        (self.ui / "manifest.json").write_text(json.dumps(manifest, ensure_ascii=False), encoding="utf-8")
        img = Image.new("RGB", (2560, 1600), "white")
        d = ImageDraw.Draw(img)
        d.rectangle([200, 140, 600, 260], fill="black")
        img.save(self.ui / "screens" / "01-01-login.png")
        meta = {
            "id": "01-01-login",
            "textHash": "abc123",
            "viewport": {"width": 1280, "height": 800},
            "boxes": {
                "A": {"x": 100, "y": 150, "width": 200, "height": 50},
                "B": {"x": 110, "y": 150, "width": 200, "height": 50},
            },
        }
        (self.ui / "screens" / "01-01-login.meta.json").write_text(json.dumps(meta), encoding="utf-8")

        val = run_stale(self.root, "validate")
        self.assertEqual(val.returncode, 0, val.stderr)

        rec = run_stale(self.root, "record")
        self.assertEqual(rec.returncode, 0, rec.stderr)
        self.assertIn("已登錄 1 張圖", rec.stdout)

        saved = json.loads((self.ui / "manifest.json").read_text(encoding="utf-8"))
        self.assertIn("src/pages/Login.tsx", saved["screens"][0]["inputs"]["files"])
        self.assertEqual(saved["screens"][0]["viewport"]["width"], 1280)

        ann = run_stale(self.root, "annotate")
        self.assertEqual(ann.returncode, 0, ann.stderr)
        self.assertTrue((self.ui / "screens" / "01-01-login.annotated.png").exists())


if __name__ == "__main__":
    unittest.main()
