from __future__ import annotations

import pathlib
import re
import unittest

import protoc_gen_mcp_runtime

PYPROJECT = pathlib.Path(__file__).resolve().parents[1] / "pyproject.toml"


class VersionTest(unittest.TestCase):
    def test_constant_matches_package_version(self) -> None:
        # tomllib needs Python 3.11, the runtime supports 3.10.
        match = re.search(r'^version = "([^"]+)"$', PYPROJECT.read_text(encoding="utf-8"), re.MULTILINE)
        self.assertIsNotNone(match)
        self.assertEqual(protoc_gen_mcp_runtime.__version__, match.group(1))


if __name__ == "__main__":
    unittest.main()
