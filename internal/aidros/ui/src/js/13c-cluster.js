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
      return;
    }
    const d = await r.json();
    clusterDonnees = d;
    card.hidden = false;
    montreNoeuds();
    renderCluster(d);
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
  if(!m.cartes_total && !m.cpu_nommes && !m.modeles_total && !taches){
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
  const taches = (mat.taches && mat.taches.total) ? mat.taches.total : 0;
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
