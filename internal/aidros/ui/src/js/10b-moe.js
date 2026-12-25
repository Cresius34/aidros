let moeState = null, moeFam = '', moeQuant = '', moeTarget = '', moeBackend = '', moeMoteur = '', moeDossier = '';
let moeVeille = 0;

function moeIdentiteMoteur(m){
  return String((m && (m.dossier || m.mill)) || '');
}

function moeMoteurChoisi(){
  const s = moeState || {};
  const poses = s.moteurs||[];
  return poses.find(m=>moeIdentiteMoteur(m)===moeDossier) || poses.find(m=>m.mill===moeMoteur) || null;
}

function moeViserLaForme(forme){
  const voulu = String(forme||'').toLowerCase();
  const candidats = ((moeState||{}).moteurs||[]).filter(m=>String(m.forme||'').toLowerCase()===voulu);
  if(!candidats.length) return '';
  const tries = candidats.slice().sort((a,b)=>moeVersionCompare(String(b.mill),String(a.mill)));
  const choisi = tries.find(m=>m.complet) || tries[0] || {};
  if(choisi.mill){ moeMoteur = String(choisi.mill); moeDossier = moeIdentiteMoteur(choisi); }
  return moeMoteur;
}

function moeFamille(){
  const s = moeState || {};
  return (s.families||[]).find(f=>f.id===moeFam) || null;
}

function moeMoteursCompat(){
  const poses = (moeState||{}).moteurs || [];
  const f = moeFamille();
  const compatibles = (f && f.moteurs_compatibles) || [];
  if(!compatibles.length) return poses;
  const trie = compatibles.map(m=>poses.find(p=>p.mill===m)).filter(p=>!!p);
  const courant = poses.find(p=>moeIdentiteMoteur(p)===moeDossier) || poses.find(p=>p.mill===moeMoteur);
  if(courant && !compatibles.includes(courant.mill)) trie.unshift(courant);
  return trie;
}

function moeOptionsMoteurs(){
  const poses = moeMoteursCompat();
  if(!poses.length) return '<option value="">'+escHtml(moeEngineLabel((moeState||{}).version))+'</option>';
  if(!poses.some(m=>moeIdentiteMoteur(m)===moeDossier || m.mill===moeMoteur)){
    const secours = poses.find(m=>m.complet) || poses.find(m=>m.defaut) || poses[0] || {};
    moeMoteur = secours.mill || '';
    moeDossier = moeIdentiteMoteur(secours);
  }
  return poses.map(m=>'<option value="'+escHtml(moeIdentiteMoteur(m))+'"'+(moeIdentiteMoteur(m)===moeDossier?' selected':'')+(moeEstLePlusRecentPose(m)?' class="moe-moteur-recent"':'')+'>'
    +escHtml(moeLibelleMoteur(m))+(moeEstLePlusRecentPose(m)?' · '+escHtml(t('moe.moteur_plus_recent_pose')):'')
    +(m.complet?'':' · '+t('moe.moteur_incomplet'))+'</option>').join('');
}

function moeRenderMoteurs(){
  const sel = document.getElementById('moe-moteur');
  if(!sel) return;
  const poses = moeMoteursCompat();
  const options = moeOptionsMoteurs();
  if(sel.innerHTML !== options) sel.innerHTML = options;
  sel.disabled = poses.length < 2;
  moeNoteMoteur();
}

function moeNoteMoteur(){
  const el = document.getElementById('moe-moteur-note');
  if(!el) return;
  const m = moeMoteurChoisi();
  if(!m){
    const f = moeFamille();
    const recents = (f && f.moteurs_compatibles) || [];
    el.textContent = recents.length ? t('moe.moteur_absent').replace('{n}', recents[0]) : '';
    return;
  }
  el.textContent = m.complet ? t('moe.moteur_pret').replace('{n}', m.mill)
    : t('moe.moteur_incomplet_note').replace('{n}', m.mill);
}

async function moeChoisirMoteur(){
  const sel = document.getElementById('moe-moteur');
  if(sel && sel.value){
    moeDossier = sel.value;
    const choisi = moeMoteurChoisi();
    if(choisi) moeMoteur = String(choisi.mill||'');
  }
  moeFam = ''; moeQuant = '';
  const s = await moeDemander();
  if(s) moeState = s;
  moeRemplir(true);
}

