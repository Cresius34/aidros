function applyTheme(id){
  const dark = id==='dark' || (typeof id==='string' && id.endsWith('-dark'));
  document.documentElement.setAttribute('data-theme', dark?'dark':'light');
  try{ localStorage.setItem('aidros-theme', dark?'dark':'light'); }catch(e){}
  const sw=document.getElementById('theme-dark'); if(sw) sw.checked=dark;
}
function toggleThemeDark(){
  applyTheme(document.getElementById('theme-dark').checked?'dark':'light');
  savePrefs();
}
function initTheme(){
  let id='dark'; try{ id=localStorage.getItem('aidros-theme')||'dark'; }catch(e){}
  applyTheme(id);
}
const VIEW_OPTS=[
  {id:'hide-reasoning', label:'masquer le raisonnement'},
  {id:'hide-tools',     label:"masquer les appels d'outils"},
  {id:'fold-tools',     label:'garder les bulles repliées'},
  {id:'hide-side',      label:'barre latérale escamotable'},
  {id:'enter-newline',  label:'Entrée = retour à la ligne'},
  {id:'hide-preset',    label:'masquer le nom du preset'},
];
function viewOn(id){ return document.documentElement.getAttribute('data-'+id)==='1'; }
function applyView(id, on){
  document.documentElement.setAttribute('data-'+id, on?'1':'0');
  try{ localStorage.setItem('aidros-'+id, on?'1':'0'); }catch(e){}
  const box=document.getElementById('view-'+id); if(box) box.checked=!!on;
  if(id==='enter-newline' && typeof refreshSendHint==='function') refreshSendHint();
  if(id==='hide-side' && !on){
    document.getElementById('side').classList.remove('open');
    document.getElementById('backdrop').classList.remove('open');
    document.body.classList.remove('drawer-open');
  }
}
function toggleView(id){ applyView(id, document.getElementById('view-'+id).checked); savePrefs(); }
function initView(){
  VIEW_OPTS.forEach(o=>{
    let v=null; try{ v=localStorage.getItem('aidros-'+o.id); }catch(e){}
    applyView(o.id, v==='1');
  });
}
