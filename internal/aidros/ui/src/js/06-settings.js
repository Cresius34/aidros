const HRESERVE=['cfg','vram','ram-details','presets','internet-status','mcp-list'];
function reserveHeights(){
  HRESERVE.forEach(id=>{
    try{
      const h=parseInt(localStorage.getItem('aidros-h-'+id)||'0',10);
      const el=document.getElementById(id);
      if(el && h>0) el.style.minHeight=h+'px';
    }catch(e){}
  });
}
function libereBloc(id){
  const el=document.getElementById(id); if(!el) return;
  el.style.minHeight='';
  try{ localStorage.setItem('aidros-h-'+id, String(el.offsetHeight||0)); }catch(e){}
}
function releaseHeights(){
  HRESERVE.forEach(libereBloc);
}
document.addEventListener('DOMContentLoaded', reserveHeights);
let pendingPreset = 0;
let ACTIVE_PRESET_ID = '';
let paintedSel = '';
async function loadPresets(){
  const p=await jget('/api/presets');
  if(pendingPreset && p[pendingPreset-1] && p[pendingPreset-1].active) pendingPreset = 0;
  const act = p.find(x=>x.active);
  ACTIVE_PRESET_ID = act ? act.id : '';
  const sp = document.getElementById('status-preset');
  sp.textContent = act ? act.name : '';
  sp.title = act ? t('settings.presets.active_title') : '';
  const cont=document.getElementById('presets');
  cont.innerHTML='';
  if(!p.length){ cont.innerHTML='<span class="muted">'+t('settings.presets.none')+'</span>'; return; }
  const sel = (act?act.id:'')+'|'+pendingPreset;
  const moved = sel !== paintedSel; paintedSel = sel;
  p.forEach((x,i)=>{
    const row=document.createElement('div');
    const pend = !x.active && pendingPreset===i+1;
    row.className='preset'+(x.active?' active':'')+(pend?' pending':'')+(moved?' sel-anim':'');
    row.dataset.id = x.id;
    row.onclick=()=>{ if(presetJustDragged) return; switchTo(i+1, x.name, x.id); };
    const info=document.createElement('div'); info.className='preset-info';
    const nm=document.createElement('div'); nm.className='preset-name';
    if(x.active){ const d=document.createElement('i'); d.className='preset-dot'; nm.appendChild(d); }
    nm.appendChild(document.createTextNode(x.name)); nm.title=x.name;
    const meta=document.createElement('div'); meta.className='preset-meta';
    if(x.external){
      if(x.model){
        const mt=document.createElement('span'); mt.className='ctag';
        mt.title=t('settings.presets.external_model_title'); mt.textContent=x.model;
        meta.appendChild(mt);
      }
    } else {
      if(x.cloud){
        const c=document.createElement('span'); c.className='ctag';
        c.title=t('settings.presets.cloud_title'); c.textContent='Modal '+x.cloud;
        meta.appendChild(c);
      }
      if(x.quant){
        const q=document.createElement('span'); q.className='qtag';
        q.textContent=x.quant; q.title=t('settings.presets.quant_title');
        meta.appendChild(q);
      }
      if(x.ctx){
        const c=document.createElement('span'); c.className='ctag';
        c.title=t('settings.presets.context_size_title');
        c.textContent=x.ctx;
        meta.appendChild(c);
      }
    }
    if(x.moteur||x.moteur_avis){
      const mt=document.createElement('span');
      mt.className='mtag '+(x.moteur_ok?'ok':'err');
      mt.textContent=x.moteur ? 'moteur '+x.moteur : t('settings.presets.moteur_sans');
      mt.title=x.moteur_ok ? t('settings.presets.moteur_ok')
                           : (x.moteur_avis || t('settings.presets.moteur_avis'));
      meta.appendChild(mt);
    }
    if(x.bench){
      const bt=document.createElement('span'); bt.className='btag';
      bt.title=t('settings.presets.bench_title');
      bt.textContent=x.bench.prefill.toFixed(0)+'-'+x.bench.decode.toFixed(0)+' t/s';
      meta.appendChild(bt);
    }
    const caps=[], capTitle=[];
    if(x.external){
      caps.push('<svg viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>');
      capTitle.push(t('settings.presets.external_title'));
    }
    if(x.vision){
      caps.push('<svg viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>');
      capTitle.push(t('settings.presets.vision_title'));
    }
    if(x.reasoning){
      caps.push('<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 18h6"/><path d="M10 21h4"/><path d="M12 3a6 6 0 0 0-4 10.5c.6.6 1 1.4 1 2.5h6c0-1.1.4-1.9 1-2.5A6 6 0 0 0 12 3z"/></svg>');
      capTitle.push(t('settings.presets.reasoning_title')+(typeof x.reasoning==='string'?' ('+x.reasoning+')':''));
    }
    if(caps.length){
      const cap=document.createElement('span'); cap.className='captag';
      cap.innerHTML=caps.join('');
      cap.title=capTitle.join(' · ');
      meta.appendChild(cap);
    }
    info.appendChild(nm);
    if(meta.children.length) info.appendChild(meta);
    const edit=document.createElement('button');
    edit.className='preset-edit'; edit.title=t('settings.presets.edit_title');
    edit.innerHTML='<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 00.33 1.82l.06.06a2 2 0 11-2.83 2.83l-.06-.06a1.65 1.65 0 00-1.82-.33 1.65 1.65 0 00-1 1.51V21a2 2 0 01-4 0v-.09A1.65 1.65 0 009 19.4a1.65 1.65 0 00-1.82.33l-.06.06a2 2 0 11-2.83-2.83l.06-.06a1.65 1.65 0 00.33-1.82 1.65 1.65 0 00-1.51-1H3a2 2 0 010-4h.09A1.65 1.65 0 004.6 9a1.65 1.65 0 00-.33-1.82l-.06-.06a2 2 0 112.83-2.83l.06.06a1.65 1.65 0 001.82.33H9a1.65 1.65 0 001-1.51V3a2 2 0 014 0v.09a1.65 1.65 0 001 1.51 1.65 1.65 0 001.82-.33l.06-.06a2 2 0 112.83 2.83l-.06.06a1.65 1.65 0 00-.33 1.82V9a1.65 1.65 0 001.51 1H21a2 2 0 010 4h-.09a1.65 1.65 0 00-1.51 1z"/></svg>';
    edit.onclick=(e)=>{ e.stopPropagation(); x.moe ? openMoe(x.id) : openPreset(x.id); };
    row.appendChild(info); row.appendChild(edit);
    cont.appendChild(row);
  });
  initPresetSortable(cont);
}
let presetJustDragged = false;
let presetSortable = null;
function initPresetSortable(cont){
  if(typeof Sortable==='undefined') return; 
  if(presetSortable) return;
  presetSortable = Sortable.create(cont, {
    animation: 160,
    easing: 'cubic-bezier(.2,.7,.3,1)',
    forceFallback: true,
    fallbackTolerance: 3,
    fallbackOnBody: true,
    delay: 220,
    delayOnTouchOnly: true,
    touchStartThreshold: 6,
    ghostClass: 'preset-ghost',   
    chosenClass: 'preset-chosen', 
    dragClass: 'preset-drag',     
    onStart(){ presetJustDragged = true; },
    onEnd(){
      setTimeout(()=>{ presetJustDragged = false; }, 60);
      const ids=[...cont.children].map(r=>r.dataset.id).filter(Boolean);
      jpost('/api/presets/order', {ids}).then(()=>loadPresets()).catch(()=>{});
    },
  });
}
let COMPACT_D = { compact_frac: 75, compact_max: 0, ctx_window: 0, compact_threshold: 0 };

