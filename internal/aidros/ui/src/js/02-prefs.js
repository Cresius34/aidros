function savePrefs(){
  let theme='dark';
  try{ theme=localStorage.getItem('aidros-theme')||'dark'; }catch(e){}
  const p={theme, lang: currentLang()};
  VIEW_OPTS.forEach(o=>{ p[o.id.replace('-','_')] = viewOn(o.id)?'1':'0'; });
  jpost('/api/prefs', p).catch(()=>{});
}
async function loadPrefs(){
  try{
    const p=await jget('/api/prefs');
    if(p && p.ok && p.prefs){
      if(p.prefs.theme){
        applyTheme(p.prefs.theme);
        if(p.prefs.theme!=='light' && p.prefs.theme!=='dark') savePrefs();
      }
      if(p.prefs.lang && I18N[p.prefs.lang]){
        try{ localStorage.setItem('aidros-lang', p.prefs.lang); }catch(e){}
        applyI18n();
        const sel=document.getElementById('lang-select');
        if(sel) sel.value=p.prefs.lang;
      }
      VIEW_OPTS.forEach(o=>{
        const v=p.prefs[o.id.replace('-','_')];
        if(v!==undefined) applyView(o.id, v==='1');
      });
      if(p.prefs.link_browser) applyLinkBrowser(p.prefs.link_browser);
    }
  }catch(e){}
}
document.addEventListener('DOMContentLoaded', ()=>{ initTheme(); initView(); restoreChat(); });
