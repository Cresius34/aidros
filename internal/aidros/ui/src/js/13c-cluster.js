let clusterDonnees = null;
let clusterJeton = '';

function carteReseau(){ return document.getElementById('bridge-details'); }
function montreNoeuds(){
  const g = document.getElementById('cluster-block');
  if(g) g.hidden = false;
}

async function loadCluster(){
  const card = carteReseau();
  if(!card) return;
  try{
    const r = await jfetch('/api/cluster/registry');
    if(r.status === 403 || r.status === 404){ return; }
    if(r.status === 503){
      clusterDonnees = null;
      card.hidden = false;
      montreNoeuds();
      renderClusterEteint();
      chargeLesJobsDuMagasin();
      return;
    }
    const d = await r.json();
    clusterDonnees = d;
    card.hidden = false;
    montreNoeuds();
    renderCluster(d);
    chargeLesJobsDuMagasin();
  }catch(e){ }
}

function clusterSetEtat(on){
  const voyant = document.getElementById('cluster-voyant');
  const badge = document.getElementById('cluster-badge');
  const caseRegistre = document.getElementById('cluster-on');
  const pair = document.getElementById('cluster-pair');
  if(voyant){
    voyant.textContent = t(on ? 'cluster.state_on' : 'cluster.state_off');
    voyant.classList.toggle('on', !!on);
    voyant.classList.toggle('off', !on);
  }
  if(badge) badge.textContent = '';
  if(caseRegistre) caseRegistre.checked = !!on;
  if(pair) pair.hidden = !on;
}

function masqueBulleSeuil(seuil){
  if(!seuil) return;
  const aide = seuil.closest('.help');
  if(!aide) return;
  if(seuil.textContent.trim()) aide.classList.remove('aide-cachee');
  else aide.classList.add('aide-cachee');
}

function renderClusterEteint(){
  clusterSetEtat(false);
  clusterSetJeton(null);
  const seuil = document.getElementById('cluster-seuil');
  if(seuil) seuil.textContent = '';
  masqueBulleSeuil(seuil);
  const resume = document.getElementById('cluster-summary');
  if(resume) resume.textContent = '';
  const liste = document.getElementById('cluster-list');
  if(liste) liste.innerHTML = '<div class="rowbody"><p class="muted" style="margin:0">' + escHtml(t('cluster.no_nodes')) + '</p></div>';
}

function nombre(v){ return (v === null || v === undefined) ? '?' : String(v); }

function ligneMaterielCluster(m){
  if(!m) return '';
  const taches = (m.taches_du_magasin && m.taches_du_magasin.total) ? m.taches_du_magasin.total : 0;
  const workers = (m.workers_total || 0);
  if(!m.cartes_total && !m.cpu_nommes && !m.modeles_total && !taches && !workers){
    return '<div class="rowbody"><p class="muted" style="margin:0">' + escHtml(t('cluster.mat_none')) + '</p></div>';
  }
  let sortie = '';
  if(m.cartes_total){
    sortie += '<div class="switchrow"><span class="sw-txt"><span>' +
      escHtml(tp('cluster.mat_summary', m.cartes_total, nombre(m.vram_libre_mib), nombre(m.vram_utilisee_mib),
        m.baux_total, taches, (m.moteurs_total || 0))) + '</span></span></div>';
  }
  if(m.cpu_nommes){
    sortie += '<div class="switchrow"><span class="sw-txt"><span>' +
      escHtml(tp('cluster.cpu_summary', m.cpu_nommes, nombre(m.cpu_coeurs_logiques), m.cpu_modeles_total || 0)) +
      '</span></span></div>';
  }
  if(m.modeles_total){
    const fournisseurs = (m.modeles_fournisseurs && m.modeles_fournisseurs.length) ? m.modeles_fournisseurs.join(', ') : '—';
    sortie += '<div class="switchrow"><span class="sw-txt"><span>' +
      escHtml(tp('cluster.models_summary', m.modeles_total, m.modeles_noeuds || 0, fournisseurs)) +
      '</span></span></div>';
  }
  if(taches){
    const p = (m.taches_du_magasin && m.taches_du_magasin.paniers) || {};
    sortie += '<div class="switchrow"><span class="sw-txt"><span>' +
      escHtml(tp('cluster.jobs_summary', taches, nombre(p.en_attente), nombre(p.en_cours),
        nombre(p.termines), nombre(p.echoues), nombre(p.autres))) +
      '</span></span></div>';
  }
  if(workers){
    const operations = (m.workers_operations && m.workers_operations.length) ? m.workers_operations.join(', ') : '—';
    sortie += '<div class="switchrow"><span class="sw-txt"><span>' +
      escHtml(tp('cluster.workers_summary', workers, m.workers_noeuds || 0, operations)) +
      '</span></span></div>';
  }
  return sortie;
}

