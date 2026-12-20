(function(){
  const IN = 150, OUT = 190;
  const EASE = 'cubic-bezier(.4,0,.2,1)';
  const body = (d, sum)=>[...d.children].filter(c=>c !== sum);
  function stop(d){
    (d._anims || []).forEach(a=>a.cancel()); d._anims = [];
    d.style.overflow = ''; d.style.height = '';
  }
  document.addEventListener('click', (e)=>{
    const sum = e.target.closest && e.target.closest('#side details>summary');
    if(!sum || e.defaultPrevented) return;
    const d = sum.parentElement;
    if(matchMedia('(prefers-reduced-motion: reduce)').matches) return; 
    e.preventDefault();
    if(!d.open || d._closing){
      stop(d);
      d._closing = false; d.classList.remove('closing');
      d.open = true;
      d._anims = body(d, sum).map(c=>c.animate({opacity:[0,1]}, {duration: IN, easing:'ease-out'}));
      return;
    }
    stop(d);
    d._closing = true; d.classList.add('closing'); 
    const cs = getComputedStyle(d);
    const closedH = sum.offsetHeight + (parseFloat(cs.borderTopWidth) || 0);
    const fromH = d.offsetHeight;
    d.style.overflow = 'hidden';
    const shrink = d.animate({height:[fromH + 'px', closedH + 'px']}, {duration: OUT, easing: EASE});
    const fades = body(d, sum).map(c=>c.animate({opacity:[1,0]}, {duration: OUT * .7, easing:'ease-in', fill:'forwards'}));
    d._anims = [shrink, ...fades];
    shrink.onfinish = ()=>{
      if(!d._closing) return;
      d._closing = false; d.classList.remove('closing');
      d.open = false;
      stop(d);
    };
  });
})();
