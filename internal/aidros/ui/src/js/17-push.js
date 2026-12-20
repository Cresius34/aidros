function pushSupported(){
  return ('serviceWorker' in navigator) && ('PushManager' in window) && ('Notification' in window);
}

function urlB64ToUint8Array(base64){
  const pad = '='.repeat((4 - base64.length % 4) % 4);
  const b64 = (base64 + pad).replace(/-/g, '+').replace(/_/g, '/');
  const raw = atob(b64);
  const out = new Uint8Array(raw.length);
  for(let i=0;i<raw.length;i++) out[i]=raw.charCodeAt(i);
  return out;
}

let _swReg = null;
async function pushRegisterSW(){
  if(_swReg) return _swReg;
  _swReg = await navigator.serviceWorker.register('/sw.js', {scope:'/'});
  return _swReg;
}

function pushSetStatus(msg){
  const el = document.getElementById('push-status');
  if(el) el.textContent = msg || '';
}

async function pushRefresh(){
  const cb = document.getElementById('push-toggle');
  if(!cb) return;
  if(!pushSupported()){
    cb.checked = false; cb.disabled = true;
    if(document.documentElement.getAttribute('data-pwa')!=='1' && /iphone|ipad|ipod/i.test(navigator.userAgent))
      pushSetStatus(t('push.ios_add_to_home'));
    else
      pushSetStatus(t('push.not_supported'));
    return;
  }
  if(Notification.permission === 'denied'){
    cb.checked = false; cb.disabled = false;
    pushSetStatus(t('push.blocked_in_browser'));
    return;
  }
  try{
    const reg = await pushRegisterSW();
    const sub = await reg.pushManager.getSubscription();
    cb.checked = !!sub; cb.disabled = false;
    pushSetStatus(sub ? t('push.enabled_status') : '');
  }catch(e){ cb.checked=false; pushSetStatus(''); }
}

async function togglePush(){
  const cb = document.getElementById('push-toggle');
  const want = cb.checked;
  if(!pushSupported()){ cb.checked=false; await pushRefresh(); return; }
  try{
    if(want){
      const perm = await Notification.requestPermission();
      if(perm !== 'granted'){ cb.checked=false; pushSetStatus(t('push.permission_denied')); return; }
      const reg = await pushRegisterSW();
      let sub = await reg.pushManager.getSubscription();
      if(!sub){
        const r = await jget('/api/push/key');
        if(!r || !r.key){ cb.checked=false; pushSetStatus(t('push.server_key_unavailable')); return; }
        sub = await reg.pushManager.subscribe({
          userVisibleOnly: true,               
          applicationServerKey: urlB64ToUint8Array(r.key)
        });
      }
      const res = await jpost('/api/push/subscribe', sub.toJSON());
      if(!res || !res.ok){ pushSetStatus(t('push.server_registration_failed')); }
      else pushSetStatus(t('push.enabled_status'));
      toast(t('push.notifications_enabled'));
    } else {
      const reg = await pushRegisterSW();
      const sub = await reg.pushManager.getSubscription();
      if(sub){
        const ep = sub.endpoint;
        await sub.unsubscribe().catch(()=>{});
        await jpost('/api/push/unsubscribe', {endpoint:ep}).catch(()=>{});
      }
      pushSetStatus('');
      toast(t('push.notifications_disabled'));
    }
  }catch(e){
    cb.checked = !want;
    pushSetStatus(t('push.error_prefix') + (e && e.message ? e.message : e));
  }
}

if(pushSupported()){
  navigator.serviceWorker.register('/sw.js', {scope:'/'}).then(r=>{ _swReg=r; }).catch(()=>{});
}
document.addEventListener('DOMContentLoaded', ()=>{ pushRefresh(); });