function ligneDeLaCarte(c){
  if(!c) return '';
  const extras = [];
  if(c.architecture) extras.push(tp('cluster.card_arch', c.architecture));
  if(c.pilote) extras.push(tp('cluster.card_driver', c.pilote));
  if(c.charge_pct !== null && c.charge_pct !== undefined) extras.push(tp('cluster.card_load', c.charge_pct));
  if(c.temperature_c) extras.push(tp('cluster.card_temp', c.temperature_c));
  if(c.assurance) extras.push(tp('cluster.card_assurance', c.assurance));
  return '<span class="sw-sub">' +
    escHtml(tp('cluster.card_line', (c.gpu_id || '?'), (c.nom || '?'),
      nombre(c.vram_utilisee_mib), nombre(c.vram_totale_mib), (c.fournisseur || '?'))) +
    (extras.length ? escHtml(' · ' + extras.join(' · ')) : '') + '</span>';
}

function ligneDuCpuNoeud(n){
  const c = n.materiel.cpu;
  if(!c) return '';
  const extras = [];
  if(c.jeu_instructions) extras.push(tp('cluster.cpu_arch', c.jeu_instructions));
  if(c.frequence_mhz !== null && c.frequence_mhz !== undefined) extras.push(tp('cluster.cpu_speed', c.frequence_mhz));
  if(c.charge_pct !== null && c.charge_pct !== undefined) extras.push(tp('cluster.cpu_load', c.charge_pct));
  if(c.assurance) extras.push(tp('cluster.cpu_assurance', c.assurance));
  return '<span class="sw-sub">' +
    escHtml(tp('cluster.cpu_line', (c.nom || '?'), nombre(c.coeurs_physiques), nombre(c.coeurs_logiques),
      (c.fournisseur || '?'))) +
    (extras.length ? escHtml(' · ' + extras.join(' · ')) : '') + '</span>';
}

function ligneMaterielNoeud(n){
  const mat = n.materiel;
  if(!mat) return '';
  const cartes = (mat.cartes && mat.cartes.length) ? mat.cartes.length : 0;
  const cpu = mat.cpu ? ligneDuCpuNoeud(n) : '';
  const modeles = (mat.modeles && mat.modeles.length) ? mat.modeles : [];
  const fournisseurs = (mat.modeles_fournisseurs && mat.modeles_fournisseurs.length) ? mat.modeles_fournisseurs.join(', ') : '—';
  const lignesModeles = modeles.length ?
    '<span class="sw-sub">' + escHtml(tp('cluster.models_line', modeles.join(', '), fournisseurs)) + '</span>' : '';
  if(!cartes && !cpu && !lignesModeles) return '';
  const v = mat.vram || {};
  const moteurs = (mat.moteurs && mat.moteurs.length) ? mat.moteurs.join(', ') : '—';
  const taches = (mat.taches_du_battement && mat.taches_du_battement.total) ? mat.taches_du_battement.total : 0;
  let sortie = '';
  if(cartes){
    const detail = mat.cartes.map(ligneDeLaCarte).join('');
    sortie += '<span class="sw-sub">' +
      escHtml(tp('cluster.row_hardware', cartes, nombre(v.vram_libre_mib), nombre(v.vram_utilisee_mib),
        (mat.baux ? mat.baux.length : 0), taches, moteurs)) + '</span>' + detail;
  }
  return sortie + lignesModeles + cpu;
}

