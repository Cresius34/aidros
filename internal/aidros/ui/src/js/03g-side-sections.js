// 03g-side-sections.js — sections du menu latéral : mémoire de l'état
// ouvert/fermé, filtre de recherche et « tout replier ».
//
// · Mémoire : chaque <details> de #side-main porte un id ; son état est rangé
//   dans localStorage (aidros-side-open) à chaque bascule, et relu au
//   chargement. Les attributs `open` du gabarit ne sont que l'état par défaut.
// · Filtre : la saisie ne garde que les lignes dont le texte correspond (sans
//   tenir compte des accents ni de la casse) et ouvre leurs sections. Un titre
//   de section ou une étiquette de groupe qui correspond garde tout son
//   contenu. Pendant le filtrage, rien n'est mémorisé : à l'effacement, chaque
//   section retrouve l'état d'avant.
// · Le filtre MASQUE par une classe (.flt-hide), jamais par l'attribut hidden :
//   celui-ci appartient à l'application (#bridge-details se montre seul quand
//   /api/bridge répond), le filtre ne doit pas le défaire.
const SIDE_OPEN_KEY = 'aidros-side-open';
let SIDE_FILTER_SNAPSHOT = null;
function sideSections(){
  const m = document.getElementById('side-main');
  return m ? [...m.querySelectorAll(':scope>details[id]')] : [];
}
function sideSaveOpen(){
  if(SIDE_FILTER_SNAPSHOT) return;
  const st = {};
  sideSections().forEach(d=>{ st[d.id] = d.open ? 1 : 0; });
  try{ localStorage.setItem(SIDE_OPEN_KEY, JSON.stringify(st)); }catch(_){}
}
function sideNorm(s){
  return String(s||'').normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase().trim();
}
// Texte visible d'un élément, SANS les infobulles d'aide (.tip) : elles sont
// longues et feraient correspondre presque tout.
function sideText(el){
  let out = '';
  const w = document.createTreeWalker(el, NodeFilter.SHOW_TEXT, {
    acceptNode: n => n.parentElement && n.parentElement.closest('.tip') ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT
  });
  for(let n = w.nextNode(); n; n = w.nextNode()) out += n.nodeValue + ' ';
  el.querySelectorAll('input[placeholder]').forEach(i=>{ out += ' ' + i.placeholder; });
  return sideNorm(out);
}
function sideFilter(q){
  const main = document.getElementById('side-main');
  if(!main) return;
  const words = sideNorm(q).split(/\s+/).filter(Boolean);
  const hit = el => { const tx = sideText(el); return words.every(w=>tx.includes(w)); };
  main.querySelectorAll('.flt-hide').forEach(e=>e.classList.remove('flt-hide'));
  const empty = document.getElementById('side-filter-empty');
  if(!words.length){
    main.classList.remove('filtering');
    if(empty) empty.hidden = true;
    if(SIDE_FILTER_SNAPSHOT){
      const snap = SIDE_FILTER_SNAPSHOT; SIDE_FILTER_SNAPSHOT = null;
      sideSections().forEach(d=>{ if(d.id in snap) d.open = snap[d.id]; });
    }
    return;
  }
  if(!SIDE_FILTER_SNAPSHOT){
    SIDE_FILTER_SNAPSHOT = {};
    sideSections().forEach(d=>{ SIDE_FILTER_SNAPSHOT[d.id] = d.open; });
  }
  main.classList.add('filtering');
  let any = false;
  sideSections().forEach(d=>{
    if(d.hidden) return; // section que l'application n'affiche pas
    const sum = d.querySelector(':scope>summary');
    let found = sum && hit(sum);
    if(!found){
      // Une étiquette de groupe qui correspond garde la carte qui la suit.
      const keep = new Set();
      d.querySelectorAll('.subhead').forEach(h=>{
        if(!hit(h)) return;
        keep.add(h);
        const n = h.nextElementSibling;
        if(n && n.classList.contains('slist')) keep.add(n);
      });
      d.querySelectorAll('.slist').forEach(sl=>{
        if(keep.has(sl)){ found = true; return; }
        let rows = 0;
        [...sl.children].forEach(r=>{
          if(hit(r)) rows++; else r.classList.add('flt-hide');
        });
        if(rows) found = true; else sl.classList.add('flt-hide');
      });
      d.querySelectorAll('.subhead').forEach(h=>{
        if(keep.has(h)) return;
        const n = h.nextElementSibling;
        if(!n || !n.classList.contains('slist') || n.classList.contains('flt-hide')) h.classList.add('flt-hide');
      });
      // Groupe (outils de l'IA) devenu vide, et contenu hors carte (avis, notes).
      d.querySelectorAll('.gated-group').forEach(g=>{ if(!g.querySelector('.slist:not(.flt-hide)')) g.classList.add('flt-hide'); });
      [...d.children].forEach(c=>{
        if(c === sum || c.matches('.slist,.subhead,.gated-group,#voice-block')) return;
        if(!c.querySelector || !c.querySelector('.slist:not(.flt-hide)')) c.classList.add('flt-hide');
      });
    }
    if(found){ any = true; d.open = true; }
    else d.classList.add('flt-hide');
  });
  if(empty) empty.hidden = any;
}
function sideFoldAll(){
  const q = document.getElementById('side-q');
  if(q && q.value){ q.value = ''; sideFilter(''); }
  sideSections().forEach(d=>{ d.open = false; d.classList.remove('closing'); d._closing = false; });
  sideSaveOpen();
}
(function(){
  function init(){
    const main = document.getElementById('side-main');
    if(!main) return;
    try{
      const st = JSON.parse(localStorage.getItem(SIDE_OPEN_KEY) || 'null');
      if(st && typeof st === 'object') sideSections().forEach(d=>{ if(d.id in st) d.open = !!st[d.id]; });
    }catch(_){}
    // « toggle » ne remonte pas : on l'écoute en capture sur le conteneur.
    main.addEventListener('toggle', e=>{
      if(e.target && e.target.parentElement === main) sideSaveOpen();
    }, true);
  }
  if(document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init); else init();
})();
