function setBadge(id, state, text){
  const el = typeof id==='string' ? document.getElementById(id) : id;
  if(!el) return;
  el.className = 'sbadge' + (state===true ? ' on' : (state==='warn' || state==='err') ? ' '+state : '');
  el.textContent = state===null || state===undefined ? '' : (text||'');
}
function showModal(id){
  const el = typeof id==='string' ? document.getElementById(id) : id;
  if(!el) return;
  el.style.display='flex';
  void el.offsetHeight;
  el.classList.add('show');
}
function hideModal(id){
  const el = typeof id==='string' ? document.getElementById(id) : id;
  if(!el) return;
  el.classList.remove('show');
  setTimeout(()=>{ if(!el.classList.contains('show')) el.style.display='none'; }, 180);
}
function toast(m){ const t=document.getElementById('toast'); t.textContent=m; t.classList.add('show'); setTimeout(()=>t.classList.remove('show'),1800); }
let _askResolver=null, _askKind='confirm', _askCheck=false, _askMultiline=false, _askChoice=null;
function askChecked(){ return _askCheck; }
function askChoice(){ return _askChoice; }
let _askWithName=false;
function askResolve(ok){
  if(!_askResolver) return;
  const r=_askResolver; _askResolver=null;
  _askCheck = ok && document.getElementById('ask-check-input').checked;
  const sel=document.getElementById('ask-select');
  _askChoice = ok && sel.style.display!=='none' ? sel.value : null;
  hideModal('ask-modal');
  document.removeEventListener('keydown', _askKey, true);
  if(_askKind==='prompt' && _askWithName) r(ok ? {name:document.getElementById('ask-input').value, text:document.getElementById('ask-textarea').value} : null);
  else if(_askKind==='prompt') r(ok ? document.getElementById(_askMultiline?'ask-textarea':'ask-input').value : null);
  else r(ok);
}
let CONTEXTE_CARACTERES = 0;

function _askPctCouleur(p){
  if(p < 10) return 'vert';
  if(p <= 25) return 'jaune';
  if(p <= 50) return 'orange';
  return 'rouge';
}
function _askPctFormater(p){
  return p >= 100 ? String(Math.round(p)) : p.toFixed(p >= 10 ? 1 : 2);
}
function _askPctRendre(){
  const el = document.getElementById('ask-pct');
  if(!el) return;
  const ta = document.getElementById('ask-textarea');
  if(!ta || ta.style.display === 'none' || !CONTEXTE_CARACTERES){ el.style.display='none'; return; }
  const p = [...ta.value].length * 100 / CONTEXTE_CARACTERES;
  el.textContent = tp('projects.pct_contexte', _askPctFormater(p));
  el.className = 'ask-pct ' + _askPctCouleur(p);
  el.style.display = '';
}
function _askKey(e){
  if(e.key==='Escape'){ e.preventDefault(); e.stopPropagation(); askResolve(false); }
  else if(e.key==='Enter'){
    if(_askKind==='prompt' && _askMultiline && !(e.ctrlKey||e.metaKey) && !(_askWithName && e.target.id==='ask-input')) return;
    e.preventDefault(); e.stopPropagation(); askResolve(true);
  }
}
function _openAsk(kind, message, opts){
  if(message && typeof message==='object'){ const o=message; opts={title:o.title, okText:o.yes, cancelText:o.no, placeholder:o.placeholder, default:o.default, danger:o.danger}; message=o.msg||''; }
  opts=opts||{};
  if(_askResolver){ const prev=_askResolver; _askResolver=null; prev(_askKind==='prompt' ? null : false); }
  _askKind=kind;
  document.getElementById('ask-title').textContent = opts.title || (kind==='alert'?t('uikit.info_title'):kind==='prompt'?t('uikit.prompt_title'):t('uikit.confirm_title'));
  document.getElementById('ask-msg').textContent = message||'';
  const inp=document.getElementById('ask-input'), ta=document.getElementById('ask-textarea');
  _askMultiline = kind==='prompt' && !!opts.multiline;
  if(kind==='prompt'){
    const el = _askMultiline ? ta : inp, other = _askMultiline ? inp : ta;
    el.style.display=''; el.value=opts.default||''; el.placeholder=opts.placeholder||'';
    other.style.display='none';
    _askWithName = _askMultiline && opts.name!=null;
    if(_askWithName){ inp.style.display=''; inp.value=opts.name; inp.placeholder=opts.namePlaceholder||''; }
  } else { inp.style.display='none'; ta.style.display='none'; }
  const box = document.querySelector('#ask-modal .ask-box');
  if(box) box.classList.toggle('wide', _askMultiline);
  ta.oninput = (_askMultiline && opts.contexte) ? _askPctRendre : null;
  if(_askMultiline && opts.contexte) _askPctRendre();
  else { const ael = document.getElementById('ask-pct'); if(ael) ael.style.display='none'; }
  const sel=document.getElementById('ask-select');
  if(Array.isArray(opts.choices) && opts.choices.length){
    sel.innerHTML='';
    opts.choices.forEach(c=>sel.appendChild(Object.assign(document.createElement('option'),{value:c.value,textContent:c.label})));
    if(opts.choice!=null) sel.value=opts.choice;
    sel.style.display='';
  } else sel.style.display='none';
  const chk=document.getElementById('ask-check');
  chk.style.display = opts.check ? 'inline-flex' : 'none';
  document.getElementById('ask-check-label').textContent = opts.check || '';
  document.getElementById('ask-check-input').checked = !!opts.checkOn;
  _askCheck=!!opts.checkOn;
  const cancel=document.getElementById('ask-cancel'), ok=document.getElementById('ask-ok');
  cancel.style.display = kind==='alert' ? 'none' : '';
  cancel.textContent = opts.cancelText || t('uikit.cancel');
  ok.textContent = opts.okText || (kind==='alert'?t('uikit.ok'):kind==='prompt'?t('uikit.validate'):t('uikit.confirm'));
  ok.classList.toggle('danger', !!opts.danger);
  showModal('ask-modal');
  document.addEventListener('keydown', _askKey, true);
  setTimeout(()=>{ const el = (_askMultiline && !_askWithName)?ta:inp; const f = kind==='prompt'?el:ok; f.focus(); if(kind==='prompt') el.select(); }, 30);
  return new Promise(res=>{ _askResolver=res; });
}
function askConfirm(message,opts){ return _openAsk('confirm',message,opts); }
function askPrompt(message,opts){ return _openAsk('prompt',message,opts); }
function askAlert(message,opts){ return _openAsk('alert',message,opts); }