function renderCluster(d){
  clusterSetEtat(true);
  const seuil = document.getElementById('cluster-seuil');
  if(seuil && d.seuil_sans_vie_lu) seuil.textContent = tp('cluster.seuil_help', d.seuil_sans_vie_lu);
  masqueBulleSeuil(seuil);
  const resume = document.getElementById('cluster-summary');
  if(resume) resume.textContent = tp('cluster.summary', d.total, d.vivants, d.sans_vie);
  const badge = document.getElementById('cluster-badge');
  if(badge) badge.textContent = String(d.vivants || 0);
  const lignes = d.registre || [];
  const liste = document.getElementById('cluster-list');
  if(liste){
    if(!lignes.length){
      liste.innerHTML = '<div class="rowbody"><p class="muted" style="margin:0">' + escHtml(t('cluster.no_nodes')) + '</p></div>';
    }else{
      liste.innerHTML = ligneMaterielCluster(d.materiel) + lignes.map(function(n){
        const vivant = n.vie === 'vivant';
        const nom = n.nom_affiche || n.node_id || '';
        const adresse = n.hote ? (n.hote + (n.port_interface ? ':' + n.port_interface : '')) : '';
        const roles = (n.roles && n.roles.length) ? n.roles.join(', ') : (n.role || '');
        const quand = n.derniere_vue ? new Date(n.derniere_vue).toLocaleString() : '';
        return '<div class="switchrow"><span class="sw-txt"><span>' + escHtml(nom) +
          ' <span class="statuspill ' + (vivant ? 'ok' : 'err') + '">' + escHtml(t(vivant ? 'cluster.alive' : 'cluster.dead')) + '</span></span>' +
          '<span class="sw-sub">' + escHtml(tp('cluster.row_address') + ' ' + adresse) + ' · ' +
          escHtml(tp('cluster.row_system') + ' ' + (n.systeme || '?') + ' · ' + tp('cluster.row_version') + ' ' + (n.version || '?')) + '</span>' +
          '<span class="sw-sub">' + escHtml(tp('cluster.row_roles') + ' ' + roles + ' · ' + tp('cluster.row_state') + ' ' + (n.etat || '?')) + '</span>' +
          '<span class="sw-sub">' + escHtml(tp('cluster.row_last') + ' ' + quand) + '</span>' +
          ligneMaterielNoeud(n) + '</span></div>';
      }).join('');
    }
  }
  const f = d.fenetre_appairage;
  if(f && !clusterJeton){
    clusterSetJeton(f.ouverte ? f : null);
  }
}

function clusterSetJeton(f){
  const ligne = document.getElementById('cluster-jeton-line');
  if(!ligne) return;
  const champ = document.getElementById('cluster-jeton');
  const expire = document.getElementById('cluster-jeton-expire');
  const pair = document.getElementById('cluster-pair');
  if(clusterJeton){
    ligne.hidden = false;
    if(champ) champ.value = clusterJeton;
    if(expire) expire.textContent = '';
    if(pair) pair.hidden = true;
    return;
  }
  if(f && f.ouverte){
    ligne.hidden = false;
    if(champ) champ.value = '';
    if(expire) expire.textContent = tp('cluster.jeton_expire', new Date(f.expire_le).toLocaleTimeString());
    if(pair) pair.hidden = true;
    return;
  }
  ligne.hidden = true;
  if(champ) champ.value = '';
  if(pair) pair.hidden = false;
}

async function clusterBascule(allumer){
  try{
    const r = await jfetch('/api/cluster/registry?' + (allumer ? 'activer=1' : 'arreter=1'), {method:'POST'});
    const d = await r.json().catch(()=>null);
    if(r.status !== 200){
      clusterSetEtat(!allumer);
      if(d && d.message) toast(tp('cluster.error', d.message));
      return;
    }
    toast(t(allumer ? 'cluster.enabled' : 'cluster.disabled'));
    await loadCluster();
  }catch(e){ clusterSetEtat(!allumer); }
}

async function clusterPair(){
  try{
    const r = await jfetch('/api/cluster/registry?fenetre=1', {method:'POST'});
    const d = await r.json().catch(()=>null);
    if(r.status !== 200){
      if(d && d.message) toast(tp('cluster.error', d.message));
      return;
    }
    clusterJeton = d.jeton || '';
    toast(tp('cluster.pair_opened', d.duree_minutes));
    clusterSetJeton({});
  }catch(e){ }
}
let clusterFiltreActif = '';
let clusterJobs = [];
let clusterJobOuvert = '';

