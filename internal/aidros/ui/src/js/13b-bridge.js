let bridgeEtat = null;

function adresseLocale(u){
  let h = String(u || '').replace(/^https?:\/\//, '').split('/')[0];
  if(h.startsWith('[')){ h = h.slice(1).split(']')[0]; } else { h = h.split(':')[0]; }
  return !h || h === 'localhost' || h.startsWith('127.') || h === '::1';
}

function renderBridge(d){
  bridgeEtat = d;
  const card = document.getElementById('bridge-details');
  if(!card || !d || d.ok !== true) return;      
  card.hidden = false;

  const live = !!d.listening;
  setBadge('bridge-badge', live ? true : (d.enabled ? 'warn' : false),
           live ? t('bridge.badge_listening') : (d.enabled ? t('bridge.badge_sleep') : t('bridge.badge_off')));

  const st = document.getElementById('bridge-state');
  if(st){
    st.textContent = live ? t('bridge.state_online') : (d.enabled ? t('bridge.state_silent') : t('bridge.state_closed'));
    st.classList.toggle('on', live);
  }
  const on = document.getElementById('bridge-on');
  if(on) on.checked = !!d.enabled;

  const ag = document.getElementById('bridge-agent');
  if(ag) ag.checked = !!d.agent_requested;
  const ct = document.getElementById('bridge-control');
  if(ct) ct.checked = !!d.control_on;

  const port = document.getElementById('bridge-port');
  if(port) port.value = d.port || '';
  const url = document.getElementById('bridge-url');
  if(url){
    const adresses = (live && Array.isArray(d.urls)) ? d.urls : [];
    url.value = adresses.find(u => !adresseLocale(u)) || adresses[0] || '';
  }

  const mdl = document.getElementById('bridge-model');
  const note = document.getElementById('bridge-note');
  const src = d.serving || tp('bridge.engine_local', d.engine_serving || d.engine_port);
  if(mdl && note){
    if(d.model){
      mdl.textContent = tp('bridge.model_lent', d.model);
      note.textContent = tp('bridge.note_listening', d.port, src);
    } else if(live){
      mdl.textContent = t('bridge.model_dead');
      note.textContent = tp('bridge.note_dead', src);
    } else {
      mdl.textContent = t('bridge.model_none');
      note.textContent = t('bridge.note_no_preset');
    }
  }
}

async function loadBridge(){
  try{
    const r = await jfetch('/api/bridge');
    if(r.status === 403 || r.status === 404) return;   
    const d = await r.json();
    renderBridge(d);
  }catch(e){  }
  loadPeers();
}

let peersList = [];

async function loadPeers(){
  const block = document.getElementById('peers-block');
  if(!block) return;
  try{
    const r = await jfetch('/api/peers');
    if(r.status === 403 || r.status === 404){ return; }
    const d = await r.json();
    peersList = d.peers || [];
    block.hidden = false;
    renderPeers();
  }catch(e){  }
}

function renderPeers(){
  const box = document.getElementById('peers-list');
  setBadge('peers-badge', peersList.length ? true : 'warn', tp('bridge.peers_badge', peersList.length));
  if(!box) return;
  if(!peersList.length){
    box.innerHTML = '<div class="rowbody"><p class="muted" style="margin:0">' + escHtml(t('bridge.no_peers')) + '</p></div>';
    return;
  }
  box.innerHTML = peersList.map(function(p, i){
    const cle = p.has_key ? escHtml(t('bridge.key_set')) : t('bridge.key_missing');
    const can = p.thread ? tp('bridge.thread_count', p.thread) : '';
    return '<div class="switchrow"><span class="sw-txt"><span>' + escHtml(p.name) +
      '</span><span class="sw-sub">' + escHtml(p.url) + ' · ' + cle + can + '</span></span>' +
      '<button type="button" class="sw-action" onclick="peerPilotToggleIdx(' + i + ')">' + escHtml(t('bridge.peers_engines')) + '</button>' +
      '<button type="button" class="sw-action" onclick="peerForgetIdx(' + i + ')">' + escHtml(t('bridge.peer_forget')) + '</button>' +
      '<button type="button" class="sw-action" onclick="peerRemoveIdx(' + i + ')">' + escHtml(t('bridge.peer_remove')) + '</button></div>' +
      '<div class="pilot-block" id="pilot-' + i + '" hidden></div>';
  }).join('');
}

function peerForgetIdx(i){ if(peersList[i]) peerForget(peersList[i].name); }
function peerRemoveIdx(i){ if(peersList[i]) peerRemove(peersList[i].name); }

let pilotOuvert = -1;

function peerPilotToggleIdx(i){
  const box = document.getElementById('pilot-' + i);
  if(!box || !peersList[i]) return;
  if(pilotOuvert === i){
    box.hidden = true; box.innerHTML = ''; pilotOuvert = -1; return;
  }
  if(pilotOuvert >= 0){
    const avant = document.getElementById('pilot-' + pilotOuvert);
    if(avant){ avant.hidden = true; avant.innerHTML = ''; }
  }
  pilotOuvert = i;
  box.hidden = false;
  box.innerHTML = '<div class="rowbody"><p class="muted" style="margin:0">' + escHtml(t('bridge.pilot_reading')) + '</p></div>';
  peerPilotLoad(i);
}

async function peerPilotLoad(i){
  const box = document.getElementById('pilot-' + i);
  if(!box) return;
  const p = peersList[i];
  if(!p) return;
  try{
    const r = await jpost('/api/peers/pilot', { name: p.name, action: 'presets' });
    if(!r.ok){ throw new Error(r.error || t('bridge.refused')); }
    const ps = r.presets || [];
    const poses = r.moteurs_poses || [];
    let html = '';
    if(!ps.length){
      html = '<div class="rowbody"><p class="muted" style="margin:0">' + escHtml(t('bridge.pilot_none')) + '</p></div>';
    } else {
      html = ps.map(function(pre, j){
        const moteur = pre.moteur ? tp('bridge.pilot_engine', escHtml(pre.moteur)) : '';
        const doute = pre.moteur && poses.length && !poses.includes(pre.moteur)
          ? ' <b class="warn">' + escHtml(tp('bridge.pilot_mismatch', pre.moteur)) + '</b>'
          : '';
        const actif = pre.active ? t('bridge.pilot_active') : '';
        const kind = pre.external ? t('bridge.kind_api') : (pre.moe ? t('bridge.kind_moe') : t('bridge.kind_preset'));
        return '<div class="switchrow"><span class="sw-txt"><span>' + escHtml(pre.name || pre.id) +
          actif + '</span><span class="sw-sub">' + kind + moteur + doute +
          '</span></span>' +
          (pre.active ? '' : '<button type="button" class="sw-action" onclick="peerPilotSwitchIdx(' + i + ',' + j + ')">' + escHtml(t('bridge.pilot_activate')) + '</button>') +
          '</div>';
      }).join('');
    }
    html += '<div class="rowbody"><p class="muted" style="margin:0">' + escHtml(t('bridge.pilot_warning')) + '</p></div>';
    box.innerHTML = html;
    box._presets = ps;
  }catch(e){
    box.innerHTML = '<div class="rowbody"><p class="muted" style="margin:0">' + escHtml(tp('bridge.pilot_unreachable', e.message || t('bridge.error_word'))) + '</p></div>';
  }
}

async function peerPilotSwitchIdx(i, j){
  const box = document.getElementById('pilot-' + i);
  const p = peersList[i];
  if(!box || !p) return;
  const ps = box._presets || [];
  const pre = ps[j];
  if(!pre || !pre.id){ toast(t('bridge.pilot_stale')); return; }
  try{
    const r = await jpost('/api/peers/pilot', { name: p.name, action: 'switch', id: pre.id });
    if(!r.ok){ throw new Error(r.error || t('bridge.refused')); }
    toast(tp('bridge.pilot_switched', p.name, r.preset || pre.id));
    box.hidden = true; box.innerHTML = ''; box._presets = null;
    if(pilotOuvert === i) pilotOuvert = -1;
  }catch(e){ toast(tp('bridge.peer_error', p.name, e.message)); }
}

async function peerAdd(){
  const g = function(id){ const e = document.getElementById(id); return e ? e.value.trim() : ''; };
  const name = g('peer-name'), url = g('peer-url'), key = g('peer-key');
  if(!name || !url){ toast(t('bridge.peer_need_fields')); return; }
  try{
    const r = await jpost('/api/peers', { add: name, url: url, key: key });
    if(!r.ok){ throw new Error(r.error || t('bridge.refused')); }
    ['peer-name','peer-url','peer-key'].forEach(function(id){ const e = document.getElementById(id); if(e) e.value=''; });
    toast(t('bridge.peer_added', r.name));
    loadPeers();
  }catch(e){ toast(tp('bridge.peer_error_plain', e.message)); }
}

async function peerRemove(name){
  try{
    const r = await jpost('/api/peers', { remove: name });
    if(!r.ok){ throw new Error(r.error || t('bridge.refused')); }
    toast(tp('bridge.peer_removed', name));
    loadPeers();
  }catch(e){ toast(tp('bridge.peer_error_plain', e.message)); }
}

async function peerForget(name){
  try{
    const r = await jpost('/api/peers', { forget: name });
    if(!r.ok){ throw new Error(r.error || t('bridge.refused')); }
    toast(t('bridge.thread_forgotten'));
    loadPeers();
  }catch(e){ toast(tp('bridge.channel_error', e.message)); }
}

async function bridgeToggle(wanted){
  const box = document.getElementById('bridge-on');
  try{
    const r = await jpost('/api/bridge', { enabled: !!wanted });
    if(!r.ok){ throw new Error(r.error || t('bridge.refused')); }
    renderBridge(r);
    toast(wanted ? t('bridge.opened') : t('bridge.closed'));
  }catch(e){
    if(box) box.checked = !wanted;
    toast(tp('bridge.bridge_error', e.message));
  }
}

async function bridgeSetAgent(wanted){
  const box = document.getElementById('bridge-agent');
  try{
    const r = await jpost('/api/bridge', { agent: !!wanted });
    if(!r.ok){ throw new Error(r.error || t('bridge.refused')); }
    renderBridge(r);
    if(wanted && r.agent_requested && !r.agent_mode_local){
      toast(t('bridge.agent_no_mode'));
    } else {
      toast(wanted ? t('bridge.agent_allowed') : t('bridge.agent_denied'));
    }
  }catch(e){
    if(box) box.checked = !wanted;
    toast(tp('bridge.agent_error', e.message));
  }
}

async function bridgeSetControl(wanted){
  const box = document.getElementById('bridge-control');
  try{
    const r = await jpost('/api/bridge', { control: !!wanted });
    if(!r.ok){ throw new Error(r.error || t('bridge.refused')); }
    renderBridge(r);
    toast(wanted ? t('bridge.control_on') : t('bridge.control_off'));
  }catch(e){
    if(box) box.checked = !wanted;
    toast(tp('bridge.control_error', e.message));
  }
}

async function bridgeSavePort(){
  const inp = document.getElementById('bridge-port');
  const p = ((inp && inp.value) || '').trim();
  try{
    const r = await jpost('/api/bridge', { port: p });
    if(!r.ok){ throw new Error(r.error || t('bridge.refused')); }
    renderBridge(r);
    toast(tp('bridge.port_msg', r.port));
  }catch(e){
    toast(tp('bridge.port_msg', e.message));
    if(inp && bridgeEtat) inp.value = bridgeEtat.port || '';
  }
}
