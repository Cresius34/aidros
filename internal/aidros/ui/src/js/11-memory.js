var SEM_EN_COURS=false,SEM_DEPART_DEMANDE=0;
let SEM_CFG=null,SEM_DONNEES=null,SEM_TIMER=null;
const SEM_VEILLE_CLE='aidros-sem-veille',SEM_VEILLE_DEFAUT='15';
let SEM_DERNIER=0;

function semLitVeille(){
  let v=null; try{ v=localStorage.getItem(SEM_VEILLE_CLE); }catch(e){}
  return (v===null||v==='')?SEM_VEILLE_DEFAUT:v;
}

function semRegleVeille(valeur){
  try{ localStorage.setItem(SEM_VEILLE_CLE,String(valeur)); }catch(e){}
  semVeilleQuand();
}

function semVeilleQuand(){
  const choix=semEl('semantic-veille');
  if(choix){ const regle=semLitVeille(); if(choix.value!==regle) choix.value=regle; }
  const minutes=parseInt(semLitVeille(),10);
  if(isNaN(minutes)||minutes<=0){ semEcrire('semantic-veille-quand',t('semantic.veille_jamais')); return; }
  if(!SEM_DERNIER){ semEcrire('semantic-veille-quand',t('semantic.veille_attente')); return; }
  const h=new Date(SEM_DERNIER), deux=n=>String(n).padStart(2,'0');
  semEcrire('semantic-veille-quand',tp('semantic.veille_quand',deux(h.getHours())+':'+deux(h.getMinutes())+':'+deux(h.getSeconds())));
}

function semEl(id){ return document.getElementById(id); }

function semEtat(d){
  const j=d.job||{};
  if(d.encoder_ok===false) return {mot:t('semantic.et_encodeur_absent'),etat:'err'};
  if(d.locked) return {mot:t('semantic.et_verrouillee'),etat:'err'};
  if(j.running) return {mot:t('semantic.et_indexation'),etat:false};
  if(d.ready) return {mot:t('semantic.et_pret'),etat:true};
  if(d.running) return {mot:t('semantic.et_chargement'),etat:false};
  if(SEM_CFG && SEM_CFG.enabled) return {mot:t('semantic.et_arrete'),etat:'warn'};
  return {mot:t('semantic.et_desactive'),etat:false};
}

function semRemplir(id,valeur){
  const el=semEl(id);
  if(!el) return;
  if(el!==document.activeElement) el.value=valeur;
}

function semEcrire(id,texte,cache){
  const el=semEl(id);
  if(!el) return;
  if(cache!==undefined) el.hidden=!!cache;
  el.textContent=texte||'';
}

function semCompter(d){
  const total=d.memory_pages||0;
  const pages=(d.pages||0)+' '+t('semantic.u_pages');
  if(total && total!==(d.pages||0)) return pages+' / '+total+' ('+tp('semantic.hors_index',(total-(d.pages||0)))+')';
  return pages;
}

function renderSemantic(d){
  const cfg=d.config||{};
  if(!SEM_CFG) SEM_CFG=cfg;
  const j=d.job||{};
  const etat=semEtat(d);
  setBadge('semantic-state',etat.etat,etat.mot);
  semEcrire('semantic-count',semCompter(d)+' · '+t('semantic.u_blocs')+' '+(d.chunks||0));
  semEcrire('semantic-projet',t('semantic.projet')+' '+(d.project||'?')+' · '+(d.version||'?'));
  const total=j.Total||0;
  if(j.running && total){
    semEcrire('semantic-progres',tp('semantic.progres',j.Done||0,total),false);
  }else{
    semEcrire('semantic-progres','',true);
  }
  const avis=j.error||d.encoder_avis||d.note||'';
  semEcrire('semantic-avis',avis,!avis);
  semEcrire('semantic-cache',t('semantic.cache')+' '+(d.cache||''),!d.cache);
  const actif=!!cfg.enabled;
  const pret=!!d.ready && actif;
  const alerte=!!avis && actif;
  setBadge('semantic-badge',!actif?false:(pret?true:'warn'),!actif?t('semantic.badge_off'):(pret?t('semantic.badge_ok'):t('semantic.badge_warn')));
  const bascule=semEl('semantic-toggle');
  if(bascule && bascule!==document.activeElement) bascule.checked=actif;
  semRemplir('semantic-provider',cfg.provider||'llama_cpp');
  semRemplir('semantic-device',cfg.device||'cpu');
  semRemplir('semantic-gpu-device',cfg.gpu_device||'');
  semAffichePlacement(semPlacementDuJour(cfg));
  semRemplir('semantic-dimensions',String(cfg.dimensions||768));
  semRemplir('semantic-threads',String(cfg.threads||8));
  semRemplir('semantic-port',String(cfg.port||18081));
  semRemplir('semantic-bin',cfg.bin||'');
  semRemplir('semantic-model',cfg.model||'');
  semVeilleQuand();
}