async function moeDemander(){
  const q = [];
  if(moeBackend) q.push('backend='+encodeURIComponent(moeBackend));
  if(moeMoteur) q.push('moteur='+encodeURIComponent(moeMoteur));
  if(moeDossier) q.push('dossier='+encodeURIComponent(moeDossier));
  try{ return await jget('/api/moe'+(q.length?'?'+q.join('&'):'')); }catch(_){ return null; }
}

async function moeRelireMoteurs(){
  const s = await moeDemander();
  if(!s) return;
  const ranges = o => (o.moteurs||[]).map(m=>moeIdentiteMoteur(m)).join(',');
  if(ranges(s) === ranges(moeState||{})) return;
  moeState = s;
  if(!moeMoteurChoisi()){ moeMoteur = ''; moeDossier = ''; }
  moeRemplir();
}

function moeRemplir(pickReco){
  const s = moeState || {}, env = s.env || {};
  const fams = s.families || [];
  if(moeFam && !fams.some(f=>f.id===moeFam)) moeFam = '';
  if(!moeFam) moeFam = fams[0] ? fams[0].id : '';
  moeRenderMoteurs();
  moeRenderFams();
  moeRenderQuants(!!pickReco);
  moeCatalogueLine();
  const cards = (env.gpus||[]).filter(g=>g.index===env.main || g.index===env.helper)
    .sort((a,b)=>(a.index===env.main?-1:1))
    .map(g=>g.name.replace(/^NVIDIA GeForce /,'')+(g.vram_gb?' '+Math.round(g.vram_gb)+' Go':' · VRAM vérifiée à la préparation'));
  const machine = document.getElementById('moe-machine');
  if(machine && cards.length) machine.textContent =
    t('moe.machine').replace('{gpus}', cards.join(' + '))
      .replace('{ram}', Math.round(env.ram_gb)).replace('{disk}', Math.round(env.disk_free_gb));
}

function moeVeilleDemarrer(){
  moeVeilleAnnuler();
  moeVeille = setInterval(moeRelireMoteurs, 30000);
}

function moeVeilleAnnuler(){
  if(moeVeille){ clearInterval(moeVeille); moeVeille = 0; }
}

function moeEngineLabel(v){
  const n = t('status.engine_moe');
  const s = String(v||'').trim();
  if(!s) return n;
  if(s.toLowerCase().startsWith(n.toLowerCase())) return s;
  return n+' '+s;
}

async function loadMoe(){
  const s = await moeDemander();
  if(!s) return;
  moeState = s;
  const row = document.getElementById('lc-mode-moe');
  if(!row) return;
  const env = s.env || {};
  row.hidden = !(env.supported || env.visible);
  const ver = document.getElementById('lc-moe-ver');
  if(ver){
    const nom = t('status.engine_moe');
    const entier = moeEngineLabel(s.version);
    ver.textContent = entier.startsWith(nom) ? entier.slice(nom.length) : entier;
  }
  const st = document.getElementById('lc-moe-state');
  if(st) st.textContent = !env.supported ? (env.reason || '')
    : (s.installed||[]).length ? t('moe.state_installed').replace('{n}', s.installed.length)
    : '';
}

async function moeDisponible(){
  await loadMoe();
  if(!moeState) return false;
  return !!((moeState.env||{}).supported || moeState.modern);
}

