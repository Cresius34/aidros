let CLOUD_PHASE = '';
let LAST_BOOT=null; 
let LAST_PRESET=null; 
async function loadStatus(){
  if(document.hidden) return; 
  const s=await jget('/api/status');
  if(typeof s.preset!=='undefined'){
    if(LAST_PRESET!==null && s.preset!==LAST_PRESET && typeof loadPresets==='function'){
      loadPresets();
    }
    LAST_PRESET=s.preset;
  }
  if(typeof s.boot!=='undefined'){
    if(LAST_BOOT!==null && s.boot!==LAST_BOOT){
      if(typeof memUnlockDone!=='undefined') memUnlockDone=false;
      if(typeof loadMemEnc==='function') loadMemEnc();
    }
    LAST_BOOT=s.boot;
  }
  const el=document.getElementById('status-svc');
  let cls='err', txt=t('status.stopped');
  if(s.active && s.health){ cls='ok'; txt=t('status.ready'); }
  else if(s.load_error){ cls='err'; txt=t('status.error'); }
  else if(s.active){ cls='loading'; txt=t('status.loading'); }
  CLOUD_PHASE = s.cloud_phase || '';
  const cloudPill = {checking:['loading','status.cloud_checking'], sleeping:['ok','status.cloud_sleeping'], deploying:['loading','status.cloud_deploying'],
                     downloading:['loading','status.cloud_downloading'], loading:['loading','status.cloud_loading']}[CLOUD_PHASE];
  if(cloudPill && s.active && !s.load_error){ cls=cloudPill[0]; txt=t(cloudPill[1]); }
  const svcWasSkel = !!el.querySelector('.skel');
  el.className='statuspill '+cls;
  el.textContent=txt ? txt.charAt(0).toUpperCase()+txt.slice(1) : '';
  if(svcWasSkel){ el.classList.remove('fadein'); void el.offsetWidth; el.classList.add('fadein'); }
  MODEL_READY = !!(s.active && s.health);
  MODEL_LOADING = !!(s.active && !s.health && !s.load_error);
  STATUS_SEEN = true;
  if(typeof syncSendBtn==='function') syncSendBtn();
  if(s.ctx){ CTX_MAX=s.ctx; updateCtxMeter(); }
  if(s.version){
    document.getElementById('ver').textContent='v'+s.version;
  }
  const wb=document.getElementById('app-warn');
  if(wb){
    if(s.warn){ wb.textContent='⚠ '+s.warn; wb.style.display=''; }
    else { wb.style.display='none'; }
  }
  const me=document.getElementById('model-err');
  if(me){
    if(s.load_error){ me.textContent='⚠ '+s.load_error; me.style.display=''; }
    else { me.style.display='none'; }
  }
  const lf=document.getElementById('loadflags-fix');
  if(lf){ lf.style.display = s.migrate_load_flags ? '' : 'none'; }
}
async function migrateLoadFlags(){
  const btn=document.getElementById('loadflags-btn');
  if(btn){ btn.dataset.busy='1'; btn.style.pointerEvents='none'; btn.textContent=t('loadflags.updating'); }
  try{
    const r=await jpost('/api/loadflags/migrate', {});
    if(!r || r.ok===false) throw new Error(r && r.error ? r.error : 'échec');
  }catch(e){
    if(btn){ btn.style.pointerEvents=''; btn.textContent=t('loadflags.btn'); }
    alert(t('loadflags.error')+(e && e.message ? ' ('+e.message+')' : ''));
    return;
  }
  const lf=document.getElementById('loadflags-fix');
  if(lf) lf.style.display='none'; 
}
async function checkServerFreshness(){
  if(!/(^|\.)ajean\.link$/.test(location.hostname)) return; 
  const box=document.getElementById('server-stale');
  if(!box) return;
  let r;
  try{ r=await jget('/api/update'); }catch(e){ return; } 
  if(!r || r.error || !r.available || !r.latest){ box.style.display='none'; return; }
  const cur=r.current ? ' ('+t('status.stale_currently')+' v'+escHtml(r.current)+')' : '';
  box.innerHTML='⚠ '+t('status.stale_intro')+cur+'. '+
    t('status.stale_new_version')+' <b>v'+escHtml(r.latest)+'</b> '+t('status.stale_recommend')+' '+
    '<span style="white-space:nowrap"><span id="stale-go" style="cursor:pointer;text-decoration:underline">'+t('status.update_btn')+'</span></span>';
  box.style.display='';
  const go=document.getElementById('stale-go');
  if(go) go.onclick=function(){
    box.innerHTML='⏳ '+t('status.update_in_progress');
    if(typeof toast==='function') toast(t('status.update_launched_toast'));
    if(typeof applyUpdate==='function') applyUpdate('server-stale');
  };
}

