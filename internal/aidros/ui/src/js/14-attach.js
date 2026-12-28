const ATTACH_MAX = 1024*1024*1024;
const ATTACH_CHUNK = 8*1024*1024;
const UPLOAD_CHUNK_TIMEOUT_MS = 120000;
let ATTACH = [];
let ATTACH_SEQ = 0;

function fmtSize(n){
  if(n >= 1024*1024*1024) return (n/(1024*1024*1024)).toFixed(1)+' Go';
  if(n >= 1024*1024) return (n/(1024*1024)).toFixed(n >= 10*1024*1024 ? 0 : 1)+' Mo';
  if(n >= 1024) return Math.round(n/1024)+' Ko';
  return n+' o';
}
const IMG_RE=/\.(png|jpe?g|gif|webp|bmp|svg|avif|heic|heif)$/i;
function isImageName(n){ return IMG_RE.test(String(n||'')); }
function fileKind(name){
  const e=(String(name||'').split('.').pop()||'').toLowerCase();
  if(e==='pdf') return 'pdf';
  if(/^(zip|rar|7z|tar|gz|tgz|bz2|xz|zst)$/.test(e)) return 'archive';
  if(/^(mp3|wav|ogg|flac|m4a|aac|opus)$/.test(e)) return 'audio';
  if(/^(mp4|mov|mkv|webm|avi|m4v)$/.test(e)) return 'video';
  if(/^(xlsx?|csv|tsv|ods|numbers)$/.test(e)) return 'sheet';
  if(/^(docx?|odt|rtf|pages|pptx?|odp|key)$/.test(e)) return 'doc';
  if(/^(js|ts|jsx|tsx|py|go|rs|c|h|cpp|hpp|cs|java|kt|swift|rb|php|sh|ps1|bat|json|ya?ml|toml|xml|html?|css|sql|lua|ini|env)$/.test(e)) return 'code';
  if(/^(txt|md|log|rst)$/.test(e)) return 'text';
  return 'file';
}
const FILE_ICON_BODY = {
  file:'', text:'<path d="M9 13h6M9 17h6"/>', pdf:'<path d="M9 15h1.5a1.5 1.5 0 0 0 0-3H9v5"/><path d="M14 12v5"/>',
  doc:'<path d="M8.5 12.5l1 4.5 1.5-3.5 1.5 3.5 1-4.5"/>', sheet:'<path d="M8 12h8v6H8zM8 15h8M12 12v6"/>',
  code:'<path d="M10 12.5l-2 2 2 2M14 12.5l2 2-2 2"/>', archive:'<path d="M12 9v1M12 11.5v1M12 14v1"/><rect x="11" y="16" width="2" height="2.2" rx=".5"/>',
  audio:'<path d="M10 17.5v-5l5-1.5v5"/><circle cx="9" cy="17.5" r="1.2"/><circle cx="14" cy="16" r="1.2"/>',
  video:'<path d="M10.5 12.5v5l4-2.5z"/>'
};
function fileIconSvg(name){
  const k=fileKind(name);
  return '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/>'+(FILE_ICON_BODY[k]||'')+'</svg>';
}
function fileChip(name, size, opts){
  opts=opts||{};
  if(isImageName(name) && (opts.imgSrc || opts.imgPath)) return imageTile(name, size, opts);
  const chip=document.createElement('div');
  chip.className='chip-file'+(opts.cls?' '+opts.cls:'');
  const ic=document.createElement('span');
  ic.className='cf-icon'; ic.innerHTML=fileIconSvg(name);
  const n=document.createElement('span');
  n.className='cf-name'; n.textContent=name; n.title=opts.title||name;
  const s=document.createElement('span');
  s.className='cf-size'; s.textContent=opts.sizeText||fmtSize(size);
  chip.appendChild(ic); chip.appendChild(n); chip.appendChild(s);
  if(opts.onRemove) chip.appendChild(removeBtn(name, opts.onRemove));
  return chip;
}
function removeBtn(name, fn){
  const x=document.createElement('button');
  x.type='button'; x.className='cf-x'; x.innerHTML='<svg viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg>';
  x.title=t('attach.remove_title');
  x.setAttribute('aria-label',t('attach.remove_title')+' '+name);
  x.onclick=(e)=>{ e.stopPropagation(); fn(e); };
  return x;
}
function imageTile(name, size, opts){
  const tile=document.createElement('div');
  tile.className='img-tile'+(opts.cls?' '+opts.cls:'');
  tile.title=opts.title||name;
  tile.tabIndex=0; tile.setAttribute('role','button');
  tile.setAttribute('aria-label',t('lightbox.open_prefix')+name);
  const img=document.createElement('img');
  img.className='it-img'; img.alt=name; img.decoding='async'; img.draggable=false;
  img.dataset.name=name;
  if(opts.imgPath) img.dataset.path=opts.imgPath;
  img.onload=()=>tile.classList.add('loaded');
  img.onerror=()=>tileBroken(tile, name);
  tile.appendChild(img);
  const prog=document.createElement('div'); prog.className='it-prog'; tile.appendChild(prog);
  if(opts.onRemove) tile.appendChild(removeBtn(name, opts.onRemove));
  const open=()=>{ if(tile.classList.contains('loaded') && typeof openLightbox==='function') openLightbox(img); };
  tile.onclick=open;
  tile.onkeydown=(e)=>{ if(e.key==='Enter'||e.key===' '){ e.preventDefault(); open(); } };
  if(opts.imgFile){ img.dataset.full=opts.imgSrc||''; makeThumbURL(opts.imgFile).then(th=>{ if(th){ img.dataset.w=th.w; img.dataset.h=th.h; } img.src=(th&&th.url)?th.url:opts.imgSrc; }); }
  else if(opts.imgSrc) img.src=opts.imgSrc;
  else loadThumb(img, opts.imgPath, tile, name);
  return tile;
}
function tileBroken(tile, name){
  if(tile.classList.contains('broken')) return;
  tile.classList.add('broken');
  const f=document.createElement('div'); f.className='it-fallback';
  f.innerHTML=fileIconSvg(name)+'<span></span>'; f.lastChild.textContent=name;
  tile.appendChild(f);
}
function addMsgFiles(el, files){
  if(!el || !files || !files.length) return;
  const box=document.createElement('div');
  box.className='msg-files';
  if(files.filter(f=>isImageName(f.name)).length>1) box.classList.add('multi');
  for(const f of files) box.appendChild(fileChip(f.name, f.size, {title:f.name, imgPath:f.path||f.name}));
  el.parentNode.insertBefore(box, el);
  markEmptyMsg(el);
  return box;
}
function markEmptyMsg(el){
  const b=el&&el.querySelector('.body');
  if(b) el.classList.toggle('empty', b.textContent==='');
}
function hasMsgFiles(el){
  const p=el&&el.previousElementSibling;
  return !!(p&&p.classList.contains('msg-files'));
}
const DL_CHUNK = 8*1024*1024;   
function b64ToBytes(s){
  const bin=atob(s), out=new Uint8Array(bin.length);
  for(let i=0;i<bin.length;i++) out[i]=bin.charCodeAt(i);
  return out;
}
async function fetchFileB64(path, size, chip){
  const parts=[]; let off=0;
  do{
    const r=await jfetch('/api/chat/file?b64=1&len='+DL_CHUNK+'&offset='+off+'&path='+encodeURIComponent(path));
    const j=await r.json();
    if(!r.ok || !j.ok) throw new Error(j.error||('HTTP '+r.status));
    const bytes=b64ToBytes(j.data||'');
    parts.push(bytes);
    if(!bytes.length && !j.eof) throw new Error('transfert interrompu');
    off=(j.offset||0)+bytes.length;
    if(chip && size) chip.title=t('attach.download_progress_prefix')+Math.round(off*100/size)+t('attach.percent_suffix');
    if(j.eof) break;
  } while(off<size);
  return new Blob(parts);
}
async function getWorkspaceBlob(path){
  const m=await jfetch('/api/chat/file?meta=1&path='+encodeURIComponent(path));
  const meta=await m.json().catch(()=>({}));
  if(!m.ok || !meta.ok) throw new Error(meta.error||('HTTP '+m.status));
  if(meta.e2e || meta.remote) return await fetchFileB64(path, meta.size||0, null);
  const r=await jfetch('/api/chat/file?path='+encodeURIComponent(path));
  if(!r.ok) throw new Error('HTTP '+r.status);
  return await r.blob();
}
const WS_Q={run:0, wait:[]};
function wsQueued(fn){
  return new Promise((res,rej)=>{
    const go=()=>{ WS_Q.run++; fn().then(res,rej).finally(()=>{ WS_Q.run--; const n=WS_Q.wait.shift(); if(n) n(); }); };
    if(WS_Q.run<2) go(); else WS_Q.wait.push(go);
  });
}
async function getWorkspaceThumb(path){
  const once=async()=>{
    const r=await jfetch('/api/chat/file?thumb=560&path='+encodeURIComponent(path));
    const j=await r.json().catch(()=>({}));
    if(r.status===415) return null; 
    if(!r.ok || !j.ok) throw new Error(j.error||('HTTP '+r.status));
    return new Blob([b64ToBytes(j.data||'')], {type:j.mime||'image/jpeg'});
  };
  return wsQueued(async()=>{
    let b;
    try{ b=await once(); }catch(_){ b=await once(); }
    return b || await getWorkspaceBlob(path);
  });
}
function loadFullOnDemand(img){
  if(!img || img.dataset.full || !img.dataset.path || img._fullLoading) return;
  img._fullLoading=true;
  getWorkspaceBlob(img.dataset.path).then(b=>{
    img.dataset.full=URL.createObjectURL(b);
    if(typeof LB!=='undefined' && LB.open && LB.list && LB.list[LB.idx]===img && LB.img) LB.img.src=img.dataset.full;
  }).catch(()=>{}).finally(()=>{ img._fullLoading=false; });
}
async function loadThumb(img, path, tile, name){
  try{ img.src=URL.createObjectURL(await getWorkspaceThumb(path)); }
  catch(_){ if(tile) tileBroken(tile, name||path); else img.remove(); }
}
const THUMB_MAX = 560;
async function makeThumbURL(blob){
  if(typeof createImageBitmap!=='function' || !blob) return null;
  try{
    const bmp=await createImageBitmap(blob);
    const w=bmp.width, h=bmp.height;
    const s=Math.min(1, THUMB_MAX/Math.max(w,h));
    if(s>=1 && blob.size<400*1024){ if(bmp.close) bmp.close(); return {url:null, w, h}; }
    const cw=Math.max(1,Math.round(w*s)), ch=Math.max(1,Math.round(h*s));
    const cv=document.createElement('canvas'); cv.width=cw; cv.height=ch;
    cv.getContext('2d').drawImage(bmp, 0, 0, cw, ch);
    if(bmp.close) bmp.close();
    const type=/png|gif|webp/.test(blob.type||'') ? 'image/png' : 'image/jpeg';
    const out=await new Promise(res=>cv.toBlob(res, type, 0.85));
    return {url: out ? URL.createObjectURL(out) : null, w, h};
  }catch(_){ return null; }   
}
async function setThumb(img, blob){
  const full=URL.createObjectURL(blob);
  img.dataset.full=full;
  const th=await makeThumbURL(blob);
  if(th){ img.dataset.w=th.w; img.dataset.h=th.h; }
  img.src=(th && th.url) ? th.url : full;
}
async function downloadWorkspaceFile(path, name, a){
  if(a) a.classList.add('busy');
  const wasTitle=a?a.title:'';
  try{
    const m=await jfetch('/api/chat/file?meta=1&path='+encodeURIComponent(path));
    const meta=await m.json().catch(()=>({}));
    if(!m.ok || !meta.ok){
      toast(t('attach.download_failed_prefix')+(meta.error||('HTTP '+m.status))); return;
    }
    let blob;
    if(meta.e2e || meta.remote){
      blob=await fetchFileB64(path, meta.size||0, a);
    } else {
      const r=await jfetch('/api/chat/file?path='+encodeURIComponent(path));
      if(!r.ok){
        let msg='HTTP '+r.status; try{ msg=(await r.json()).error||msg; }catch(_){}
        toast(t('attach.download_failed_prefix')+msg); return;
      }
      blob=await r.blob();
    }
    const blobURL=URL.createObjectURL(blob);
    const link=document.createElement('a');
    link.href=blobURL; link.download=name||meta.name||'fichier';
    document.body.appendChild(link); link.click(); link.remove();
    setTimeout(()=>URL.revokeObjectURL(blobURL), 10000);
  }catch(e){ toast(t('attach.download_failed_prefix')+((e&&e.message)||t('attach.generic_error'))); }
  finally{ if(a){ a.classList.remove('busy'); a.title=wasTitle; } }
}
const MD_LINK_TITLE_RE = /\s+(["'])(?:(?!\1)[\s\S])*\1\s*$/;
function encodeMdLinkSpaces(text){
  return String(text).replace(/\]\(([^)\n]*)\)/g, (whole, target)=>{
    if(target.indexOf(' ')<0) return whole;                   
    if(/^[a-z][a-z0-9+.-]*:\/\//i.test(target)) return whole; 
    if(MD_LINK_TITLE_RE.test(target)) return whole;           
    return '](' + target.replace(/ /g, '%20') + ')';
  });
}
function fileLinkPath(href){
  if(!href) return '';
  let h=href.trim();
  if(/^(https?:|mailto:|tel:|data:|blob:|#)/i.test(h)) return '';
  h=h.replace(/^sandbox:/i,'').replace(/^file:\/\//i,'');
  try{ h=decodeURI(h); }catch(_){}
  h=h.replace(/\\/g,'/');
  const m=h.match(/(?:^|\/)(aidros-|jean-)?workspace\/(.+)$/);
  if(m) h=(m[1]?'aidros-workspace/':'')+m[2];
  h=h.replace(/^\/+/,'').replace(/^\.\//,'');
  if(!h || h.indexOf('..')>=0) return '';
  return h;
}
function markFileLinks(root){
  for(const a of root.querySelectorAll('a[href]')){
    const p=fileLinkPath(a.getAttribute('href'));
    if(!p) continue;
    if(isImageName(p)){
      const img=document.createElement('img');
      img.setAttribute('src', p); img.alt=a.textContent||p.split('/').pop();
      a.replaceWith(img);
      continue;
    }
    a.classList.add('filelink');
    a.removeAttribute('target');
    a.setAttribute('href','#');
    const name=p.split('/').pop();
    a.title=t('attach.download_title_prefix')+name;
    a.onclick=(e)=>{ e.preventDefault(); downloadWorkspaceFile(p, name, a); };
  }
}
const WS_IMG_CACHE = {}; 
function cssEsc(s){ try{ return CSS.escape(s); }catch(_){ return s.replace(/["\\]/g,'\\$&'); } }
function markWorkspaceImages(root){
  for(const img of root.querySelectorAll('img[src]')){
    const p=fileLinkPath(img.getAttribute('src'));
    if(!p){
      if(/^https?:/i.test(img.getAttribute('src')||'')){
        img.classList.add('chat-img'); img.loading='lazy'; img.referrerPolicy='no-referrer';
        if(!img._lb){ img._lb=true; img.addEventListener('click', ()=>{ if(img.naturalWidth && typeof openLightbox==='function') openLightbox(img); }); }
        if(!img._err){ img._err=true; img.addEventListener('error', ()=>{ img.style.display='none'; }); }
      }
      continue;
    }
    img.classList.add('chat-img');
    if(!img.getAttribute('alt')) img.alt=p.split('/').pop();
    img.dataset.path=p; img.dataset.name=p.split('/').pop();
    if(!img._lb){ img._lb=true; img.addEventListener('click', ()=>{ if(img.naturalWidth && typeof openLightbox==='function') openLightbox(img); }); }
    if(WS_IMG_CACHE[p]){ img.src=WS_IMG_CACHE[p]; continue; }
    img.removeAttribute('src');            
    img.setAttribute('data-wsimg', p);
    if(WS_IMG_CACHE[p+'\u0000loading']) continue; 
    WS_IMG_CACHE[p+'\u0000loading']=true;
    getWorkspaceThumb(p).then(blob=>{
      const url=URL.createObjectURL(blob); WS_IMG_CACHE[p]=url;
      document.querySelectorAll('img[data-wsimg="'+cssEsc(p)+'"]').forEach(i=>{ i.src=url; });
    }).catch(()=>{}).finally(()=>{ delete WS_IMG_CACHE[p+'\u0000loading']; });
  }
}
function attachListEl(){ return document.getElementById('attach-list'); }
const ATTACH_EL = new Map();
function renderAttach(){
  const el = attachListEl(); if(!el) return;
  if(typeof syncSendBtn==='function') syncSendBtn();
  const live=new Set(ATTACH.map(a=>a.id));
  for(const [id, node] of ATTACH_EL){
    if(live.has(id)) continue;
    ATTACH_EL.delete(id);
    node.classList.add('leaving');
    let done=false;
    const gone=()=>{ if(done) return; done=true; node.remove(); if(!ATTACH.length && !el.querySelector('.leaving')) el.classList.remove('show'); };
    node.addEventListener('animationend', gone, {once:true});
    setTimeout(gone, 400);   
  }
  if(ATTACH.length) el.classList.add('show');
  for(const a of ATTACH){
    let node=ATTACH_EL.get(a.id);
    if(!node){
      node=fileChip(a.name, a.size, {
        imgSrc: a.thumb, imgFile: a.file,
        onRemove: ()=>{ releaseThumbLater(a); ATTACH=ATTACH.filter(o=>o.id!==a.id); renderAttach(); }
      });
      node.classList.add('entering');
      node.addEventListener('animationend', ()=>node.classList.remove('entering'), {once:true});
      ATTACH_EL.set(a.id, node);
      el.appendChild(node);
    }
    node.classList.toggle('up', a.state==='up');
    node.classList.toggle('err', a.state==='err');
    node.title = a.error || a.name;
    const pct = a.state==='up' ? (a.size>ATTACH_CHUNK ? Math.round((a.sent||0)*100/a.size) : -1) : 100;
    node.style.setProperty('--p', Math.max(0,pct));
    node.classList.toggle('indet', pct<0);
    const sz=node.querySelector('.cf-size');
    if(sz) sz.textContent = a.state==='err' ? t('attach.failed') : (pct>=0 && a.state==='up') ? pct+t('attach.percent_suffix') : fmtSize(a.size);
  }
}
function releaseThumb(a){ if(a&&a.thumb){ try{ URL.revokeObjectURL(a.thumb); }catch(_){} a.thumb=null; } }
function releaseThumbLater(a){ const u=a&&a.thumb; if(!u) return; a.thumb=null; setTimeout(()=>{ try{ URL.revokeObjectURL(u); }catch(_){} }, 600); }
function clearAttach(){ for(const a of ATTACH) releaseThumbLater(a); ATTACH=[]; renderAttach(); }
function attachSent(){ return ATTACH.filter(a=>a.state==='ok').map(a=>({name:a.name,size:a.size,path:a.path})); }

function readAsBase64(file){
  return new Promise((res,rej)=>{
    const fr=new FileReader();
    fr.onload=()=>res(String(fr.result||''));
    fr.onerror=()=>rej(new Error('lecture impossible'));
    fr.readAsDataURL(file);
  });
}
async function sendChunk(payload){
  const ac=new AbortController();
  const timer=setTimeout(()=>ac.abort(), UPLOAD_CHUNK_TIMEOUT_MS);
  try{
    const r=await jfetch('/api/chat/upload',{
      method:'POST', headers:{'Content-Type':'application/json'},
      body:JSON.stringify(payload), signal:ac.signal
    });
    const j=await r.json().catch(()=>({}));
    if(!r.ok || !j.ok) throw new Error(j.error||('erreur '+r.status));
    return j;
  } finally { clearTimeout(timer); }
}
async function uploadAttach(a){
  a.state='up'; a.sent=0; renderAttach();
  try{
    let id='';
    let off=0;
    do{
      const end=Math.min(off+ATTACH_CHUNK, a.size);
      const data=await readAsBase64(a.file.slice(off, end));
      const last=end>=a.size;
      const j=await sendChunk({name:a.name, data:data, id:id, more:!last, size:(id?0:a.size)});
      if(j.id) id=j.id;
      off=end;
      a.sent=off; renderAttach();
      if(last){ a.path=j.path; }
    } while(off<a.size);
    a.state='ok'; a.file=null;   
  }catch(e){
    a.state='err'; a.error=(e&&e.message)||t('attach.failed');
    toast(t('attach.quote_open')+a.name+t('attach.quote_close')+' : '+a.error);
  }
  renderAttach();
}
function addFiles(files){
  for(const f of files||[]){
    if(f.size>ATTACH_MAX){ toast(t('attach.quote_open')+f.name+t('attach.quote_close')+t('attach.too_big_middle')+fmtSize(f.size)+t('attach.too_big_max')+fmtSize(ATTACH_MAX)); continue; }
    if(!f.size){ toast(t('attach.quote_open')+f.name+t('attach.quote_close')+t('attach.empty_middle')); continue; }
    const rec={id:++ATTACH_SEQ, name:f.name||t('attach.unnamed_file'), size:f.size, file:f, path:null, state:'queued'};
    if(isImageName(rec.name)){ try{ rec.thumb=URL.createObjectURL(f); }catch(_){} }
    ATTACH.push(rec);
  }
  renderAttach();
}
function onAttachPick(e){
  addFiles(e.target.files);
  e.target.value='';   
}
function onPaste(e){
  const items=(e.clipboardData&&e.clipboardData.files)||[];
  if(!items.length) return;
  e.preventDefault();
  addFiles(items);
}
let DRAG_DEPTH=0;
function dropVeil(on){
  const v=document.getElementById('dropveil'); if(v) v.classList.toggle('show', on);
}
function hasFiles(e){
  const dt=e.dataTransfer; if(!dt) return false;
  if(dt.types) for(const t of dt.types){ if(t==='Files') return true; }
  return false;
}
window.addEventListener('dragenter', e=>{ if(!hasFiles(e)) return; e.preventDefault(); DRAG_DEPTH++; dropVeil(true); });
window.addEventListener('dragover', e=>{ if(hasFiles(e)) e.preventDefault(); });
window.addEventListener('dragleave', e=>{ if(!hasFiles(e)) return; DRAG_DEPTH=Math.max(0,DRAG_DEPTH-1); if(!DRAG_DEPTH) dropVeil(false); });
window.addEventListener('drop', e=>{
  if(!hasFiles(e)) return;
  e.preventDefault(); DRAG_DEPTH=0; dropVeil(false);
  addFiles(e.dataTransfer.files);
});
async function attachPaths(){
  await Promise.all(ATTACH.filter(a=>a.state==='queued').map(uploadAttach));
  return ATTACH.filter(a=>a.state==='ok'&&a.path).map(a=>a.path);
}
renderAttach();
function aidrosLocalUI(){
  const h=location.hostname;
  return h==='localhost' || h==='127.0.0.1' || h==='::1' || h==='[::1]';
}
async function openExternalLink(href){
  if(aidrosLocalUI()){
    try{
      const ac=new AbortController(), timer=setTimeout(()=>ac.abort(),2000);
      const r=await jfetch('/api/open',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({url:href}),signal:ac.signal});
      clearTimeout(timer);
      const j=await r.json();
      if(j && j.ok) return;
      if(j && j.error) toast(j.error);
    }catch(_){}
  }
  window.open(href, '_blank', 'noopener');
}
document.addEventListener('click', (e)=>{
  if(e.defaultPrevented || e.button!==0) return;
  const a=e.target.closest && e.target.closest('a[href]'); if(!a) return;
  let u; try{ u=new URL(a.getAttribute('href'), location.href); }catch(_){ return; }
  if(!/^https?:$/.test(u.protocol) || u.origin===location.origin) return;
  e.preventDefault();
  openExternalLink(u.href);
}, true);