async function openMoe(presetId){
  await loadMoe();
  if(!moeState) return false;
  const targetBackend=moeState.preset_backends&&moeState.preset_backends[presetId];
  if(targetBackend&&targetBackend!==(moeState.env||{}).backend){moeBackend=targetBackend;await loadMoe();}
  if(!(moeState.env||{}).supported && !moeState.modern){ toast(moeState.env.reason || t('moe.chip')); return false; }
  moeTarget = typeof presetId === 'string' ? presetId : '';
  const s = moeState, env = s.env || {};
  document.getElementById('moe-windows-options').hidden=!s.modern;
  if(s.modern){
    moeBackend=env.backend||moeBackend||'hip';
    document.getElementById('moe-backend').value=moeBackend;
    document.getElementById('moe-toolkit-row').hidden=moeBackend!=='cuda';
    const vision=document.getElementById('moe-install-vision');vision.disabled=moeBackend==='hip';if(vision.disabled)vision.checked=false;
    document.getElementById('moe-windows-note').textContent=(env.reason?env.reason+' · ':'')+(moeBackend==='hip'
      ?'HIP : pilote AMD requis, ROCm fourni dans le dossier portable. Ce paquet est texte ; la mémoire multimodale reste indépendante.'
      :'CUDA : runtime Python et bibliothèques dans le dossier portable. CUDA 12 est proposé pour les cartes non couvertes par CUDA 13.');
    moeRemplirReglages(s);
  }
  const cards = (env.gpus||[]).filter(g=>g.index===env.main || g.index===env.helper)
    .sort((a,b)=>(a.index===env.main?-1:1))
    .map(g=>g.name.replace(/^NVIDIA GeForce /,'')+(g.vram_gb?' '+Math.round(g.vram_gb)+' Go':' · VRAM vérifiée à la préparation'));
  document.getElementById('moe-machine').textContent =
    t('moe.machine').replace('{gpus}', cards.join(' + '))
      .replace('{ram}', Math.round(env.ram_gb)).replace('{disk}', Math.round(env.disk_free_gb));
  if(!moeFam) moeFam = (s.families[0]||{}).id || '';
  if(moeTarget){
    for(const f of s.families){
      const hit = f.fits.find(x=>x.preset===moeTarget);
      if(hit){ moeFam = f.id; moeQuant = hit.quant.id; }
    }
  }
  moeRenderFams();
  moeRenderQuants(!moeTarget);
  moeRenderMoteurs();
  showModal('moe-modal');
  moeVeilleDemarrer();
  return true;
}
function closeMoe(){ moeVeilleAnnuler(); hideModal('moe-modal'); }

function moeRenderFams(){
  const box = document.getElementById('moe-fams');
  box.innerHTML = moeState.families.map(f=>{
    const off = f.blocked ? ' moe-off' : '';
    return '<label class="lc-mode'+off+'"'+(f.blocked?' title="'+escHtml(f.blocked)+'"':'')+'><input type="radio" name="moe-fam" value="'+f.id+'"'+(f.id===moeFam?' checked':'')
    +' onchange="moeChoisirFamille(this.value)">'
    +escHtml(f.label)+'</label>';
  }).join('');
  moeFamAbout();
  const checked=box.querySelector('input:checked');if(checked)checked.checked=true;
}

function moeMoteurPourLaFamille(){
  const f = moeFamille();
  const compatibles = (f && f.moteurs_compatibles) || [];
  if(!compatibles.length) return moeMoteurChoisi();
  const poses = (moeState||{}).moteurs || [];
  const courant = moeMoteurChoisi();
  if(compatibles.includes(moeMoteur) && courant && compatibles.includes(courant.mill)) return courant;
  const recent = poses.find(m=>m.mill===f.moteur_recent && m.complet) || poses.find(m=>m.mill===f.moteur_recent);
  if(recent) return recent;
  for(const mill of compatibles){
    const p = poses.find(m=>m.mill===mill);
    if(p && p.complet) return p;
  }
  return poses.find(m=>m.mill===compatibles[0]) || courant;
}

async function moeChoisirFamille(id){
  moeFam = id;
  const cible = moeMoteurPourLaFamille();
  if(cible && cible.mill && (cible.mill !== moeMoteur || moeIdentiteMoteur(cible) !== moeDossier)){
    moeMoteur = cible.mill;
    moeDossier = moeIdentiteMoteur(cible);
    moeQuant = '';
    const s = await moeDemander();
    if(s) moeState = s;
    moeRemplir(true);
    return;
  }
  moeRenderMoteurs();
  moeFamAbout();
  moeRenderQuants(true);
}

function moeFamAbout(){
  const el = document.getElementById('moe-fam-about');
  if(!el) return;
  const f = ((moeState||{}).families||[]).find(x=>x.id===moeFam);
  const texte = f ? (f.blocked || f.about || '') : '';
  el.textContent = texte;
  el.classList.toggle('moe-fam-blocke', !!(f && f.blocked));
  if(f && f.about) el.title = f.about; else el.removeAttribute('title');
}

