'use strict';
(() => {
  const cfg = window.ROUTEX_SITE || {mode:'source',repo:null,releases:[]};
  const el = (name, cls, text) => {const n = document.createElement(name); if(cls)n.className=cls;if(text!==undefined)n.textContent=text;return n;};
  const link = (label, href, cls='btn') => {const n=el('a',cls,label);n.href=href;return n;};
  const safe = (url) => typeof url==='string' && (url.startsWith('https://') || (cfg.mode==='offline' && /^downloads\/[A-Za-z0-9_.-]+$/.test(url)));
  const size = n => typeof n==='number' && n>0 ? (n/1048576).toFixed(1)+' MB' : '';
  const builds = Array.isArray(cfg.releases) ? cfg.releases : [];
  const ready = builds.find(r=>safe(r.download)&&safe(r.checksum));
  if (cfg.repo && /^https:\/\//.test(cfg.repo)) document.querySelectorAll('[data-repo]').forEach(a=>{a.href=cfg.repo+a.dataset.repo;a.hidden=false;});
  if (ready) {
    document.querySelectorAll('[data-download]').forEach(a=>{a.href=ready.download;a.textContent=ready.format==='exe'?'Download RouteX.exe ↓':'Download for Windows ↓';});
    document.querySelectorAll('[data-availability]').forEach(n=>n.textContent=ready.tag+' · '+(ready.prerelease?'Beta · ':'')+'Windows x64'+(size(ready.size)?' · '+size(ready.size):''));
  }
  const releaseCard=(r,brief=false)=>{
    const wrap=el('article','release');
    const head=el('div','release-head');const labels=el('div');
    labels.append(el('span','version',r.tag+(r.prerelease?' · Beta':'')),el('h3','',r.title||r.tag));
    head.append(labels,el('span','release-meta',r.date||''));wrap.append(head);
    const hasFiles=safe(r.download)&&safe(r.checksum);
    const info=hasFiles?(r.format==='exe'?'Windows x64 · single portable EXE':'Windows x64 · legacy ZIP')+(size(r.size)?' · '+size(r.size):''):'Runtime and checksum are not both available for this release.';
    wrap.append(el('p','muted',info));
    const actions=el('div','actions');
    if(hasFiles)actions.append(link(r.format==='exe'?'Download RouteX.exe ↓':'Download legacy ZIP ↓',r.download,'btn primary'),link('SHA-256 checksum',r.checksum));
    if(safe(r.url))actions.append(link('Release on GitHub ↗',r.url));
    if(brief)actions.append(link('All releases','releases.html#downloads'));
    wrap.append(actions);
    if(!brief && r.notes){const details=el('details');details.append(el('summary','','Release notes'),el('pre','',r.notes));wrap.append(details);}
    return wrap;
  };
  document.querySelectorAll('[data-latest]').forEach(n=>{if(ready)n.replaceWith(releaseCard(ready,true));});
  document.querySelectorAll('[data-release-status]').forEach(n=>n.textContent=cfg.mode==='offline'?'Offline preview · bundled beta artifact':builds.length?`${builds.length} published release${builds.length===1?'':'s'} · catalog refreshed at deployment`:'No public runtime release is listed yet.');
  document.querySelectorAll('[data-release-list]').forEach(n=>{
    if(builds.length){builds.forEach(r=>n.append(releaseCard(r)));return;}
    const box=el('div','empty');box.append(el('h3','','Release not published yet'),el('p','','The release workflow prepares a draft for owner review. Published releases and verified asset links appear here after deployment.'));
    if(cfg.repo)box.append(link('View GitHub Releases ↗',cfg.repo+'/releases'));n.append(box);
  });
})();