function panierDuJobAffiche(j){ return (j && j.panier) ? j.panier : 'autres'; }

function pastilleFiltre(panier){ return document.getElementById('cluster-filtre-' + panier); }

function clusterSurligneFiltre(){
  const paniers = ['tous', 'en_attente', 'en_cours', 'termines', 'echoues'];
  for(const p of paniers){
    const pastille = pastilleFiltre(p);
    if(!pastille) continue;
    const actif = (p === 'tous' && !clusterFiltreActif) || p === clusterFiltreActif;
    pastille.classList.toggle('ok', actif);
  }
}

function clusterFiltre(panier){
  clusterFiltreActif = panier || '';
  clusterJobOuvert = '';
  clusterSurligneFiltre();
  renderClusterJobs();
}

function compteDesPaniers(jobs){
  const comptes = { en_attente: 0, en_cours: 0, termines: 0, echoues: 0, autres: 0 };
  for(const j of jobs){
    const p = panierDuJobAffiche(j);
    if(Object.prototype.hasOwnProperty.call(comptes, p)) comptes[p]++;
    else comptes.autres++;
  }
  return comptes;
}

function ligneDuJob(j){
  const etat = j.etat || '?';
  const fini = etat === 'reussi' || etat === 'echoue' || etat === 'annule' || etat === 'perdu';
  const enCours = etat === 'en_cours' || etat === 'finalise';
  const couleur = j.panier === 'echoues' ? 'err' : (fini ? 'ok' : (enCours ? 'loading' : ''));
  const quand = j.mis_a_jour_le ? new Date(j.mis_a_jour_le).toLocaleString() : '';
  const erreur = j.erreur && j.erreur.message ? ' · ' + escHtml(j.erreur.message) : '';
  return '<div class="switchrow"><span class="sw-txt"><span>' + escHtml(j.job_id || '?') +
    ' <span class="statuspill ' + couleur + '">' + escHtml(etat) + '</span></span>' +
    '<span class="sw-sub">' + escHtml(tp('cluster.jobs_row', nombre(j.priorite), quand)) + erreur + '</span>' +
    '</span><button type="button" class="sw-ic" data-detail="' + escHtml(j.job_id || '') + '" title="' +
    escHtml(t('cluster.jobs_open')) + '"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 18l6-6-6-6"/></svg></button></div>';
}

function ligneDeLExecution(e){
  const quand = e.debut ? new Date(e.debut).toLocaleString() : '';
  const fin = e.fin ? new Date(e.fin).toLocaleString() : '';
  const progression = (e.progression_pct === null || e.progression_pct === undefined) ? '' : (' · ' + e.progression_pct + '%');
  return '<div class="switchrow"><span class="sw-txt"><span>' + escHtml(e.execution_id || '?') +
    ' <span class="statuspill">' + escHtml(e.etat || '?') + '</span></span>' +
    '<span class="sw-sub">' + escHtml(tp('cluster.jobs_execution', nombre(e.tentative), (e.node_id || '?'), quand, fin)) + progression + '</span>' +
    '</span></div>';
}

function ligneDeLEvenement(e){
  const quand = e.date ? new Date(e.date).toLocaleString() : '';
  const message = e.message ? (' · ' + escHtml(e.message)) : '';
  return '<div class="switchrow"><span class="sw-txt">' +
    '<span class="sw-sub">' + escHtml(quand + ' · ' + (e.type || '?') + ' · ' + (e.emetteur || '?')) + message + '</span>' +
    '</span></div>';
}

