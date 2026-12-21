#!/usr/bin/env python3
"""Exercise the actual compiled engine over redirected process pipes on Linux CI.
Windows-only features must return explicit dependency errors, never fake success.
No network probes, settings mutations or user data are involved.
"""
import json, os, pathlib, select, subprocess, tempfile
root=pathlib.Path(__file__).resolve().parents[1]
with tempfile.TemporaryDirectory(prefix='routex-pipe-') as tmp:
    tmp=pathlib.Path(tmp)
    exe=tmp/'engine'
    subprocess.run(['go','build','-trimpath','-o',str(exe),'.'],cwd=root/'core',check=True)
    state=tmp/'config';state.mkdir()
    env=dict(os.environ,XDG_CONFIG_HOME=str(state),APPDATA=str(state))
    p=subprocess.Popen([str(exe),'--native-pipe'],cwd=tmp,env=env,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE)
    checks=[('engine/info','protocol'),('profiles',list),('relay/active','state'),('free/list','routes'),('regional/catalog','public_key'),('history/status','enabled'),('compare/status','before'),('compare/after',None),('compare/export',None),('history/export',None),('activity/status','recovery'),('maintenance/status','interval'),('dns/status','managed'),('adapter/rss-status','managed'),('proxy/status','known'),('adapters',list),('pc/status',None),('games',None),('unknown-operation',None)]
    try:
        for i,(op,field) in enumerate(checks,1):
            p.stdin.write((json.dumps(dict(id=i,op=op,data={}))+'\n').encode());p.stdin.flush()
            if not select.select([p.stdout],[],[],20)[0]:raise AssertionError(f'{op} timed out')
            line=p.stdout.readline();assert line, f'{op}: engine closed pipe'
            r=json.loads(line);assert (r['id'],r['op'])==(i,op),r
            if field is None:
                assert r['status'] in (400,404,500),r
                assert all(r['data'].get(k) for k in ('error','code','hint')),r
            else:
                assert r['status']==200,r
                assert isinstance(r['data'],field) if isinstance(field,type) else field in r['data'],r
                if op=='engine/info':assert r['data']['protocol']==2 and r['data']['edition']=='performance-network',r
        # Exercise real local state writes over the compiled pipe. The config root
        # is temporary and no OS/network setting is changed.
        def call(op,data):
            global i
            i+=1
            p.stdin.write((json.dumps(dict(id=i,op=op,data=data))+'\n').encode());p.stdin.flush()
            assert select.select([p.stdout],[],[],20)[0],op
            r=json.loads(p.stdout.readline());assert (r['id'],r['op'])==(i,op),r
            assert r['status']==200,r
            return r['data']
        assert call('history/set',{'enabled':True})['enabled'] is True
        assert call('history/status',{})['enabled'] is True
        assert call('history/set',{'enabled':False})['enabled'] is False
        assert call('activity/set',{'paused':True})['paused'] is True
        assert call('activity/status',{})['paused'] is True
        assert call('activity/clear',{'confirm':True})['rows']==[]
        assert call('compare/clear',{'confirm':True})['before'] is None
        p.stdin.close();assert p.wait(timeout=20)==0
        err=p.stderr.read();assert not err,err
        print(f'Actual engine pipe integration: {i} sequential operations passed, including explicit unsupported-tool errors.')
    finally:
        if p.poll() is None:p.kill();p.wait()
