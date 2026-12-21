"""Regression checks for release listing; no GitHub credentials or network needed."""
import json, subprocess, sys, tempfile, unittest
from pathlib import Path

class CatalogTests(unittest.TestCase):
    def test_published_beta_draft_missing_asset_and_escaping(self):
        base = dict(name='Release <script>not executable</script>', published_at='2026-12-21T00:00:00Z', draft=False, prerelease=True, body='<script>not executable</script>', tag_name='v0.1.0-beta.1', assets=[dict(name='RouteX-Windows-x64.zip', state='uploaded', size=123), dict(name='RouteX-Windows-x64.zip.sha256', state='uploaded', size=64)])
        draft = dict(base, tag_name='v0.1.0-beta.2', draft=True)
        incomplete = dict(base, tag_name='v0.1.0-beta.0', assets=base['assets'][:1])
        single = dict(base, tag_name='v0.1.0-beta.2', published_at='2026-12-22T00:00:00Z', assets=[dict(name='RouteX.exe',state='uploaded',size=900),dict(name='RouteX.exe.sha256',state='uploaded',size=64)])
        with tempfile.TemporaryDirectory() as tmp:
            d=Path(tmp); (d/'input.json').write_text(json.dumps([[base,draft],[incomplete,single]]))
            subprocess.run([sys.executable,str(Path(__file__).with_name('site_catalog.py')),'--repo','example/RouteX','--releases',str(d/'input.json'),'--output',str(d/'output.js')],check=True)
            raw=(d/'output.js').read_text();self.assertNotIn('<script>',raw)
            rows=json.loads(raw.split(' = ',1)[1].strip().rstrip(';'))['releases'];self.assertEqual(len(rows),3)
            self.assertEqual(rows[0]['download'],'https://github.com/example/RouteX/releases/download/v0.1.0-beta.2/RouteX.exe')
            self.assertEqual(rows[0]['format'],'exe')
            self.assertEqual(rows[1]['download'],'https://github.com/example/RouteX/releases/download/v0.1.0-beta.1/RouteX-Windows-x64.zip')
            self.assertIsNone(rows[2]['download'])

if __name__=='__main__':unittest.main()
