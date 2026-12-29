import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
CHECK = ROOT / "scripts/check-workflow-security.py"


class WorkflowSecurityTests(unittest.TestCase):
    def test_release_retries_support_v2_9_5_source_shape(self):
        with tempfile.TemporaryDirectory() as temporary:
            historical = Path(temporary)
            (historical / "go.mod").write_text(
                "module github.com/quality-gates/mutago/v2\n\ngo 1.26.5\n"
            )

            result = subprocess.run(
                [
                    sys.executable,
                    str(CHECK),
                    "historical-release",
                    "--historical-root",
                    str(historical),
                ],
                cwd=ROOT,
                text=True,
                capture_output=True,
            )

        self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
        self.assertIn("helper-free source Go 1.26.5", result.stdout)


if __name__ == "__main__":
    unittest.main()