async function checkAppUpdate(){
  if(/(^|\.)ajean\.link$/.test(location.hostname)) return; 
  const box=document.getElementById('app-update');
  if(!box) return;
  let r;
  try{ r=await jget('/api/update'); }catch(e){ return; } 
  if(!r || r.error || !r.available || !r.latest){ box.hidden=true; return; }
  box.innerHTML='<span class="au-dot"></span><span>'+t('update.banner_prefix')+' <b>v'+escHtml(r.latest)+'</b> '+t('update.banner_suffix')+'</span>';
  box.hidden=false;
}

async function onAppUpdateClick(){
  if(!await askConfirm(t('status.update_confirm'), {title:t('status.update_btn'), okText:t('status.update_btn')})) return;
  applyUpdate('app-update');
}
async function manualUpdateCheck(){
  toast(t('status.checking'));
  let r;
  try{ r=await jget('/api/update'); }catch(e){ toast(t('status.network_error')); return; }
  if(r && r.error){ toast(t('status.error_prefix')+' '+r.error); return; }
  const box=document.getElementById('app-update');
  if(r && r.available && r.latest){
    if(box){ box.innerHTML='<span class="au-dot"></span><span>'+t('update.banner_prefix')+' <b>v'+escHtml(r.latest)+'</b> '+t('update.banner_suffix')+'</span>'; box.hidden=false; }
    toast(t('status.new_version_prefix')+' v'+r.latest);
  } else {
    if(box) box.hidden=true;
    toast(t('status.up_to_date'));
  }
}
function toggleSvcLog(){
  const box=document.getElementById('svc-log-box');
  if(!box) return;
  const show = box.style.display==='none';
  box.style.display = show ? '' : 'none';
  if(show){ loadSvcLog(); showPaths(); }
}
async function loadSvcLog(){
  const el=document.getElementById('svc-log');
  if(!el) return;
  el.textContent=t('status.log_loading');
  try{
    const r=await jget('/api/service/log?n=120');
    el.textContent = (r && r.log && r.log.trim()) ? r.log : t('status.log_empty_full');
    el.scrollTop = el.scrollHeight;
  }catch(e){ el.textContent=t('status.log_unavailable_prefix')+' '+e; }
}
async function copySvcLog(btn){
  const el=document.getElementById('svc-log');
  const txt=(el && el.textContent) || '';
  if(!txt.trim()){ toast(t('status.log_empty_short')); return; }
  try{ await navigator.clipboard.writeText(txt); }
  catch(_){ const ta=document.createElement('textarea'); ta.value=txt; document.body.appendChild(ta); ta.select(); try{ document.execCommand('copy'); }catch(__){} ta.remove(); }
  if(btn){ const old=btn.textContent; btn.textContent=t('status.copied'); setTimeout(()=>{ btn.textContent=old; },1500); }
}
async function showPaths(){
  const el=document.getElementById('paths-msg');
  if(!el) return;
  el.textContent=t('status.loading_dots');
  try{
    const p=await jget('/api/paths');
    const rows=[[t('status.path_data'),p.home],[t('status.path_database'),p.database],[t('status.path_models'),p.models],[t('status.path_presets'),p.presets],[t('status.path_memory'),p.memory],[t('status.path_workspace'),p.workspace],[t('status.path_backends'),p.backends],[t('status.path_exe'),p.exe]];
    el.innerHTML=rows.map(r=>'<div style="margin-bottom:4px">'+r[0]+'<br><code style="word-break:break-all">'+escHtml(r[1]||'')+'</code></div>').join('');
  }catch(e){ el.textContent=t('status.generic_error'); }
}
let _updBusy=false;
async function applyUpdate(boxId){
  if(_updBusy) return;
  _updBusy=true;
  const msg=document.getElementById(boxId||'app-update');
  if(msg){ msg.hidden=false; msg.textContent=t('status.downloading_installing'); }
  try{
    const ac=new AbortController(); const tmr=setTimeout(()=>ac.abort(), 10*60*1000);
    let r;
    try{ r=await (await jfetch('/api/update/apply',{method:'POST',headers:{'Content-Type':'application/json'},body:'{}',signal:ac.signal})).json(); }
    finally{ clearTimeout(tmr); }
    if(r.ok){
      if(msg) msg.innerHTML='✓ '+t('status.installed_prefix')+' <b>v'+escHtml(r.version)+'</b>.<br>'+(r.restart||'');
      if(r.restarting){ toast(t('status.update_applied_toast')); setTimeout(loadAll, 6000); }
    }
    else if(msg){ msg.textContent=t('status.failed_prefix')+' '+(r.error||t('status.unknown')); }
  }catch(e){ if(msg) msg.textContent=t('status.update_error'); }
  finally{ _updBusy=false; }
}
let CTX_MAX=0, CTX_USED=0, MODEL_READY=false;
let MODEL_LOADING=false;
let STATUS_SEEN=false;
function setCtxUsed(n){ CTX_USED=n||0; updateCtxMeter(); }
let COMPACTIONS=0;
function setCompactCount(n){
  COMPACTIONS=n||0;
  const el=document.getElementById('ctx-compactions');
  if(!el) return;
  if(COMPACTIONS>0){
    el.textContent='· '+COMPACTIONS+t('status.compacted_suffix');
    el.title=t('status.compact_tooltip_prefix')+' '+COMPACTIONS+' '+t('status.compact_tooltip_suffix');
    el.style.display='inline';
  } else {
    el.style.display='none';
  }
}
function updateCtxMeter(){
  if(!CTX_MAX) return;
  const pct=Math.min(100, Math.round(CTX_USED*100/CTX_MAX));
  const fill=document.getElementById('ctx-fill');
  fill.style.width=pct+'%';
  fill.style.background = pct>=90 ? 'var(--err,#c44)' : pct>=70 ? 'var(--warn,#c93)' : 'var(--ok,#3a7)';
  const ct=document.getElementById('ctx-text');
  ct.textContent=fmtCtxTokens(CTX_USED)+' / '+fmtCtxTokens(CTX_MAX);
  ct.title=t('status.ctx_used_prefix')+' '+CTX_USED.toLocaleString('fr')+' / '+CTX_MAX.toLocaleString('fr')+' '+t('status.ctx_tokens_suffix')+' ('+pct+'%)';
  COMPACT_AVAILABLE = (pct>=50 && CTX_USED>0);
}
let COMPACT_AVAILABLE = false;
function fmtCtxTokens(n){
  n = n||0;
  if(n < 1000) return String(n);
  const k = n/1000;
  return (k>=100 ? Math.round(k) : (Math.round(k*10)/10).toFixed(1).replace(/\.0$/,'')) + 'K';
}
let REASON_EFFORT = null; 
let REASON_MOE = false;
function reasonLevel(){
  const e=(REASON_EFFORT||'').trim();
  return REASON_MOE ? ((!e || e==='high') ? 'xhigh' : e) : e;
}
function updateReasonBtn(eff, moe){
  REASON_EFFORT = eff==null ? REASON_EFFORT : eff;
  if(moe!=null) REASON_MOE = !!moe;
  const btn=document.getElementById('reason-btn');
  if(!btn) return;
  const e=reasonLevel();
  if(!e){ btn.style.display='none'; return; }
  btn.style.display='flex';
  const n={low:1, medium:2, high:3, xhigh:4}[e] || 0;
  btn.querySelectorAll('.rb').forEach(p=>{ p.style.opacity = (Number(p.dataset.l)<=n) ? '1' : '.28'; });
  btn.title = t('status.reason_level_prefix')+' '+e+' '+t('status.reason_level_suffix');
}
function toggleReasonMenu(ev){
  ev.stopPropagation();
  const menu=document.getElementById('reason-menu'), cur=reasonLevel();
  menu.querySelectorAll('button').forEach(b=>{
    b.classList.toggle('on', b.dataset.eff===cur); 
    b.style.display = (REASON_MOE && b.dataset.eff==='high') ? 'none' : '';
  });
  toggleMenu(menu, document.getElementById('reason-btn'), {side:'above', align:'right'});
}
const closeReasonMenu = ()=>closeMenu();
async function pickReason(eff){
  closeReasonMenu();
  const prev=REASON_EFFORT;
  updateReasonBtn(eff);                 
  try{
    const r=await jpost('/api/reasoning', {effort:eff});
    if(!r || !r.ok){ throw new Error((r&&r.error)||t('status.unknown')); }
    toast(t('status.reason_toast_prefix')+' '+(eff||t('status.reason_default')));
  }catch(err){
    updateReasonBtn(prev);              
    toast(t('status.reason_set_failed'));
  }
}
function swapContent(el, html){
  if(!el) return;
  const fade = !!el.querySelector('.skel');
  el.innerHTML = html;
  if(fade){ el.classList.remove('fadein'); void el.offsetWidth; el.classList.add('fadein'); }
}
function cloudCardStatus(g){
  if(g.busy) return escHtml(t('status.cloud_busy'));
  if(g.off_at){
    const pre = g.phase==='leaving' ? t('status.cloud_leaving_in') : t('status.cloud_off_in');
    return '<span class="cloud-cd" data-off="'+Number(g.off_at)+'" data-pre="'+escHtml(pre)+'">'+escHtml(cloudCountdownText(pre, g.off_at))+'</span>';
  }
  return escHtml(g.status||'');
}
function fmtCountdown(ms){
  const s = Math.max(0, Math.round(ms/1000));
  return Math.floor(s/60)+':'+String(s%60).padStart(2,'0');
}
function cloudCountdownText(pre, offAt){
  const left = Number(offAt) - Date.now();
  return left > 0 ? pre+' '+fmtCountdown(left) : t('status.cloud_stopping');
}
function tickCloudCountdown(){
  document.querySelectorAll('.cloud-cd').forEach(el=>{ el.textContent = cloudCountdownText(el.dataset.pre, el.dataset.off); });
}
setInterval(tickCloudCountdown, 1000);
function barLvl(pct){ return pct >= 90 ? ' lvl-hi' : pct >= 75 ? ' lvl-mid' : ''; }
function renderVram(gpus){
  swapContent(document.getElementById('vram'), (gpus||[]).map(g=>{
    if(g.cloud && g.phase==='downloading'){
      const pct = g.total ? Math.min(100, Math.round(g.used*100/g.total)) : 0;
      const go = v => (v/1024).toFixed(1).replace('.', ',');
      return '<div class="stat"><div class="stat-h"><span class="stat-n">'+escHtml(g.name)+'</span>'+
        '<span class="stat-v">'+go(g.used)+(g.total ? ' / '+go(g.total) : '')+' Go</span></div>'+
        '<div class="bar"><div style="width:'+pct+'%"></div></div>'+
        '<div class="stat-s">'+escHtml(g.status||'')+'</div></div>';
    }
    if(g.cloud && !g.awake) return '<div class="stat"><div class="stat-h"><span class="stat-n">'+escHtml(g.name)+'</span>'+
      '<span class="stat-v">'+(g.total? (g.total/1024).toFixed(0)+' GiB' : '')+'</span></div>'+
      '<div class="stat-s">'+cloudCardStatus(g)+(g.billing? ' · '+escHtml(cloudCreditText(g.billing)) : '')+'</div></div>';
    const pct=Math.round(g.used*100/g.total);
    const temp = g.temp > 0 ? ' · '+g.temp+' °C' : '';
    const unified = g.unified ? ' · '+escHtml(t('status.unified_mem')) : '';
    return '<div class="stat"><div class="stat-h"><span class="stat-n">'+g.name+'</span>'+
      '<span class="stat-v">'+(g.used/1024).toFixed(1)+' / '+(g.total/1024).toFixed(1)+' GiB</span></div>'+
      '<div class="bar'+barLvl(pct)+'"><div style="width:'+pct+'%"></div></div>'+
      '<div class="stat-s">GPU '+g.util+' %'+temp+unified+(g.cloud?' · '+cloudCardStatus(g):'')+(g.billing? ' · '+escHtml(cloudCreditText(g.billing)) : '')+'</div></div>';
  }).join('')); 
}
function renderRam(m){
  const box=document.getElementById('ram-details');
  if(!m || !m.total){ if(box) box.style.display='none'; return; }
  if(box) box.style.display='';
  const pct=Math.round(m.used*100/m.total);
  swapContent(document.getElementById('ram'),
    '<div class="stat"><div class="stat-h"><span class="stat-n">'+t('status.ram_label')+'</span>'+
    '<span class="stat-v">'+(m.used/1024).toFixed(1)+' / '+(m.total/1024).toFixed(1)+' GiB</span></div>'+
    '<div class="bar'+barLvl(pct)+'"><div style="width:'+pct+'%"></div></div>'+
    '<div class="stat-s">'+pct+' % '+t('status.used_pct_suffix')+'</div></div>');
}
async function loadVram(){
  if(document.hidden) return; 
  renderVram(await jget('/api/vram'));
}
async function loadRam(){
  if(document.hidden) return;
  renderRam(await jget('/api/ram'));
}
let TELEMETRY_LEGACY=false;
async function loadTelemetry(){
  if(document.hidden) return; 
  if(TELEMETRY_LEGACY){ await Promise.allSettled([loadVram(), loadRam()]); return; }
  let d;
  try{ d=await jget('/api/telemetry'); }
  catch(e){ TELEMETRY_LEGACY=true; await Promise.allSettled([loadVram(), loadRam()]); return; }
  if(!d || (d.vram===undefined && d.ram===undefined)){ TELEMETRY_LEGACY=true; await Promise.allSettled([loadVram(), loadRam()]); return; }
  renderVram(d.vram||[]);
  renderRam(d.ram||null);
}
let ENGINE_CMDLINE='';
async function loadCfg(){
  const [c, lc] = await Promise.all([jget('/api/config'), jget('/api/engine').catch(()=>null)]);
  const row=(k,v,title)=>'<div class="kv"><span>'+k+'</span><span title="'+String(title!=null?title:v).replace(/"/g,'&quot;')+'">'+String(v)+'</span></div>';
  const rows=[];
  if(/^modal$/i.test(c.CLOUD||'')){
    rows.push(row(t('status.cfg_engine'), 'GPU Cloud (Modal)'));
    rows.push(row('GPU', c.CLOUD_GPU||'A10G'));
    if(c.CLOUD_MODEL) rows.push(row('MODEL', c.CLOUD_MODEL.split('?')[0].split('/').pop(), c.CLOUD_MODEL));
    if(c.CLOUD_DRAFT) rows.push(row('DRAFT', c.CLOUD_DRAFT.split('?')[0].split('/').pop(), c.CLOUD_DRAFT));
    if(c.CLOUD_N_PREDICT) rows.push(row('N_PREDICT', c.CLOUD_N_PREDICT));
    ['CTX','KV_TYPE','BATCH','UBATCH','NGL'].filter(k=>c[k]).forEach(k=>rows.push(row(k, c[k])));
    const sp=(c.EXTRA_ARGS||'').match(/--spec-type\s+(\S+)/);
    if(sp) rows.push(row('SPEC', sp[1]));
    swapContent(document.getElementById('cfg'), rows.join(''));
    updateReasonBtn(c.REASONING_EFFORT || '', false);
    return;
  }
  if(c.EXTERNAL==='1'){
    rows.push(row(t('external.cfg_type_label'), t('external.title')));
    if(c.EXTERNAL_MODEL) rows.push(row(t('external.model_label'), c.EXTERNAL_MODEL));
    if(c.CTX) rows.push(row('CTX', c.CTX));
    if(c.EXTERNAL_URL){
      let host=c.EXTERNAL_URL;
      try{ host=new URL(c.EXTERNAL_URL).host; }catch(e){}
      rows.push(row(t('external.url_label'), host, c.EXTERNAL_URL));
    }
    if(c.EXTERNAL_KEY){
      const k=c.EXTERNAL_KEY;
      const mask=k.length>8 ? k.slice(0,4)+'…'+k.slice(-4) : '••••';
      rows.push(row(t('external.key_label'), mask, ''));
    }
    swapContent(document.getElementById('cfg'), rows.join(''));
    updateReasonBtn('', false);
    return;
  }
  if(c.ENGINE==='moe'){
    const [s, cl] = await Promise.all([jget('/api/moe').catch(()=>null), jget('/api/engine/cmdline').catch(()=>null)]);
    let fam=null, fit=null;
    for(const f of (s&&s.families)||[]){ const x=f.fits.find(x=>x.active); if(x){ fam=f; fit=x; } }
    const d=fit&&fit.details;
    ENGINE_CMDLINE=(cl&&cl.cmdline)||'';
    const cp=ENGINE_CMDLINE ? '<button class="cfg-copy" onclick="copyText(ENGINE_CMDLINE, t(\'status.cmdline_copied\'))" title="'+escHtml(t('status.cmdline_copy')+' : '+ENGINE_CMDLINE)+'"><svg viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg></button>' : '';
    rows.push(row(t('status.cfg_engine')+cp, moeEngineLabel(s&&s.version)));
    if(fam) rows.push(row('MODEL', fam.label+' '+fit.quant.id));
    if(d){
      const k=n=>(+n>=1024 ? Math.round(+n/1024)+'K' : n);
      rows.push(row('CTX', d.ctx));
      rows.push(row('KV', d.kv+(d.kv_resident ? ' · '+k(d.kv_resident)+' VRAM' : '')));
      rows.push(row('MTP', d.spec));
      rows.push(row('PREFILL', d.prefill ? k(d.prefill) : 'auto'));
      rows.push(row('EXPERTS', d.drop ? 'mlock' : d.mmap ? 'mmap' : 'RAM', d.drop ? t('moe.d_drop') : d.mmap ? t('moe.d_mmap') : t('moe.d_inram')));
    }else if(c.CTX) rows.push(row('CTX', c.CTX));
    swapContent(document.getElementById('cfg'), rows.join(''));
    updateReasonBtn(c.REASONING_EFFORT || '', true);
    return;
  }
  if(c.ENGINE==='exl3'){
    const [s, cl] = await Promise.all([jget('/api/exl3').catch(()=>null), jget('/api/engine/cmdline').catch(()=>null)]);
    ENGINE_CMDLINE=(cl&&cl.cmdline)||'';
    const cp=ENGINE_CMDLINE ? '<button class="cfg-copy" onclick="copyText(ENGINE_CMDLINE, t(\'status.cmdline_copied\'))" title="'+escHtml(t('status.cmdline_copy')+' : '+ENGINE_CMDLINE)+'"><svg viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg></button>' : '';
    const ins=s&&s.installed;
    rows.push(row(t('status.cfg_engine')+cp, 'ExLlama'+(ins&&ins.exllamav3 ? ' '+ins.exllamav3 : '')));
    if(c.EXL3_MODEL) rows.push(row('MODEL', c.EXL3_MODEL.split(/[\\/]/).pop(), c.EXL3_MODEL));
    if(c.CTX) rows.push(row('CTX', c.CTX));
    rows.push(row('CACHE', (c.EXL3_CACHE_MODE||'FP16')+(c.EXL3_CACHE ? ' · '+c.EXL3_CACHE : '')));
    if(c.EXL3_DRAFT) rows.push(row('SPEC', c.EXL3_DRAFT+(c.EXL3_DRAFT_TOKENS ? ' · '+c.EXL3_DRAFT_TOKENS : '')));
    if(c.EXL3_TP==='1') rows.push(row('TP', c.EXL3_GPU_SPLIT || 'auto'));
    else if(c.EXL3_GPU_SPLIT) rows.push(row('SPLIT', c.EXL3_GPU_SPLIT));
    swapContent(document.getElementById('cfg'), rows.join(''));
    updateReasonBtn(c.REASONING_EFFORT || '', false);
    return;
  }
  if(c.BIN){
    let v;
    if(lc && lc.prebuilt && lc.prebuilt.in_use) v=t('status.engine_prebuilt');
    else if(lc && lc.compiled && lc.compiled.in_use) v=t('status.engine_compiled');
    else v=t('status.engine_custom_prefix')+' '+c.BIN;
    const cl=await jget('/api/engine/cmdline').catch(()=>null);
    ENGINE_CMDLINE=(cl&&cl.cmdline)||'';
    const cp=ENGINE_CMDLINE ? '<button class="cfg-copy" onclick="copyText(ENGINE_CMDLINE, t(\'status.cmdline_copied\'))" title="'+escHtml(t('status.cmdline_copy')+' : '+ENGINE_CMDLINE)+'"><svg viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg></button>' : '';
    rows.push(row(t('status.cfg_engine')+cp, v, c.BIN));
  }
  const ly=c.MODEL ? await jget('/api/model/layers').catch(()=>null) : null;
  ['MODEL','CTX','BATCH','UBATCH','NGL'].filter(k=>c[k]).forEach(k=>{
    let v=c[k]; if(k==='MODEL') v=v.split(/[\\/]/).pop();
    if(k==='NGL' && ly && ly.ok){ rows.push(row(k, v+' / '+ly.ngl_max, t('status.ngl_max_title').replace('{n}', ly.ngl_max).replace('{l}', ly.layers))); return; }
    rows.push(row(k, v));
  });
  const m=(c.EXTRA_ARGS||'').match(/--n-cpu-moe\s+(\d+)/);
  if(m) rows.push(row('N-CPU-MOE', m[1]));
  swapContent(document.getElementById('cfg'), rows.join(''));
  updateReasonBtn(c.REASONING_EFFORT || '', false);
}