function compactFmt(n){ return (+n||0).toLocaleString('fr-FR'); }

function paintCompactSlider(el){
  if(!el) return;
  el.style.setProperty('--p', ((el.value - el.min) / (el.max - el.min) * 100) + '%');
}

function showCompactFrac(v){
  const sl = document.getElementById('compact-frac');
  paintCompactSlider(sl);
  const out = document.getElementById('compact-frac-out');
  const note = document.getElementById('compact-frac-note');
  const frac = +v || 75, win = +COMPACT_D.ctx_window || 0;
  if(out) out.textContent = frac + ' %';
  if(!note) return;
  if(!win){ note.textContent = ''; return; }
  let th = Math.floor(win * frac / 100);
  const plafondJetons = +COMPACT_D.compact_max || 0;
  if(plafondJetons > 0 && plafondJetons < th) th = plafondJetons;
  let marge = Math.floor(win / 20);
  if(marge < 8192) marge = 8192;
  if(marge > Math.floor(win / 4)) marge = Math.floor(win / 4);
  const plafond = win - marge;
  const rabaisse = th > plafond;
  if(rabaisse) th = plafond;
  note.textContent = t('agent.compact_frac_at') + ' ' + compactFmt(th) + ' ' + t('agent.compact_frac_tokens') +
    (rabaisse ? ' · ' + t('agent.compact_frac_capped') : '');
  note.classList.toggle('warn', rabaisse);
}

