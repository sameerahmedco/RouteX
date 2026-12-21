"""Generate the Go Windows .syso icon resource from a multi-size ICO file.
Pure Python standard library, AMD64 COFF. Run from src: python tools/make_icon.py ../RouteX.ico routex_windows_amd64.syso
"""
import struct, sys
from pathlib import Path
pack=struct.pack
ico=Path(sys.argv[1]).read_bytes();reserved,typ,count=struct.unpack_from('<HHH',ico)
assert reserved==0 and typ==1 and 1<=count<=32
icons=[];group=bytearray(pack('<HHH',0,1,count))
for i in range(count):
    w,h,colors,r,planes,bits,size,offset=struct.unpack_from('<BBBBHHII',ico,6+16*i)
    data=ico[offset:offset+size];assert len(data)==size
    icons.append(data);group.extend(pack('<BBBBHHIH',w,h,colors,r,planes,bits,size,i+1))
# IMAGE_RESOURCE_DIRECTORY tree: type -> name -> language -> data entry.
# Two resource types: RT_ICON (3), RT_GROUP_ICON (14), language 1033.
rsrc=bytearray(); relocs=[]
def reserve(n):
    off=len(rsrc);rsrc.extend(b'\0'*n);return off
def put(off,fmt,*v):struct.pack_into(fmt,rsrc,off,*v)
def directory(ids):
    off=reserve(16+8*len(ids));put(off+12,'<HH',0,len(ids))
    for i,k in enumerate(ids):put(off+16+8*i,'<I',k)
    return off
def entry(off,i,target,sub):put(off+20+8*i,'<I',target|(0x80000000 if sub else 0))
resources={3:dict(enumerate(icons,1)),14:{1:bytes(group)}}
if len(sys.argv)==5:
    engine=Path(sys.argv[3]).read_bytes()
    if not engine.startswith(b'MZ'): raise ValueError('Engine is not a PE executable')
    resources[10]={200:engine}
    art=Path(sys.argv[4]); names=['routex-logo','sidebar-art','header-art','valorant-art','cs2-art','footer-art']
    bitmaps={}
    for i,name in enumerate(names,100):
        p=art/(name+'.bmp')
        if p.exists():
            data=p.read_bytes()
            if not data.startswith(b'BM'): raise ValueError(f'Invalid bitmap: {p}')
            bitmaps[i]=data[14:] # RT_BITMAP stores the DIB without the file header
    resources[2]=bitmaps
elif len(sys.argv)!=3: raise SystemExit('Usage: make_icon.py ICON OUT [ENGINE ASSETS]')
root=directory(sorted(resources));leaves=[]
for ti,kind in enumerate(sorted(resources)):
    items=resources[kind]; node=directory(sorted(items));entry(root,ti,node,True)
    for i,key in enumerate(sorted(items)):
        data=items[key]
        lang=directory([1033]);entry(node,i,lang,True)
        de=reserve(16);entry(lang,0,de,False);leaves.append((de,data))
for de,data in leaves:
    if len(rsrc)%4:reserve(4-len(rsrc)%4)
    off=len(rsrc);rsrc.extend(data);put(de,'<IIII',off,len(data),0,0);relocs.append(de)
# One .rsrc section, one static section symbol, ADDR32NB relocations.
raw=60;rp=raw+len(rsrc);sp=rp+10*len(relocs)
header=pack('<HHIIIHH',0x8664,1,0,sp,1,0,0)
section=pack('<8sIIIIIIHHI',b'.rsrc\0\0\0',0,0,len(rsrc),raw,rp,0,len(relocs),0,0x40300040)
rel=b''.join(pack('<IIH',off,0,3) for off in relocs)
sym=pack('<8sIhHBB',b'.rsrc\0\0\0',0,1,0,3,0)
Path(sys.argv[2]).write_bytes(header+section+rsrc+rel+sym+pack('<I',4))
