function openBenchModal(){ showModal('bench-modal'); }
function closeBenchModal(){ hideModal('bench-modal'); }
async function runBenchUI(){
  const btn = document.getElementById('btn-bench');
  const rerun = document.getElementById('bench-rerun');
  const body = document.getElementById('bench-body');
  openBenchModal();
  if(btn) btn.disabled = true;
  if(rerun) rerun.disabled = true;
  body.innerHTML =
    '<div style="text-align:center;padding:20px 0">' +
    '<div class="spinner" style="margin:0 auto"></div>' +
    '<div class="muted" style="margin-top:8px">'+t('models.bench.desc')+'</div>' +
    '</div>';
  try{
    const r = await jget('/api/bench');
    if(!r.ok){
      body.innerHTML = '<div style="color:var(--err);text-align:center">'+t('models.bench.error')+r.error+'</div>';
      return;
    }
    const x = r.result;
    body.innerHTML =
      '<div style="display:grid;grid-template-columns:1fr 1fr;gap:16px;text-align:center">' +
        '<div style="padding:14px;background:var(--panel);border:1px solid var(--border);border-radius:8px">' +
          '<div class="muted" style="font-size:11px;text-transform:uppercase;letter-spacing:.1em">'+t('chat.prefill_cap')+'</div>' +
          '<div style="font-size:26px;color:var(--accent);font-weight:600;margin:6px 0">'+x.prompt_per_second.toFixed(0)+'</div>' +
          '<div class="muted">tok/s</div>' +
          '<div class="muted" style="font-size:11px;margin-top:8px">'+x.prompt_n+' tok · '+(x.prompt_ms/1000).toFixed(2)+'s</div>' +
        '</div>' +
        '<div style="padding:14px;background:var(--panel);border:1px solid var(--border);border-radius:8px">' +
          '<div class="muted" style="font-size:11px;text-transform:uppercase;letter-spacing:.1em">'+t('chat.decode_cap')+'</div>' +
          '<div style="font-size:26px;color:var(--ok);font-weight:600;margin:6px 0">'+x.predicted_per_second.toFixed(1)+'</div>' +
          '<div class="muted">tok/s</div>' +
          '<div class="muted" style="font-size:11px;margin-top:8px">'+x.predicted_n+' tok · '+(x.predicted_ms/1000).toFixed(2)+'s</div>' +
        '</div>' +
      '</div>' +
      '<div class="muted" style="text-align:center;font-size:11px">'+t('models.bench.total')+' '+x.elapsed_sec.toFixed(2)+'s</div>';
  } finally {
    if(btn) btn.disabled = false;   
    if(rerun) rerun.disabled = false;
    loadPresets();
  }
}
async function switchTo(n,name,id){
  if(!await askConfirm(t('models.switch_confirm_prefix')+name+t('models.switch_confirm_suffix'), {title:t('models.switch_title'), okText:t('models.switch_ok')})) return;
  toast(t('models.switching'));
  pendingPreset = n; loadPresets();
  const r=await jpost('/api/switch',id?{id:id}:{n:n},15*60*1000);
  if(!r.ok){ pendingPreset = 0; toast(t('chat.error')); loadPresets(); return; }
  toast(t('models.switched'));
  try{ await loadPresets(); }catch(e){}
  for(let i=0; i<40 && pendingPreset===n; i++){
    await new Promise(r=>setTimeout(r,1500));
    try{ await loadPresets(); }catch(e){}
  }
  pendingPreset = 0;
  loadAll();
}
let editingKey = '', editingKind = 'preset';
function KIND(kind){
  const K = {
    preset: {label:'', newLabel:t('models.preset.new_label'), nameHint:t('models.preset.name_hint'),
             param:'id',   getUrl:'/api/preset', saveUrl:'/api/preset/save', delUrl:'/api/preset/delete', reload:()=>loadPresets()},
    mem:    {label:t('models.mem.label'),   newLabel:t('models.mem.new_label'),  nameHint:t('models.mem.name_hint'),
             param:'name', getUrl:'/api/mem',    saveUrl:'/api/mem/save',    delUrl:'/api/mem/delete',    reload:()=>loadMem()},
  };
  return K[kind];
}
let openSeq = 0;
async function openItem(kind, key){
  const K = KIND(kind);
  const seq = ++openSeq;
  editingKind = kind; editingKey = key || '';
  document.getElementById('modal-title').textContent = key ? (K.label ? K.label + ' · ' + key : key) : K.newLabel;
  document.getElementById('m-name').value = key || '';
  document.getElementById('m-name').placeholder = K.nameHint;
  document.getElementById('m-content').value = '';
  document.getElementById('m-del').style.display = key ? 'inline-flex' : 'none';
  const benchBtn = document.getElementById('btn-bench');
  if(benchBtn) benchBtn.style.display = (kind === 'preset' && key && key === ACTIVE_PRESET_ID) ? 'inline-flex' : 'none';
  const modelRow = document.getElementById('m-model-row');
  const engineRow = document.getElementById('m-engine-row'); 
  const settingsRow = document.getElementById('m-settings-row');
  const samplingRow = document.getElementById('m-sampling-row');
  const rawHead = document.getElementById('m-raw-head');
  const rawToggle = document.getElementById('m-raw-toggle');
  const rawBody = document.getElementById('m-raw-body');
  const rawCaret = document.getElementById('m-raw-caret');
  document.getElementById('modal').classList.toggle('kind-mem', kind === 'mem');
  const sysRow = document.getElementById('m-sys-row');
  if(sysRow){
    sysRow.style.display = kind === 'preset' ? '' : 'none';
    document.getElementById('m-sysprompt').value = '';
    document.getElementById('m-sys-body').style.display = 'none';
    document.getElementById('m-sys-caret').classList.remove('open');
  }
  if(engineRow) engineRow.style.display = kind === 'preset' ? '' : 'none';
  const runRow = document.getElementById('m-run-row');
  if(runRow) runRow.style.display = kind === 'preset' ? '' : 'none';
  document.getElementById('modal').classList.remove('run-cloud', 'eng-exl3', 'eng-moe');
  if(kind === 'preset'){
    modelRow.style.display = 'flex';
    settingsRow.style.display = 'flex';
    if(samplingRow) samplingRow.style.display = 'flex';
    const sb = document.getElementById('m-sampling-body'); if(sb) sb.style.display = 'none';
    const sc = document.getElementById('m-sampling-caret'); if(sc) sc.classList.remove('open');
    document.getElementById('m-hf-url').value = '';
    resetDlUI();
    rawHead.textContent = t('models.raw_config');
    rawToggle.style.display = '';
    rawBody.style.display = 'none';
    rawCaret.classList.remove('open');
    document.getElementById('m-dir-path').value = '';
    setModelDirsOpen(false);
  } else {
    modelRow.style.display = 'none';
    settingsRow.style.display = 'none';
    if(samplingRow) samplingRow.style.display = 'none';
    rawHead.textContent = t('models.raw_content');
    rawToggle.style.display = 'none';
    rawBody.style.display = '';
  }
  const modalEl=document.getElementById('modal');
  modalEl.classList.add('loading');
  showModal('modal');
  const mHead=modalEl.querySelector('.modal-head');
  if(mHead) modalEl.querySelector('.modal-card').style.setProperty('--mh', mHead.offsetHeight+'px');
  const topPeBody=()=>{ const b=document.querySelector('#modal .pe-body'); if(b) b.scrollTop=0; };
  topPeBody();
  const memProj = (kind==='mem' && typeof MEM_VIEW_PROJECT!=='undefined' && MEM_VIEW_PROJECT) ? ('&project='+encodeURIComponent(MEM_VIEW_PROJECT)) : '';
  const r = await jfetch(K.getUrl + '?' + K.param + '=' + encodeURIComponent(key||'') + memProj);
  const d = await r.json();
  if(seq !== openSeq) return;              
  const display = d.name || key || '';
  document.getElementById('modal-title').textContent = key ? (K.label ? K.label + ' · ' + display : display) : K.newLabel;
  document.getElementById('m-name').value = display;
  document.getElementById('m-content').value = d.content || '';
  if(kind === 'preset'){
    const sp = document.getElementById('m-sysprompt'); if(sp) sp.value = d.sysprompt || '';
    document.getElementById('m-quant').value = currentQuantInTextarea();
    populateSettings();
    syncRunMode();
    attachDownload();                      
    await Promise.all([loadExl3(), populateModelPicker(), populateMmproj(), populateSpecDraft(), populateDlDirs()]);
    await populateBackend();
    if(seq !== openSeq) return;
  }
  modalEl.classList.add('no-anim');
  modalEl.classList.remove('loading');
  fitSelects();
  topPeBody();
  requestAnimationFrame(()=>requestAnimationFrame(()=>modalEl.classList.remove('no-anim')));
}

