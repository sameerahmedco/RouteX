"""Validate static HTML internal targets, page identifiers and script references."""
import sys
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import urlsplit, unquote
class Parser(HTMLParser):
    def __init__(self):super().__init__();self.ids=set();self.links=[];self.h1=0;self.errors=[]
    def handle_starttag(self,tag,attrs):
        a=dict(attrs)
        if 'id' in a:
            if a['id'] in self.ids:self.errors.append('Duplicate id '+a['id'])
            self.ids.add(a['id'])
        if tag=='h1':self.h1+=1
        for key in ('href','src'):
            if key in a:self.links.append(a[key])
root=Path(sys.argv[1]).resolve();pages={}
for p in root.glob('*.html'):
    parser=Parser();parser.feed(p.read_text());pages[p]=parser
    assert parser.h1==1,(p,'Expected exactly one h1')
    assert not parser.errors,(p,parser.errors)
assert len(pages)>=5,'Expected all five product pages'
count=0
for p,parser in pages.items():
    for u in parser.links:
        s=urlsplit(u)
        if s.scheme or s.netloc:continue
        target=(p.parent/unquote(s.path)).resolve() if s.path else p
        assert target.is_relative_to(root) and target.exists(),(p.name,u,'Missing target')
        if s.fragment and target in pages:assert s.fragment in pages[target].ids,(p.name,u,'Missing fragment')
        count+=1
print(f'{len(pages)} pages; {count} static relative references verified.')