function moeCatalogueLine(){
  const el = document.getElementById('moe-catalogue');
  if(!el) return;
  const s = moeState || {};
  if(s.catalogue === 'moteur'){
    const n = (s.families||[]).reduce((a,f)=>a+((f.fits||[]).length), 0);
    const lu = s.catalogue_dossier ? 'moteur '+escHtml(s.catalogue_dossier) : 'moteur';
    el.textContent = 'Modèles lus dans le catalogue du '+lu+' ('+escHtml(s.catalogue_source||'setup.py')+') : '
      +(s.families||[]).length+' familles, '+n+' tailles.';
  }else{
    el.textContent = 'Catalogue du moteur indisponible — liste interne d’Aidros ('
      +((s.families||[]).length)+' familles). '+(s.catalogue_error||'');
  }
  if(s.avis_composant) el.textContent += ' ' + escHtml(s.avis_composant);
}

function moeRenderQuants(pickReco){
  const f = moeState.families.find(x=>x.id===moeFam);
  if(!f) return;
  if(pickReco || !f.fits.some(x=>x.quant.id===moeQuant && (x.ok || x.preset))){
    const cur = f.fits.find(x=>x.active) || f.fits.find(x=>x.preset);
    moeQuant = cur ? cur.quant.id : (f.recommend || '');
  }
  const box = document.getElementById('moe-quants');
  box.innerHTML = f.fits.map(x=>{
    const q = x.quant, sel = q.id===moeQuant;
    const tag = x.active ? t('moe.active') : x.preset ? t('moe.installed') : q.id===f.recommend ? t('moe.recommended') : '';
    const reco = tag ? ' <span class="lc-reco">'+tag+'</span>' : '';
    const usable = !!x.preset || (x.ok && !x.blocked);
    const desc = x.preset ? escHtml(q.about)
      : x.blocked ? escHtml(x.blocked)
      : x.ok ? escHtml(q.about)+' · '+t('moe.download').replace('{gb}', Math.round(x.disk_gb))
      : escHtml(x.why);
    return '<div class="lc-mode'+(sel?' moe-sel':'')+(usable?'':' moe-off')+'"'
      +(usable?' onclick="moeQuant=\''+q.id+'\';moeRenderQuants(false)"':'')+'>'
      +'<div class="lc-mode-t">'+q.id+reco+'</div><div class="lc-mode-d">'+desc+'</div></div>';
  }).join('');
  const fit = f.fits.find(x=>x.quant.id===moeQuant);
  document.querySelectorAll('[data-moe-install-only]').forEach(el=>{el.hidden=!!(fit&&fit.preset)||(el.id==='moe-toolkit-row'&&moeBackend!=='cuda');});
  const go = document.getElementById('moe-go');
  go.disabled = !fit || !!fit.active || (!!moeState.modern && !(moeState.env||{}).supported && !fit.preset);
  document.getElementById('moe-verify').hidden=!(moeState.modern&&fit&&fit.active);
  document.getElementById('moe-verify-result').textContent='';
  document.getElementById('moe-bench').hidden = !(fit && fit.active);
  go.textContent = fit && fit.active ? t('moe.is_active') : fit && fit.preset ? t('moe.activate') : t('moe.install');
  moeRenderDisk(fit);
  moeRenderVerdict(fit);
  moeRenderSettings(fit);
  moeRenderDetails(fit);
  moeCatalogueLine();
  document.getElementById('moe-note').textContent = !fit ? t('moe.nothing_fits')
    : fit.active ? t('moe.note_active') : fit.preset ? t('moe.note_installed')
    : (fit.mmap ? t('moe.note_mmap') : t('moe.note'));
}

function moeRenderDisk(fit){
  const el = document.getElementById('moe-disk');
  const free = Math.round((moeState.env||{}).disk_free_gb||0);
  if(!fit){ el.textContent = ''; return; }
  if(fit.preset){ el.textContent = t('moe.disk_installed').replace('{free}', free); return; }
  const need = Math.round(fit.disk_gb), left = free - need;
  el.textContent = (left >= 5 ? t('moe.disk_ok') : t('moe.disk_short'))
    .replace('{free}', free).replace('{need}', need).replace('{left}', Math.max(left, 0));
}