function rendLeDetail(d){
  const bloc = document.getElementById('cluster-job-detail');
  if(!bloc) return;
  const job = (d && d.job) ? d.job : null;
  const executions = (d && d.executions) ? d.executions : [];
  const evenements = (d && d.evenements) ? d.evenements : [];
  if(!job){ bloc.hidden = false; bloc.innerHTML = '<div class="rowbody"><p class="muted" style="margin:0">' + escHtml(t('cluster.jobs_none')) + '</p></div>'; return; }
  const exigences = job.requirements ? Object.keys(job.requirements).length : 0;
  const entree = job.input ? Object.keys(job.input).length : 0;
  const artefacts = job.artifact_ids ? job.artifact_ids.length : 0;
  const resultat = job.resultat ? Object.keys(job.resultat).length : 0;
  let sortie = '<div class="rowbody"><p class="muted" style="margin:0">' +
    escHtml(tp('cluster.jobs_detail', (job.job_id || '?'), (job.etat || '?'), nombre(job.priorite), nombre(job.timeout_s))) +
    '</p><p class="muted" style="margin:0">' +
    escHtml(tp('cluster.jobs_detail_counts', nombre(exigences), nombre(entree), nombre(artefacts), nombre(resultat))) +
    '</p></div>';
  if(job.erreur && job.erreur.message){
    sortie += '<div class="rowbody"><p class="muted" style="margin:0">' + escHtml(tp('cluster.jobs_detail_error', job.erreur.code || '?', job.erreur.message)) + '</p></div>';
  }
  if(executions.length){
    sortie += '<div class="subhead">' + escHtml(tp('cluster.jobs_executions_head', executions.length)) + '</div>' +
      executions.map(ligneDeLExecution).join('');
  }
  if(evenements.length){
    sortie += '<div class="subhead">' + escHtml(tp('cluster.jobs_history_head', evenements.length)) + '</div>' +
      evenements.map(ligneDeLEvenement).join('');
  }
  bloc.innerHTML = sortie;
  bloc.hidden = false;
}

async function clusterOuvreLeDetail(jobID){
  const bloc = document.getElementById('cluster-job-detail');
  if(!bloc) return;
  if(clusterJobOuvert === jobID){ clusterJobOuvert = ''; bloc.hidden = true; bloc.innerHTML = ''; return; }
  clusterJobOuvert = jobID;
  try{
    const r = await jfetch('/api/cluster/jobs?job=' + encodeURIComponent(jobID));
    if(r.status !== 200){
      bloc.hidden = false;
      bloc.innerHTML = '<div class="rowbody"><p class="muted" style="margin:0">' + escHtml(t('cluster.jobs_none')) + '</p></div>';
      return;
    }
    rendLeDetail(await r.json());
  }catch(e){
    bloc.hidden = false;
    bloc.innerHTML = '<div class="rowbody"><p class="muted" style="margin:0">' + escHtml(t('cluster.jobs_none')) + '</p></div>';
  }
}

function renderClusterJobs(){
  const liste = document.getElementById('cluster-jobs-list');
  const compte = document.getElementById('cluster-jobs-summary');
  const total = clusterJobs.length;
  const paniers = compteDesPaniers(clusterJobs);
  if(compte) compte.textContent = tp('cluster.jobs_summary', total, nombre(paniers.en_attente),
    nombre(paniers.en_cours), nombre(paniers.termines), nombre(paniers.echoues), nombre(paniers.autres));
  clusterSurligneFiltre();
  if(!liste) return;
  const visibles = clusterFiltreActif ? clusterJobs.filter(function(j){ return panierDuJobAffiche(j) === clusterFiltreActif; }) : clusterJobs;
  if(!visibles.length){
    liste.innerHTML = '<div class="rowbody"><p class="muted" style="margin:0">' + escHtml(t('cluster.jobs_none')) + '</p></div>';
    return;
  }
  liste.innerHTML = visibles.map(ligneDuJob).join('');
  liste.querySelectorAll('[data-detail]').forEach(function(bouton){
    bouton.onclick = function(){ clusterOuvreLeDetail(bouton.getAttribute('data-detail')); };
  });
}

async function chargeLesJobsDuMagasin(){
  const carte = carteReseau();
  if(!carte) return;
  try{
    const r = await jfetch('/api/cluster/jobs');
    if(r.status !== 200){ clusterJobs = []; renderClusterJobs(); return; }
    const d = await r.json();
    clusterJobs = (d && d.jobs) ? d.jobs : [];
    renderClusterJobs();
  }catch(e){ clusterJobs = []; renderClusterJobs(); }
}
