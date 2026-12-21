"""Publish a standalone executable plus detached integrity checksum; no ZIP of helper files."""
from pathlib import Path
import hashlib, shutil, subprocess, sys
root=Path(__file__).resolve().parents[1]; src=root/'RouteX.exe';out=root/'dist'/'RouteX.exe';out.parent.mkdir(exist_ok=True)
subprocess.run([sys.executable,str(root/'tools/verify_executable.py'),str(src)],check=True)
shutil.copyfile(src,out); digest=hashlib.sha256(out.read_bytes()).hexdigest();out.with_suffix('.exe.sha256').write_text(f'{digest}  {out.name}\n',encoding='ascii')
print(f'{out.name}: single portable executable, {out.stat().st_size:,} bytes; SHA-256 {digest}')