function moeRenderVerdict(fit){
  const el = document.getElementById('moe-engine-verdict');
  if(!el) return;
  if(!fit || (!fit.engine_verdict && !fit.engine_min)){ el.textContent=''; return; }
  const mots = {fits:'tient sur ce poste', tight:'tient, mais juste', 'may run slower':'tient, mais tournera plus lentement', 'does not fit':'ne tient pas'};
  const v = fit.engine_verdict || '';
  const lib = mots[v.toLowerCase()] || v;
  const parts = [];
  if(lib) parts.push('Le moteur, sur ce poste : ' + lib + (v && lib!==v ? ' ('+v+')' : ''));
  if(fit.engine_min) parts.push('moteur Strata minimum ' + fit.engine_min);
  el.textContent = parts.join(' · ');
}

function moeRenderSettings(fit){
  const fld = document.getElementById('moe-settings-fld'), save = document.getElementById('moe-save');
  const d = fit && fit.details;
  fld.hidden = save.hidden = !d;
  if(!d) return;
  const sel = (id, opts, cur) => '<select class="ctl" id="'+id+'" style="width:auto">'
    + opts.map(([v,l])=>'<option value="'+v+'"'+(String(v)===String(cur)?' selected':'')+'>'+escHtml(l)+'</option>').join('')+'</select>';
  const sw = (id, on) => '<label class="switch"><input type="checkbox" id="'+id+'"'+(on?' checked':'')+'><span class="slider"></span></label>';
  moeSetD = d;
  const rows = [
    [t('moe.d_ctx'), '<span class="moe-ctx"><input type="range" id="moe-s-ctx" min="32768" max="'+(d.ctx_max||262144)+'" step="4096" value="'+(+d.ctx||131072)+'" oninput="moeCtxLbl()"><span id="moe-s-ctx-v"></span></span>'],
    [t('moe.d_kv'), sel('moe-s-kv', d.modern?[['int8','int8'],['q4_0','q4_0'],['k8v4','k8v4']]:[['fp16', t('moe.kv_fp16')],['int8', t('moe.kv_int8')]], d.kv)],
    [t('moe.d_mtp'), sel('moe-s-spec', [[2,'2'],[3,'3'],[4,'4']], d.spec)],
    [t('moe.s_vision'), sw('moe-s-vision', d.vision)],
  ];
  if(d.modern)rows.push(['Réserve VRAM (Mio)','<input type="number" id="moe-s-reserve" min="0" max="65536" step="256" style="width:80px" value="'+d.vram_reserve_mib+'">']);
  if(d.has_helper) rows.push([t('moe.s_helper'), sel('moe-s-helper',
    [['off', t('moe.second_off')], ['helper', t('moe.second_helper')], ['layers', t('moe.second_layers')]],
    !d.helper_on ? 'off' : d.split_layers ? 'layers' : 'helper')]);
  const res = [0, 512, 1024, 1536, 2048, 3072, 4096];
  if(d.reserve_mib && !res.includes(d.reserve_mib)) res.push(d.reserve_mib);
  rows.push([t('moe.s_reserve'), sel('moe-s-reserve', res.sort((a,b)=>a-b).map(n=>[n, n ? (n/1024).toLocaleString('fr-FR')+' Go' : t('moe.reserve_none')]), d.reserve_mib||0)]);
  document.getElementById('moe-settings').innerHTML = rows.map(([a,b])=>
    '<div class="moe-kv"><span>'+escHtml(a)+'</span><span>'+b+'</span></div>').join('')
    + '<div class="moe-kv" id="moe-s-ctx-h" hidden><span></span><span class="lc-mode-d">'+escHtml(t('moe.ctx_drop_cap'))+'</span></div>';
  const hs = document.getElementById('moe-s-helper');
  if(hs) hs.addEventListener('change', moeCtxLbl);
  moeCtxLbl();
  if(d.modern&&!d.vision_available){const vision=document.getElementById('moe-s-vision');vision.disabled=true;vision.title=t('moe.vision_absente');}
}
let moeSetD = null;
function moeCtxCap(){
  const d = moeSetD || {}, hs = document.getElementById('moe-s-helper');
  const helper = hs ? hs.value === 'helper' : !!d.helper_on && !d.split_layers;
  return d.drop_cap && helper ? d.drop_cap : (d.ctx_max || 262144);
}
function moeCtxLbl(){
  const r = document.getElementById('moe-s-ctx'), o = document.getElementById('moe-s-ctx-v');
  if(!r || !o) return;
  const cap = moeCtxCap();
  r.max = cap;
  if(+r.value > cap) r.value = cap;
  const h = document.getElementById('moe-s-ctx-h');
  if(h) h.hidden = !(moeSetD && moeSetD.drop_cap && cap === moeSetD.drop_cap);
  o.textContent = (+r.value).toLocaleString('fr-FR');
  r.style.setProperty('--p', ((r.value - r.min) / (r.max - r.min) * 100) + '%');
}