async function setCompactFrac(){
  const on = document.getElementById('compact-toggle').checked;
  const frac = +document.getElementById('compact-frac').value;
  const r = await jpost('/api/agent/compact',{on, frac});
  if(r && r.ok === false){ toast(r.error||'erreur'); await loadAgent(); return; }
  if(r) setCompactUI(r);
}

function setCompactUI(s){
  COMPACT_D = { compact_frac: s.compact_frac || 75, compact_max: s.compact_max || 0,
                ctx_window: s.ctx_window || 0, compact_threshold: s.compact_threshold || 0 };
  const sl = document.getElementById('compact-frac');
  if(sl){ sl.value = COMPACT_D.compact_frac; sl.disabled = (s.compact === false); }
  const cm = document.getElementById('compact-max');
  if(cm){
    const v = String(COMPACT_D.compact_max || 0);
    if(![...cm.options].some(o=>o.value===v)) cm.add(new Option(compactFmt(+v), v));
    cm.value = v; cm.disabled = s.compact === false;
  }
  showCompactFrac(sl ? sl.value : COMPACT_D.compact_frac);
}

function compactPlafondEcrase(){
  const win = +COMPACT_D.ctx_window || 0, max = +COMPACT_D.compact_max || 0;
  const frac = +document.getElementById('compact-frac')?.value || 75;
  if(!win || !max) return false;
  return max < Math.floor(win * frac / 100);
}

async function loadAgent(){
  const s=await jget('/api/agent' + (MEM_VIEW_PROJECT ? ('?project='+encodeURIComponent(MEM_VIEW_PROJECT)) : ''));
  const on = s.enabled;
  AGENT_ON = !!on;
  document.getElementById('compact-toggle').checked = (s.compact !== false);
  const pw=document.getElementById('prewarm-toggle'); if(pw) pw.checked = (s.prewarm !== false);
  setCompactUI(s);
  syncModeWithAgent();
  document.getElementById('brand').classList.toggle('agent', on);
  setAgentGate(on);
  if(s.mem_mode){ setMemModeUI(s.mem_mode); }
  memPages = (s.pages || s.skills || []).slice().sort((a,b)=>a.name.localeCompare(b.name));
  memShown = MEM_PAGE;
  document.getElementById('mem-count').textContent = memPages.length ? String(memPages.length) : '';
  const showMemSearch = memPages.length > MEM_PAGE;
  document.getElementById('mem-search-row').style.display = showMemSearch ? '' : 'none';
  if(!showMemSearch){ const ms=document.getElementById('mem-search'); if(ms) ms.value=''; }
  renderMemList();
  loadMemEnc();
}

