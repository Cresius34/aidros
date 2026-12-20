(()=>{
  let srch, srchQ, srchList, srchSig='';
  const srchSeen=new WeakSet();
  let term, termView, termKey='', termTyped=0, termTimer=0, termSig='', avatarLooking=false, termRuns=[], termCmd='';
  const termSeen=new WeakSet(); 
  let stage, scene, bubble, bubbleBody, caption, capPast, capText, capStop, inputBox, ta, sendBtn, histBtn, filesBtn;
  let screen, screenView, screenUrl, screenSrc='';
  let jeanWasOn=false;
  let inputOpen=false, syncTimer=0, lastHTML='', userScrolled=false;

  const $=(tag, cls, parent)=>{ const n=document.createElement(tag); if(cls) n.className=cls; if(parent) parent.appendChild(n); return n; };
  const inStage=()=>document.body.classList.contains('aidros-mode') && !document.body.classList.contains('aidros-history');

  function build(){
    const main=document.querySelector('.main'); if(!main) return false;
    stage=$('div','', main); stage.id='jean-stage';
    histBtn=$('button','jst-hist', main); histBtn.type='button';
    histBtn.onclick=toggleHistory;
    filesBtn=$('button','jst-files', main); filesBtn.type='button';
    filesBtn.innerHTML='<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>';
    filesBtn.onclick=()=>{ if(typeof openJeanFiles==='function') openJeanFiles(); };
    scene=$('div','jst-scene', stage);
    bubble=$('div','jst-bubble', scene);
    bubbleBody=$('div','jst-bubble-body body', bubble);
    bubbleBody.addEventListener('scroll', ()=>{ userScrolled = bubbleBody.scrollHeight-bubbleBody.scrollTop-bubbleBody.clientHeight > 30; }, {passive:true});
    screen=$('div','jst-screen', scene);
    screenUrl=$('div','jst-screen-url', screen);
    screenView=$('div','jst-screen-view', screen);
    term=$('div','jst-term', scene);
    const tbar=$('div','jst-term-bar', term);
    for(let i=0;i<3;i++) $('span','', tbar);
    $('div','jst-term-title', tbar).textContent='terminal';
    termView=$('pre','jst-term-view', term);
    srch=$('div','jst-srch', scene);
    const sbar=$('div','jst-srch-bar', srch);
    sbar.innerHTML='<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>';
    srchQ=$('span','jst-srch-q', sbar);
    srchList=$('div','jst-srch-list', srch);
    const charWrap=$('div','jst-char', scene);
    const orbit=$('div','jst-orbit', charWrap);
    for(let i=0;i<3;i++) $('span','', orbit).style.setProperty('--i', i);
    const charHost=$('div','jst-char-host', charWrap);
    const zzz=$('div','jst-zzz', charWrap); zzz.setAttribute('aria-hidden','true');
    for(let i=0;i<3;i++){ const z=$('span','', zzz); z.textContent='z'; z.style.setProperty('--i', i); }
    caption=$('div','jst-caption', scene);
    capPast=$('div','jst-cap-past', caption);
    capText=$('div','jst-cap-text', caption);
    capStop=$('button','jst-cap-stop', caption); capStop.type='button'; capStop.hidden=true; capStop.onclick=()=>stopGen();
    inputBox=$('div','jst-input', scene);
    ta=$('textarea','', inputBox); ta.rows=1;
    ta.setAttribute('autocomplete','off'); ta.setAttribute('name','jean-message');
    ta.setAttribute('enterkeyhint','send'); ta.setAttribute('aria-label','message');
    sendBtn=$('button','jst-send', inputBox); sendBtn.type='button';
    sendBtn.innerHTML='<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 19V5M5 12l7-7 7 7"/></svg>';
    sendBtn.onclick=submit;
    scene.addEventListener('click', e=>{
      if(sendBtn.contains(e.target) || bubble.contains(e.target) || screen.contains(e.target) || capStop.contains(e.target)) return;
      if(document.activeElement===ta) return;
      openInput();
    });
    ta.addEventListener('blur', ()=>setTimeout(()=>{ if(document.activeElement!==ta && !ta.value.trim() && inputOpen && !inputBox.classList.contains('gulp')) closeInput(); }, 200));
    ta.addEventListener('input', ()=>{ grow(); JeanAvatar&&JeanAvatar.listen(); });
    ta.addEventListener('keydown', e=>{
      if(e.key==='Escape'){ e.preventDefault(); closeInput(); return; }
      if(e.key!=='Enter' || e.isComposing) return;
      const withMod=e.shiftKey||e.ctrlKey||e.metaKey;
      if(viewOn('enter-newline') ? withMod : !e.shiftKey){ e.preventDefault(); submit(); }
    });
    JeanAvatar&&JeanAvatar.mount(charHost);
    applyTexts();
    return true;
  }

  function applyTexts(){
    ta.placeholder=t('aidros.stage_placeholder');
    sendBtn.title=t('chat.send_button_title');
    filesBtn.title=filesBtn.ariaLabel=t('aidros.files_title');
    capStop.textContent=t('aidros.stage_stop');
    const hist=document.body.classList.contains('aidros-history');
    histBtn.title=hist ? t('aidros.stage_back') : t('aidros.stage_history');
    histBtn.innerHTML = hist
      ? '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8"/><circle cx="9.5" cy="11" r="1" fill="currentColor"/><circle cx="14.5" cy="11" r="1" fill="currentColor"/></svg>'
      : '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>';
  }

  function grow(){ ta.style.height='auto'; ta.style.height=Math.min(ta.scrollHeight, 160)+'px'; }

  function openInput(){
    if(!inStage()) return;
    if(inputOpen){ ta.focus(); return; }
    inputOpen=true; stage.classList.add('typing');
    inputBox.classList.remove('gulp'); inputBox.style.transform='';
    JeanAvatar&&JeanAvatar.listen();
    ta.focus({preventScroll:true});
    requestAnimationFrame(grow);
  }
  function closeInput(){ inputOpen=false; stage.classList.remove('typing'); ta.blur(); fitViewport(); }

  function submit(){
    const text=ta.value.trim(); if(!text) return;
    const input=document.getElementById('input');
    input.value=text; ta.value=''; grow();
    const from=inputBox.getBoundingClientRect(), to=stage.querySelector('.jst-char-host').getBoundingClientRect();
    const dx=(to.left+to.width/2)-(from.left+from.width/2), dy=(to.top+to.height/2)-(from.top+from.height/2);
    inputBox.style.setProperty('--gx', dx+'px'); inputBox.style.setProperty('--gy', dy+'px');
    inputBox.classList.add('gulp');
    setTimeout(()=>{ JeanAvatar&&JeanAvatar.gulp(); }, 260);
    setTimeout(()=>{ inputOpen=false; stage.classList.remove('typing'); inputBox.classList.remove('gulp'); ta.blur(); }, 420);
    send();
  }

  function sync(){
    syncTimer=0;
    if(!stage) return;
    const settled=!REPLAYING && !READING;
    const chat=document.getElementById('chat');
    const msgs=chat ? chat.querySelectorAll(':scope > .msg.user, :scope > .msg.assistant:not(.typing)') : [];
    const lastMsg=msgs[msgs.length-1];
    const answer=lastMsg && lastMsg.classList.contains('assistant') ? lastMsg : null;
    const html=settled ? (answer ? (answer.querySelector('.body')||answer).innerHTML : '') : lastHTML;
    if(html!==lastHTML){
      const fresh=!lastHTML;
      const keep=new Map();
      for(const im of bubbleBody.querySelectorAll('img[src]')) if(im.complete && im.naturalWidth) keep.set(im.getAttribute('src'), im);
      lastHTML=html; bubbleBody.innerHTML=html;
      const now=performance.now();
      for(const w of bubbleBody.querySelectorAll('span.wi[data-t]')) w.style.animationDelay=Math.round(+w.dataset.t-now)+'ms';
      adoptImages(keep);
      if(fresh){ userScrolled=false; bubbleBody.scrollTop=0; }
      else if(!userScrolled) bubbleBody.scrollTop=bubbleBody.scrollHeight;
    }
    stage.classList.toggle('has-answer', !!html.trim());
    if(settled) syncScreen(chat, answer);
    if(settled) syncTerm(chat, answer);
    const looking=stage.classList.contains('browsing') || stage.classList.contains('terminal') || stage.classList.contains('searching');
    if(looking!==avatarLooking){ avatarLooking=looking; JeanAvatar&&JeanAvatar.browsing(looking); }
    const act=chat && [...chat.querySelectorAll(':scope > .genstatus .jact')].pop();
    const modelLoading=STATUS_SEEN && !MODEL_READY;
    const loading=modelLoading || !settled;
    const sent=PENDS.length>0;
    const working=settled && !loading && (busy && !!(ELAPSED || RUNNING_TASK) || sent);
    const hint=settled && !loading && !working && !html;
    const asleep=(JEAN_SLEEPING || Date.now()<JEAN_SLEEP_HOLD) && !working && !loading && !inputOpen;
    stage.classList.toggle('sleeping', asleep);
    JeanAvatar&&JeanAvatar.sleeping&&JeanAvatar.sleeping(asleep);
    if(Date.now()<JEAN_SLEEP_HOLD) setTimeout(schedule, 1000);
    const txt=loading ? t(modelLoading ? 'aidros.stage_loading' : 'chat.loading_conversation') : working ? ((act && act.textContent) || (sent ? t('aidros.act_read') : '')) : asleep ? t('aidros.sleep_caption') : (hint ? t('aidros.stage_hint') : '');
    stage.classList.toggle('loading', loading);
    stage.classList.toggle('idle-hint', hint);
    JeanAvatar&&JeanAvatar.loading(loading);
    let past='';
    if(working && chat){
      const steps=[...chat.querySelectorAll(':scope > .msg.user, :scope > .msg.tool.has-desc:not(.working)')];
      const last=steps[steps.length-1];
      if(last && !last.classList.contains('user')){ const l=last.querySelector('.label .txt')||last.querySelector('.label'); past=l ? l.textContent : ''; }
      if(past===txt) past='';
    }
    if(capPast.textContent!==past){
      capPast.textContent=past;
      capPast.classList.remove('in'); void capPast.offsetWidth; if(past) capPast.classList.add('in');
    }
    if(capText.textContent!==txt){
      capText.textContent=txt;
      capText.classList.remove('in'); void capText.offsetWidth; if(txt) capText.classList.add('in');
    }
    stage.classList.toggle('busy', working || loading);
    capStop.hidden=!working;
  }
  function syncScreen(chat, answer){
    const cards=chat ? chat.querySelectorAll(':scope > .cu-shot') : [];
    const card=cards[cards.length-1];
    const frames=card ? card.querySelectorAll('img.cu-frame') : [];
    const frame=frames[frames.length-1];
    const answerAfter=!!(card && answer && (card.compareDocumentPosition(answer) & Node.DOCUMENT_POSITION_FOLLOWING));
    const on=!!(card && frame) && !answerAfter;
    stage.classList.toggle('browsing', on);
    if(!on){ screenSrc=''; return; }
    const url=(card.querySelector('.cu-shot-t')||{}).textContent||'';
    if(screenUrl.textContent!==url) screenUrl.textContent=url;
    if(frame.src===screenSrc) return;
    screenSrc=frame.src;
    const img=new Image(); img.alt=''; img.src=frame.src;
    screenView.appendChild(img);
    setTimeout(()=>img.classList.add('in'), 20);
    setTimeout(()=>{ let x=img.previousElementSibling; while(x){ const p=x.previousElementSibling; x.remove(); x=p; } }, 480);
  }
  function syncTerm(chat, answer){
    const all=chat ? [...chat.querySelectorAll(':scope > .msg.user, :scope > .msg.tool')] : [];
    let from=0; for(let i=all.length-1;i>=0;i--){ if(all[i].classList.contains('user')){ from=i+1; break; } }
    const tools=all.slice(from);
    const runs=tools.filter(el=>el.dataset.tool==='bash' && el._tu).slice(-4);
    const last=runs[runs.length-1];
    const panels=tools.filter(el=>(el.dataset.tool==='bash' || el.dataset.tool==='web_search') && el._tu);
    const lastPanel=panels[panels.length-1];
    syncSearch(lastPanel && lastPanel.dataset.tool==='web_search' ? lastPanel : null, answer);
    if(lastPanel && lastPanel!==last){ stage.classList.remove('terminal'); return; }
    const answerAfter=!!(last && answer && (last.compareDocumentPosition(answer) & Node.DOCUMENT_POSITION_FOLLOWING));
    const on=!!last && !answerAfter && !stage.classList.contains('browsing') && busy && !!(ELAPSED || RUNNING_TASK);
    stage.classList.toggle('terminal', on);
    if(!on){ return; }
    const cur=runs[runs.length-1]._tu;
    const cmd=String(cur.label||'');
    const key=runs.length+'|'+cmd;
    if(key!==termKey){
      const prev=termKey.slice(termKey.indexOf('|')+1);
      const grows=termKey.split('|')[0]===String(runs.length) && cmd.startsWith(prev);
      termKey=key;
      if(!grows) termTyped=cur.done ? cmd.length : 0;
    }
    termRuns=runs; termCmd=cmd;
    paintTerm(runs, cmd);
    if(termTyped<cmd.length && !termTimer){
      termTimer=setInterval(()=>{
        const step=Math.max(1, Math.ceil(termCmd.length/45)); 
        termTyped=Math.min(termCmd.length, termTyped+step);
        paintTerm(termRuns, termCmd);
        if(termTyped>=termCmd.length){ clearInterval(termTimer); termTimer=0; }
      }, 33);
    }
  }
  function syncSearch(el, answer){
    const answerAfter=!!(el && answer && (el.compareDocumentPosition(answer) & Node.DOCUMENT_POSITION_FOLLOWING));
    const on=!!el && !answerAfter && !stage.classList.contains('browsing') && busy && !!(ELAPSED || RUNNING_TASK);
    stage.classList.toggle('searching', on);
    if(!on) return;
    const tu=el._tu, q=String(tu.label||'');
    const sig=q+'|'+(tu.done?1:0)+'|'+(tu.result||'').length;
    if(sig===srchSig) return;
    srchSig=sig;
    if(srchQ.textContent!==q) srchQ.textContent=q;
    const fresh=tu.done && !srchSeen.has(el); if(tu.done) srchSeen.add(el);
    const frag=document.createDocumentFragment();
    if(!tu.done){
      for(let i=0;i<3;i++){ const sk=$('div','jst-srch-sk', frag); $('i','',sk); $('i','',sk); $('i','',sk); }
    } else {
      const items=parseSearch(tu.result);
      if(!items.length){ const n=$('div','jst-srch-none', frag); n.textContent=t('aidros.stage_no_results'); }
      items.slice(0,6).forEach((it,i)=>{
        const row=$('div','jst-srch-item'+(fresh?' in':''), frag); row.style.setProperty('--i', i);
        const src=$('div','jst-srch-src', row);
        const ic=$('span','jst-srch-ic', src); ic.textContent=(it.host[0]||'?').toUpperCase();
        $('span','', src).textContent=it.host;
        $('div','jst-srch-t', row).textContent=it.title;
        if(it.snip) $('div','jst-srch-s', row).textContent=it.snip;
      });
    }
    srchList.replaceChildren(frag);
    srchList.scrollTop=0;
  }
  function parseSearch(txt){
    const out=[]; const lines=String(txt||'').split('\n');
    for(let i=0;i<lines.length;i++){
      const m=lines[i].match(/^\d+\.\s+(.+)$/); if(!m) continue;
      const url=(lines[i+1]||'').trim(), snip=(lines[i+2]||'').trim();
      let host=''; try{ host=new URL(url).hostname.replace(/^www\./,''); }catch(_){ continue; }
      out.push({title:m[1].trim(), host, snip: /^\d+\.\s/.test(snip) ? '' : snip});
    }
    return out;
  }
  function tail(s, n){ const l=String(s||'').replace(/\s+$/,'').split('\n'); return l.slice(-n).join('\n'); }
  function paintTerm(runs, cmd){
    const sig=termTyped+'|'+runs.map(el=>{ const tu=el._tu; return (tu.label||'').length+':'+(tu.done?1:0)+':'+(tu.result||'').length; }).join(',');
    if(sig===termSig) return;
    termSig=sig;
    const frag=document.createDocumentFragment();
    runs.forEach((el,i)=>{
      const tu=el._tu, isLast=i===runs.length-1;
      const line=document.createElement('div'); line.className='jt-cmd';
      const ps=document.createElement('span'); ps.className='jt-ps'; ps.textContent='$ ';
      line.appendChild(ps);
      line.appendChild(document.createTextNode(isLast ? cmd.slice(0, termTyped) : String(tu.label||'')));
      const typing=isLast && termTyped<cmd.length;
      const waiting=isLast && !typing && !tu.done;
      if(typing || waiting){ const c=document.createElement('span'); c.className='jt-caret'; line.appendChild(c); }
      frag.appendChild(line);
      if(tu.done && !(isLast && typing) && tu.result){
        const fresh=!termSeen.has(el); termSeen.add(el);
        const out=document.createElement('div'); out.className='jt-out'+(fresh?' in':'');
        out.textContent=tail(tu.result, isLast ? 40 : 6);
        frag.appendChild(out);
      }
    });
    termView.replaceChildren(frag);
    termView.scrollTop=termView.scrollHeight;
  }
  function adoptImages(keep){
    for(const img of [...bubbleBody.querySelectorAll('img')]){
      const src=img.getAttribute('src');
      if(!src){ const ph=document.createElement('span'); ph.className='jimg-ph'; img.replaceWith(ph); continue; }
      const old=keep.get(src);
      if(old){ keep.delete(src); img.replaceWith(old); continue; }
      img.classList.add('chat-img','jimg');
      img.onclick=e=>{ e.stopPropagation(); if(img.naturalWidth && typeof openLightbox==='function') openLightbox(img); };
      img.addEventListener('error', ()=>{ img.style.display='none'; }, {once:true});
      if(img.complete && img.naturalWidth) img.classList.add('jimg-in');
      else img.addEventListener('load', ()=>img.classList.add('jimg-in'), {once:true});
    }
  }
  const schedule=()=>{ if(!syncTimer) syncTimer=setTimeout(sync, 90); };

  function toggleHistory(){
    const on=!document.body.classList.contains('aidros-history');
    if(on){ closeInput(); const c=document.getElementById('chat'); if(c){ stickyBottom=true; c.scrollTop=c.scrollHeight; } }
    document.body.classList.toggle('aidros-history', on);
    try{ localStorage.setItem('aidros-stage-view', on ? 'chat' : 'stage'); }catch(_){}
    applyTexts();
  }
  const prefersChat=()=>{ try{ return localStorage.getItem('aidros-stage-view')==='chat'; }catch(_){ return false; } };

  function fitViewport(){
    const vv=window.visualViewport; if(!vv || !stage) return;
    const kb=window.innerHeight - vv.height > 120 && inStage() && inputOpen;
    stage.classList.toggle('kb', kb);
    if(kb){
      stage.style.setProperty('--vv-top', vv.offsetTop+'px');
      stage.style.setProperty('--vv-h', vv.height+'px');
      if(window.scrollY) window.scrollTo(0, 0);
    }
  }

  function init(){
    if(!build()) return;
    if(window.visualViewport){
      visualViewport.addEventListener('resize', fitViewport);
      visualViewport.addEventListener('scroll', fitViewport);
    }
    ta.addEventListener('focus', ()=>setTimeout(fitViewport, 50));
    ta.addEventListener('blur', ()=>setTimeout(fitViewport, 50));
    const chat=document.getElementById('chat');
    if(chat) new MutationObserver(schedule).observe(chat, {childList:true, subtree:true, characterData:true});
    new MutationObserver(()=>{
      const b=document.body.classList;
      if(!b.contains('aidros-mode')){ if(b.contains('aidros-history')) b.remove('aidros-history'); if(inputOpen) closeInput(); }
      else if(!b.contains('aidros-history') && prefersChat() && !jeanWasOn){ jeanWasOn=true; b.add('aidros-history'); return; }
      jeanWasOn=b.contains('aidros-mode');
      if(inStage() && document.activeElement && document.activeElement.id==='input') document.activeElement.blur();
      applyTexts(); schedule();
    })
      .observe(document.body, {attributes:true, attributeFilter:['class']});
    if(document.body.classList.contains('aidros-mode')){ jeanWasOn=true; if(prefersChat()) document.body.classList.add('aidros-history'); }
    document.addEventListener('keydown', e=>{
      if(!inStage() || inputOpen || e.ctrlKey || e.metaKey || e.altKey || e.key.length!==1) return;
      const a=document.activeElement;
      const shown=el=>!!el && el.getClientRects().length>0;
      if(a && a.id!=='input' && (a.tagName==='INPUT' || a.tagName==='TEXTAREA' || a.isContentEditable) && shown(a)) return;
      if([...document.querySelectorAll('.modal-ov.show,.ask-overlay.show')].some(shown)) return;
      if(a && a!==document.body && !shown(a)) a.blur();
      openInput();
    });
    setInterval(()=>{ if(inStage()) sync(); }, 500); 
    if(inStage() && document.activeElement && document.activeElement.id==='input') document.activeElement.blur();
    sync();
  }
  if(document.readyState==='loading') document.addEventListener('DOMContentLoaded', init); else init();
})();
