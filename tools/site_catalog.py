"""Create a static, no-runtime-API product release catalog for GitHub Pages."""
import argparse, json, re
from pathlib import Path
from urllib.parse import quote, urlparse

p = argparse.ArgumentParser()
p.add_argument('--repo', required=True)
p.add_argument('--server', default='https://github.com')
p.add_argument('--releases', type=Path, required=True)
p.add_argument('--output', type=Path, required=True)
a = p.parse_args()
if not re.fullmatch(r'[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+', a.repo):
    p.error('Invalid repository name')
server = a.server.rstrip('/')
parts = urlparse(server)
if parts.scheme != 'https' or not parts.netloc or parts.path or parts.query or parts.fragment:
    p.error('Invalid HTTPS GitHub server URL')
repo = server + '/' + a.repo
raw = json.loads(a.releases.read_text())
if not isinstance(raw, list):
    p.error('Expected paginated release list')
rows = [r for page in raw for r in page] if raw and isinstance(raw[0], list) else raw
releases = []
for r in sorted(rows, key=lambda r:r.get('published_at') or '', reverse=True):
    if r.get('draft') or not r.get('published_at'):
        continue
    tag = r['tag_name']
    url = repo + '/releases/tag/' + quote(tag, safe='')
    assets = {x['name']: x for x in r.get('assets', []) if x.get('state') == 'uploaded'}
    # Prefer the single executable; retain genuine legacy ZIP release history.
    zipname = next((name for name in ('RouteX.exe','RouteX-Windows-x64.zip') if name in assets and name+'.sha256' in assets), 'RouteX.exe')
    z = assets.get(zipname)
    checksum = assets.get(zipname + '.sha256')
    def asset(name):
        return repo + '/releases/download/' + quote(tag, safe='') + '/' + quote(name, safe='')
    releases.append(dict(tag=tag, title=r.get('name') or tag, date=r['published_at'][:10],
        prerelease=bool(r.get('prerelease')), url=url, download=asset(zipname) if z and checksum else None,
        checksum=asset(zipname+'.sha256') if z and checksum else None, size=z.get('size') if z and checksum else None,
        format='exe' if zipname.endswith('.exe') else 'zip', notes=r.get('body') or 'See GitHub for release details.'))
config=dict(mode='github', repo=repo, releases=releases)
a.output.write_text('window.ROUTEX_SITE = '+json.dumps(config, ensure_ascii=True).replace('<','\\u003c')+';\n')