async function moeSaveSettings(){
  const f = moeState && moeState.families.find(x=>x.id===moeFam);
  const fit = f && f.fits.find(x=>x.quant.id===moeQuant);
  if(!fit || !fit.preset) return;
  const v = id => document.getElementById(id);
  const body = {preset: fit.preset, ctx: +v('moe-s-ctx').value, kv: v('moe-s-kv').value, spec: +v('moe-s-spec').value,
    vision: v('moe-s-vision').checked};
  if(v('moe-s-reserve'))body.reserve_mib=+v('moe-s-reserve').value;
  const second = v('moe-s-helper') ? v('moe-s-helper').value : 'off';
  body.helper = second !== 'off';
  if(body.helper) body.split = second;
  if(fit.active && !await askConfirm(t('moe.save_confirm'), {title:t('moe.modal_title'), okText:t('moe.save')})) return;
  const r = await jpost('/api/moe/settings', body);
  if(!r.ok){ toast(t('llamacpp.error_prefix')+(r.error||'')); return; }
  toast(r.restarted ? t('moe.saved_restart') : t('moe.saved'));
  moeTarget = fit.preset;
  await openMoe(fit.preset);
  if(typeof loadPresets === 'function') loadPresets();
}

function moeRenderDetails(fit){
  const fld = document.getElementById('moe-details-fld');
  const d = fit && fit.details;
  fld.hidden = !d;
  if(!d) return;
  if(d.modern){
    const rows=[['Moteur',d.version],['Backend',d.backend.toUpperCase()],['Contexte',d.ctx],['Cache KV',d.kv],['MTP',d.spec],['Réserve VRAM',d.vram_reserve_mib+' Mio'],['Vision',d.vision?'active':'désactivée'],['Réglages de calcul','recommandations du moteur, puis choix du preset']];
    document.getElementById('moe-details').innerHTML=rows.map(([a,b])=>'<div class="moe-kv"><span>'+escHtml(a)+'</span><span>'+escHtml(String(b))+'</span></div>').join('');return;
  }
  const k = n => (+n >= 1024 ? Math.round(+n/1024)+'K' : n);
  const rows = [
    [t('moe.d_main'), d.main_gpu],
    [t('moe.d_helper'), d.helper_gpu ? d.helper_gpu + (d.split_layers ? ' · '+t('moe.second_layers') : '') : t('moe.d_none')],
    [t('moe.d_vision'), d.vision_gpu || t('moe.d_none')],
    [t('moe.s_reserve'), d.reserve_mib ? (d.reserve_mib/1024).toLocaleString('fr-FR')+' Go' : t('moe.reserve_none')],
    [t('moe.d_ctx'), (+d.ctx).toLocaleString('fr-FR')+' '+t('moe.d_tokens')],
    [t('moe.d_kv'), d.kv + (d.kv_resident ? ' · '+t('moe.d_kv_resident').replace('{n}', k(d.kv_resident)) : '')],
    [t('moe.d_mtp'), t('moe.d_mtp_val').replace('{n}', d.spec)],
    [t('moe.d_ram'), d.drop ? t('moe.d_drop') : d.mmap ? t('moe.d_mmap') : t('moe.d_inram')],
    [t('moe.d_read'), t('moe.d_read_val').replace('{chunk}', d.prefill ? k(d.prefill) : 'auto').replace('{short}', d.short_read)],
    [t('moe.d_root'), t('moe.d_root_val').replace('{n}', d.cache_root)],
    [t('moe.d_version'), d.version],
  ];
  document.getElementById('moe-details').innerHTML = rows.map(([a,b])=>
    '<div class="moe-kv"><span>'+escHtml(a)+'</span><span>'+escHtml(b)+'</span></div>').join('');
}

function moeRemplirReglages(s){
  const champ=(id,cle,srcCle,absence)=>{
    const e=document.getElementById(id),o=document.getElementById(id+'-src');
    const n=s&&s[cle];
    if(e)e.value=n?n:'';
    if(o)o.textContent=n?(s[srcCle]||'valeur lue')+' · ':absence;
    return !!n;
  };
  champ('moe-install-context','default_context','context_source',"le catalogue du moteur ne la publie pas : laisse vide, l'installation la lira d'un preset");
  champ('moe-install-reserve','default_vram_reserve_mib','reserve_source','aucun preset Strata du poste ne la nomme');
  moeRenderPropositions((s&&s.installations_proposees)||[]);
}

