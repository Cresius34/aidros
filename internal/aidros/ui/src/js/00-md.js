marked.setOptions({ gfm: true, breaks: false });
const MD_RAW_OK = /^<\/?(br|sub|sup|kbd)\s*\/?>$/i;
const mdEscRaw = (s)=>s.replace(/[&<>]/g, c=>({'&':'&amp;','<':'&lt;','>':'&gt;'}[c]));
marked.use({ renderer: { html(html, block){
  const raw = typeof html === 'string' ? html : ((html && (html.raw || html.text)) || '');
  if(MD_RAW_OK.test(raw.trim())) return raw;
  const esc = mdEscRaw(raw);
  return block || /\n/.test(raw.trim()) ? '<p>'+esc.trim().replace(/\n/g, '<br>')+'</p>\n' : esc;
} } });
function fixMd(s){
  if(!s) return '';
  s = s.replace(/([^\n])(\s*)(```+|~~~+)(?=\w*\s*\n)/g, '$1\n$3');
  s = s.replace(/\n{3,}/g, '\n\n');
  return s;
}
function md(src){
  if(!src) return '';
  const m = mathExtract(fixMd(src));
  const html = mdSanitize(marked.parse(m.text));
  return m.list.length ? html.replace(/(\d+)/g, (_, i)=>mathHtml(m.list[+i])) : html;
}

const MD_TAGS = new Set(['P','BR','HR','H1','H2','H3','H4','H5','H6','UL','OL','LI','BLOCKQUOTE','PRE','CODE','EM','STRONG','B','I','U','S','DEL','INS','MARK','SMALL','SUB','SUP','KBD','A','IMG','TABLE','THEAD','TBODY','TFOOT','TR','TH','TD','SPAN','DIV','DETAILS','SUMMARY','INPUT','DL','DT','DD','ABBR','Q','CITE']);
const MD_ATTRS = new Set(['href','src','alt','title','class','colspan','rowspan','align','start','type','checked','disabled','open','width','height','lang']);
function mdSafeURL(u, img){
  const s = String(u || '').replace(/[\u0000- ]+/g, '');
  const sch = /^([a-z][a-z0-9+.-]*):/i.exec(s);
  if(!sch) return true;                                   
  const p = sch[1].toLowerCase();
  if(p === 'http' || p === 'https' || p === 'mailto') return true;
  return img && p === 'data' && /^data:image\/(png|jpe?g|gif|webp)[;,]/i.test(s);
}
function mdSanitize(html){
  if(!/</.test(html)) return html;
  const t = document.createElement('template');
  t.innerHTML = html;
  const walk = (node)=>{
    for(const el of Array.from(node.children)){
      if(!MD_TAGS.has(el.tagName) || (el.tagName === 'INPUT' && el.getAttribute('type') !== 'checkbox')){
        el.replaceWith(document.createTextNode(el.outerHTML));
        continue;
      }
      for(const a of Array.from(el.attributes)){
        const n = a.name.toLowerCase();
        if(!MD_ATTRS.has(n) || ((n === 'href' || n === 'src') && !mdSafeURL(a.value, el.tagName === 'IMG'))) el.removeAttribute(a.name);
      }
      if(el.tagName === 'INPUT') el.setAttribute('disabled', '');
      walk(el);
    }
  };
  walk(t.content);
  return t.innerHTML;
}

const MATH_RE = /(```[\s\S]*?(?:```|$)|~~~[\s\S]*?(?:~~~|$)|`[^`\n]*`)|\$\$([\s\S]+?)\$\$|\\\[([\s\S]+?)\\\]|\\\(([\s\S]+?)\\\)|\$(?![\s$])((?:\\.|[^$\\\n])+?)\$(?![\d$])/g;
function mathExtract(s){
  const list = [];
  const text = s.replace(MATH_RE, (all, code, dd, br, pa, d, at)=>{
    if(code !== undefined) return all;
    if(d !== undefined && (/[\\$\w]/.test(s[at-1] || '') || /\s$/.test(d))) return all;
    const display = dd !== undefined || br !== undefined;
    list.push({tex: (dd ?? br ?? pa ?? d).trim(), display});
    return '' + (list.length-1) + '';
  });
  return {text, list};
}
const mathEsc = (s)=>s.replace(/[&<>"]/g, c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));
function mathHtml(f){
  if(window.katex){
    try{ return katex.renderToString(f.tex, {displayMode: f.display, throwOnError: false, output: 'html'}); }
    catch(_){ return '<code>'+mathEsc(f.tex)+'</code>'; }
  }
  mathLoad();
  return '<span class="math-pending" data-d="'+(f.display?1:0)+'">'+mathEsc(f.tex)+'</span>';
}
let mathLoading = null;
function mathLoad(){
  if(mathLoading) return mathLoading;
  const css = document.createElement('link');
  css.rel = 'stylesheet'; css.href = 'katex/katex.min.css';
  document.head.appendChild(css);
  mathLoading = new Promise((ok, ko)=>{
    const s = document.createElement('script');
    s.src = 'katex/katex.min.js'; s.onload = ok; s.onerror = ko;
    document.head.appendChild(s);
  }).then(()=>{
    document.querySelectorAll('.math-pending').forEach(el=>{
      try{ katex.render(el.textContent, el, {displayMode: el.dataset.d === '1', throwOnError: false, output: 'html'}); }catch(_){}
      el.classList.remove('math-pending');
    });
  }).catch(()=>{ mathLoading = null; });
  return mathLoading;
}
const NOTICE_RE=/\[stop\s*:\s*([^\]]+)\]/g;
function markNotices(root){
  const walk=document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const hits=[];
  while(walk.nextNode()){
    const n=walk.currentNode;
    if(n.parentElement && n.parentElement.closest('pre,code')) continue;
    NOTICE_RE.lastIndex=0;
    if(NOTICE_RE.test(n.nodeValue)) hits.push(n);
  }
  hits.forEach(n=>{
    const frag=document.createDocumentFragment();
    let rest=n.nodeValue, m;
    NOTICE_RE.lastIndex=0;
    while((m=NOTICE_RE.exec(rest))!==null){
      if(m.index) frag.appendChild(document.createTextNode(rest.slice(0,m.index)));
      const tag=document.createElement('span');
      tag.className='stopnote'; tag.textContent=m[1].trim();
      frag.appendChild(tag);
      rest=rest.slice(m.index+m[0].length);
      NOTICE_RE.lastIndex=0;
    }
    if(rest) frag.appendChild(document.createTextNode(rest));
    n.parentNode.replaceChild(frag, n);
  });
}
let msgs = [];
let busy = false;
function toggleSide(){
  const th=document.getElementById('side-thumb'); if(th){ th.style.transition='none'; th.classList.remove('on'); void th.offsetWidth; th.style.transition=''; }
  document.getElementById('side').classList.toggle('open'); document.getElementById('backdrop').classList.toggle('open'); document.body.classList.toggle('drawer-open'); }
function saveSys(){}
function loadSys(){}