let memUnlockDone=false; 
async function loadMemEnc(){
  let h; try{ h=await jget('/api/mem/health'); }catch(e){ return; }
  const tog=document.getElementById('mem-enc-toggle'); if(!tog) return;
  tog.checked=!!h.fully;
  const flagLost = !h.encrypted && (h.vault_copies|0) > 0;
  if(((h.encrypted && h.locked) || flagLost) && !memUnlockDone){
    memUnlockDone=true;
    const apiKey=localStorage.getItem('aidros-api-key')||'';
    if(apiKey){ const r=await jpost('/api/mem/unlock',{secret:apiKey}); if(r.ok){ loadMem(); return; } }
    const legacy=localStorage.getItem('aidros-enc-key')||'';
    if(legacy && legacy!==apiKey){
      const r=await jpost('/api/mem/unlock',{secret:legacy});
      if(r.ok){ if(apiKey) await jpost('/api/mem/addkey',{secret:apiKey}); localStorage.removeItem('aidros-enc-key'); loadMem(); return; }
    }
    while(true){
      const s=await askPrompt(t('settings.memory.unlock_prompt'),{title:t('settings.memory.unlock_title'),placeholder:t('settings.memory.unlock_placeholder')});
      if(!s){ memUnlockDone=false; break; } 
      const r=await jpost('/api/mem/unlock',{secret:s});
      if(r.ok){ if(apiKey && s!==apiKey) await jpost('/api/mem/addkey',{secret:apiKey}); loadMem(); return; }
      await askAlert(t('settings.wrong_key'),{title:t('settings.refused_title')});
    }
  }
  loadBackup();
}
async function toggleMemEncrypt(){
  const tog=document.getElementById('mem-enc-toggle');
  if(tog.checked){
    let cur; try{ cur=await jget('/api/mem/health'); }catch(e){}
    if(cur && cur.encrypted){ memUnlockDone=false; await loadMemEnc(); return; }
    const apiKey=localStorage.getItem('aidros-api-key')||'';
    if(!apiKey){ await askAlert(t('settings.memory.api_key_required_msg'),{title:t('settings.memory.api_key_required_title')}); tog.checked=false; return; }
    const ok=await askConfirm(t('settings.memory.encrypt_confirm_msg'),{title:t('settings.memory.encrypt_confirm_title'),okText:t('settings.continue_ok')});
    if(!ok){ tog.checked=false; return; }
    let r; try{ r=await jpost('/api/mem/encrypt',{password:apiKey}); }catch(e){ await askAlert(t('common.failed_prefix')+e); tog.checked=false; return; }
    if(!r.ok){ await askAlert(t('common.failed_prefix')+(r.error||t('common.unknown'))); tog.checked=false; loadMemEnc(); return; }
    memUnlockDone=true;
    await askAlert(t('settings.memory.recovery_key_msg_before')+r.recovery+t('settings.memory.recovery_key_msg_after'),{title:t('settings.memory.recovery_key_title')});
    toast(t('settings.encryption_on')); loadMem();
  } else {
    const ok=await askConfirm(t('settings.memory.decrypt_confirm_msg'),{title:t('settings.memory.decrypt_confirm_title'),okText:t('settings.memory.decrypt_ok_text'),danger:true});
    if(!ok){ tog.checked=true; return; }
    let r; try{ r=await jpost('/api/mem/decrypt',{}); }catch(e){ await askAlert(t('common.failed_prefix')+e); tog.checked=true; return; }
    if(!r.ok){ await askAlert(t('common.failed_prefix')+(r.error||t('common.unknown'))); tog.checked=true; loadMemEnc(); return; }
    localStorage.removeItem('aidros-enc-key');
    toast(t('settings.encryption_off')); loadMem();
  }
}
function setAgentGate(on){
  ['mem-block','net-block','cu-block','mcp-block'].forEach(id=>{
    const el=document.getElementById(id); if(el) el.classList.toggle('gated', !on);
  });
  document.querySelectorAll('.agent-gated').forEach(el=>el.classList.toggle('gated', !on));
}
let memPages=[], memShown=0; const MEM_PAGE=50;
let MEM_VIEW_PROJECT='';
function memProjQ(){ return MEM_VIEW_PROJECT ? ('&project='+encodeURIComponent(MEM_VIEW_PROJECT)) : ''; }
function renderMemList(){
  const q=(document.getElementById('mem-search').value||'').trim().toLowerCase();
  const list=document.getElementById('mem-list');
  list.textContent='';
  if(!memPages.length){ list.innerHTML='<div class="mm-empty"><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M21 12c0 1.66-4 3-9 3s-9-1.34-9-3"/><path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5"/></svg><span>'+t('settings.memory.no_pages')+'</span></div>'; return; }
  const matches = q ? memPages.filter(x=>(x.name+' '+(x.desc||'')).toLowerCase().includes(q)) : memPages;
  if(!matches.length){ list.innerHTML='<div class="muted">'+t('settings.memory.no_results_before')+q.replace(/[<>&]/g,'')+t('settings.memory.no_results_after')+'</div>'; return; }
  const shown = matches.slice(0, memShown);
  const dbIco='<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M21 12c0 1.66-4 3-9 3s-9-1.34-9-3"/><path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5"/></svg>';
  shown.forEach(x=>{
    const row=document.createElement('div'); row.className='mem-item';
    row.onclick=()=>openMem(x.name);
    const ic=document.createElement('span'); ic.className='mem-item-ic'; ic.innerHTML=dbIco;
    const main=document.createElement('div'); main.className='mem-item-main';
    const nm=document.createElement('div'); nm.className='mem-item-name'; nm.textContent=x.name;
    main.appendChild(nm);
    if(x.desc){ const d=document.createElement('div'); d.className='mem-item-desc'; d.textContent=x.desc; main.appendChild(d); }
    const menu=document.createElement('button'); menu.className='sess-menu-btn';
    menu.innerHTML=(typeof projDotsSvg==='function'?projDotsSvg():'⋮'); menu.title=t('projects.options');
    menu.setAttribute('aria-label',t('projects.options'));
    menu.onclick=e=>{ e.stopPropagation(); openMemMenu(menu, x); };
    row.appendChild(ic); row.appendChild(main); row.appendChild(menu);
    list.appendChild(row);
  });
  if(matches.length > shown.length){
    const more=document.createElement('div'); more.className='mem-more';
    more.textContent=t('settings.memory.show_more_before')+(matches.length-shown.length)+t('settings.memory.show_more_after');
    more.style.cursor='pointer';
    more.onclick=()=>{ memShown+=MEM_PAGE; renderMemList(); };
    list.appendChild(more);
  }
}
function openMemMenu(anchor, x){
  popMenu(anchor, [
    {icon:'pencil', label:t('settings.memory.edit_btn'), run:()=>openMem(x.name)},
    PROJECTS.length > 1 && {icon:'move', label:t('settings.memory.move_btn'), run:()=>moveMemUI(x.name, anchor)},
  ], {side:'below'});
}

