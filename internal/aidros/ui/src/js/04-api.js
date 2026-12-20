let TOKEN = localStorage.getItem('aidros-api-key') || '';
function authHeaders(h){ h = Object.assign({}, h||{}); if(TOKEN) h['Authorization']='Bearer '+TOKEN; return h; }
const API_BASE = location.pathname.replace(/\/(index\.html)?$/, '');
const API_TIMEOUT_MS = 30000;
async function jfetch(u, opts){
  opts = opts || {};
  opts.headers = authHeaders(opts.headers);
  if(u.charAt(0) === '/') u = API_BASE + u;
  let timer=null;
  if(!opts.signal){
    const ac=new AbortController();
    opts.signal=ac.signal;
    timer=setTimeout(()=>ac.abort(), API_TIMEOUT_MS);
  }
  let r;
  try{ r = await fetch(u, opts); }
  catch(e){
    if(e && e.name==='AbortError'){ throw new Error(t('api.timeout_error')); }
    throw e;
  }
  finally{ if(timer) clearTimeout(timer); }
  if(r.status === 401){
    const k = await askKeyOnce();
    if(k){ opts.headers = authHeaders(opts.headers); r = await fetch(u, opts); }
  }
  return r;
}
let _keyAsk = null;
function askKeyOnce(){
  if(!_keyAsk){
    _keyAsk = askPrompt(t('api.key_required_msg'), {title:t('api.auth_title'), placeholder:t('api.key_placeholder')})
      .then(k => {
        _keyAsk = null;
        if(k){ TOKEN = k.trim(); localStorage.setItem('aidros-api-key', TOKEN); }
        return k;
      }, e => { _keyAsk = null; throw e; });
  }
  return _keyAsk;
}
async function jget(u){ const r=await jfetch(u); return r.json(); }
async function jpost(u,b,timeoutMs){
  const opts={method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(b||{})};
  let timer;
  if(timeoutMs){const controller=new AbortController();opts.signal=controller.signal;timer=setTimeout(()=>controller.abort(),timeoutMs);}
  try{const r=await jfetch(u,opts);return await r.json();}finally{if(timer)clearTimeout(timer);}
}
