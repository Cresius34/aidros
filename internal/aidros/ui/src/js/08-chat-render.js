let stickyBottom = true;
let CHAT_TARGET=null;
const chatEl = () => CHAT_TARGET || document.getElementById('chat');
function isNearBottom(){
  const c = chatEl();
  return c.scrollHeight - c.scrollTop - c.clientHeight < 60;
}
function syncGutter(){
  const chat=document.getElementById('chat'); if(!chat) return;
  const g=Math.max(0,(chat.offsetWidth-chat.clientWidth)/2);
  document.documentElement.style.setProperty('--sbw', g+'px');
}
addEventListener('resize', syncGutter);
addEventListener('DOMContentLoaded', syncGutter);
function syncComposerPad(){
  const comp=document.getElementById('composer'); if(!comp) return;
  document.documentElement.style.setProperty('--composer-h', comp.offsetHeight+'px');
  scrollMaybe();
}
function initComposerPad(){
  syncComposerPad();
  const comp=document.getElementById('composer');
  if(comp && window.ResizeObserver && !comp._roPad){ comp._roPad=new ResizeObserver(syncComposerPad); comp._roPad.observe(comp); }
  setTimeout(syncComposerPad, 300);
  setTimeout(syncComposerPad, 1200);
}
addEventListener('resize', syncComposerPad);
addEventListener('orientationchange', syncComposerPad);
addEventListener('DOMContentLoaded', initComposerPad);
addEventListener('load', initComposerPad);
addEventListener('pageshow', initComposerPad); 

let _scrollRAF = 0;
let TOUCHING = false, _touchEnd = 0, _touchStart = 0;
const TOUCH_GRACE = 350;
function touchHold(){
  const now = performance.now();
  if(TOUCHING) return now - _touchStart < 8000;
  return now - _touchEnd < TOUCH_GRACE;
}
(function(){
  const on = ()=>{ TOUCHING = true; _touchStart = performance.now(); };
  const off = ()=>{ TOUCHING = false; _touchEnd = performance.now(); if(stickyBottom) setTimeout(()=>scrollMaybe(), TOUCH_GRACE + 20); };
  document.addEventListener('touchstart', on, {passive:true, capture:true});
  document.addEventListener('touchend', off, {passive:true, capture:true});
  document.addEventListener('touchcancel', off, {passive:true, capture:true});
})();
const FOLLOW_TAU = 110, FOLLOW_MAX = 400;
let _followLast = 0;
function followStep(ts){
  _scrollRAF = 0;
  const c = chatEl(); if(!c) return;
  const sb = document.getElementById('scrollbtn');
  if(sb) sb.classList.toggle('show', !stickyBottom);
  if(!stickyBottom){ _followLast = 0; return; }
  if(touchHold()){ _followLast = 0; _scrollRAF = requestAnimationFrame(followStep); return; }
  const target = c.scrollHeight - c.clientHeight;
  let cur = c.scrollTop, diff = target - cur;
  if(diff <= 1){ _followLast = 0; return; }
  if(diff > FOLLOW_MAX){ cur = target - FOLLOW_MAX; diff = FOLLOW_MAX; }
  const dt = _followLast ? Math.min(64, ts - _followLast) : 16; _followLast = ts;
  const step = Math.max(1, diff * (1 - Math.exp(-dt / FOLLOW_TAU)));
  c.scrollTop = Math.min(target, cur + step);
  _scrollRAF = requestAnimationFrame(followStep);
}
function scrollMaybe(force){
  if(REPLAYING && !force) return;
  if(_scrollRAF) return;                 
  _scrollRAF = requestAnimationFrame(followStep);
}
function jumpBottom(){
  stickyBottom = true;
  if(_scrollRAF){ cancelAnimationFrame(_scrollRAF); _scrollRAF = 0; }
  const c = chatEl(); if(c) c.scrollTop = c.scrollHeight - c.clientHeight;
  const sb = document.getElementById('scrollbtn'); if(sb) sb.classList.remove('show');
}
document.addEventListener('DOMContentLoaded', ()=>{
  const c = chatEl();
  let lastTop = c.scrollTop;
  c.addEventListener('scroll', ()=>{
    const up = c.scrollTop < lastTop - 2; lastTop = c.scrollTop;
    if(isNearBottom()) stickyBottom = true; else if(up) stickyBottom = false;
    maybeLoadOlder(); 
    document.getElementById('scrollbtn').classList.toggle('show', !stickyBottom);
  });
});