function fmtSize(b){
  if(b > 1e9) return (b/1e9).toFixed(1)+' GB';
  if(b > 1e6) return (b/1e6).toFixed(0)+' MB';
  if(b > 1e3) return (b/1e3).toFixed(0)+' KB';
  return b+' B';
}
function unquoteVal(v){
  v = String(v==null?'':v).trim();
  const q = v[0];
  if(v.length >= 2 && (q === '"' || q === "'") && v[v.length-1] === q) return v.slice(1,-1);
  return v;
}
function readEnvKey(txt, key){
  const m = String(txt).match(new RegExp('^[ \\t]*'+key+'[ \\t]*=(.*)$','m'));
  return m ? unquoteVal(m[1]) : '';
}
function currentModelInTextarea(){
  return readEnvKey(document.getElementById('m-content').value, 'MODEL');
}
function escHtml(s){
  return String(s==null?'':s).replace(/[&<>"']/g, c =>
    ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
}
function samePath(a, b){
  const n = x => String(x||'').trim().replace(/\\/g,'/').replace(/\/+$/,'').toLowerCase();
  return !!a && !!b && n(a) === n(b);
}
function baseName(p){ return String(p||'').replace(/\\/g,'/').split('/').pop().trim(); }
async function populateModelPicker(){
  const sel = document.getElementById('m-model');
  const list = await jget('/api/models');
  const cur = currentModelInTextarea();
  const groups = [];
  for(const m of (list||[])){
    if(isMmprojName(m.name) && !(samePath(cur, m.value) || samePath(cur, m.path) || samePath(baseName(cur), m.name))) continue;
    let g = groups.find(x => x.dir === m.dir);
    if(!g){ g = {dir: m.dir, home: m.home, items: []}; groups.push(g); }
    g.items.push(m);
  }
  let html = '<option value="">'+t('models.picker.choose')+'</option>';
  let matched = false;
  for(const g of groups){
    let opts = '';
    for(const m of g.items){
      const on = samePath(cur, m.value) || samePath(cur, m.path) ||
                 (g.home && samePath(baseName(cur), m.name)) ? ' selected' : '';
      if(on) matched = true;
      let tag = '';
      if(m.shards > 1) tag = ' · ' + m.shards + ' ' + t('models.picker.files');
      if(m.missing && m.missing.length) tag += ' · ⚠ ' + m.missing.length + ' ' + (m.missing.length>1?t('models.picker.missing_plural'):t('models.picker.missing_singular'));
      opts += '<option value="'+escHtml(m.value)+'"'+on+'>'+escHtml(m.name)+'  ('+fmtSize(m.size)+tag+')</option>';
    }
    html += groups.length > 1
      ? '<optgroup label="'+escHtml(g.home ? t('models.picker.aidros_folder') : g.dir)+'">'+opts+'</optgroup>'
      : opts;
  }
  if(cur && !matched){
    html += '<option value="" disabled selected>('+escHtml(cur)+' '+t('models.picker.not_found_suffix')+')</option>';
  }
  sel.innerHTML = html;
  if(cur && !matched) setModelDirsOpen(true);
}
function setModelDirsOpen(open){
  const b = document.getElementById('m-dirs-body');
  const c = document.getElementById('m-dirs-caret');
  if(!b) return;
  b.style.display = open ? '' : 'none';
  if(c) c.classList.toggle('open', open);
  if(open) populateModelDirs();
}
function toggleModelDirs(){
  setModelDirsOpen(document.getElementById('m-dirs-body').style.display === 'none');
}
async function populateModelDirs(){
  const box = document.getElementById('m-dirs-list');
  if(!box) return;
  let d = {};
  try{ d = await jget('/api/models/dirs'); }catch(_){ return; }
  box.innerHTML = '';
  for(const x of (d.dirs||[])){
    const row = document.createElement('div');
    const p = document.createElement('span');
    p.textContent = x.path + ' ';
    const info = document.createElement('span');
    info.className = 'muted';
    const n = x.count >= 0 ? (x.count + ' ' + (x.count>1?t('models.dirs.models_plural'):t('models.dirs.models_singular'))) : t('models.dirs.unreadable');
    const free = x.free >= 0 ? ', ' + fmtSize(x.free) + ' ' + t('models.dirs.free') : '';
    info.textContent = '(' + n + free + (x.home ? ', '+t('models.dirs.aidros_folder') : '') + ')';
    row.append(p, info);
    if(!x.home){
      const del = document.createElement('button');
      del.className = 'pe-link';
      del.textContent = t('models.dirs.remove');
      del.style.marginLeft = '8px';
      del.onclick = () => removeModelDir(x.path);
      row.append(del);
    }
    box.append(row);
  }
}
async function addModelDir(){
  const inp = document.getElementById('m-dir-path');
  const p = inp.value.trim();
  if(!p){ toast(t('models.dirs.enter_path')); return; }
  const r = await jpost('/api/models/dirs', {path: p, action: 'add'});
  if(!r.ok){ toast(t('common.error_prefix') + (r.error||'')); return; }
  inp.value = '';
  toast(t('models.dirs.added'));
  await Promise.all([populateModelDirs(), populateModelPicker(), populateDlDirs()]);
}
async function removeModelDir(p){
  const r = await jpost('/api/models/dirs', {path: p, action: 'remove'});
  if(!r.ok){ toast(t('common.error_prefix') + (r.error||'')); return; }
  toast(t('models.dirs.removed'));
  await Promise.all([populateModelDirs(), populateModelPicker(), populateDlDirs()]);
}
function onPickModel(){
  const val = document.getElementById('m-model').value;
  if(!val) return;
  const ta = document.getElementById('m-content');
  if(/^\s*MODEL\s*=.*$/m.test(ta.value)){
    ta.value = ta.value.replace(/^\s*MODEL\s*=.*$/m, 'MODEL="'+val+'"');
  } else {
    ta.value = 'MODEL="'+val+'"\n' + ta.value;
  }
  toast('MODEL='+val);
  showNglMax(val);
}

function currentMmprojInTextarea(){
  return readEnvKey(document.getElementById('m-content').value, 'MMPROJ')
      || eaGetValued('--mmproj');
}
function onPickMmproj(){
  eaSetValued('--mmproj', '');
  cfgWriteKey('MMPROJ', document.getElementById('m-mmproj').value);
  syncMmprojCpuRow();
}
function syncMmprojCpuRow(){
  const row = document.getElementById('s-mmproj-cpu-row');
  if(!row) return;
  row.style.display = currentMmprojInTextarea() ? '' : 'none';
}
function isMmprojName(name){ return /mmproj/i.test(String(name||'')); }
async function populateMmproj(){
  const sel = document.getElementById('m-mmproj');
  if(!sel) return;
  const list = await jget('/api/models');
  const cur = currentMmprojInTextarea();
  const items = (list||[]).filter(m => isMmprojName(m.name));
  let html = '<option value="">'+t('models.mmproj.none')+'</option>';
  let matched = false;
  for(const m of items){
    const on = samePath(cur, m.value) || samePath(cur, m.path) ||
               samePath(baseName(cur), m.name) ? ' selected' : '';
    if(on) matched = true;
    html += '<option value="'+escHtml(m.value)+'"'+on+'>'+escHtml(m.name)+' ('+fmtSize(m.size)+')</option>';
  }
  if(cur && !matched){
    html += '<option value="'+escHtml(cur)+'" selected>'+escHtml(baseName(cur)||cur)+' '+t('models.picker.not_found_paren')+'</option>';
  }
  sel.innerHTML = html;
}

function currentBinInTextarea(){
  return readEnvKey(document.getElementById('m-content').value, 'BIN');
}
function sameBinPath(a, b){
  const n = x => String(x||'').replace(/\\/g,'/').replace(/\/+$/,'').toLowerCase();
  return !!a && !!b && n(a) === n(b);
}
function setBinInTextarea(val){
  const ta = document.getElementById('m-content');
  if(/^\s*BIN\s*=.*$/m.test(ta.value)) ta.value = ta.value.replace(/^\s*BIN\s*=.*$/m, 'BIN="'+val+'"');
  else ta.value = 'BIN="'+val+'"\n' + ta.value;
}
function underDir(p, dir){
  const n = x => String(x||'').replace(/\\/g,'/').replace(/\/+$/,'').toLowerCase();
  return !!p && !!dir && n(p).startsWith(n(dir)+'/');
}
let beFastPath = '', beOptPath = '', beFastDir = '';
let beCurrentMode = 'custom';
function renderBackendAvailability(){
  const note = document.getElementById('be-avail-note');
  if(!note) return;
  const miss = [];
  if(!beFastPath) miss.push(t('preset.engine_fast'));
  if(!beOptPath)  miss.push(t('preset.engine_opt'));
  if(miss.length){
    note.textContent = miss.join(', ') + ' : ' + t('preset.engine_not_installed_badge');
    note.style.display = '';
  } else {
    note.textContent = '';
    note.style.display = 'none';
  }
}
function showBackendWarn(mode){
  const warn = document.getElementById('be-warn'); if(!warn) return;
  document.getElementById('be-warn-text').textContent =
    t(mode === 'fast' ? 'preset.engine_warn_fast' : mode === 'exl3' ? 'preset.engine_warn_exl3' : 'preset.engine_warn_opt');
  warn.dataset.mode = mode;
  warn.style.display = '';
}
function hideBackendWarn(){
  const warn = document.getElementById('be-warn'); if(warn) warn.style.display = 'none';
}
function beWarnInstall(){
  const warn = document.getElementById('be-warn');
  const mode = (warn && warn.dataset.mode) || 'fast';
  if(typeof closeModal === 'function') closeModal();
  if(mode === 'exl3'){ openExl3(); return; }
  const side = document.getElementById('side');
  if(side && !side.classList.contains('open') && typeof toggleSide === 'function') toggleSide();
  const det = document.getElementById('lc-details');
  if(det){ det.open = true; det.scrollIntoView({block:'center'}); }
  if(mode === 'opt') return;
  if(typeof engRepair === 'function') engRepair();
}
async function populateBackend(){
  let lc = {}; try{ lc = await jget('/api/engine'); }catch(_){}
  beFastPath = (lc.prebuilt && lc.prebuilt.bin) || '';
  beFastDir  = (lc.prebuilt && lc.prebuilt.dir) || '';
  beOptPath  = (lc.compiled && lc.compiled.bin) || '';
  beMoePoses = lc.moteurs || [];
  beMoeCatalogue = lc.catalogue || null;
  let detected = []; try{ detected = (await jget('/api/backends')) || []; }catch(_){}
  const sel = document.getElementById('m-backend-detected');
  let html = '<option value="">'+t('models.backend.or_choose_detected')+'</option>';
  for(const b of (detected||[])) html += '<option value="'+b.path+'">'+b.name+'</option>';
  sel.innerHTML = html;
  document.getElementById('be-drop-hint').textContent = lc.backends_dir
    ? (t('models.backend.drop_hint_prefix')+lc.backends_dir+t('models.backend.drop_hint_suffix')) : '';
  const cur = currentBinInTextarea();
  let mode = 'custom';
  if(cfgReadKey('ENGINE') === 'exl3') mode = 'exl3';
  else if(sameBinPath(cur, beFastPath) || underDir(cur, beFastDir)) mode = 'fast';
  else if(sameBinPath(cur, beOptPath)) mode = 'opt';
  const radio = document.querySelector('input[name=m-be][value='+mode+']');
  if(radio) radio.checked = true;
  beCurrentMode = mode;
  renderBackendAvailability();
  hideBackendWarn();
  toggleBackendCustom(mode);
  if(mode === 'custom') document.getElementById('m-backend-path').value = cur;
  syncEngineView();
  syncMoeEngineView();
  await loadGpuDevices();
}
function toggleBackendCustom(mode){
  document.getElementById('m-backend-custom').style.display = (mode==='custom') ? 'block' : 'none';
}

let beMoePoses = [];
let beMoeCatalogue = null;
function moeEstPreset(){
  return cfgReadKey('ENGINE') === 'moe' && cfgReadKey('MOE_RUNTIME') === 'strata-windows';
}
function moeSep(){
  return String(cfgReadKey('MOE_SOURCE')||'').indexOf('\\') >= 0 ? '\\' : '/';
}
function moeDossierDuPreset(){
  const seg = String(cfgReadKey('MOE_SOURCE')||'').replace(/\//g,'\\').split('\\').filter(Boolean).pop();
  return seg || '';
}
function moeNomDuFichier(){
  return baseName(cfgReadKey('MOE_CONFIG')||'');
}
function moeTrouverMoteur(dossier){
  const d = String(dossier||'').toLowerCase();
  return beMoePoses.find(m => String(m.dossier||'').toLowerCase() === d) || null;
}
function moeFormeDuMoteur(m){
  return String((m||{}).forme||'').toLowerCase();
}
function moeCleLibelleMoteur(m){
  const f = moeFormeDuMoteur(m);
  if(f==='nemochonk') return 'moe.engine_nemochonk';
  if(f==='') return 'moe.engine_classic';
  return '';
}
function moePlusRecentParForme(){
  const vu = {};
  for(const m of beMoePoses){
    if(String((m||{}).mill||'')==='') continue;
    const f = moeFormeDuMoteur(m);
    if(!(f in vu)) vu[f] = String(m.mill);
  }
  return vu;
}
function moeEstLePlusRecentPose(m){
  if(String((m||{}).mill||'')==='') return false;
  const vu = moePlusRecentParForme();
  const f = moeFormeDuMoteur(m);
  return (f in vu) && vu[f] === String(m.mill);
}
function moeLibelleMoteur(m){
  const cle = moeCleLibelleMoteur(m);
  let l = cle ? t(cle) : 'Strata ' + m.mill + (m.forme ? ' · ' + m.forme : '');
  l = l + ' ' + m.mill;
  if(!m.complet) l += ' · ' + t('preset.engine_moe_incomplete_short');
  return l;
}
function moeNoteMoteur(m, config){
  const el = document.getElementById('m-moe-note');
  if(!el) return;
  if(!m){ el.textContent = t('preset.engine_moe_absent'); return; }
  if(!m.complet){ el.textContent = t('preset.engine_moe_incomplete'); return; }
  if(!config){ el.textContent = t('preset.engine_moe_choose_config'); return; }
  el.textContent = moeNoteCatalogue(m) || t('preset.engine_moe_note');
  el.classList.toggle('moe-note-recent', !!moeNoteCatalogue(m));
}
function moeVersionCompare(a, b){
  const na = String(a).split('.').map(n => parseInt(n, 10) || 0);
  const nb = String(b).split('.').map(n => parseInt(n, 10) || 0);
  for(let i = 0; i < Math.max(na.length, nb.length); i++){
    const x = na[i] || 0, y = nb[i] || 0;
    if(x !== y) return x < y ? -1 : 1;
  }
  return 0;
}
function moeNoteCatalogue(m){
  const cat = beMoeCatalogue;
  if(!cat || !m) return '';
  const neuf = (cat.moteurs || {})[moeFormeDuMoteur(m)];
  if(neuf && moeVersionCompare(String((m.mill||'')), String(neuf)) < 0) return t('moe.catalogue_plus_recent').replace('{0}', neuf);
  const control = String(cat.control || '');
  if(control && String(m.control || '') && moeVersionCompare(String(m.control), control) < 0) return t('moe.catalogue_control_plus_recent').replace('{0}', control);
  return '';
}
function moeGardeConfig(m, nomFichier){
  const configs = (m && m.configs) || [];
  const nom = String(nomFichier||'').toLowerCase();
  if(nom && configs.some(c => String(c).toLowerCase() === nom)) return nomFichier;
  return configs.length === 1 ? configs[0] : '';
}
function moeRemplirConfigs(dossier, nomFichier){
  const m = moeTrouverMoteur(dossier);
  const sel = document.getElementById('m-moe-config');
  let html = '<option value="">—</option>';
  for(const c of ((m && m.configs) || [])) html += '<option value="'+escHtml(c)+'">'+escHtml(String(c).replace(/\.json$/i,''))+'</option>';
  sel.innerHTML = html;
  const garde = moeGardeConfig(m, nomFichier);
  sel.value = garde;
  moeNoteMoteur(m, garde);
}
function moeRemplirMoteurs(dossier, nomFichier){
  const sel = document.getElementById('m-moe-moteur');
  let html = '';
  for(const m of beMoePoses) html += '<option'+(moeEstLePlusRecentPose(m)?' class="moe-moteur-recent"':'')+' value="'+escHtml(m.dossier||'')+'">'+escHtml(moeLibelleMoteur(m))+(moeEstLePlusRecentPose(m)?' · '+escHtml(t('moe.moteur_plus_recent_pose')):'')+'</option>';
  if(dossier && !moeTrouverMoteur(dossier)) html = '<option value="">'+escHtml(dossier)+'</option>' + html;
  sel.innerHTML = html;
  sel.value = moeTrouverMoteur(dossier) ? dossier : '';
  moeRemplirConfigs(sel.value, nomFichier);
}
function syncMoeEngineView(){
  const on = moeEstPreset();
  document.getElementById('modal').classList.toggle('eng-moe', on);
  if(on) moeRemplirMoteurs(moeDossierDuPreset(), moeNomDuFichier());
}
function onMoeMoteur(){
  const sel = document.getElementById('m-moe-moteur');
  const dossier = sel.value;
  const m = moeTrouverMoteur(dossier);
  const sep = moeSep();
  const config = moeGardeConfig(m, moeNomDuFichier());
  if(dossier){
    cfgWriteKey('MOE_SOURCE', 'moe' + sep + dossier);
    cfgWriteKey('MOE_PYTHON', 'moe' + sep + dossier + sep + 'python' + sep + 'python.exe');
    if(m && m.backend) cfgWriteKey('MOE_BACKEND', m.backend);
  }
  cfgWriteKey('MOE_CONFIG', (dossier && config) ? ('moe' + sep + dossier + sep + config) : '');
  moeRemplirConfigs(dossier, config);
}
function onMoeConfig(){
  const dossier = document.getElementById('m-moe-moteur').value;
  const config = document.getElementById('m-moe-config').value;
  if(dossier && config) cfgWriteKey('MOE_CONFIG', 'moe' + moeSep() + dossier + moeSep() + config);
  moeNoteMoteur(moeTrouverMoteur(dossier), config);
}
function onBackendMode(mode){
  if((mode === 'fast' && !beFastPath) || (mode === 'opt' && !beOptPath) || (mode === 'exl3' && !exl3Installed())){
    showBackendWarn(mode);
    const back = document.querySelector('input[name=m-be][value='+beCurrentMode+']');
    if(back) back.checked = true;
    toggleBackendCustom(beCurrentMode);
    return;
  }
  hideBackendWarn();
  toggleBackendCustom(mode);
  if(mode === 'exl3'){
    beCurrentMode = 'exl3';
    exl3Select();
    toast(t('preset.engine_exl3_selected'));
    return;
  }
  if(cfgReadKey('ENGINE') === 'exl3'){ cfgWriteKey('ENGINE', ''); syncEngineView(); }
  if(mode === 'fast'){
    setBinInTextarea(beFastPath); beCurrentMode = 'fast'; toast(t('models.backend.engine_precompiled'));
    loadGpuDevices();
  } else if(mode === 'opt'){
    setBinInTextarea(beOptPath); beCurrentMode = 'opt'; toast(t('models.backend.engine_compiled'));
    loadGpuDevices();
  } else {
    beCurrentMode = 'custom';
  }
}
function onCustomPath(){
  const v = document.getElementById('m-backend-path').value.trim();
  if(v){ setBinInTextarea(v); loadGpuDevices(); }
}
function onPickDetected(){
  const v = document.getElementById('m-backend-detected').value;
  if(!v) return;
  document.getElementById('m-backend-path').value = v;
  setBinInTextarea(v); toast(t('models.backend.engine_custom'));
  loadGpuDevices();
}


const GPU_THUMB = 16;
let gpuDevices = [];
const gpuCache = {}; 

async function prefetchGpuDevices(bin){
  if(!bin || gpuCache[bin]) return;
  try{
    const r = await jpost('/api/backends/devices', {bin});
    if(r && r.ok) gpuCache[bin] = r.devices || [];
  }catch(_){}
}

async function loadGpuDevices(){
  const group = document.getElementById('m-gpu-group');
  const bin = currentBinInTextarea();
  if(!bin){ group.hidden = true; gpuDevices = []; return; }
  if(gpuCache[bin]){ gpuDevices = gpuCache[bin]; renderGpu(); return; }
  let r = {};
  try{ r = await jpost('/api/backends/devices', {bin}); }catch(_){ r = {ok:false}; }
  if(currentBinInTextarea() !== bin) return;
  gpuDevices = (r.ok && r.devices) ? r.devices : [];
  if(r.ok) gpuCache[bin] = gpuDevices;
  renderGpu();
}

function selectedGpuIds(){
  const sel = eaGetValued('--device').split(',').filter(Boolean);
  const known = gpuDevices.map(d => d.id);
  const kept = sel.filter(id => known.includes(id));
  return kept.length ? kept : known; 
}

function gpuEsc(t){
  return String(t).replace(/[<>&"]/g, c => ({'<':'&lt;','>':'&gt;','&':'&amp;','"':'&quot;'}[c]));
}

function renderGpu(){
  const group = document.getElementById('m-gpu-group');
  if(gpuDevices.length < 2){ group.hidden = true; return; }
  const sel = selectedGpuIds();
  let html = gpuDevices.map(d => {
    const gb = d.total_mib > 0 ? ' · ' + (d.total_mib/1024).toFixed(1).replace('.', ',') + ' Go' : '';
    return '<div class="pe-row">'
      + '<span class="pe-row-l">' + gpuEsc(gpuLabel(d))
      + '<span class="pe-sub">' + gpuEsc(d.id) + gb + '</span></span>'
      + '<span class="pe-row-c"><label class="pe-switch"><input type="checkbox" value="' + gpuEsc(d.id) + '"'
      + (sel.includes(d.id) ? ' checked' : '') + ' onchange="onGpuPick()"><span class="pe-sl"></span></label></span>'
      + '</div>';
  }).join('');
  if(sel.length > 1) html += splitHtml(sel);
  if(sel.length > 1) html += splitModeHtml();
  document.getElementById('m-gpu-list').innerHTML = html;
  document.getElementById('m-gpu-note').textContent = sel.length === gpuDevices.length
    ? t('models.gpu.all_used')
    : t('models.gpu.only_prefix') + sel.map(id => gpuLabel(gpuById(id))).join(', ') + t('models.gpu.only_suffix');
  group.hidden = false;
  if(sel.length > 1) paintSplit();
}

function gpuById(id){ return gpuDevices.find(d => d.id === id) || {id}; }
function gpuLabel(d){
  return String((d && d.name) || (d && d.id) || '')
    .replace(/^NVIDIA\s+GeForce\s+/i, '')
    .replace(/^NVIDIA\s+/i, '')
    .replace(/^AMD\s+(Radeon\s+)?/i, '')
    .replace(/^Intel\(R\)\s+/i, '')
    .trim() || (d && d.id) || '';
}

function splitHtml(sel){
  const shares = currentShares(sel);
  let inner;
  if(sel.length === 2){
    inner = '<div class="gpu-split">'
      + '<div class="gpu-bar" id="m-split-bar"></div>'
      + '<input type="range" class="gpu-range" id="m-split-range" min="0" max="100" step="0.5"'
      + ' value="' + (shares[0]*100).toFixed(1) + '" oninput="onSplitRange()"'
      + ' aria-label="part de ' + gpuEsc(gpuLabel(gpuById(sel[0]))) + '"></div>';
  } else {
    inner = '<div class="gpu-bar" id="m-split-bar"></div>'
      + '<div class="gpu-shares">' + sel.map((id, i) =>
        '<label class="gpu-share"><span>' + gpuEsc(gpuLabel(gpuById(id))) + '</span>'
        + '<input type="number" min="0" max="100" step="0.5" value="' + (shares[i]*100).toFixed(1) + '"'
        + ' oninput="onSplitNumbers()"><span class="pe-unit">%</span></label>').join('') + '</div>';
  }
  return '<div class="pe-row">'
    + '<span class="pe-row-l">'+t('models.gpu.split_title')+'<span class="pe-sub">'+t('models.gpu.split_sub')+'</span></span>'
    + '<span class="pe-row-c" id="m-split-state"></span></div>'
    + '<div class="pe-row stack">' + inner
    + '<div class="gpu-legend" id="m-split-legend"></div></div>';
}

function splitModeHtml(){
  const cur = eaGetValued('--split-mode');
  const opt = (v, l) => '<option value="' + v + '"' + (cur === v ? ' selected' : '') + '>' + l + '</option>';
  return '<div class="pe-row">'
    + '<span class="pe-row-l">'+t('models.gpu.split_mode_title')+'<span class="pe-sub">'+t('models.gpu.split_mode_sub')+'</span></span>'
    + '<span class="pe-row-c"><span class="pe-selc"><select onchange="onSplitMode(this.value)">'
    + opt('', t('models.gpu.split_mode_auto'))
    + opt('layer', t('models.gpu.split_mode_layer'))
    + opt('row', t('models.gpu.split_mode_row'))
    + opt('tensor', t('models.gpu.split_mode_tensor'))
    + opt('none', t('models.gpu.split_mode_none'))
    + '</select></span></span></div>';
}
function onSplitMode(v){ eaSetValued('--split-mode', v); }

function currentShares(sel){
  const raw = eaGetValued('--tensor-split').split(',').map(parseFloat).filter(n => !isNaN(n));
  let vals = (raw.length === sel.length) ? raw
    : sel.map(id => gpuById(id).total_mib || 0);
  if(vals.every(v => !v)) vals = sel.map(() => 1);
  const sum = vals.reduce((a, b) => a + b, 0) || 1;
  return vals.map(v => v/sum);
}

function paintSplit(){
  const sel = selectedGpuIds();
  if(sel.length < 2) return;
  const shares = currentShares(sel);
  const bar = document.getElementById('m-split-bar');
  const withThumb = sel.length === 2 && !!document.getElementById('m-split-range');
  if(bar) bar.innerHTML = shares.map((s, i) => {
    const cls = i%2 ? 'alt' : '';
    if(i === shares.length - 1) return '<span class="' + cls + '" style="flex:1"></span>';
    const w = withThumb
      ? 'calc(' + (s*100).toFixed(3) + '% - ' + ((s - 0.5) * GPU_THUMB).toFixed(2) + 'px)'
      : (s*100).toFixed(3) + '%';
    return '<span class="' + cls + '" style="width:' + w + '"></span>';
  }).join('');
  const leg = document.getElementById('m-split-legend');
  if(leg) leg.innerHTML = sel.map((id, i) =>
    '<span><i class="' + (i%2 ? 'alt' : '') + '"></i>' + gpuEsc(gpuLabel(gpuById(id)))
    + ' ' + (shares[i]*100).toFixed(1).replace('.', ',') + ' %</span>').join('');
  const st = document.getElementById('m-split-state');
  if(st) st.innerHTML = eaGetValued('--tensor-split')
    ? '<button class="pe-link" onclick="resetSplit()">'+t('models.gpu.reset')+'</button>'
    : '<span class="pe-unit">'+t('models.gpu.split_mode_auto')+'</span>';
}
function writeSplit(shares){
  const sum = shares.reduce((a, b) => a + b, 0) || 1;
  eaSetValued('--tensor-split', shares.map(s => (s/sum).toFixed(3)).join(','));
  paintSplit();
}
function onSplitRange(){
  const v = parseFloat(document.getElementById('m-split-range').value) / 100;
  writeSplit([v, 1-v]);
}
function onSplitNumbers(){
  const vals = [...document.querySelectorAll('.gpu-share input')].map(i => parseFloat(i.value) || 0);
  if(vals.reduce((a, b) => a + b, 0) <= 0) return; 
  writeSplit(vals);
}
function resetSplit(){
  eaSetValued('--tensor-split', '');
  const sel = selectedGpuIds();
  const r = document.getElementById('m-split-range');
  if(r && sel.length === 2) r.value = (currentShares(sel)[0]*100).toFixed(1);
  const nums = [...document.querySelectorAll('.gpu-share input')];
  if(nums.length){
    const sh = currentShares(sel);
    nums.forEach((inp, i) => { inp.value = (sh[i]*100).toFixed(1); });
  }
  paintSplit();
}

function onGpuPick(){
  const ids = [...document.querySelectorAll('#m-gpu-list input[type=checkbox]:checked')].map(c => c.value);
  if(!ids.length){ toast(t('models.gpu.keep_one')); renderGpu(); return; }
  eaSetValued('--device', ids.length === gpuDevices.length ? '' : ids.join(','));
  if(ids.length < 2) eaSetValued('--tensor-split', '');
  renderGpu();
}

function currentQuantInTextarea(){
  const m = document.getElementById('m-content').value.match(/^\s*#?\s*QUANT\s*=(.*)$/mi);
  return m ? unquoteVal(m[1]) : '';
}
function applyQuant(){
  const val = document.getElementById('m-quant').value.trim();
  const ta = document.getElementById('m-content');
  const re = /^\s*#?\s*QUANT\s*=.*$/mi;
  if(val){
    if(re.test(ta.value)) ta.value = ta.value.replace(re, 'QUANT="'+val+'"');
    else ta.value = ta.value.replace(/\s*$/,'') + '\nQUANT="'+val+'"\n';
  } else {
    ta.value = ta.value.replace(re, '').replace(/\n{3,}/g,'\n\n');
  }
}
function kvSetCombo(val){
  const [k, v] = String(val||'').split('|');
  cfgWriteKey('KV_TYPE', '');           
  cfgWriteKey('KV_TYPE_K', k || '');
  cfgWriteKey('KV_TYPE_V', v || '');
}
function kvReadCombo(){
  const base = cfgReadKey('KV_TYPE');
  const k = cfgReadKey('KV_TYPE_K') || base;
  const v = cfgReadKey('KV_TYPE_V') || base;
  return (k || v) ? (k + '|' + v) : '';
}
function cfgReadKey(key){
  return readEnvKey(document.getElementById('m-content').value, key);
}
function cfgWriteKey(key, val){
  const ta = document.getElementById('m-content');
  val = String(val==null?'':val).trim();
  const reLine = new RegExp('^[ \\t]*'+key+'[ \\t]*=.*$','m');
  if(val === ''){ 
    ta.value = ta.value.replace(new RegExp('^[ \\t]*'+key+'[ \\t]*=.*\\n?','m'),'').replace(/\n{3,}/g,'\n\n');
    return;
  }
  const line = key+'='+(/\s/.test(val) ? '"'+val+'"' : val);
  if(reLine.test(ta.value)) ta.value = ta.value.replace(reLine, line);
  else ta.value = ta.value.replace(/\s*$/,'') + '\n'+line+'\n';
}
function cfgWriteRaw(key, val){
  const ta = document.getElementById('m-content');
  val = String(val==null?'':val).trim();
  const reLine = new RegExp('^[ \\t]*'+key+'[ \\t]*=.*$','m');
  if(val === ''){ ta.value = ta.value.replace(new RegExp('^[ \\t]*'+key+'[ \\t]*=.*\\n?','m'),'').replace(/\n{3,}/g,'\n\n'); return; }
  const line = key+'='+val;
  if(reLine.test(ta.value)) ta.value = ta.value.replace(reLine, line);
  else ta.value = ta.value.replace(/\s*$/,'') + '\n'+line+'\n';
}
function eaSplit(s){
  const out=[]; let cur='', q='', had=false;
  for(const ch of String(s==null?'':s)){
    if(q){ if(ch===q){ q=''; } else { cur+=ch; } }
    else if(ch==='"'||ch==="'"){ q=ch; had=true; }
    else if(ch===' '||ch==='\t'||ch==='\n'||ch==='\r'){ if(cur||had){ out.push(cur); cur=''; had=false; } }
    else { cur+=ch; had=true; }
  }
  if(cur||had) out.push(cur);
  return out;
}
function eaTokens(){ return eaSplit(cfgReadKey('EXTRA_ARGS')); }
function eaQuoteTok(t){ return /\s/.test(t) ? '"'+t+'"' : t; }
function eaSetTokens(t){ cfgWriteRaw('EXTRA_ARGS', t.map(eaQuoteTok).join(' ')); }
function eaHasFlag(flag){ return eaTokens().includes(flag); }
function eaToggleFlag(flag, on){
  const t = eaTokens().filter(x=>x!==flag);
  if(on) t.push(flag);
  eaSetTokens(t);
}
const FIT_SELECT_CSS = typeof CSS !== 'undefined' && CSS.supports && CSS.supports('field-sizing', 'content');
let fitCanvas = null;
function fitSelect(sel){
  if(FIT_SELECT_CSS || !sel || !sel.closest('.pe-row-c')) return;
  const opt = sel.options[sel.selectedIndex];
  const cs = getComputedStyle(sel);
  fitCanvas = fitCanvas || document.createElement('canvas');
  const ctx = fitCanvas.getContext('2d');
  ctx.font = cs.fontStyle+' '+cs.fontWeight+' '+cs.fontSize+' '+cs.fontFamily;
  const w = ctx.measureText(opt ? opt.text : '').width;
  sel.style.width = Math.ceil(w + parseFloat(cs.paddingLeft||0) + parseFloat(cs.paddingRight||0) + 2) + 'px';
}
function fitSelects(){ document.querySelectorAll('#modal .pe-row-c > .pe-selc:not(.wide) select').forEach(fitSelect); }
document.addEventListener('change', e => { if(e.target && e.target.tagName === 'SELECT') requestAnimationFrame(fitSelects); });
function eaLoadMode(){
  const lm = (eaGetValued('--load-mode') || eaGetValued('-lm')).toLowerCase();
  if(lm) return lm === 'auto' ? '' : lm;
  const mlock = eaHasFlag('--mlock'), nommap = eaHasFlag('--no-mmap');
  if(mlock && nommap) return 'mlock';
  if(mlock) return 'mmap+mlock';
  if(nommap) return 'none';
  return '';
}
function eaSetLoadMode(mode){
  let t = eaTokens().filter(x=>x!=='--mlock' && x!=='--no-mmap');
  for(const f of ['--load-mode','-lm']){
    const i = t.indexOf(f);
    if(i>=0){ const hadVal = i+1<t.length && !t[i+1].startsWith('-'); t.splice(i, hadVal?2:1); }
  }
  if(mode) t.push('--load-mode', mode);
  eaSetTokens(t);
  syncLoadModeSub(mode);
}
function syncLoadModeSub(mode){
  const el = document.getElementById('s-loadmode-sub');
  if(el) el.textContent = t('preset.loadmode_'+({'':'auto','mmap+mlock':'mmap_mlock'}[mode] ?? mode));
}
function eaGetValued(flag){
  const t = eaTokens(), i = t.indexOf(flag);
  return (i>=0 && i+1<t.length && !t[i+1].startsWith('-')) ? t[i+1] : '';
}
function eaSetValued(flag, val){
  const t = eaTokens(), i = t.indexOf(flag);
  if(i>=0){ const hadVal = i+1<t.length && !t[i+1].startsWith('-'); t.splice(i, hadVal?2:1); }
  val = String(val||'').trim();
  if(val !== '') t.push(flag, val);
  eaSetTokens(t);
}
async function showNglMax(model){
  const e=document.getElementById('s-ngl'), u=document.getElementById('s-ngl-max'); if(!e) return;
  e.placeholder='999'; e.title=''; if(u) u.textContent='';
  if(!model) return;
  const ly=await jget('/api/model/layers?model='+encodeURIComponent(model)).catch(()=>null);
  if(!ly || !ly.ok) return;
  e.placeholder=String(ly.ngl_max);
  if(u) u.textContent='/ '+ly.ngl_max;
  e.title=t('status.ngl_max_title').replace('{n}', ly.ngl_max).replace('{l}', ly.layers);
}
function populateSettings(){
  const set = (id,v)=>{ const e=document.getElementById(id); if(e) e.value=v; };
  set('s-ctx', cfgReadKey('CTX'));
  set('s-ngl', cfgReadKey('NGL'));
  showNglMax(cfgReadKey('MODEL'));
  set('s-threads', cfgReadKey('THREADS'));
  set('s-batch', cfgReadKey('BATCH'));
  set('s-ubatch', cfgReadKey('UBATCH'));
  set('s-tbatch', cfgReadKey('THREADS_BATCH'));
  set('s-np', eaGetValued('-np'));
  set('s-kv', kvReadCombo());
  set('s-temp', cfgReadKey('TEMP'));
  set('s-topp', cfgReadKey('TOP_P'));
  set('s-topk', cfgReadKey('TOP_K'));
  set('s-minp', cfgReadKey('MIN_P'));
  set('s-presp', cfgReadKey('PRESENCE_PENALTY'));
  set('s-reppen', cfgReadKey('REPEAT_PENALTY'));
  set('s-effort', cfgReadKey('REASONING_EFFORT'));
  set('s-moe', eaGetValued('--n-cpu-moe'));
  set('s-spec-n', eaGetValued('--spec-draft-n-max'));
  setSpecType(eaGetValued('--spec-type'));
  const chk = (id,v)=>{ const e=document.getElementById(id); if(e) e.checked=v; };
  const rz = cfgReadKey('REASONING');
  chk('s-reasoning', /^(on|1|true|auto|deepseek)$/i.test(rz));
  const rzSub = document.getElementById('s-reasoning-sub');
  if(rzSub){
    rzSub.textContent = rz ? t('models.settings.reasoning_sub')
                           : t('models.settings.reasoning_sub_unset');
  }
  chk('s-kvunified', eaHasFlag('--kv-unified'));
  chk('s-flash', eaHasFlag('--flash-attn') && !/^off$/i.test(eaGetValued('--flash-attn')));
  set('s-loadmode', eaLoadMode());
  syncLoadModeSub(eaLoadMode());
  chk('s-mmproj-cpu', eaHasFlag('--no-mmproj-offload'));
  syncMmprojCpuRow();
}
const CLOUD_PROVIDERS = ['modal'];
function runMode(){
  if(CLOUD_PROVIDERS.includes(cfgReadKey('CLOUD').toLowerCase())) return 'modal';
  if(cfgReadKey('EXTERNAL') === '1') return 'external';
  return 'local';
}
function syncRunMode(){
  const mode = runMode();
  document.querySelectorAll('input[name="m-run"]').forEach(r=>{ r.checked = r.value === mode; });
  document.getElementById('m-cloud-body').style.display = mode === 'modal' ? '' : 'none';
  document.getElementById('m-ext-body').style.display = mode === 'external' ? '' : 'none';
  const md = document.getElementById('modal');
  requestAnimationFrame(fitSelects);
  md.classList.toggle('run-cloud', mode === 'modal');
  md.classList.toggle('run-external', mode === 'external');
  const bench = document.getElementById('btn-bench');
  if(bench && mode !== 'local' && !(mode === 'external' && cfgReadKey('EXTERNAL_SERVICE'))) bench.style.display = 'none';
  if(mode === 'modal'){
    document.getElementById('s-cloud-provider').value = cfgReadKey('CLOUD').toLowerCase() || 'modal';
    document.getElementById('s-cloud-gpu').value = cfgReadKey('CLOUD_GPU') || 'A10G';
    document.getElementById('s-cloud-model').value = cfgReadKey('CLOUD_MODEL');
    document.getElementById('s-cloud-draft').value = cfgReadKey('CLOUD_DRAFT');
    document.getElementById('s-cloud-predict').value = cfgReadKey('CLOUD_N_PREDICT');
    document.getElementById('s-cloud-idle').value = cfgReadKey('CLOUD_IDLE');
    document.getElementById('s-cloud-mmproj').value = cfgReadKey('CLOUD_MMPROJ');
    setCloudAddOpen(false);
    loadCloudAccounts();
  } else if(mode === 'external'){
    document.getElementById('s-ext-url').value = cfgReadKey('EXTERNAL_URL');
    document.getElementById('s-ext-model').value = cfgReadKey('EXTERNAL_MODEL');
    document.getElementById('s-ext-key').value = cfgReadKey('EXTERNAL_KEY');
    document.getElementById('s-ext-ctx').value = cfgReadKey('CTX');
    document.getElementById('s-ext-vision').checked = cfgReadKey('EXTERNAL_VISION') === '1';
    document.getElementById('s-ext-status').textContent = '';
  }
}
async function testExternalPreset(){
  const st = document.getElementById('s-ext-status');
  const b = {id: editingKey || '', url: cfgReadKey('EXTERNAL_URL'), model: cfgReadKey('EXTERNAL_MODEL'),
             key: cfgReadKey('EXTERNAL_KEY'), keyTouched: true};
  if(!b.url || !b.model){ st.textContent = t('external.url_model_required'); return; }
  st.textContent = t('external.testing');
  try{
    const r = await jpost('/api/preset/external/test', b);
    st.textContent = r.ok ? '✓ '+t('external.test_ok') : '⚠ '+(r.error || t('external.test_failed'));
  }catch(e){ st.textContent = '⚠ '+t('external.test_failed'); }
}
function setCloudState(state){ document.getElementById('m-cloud-body').dataset.state = state; }
async function loadCloudAccounts(){
  const sel = document.getElementById('s-cloud-prof');
  const cur = cfgReadKey('CLOUD_PROFILE');
  let d = {accounts:[]};
  try{ d = await jget('/api/cloud/accounts'); }catch(e){}
  if(d.installed === false){
    setCloudState('setup');
    const failed = d.runtime === 'error';
    document.getElementById('m-cloud-setup-spin').style.display = failed ? 'none' : '';
    document.getElementById('m-cloud-setup-retry').style.display = failed ? '' : 'none';
    document.getElementById('m-cloud-setup-title').textContent = t(failed ? 'preset.cloud_setup_error' : 'preset.cloud_setup_title');
    document.getElementById('m-cloud-setup-sub').textContent = failed ? (d.error || '') : (d.step ? d.step+'…' : t('preset.cloud_setup_sub'));
    if(!failed) setTimeout(()=>{ if(runMode() === 'modal' && document.getElementById('modal').classList.contains('show')) loadCloudAccounts(); }, 2000);
    return;
  }
  const list = d.accounts || [];
  if(!list.length){ setCloudState('none'); return; }
  setCloudState('ready');
  const act = list.find(a=>a.active);
  const opts = list.filter(a=>!a.active).map(a=>'<option value="'+escHtml(a.name)+'">'+escHtml(a.name)+'</option>');
  sel.innerHTML = '<option value="">'+escHtml(act ? act.name : t('preset.cloud_account_default'))+'</option>' + opts.join('');
  if(cur && !list.some(a=>a.name===cur)) sel.insertAdjacentHTML('beforeend','<option value="'+escHtml(cur)+'">'+escHtml(cur)+'</option>');
  sel.value = (act && cur === act.name) ? '' : cur;
  fitSelect(sel);
  loadCloudCredit();
}
async function retryCloudRuntime(){
  try{ await jpost('/api/cloud/runtime', {}); }catch(e){}
  loadCloudAccounts();
}
async function loadCloudCredit(){
  const val = document.getElementById('s-cloud-credit');
  const sub = document.getElementById('s-cloud-credit-sub');
  const p = cfgReadKey('CLOUD_PROFILE');
  val.textContent = '…'; sub.textContent = '';
  let d = null;
  try{ d = await jget('/api/cloud/billing?profile='+encodeURIComponent(p)); }catch(e){}
  if(cfgReadKey('CLOUD_PROFILE') !== p) return; 
  if(!d || d.error || d.month_cost == null){ val.textContent = '—'; sub.textContent = (d && d.error) || t('preset.cloud_credit_na'); return; }
  const usd = v => Number(v).toFixed(2).replace('.', ',')+' $';
  if(d.credit_left != null){
    val.textContent = usd(d.credit_left);
    sub.textContent = t('preset.cloud_credit_sub').replace('{used}', usd(d.month_cost)).replace('{month}', usd(d.credit_month));
  } else {
    val.textContent = usd(d.month_cost);
    sub.textContent = t('preset.cloud_credit_sub_paid');
  }
  if(d.billed > 0) sub.textContent += ' · '+t('preset.cloud_credit_billed')+' '+usd(d.billed);
}
function cloudCreditText(d){
  if(!d || d.error || d.month_cost == null) return '';
  const usd = v => Number(v).toFixed(2).replace('.', ',')+' $';
  return d.credit_left != null ? t('preset.cloud_credit_left_short').replace('{left}', usd(d.credit_left))
                               : t('preset.cloud_credit_month')+' '+usd(d.month_cost);
}
function onCloudProfile(){
  cfgWriteKey('CLOUD_PROFILE', document.getElementById('s-cloud-prof').value);
  loadCloudCredit();
}
function onCloudProvider(p){ cfgWriteKey('CLOUD', p); syncRunMode(); }
function onRunMode(mode){
  cfgWriteKey('CLOUD', mode === 'modal' ? 'modal' : '');
  cfgWriteKey('EXTERNAL', mode === 'external' ? '1' : '');
  if(mode === 'modal' && !cfgReadKey('CLOUD_GPU')) cfgWriteKey('CLOUD_GPU', 'A10G');
  syncRunMode();
}
function setCloudAddOpen(open){
  document.getElementById('m-cloud-add').style.display = open ? '' : 'none';
  document.getElementById('m-cloud-add-caret').classList.toggle('open', open);
  if(open) document.getElementById('m-cloud-add-name').focus();
}
function cloudAddNote(txt){ document.getElementById('m-cloud-add-note').textContent = txt; }
async function addCloudAccount(){
  const inp = document.getElementById('m-cloud-add-name');
  const btn = document.getElementById('m-cloud-add-btn');
  const name = inp.value.trim();
  if(!/^[A-Za-z0-9_-]{1,40}$/.test(name)){ cloudAddNote(t('preset.cloud_account_name_invalid')); inp.focus(); return; }
  const win = window.open('', '_blank');
  btn.disabled = true; inp.disabled = true;
  cloudAddNote(t('preset.cloud_account_starting'));
  const done = (msg)=>{ btn.disabled = false; inp.disabled = false; cloudAddNote(msg); };
  let r;
  try{ r = await jpost('/api/cloud/accounts/add', {name}); }catch(e){ r = {error: String(e)}; }
  if(!r || !r.url){ if(win) win.close(); done((r && r.error) || t('preset.cloud_account_fail')); return; }
  if(win) win.location = r.url; else window.open(r.url, '_blank');
  cloudAddNote(t('preset.cloud_account_wait'));
  for(let i=0; i<450; i++){
    await new Promise(res=>setTimeout(res, 2000));
    let st; try{ st = await jget('/api/cloud/accounts/add?name='+encodeURIComponent(name)); }catch(e){ continue; }
    if(st.state === 'ok'){
      cfgWriteKey('CLOUD_PROFILE', name);
      inp.value = '';
      await loadCloudAccounts();
      done(t('preset.cloud_account_ok'));
      setTimeout(()=>{ setCloudAddOpen(false); cloudAddNote(t('preset.cloud_account_add_note')); }, 2500);
      return;
    }
    if(st.state === 'error'){ done(st.error || t('preset.cloud_account_fail')); return; }
  }
  done(t('preset.cloud_account_fail'));
}
function setSpecType(v){
  const sel = document.getElementById('s-spec');
  if(!sel) return;
  v = String(v || '').trim();
  if(v && ![...sel.options].some(o => o.value === v)){
    const opt = document.createElement('option');
    opt.value = v; opt.textContent = v + ' ' + t('models.settings.spec_type_in_config');
    sel.appendChild(opt);
  }
  sel.value = v;
  syncSpecRow();
  syncSpecDraftRow();
}
function specNeedsDraft(v){
  v = String(v || '');
  return v.indexOf('draft-') === 0;
}
function syncSpecDraftRow(){
  const sel = document.getElementById('s-spec');
  const row = document.getElementById('s-spec-draft-row');
  if(!sel || !row) return;
  row.style.display = specNeedsDraft(sel.value) ? '' : 'none';
  syncSpecDraftEmptyLabel();
}
function specDraftEmptyLabel(){
  const sel = document.getElementById('s-spec');
  return (sel && sel.value === 'draft-mtp') ? t('models.settings.spec_draft_builtin') : t('models.settings.spec_draft_none');
}
function syncSpecDraftEmptyLabel(){
  const ds = document.getElementById('m-spec-draft');
  if(ds && ds.options.length){ ds.options[0].textContent = specDraftEmptyLabel(); }
}
function currentSpecDraftInTextarea(){
  return readEnvKey(document.getElementById('m-content').value, 'MODEL_DRAFT')
      || eaGetValued('--model-draft');
}
function onPickSpecDraft(){
  eaSetValued('--model-draft', '');
  cfgWriteKey('MODEL_DRAFT', document.getElementById('m-spec-draft').value);
}
function isDraftName(name){ return /draft|eagle|mtp|dflash|dspark/i.test(String(name||'')); }
async function populateSpecDraft(){
  const sel = document.getElementById('m-spec-draft');
  if(!sel) return;
  const list = await jget('/api/models');
  const cur = currentSpecDraftInTextarea();
  let html = '<option value="">'+specDraftEmptyLabel()+'</option>';
  let matched = false;
  for(const m of (list||[])){
    if(!isDraftName(m.name)) continue; 
    const on = samePath(cur, m.value) || samePath(cur, m.path) ||
               samePath(baseName(cur), m.name) ? ' selected' : '';
    if(on) matched = true;
    html += '<option value="'+escHtml(m.value)+'"'+on+'>'+escHtml(m.name)+' ('+fmtSize(m.size)+')</option>';
  }
  if(cur && !matched){
    html += '<option value="'+escHtml(cur)+'" selected>'+escHtml(baseName(cur)||cur)+' '+t('models.picker.not_found_paren')+'</option>';
  }
  sel.innerHTML = html;
}
function onEffort(val){
  cfgWriteKey('REASONING_EFFORT', val);
  if(val) eaToggleFlag('--jinja', true);
}
function syncSpecRow(){
  const sel = document.getElementById('s-spec');
  const row = document.getElementById('s-spec-n-row');
  if(!sel || !row) return;
  const on = !!sel.value;
  row.style.display = on ? '' : 'none';
  return on;
}
function onSpecType(){
  const v = document.getElementById('s-spec').value;
  eaSetValued('--spec-type', v);
  if(!v){
    eaSetValued('--spec-draft-n-max', '');
    document.getElementById('s-spec-n').value = '';
  }
  if(!specNeedsDraft(v)){
    eaSetValued('--model-draft', '');
    cfgWriteKey('MODEL_DRAFT', '');
    const ds = document.getElementById('m-spec-draft'); if(ds) ds.value = '';
  }
  syncSpecRow();
  syncSpecDraftRow();
}

function toggleRaw(){
  const b = document.getElementById('m-raw-body');
  const c = document.getElementById('m-raw-caret');
  const show = b.style.display === 'none';
  b.style.display = show ? '' : 'none';
  if(c) c.classList.toggle('open', show);
}
function toggleSysPrompt(){
  const b = document.getElementById('m-sys-body');
  const c = document.getElementById('m-sys-caret');
  const show = b.style.display === 'none';
  b.style.display = show ? '' : 'none';
  if(c) c.classList.toggle('open', show);
}
function toggleSampling(){
  const b = document.getElementById('m-sampling-body');
  const c = document.getElementById('m-sampling-caret');
  const show = b.style.display === 'none';
  b.style.display = show ? '' : 'none';
  if(c) c.classList.toggle('open', show);
}
const addPreset = async ()=>{
  let moe = false;
  try{ moe = await moeDisponible(); }catch(_){}
  if(!moe){ try{ if (await openMoe() !== false) return; }catch(_){} openItem('preset', ''); return; }
  const oui = await askConfirm(t('presets.pick_engine_ask'), {
    title: t('models.preset.new_label'),
    choices: [{value:'moe', label:t('presets.engine_strata')}, {value:'nemochonk', label:t('presets.engine_nemochonk')}, {value:'llama', label:t('presets.engine_llama')}],
    choice: 'moe',
  });
  if(!oui) return;
  const moteurDemande = askChoice();
  if(moteurDemande==='moe' || moteurDemande==='nemochonk'){
    if(moteurDemande==='nemochonk') moeViserLaForme('nemochonk');
    try{ if (await openMoe() !== false) return; }catch(_){}
  }
  openItem('preset', '');
};
const openPreset = (id)=>openItem('preset', id);
const openMem    = (n)=>openItem('mem', n);
function closeModal(){ hideModal('modal'); document.getElementById('modal').classList.remove('loading'); stopDlPoll(); }
let itemSaveRunning=false;
async function saveItem(){
  if(itemSaveRunning)return;
  const K = KIND(editingKind);
  const name = document.getElementById('m-name').value.trim();
  if(editingKind==='preset'&&cfgReadKey('ENGINE')!=='moe'){
    const rsw = document.getElementById('s-reasoning');
    if(rsw){
      const cur = cfgReadKey('REASONING');
      const active = /^(on|1|true|auto|deepseek)$/i.test(cur);
      if(!rsw.checked){ if(!/^off$/i.test(cur)) cfgWriteKey('REASONING', 'off'); }
      else if(!active){ cfgWriteKey('REASONING', 'on'); }
    }
  }
  const content = document.getElementById('m-content').value;
  if(!name){ toast(t('models.name_required')); return; }
  const payload = editingKind==='preset'
    ? {id: editingKey, name, content, sysprompt: (document.getElementById('m-sysprompt')||{}).value || ''}
    : {name, old: editingKey, content};
  if(editingKind==='mem' && typeof MEM_VIEW_PROJECT!=='undefined' && MEM_VIEW_PROJECT) payload.project = MEM_VIEW_PROJECT;
  const seq=openSeq,button=document.querySelector('#modal .pe-btn.primary');
  const label=button.textContent;itemSaveRunning=true;button.disabled=true;button.setAttribute('aria-busy','true');button.textContent='Enregistrement…';
  try{
    const r = await jpost(K.saveUrl, payload, editingKind==='preset'?15*60*1000:undefined);
    if(!r.ok){ toast(t('common.error_prefix') + (r.error||'')); return; }
    const applyNow = editingKind==='preset' && r.reload;
    toast(t('models.saved'));if(seq===openSeq)closeModal();K.reload();
    if(applyNow && seq===openSeq) switchTo(0, name, r.id);
  }catch(e){toast(e.message);}finally{itemSaveRunning=false;button.disabled=false;button.removeAttribute('aria-busy');button.textContent=label;}
}
async function delItem(){
  if(!editingKey) return;
  const K = KIND(editingKind);
  const name = document.getElementById('m-name').value.trim() || editingKey;
  const msg = t('models.delete_confirm_prefix') + K.label.toLowerCase() + t('models.delete_confirm_mid') + name + t('models.delete_confirm_suffix')
    + (editingKind==='preset' ? '\n\n'+t('models.delete_confirm_gguf_note') : '');
  const opts = {title:t('models.delete_title'), okText:t('models.delete_ok'), danger:true};
  if(editingKind==='preset') opts.check = t('models.delete_check_gguf');
  if(!await askConfirm(msg, opts)) return;
  const delModel = editingKind==='preset' && askChecked();
  const payload = editingKind==='preset'
    ? {id: editingKey, deleteModel: delModel}
    : {name: editingKey};
  if(editingKind==='mem' && typeof MEM_VIEW_PROJECT!=='undefined' && MEM_VIEW_PROJECT) payload.project = MEM_VIEW_PROJECT;
  const r = await jpost(K.delUrl, payload);
  if(!r.ok){ toast(t('common.error_prefix') + (r.error||'')); return; }
  if(delModel){
    if(r.modelError) toast(t('models.delete_preset_ok_model_err') + r.modelError);
    else if(r.modelDeleted) toast(t('models.delete_preset_and_model_ok'));
    else toast(t('models.delete_ok_no_model_ref'));
  } else { toast(t('models.deleted')); }
  closeModal(); K.reload();
}
let dlPoll = null, dlName = '';
function dlEls(){
  return {
    btn:  document.getElementById('m-hf-btn'),
    prog: document.getElementById('m-hf-progress'),
    bar:  document.getElementById('m-hf-bar'),
    cancel: document.getElementById('m-hf-cancel'),
    pause: document.getElementById('m-hf-pause'),
  };
}
function stopDlPoll(){ if(dlPoll){ clearInterval(dlPoll); dlPoll=null; } }
function resetDlUI(){
  const e = dlEls();
  stopDlPoll(); dlName='';
  e.prog.style.display='none'; e.bar.style.display='none';
  e.cancel.style.display='none'; e.pause.style.display='none'; e.btn.disabled=false;
}
let dlDirList = [];
async function populateDlDirs(){
  const sel = document.getElementById('m-hf-dir');
  if(!sel) return;
  let d = {};
  try{ d = await jget('/api/models/dirs'); }catch(_){ return; }
  dlDirList = d.dirs || [];
  const prev = sel.value;
  sel.innerHTML = '';
  for(const x of dlDirList){
    const o = document.createElement('option');
    o.value = x.path;
    o.textContent = x.path + (x.free >= 0 ? ' — ' + fmtSize(x.free) + ' ' + t('models.dirs.free') : '');
    sel.append(o);
  }
  if(prev && dlDirList.some(x => samePath(x.path, prev))) sel.value = prev;
}
async function startDownload(){
  const url = document.getElementById('m-hf-url').value.trim();
  if(!url){ toast(t('models.dl.paste_link')); return; }
  const dir = (document.getElementById('m-hf-dir')||{}).value || '';
  const e = dlEls();
  e.btn.disabled = true;
  e.prog.style.display = 'block';
  e.prog.textContent = t('models.dl.checking_space');
  e.bar.style.display = 'block';
  e.bar.className = 'pe-bar indet';
  e.bar.firstElementChild.style.width = '';
  const p = await jpost('/api/models/download/probe', {url, dir});
  if(!p.ok || !p.enough){
    e.prog.innerHTML = '<span style="color:var(--err)">'+t('common.error_prefix')+escHtml(p.error||t('models.dl.not_enough_space'))+'</span>';
    e.bar.style.display = 'none'; e.btn.disabled=false;
    await populateDlDirs();
    return;
  }
  const nparts = p.parts > 1 ? ' '+t('models.dl.in_n_files_prefix')+p.parts+t('models.dl.in_n_files_suffix') : '';
  e.prog.textContent = fmtSize(p.size)+nparts+' '+t('models.dl.to_download')+' — '+fmtSize(p.free)+' '+t('models.dl.free');
  const r = await jpost('/api/models/download', {url, dir});
  if(!r.ok){
    e.prog.innerHTML = '<span style="color:var(--err)">'+t('common.error_prefix')+(r.error||'')+'</span>';
    e.bar.style.display = 'none'; e.btn.disabled=false; return;
  }
  watchDownload(r.filename);
}
async function cancelDownload(){
  if(!dlName) return;
  const e = dlEls();
  e.cancel.disabled = true;
  await jpost('/api/models/download/cancel', {filename: dlName});
}
let dlPaused = false;
async function togglePauseDownload(){
  if(!dlName) return;
  const e = dlEls();
  e.pause.disabled = true;
  try{
    const r = await jpost('/api/models/download/pause', {filename: dlName, pause: !dlPaused});
    if(r.ok) setDlPaused(r.paused);
  }finally{ e.pause.disabled = false; }
}
function setDlPaused(p){
  dlPaused = !!p;
  const e = dlEls();
  e.pause.textContent = t(dlPaused ? 'preset.download_resume' : 'preset.download_pause');
}
function watchDownload(fname){
  const e = dlEls();
  dlName = fname;
  stopDlPoll();
  e.btn.disabled = true;
  e.prog.style.display = 'block';
  e.bar.style.display = 'block';
  e.cancel.style.display = 'inline';
  e.cancel.disabled = false;
  e.pause.style.display = 'inline';
  e.pause.disabled = false;
  setDlPaused(false);
  const stop = ()=>{ stopDlPoll(); dlName=''; e.btn.disabled=false; e.cancel.style.display='none'; e.pause.style.display='none'; };
  const tick = async ()=>{
    const list = await jget('/api/models/download/status');
    const st = (list||[]).find(d=>d.filename===fname);
    if(!st) return;
    if(st.canceled){
      e.prog.textContent = t('models.dl.canceled')+' — '+fname;
      e.bar.style.display = 'none'; stop(); return;
    }
    if(st.error){
      e.prog.innerHTML = '<span style="color:var(--err)">'+t('common.error_prefix')+st.error+'</span>';
      e.bar.style.display = 'none'; stop(); return;
    }
    if(st.finished){
      e.prog.innerHTML = '<span style="color:var(--ok)">✓ '+fname+' '+t('models.dl.downloaded')+' ('+fmtSize(st.done)+')</span>';
      e.bar.className = 'pe-bar done'; e.bar.firstElementChild.style.width = '100%';
      stop();
      await Promise.all([populateModelPicker(), populateMmproj(), populateSpecDraft(), populateDlDirs()]);
      const pick = (id, cb)=>{
        const s = document.getElementById(id);
        const o = Array.from(s.options).find(o => samePath(baseName(o.value), fname));
        if(o){ s.value = o.value; cb(); }
      };
      if(isMmprojName(fname)) pick('m-mmproj', onPickMmproj);
      else pick('m-model', onPickModel);
      return;
    }
    if(!!st.paused !== dlPaused) setDlPaused(st.paused);
    const pct = st.total>0 ? st.done*100/st.total : 0;
    if(st.total>0){
      e.bar.className = 'pe-bar';
      e.bar.firstElementChild.style.width = Math.min(100, pct).toFixed(1)+'%';
    } else {
      e.bar.className = 'pe-bar indet';
    }
    const tot = st.total>0 ? ' / '+fmtSize(st.total)+' ('+Math.round(pct)+'%)' : '';
    let extra = '';
    if(st.paused) extra += ' — '+t('models.dl.paused');
    else if(st.speed>0){
      extra += ' — '+fmtSize(st.speed)+'/s';
      if(st.total>0){
        const eta = Math.max(0, Math.round((st.total-st.done)/st.speed));
        const m = Math.floor(eta/60), s = eta%60;
        extra += ' — '+t('models.dl.remaining')+' '+(m>0 ? m+' min '+s+' s' : s+' s');
      }
    }
    const part = st.parts > 1 ? ' — '+t('models.dl.file_n_prefix')+(st.part||1)+'/'+st.parts : '';
    e.prog.textContent = '↓ '+fmtSize(st.done)+tot+extra+part+' — '+fname;
  };
  dlPoll = setInterval(tick, 800);
  tick();
}
async function attachDownload(){
  const list = await jget('/api/models/download/status');
  const st = (list||[]).find(d=>!d.finished);
  if(st) watchDownload(st.filename);
}
