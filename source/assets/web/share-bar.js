/* اكشوالات — شريط الذاكرة المشتركة (2.35)
   بيتحط فوق في صفحات المستودعات والمستخلصات والمالية و Coding:
   حالة الربط + المشروع (قايمة من PCS) + اسحب دلوقتي + سجل التعديلات (شاشة منبثقة) */
(function(){
  const T=s=>window.I18N?I18N.t(s):s;
  const esc=s=>String(s??'').replace(/[&<>"]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));
  const css=`
  .shb{display:flex;flex-wrap:wrap;align-items:center;gap:10px 16px;padding:10px 16px;margin:0 0 16px;border:1px solid var(--line2);border-radius:12px;background:var(--card);font-size:13.5px}
  .shb .st{display:inline-flex;align-items:center;gap:8px;font-weight:600}
  .shb .dot{width:9px;height:9px;border-radius:50%;background:var(--muted);flex:none}
  .shb.on .dot{background:var(--ok)} .shb.bad .dot{background:var(--bad)} .shb.find .dot{background:var(--warn)}
  .shb .mu{color:var(--muted);font-weight:400}
  .shb .grow{flex:1}
  .shb label{display:inline-flex;align-items:center;gap:8px;color:var(--muted)}
  .shb select{height:34px;min-width:200px;padding:0 10px;background:var(--input,transparent);border:1px solid var(--line2);color:var(--ink);font:inherit;font-size:13.5px;border-radius:8px}
  .shb select option{background:var(--card);color:var(--ink)}
  .shb .b{height:34px;padding:0 14px;border:1px solid var(--line2);background:transparent;color:var(--ink);font:inherit;font-size:13px;border-radius:8px;cursor:pointer;white-space:nowrap}
  .shb .b:hover{border-color:var(--pri);color:var(--pri)}
  .shb .b.pri{background:var(--pri);border-color:var(--pri);color:var(--on-pri)}
  .shb .b:disabled{opacity:.5;cursor:default}
  .shb .steps{flex-basis:100%;margin:4px 0 2px;padding:0;list-style:none;display:flex;flex-direction:column;gap:8px}
  .shb .steps li{display:flex;align-items:center;gap:10px;flex-wrap:wrap}
  .shb .steps .n{width:24px;height:24px;border-radius:50%;background:var(--soft);color:var(--pri);font-weight:700;display:inline-flex;align-items:center;justify-content:center;font-size:12.5px;flex:none}
  .shb .steps code{direction:ltr;unicode-bidi:isolate;background:var(--line);padding:1px 6px;border-radius:5px;font-size:12.5px}
  .shb.need select{border-color:var(--warn);box-shadow:0 0 0 2px rgba(240,179,74,.25)}
  .shb .ok{color:var(--ok);font-size:12.5px}
  .shm{position:fixed;inset:0;z-index:70;background:rgba(8,12,10,.55);display:flex;align-items:center;justify-content:center;padding:28px}
  .shm.hidden{display:none}
  .shm .box{background:var(--card);border:1px solid var(--line2);border-radius:14px;box-shadow:0 24px 60px rgba(0,0,0,.35);width:min(1200px,100%);max-height:100%;display:flex;flex-direction:column}
  .shm .hd{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:16px 20px;border-bottom:1px solid var(--line)}
  .shm .hd b{font-size:17px}
  .shm .x{border:none;background:none;color:var(--muted);font-size:20px;cursor:pointer;width:34px;height:34px;border-radius:8px}
  .shm .x:hover{background:var(--line);color:var(--ink)}
  .shm .flt{display:flex;flex-wrap:wrap;gap:8px;align-items:center;padding:12px 20px;border-bottom:1px solid var(--line)}
  .shm .flt select,.shm .flt input{height:34px;padding:0 8px;background:transparent;border:1px solid var(--line2);color:var(--ink);font:inherit;font-size:13px;border-radius:8px}
  .shm .flt select option{background:var(--card);color:var(--ink)}
  .shm .bd{flex:1;min-height:0;overflow:auto;padding:0 20px 16px}
  .shm table{width:100%;font-size:13px;border-collapse:collapse}
  .shm th{position:sticky;top:0;background:var(--card)!important;z-index:1;text-align:start;padding:10px 8px}
  .shm td{padding:8px;border-bottom:1px solid var(--line);vertical-align:top}
  .shm .code{direction:ltr;unicode-bidi:isolate;font-variant-numeric:tabular-nums}
  .shm .old{color:var(--muted);text-decoration:line-through;font-size:12px}
  .shm .who span{display:block;color:var(--muted);font-size:11.5px}
  .shm .mu{color:var(--muted);font-size:12.5px}
  .shm .me{font-size:11px;color:var(--pri);font-weight:600;margin-inline-start:4px}
  `;
  const LABEL={'store.code':'المستودعات — كود صنف','store.section':'المستودعات — Task القسم','ipc.task':'المستخلصات — Task','ipc.cost':'المستخلصات — Cost','fin.account':'المالية — حساب','coding':'Coding — BOQ / Resources','brain':'عقل التكويد — تعليم'};
  let S={}, ROWS=[], opt={kinds:[]}, root=null;

  async function j(url,body){
    const r=await fetch(url,{method:'POST',body:JSON.stringify(body||{}),headers:{'Content-Type':'application/json'}});
    const x=await r.json(); if(!r.ok) throw new Error(x.error||'خطأ'); return x;
  }
  function time(ms){ if(!ms) return '—'; const lang=(document.documentElement.lang==='en')?'en-GB':'ar-EG'; return new Date(ms).toLocaleTimeString(lang,{hour:'2-digit',minute:'2-digit'}); }

  function paint(){
    if(!root) return;
    const projOpts=(S.projects||[]);
    const sel=`<label>${T('المشروع')}<select id="shbProj" translate="no">${!S.project?`<option value="">${T('⬅ اختار مشروعك')}</option>`:''}${projOpts.map(p=>`<option${p===S.project?' selected':''}>${esc(p)}</option>`).join('')}</select></label><span class="ok" id="shbSaved"></span>`;
    let cls='shb', html='';
    if(S.dir && !(S.error||S.lastErr)){
      cls+=' on';
      html=`<span class="st"><i class="dot"></i>${T('الذاكرة المشتركة شغالة')}</span>
        <span class="mu">${T('أي كود تعدّله بيوصل لكل المستخدمين')} · ${T('آخر سحب')} ${time(S.lastPull)}${S.devices?` · ${S.devices} ${T('مستخدم بيشارك')}`:''}</span>
        <span class="grow"></span>${sel}
        <button class="b" id="shbSync">${T('اسحب دلوقتي')}</button><button class="b" id="shbLog">${T('مين عدّل إيه')}</button>`;
    }else if(S.dir){
      cls+=' bad';
      html=`<span class="st"><i class="dot"></i>${T('الذاكرة المشتركة واقفة')}</span><span class="mu">${esc(S.error||S.lastErr)}</span><span class="grow"></span>${sel}<button class="b" id="shbSync">${T('جرّب تاني')}</button>`;
    }else if((S.found||[]).length){
      cls+=' find';
      html=`<span class="st"><i class="dot"></i>${T('لقيت فولدر الذاكرة المشتركة على جهازك')}</span><span class="grow"></span><button class="b pri" id="shbConn">${T('اربط دلوقتي')}</button>`;
    }else{
      html=`<span class="st"><i class="dot"></i>${T('الذاكرة المشتركة مش متوصلة — 3 خطوات مرة واحدة بس:')}</span><span class="grow"></span>
        <ol class="steps">
          <li><span class="n">1</span>${T('افتح فولدر الذاكرة المشتركة على SharePoint (ادخل بإيميل الشركة)')} <button class="b pri" id="shbLink">${T('افتح اللينك')}</button></li>
          <li><span class="n">2</span>${T('في الصفحة اللي هتفتح دوس فوق على')} <code>Add shortcut to My files</code> ${T('واختار')} <code>My files</code> ${T('(لو قالك You already have a shortcut يبقى تمام)')}</li>
          <li><span class="n">3</span>${T('استنى دقيقة لحد ما OneDrive ينزّل الفولدر على الجهاز، وارجع هنا ودوس')} <button class="b" id="shbFind">${T('دوّر تاني')}</button> ${T('— البرنامج هيربط لوحده، وبعدين اختار مشروعك')}</li>
        </ol>`;
    }
    if(S.dir && !S.project && !(S.error||S.lastErr)) cls+=' need';
    root.className=cls; root.innerHTML=html;
    const k=root.querySelector('#shbLink'); if(k) k.onclick=()=>{ j('/api/share/open-link').catch(()=>{}); };
    const p=root.querySelector('#shbProj'); if(p) p.onchange=()=>setProj(p.value);
    const s=root.querySelector('#shbSync'); if(s) s.onclick=()=>sync(s);
    const l=root.querySelector('#shbLog'); if(l) l.onclick=openLog;
    const c=root.querySelector('#shbConn'); if(c) c.onclick=()=>connect(c);
    const f=root.querySelector('#shbFind'); if(f) f.onclick=()=>load(true,f);
  }
  async function load(detect,btn){
    if(btn){ btn.disabled=true; btn.textContent=T('بيدوّر…'); }
    try{
      S=await (await fetch('/api/share/status')).json();
      if(!S.dir && detect!==false){ const d=await (await fetch('/api/share/detect')).json(); S.found=d.found||[];
        if(S.found.length===1){ await connect(null,S.found[0]); return; } }
    }catch(e){}
    paint();
  }
  async function connect(btn,dir){
    if(btn){ btn.disabled=true; }
    try{ S=await j('/api/share/set',{dir:dir||(S.found||[])[0]}); }catch(e){ S.error=e.message; }
    paint();
  }
  async function setProj(v){
    try{ S=await j('/api/share/set',{project:v}); paint(); const m=root.querySelector('#shbSaved'); if(m){ m.textContent='✔'; setTimeout(()=>m.textContent='',1500);} }catch(e){}
  }
  async function sync(btn){
    btn.disabled=true; btn.textContent=T('بيسحب…');
    try{ S=await j('/api/share/sync'); }catch(e){ S.error=e.message; }
    paint();
    try{ window.onShareSynced && window.onShareSynced(S); }catch(e){}
  }

  // ---------- سجل التعديلات ----------
  let M=null;
  function keyOf(r){ let k=r.key||''; if(/^[cn]:/.test(k)) k=k.slice(2); if(r.k==='brain'||r.k==='coding'){ const i=k.search(/[|:]/); if(i>=0) k=k.slice(i+1); } return k; }
  function valOf(v){
    if(v==null) return '';
    if(Array.isArray(v)) return v.filter(Boolean).join(' / ');
    if(typeof v==='object'){ const a=[v.task||v.t,v.cost||v.c].filter(Boolean); if(v.csi) a.unshift(String(v.csi).split(' ').slice(0,3).join(' ')); return a.join(' / '); }
    return String(v);
  }
  async function openLog(){
    if(!M){
      M=document.createElement('div'); M.className='shm hidden';
      M.innerHTML=`<div class="box"><div class="hd"><b>${T('مين عدّل إيه — سجل التعديلات المشتركة')}</b><button class="x" title="${T('اقفل')}">✕</button></div>
        <div class="flt"><select id="shU"></select><select id="shP"></select><select id="shK"></select>
        <input id="shQ" placeholder="${T('بحث بالصنف أو الكود…')}" style="min-width:220px"><span class="mu" id="shN"></span></div>
        <div class="bd"><table><thead><tr><th>${T('الوقت')}</th><th>${T('مين')}</th><th>${T('المشروع')}</th><th>${T('القسم')}</th><th>${T('البند')}</th><th>${T('الكود')}</th><th>${T('الملف')}</th></tr></thead><tbody id="shB"></tbody></table></div></div>`;
      document.body.appendChild(M);
      M.querySelector('.x').onclick=()=>M.classList.add('hidden');
      M.onclick=e=>{ if(e.target===M) M.classList.add('hidden'); };
      ['shU','shP','shK'].forEach(id=>M.querySelector('#'+id).onchange=draw); M.querySelector('#shQ').oninput=draw;
      addEventListener('keydown',e=>{ if(e.key==='Escape') M.classList.add('hidden'); });
    }
    M.classList.remove('hidden');
    M.querySelector('#shB').innerHTML=`<tr><td colspan="7" class="mu">${T('بيحمّل…')}</td></tr>`;
    try{ const x=await (await fetch('/api/share/log')).json(); ROWS=x.rows||[]; }catch(e){ ROWS=[]; }
    const fill=(id,vals,first,def)=>{ const el=M.querySelector('#'+id); el.innerHTML=`<option value="">${T(first)}</option>`+[...new Set(vals)].filter(Boolean).sort().map(v=>`<option${v===def?' selected':''}>${esc(v)}</option>`).join(''); };
    fill('shU',ROWS.map(r=>r.u),'كل المستخدمين');
    fill('shP',ROWS.map(r=>r.p||T('(من غير مشروع)')),'كل المشاريع');
    const pageLbl=(opt.kinds||[]).length?LABEL[opt.kinds[0]]:'';
    fill('shK',ROWS.map(r=>LABEL[r.k]||r.label),'كل الأقسام',ROWS.some(r=>(LABEL[r.k]||r.label)===pageLbl)?pageLbl:'');
    draw();
  }
  function draw(){
    const u=M.querySelector('#shU').value, p=M.querySelector('#shP').value, k=M.querySelector('#shK').value, q=M.querySelector('#shQ').value.trim().toLowerCase();
    const L=ROWS.filter(r=>(!u||r.u===u)&&(!p||(r.p||T('(من غير مشروع)'))===p)&&(!k||(LABEL[r.k]||r.label)===k)&&(!q||((r.n||'')+' '+keyOf(r)+' '+valOf(r.v)+' '+(r.f||'')).toLowerCase().includes(q)));
    M.querySelector('#shN').textContent=`${L.length} ${T('تعديل')}`;
    const lang=(document.documentElement.lang==='en')?'en-GB':'ar-EG';
    M.querySelector('#shB').innerHTML=L.slice(0,1000).map(r=>{ const d=new Date(r.t);
      return `<tr><td class="code">${d.toLocaleDateString(lang,{day:'2-digit',month:'2-digit'})} ${d.toLocaleTimeString(lang,{hour:'2-digit',minute:'2-digit'})}</td>
        <td class="who" translate="no"><b>${esc(r.u)}</b>${r.own?`<span class="me">${T('انت')}</span>`:''}<span>${esc(r.m)}</span></td>
        <td translate="no">${esc(r.p||'—')}</td><td>${esc(T(LABEL[r.k]||r.label))}</td><td translate="no">${esc(r.n||keyOf(r))}</td>
        <td><span class="code">${esc(valOf(r.v))}</span>${r.old?`<br><span class="code old">${esc(valOf(r.old))}</span>`:''}</td>
        <td class="mu" translate="no">${esc(r.f||'')}</td></tr>`; }).join('')||`<tr><td colspan="7" class="mu">${T('لسه مفيش تعديلات')}</td></tr>`;
  }

  window.ShareBar={
    mount(el,o){
      opt=o||{}; root=typeof el==='string'?document.getElementById(el):el; if(!root) return;
      if(!document.getElementById('shbCss')){ const st=document.createElement('style'); st.id='shbCss'; st.textContent=css; document.head.appendChild(st); }
      load(true);
      setInterval(()=>load(false),60000);
    },
    refresh(){ load(false); }
  };
})();