function semPlacementDuJour(cfg){
  const selecteur=semEl('semantic-device');
  if(selecteur && selecteur.value) return selecteur.value;
  return (cfg&&cfg.device)||'cpu';
}

function semAffichePlacement(valeur){
  const gpu=semEl('semantic-gpu-ligne');
  if(gpu) gpu.hidden=(valeur!=='gpu');
  const coeurs=semEl('semantic-coeurs-ligne');
  if(coeurs) coeurs.hidden=(valeur!=='cpu');
}

function semChoixPlacement(){
  const device=semEl('semantic-device');
  const gpu=semEl('semantic-gpu-device');
  if(!device || !gpu) return;
  if(device.value==='gpu' && !gpu.value.trim()) gpu.value='ROCm0';
  if(device.value!=='gpu') gpu.value='';
  semAffichePlacement(device.value);
}

function semChoixEncodeur(){
  const device=semEl('semantic-device');
  if(device && device.value==='gpu'){
    const gpu=semEl('semantic-gpu-device');
    if(gpu) gpu.value='';
    semChoixPlacement();
  }
}

async function loadSemantic(){
  const card=semEl('semantic-details');
  if(!card) return;
  if(SEM_EN_COURS && Date.now()-SEM_DEPART_DEMANDE < 30000) return;
  SEM_EN_COURS=true; SEM_DEPART_DEMANDE=Date.now();
  try{
    const r=await jfetch('/api/embeddings');
    if(r.status===403 || r.status===404) return;
    if(!r.ok) return;
    const d=await r.json();
    SEM_DERNIER=Date.now();
    SEM_DONNEES=d;
    card.hidden=false;
    renderSemantic(d);
  }catch(e){ }
  finally{ SEM_EN_COURS=false; }
}

function semConfig(){
  const base=Object.assign({},SEM_CFG||{});
  const entier=(v,secours)=>{ const n=parseInt(v,10); return isNaN(n)?secours:n; };
  const bascule=semEl('semantic-toggle');
  base.enabled=!!(bascule && bascule.checked);
  base.provider=(semEl('semantic-provider')||{}).value||base.provider||'llama_cpp';
  base.device=(semEl('semantic-device')||{}).value||base.device||'cpu';
  const gpu=semEl('semantic-gpu-device');
  if(gpu) base.gpu_device=gpu.value.trim();
  const dimensions=semEl('semantic-dimensions');
  if(dimensions) base.dimensions=entier(dimensions.value,base.dimensions||768);
  base.threads=entier((semEl('semantic-threads')||{}).value,base.threads||8);
  base.port=entier((semEl('semantic-port')||{}).value,base.port||18081);
  const bin=semEl('semantic-bin');
  if(bin) base.bin=bin.value.trim();
  const modele=semEl('semantic-model');
  if(modele) base.model=modele.value.trim();
  if(base.provider==='llama_cpp'){ base.modalities='text'; }
  return base;
}

async function semEnvoyer(corps,route){
  try{
    const r=await jfetch(route,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(corps)});
    const d=await r.json().catch(()=>null);
    if(!r.ok){
      if(d && d.error) toast(tp('semantic.error',d.error));
      return null;
    }
    if(d && d.config) SEM_CFG=d.config;
    return d;
  }catch(e){
    toast(tp('semantic.error',e.message));
    return null;
  }
}

async function semanticSave(){
  const d=await semEnvoyer(semConfig(),'/api/embeddings');
  if(!d) return;
  renderSemantic(d);
  toast(t('semantic.saved'));
}

async function semanticAction(action){
  const d=await semEnvoyer({action:action},'/api/embeddings/action');
  if(!d) return;
  renderSemantic(d);
  toast(t(action==='stop'?'semantic.stopped':'semantic.indexed'));
}

async function semanticMode(){
  const bascule=semEl('semantic-toggle');
  if(!bascule) return;
  const d=await semEnvoyer({mode:bascule.checked?'hybrid':'classic'},'/api/embeddings/mode');
  if(!d) return;
  SEM_CFG=d.config||SEM_CFG;
  renderSemantic(d);
}

function semVeille(){
  if(SEM_TIMER) return;
  SEM_TIMER=setInterval(function(){
    const card=semEl('semantic-details');
    if(!card || card.hidden || !card.open) return;
    if(SEM_EN_COURS) return;
    const minutes=parseInt(semLitVeille(),10);
    const enPasse=!!(SEM_DONNEES && SEM_DONNEES.job && SEM_DONNEES.job.running);
    if(!enPasse){
      if(isNaN(minutes)||minutes<=0) return;
      if(Date.now()-SEM_DERNIER < minutes*60000) return;
    }
    loadSemantic();
  },1500);
}

semVeille();
