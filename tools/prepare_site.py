"""Stage the site plus consolidated feature reference, without loose text files."""
import argparse, shutil, re, html
from pathlib import Path
root=Path(__file__).resolve().parents[1]
p=argparse.ArgumentParser();p.add_argument('--output',type=Path,required=True);a=p.parse_args()
a.output.mkdir(parents=True,exist_ok=True);shutil.copytree(root/'docs',a.output,dirs_exist_ok=True)
raw=(root/'manual/REFERENCE.md').read_text();parts=re.split(r'^## (.+)$',raw,flags=re.M);sections=[];nav=[]
for title,body in zip(parts[1::2],parts[2::2]):
    slug=title.lower().replace(' ','-');body=body.strip().removeprefix('```text').removesuffix('```').strip()
    nav.append(f'<a class="btn" href="#{slug}">{html.escape(title)}</a>')
    sections.append(f'<section class="section" id="{slug}"><div class="wrap"><h2>{html.escape(title)}</h2><pre style="white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.6">{html.escape(body)}</pre></div></section>')
title='Windows testing'; body=(root/'manual/WINDOWS-TESTING.md').read_text(); nav.append('<a class="btn" href="#windows-testing">Windows testing</a>'); sections.append(f'<section class="section" id="windows-testing"><div class="wrap"><h2>Windows device validation</h2><pre style="white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.6">{html.escape(body)}</pre></div></section>')
(a.output/'manual.html').write_text('<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Reference library — RouteX</title><link rel="stylesheet" href="style.css"><link rel="icon" href="mark.svg"></head><body><header class="top"><div class="wrap nav"><a class="brand" href="index.html">Route<b>X</b></a><nav class="navlinks"><a href="features.html">Features</a><a href="releases.html">Releases</a><a href="guide.html">Getting started</a></nav></div></header><main><section class="pagehead"><div class="wrap"><h1>Reference library.</h1><p class="lead">Detailed feature notes from earlier editions. Current RouteX is a single portable EXE; older multi-file packaging and installer instructions no longer apply.</p><div class="actions">'+''.join(nav)+'</div></div></section>'+''.join(sections)+'</main></body></html>',encoding='utf-8')