function moeGo(o){return Math.round((+o||0)/1073741824);}

function moeRenderPropositions(props){
  const box=document.getElementById('moe-installations');
  if(!box)return;
  if(!props.length){box.innerHTML='';return;}
  box.innerHTML=props.map((p,i)=>{
    const nom=p.forme?p.forme:'classique';
    const geste=!p.forme
      ?'<button class="btn sm" onclick="moeInstallerPropose('+i+')">'+escHtml(t('moe.install'))+'</button>'
      :'<span>voie d’installation de cette forme non branchée</span>';
    return '<div class="moe-kv"><span>'+escHtml(nom)+' · dernier publié par le fabricant</span>'
      +'<span>'+escHtml(p.version)+' · '+moeGo(p.taille_octets)+' Go<br>'+escHtml(p.nom)+' '+geste+'</span></div>';
  }).join('');
}

async function moeInstallerPropose(i){
  const p=((moeState||{}).installations_proposees||[])[i];
  if(!p)return;
  const msg='Le fabricant publie Strata '+p.version+' pour ce poste ('+moeGo(p.taille_octets)+' Go à télécharger). Le moteur en place sera arrêté, aucun poids touché.';
  if(!await askConfirm(msg,{title:t('moe.modal_title'),okText:t('moe.install')}))return;
  const body={moteur_seul:true,moteur:p.version,backend:moeBackend,toolkit:document.getElementById('moe-toolkit').value};
  const r=await jpost('/api/moe/install',body);
  if(!r.ok){toast(t('llamacpp.error_prefix')+(r.error||''));return;}
  closeMoe();
  document.getElementById('lc-details').open=true;
  lcStartPolling();
}

async function moeInstall(){
  const f = moeState && moeState.families.find(x=>x.id===moeFam);
  const fit = f && f.fits.find(x=>x.quant.id===moeQuant);
  if(!fit || fit.active) return;
  if(fit.preset){
    closeMoe();
    await switchTo(0, f.label+' '+moeQuant, fit.preset);
    loadMoe();
    return;
  }
  const msg = t('moe.confirm').replace('{name}', f.label+' '+moeQuant).replace('{gb}', Math.round(fit.disk_gb));
  if(!await askConfirm(msg, {title:t('moe.modal_title'), okText:t('moe.install')})) return;
  const body={family:moeFam, quant:moeQuant};
  if(moeMoteur) body.moteur=moeMoteur;
  if(moeDossier) body.dossier=moeDossier;
  if(moeState.modern){
    Object.assign(body,{backend:moeBackend,toolkit:document.getElementById('moe-toolkit').value,vision:document.getElementById('moe-install-vision').checked});
    const ctx=+document.getElementById('moe-install-context').value;
    if(ctx)body.context=ctx;
    const res=+document.getElementById('moe-install-reserve').value;
    if(res)body.vram_reserve_mib=res;
  }
  const gd=document.getElementById('moe-install-ggufdir');
  if(gd&&gd.value.trim())body.gguf_dir=gd.value.trim();
  const r = await jpost('/api/moe/install', body);
  if(!r.ok){ toast(t('llamacpp.error_prefix')+(r.error||'')); return; }
  closeMoe();
  document.getElementById('lc-details').open = true;
  lcStartPolling();
}

async function moeChangeBackend(){
  moeBackend=document.getElementById('moe-backend').value;moeQuant='';moeTarget='';await openMoe();
}
async function moeVerify(){
  const button=document.getElementById('moe-verify'),out=document.getElementById('moe-verify-result');
  button.disabled=true;out.textContent='Test en cours : réponse, puis appel d’outil sans exécution…';
  try{const r=await jpost('/api/moe/verify',{},240000);out.textContent=(r.ok?'Réponse et appel d’outil : réussis.':'Échec : '+(r.error||'moteur indisponible'))+(r.report?' Rapport : data/'+r.report:'');}
  catch(e){out.textContent='Échec : '+e.message;}finally{button.disabled=false;}
}
