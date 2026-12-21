#!/usr/bin/env python3
"""Verify PE32+ GUI x64 and resource contents without executing Windows code."""
import argparse, hashlib, struct
from pathlib import Path

def resources(path):
    b=Path(path).read_bytes(); u16=lambda i:struct.unpack_from('<H',b,i)[0];u32=lambda i:struct.unpack_from('<I',b,i)[0]
    assert b[:2]==b'MZ','DOS header';pe=u32(60);assert b[pe:pe+4]==b'PE\0\0','PE signature';assert u16(pe+4)==0x8664,'AMD64'
    n=u16(pe+6);opt=pe+24;assert u16(opt)==0x20b,'PE32+';assert u16(opt+68)==2,'Windows GUI subsystem'
    sections=[];start=opt+u16(pe+20)
    for i in range(n):
        s=start+40*i;vsize,rva,rawsize,raw=struct.unpack_from('<IIII',b,s+8);sections.append((rva,max(vsize,rawsize),raw,rawsize))
    def off(rva,size=1):
        for v,length,raw,rawsize in sections:
            if v<=rva and rva+size<=v+length and rva-v+size<=rawsize:return raw+rva-v
        raise AssertionError(f'Invalid RVA {rva:x}')
    rva,length=struct.unpack_from('<II',b,opt+112+8*2);assert rva and length;root=off(rva);found={}
    def walk(relative,keys):
        i=root+relative;count=u16(i+12)+u16(i+14)
        assert count<=256 and len(keys)<3
        for j in range(count):
            name,target=struct.unpack_from('<II',b,i+16+j*8);assert not name&0x80000000
            if target&0x80000000:walk(target&0x7fffffff,keys+(name,))
            else:
                assert len(keys)==2;data,size=struct.unpack_from('<II',b,root+target);pos=off(data,size);found[keys+(name,)]=b[pos:pos+size]
    walk(0,());return found

def main():
    p=argparse.ArgumentParser();p.add_argument('exe',type=Path);p.add_argument('--engine',type=Path);p.add_argument('--assets',type=Path);a=p.parse_args();r=resources(a.exe)
    engine=r[(10,200,1033)];assert engine[:2]==b'MZ'; pe=struct.unpack_from('<I',engine,60)[0];assert engine[pe:pe+4]==b'PE\0\0' and struct.unpack_from('<H',engine,pe+4)[0]==0x8664
    if a.engine:assert engine==a.engine.read_bytes(),'Embedded engine mismatch'
    assert (14,1,1033) in r and any(k[0]==3 for k in r)
    names=['routex-logo','sidebar-art','header-art','valorant-art','cs2-art','footer-art']
    if a.assets:
        for i,name in enumerate(names,100):
            p=a.assets/(name+'.bmp')
            if p.exists():assert r[(2,i,1033)]==p.read_bytes()[14:],name+' mismatch'
    assert all((2,i,1033) in r for i in [100,101,102,105]),'Required artwork missing'
    print(f'PE verified: x64 GUI, embedded engine {len(engine):,} bytes (SHA-256 {hashlib.sha256(engine).hexdigest()}), {sum(k[0]==2 for k in r)} embedded bitmaps and icon')
if __name__=='__main__':main()
