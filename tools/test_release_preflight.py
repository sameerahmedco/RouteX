import tempfile
import unittest
from pathlib import Path
from check_release import REQUIRED, verify


class ReleasePreflightTest(unittest.TestCase):
    def test_release_metadata(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            for name in REQUIRED:
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text('fixture', encoding='utf-8')
            v = 'v0.1.0-beta.99'
            (root / 'VERSION').write_text(v + '\n')
            (root / 'releases').mkdir()
            note = root / 'releases' / f'{v}.md'
            note.write_text(f'# RouteX {v}\n\nChanges.\n')
            readme = root / 'README.md'
            readme.write_text(f'[Notes](releases/{v}.md)')
            self.assertEqual(verify(root, v), v)
            with self.assertRaisesRegex(ValueError, 'does not match'):
                verify(root, 'v0.1.0-beta.1')
            readme.write_text('Old release link')
            with self.assertRaisesRegex(ValueError, 'README'):
                verify(root)
            readme.write_text(f'[Notes](releases/{v}.md)')
            note.unlink()
            with self.assertRaisesRegex(ValueError, 'release notes'):
                verify(root)
            (root / '.github/workflows/pages.yml').unlink()
            with self.assertRaisesRegex(ValueError, 'Missing source files'):
                verify(root)


if __name__ == '__main__':
    unittest.main()