const ICONS = {
  brain:'<path d="M12 5a3 3 0 1 0-5.997.142 4 4 0 0 0-2.526 5.77 4 4 0 0 0 .556 6.588A4 4 0 1 0 12 18Z"/><path d="M12 5a3 3 0 1 1 5.997.142 4 4 0 0 1 2.526 5.77 4 4 0 0 1-.556 6.588A4 4 0 1 1 12 18Z"/><path d="M15 13a4.5 4.5 0 0 1-3-4 4.5 4.5 0 0 1-3 4"/>',
  terminal:'<polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/>',
  file:'<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/>',
  edit:'<path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z"/>',
  search:'<circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>',
  globe:'<circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>',
  db:'<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M21 12c0 1.66-4 3-9 3s-9-1.34-9-3"/><path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5"/>',
  clock:'<circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/>',
  calendar:'<rect x="3" y="4" width="18" height="18" rx="2"/><line x1="3" y1="9" x2="21" y2="9"/><line x1="8" y1="2" x2="8" y2="6"/><line x1="16" y1="2" x2="16" y2="6"/>',
  trend:'<path d="M4 19V5"/><path d="M4 19h16"/><polyline points="7 15 11 11 14 13 19 7"/>',
  image:'<rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="8.5" cy="8.5" r="1.5"/><polyline points="21 15 16 10 5 21"/>',
  monitor:'<rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/>',
  plug:'<path d="M9 2v6"/><path d="M15 2v6"/><path d="M6 8h12v3a6 6 0 0 1-6 6 6 6 0 0 1-6-6z"/><path d="M12 17v5"/>',
  app:'<rect x="3" y="3" width="7" height="7" rx="2"/><rect x="14" y="3" width="7" height="7" rx="2"/><rect x="3" y="14" width="7" height="7" rx="2"/><rect x="14" y="14" width="7" height="7" rx="2"/>',
  wrench:'<path d="M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18v3h3l6.3-6.3a4 4 0 0 0 5.4-5.4l-2.8 2.8-2-2 2.8-2.8z"/>',
};
function iconSvg(key){
  const p = ICONS[key] || ICONS.wrench;
  return '<svg class="ic" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">'+p+'</svg>';
}
function roleIcon(role){ return role==='reasoning' ? 'brain' : role==='tool' ? 'wrench' : ''; }
function roleLabel(role){
  if(role==='reasoning') return t('chat.reasoning_in_progress');
  if(role==='tool') return t('chat.tool_ellipsis');
  return role;
}
function setIcon(el, key){ const s=el&&el.querySelector('.label .ic-slot'); if(s) s.innerHTML = key ? iconSvg(key) : ''; }
function addMsg(role, text){
  const el=document.createElement('div');
  el.className='msg '+role;
  const collapsible = (role==='reasoning' || role==='tool');
  const labelHTML='<span class="label"><span class="ic-slot"></span><span class="txt"></span></span>';
  if(collapsible){
    el.classList.add('collapsible');
    if(!(typeof REPLAYING!=='undefined' && REPLAYING)) el.classList.add('working');
    el.innerHTML=labelHTML+'<div class="bodywrap"><div class="body"></div></div>';
    el.querySelector('.label').onclick=()=>toggleCollapse(el);
  } else {
    el.innerHTML=labelHTML+'<div class="body"></div>';
  }
  setIcon(el, roleIcon(role));
  setLabel(el, roleLabel(role));
  el.querySelector('.body').textContent=text;
  chatEl().appendChild(el);
  scrollMaybe();
  return el;
}
function addTyping(){
  const el=document.createElement('div');
  el.className='msg assistant typing';
  el.innerHTML='<span class="dot"></span>';
  chatEl().appendChild(el); scrollMaybe();
  return el;
}
function collapseBody(el){
  const bw=el.querySelector('.bodywrap'); if(!bw || el.classList.contains('collapsed')) return;
  bw.style.height = bw.scrollHeight+'px';   
  bw.style.width  = bw.scrollWidth+'px';
  void bw.offsetHeight;                      
  el.classList.add('collapsed');
  bw.style.height = '0px';                    
  bw.style.width  = '0px';
}
function expandBody(el){
  const bw=el.querySelector('.bodywrap'); if(!bw) return;
  el.classList.remove('collapsed');
  bw.style.height=''; bw.style.width='';      
  const h=bw.scrollHeight, w=bw.scrollWidth;
  bw.style.height='0px'; bw.style.width='0px';
  void bw.offsetHeight;
  bw.style.height=h+'px'; bw.style.width=w+'px';
  const done=e=>{ if(e.propertyName!=='height') return; bw.style.height=''; bw.style.width=''; bw.removeEventListener('transitionend',done); };
  bw.addEventListener('transitionend',done);
}
function toggleCollapse(el){ el.classList.contains('collapsed') ? expandBody(el) : collapseBody(el); }
function collapseAll(list){ for(const el of list){ if(el) collapseBody(el); } list.length=0; }
function collapseInstant(el){
  const bw=el.querySelector('.bodywrap'); if(!bw) return;
  el.classList.add('collapsed');
  bw.style.transition='none';
  bw.style.height='0px'; bw.style.width='0px';
  requestAnimationFrame(()=>{ bw.style.transition=''; });
}
function setLabel(el, text){
  const lab=el.querySelector('.label'); if(!lab) return;
  const txt=lab.querySelector('.txt');
  if(txt) txt.textContent=text; else lab.textContent=text;
}
function setLabelCounts(el, add, del){
  const lab=el.querySelector('.label');
  lab.querySelectorAll('.diff-count').forEach(n=>n.remove());
  const cnt=document.createElement('span'); cnt.className='diff-count';
  if(add) cnt.appendChild(Object.assign(document.createElement('span'),{className:'a',textContent:'+'+add}));
  if(add && del) cnt.appendChild(document.createTextNode(' '));
  if(del) cnt.appendChild(Object.assign(document.createElement('span'),{className:'d',textContent:'-'+del}));
  lab.appendChild(cnt);
}
function setStats(el, text){
  if(!el) return;
  let s = el.querySelector(':scope > .statline');
  if(!s){
    s=document.createElement('div'); s.className='statline';
    if(!(typeof REPLAYING!=='undefined' && REPLAYING)) s.classList.add('statline-in');
    el.appendChild(s);
  }
  s.textContent = text;
}
function bodyOf(el){ return el.querySelector('.body'); }
const MD_SEP_ROW = /^\s*\|?\s*:?-{2,}/;
function streamSafe(s){
  const fences = (s.match(/^\s*(```|~~~)/gm) || []).length;
  if(fences % 2) return s;
  const lines = s.split('\n');
  let last = lines.pop();
  if(/^\s*\|/.test(last)) last = '';
  let k = lines.length;
  while(k > 0 && /^\s*\|/.test(lines[k-1])) k--;
  if(k < lines.length && !lines.slice(k).some(l => MD_SEP_ROW.test(l))) lines.length = k;
  const t = last.trimStart();
  if(/^(#{1,6}|[-*+]|\d+[.)]|>)\s*$/.test(t)) last = '';
  else if(last){
    last = last.replace(/(\*{1,3}|_{1,2}|`)$/, m => {
      const before = last.slice(0, -m.length);
      return (before.split(m).length - 1) % 2 ? m : '';
    });
    const sp = /\s*$/.exec(last)[0]; last = last.slice(0, last.length - sp.length);
    if(((last.match(/\*\*/g) || []).length) % 2 && /\*\*\S(?:(?!\*\*).)*$/.test(last)) last += '**';
    const single = last.replace(/\*\*/g, '');
    if(((single.match(/\*/g) || []).length) % 2 && /\*\S[^*]*$/.test(single)) last += '*';
    if(((last.match(/`/g) || []).length) % 2) last += '`';
    last += sp;
    if(/^(#{1,6}|[-*+]|\d+[.)]|>)\s*$/.test(last.trimStart())) last = '';
  }
  lines.push(last);
  return lines.join('\n');
}
const WORD_IN_MS = 450;       
const REVEAL_MAX_LAG = 250;   
function textLenNoBtn(node){
  if(node.nodeType===3) return node.data.length;
  if(node.nodeType!==1 || node.tagName==='BUTTON') return 0;
  let L=0; const w=document.createTreeWalker(node, NodeFilter.SHOW_TEXT, {acceptNode:(t)=>t.parentElement.closest('button') ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT});
  while(w.nextNode()) L+=w.currentNode.data.length;
  return L;
}
function visibleLen(root){
  const w = textWalker(root); let pos = 0, L = 0;
  while(w.nextNode()){ const d = w.currentNode.data, m = /\S\s*$/.exec(d); if(m) L = pos + m.index + 1; pos += d.length; }
  return L;
}
function textWalker(root){
  return document.createTreeWalker(root, NodeFilter.SHOW_TEXT, {acceptNode:(t)=>t.parentElement.closest('button') ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT});
}
function holdPartialWord(s, minStart){
  const m = /\S+$/.exec(s);
  return (!m || m[0].length > 40 || m.index < (minStart||0)) ? s : s.slice(0, m.index);
}
function revealState(b){
  return b._rv || (b._rv = {marks:[], len:visibleLen(b), nextT:0, mspw:40, lastR:0});
}
function revealAt(st, j){
  let t = null;
  for(const m of st.marks){ if(m.from<=j) t=m.t; else break; }
  return t;
}
function planReveal(b, st, now){
  const starts = [];
  const w = textWalker(b); let pos = 0, L = 0;
  while(w.nextNode()){
    const d = w.currentNode.data;
    for(const m of d.matchAll(/\S+/g)){
      const at = pos + m.index;
      if(at >= st.len) starts.push(at);
      L = at + m[0].length;
    }
    pos += d.length;
  }
  if(L < st.len){ st.marks = st.marks.filter(m => m.from < L); st.len = L; return; }
  st.len = L;
  if(!starts.length) return;
  const dt = st.lastR ? Math.min(now - st.lastR, 400) : 0; st.lastR = now;
  if(dt > 0) st.mspw = st.mspw*0.7 + (dt / starts.length)*0.3;
  let t = st.nextT;
  starts.forEach((at, i) => {
    const behind = Math.max(0, t - now);            
    const step = behind > st.mspw ? st.mspw*0.5 : st.mspw;
    t = Math.min(Math.max(now, t + (i || st.marks.length ? step : 0)), now + REVEAL_MAX_LAG);
    st.marks.push({from: at, t});
  });
  st.nextT = t;
  while(st.marks.length > 1 && st.marks[1].t + WORD_IN_MS < now) st.marks.shift();
}
function wrapReveal(root, offset, st, now){
  const w = textWalker(root), nodes = [];
  while(w.nextNode()) nodes.push(w.currentNode);
  let pos = offset;
  for(const tn of nodes){
    const d = tn.data, start = pos; pos += d.length;
    if(!st.marks.length || pos <= st.marks[0].from) continue;
    const frag = document.createDocumentFragment(); let plain = '', any = false;
    for(const m of d.matchAll(/\S+\s*|\s+/g)){
      const t = /\S/.test(m[0]) ? revealAt(st, start + m.index) : null;
      if(t === null || now - t >= WORD_IN_MS){ plain += m[0]; continue; }
      if(plain){ frag.appendChild(document.createTextNode(plain)); plain = ''; }
      const sp = document.createElement('span');
      sp.className = 'wi'; sp.style.animationDelay = Math.round(t - now) + 'ms'; sp.dataset.t = Math.round(t);
      sp.textContent = m[0]; frag.appendChild(sp); any = true;
    }
    if(!any) continue;
    if(plain) frag.appendChild(document.createTextNode(plain));
    tn.replaceWith(frag);
  }
}
function renderBody(el, text, tail){
  const b=bodyOf(el);
  const live = tail === true || tail === 'idle';
  const anim = !!tail;
  const st = anim ? revealState(b) : null;
  const tmp=document.createElement('div');
  if(tail === 'idle') el._idleAt = text.length;
  else if(el._idleAt > text.length) el._idleAt = 0;   
  tmp.innerHTML=md(encodeMdLinkSpaces(live ? streamSafe(tail === 'idle' ? text : holdPartialWord(text, el._idleAt)) : text));
  const keys=[...tmp.childNodes].map(n=>n.nodeType===1 ? n.outerHTML : n.nodeType+':'+n.textContent);
  const prev=b._blk, ok=prev && b.childNodes.length===prev.length && b.firstChild===b._blkFirst;
  let k=0;
  if(ok) while(k<keys.length && k<prev.length && keys[k]===prev[k]) k++;
  while(b.childNodes.length>k) b.lastChild.remove();
  for(let i=0;i<k;i++) tmp.removeChild(tmp.firstChild);
  markNotices(tmp); addCopyButtons(tmp); markFileLinks(tmp); markWorkspaceImages(tmp);
  let offset = 0; for(const n of b.childNodes) offset += textLenNoBtn(n);
  const fresh = [...tmp.childNodes];
  while(tmp.firstChild) b.appendChild(tmp.firstChild);
  b._blk=keys; b._blkFirst=b.firstChild;
  if(anim){
    const now = performance.now();
    planReveal(b, st, now);
    for(const n of fresh){ const len = textLenNoBtn(n); if(n.nodeType===1) wrapReveal(n, offset, st, now); offset += len; }
    for(const n of fresh){
      if(n.nodeType!==1) continue;
      for(const li of (n.tagName==='LI' ? [n] : n.querySelectorAll('li'))){
        const tw = textWalker(li); let first; while((first = tw.nextNode()) && !/\S/.test(first.data));
        const sp = first && first.parentElement.closest('span.wi');
        const d = sp && li.contains(sp) ? parseFloat(sp.style.animationDelay) || 0 : 0;
        if(d > 0){ li.classList.add('li-wait'); setTimeout(()=>li.classList.remove('li-wait'), d + 60); }
      }
    }
  }
  scrollMaybe();
}
function bodyLineCount(s){ s=String(s).replace(/\r\n/g,'\n').replace(/\n$/,''); return s ? s.split('\n').length : 0; }
function renderToolMsg(el, tu){
  el._tu=tu; el.dataset.tool=tu.name||''; 
  const META = {
    bash:       {ico:'terminal', lbl:t('chat.tool.bash_lbl'),            head:t('chat.tool.bash_head')},
    write:      {ico:'file',     lbl:t('chat.tool.write_lbl'),           head:t('chat.tool.write_head')},
    edit:       {ico:'edit',     lbl:t('chat.tool.edit_lbl'),            head:t('chat.tool.edit_head')},
    web_search: {ico:'search',   lbl:t('chat.tool.web_search_lbl'),      head:t('chat.tool.web_search_head')},
    web_images: {ico:'search',   lbl:t('chat.tool.web_images_lbl'),      head:t('chat.tool.web_images_head')},
    web_open:   {ico:'globe',    lbl:t('chat.tool.web_open_lbl'),        head:t('chat.tool.web_open_head')},
    web_read:   {ico:'globe',    lbl:t('chat.tool.web_read_lbl'),        head:t('chat.tool.web_read_head')},
    web_grep:   {ico:'globe',    lbl:t('chat.tool.web_grep_lbl'),        head:t('chat.tool.web_grep_head')},
    mem_search: {ico:'db',       lbl:t('chat.tool.mem_search_lbl'),      head:t('chat.tool.mem_search_head')},
    mem_read:   {ico:'db',       lbl:t('chat.tool.mem_read_lbl'),        head:t('chat.tool.mem_read_head')},
    mem_add:    {ico:'db',       lbl:t('chat.tool.mem_add_lbl'),         head:t('chat.tool.mem_add_head')},
    mem_edit:   {ico:'db',       lbl:t('chat.tool.mem_edit_lbl'),        head:t('chat.tool.mem_edit_head')},
    mem_delete: {ico:'db',       lbl:t('chat.tool.mem_delete_lbl'),      head:t('chat.tool.mem_delete_head')},
    recall:       {ico:'db',     lbl:t('chat.tool.recall_lbl'),          head:t('chat.tool.recall_head')},
    recall_search:{ico:'db',     lbl:t('chat.tool.recall_search_lbl'),   head:t('chat.tool.recall_search_head')},
    task_list:  {ico:'clock',    lbl:t('chat.tool.task_list_lbl'),       head:t('chat.tool.task_list_head')},
    task_create:{ico:'clock',    lbl:t('chat.tool.task_create_lbl'),     head:t('chat.tool.task_create_head')},
    task_update:{ico:'clock',    lbl:t('chat.tool.task_update_lbl'),     head:t('chat.tool.task_update_head')},
    task_delete:{ico:'clock',    lbl:t('chat.tool.task_delete_lbl'),     head:t('chat.tool.task_delete_head')},
    see_image:  {ico:'image',    lbl:t('chat.tool.see_image_lbl'),       head:t('chat.tool.see_image_head')},
    browser_open:      {ico:'globe',  lbl:t('chat.tool.browser_open_lbl'),         head:t('chat.tool.cu_head')},
    browser_snapshot:  {ico:'globe',  lbl:t('chat.tool.browser_snapshot_lbl'),     head:t('chat.tool.cu_head')},
    browser_find:      {ico:'search', lbl:t('chat.tool.browser_find_lbl'),         head:t('chat.tool.cu_head')},
    browser_click:     {ico:'globe',  lbl:t('chat.tool.browser_click_lbl'),        head:t('chat.tool.cu_head')},
    browser_click_xy:  {ico:'globe',  lbl:t('chat.tool.browser_click_xy_lbl'),     head:t('chat.tool.cu_head')},
    browser_type:      {ico:'edit',   lbl:t('chat.tool.browser_type_lbl'),         head:t('chat.tool.cu_head')},
    browser_key:       {ico:'globe',  lbl:t('chat.tool.browser_key_lbl'),          head:t('chat.tool.cu_head')},
    browser_scroll:    {ico:'globe',  lbl:t('chat.tool.browser_scroll_lbl'),       head:t('chat.tool.cu_head')},
    browser_screenshot:{ico:'image',  lbl:t('chat.tool.browser_screenshot_lbl'),   head:t('chat.tool.cu_head')},
    machines_list:{ico:'monitor', lbl:t('chat.tool.machines_list_lbl'),  head:t('chat.tool.machines_list_head')},
    machines_use: {ico:'monitor', lbl:t('chat.tool.machines_use_lbl'),   head:t('chat.tool.machines_use_head')},
    tracker:    {ico:'trend',     lbl:t('chat.tool.tracker_lbl'),        head:t('chat.tool.tracker_head')},
    app:        {ico:'app',       lbl:appToolActLabel(tu.label), head:'app'},
  };
  let meta = META[tu.name];
  if(!meta && tu.name && tu.name.indexOf('mcp__')===0){
    const parts = tu.name.slice(5).split('__');
    const server = parts.shift() || 'mcp';
    const tool = parts.join('__') || tu.name;
    meta = {ico:'plug', lbl: tool, head: server};
  }
  meta = meta || {ico:'wrench', lbl:t('chat.tool.fallback_lbl'), head:t('chat.tool.fallback_head')};
  setIcon(el, meta.ico);
  let lbl = meta.lbl;
  if(tu.desc){ lbl = tu.desc; el.classList.add('has-desc'); }
  if(tu.desc && MODE===MODE_VAL){ setLabel(el, lbl); return; }
  const realChars = tu.result_chars || (tu.result ? tu.result.length : 0);
  if(realChars){ lbl += '  ·  ' + Math.max(1, Math.round(realChars/4)) + ' ' + t('chat.tok_unit'); }
  setLabel(el, lbl);
  let add=0, del=0;
  if(tu.added!=null || tu.removed!=null){ add=tu.added||0; del=tu.removed||0; }
  else if(tu.diff && tu.diff.length){ tu.diff.forEach(l=>{ if(l.op==='+') add++; else if(l.op==='-') del++; }); }
  else if(tu.body){ add=bodyLineCount(tu.body); }
  if(add||del) setLabelCounts(el, add, del);
  const body=bodyOf(el); body.innerHTML='';
  if(tu.label){
    const pre=document.createElement('pre'); pre.className='tool-cmd';
    const code=document.createElement('code'); code.textContent=tu.label;
    if(tu.typing){ const car=document.createElement('span'); car.className='tool-caret'; car.textContent='▋'; code.appendChild(car); }
    pre.appendChild(code); body.appendChild(pre);
  }
  if(tu.body && !(tu.diff && tu.diff.length)){
    const lines=tu.body.split('\n');
    const sub=document.createElement('div'); sub.className='tool-sub';
    sub.textContent=t('chat.writing_in_progress'); 
    body.appendChild(sub);
    const pre=document.createElement('pre'); pre.className='diff live';
    lines.forEach((t,i)=>{
      const ln=document.createElement('span');
      ln.className='dl add'+(i===lines.length-1?' fresh':'');
      ln.appendChild(Object.assign(document.createElement('span'),{className:'op',textContent:'+'}));
      ln.appendChild(Object.assign(document.createElement('span'),{className:'tx',textContent:t}));
      if(i===lines.length-1 && tu.typing){
        const car=document.createElement('span'); car.className='tool-caret'; car.textContent='▋';
        ln.appendChild(car);
      }
      pre.appendChild(ln);
    });
    body.appendChild(pre);
    pre.scrollTop = pre.scrollHeight;
  }
  if(tu.diff && tu.diff.length){
    const sub=document.createElement('div'); sub.className='tool-sub';
    sub.textContent=t('chat.modifications'); 
    body.appendChild(sub);
    const pre=document.createElement('pre'); pre.className='diff';
    tu.diff.forEach(l=>{
      const ln=document.createElement('span');
      ln.className='dl'+(l.op==='+'?' add':l.op==='-'?' del':'');
      ln.appendChild(Object.assign(document.createElement('span'),{className:'op',textContent:(l.op==='+'?'+':l.op==='-'?'−':'')}));
      ln.appendChild(Object.assign(document.createElement('span'),{className:'tx',textContent:l.text}));
      pre.appendChild(ln);
    });
    body.appendChild(pre);
  }
  const hasResult = tu.result!==undefined && tu.result!=='';
  if(hasResult){
    const sub=document.createElement('div'); sub.className='tool-sub'; sub.textContent=t('chat.response');
    body.appendChild(sub);
    const pre=document.createElement('pre');
    const code=document.createElement('code');
    const preview=tu.result, rid=tu.result_id, PREVIEW=1600;
    if(rid){
      code.textContent=preview+'…';
      pre.appendChild(code);
      const more=document.createElement('button');
      more.className='tool-more'; more.type='button'; more.textContent=t('chat.show_more');
      let full=null, open=false;
      more.onclick=async(e)=>{ e.stopPropagation();
        if(full===null){
          more.disabled=true; const prevTxt=more.textContent; more.textContent='…';
          let got=null;
          try{ const sid=(typeof READING!=='undefined' && READING) ? READING_ID : (typeof CONV_ID!=='undefined' ? CONV_ID : '');
          const r=await jfetch('/api/chat/tool-result?id='+encodeURIComponent(rid)+(sid?'&sid='+encodeURIComponent(sid):'')); const j=await r.json(); if(r.ok && j && typeof j.result==='string') got=j.result; }
          catch(_){}
          more.disabled=false; more.textContent=prevTxt;
          if(got===null){ toast(t('chat.result_unavailable')); return; }
          full=got;
        }
        open=!open;
        code.textContent = open ? full : preview+'…';
        pre.classList.toggle('expanded', open);
        more.textContent = t(open?'chat.show_less':'chat.show_more');
      };
      body.appendChild(toolBlock(pre, more));
    } else if(preview.length>PREVIEW){
      code.textContent=preview.slice(0,PREVIEW)+'…';
      pre.appendChild(code);
      const more=document.createElement('button');
      more.className='tool-more'; more.type='button'; more.textContent=t('chat.show_more');
      let open=false;
      more.onclick=(e)=>{ e.stopPropagation(); open=!open;
        code.textContent = open ? preview : preview.slice(0,PREVIEW)+'…';
        pre.classList.toggle('expanded', open);
        more.textContent = t(open?'chat.show_less':'chat.show_more');
      };
      body.appendChild(toolBlock(pre, more));
    } else {
      code.textContent=preview; pre.appendChild(code); body.appendChild(pre);
    }
  } else if(!tu.done && !tu.typing){
    const wait=document.createElement('div'); wait.className='tool-wait'; wait.textContent=t('chat.execution_in_progress');
    body.appendChild(wait);
  }
  addCopyButtons(body); scrollMaybe();
  appCardFor(el, tu);
}
function toolBlock(pre, more){
  const block=document.createElement('div'); block.className='tool-block';
  block.appendChild(pre);
  const bar=document.createElement('div'); bar.className='tool-actions';
  bar.appendChild(more);
  block.appendChild(bar);
  return block;
}
function addCopyButtons(root){
  root.querySelectorAll('pre').forEach(pre=>{
    const scope = pre.closest('.tool-block') || pre;
    if(scope.querySelector('.copybtn')) return;
    if(pre.classList.contains('diff')) return;
    const btn=document.createElement('button');
    btn.className='copybtn'; btn.type='button'; btn.textContent=t('chat.copy');
    btn.onclick=async(e)=>{
      e.stopPropagation();
      const code=pre.querySelector('code'), txt=(code||pre).innerText;
      try{ await navigator.clipboard.writeText(txt); }
      catch(_){ const ta=document.createElement('textarea'); ta.value=txt; document.body.appendChild(ta); ta.select(); document.execCommand('copy'); ta.remove(); }
      btn.textContent=t('chat.copied'); btn.classList.add('done');
      setTimeout(()=>{ btn.textContent=t('chat.copy'); btn.classList.remove('done'); },1500);
    };
    (scope.querySelector('.tool-actions')||pre).appendChild(btn);
  });
}
function openJean(){
  const chat=document.getElementById('chat');
  if(chat && chat.querySelector('.msg')){ chat.classList.remove('chat-in'); chat.classList.add('chat-out'); }
  jfetch('/api/chat/aidros',{method:'POST'}).catch(()=>{ if(chat) chat.classList.remove('chat-out'); });
}
async function clearJeanContext(){
  const r=await jfetch('/api/chat/aidros/clear',{method:'POST'}).then(x=>x.json()).catch(()=>null);
  if(!r || !r.ok) toast((r && r.error) || t('aidros.clear_ctx_fail'));
}
function resetChat(){
  if(typeof closeAppRun==='function') closeAppRun();
  if(MODE===MODE_VAL){ openJean(); return; }
  const chat=document.getElementById('chat');
  const go=()=>{ jfetch('/api/chat/reset',{method:'POST'}).catch(()=>{}); toast(t('chat.new_conversation')); };
  if(!chat || !chat.querySelector('.msg') || matchMedia('(prefers-reduced-motion: reduce)').matches){ go(); return; }
  chat.classList.remove('chat-in'); chat.classList.add('chat-out');
  clearTimeout(resetChat.t); resetChat.t=setTimeout(()=>chat.classList.remove('chat-out'), 4000);
  setTimeout(go, 200);
}
function hideChatForReplay(){
  const chat=document.getElementById('chat'); if(!chat) return;
  clearTimeout(resetChat.t); chat.classList.remove('chat-out','chat-in');
  chat.innerHTML=''; chat.style.transition='none'; chat.style.opacity='0';
  clearTimeout(hideChatForReplay.t);
  hideChatForReplay.t=setTimeout(()=>{ if(chat.style.opacity==='0'){ chat.style.transition='opacity .15s'; chat.style.opacity='1'; jumpBottom(); } }, 2000);
}
function chatClearAnimated(){
  const chat=document.getElementById('chat'); if(!chat) return;
  chat.innerHTML='';
  if(chat.classList.contains('chat-out')){
    clearTimeout(resetChat.t); chat.classList.remove('chat-out');
    chat.classList.remove('chat-in'); void chat.offsetWidth; chat.classList.add('chat-in');
  }
}
function newChatFromTop(){
  const c=document.getElementById('chat');
  if(c && !c.querySelector('.msg')){ document.getElementById('input')?.focus(); return; }
  resetChat();
  if(document.body.classList.contains('drawer-open')) toggleSide();
  document.getElementById('input')?.focus();
}
let HIST_VIEW=false;
const SIDE_ICON_HIST='<svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l3 2"/></svg>';
const SIDE_ICON_MENU='<svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 6h16"/><path d="M4 12h16"/><path d="M4 18h10"/></svg>';
let SIDE_VIEW='main';
const SIDE_ICON_APPS='<svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="7" height="7" rx="2"/><rect x="14" y="3" width="7" height="7" rx="2"/><rect x="3" y="14" width="7" height="7" rx="2"/><rect x="14" y="14" width="7" height="7" rx="2"/></svg>';
function showSideView(view){
  if(view===true) view='hist'; else if(view===false || !view) view='main';
  const views={main:document.getElementById('side-main'), hist:document.getElementById('side-hist'), apps:document.getElementById('side-apps')};
  const side=document.getElementById('side');
  if(!views.main||!views.hist||!views[view]) return;
  const from=SIDE_VIEW;
  if(from===view) return;
  SIDE_VIEW=view; HIST_VIEW=view==='hist';
  const setBtn=(id, on, icon, tk)=>{
    const btn=document.getElementById(id); if(!btn) return;
    btn.classList.remove('on');
    btn.innerHTML = on ? SIDE_ICON_MENU : icon;
    btn.title = on ? t('chat.back_to_menu') : (tk.indexOf('.')>0 ? t(tk) : tk);
    btn.setAttribute('aria-label', btn.title);
  };
  setBtn('hist-toggle', view==='hist', SIDE_ICON_HIST, 'chat.history_btn');
  setBtn('apps-toggle', view==='apps', SIDE_ICON_APPS, typeof at==='function' ? at('title') : 'Applications');
  const show=views[view], hide=views[from];
  const hist=view!=='main';
  SIDE_THUMB_QUIET_UNTIL=Date.now()+450;
  const th=document.getElementById('side-thumb'); if(th) th.classList.remove('on');
  const reduce=matchMedia('(prefers-reduced-motion: reduce)').matches;
  clearTimeout(showSideView._t);
  if(reduce){ hide.hidden=true; show.hidden=false; if(side) side.scrollTop=0; return; }
  Object.values(views).forEach(v=>{ if(!v) return; v.classList.remove('leave-l','leave-r','enter-l','enter-r','ghost'); if(v!==show && v!==hide) v.hidden=true; });
  hide.classList.add('ghost');
  show.classList.add(hist?'enter-r':'enter-l'); show.hidden=false;
  if(side) side.scrollTop=0;
  void show.offsetWidth;
  show.classList.remove('enter-r','enter-l');
  hide.classList.add(hist?'leave-l':'leave-r');
  showSideView._t=setTimeout(()=>{
    hide.hidden=true; hide.classList.remove('leave-l','leave-r','ghost');
  },270);
}
function toggleHistoryView(){
  showSideView(HIST_VIEW ? 'main' : 'hist');
  if(HIST_VIEW) loadHistory(); 
}
function openHistoryModal(){ if(!HIST_VIEW) toggleHistoryView(); }
function closeHistoryModal(){
  if(document.body.classList.contains('drawer-open')) toggleSide();
}
function fmtHistDate(ms){
  const d = new Date(ms||0);
  try{ return d.toLocaleString([], {dateStyle:'medium', timeStyle:'short'}); }
  catch(_){ return d.toLocaleString(); }
}
const EXPORT_IC = '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12M8 11l4 4 4-4M4 19h16"/></svg>';
const SESS_ICONS = {
  star: '<path d="M12 17.75l-6.172 3.245l1.179 -6.873l-5 -4.867l6.9 -1l3.086 -6.253l3.086 6.253l6.9 1l-5 4.867l1.179 6.873z"/>',
  pencil: '<path d="M4 20h4l10.5 -10.5a2.83 2.83 0 1 0 -4 -4l-10.5 10.5v4"/><path d="M13.5 6.5l4 4"/>',
  trash: '<path d="M4 7h16"/><path d="M10 11v6"/><path d="M14 11v6"/><path d="M5 7l1 12a2 2 0 0 0 2 2h8a2 2 0 0 0 2 -2l1 -12"/><path d="M9 7v-3a1 1 0 0 1 1 -1h4a1 1 0 0 1 1 1v3"/>',
  doc: '<path d="M14 3v4a1 1 0 0 0 1 1h4"/><path d="M17 21h-10a2 2 0 0 1 -2 -2v-14a2 2 0 0 1 2 -2h7l5 5v11a2 2 0 0 1 -2 2z"/><path d="M9 9h1"/><path d="M9 13h6"/><path d="M9 17h6"/>',
  move: '<path d="M2 9V5a2 2 0 0 1 2-2h3.6a1 1 0 0 1 .8.4l1.2 1.6a1 1 0 0 0 .8.4H20a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2"/><path d="M2 13h10"/><path d="M9 16l3-3-3-3"/>',
  mem: '<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M21 12c0 1.66-4 3-9 3s-9-1.34-9-3"/><path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5"/>',
  chart: '<path d="M4 19V5M4 19h16M8 16l3-4 3 2 4-6"/>'
};
function sessIconSvg(name, filled){
  return '<svg viewBox="0 0 24 24" width="17" height="17" fill="'+(filled?'currentColor':'none')+'" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">'+SESS_ICONS[name]+'</svg>';
}
function sessionRow(c, active){
  const row = document.createElement('div'); row.className = 'sess-row' + (active?' active':'');
  if(!active){ row.tabIndex = 0; row.title = t('chat.session.open_this');
    row.onclick = ()=>restoreHistory(c.id, c.mode);
    row.onkeydown = (e)=>{ if(e.key==='Enter'||e.key===' '){ e.preventDefault(); restoreHistory(c.id, c.mode); } };
  }
  const info = document.createElement('div'); info.className = 'sess-info';
  const name = document.createElement('div'); name.className = 'sess-name';
  if(c.fav){ const st=document.createElement('span'); st.className='sess-fav'; st.innerHTML=sessIconSvg('star', true); name.appendChild(st); }
  name.appendChild(document.createTextNode(c.title || t('chat.session.default_name')));
  const meta = document.createElement('div'); meta.className = 'sess-meta';
  const n = c.turns || 0;
  const pn = (c.project && c.mode!=='fast' && c.mode!=='base' && c.project !== (ACTIVE_PROJECT||HIST_DEFAULT_PROJ)) ? projetLabel(c.project) : '';
  if(pn){ const pj=document.createElement('span'); pj.className='sess-proj'; pj.textContent=pn; meta.appendChild(pj); }
  meta.appendChild(document.createTextNode(fmtHistDate(c.saved_at) + ' · ' + n + ' ' + (n>1?t('chat.session.messages'):t('chat.session.message')) + (active?' · '+t('chat.session.ongoing'):'')));
  info.appendChild(name); info.appendChild(meta);
  const more = document.createElement('button'); more.className = 'sess-menu-btn'; more.innerHTML = projDotsSvg();
  more.title = t('chat.session.actions'); more.setAttribute('aria-label', more.title);
  more.onclick = (e)=>{ e.stopPropagation(); openHistRowMenu(more, c); };
  row.appendChild(info); row.appendChild(more);
  return row;
}
function openHistRowMenu(anchor, c){
  popMenu(anchor, [
    {icon:'star', label:c.fav?t('chat.session.unfav'):t('chat.session.fav'), run:()=>favHistory(c.id, !c.fav)},
    {icon:'pencil', label:t('chat.session.rename'), run:()=>renameHistory(c.id, c.title)},
    (PROJECTS.length > 1 || c.mode==='fast') && c.id !== HIST_ST.active && c.mode!=='base' && {icon:'move', label:t('projects.move_to'), run:()=>moveSessionUI(c, anchor)}, 
    {icon:EXPORT_IC, label:t('projects.export'), run:()=>downloadExport('/api/chat/export?id='+encodeURIComponent(c.id))},
    {icon:'trash', label:t('chat.session.delete_permanently'), danger:true, run:()=>deleteHistory(c.id, c.title)},
  ], {side:'below'});
}
function projetLabel(slug){
  if(slug === HIST_DEFAULT_PROJ && HIST_DEFAULT_NAME_DEFAULT) return t('projects.default_name');
  return HIST_PROJ_NAMES[slug] || slug || '';
}
let HIST_PROJ_NAMES = {}, HIST_DEFAULT_PROJ = '', HIST_DEFAULT_NAME_DEFAULT = false;
const HIST_PAGE = 60;
let HIST_ST = {off:0, total:0, active:'', section:'', loading:false, sig:''};
let HIST_Q = '', HIST_QT = 0;
const histScope = ()=>(MODE==='fast'||MODE==='base') ? MODE : ''; 
const histUrl = (off)=>'/api/chat/history?'+(HIST_Q?'all=1&':(histScope()?'scope='+histScope()+'&':''))+'offset='+off+'&limit='+HIST_PAGE+(HIST_Q?'&q='+encodeURIComponent(HIST_Q):'');
function onHistSearch(){
  clearTimeout(HIST_QT);
  HIST_QT = setTimeout(()=>{ HIST_Q = document.getElementById('hist-q').value.trim(); loadHistory(); }, 180);
}
function histAppend(box, list, animate){
  const section = (label)=>{ const h=document.createElement('div'); h.className='sess-head'; h.textContent=label; box.appendChild(h); };
  let i = 0;
  for(const c of list){
    const sec = c.fav ? 'fav' : 'recent';
    if(sec !== HIST_ST.section){
      if(sec === 'fav') section(t('chat.session.favorites'));
      else if(HIST_ST.section === 'fav') section(t('chat.session.recent'));
      HIST_ST.section = sec;
    }
    const row = sessionRow(c, c.id===HIST_ST.active);
    box.appendChild(row); i++;
  }
}
async function loadHistory(){
  const box = document.getElementById('history-list'); if(!box) return;
  if(MODE===MODE_VAL){ HIST_ST={off:0,total:0,active:'',section:'',loading:false,sig:'aucun-historique'}; box.innerHTML='<span class="muted" style="font-size:12px">'+t('aidros.no_history')+'</span>'; return; }
  let r;
  try{ r = await jget(histUrl(0)); }
  catch(_){ if(!box.children.length) box.innerHTML = '<span class="muted" style="font-size:12px">'+t('chat.session.load_error')+'</span>'; return; }
  const list = (r && r.conversations) || [];
  HIST_PROJ_NAMES = (r && r.projects) || {}; HIST_DEFAULT_PROJ = (r && r.default_project) || '';
  HIST_DEFAULT_NAME_DEFAULT = !!(r && r.default_name_default);
  const sig = JSON.stringify([HIST_Q, r.active, r.total, list.map(c=>[c.id,c.title,c.fav,c.turns,c.project])]);
  const cnt = document.getElementById('sess-count'); if(cnt) cnt.textContent = r.total || '';
  const clr = document.getElementById('history-clear-all'); if(clr) clr.hidden = !!HIST_Q;
  if(sig === HIST_ST.sig && box.children.length) return; 
  const fresh = !box.querySelector('.sess-row'); 
  HIST_ST = {off:list.length, total:r.total||list.length, active:(r && r.active)||'', section:'', loading:false, sig};
  if(!list.length){ box.innerHTML = '<span class="muted" style="font-size:12px">'+t(HIST_Q?'chat.history_no_results':'chat.session.empty')+'</span>'; return; }
  const frag = document.createDocumentFragment();
  const tmp = {appendChild:(n)=>frag.appendChild(n)};
  histAppend(tmp, list, fresh && HIST_VIEW);
  box.replaceChildren(frag);
}
async function loadMoreHistory(){
  const box = document.getElementById('history-list');
  if(!box || HIST_ST.loading || HIST_ST.off >= HIST_ST.total) return;
  HIST_ST.loading = true;
  try{
    const r = await jget(histUrl(HIST_ST.off));
    const list = (r && r.conversations) || [];
    const frag = document.createDocumentFragment();
    histAppend({appendChild:(n)=>frag.appendChild(n)}, list, false);
    box.appendChild(frag);
    HIST_ST.off += list.length;
  }catch(_){}
  HIST_ST.loading = false;
}
let HIST_RT=0;
function histRefreshSoon(){ if(typeof REPLAYING!=='undefined' && REPLAYING) return; clearTimeout(HIST_RT); HIST_RT=setTimeout(loadHistory, 700); }
function histInit(){
  const side = document.getElementById('side');
  if(side) side.addEventListener('scroll', ()=>{
    if(HIST_VIEW && side.scrollTop + side.clientHeight > side.scrollHeight - 300) loadMoreHistory();
  }, {passive:true});
  setTimeout(()=>{ loadHistory(); }, 2500);
}
if(document.readyState==='loading') document.addEventListener('DOMContentLoaded', histInit); else histInit();
async function favHistory(id, fav){
  let r; try{ r = await jpost('/api/chat/history/fav', {id, fav}); }catch(_){ toast(t('chat.session.network_error')); return; }
  if(!r.ok){ toast(r.error || t('chat.session.impossible')); return; }
  loadHistory();
}
async function renameHistory(id, current){
  const name = await askPrompt(t('chat.session.rename_prompt'), {title:t('chat.session.rename_title'), okText:t('chat.session.save'), default: current||'', placeholder:t('chat.session.rename_placeholder')});
  if(name===null) return; 
  let r; try{ r = await jpost('/api/chat/history/rename', {id, title:name}); }catch(_){ toast(t('chat.session.network_error')); return; }
  if(!r.ok){ toast(r.error || t('chat.session.rename_error')); return; }
  loadHistory();
}
async function clearAllHistory(){
  if(!await askConfirm(t('chat.session.clear_all_confirm'), {title:t('chat.session.clear_all_title'), okText:t('chat.session.clear_all_ok'), danger:true})) return;
  let r; try{ r = await jpost('/api/chat/history/clear', {scope:histScope()}); }catch(_){ toast(t('chat.session.network_error')); return; }
  if(!r.ok){ toast(r.error || t('chat.session.delete_error')); return; }
  toast((r.deleted||0) + ' ' + ((r.deleted>1)?t('chat.session.deleted_plural'):t('chat.session.deleted_singular')));
  loadHistory();
}
async function restoreHistory(id, mode){
  if(typeof closeAppRun==='function') closeAppRun();
  let r; try{ r = await jpost('/api/chat/history/restore', {id}); }catch(_){ toast(t('chat.session.network_error')); return; }
  if(!r.ok){ toast(r.error || t('chat.session.open_error')); return; }
  closeHistoryModal();
  if(mode) setModeFromConv(mode); 
  Promise.resolve(loadProjects()).then(()=>loadHistory());
  toast(t('chat.session.opened'));
}
async function deleteHistory(id, title){
  if(!await askConfirm(t('chat.session.delete_confirm_prefix') + (title || t('chat.session.this_session')) + t('chat.session.delete_confirm_suffix'), {title:t('chat.session.delete_title'), okText:t('chat.session.delete_ok'), danger:true})) return;
  let r; try{ r = await jpost('/api/chat/history/delete', {id}); }catch(_){ toast(t('chat.session.network_error')); return; }
  if(!r.ok){ toast(r.error || t('chat.session.delete_error')); return; }
  loadHistory();
}
async function compactContext(){
  if(!await askConfirm(t('chat.compact_confirm'), {title:t('chat.compact_title'), okText:t('chat.compact_ok')})) return;
  try{
    const r=await jfetch('/api/chat/compact',{method:'POST',headers:{'Content-Type':'application/json'},body:'{}'});
    const j=await r.json().catch(()=>({}));
    if(!j.ok) toast(j.error||t('chat.compact_unavailable'));
  }catch(e){ toast(t('common.error_prefix')+(e.message||e)); }
}
function saveChat(){ try{ localStorage.setItem('aidros-chat-cache', JSON.stringify(msgs)); }catch(e){} }
const CL_MIN_MS = 1150;
let _clShownAt = Date.now(), _clHideTimer = null;
let QUIET_LOADER_UNTIL=0;
function setChatLoading(msg){
  const el=document.getElementById('chat-loading');
  if(!el) return;
  if(msg && Date.now()<QUIET_LOADER_UNTIL){ el.classList.remove('show'); _clShownAt=0; return; }
  if(!msg){
    const elapsed = _clShownAt ? (Date.now() - _clShownAt) : CL_MIN_MS;
    const wait = Math.max(0, CL_MIN_MS - elapsed);
    clearTimeout(_clHideTimer);
    _clHideTimer = setTimeout(()=>{ el.classList.remove('show'); _clShownAt = 0; }, wait);
    return;
  }
  clearTimeout(_clHideTimer); _clHideTimer = null;
  if(!_clShownAt) _clShownAt = Date.now();
  el.setAttribute('aria-label', msg);
  el.classList.add('show');
}
function cloneBrandInto(boxId, wordClass){
  const box=document.getElementById(boxId), brand=document.getElementById('brand');
  if(!box || !brand || box.childElementCount) return;
  ['brand-a','brand-word'].forEach(id=>{
    const src=brand.querySelector('#'+id); if(!src) return;
    const el=src.cloneNode(true); el.removeAttribute('id');
    if(id==='brand-word' && wordClass) el.classList.add(wordClass);
    box.appendChild(el);
  });
}
function fillEmptyLogo(){ cloneBrandInto('ce-logo', 'ce-word'); }
function syncChatEmpty(){
  const box=document.getElementById('chat-empty'); if(!box) return;
  fillEmptyLogo();
  const empty = !REPLAYING && !chatEl().querySelector('.msg');
  box.classList.toggle('show', empty);
}
document.addEventListener('DOMContentLoaded', ()=>{
  const c=chatEl(); if(!c) return;
  new MutationObserver(()=>syncChatEmpty()).observe(c, {childList:true});
  syncChatEmpty();
});
function restoreChat(){
  const c=chatEl(); c.style.opacity='0';
  setChatLoading(t('chat.loading_conversation'));
  setTimeout(()=>{ c.style.transition='opacity .15s'; c.style.opacity='1'; c.scrollTop=c.scrollHeight; }, 2000);
  setTimeout(()=>{ setChatLoading(null); }, 15000);
  connectStream();
}
function onKey(e){
  if(e.key!=='Enter' || e.isComposing) return;
  const withMod = e.shiftKey || e.ctrlKey || e.metaKey;
  const shouldSend = viewOn('enter-newline') ? withMod : !e.shiftKey;
  if(shouldSend){ e.preventDefault(); send(); }
}
function sendHintText(){
  return viewOn('enter-newline')
    ? t('chat.send_hint_newline_mode')
    : t('chat.send_hint_default');
}
function refreshSendHint(){
  const h=document.getElementById('sendhint');
  if(h && !h.classList.contains('waiting')) h.textContent=sendHintText();
}
function autoGrow(ta){
  ta = ta || document.getElementById('input');
  if(!ta) return;
  ta.style.height='auto';
  const max=parseInt(getComputedStyle(ta).maxHeight,10)||200;
  ta.style.height=Math.min(ta.scrollHeight, max)+'px';
  ta.style.overflowY = ta.scrollHeight>max ? 'auto' : 'hidden';
}
