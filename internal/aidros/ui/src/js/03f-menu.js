let MENU = null;

function placeMenu(el, anchor, o = {}, rect){
  const r = rect || anchor.getBoundingClientRect();
  const gap = o.gap ?? 6, H = innerHeight, W = innerWidth;
  el.style.display = 'flex'; el.style.visibility = 'hidden'; el.style.maxHeight = '';
  if(o.minW) el.style.minWidth = Math.max(o.minW, r.width) + 'px';
  const need = Math.min(el.scrollHeight, 240);
  const below = H - r.bottom - gap - 8, above = r.top - gap - 8;
  const up = o.side === 'above' ? !(above < need && below > above) : (below < need && above > below);
  el.style.maxHeight = Math.max(120, Math.min(o.maxH || 420, up ? above : below)) + 'px';
  const mw = el.offsetWidth, mh = el.offsetHeight;
  const left = Math.max(8, Math.min(o.align === 'right' ? r.right - mw : r.left, W - mw - 8));
  el.style.left = left + 'px';
  el.style.top = (up ? r.top - gap - mh : r.bottom + gap) + 'px';
  el.style.transformOrigin = (up ? 'bottom ' : 'top ') + (o.align === 'right' ? 'right' : 'left');
  el.style.visibility = '';
}

function openMenu(el, anchor, o = {}){
  const rect = anchor.getBoundingClientRect(); 
  const parent = (o.sub && MENU && MENU.el.contains(anchor)) ? MENU : null;
  if(!parent) closeMenu(true);
  clearTimeout(el._t);
  el.classList.add('menu');
  placeMenu(el, anchor, o, rect);
  void el.offsetWidth;
  el.classList.add('open'); anchor.classList.add('open');
  MENU = {el, anchor, o, parent};
  return el;
}

function closeMenu(now, all){
  if(!MENU) return;
  const {el, anchor, o, parent} = MENU; MENU = parent || null;
  el.classList.remove('open'); anchor.classList.remove('open');
  const done = ()=>{ if(el.classList.contains('open')) return; if(o.dyn) el.remove(); else el.style.display = 'none'; };
  if(now) done(); else el._t = setTimeout(done, 180);
  if(o.onClose) o.onClose();
  if(all && MENU) closeMenu(now, true);
}

const menuOpenFor = (anchor)=> !!MENU && MENU.anchor === anchor;

function toggleMenu(el, anchor, o){
  if(menuOpenFor(anchor)){ closeMenu(); return false; }
  openMenu(el, anchor, o); return true;
}

function popMenu(anchor, items, o = {}){
  if(menuOpenFor(anchor)){ closeMenu(); return null; }
  const el = document.createElement('div');
  el.style.display = 'none';
  for(const it of items){
    if(!it) continue;
    if(it === '-'){ el.appendChild(Object.assign(document.createElement('div'), {className:'menu-sep'})); continue; }
    const b = document.createElement('button'); b.type = 'button';
    b.classList.toggle('danger', !!it.danger); b.classList.toggle('on', !!it.on); b.disabled = !!it.disabled;
    b.innerHTML = (it.icon ? (it.icon[0] === '<' ? it.icon : sessIconSvg(it.icon)) : '') + '<span></span>';
    b.lastChild.textContent = it.label;
    b.onclick = (e)=>{ e.stopPropagation(); closeMenu(false, true); if(it.run) it.run(); };
    el.appendChild(b);
  }
  document.body.appendChild(el);
  return openMenu(el, anchor, {align:'right', ...o, dyn:true});
}

document.addEventListener('pointerdown', (e)=>{
  while(MENU && !MENU.el.contains(e.target) && !MENU.anchor.contains(e.target)) closeMenu();
}, true);
document.addEventListener('keydown', (e)=>{ if(e.key === 'Escape' && MENU){ e.stopPropagation(); closeMenu(); } }, true);

function closeHelps(except){
  document.querySelectorAll('.help.open').forEach(h=>{ if(h !== except) h.classList.remove('open'); });
}
document.addEventListener('click', (e)=>{
  const h = e.target.closest && e.target.closest('.help');
  if(!h){ closeHelps(null); return; }
  if(e.target.closest('.tip') && h.classList.contains('open')){
    setTimeout(()=>h.classList.add('open'), 0);
    return;
  }
  closeHelps(h);
  setTimeout(()=>{   
    const open = h.classList.contains('open');
    h.classList.toggle('shut', !open);
    if(!open) h.blur();
  }, 0);
}, true);
document.addEventListener('mouseout', (e)=>{
  const h = e.target.closest && e.target.closest('.help.shut');
  if(h && !h.contains(e.relatedTarget)) h.classList.remove('shut');
}, true);
document.addEventListener('keydown', (e)=>{ if(e.key === 'Escape' && document.querySelector('.help.open')) closeHelps(null); }, true);
document.addEventListener('scroll', (e)=>{
  if(!MENU || MENU.o.keepOnScroll || MENU.el.contains(e.target)) return;
  const t = e.target;
  if(t === document || t === document.documentElement || t === document.body || (t.contains && t.contains(MENU.anchor))) closeMenu(false, true);
}, true);
addEventListener('resize', ()=>closeMenu(true, true));