async function moveMemUI(name, anchor){
  if(typeof pickProjectPop!=='function'){ toast(t('settings.memory.move_unavailable')); return; }
  const from = MEM_VIEW_PROJECT || (typeof ACTIVE_PROJECT!=='undefined'?ACTIVE_PROJECT:'');
  pickProjectPop(anchor, from, async(slug)=>{
    let r; try{ r = await jpost('/api/projects/move-mem', {name, slug, from}); }catch(_){ toast(t('settings.memory.network_error')); return; }
    if(!r.ok){ toast(r.error || t('settings.memory.move_failed')); return; }
    toast(t('settings.memory.note_moved'));
    loadAgent();
  });
}
const loadMem = loadAgent;
async function enableAgent(){
  if(!await askConfirm(t('settings.agent.enable_confirm_msg'), {title:t('settings.agent.enable_confirm_title'), okText:t('settings.agent.enable_ok'), danger:true})) return false;
  await jpost('/api/agent/toggle',{on:true});
  await loadAgent();
  return true;
}
async function togglePrewarm(){
  const cb=document.getElementById('prewarm-toggle');
  const r=await jpost('/api/agent/prewarm',{on:cb.checked});
  if(!r || r.ok===false){ cb.checked=!cb.checked; toast((r&&r.error)||'erreur'); }
}
async function toggleCompact(){
  const on=document.getElementById('compact-toggle').checked;
  await jpost('/api/agent/compact',{on});
  const cm=document.getElementById('compact-max'); if(cm) cm.disabled=!on;
  const sl=document.getElementById('compact-frac'); if(sl) sl.disabled=!on;
}
async function setCompactMax(){
  const on=document.getElementById('compact-toggle').checked;
  const max=+document.getElementById('compact-max').value;
  const r=await jpost('/api/agent/compact',{on, max});
  if(r && r.ok===false){ toast(r.error||'erreur'); await loadAgent(); return; }
  if(r) setCompactUI(r);
  if(compactPlafondEcrase()) toast(t('agent.compact_max_plafond_actif'));
}
function setMemModeUI(m){
  const r=document.querySelector('input[name="mem-mode-seg"][value="'+m+'"]');
  if(r) r.checked=true;
}
async function setMemMode(mode){
  if(!mode){ const r=document.querySelector('input[name="mem-mode-seg"]:checked'); mode=r?r.value:'always'; }
  const r=await jpost('/api/memory',{mode, project: MEM_VIEW_PROJECT||''});
  setMemModeUI(r.mode||mode);
}
let internetOn=false;
function renderInternet(s){
  internetOn = !!s.enabled;
  document.getElementById('internet-toggle').checked = internetOn;
  const st=document.getElementById('internet-status');
  st.textContent=t('settings.internet.builtin_engine_status');
}
async function loadInternet(){ renderInternet(await jget('/api/internet')); }
function renderComputer(s){
  const tg=document.getElementById('cu-toggle'); if(tg) tg.checked=!!s.enabled;
  if(s.enabled && !s.browser_ok) setBadge('cu-badge','warn','navigateur introuvable');
  else setBadge('cu-badge', null);
  const st=document.getElementById('cu-status'); if(!st) return;
  if(!s.enabled){ st.textContent=s.browser_ok?'':t('settings.computer.no_browser_hint'); return; }
  if(!s.browser_ok){ st.textContent=t('settings.computer.no_browser'); return; }
  st.textContent=t('settings.computer.browser_ready')+(s.vision?'':(' · '+t('settings.computer.no_vision')));
}
async function loadComputer(){ renderComputer(await jget('/api/computer')); }
async function toggleComputer(){
  const on=document.getElementById('cu-toggle').checked;
  renderComputer(await jpost('/api/computer',{on}));
}
let OAI_KEY='', OAI_REVEAL=false;
async function copyText(txt, msg){
  if(!txt){ toast(t('settings.copy.nothing')); return; }
  try{ await navigator.clipboard.writeText(txt); }
  catch(_){ const ta=document.createElement('textarea'); ta.value=txt; document.body.appendChild(ta); ta.select(); document.execCommand('copy'); ta.remove(); }
  toast(msg||t('settings.copy.copied'));
}
const COPIED_SVG='<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>';
function flashCopied(btn){
  if(!btn || btn._copied) return;
  btn._copied = btn.innerHTML; btn.innerHTML = COPIED_SVG; btn.classList.add('copied');
  setTimeout(()=>{ btn.innerHTML = btn._copied; btn._copied = null; btn.classList.remove('copied'); }, 1200);
}
function copyApiKey(){ copyText(OAI_KEY, OAI_KEY?t('settings.apikey.copied'):t('settings.apikey.none')); }
function copyBridgeKey(){ copyText(OAI_KEY, OAI_KEY?t('settings.apikey.copied'):t('settings.apikey.none')); }
let BRIDGE_REVEAL = false;
function champCle(id, idOeil, idCopie, d, revel){
  const inp = document.getElementById(id);
  if(!inp) return;
  if(!d.set){ inp.value = t('settings.apikey.none_open_server'); inp.style.opacity = .6; }
  else { inp.style.opacity = 1; inp.value = revel ? OAI_KEY : d.masked; }
  const oeil = document.getElementById(idOeil);
  if(oeil) oeil.style.display = d.set ? '' : 'none';
  const copie = document.getElementById(idCopie);
  if(copie) copie.style.display = d.set ? '' : 'none';
}
function renderApiKey(d){
  OAI_KEY = d.key || '';
  const host = d.host || location.hostname;
  document.getElementById('oai-url').value = 'http://'+host+':'+d.port+'/v1';
  champCle('oai-key', 'oai-key-eye', 'oai-key-copy', d, OAI_REVEAL);
  champCle('bridge-key', 'bridge-key-eye', 'bridge-key-copy', d, BRIDGE_REVEAL);
  OAI_SET = !!d.set;
}
let OAI_SET = false;
function apiKeyMenu(anchor){
  popMenu(anchor, [
    {label: t('api.key_generate'), run: ()=>apiKeyAction('generate')},
    {label: t('api.key_set'), run: ()=>apiKeySet()},
    OAI_SET && '-',
    OAI_SET && {label: t('api.key_clear'), danger: true, run: ()=>apiKeyAction('clear')},
  ].filter(Boolean), {side:'below'});
}
async function loadApiKey(){ renderApiKey(await jget('/api/apikey')); }
async function downloadExport(url){
  toast(t('settings.export.preparing'));
  try{
    const r = await jfetch(url);
    if(!r.ok){ toast(t('settings.error_prefix') + 'HTTP ' + r.status); return; }
    let text = await r.text();
    if((r.headers.get('Content-Type')||'').includes('json')){
      try{ const v = JSON.parse(text); if(typeof v === 'string') text = v; }catch(_){}
    }
    const blob = new Blob([text]);
    const cd = r.headers.get('Content-Disposition') || '';
    const m = cd.match(/filename="([^"]+)"/);
    const name = m ? m[1] : 'ajean-conversation.' + (url.includes('format=json') ? 'json' : 'md');
    const blobURL = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = blobURL; a.download = name;
    document.body.appendChild(a); a.click(); a.remove();
    setTimeout(()=>URL.revokeObjectURL(blobURL), 10000);
    toast(t('settings.export.exported_prefix') + name);
  }catch(e){ toast(t('settings.error_prefix') + e.message); }
}
function renderNetwork(st){
  if(!st) return;
  const cb = document.getElementById('lan-toggle');
  if(cb) cb.checked = !!st.exposed;
  const warn = document.getElementById('lan-warn');
  if(!warn) return;
  if(!st.exposed){
    warn.style.display = '';
    warn.innerHTML = '<div class="muted" style="margin:0">'+t('settings.network.local_only_warning')+'</div>';
    return;
  }
  if(st.hint){
    warn.style.display = '';
    warn.innerHTML = '<div style="margin:0;color:var(--err)">⚠ '
      + escHtml(st.hint).replace(/\n/g,'<br>') + '</div>';
    return;
  }
  warn.style.display = 'none';
}
async function loadNetwork(){
  try{ const r = await jget('/api/network'); renderNetwork(r && r.status); }catch(e){}
}
async function toggleLAN(){
  const cb = document.getElementById('lan-toggle');
  const on = cb.checked;
  const r = await jpost('/api/network', {exposed:on});
  if(!r || !r.ok){ cb.checked = !on; toast(t('settings.error_prefix') + ((r&&r.error)||'')); return; }
  renderNetwork(r.status);
  if(await askConfirm(t('settings.network.restart_confirm_msg'),
                      {title: on ? t('settings.network.open_title') : t('settings.network.close_title'), okText:t('settings.network.restart_ok')})){
    await act('restart'); 
  }
  loadApiKey();
}
function toggleKeyReveal(){ OAI_REVEAL=!OAI_REVEAL; const inp=document.getElementById('oai-key'); if(OAI_KEY) inp.value = OAI_REVEAL ? OAI_KEY : (OAI_KEY.slice(0,8)+'…'+OAI_KEY.slice(-4)); const eye=document.getElementById('oai-key-eye'); if(eye){ eye.title = OAI_REVEAL ? t('settings.apikey.hide') : t('settings.apikey.show'); eye.classList.toggle('on', OAI_REVEAL); } }
function toggleBridgeKeyReveal(){ BRIDGE_REVEAL=!BRIDGE_REVEAL; const inp=document.getElementById('bridge-key'); if(OAI_KEY) inp.value = BRIDGE_REVEAL ? OAI_KEY : (OAI_KEY.slice(0,8)+'…'+OAI_KEY.slice(-4)); const eye=document.getElementById('bridge-key-eye'); if(eye){ eye.title = BRIDGE_REVEAL ? t('settings.apikey.hide') : t('settings.apikey.show'); eye.classList.toggle('on', BRIDGE_REVEAL); } }
async function apiKeyAction(action){
  if(action==='clear' && !await askConfirm(t('settings.apikey.remove_confirm_msg'), {title:t('settings.apikey.remove_confirm_title'), okText:t('settings.apikey.remove_ok')})) return;
  if(action==='generate' && OAI_KEY && !await askConfirm(t('settings.apikey.regenerate_confirm_msg'), {title:t('settings.apikey.regenerate_confirm_title'), okText:t('settings.apikey.regenerate_ok')})) return;
  OAI_REVEAL=(action==='generate'); 
  toast(t('settings.applying'));
  renderApiKey(await jpost('/api/apikey', {action}));
}
async function apiKeySet(){
  const k = await askPrompt(t('settings.apikey.set_prompt_msg'), {title:t('settings.apikey.set_prompt_title'), placeholder:'sk-…'});
  if(!k || !k.trim()) return;
  OAI_REVEAL=true; toast(t('settings.applying'));
  renderApiKey(await jpost('/api/apikey', {action:'set', key:k.trim()}));
}
async function toggleInternet(){
  const on=document.getElementById('internet-toggle').checked;
  renderInternet(await jpost('/api/internet',{enabled:on}));
}
const LINK_BROWSERS=['auto','chrome','edge','brave','chromium'];
async function loadOpen(){
  try{
    const r=await jget('/api/open');
    const sel=document.getElementById('link-browser');
    if(!r || !r.ok || !r.available || !sel) return;
    for(const o of sel.options){
      o.disabled = o.value==='auto' ? false : r.available[o.value]===false;
    }
  }catch(e){}
}
function applyLinkBrowser(v){
  const val=LINK_BROWSERS.indexOf(v)>=0 ? v : 'auto';
  try{ localStorage.setItem('aidros-link-browser', val); }catch(e){}
  const sel=document.getElementById('link-browser');
  if(sel && document.activeElement!==sel) sel.value=val;
  return val;
}
async function setLinkBrowser(v){
  const val=applyLinkBrowser(v);
  await jpost('/api/prefs',{link_browser:val});
  toast(t('settings.link_browser_saved'));
}
async function loadAll(){
  const P={};
  const lance=(nom,f)=>{ if(!P[nom]) P[nom]=f(); return P[nom]; };
  const T=[loadStatus,loadTelemetry,loadCfg,loadPresets,loadAgent,loadInternet,loadComputer,loadMCP,loadApiKey,loadNetwork,loadPrefs,loadOpen,loadEngine,loadMoe,loadExl3,loadBridge,loadCluster,loadSemantic,loadTasks]
    .map(f=>lance(f.name,f));
  const HPROPRIETAIRE={cfg:'loadCfg',presets:'loadPresets','internet-status':'loadInternet','mcp-list':'loadMCP',vram:'loadTelemetry','ram-details':'loadTelemetry'};
  for(const id of HRESERVE){
    const p=P[HPROPRIETAIRE[id]];
    if(!p) continue; 
    p.then(()=>libereBloc(id),()=>libereBloc(id));
  }
  await Promise.allSettled(T);
  releaseHeights(); 
}
async function act(a){
  toast(a+'…');
  let r;
  try{ r = await jpost('/api/'+a); }
  catch(_){ toast(t('settings.engine_action_error') + ' ' + a); return; }
  if(r && r.ok === false){
    const detail = (r.out && r.out !== 'ok') ? r.out : (r.error || '');
    askAlert(detail || (t('settings.engine_action_error') + ' ' + a),
      {title: t('settings.engine_action_failed_title')});
  }
  setTimeout(loadAll,1500);
}
