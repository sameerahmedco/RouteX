#!/usr/bin/env python3
"""Read-only preflight for a versioned RouteX source upload or release."""
import argparse
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
REQUIRED = (
    'README.md', 'PUBLISHING.md', 'LICENSE-NOTICE.md', 'SECURITY.md', '.gitignore',
    'VERSION', 'core/go.mod', 'core/native.go', 'native/main.cpp', 'RouteX.ico',
    'build-cross.sh', 'tools/build_desktop.py', 'tools/windows_smoke.ps1',
    'docs/index.html', 'docs/features.html', 'docs/guide.html', 'docs/releases.html',
    '.github/workflows/ci.yml', '.github/workflows/pages.yml', '.github/workflows/release.yml',
)


def verify(root: Path, tag: str | None = None) -> str:
    missing = [name for name in REQUIRED if not (root / name).is_file()]
    if missing:
        raise ValueError('Missing source files: ' + ', '.join(missing))
    version = (root / 'VERSION').read_text(encoding='ascii').strip()
    if not re.fullmatch(r'v[0-9]+\.[0-9]+\.[0-9]+-beta\.[0-9]+', version):
        raise ValueError('VERSION must contain a supported beta tag')
    if tag is not None and tag != version:
        raise ValueError(f'Tag {tag} does not match VERSION {version}')
    note = root / 'releases' / f'{version}.md'
    if not note.is_file() or not note.read_text(encoding='utf-8').startswith(f'# RouteX {version}\n'):
        raise ValueError(f'Missing or mismatched release notes: releases/{version}.md')
    readme = (root / 'README.md').read_text(encoding='utf-8')
    if f'releases/{version}.md' not in readme:
        raise ValueError('Update the README current release link to match VERSION')
    return version


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--tag', help='Require this tag to match VERSION')
    args = p.parse_args()
    try:
        version = verify(ROOT, args.tag)
    except (ValueError, OSError) as exc:
        p.exit(1, f'Release preflight failed: {exc}\n')
    print(f'RouteX {version}: source and release metadata preflight passed.')
    print('After committing and pushing your intended source changes, create a NEW unused tag:')
    print(f'  git tag -a {version} -m "RouteX {version}"')
    print(f'  git push origin {version}')
    print('No Git or GitHub changes were made. Review Windows runtime tests before publishing.')


if __name__ == '__main__':
    main()
