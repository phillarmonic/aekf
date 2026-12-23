import contextlib
import io
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from docscheck import main


class DocsCheckTest(unittest.TestCase):
    def test_docs(self):
        cases = [
            ("valid", 'nav = ["index.md"]', "description: Home", "# Home\n\n[Jump](#home)", ""),
            ("missing nav", "nav = []", "description: Home", "# Home", "missing from nav"),
            ("dead nav", 'nav = ["index.md", "old.md"]', "description: Home", "# Home", "does not name a page"),
            ("missing description", 'nav = ["index.md"]', "icon: home", "# Home", "frontmatter description"),
            ("duplicate heading", 'nav = ["index.md"]', "description: Home", "# Home\n\n# Again", "expected one H1"),
            ("bad reference", 'nav = ["index.md"]', "description: Home", "# Home\n\n[Oops][ref]\n\n[ref]: missing.md", "broken internal link"),
            ("bad fragment", 'nav = ["index.md"]', "description: Home", "# Home\n\n[Oops](#absent)", "broken internal link"),
            (
                "fenced sample",
                'nav = ["index.md"]\n[project.markdown_extensions.pymdownx.superfences]\ncustom_fences = [{ name = "md", class = "language-md", format = "pymdownx.superfences.fence_code_format" }]',
                "description: Home",
                "# Home\n\n~~~md\n# Sample\n[Oops](not-page.md)\n~~~",
                "",
            ),
            (
                "missing custom fence",
                'nav = ["index.md"]',
                "description: Home",
                "# Home\n\n```python\nprint(1)\n```",
                "has no configured custom fence",
            ),
        ]
        for title, nav, frontmatter, body, expected in cases:
            with self.subTest(title=title), tempfile.TemporaryDirectory() as temp:
                root = Path(temp)
                (root / "docs").mkdir()
                (root / "zensical.toml").write_text(
                    f'[project]\nsite_url = "https://example.test/docs/"\n{nav}\n',
                    encoding="utf-8",
                )
                (root / "docs" / "index.md").write_text(
                    f"---\n{frontmatter}\n---\n\n{body}\n", encoding="utf-8"
                )
                (root / "docs" / "llms.txt").write_text(
                    "# Fixture\n\n## Docs\n\n- [Home](https://example.test/docs/)\n",
                    encoding="utf-8",
                )
                stderr = io.StringIO()
                with patch("sys.argv", ["docscheck", "--root", temp]), contextlib.redirect_stderr(stderr):
                    self.assertEqual(main(), bool(expected), stderr.getvalue())
                self.assertIn(expected, stderr.getvalue())

    def test_llms_txt(self):
        def write_site(root, llms):
            (root / "docs").mkdir()
            (root / "zensical.toml").write_text(
                '[project]\nsite_url = "https://example.test/docs/"\n'
                'nav = ["index.md", "guide.md"]\n',
                encoding="utf-8",
            )
            (root / "docs" / "index.md").write_text(
                "---\ndescription: Home\n---\n\n# Home\n", encoding="utf-8"
            )
            (root / "docs" / "guide.md").write_text(
                "---\ndescription: Guide\n---\n\n# Guide\n", encoding="utf-8"
            )
            if llms is not None:
                (root / "docs" / "llms.txt").write_text(llms, encoding="utf-8")

        valid = (
            "# Fixture\n\n## Docs\n\n"
            "- [Home](https://example.test/docs/)\n"
            "- [Guide](https://example.test/docs/guide/)\n"
        )
        cases = [
            ("valid", valid, ""),
            (
                "missing nav page",
                "# Fixture\n\n## Docs\n\n- [Home](https://example.test/docs/)\n",
                "nav page guide.md is missing from Docs",
            ),
            (
                "dead entry",
                "# Fixture\n\n## Docs\n\n"
                "- [Home](https://example.test/docs/)\n"
                "- [Guide](https://example.test/docs/guide/)\n"
                "- [Dead](https://example.test/docs/missing/)\n",
                "listed URL has no page",
            ),
            (
                "dead prose URL",
                "# Fixture\n\nSee https://example.test/docs/missing/.\n\n## Docs\n\n"
                "- [Home](https://example.test/docs/)\n"
                "- [Guide](https://example.test/docs/guide/)\n",
                "listed URL has no page",
            ),
            ("missing file", None, "file does not exist"),
        ]
        for title, llms, expected in cases:
            with self.subTest(title=title), tempfile.TemporaryDirectory() as temp:
                root = Path(temp)
                write_site(root, llms)
                stderr = io.StringIO()
                with patch("sys.argv", ["docscheck", "--root", temp]), contextlib.redirect_stderr(stderr):
                    self.assertEqual(main(), bool(expected), stderr.getvalue())
                self.assertIn(expected, stderr.getvalue())
