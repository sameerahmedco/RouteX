#!/usr/bin/env python3
"""Build one native Windows x64 executable with the Go engine and artwork embedded.
Only optional server-administration tools are built separately, by explicit request.
"""
import argparse, os, shutil, subprocess, sys, tempfile
from pathlib import Path
root=Path(__file__).resolve().parents[1]
p=argparse.ArgumentParser();p.add_argument('--relay-tools',action='store_true');a=p.parse_args()
for tool in ['go','clang-cl','lld-link']:
    if not shutil.which(tool): raise SystemExit('Missing '+tool)
def run(*args,cwd=root,env=None): subprocess.run([str(x) for x in args],cwd=cwd,env=env,check=True)
env=dict(os.environ,CGO_ENABLED='0',GOARCH='amd64',GOOS='windows')
with tempfile.TemporaryDirectory(prefix='routex-build-') as tmp:
    t=Path(tmp); engine=t/'engine.exe'
    run('go','build','-trimpath','-ldflags','-s -w','-o',engine,'.',cwd=root/'core',env=env)
    resource=t/'resources.obj'
    run(sys.executable,root/'core/tools/make_icon.py',root/'RouteX.ico',resource,engine,root/'assets')
    libs=[]
    for name in ['kernel32','user32','gdi32','shell32','comdlg32','msvcrt','dwmapi','iphlpapi']:
        lib=t/(name+'.lib'); run('lld-link','/lib',f'/def:{root}/native/{name}.def','/machine:x64',f'/out:{lib}');libs.append(lib)
    obj=t/'main.obj';run('clang-cl','--target=x86_64-pc-windows-msvc','/c','/O2','/GS-','/Gs9999999','/GR-','/EHs-c-','/Zl',f'/Fo:{obj}',root/'native/main.cpp')
    exe=t/'RouteX.exe';run('lld-link','/subsystem:windows','/entry:entry','/nodefaultlib','/machine:x64','/stack:2097152,262144',f'/out:{exe}',obj,*libs,resource)
    run(sys.executable,root/'tools/verify_executable.py',exe,'--engine',engine,'--assets',root/'assets')
    out=root/'RouteX.exe';shutil.copyfile(exe,out)
    print(f'Built {out.name}: {out.stat().st_size:,} bytes',flush=True)
if a.relay_tools:
    dest=root/'dist'/'relay-tools';dest.mkdir(parents=True,exist_ok=True)
    for goos in ['windows','linux']:
        for name in ['routex-redundancy','routex-relay-pack']:
            suffix='.exe' if goos=='windows' else ''
            run('go','build','-trimpath','-ldflags','-s -w','-o',dest/(name+'-'+goos+'-amd64'+suffix),'./cmd/'+name,cwd=root/'core',env=dict(env,GOOS=goos))
