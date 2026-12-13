// Loaded after Nova's workspace controller. Each workspace owns its own inputs.
((M,F) => {
  'use strict';
  const page=workspacePage('nmr','NMR 수율','¹H NMR 정량  ·  질량 mg  /  몰수 mmol  /  MW g·mol⁻¹');
  const nav=document.createElement('button');
  nav.id='nav-nmr';nav.type='button';nav.dataset.page='nmr';nav.textContent='NMR 수율';
  document.getElementById('nav-tools').before(nav);
  const root=document.createElement('div');
  page.append(root);
  const $n=selector=>root.querySelector(selector);
  const esc=s=>String(s??'').replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;').replaceAll("'",'&#39;');
  const f=(n,d=2)=>n==null?'—':n!==0&&(Math.abs(n)<10**-d||n>=1e6)?n.toExponential(3):n.toFixed(d);
  const btn=(label,cmd,arg='',css='')=>`<button type="button" class="${css}" data-act="${cmd}" data-arg="${esc(arg)}">${esc(label)}</button>`;
  const tick=(label,key,on)=>`<label class="nm-tick"><input type="checkbox" data-key="${key}" ${on?'checked':''}>${esc(label)}</label>`;
  const access=(obj,path)=>path.split('.').reduce((v,k)=>v[k],obj);
  const id=path=>'nm-'+path.replaceAll('.','-');
  const term=(label,value)=>`<div><dt>${esc(label)}</dt><dd>${esc(value)}</dd></div>`;
  const emptyDB=()=>({version:1,records:[],compounds:[{name:'1,3,5-TMB',mw:'168.19',h:'3'},{name:'1,3,5-TMB (OMe)',mw:'168.19',h:'9'}],keep:true,serial:true});
  const drafts=[0,1,2].map(i=>M.fresh(i));
  let db,revision,loading=false,mode=0,edit=null,editing=-1,sort=0,query='',filter='',offset=0;
  let seq=0,written=0,pending=false,saveError='',searchChem='',chemIndex=-1,chemTo='';
  const row=()=>edit??drafts[mode];
  const exists=(s,except=-1)=>db.records.some((x,i)=>i!==except&&x.code===s.code&&x.project===s.project);
  const status=()=>{
    const wrap=$n('#nm-save');
    if(!wrap) return;
    wrap.classList.toggle('nm-alert',!!saveError);
    wrap.innerHTML=saveError?esc(saveError)+' '+btn('저장 재시도','retry')+btn('다시 불러오기','reload'):
      pending||seq>written?'저장 중…':'이 PC에 보관  ·  '+db.records.length+'건';
  };
  async function save() {
    if(pending||written===seq)return;
    pending=true;saveError='';status();
    try {
      while(written<seq) {
        const stamp=seq;
        const result=await desktopAPI('nmr',{revision,data:db});
        revision=result.revision;written=stamp;
      }
    } catch(e) {saveError='저장되지 않음 · '+e.message;}
    finally {pending=false;status();}
  }
  function changed(){seq++;save();}
  window.addEventListener('beforeunload',ev=>{
    if(seq!==written){ev.preventDefault();ev.returnValue='';}
  });
  async function load() {
    if(loading||pending)return;
    loading=true;
    try {
      const result=await desktopAPI('nmr');
      const data=result.data??emptyDB();
      if(data.version!==1||!Array.isArray(data.records)||!Array.isArray(data.compounds))throw Error('저장 형식 오류');
      data.records.forEach(s=>M.calculate(s));
      db=data;revision=result.revision;seq=written=0;saveError='';editing=-1;edit=null;
      render();
    } catch(e) {
      root.innerHTML=`<p class="nm-alert">${esc(e.message)}</p>${btn('다시 불러오기','reload')}`;
    } finally {loading=false;}
  }
  nav.onclick=()=>{workspaceShow('nmr');if(!db)load();};
  function input(key,label,hint='',type='number') {
    const value=access(row(),key);
    return `<label class="nm-field"><span>${label}</span><input id="${id(key)}" data-key="${key}" type="${type==='date'?'date':'text'}" ${type==='number'?'inputmode="decimal" maxlength="31"':type==='date'?'':'maxlength="300"'} autocomplete="off" placeholder="${esc(hint)}" value="${esc(value)}"></label>`;
  }
  const info=(title,content,action='')=>`<section class="nm-card"><div class="nm-line"><h2>${title}</h2>${action}</div>${content}</section>`;
  const grid=(content,cls='')=>`<div class="nm-grid ${cls}">${content}</div>`;
  const signal=(k)=>input(k+'.area','적분값','I')+input(k+'.h','수소 수','H')+input(k+'.sub','차감 적분','0');
  function editor(s) {
    const general=grid(input('project','프로젝트','프로젝트명','text')+input('code','실험번호','Sample-001','text')+input('date','실험일','','date')+input('scale','반응 스케일 (mmol)','0.2')+input('extra','별도 순수분 (mg)','0'),'nm-general');
    let content='';
    if(mode===0) content+=info('내부표준',
      grid(input('standard.name','표준물질','1,3,5-TMB','text')+input('mass','표준 질량 (mg)')+input('standard.mw','표준 MW')+input('standard.purity','표준 순도 (%)'))+
      grid(signal('standard')+input('sample','표준 제외 시료 (mg)','순도 계산 시 입력')),
      btn('화합물 선택','choose','standard'));
    content+=info('생성물',grid(input('product','화합물명','선택 입력','text')+input('mw','생성물 MW',mode?'필수':'질량 계산 시 입력')+(mode===1?input('mass','혼합물 질량 (mg)'):''),'nm-product'),
      btn('화합물 선택','choose','product'));
    if(mode!==2){
      const signals=s.peaks.map((p,i)=>`<div class="nm-signal">
        ${tick('P'+(i+1),'peaks.'+i+'.off',!p.off)}${signal('peaks.'+i)}
        <output class="nm-mini" id="nm-y-${i}">—</output>
        ${s.peaks.length>1?btn('삭제','delPeak',i,'nm-danger'):''}</div>`).join('');
      content+=info('생성물 피크',signals+(s.peaks.length>1?
        `<div class="nm-options">${btn('첫 선택 피크','average',0,s.average?'':'nm-on')}${btn('선택 평균','average',1,s.average?'nm-on':'')}${input('threshold','허용 편차 (%p)','5')}</div>`:''),
        btn('＋ 피크 추가','addPeak'));
    }
    if(mode===1) content+=info('불순물',s.impurities.map((c,i)=>{
      const k='impurities.'+i;
      return `<div class="nm-imp">${input(k+'.name','불순물 '+(i+1),'이름','text')}${input(k+'.mw','MW')}${signal(k)}
      ${btn('선택','choose',k)}${s.impurities.length>1?btn('삭제','delImp',i,'nm-danger'):''}</div>`;
    }).join('')+'<p>입력한 성분의 질량 합이 혼합물 전체 질량과 같다고 가정합니다.</p>',btn('＋ 불순물 추가','addImp'));
    if(mode===2) content+=info('컬럼 분획',s.cuts.map((c,i)=>{
      const k='cuts.'+i;
      return `<div class="nm-cut">${input(k+'.name','분획명','F'+(i+1),'text')}${input(k+'.mass','질량 (mg)')}${input(k+'.purity','순도 (wt%)','0 ~ 100')}
        <output class="nm-mini" id="nm-cut-${i}"></output>${s.cuts.length>1?btn('삭제','delCut',i,'nm-danger'):''}</div>`;
    }).join('')+'<p>같은 반응의 분획만 합산하세요. 순수분은 한 번만 입력하세요.</p>',btn('＋ 분획 추가','addCut'));
    const smOptions=['끄기','잔류 SM 직접 입력','SM 피크 정량'].slice(0,mode?2:3)
      .map((label,i)=>btn(label,'sm',i,s.smMode===String(i)?'nm-on':'')).join('');
    content+=info('전환율 · 물질수지',s.smMode!=='0'?grid((s.smMode==='2'?signal('sm'):input('residual','잔류 SM (mmol)'))+
      input('side','기타 부산물 (SM 환산 mmol)','0'))+'<p>SM과 생성물의 화학양론은 1 대 1입니다. 같은 반응 전체 기준으로 입력하세요.</p>':'','<div class="nm-tools">'+smOptions+'</div>');
    const actions=`<div class="nm-line nm-options">${tick('공통값 유지','keep',db.keep)}${tick('번호 자동 증가','serial',db.serial)}
      <span>Ctrl + Enter</span>${btn(edit?'수정 취소':'입력 초기화',edit?'cancel':'clear')}
      ${btn(edit?'수정 저장':'＋ 추가하기','add','','nm-primary')}</div>`;
    return `<form id="nm-form" novalidate><div class="nm-card nm-wide">${general}</div><div class="nm-columns">
      <div class="nm-stack">${content}<div class="nm-card">${input('note','실험 메모','조건, 피크 배정, 특이 사항','text')}${actions}</div></div>
      <aside id="nm-summary"></aside></div></form>`;
  }
  function update() {
    const s=row(),box=$n('#nm-summary');
    root.querySelectorAll('[aria-invalid]').forEach(el=>el.removeAttribute('aria-invalid'));
    root.querySelectorAll('.nm-mini').forEach(el=>el.textContent='—');
    let r;
    try {r=M.calculate(s);}
    catch(e){
      box.innerHTML=`<div class="nm-result"><span>계산 결과</span><strong>— %</strong><p>${esc(e.message)}</p></div>`;
      if(e.field) $n('#'+id(e.field))?.setAttribute('aria-invalid','true');
      return;
    }
    r.signals.forEach(t=>$n('#nm-y-'+t.index).textContent=f(t.yield)+'%');
    if(mode===2)r.parts.forEach((v,i)=>$n('#nm-cut-'+i).textContent=f(v.mg,3)+' mg');
    let summary=term('총 생성물',f(r.n,5)+' mmol')+term('총 질량',r.mg===null?'—':f(r.mg,3)+' mg');
    if(r.purity!=null) summary+=term('합산 전 순도',f(r.purity)+' wt%');
    if(r.mol!=null) summary+=term('생성물 몰분율',f(r.mol)+' mol%');
    if(r.standard!=null)summary+=term('내부표준',f(r.standard,5)+' mmol');
    if(r.extra) summary+=term('합산 전 생성물',f(r.baseMg,3)+' mg')+term('별도 순수분',f(r.extra,3)+' mg')+term('합산 전 수율',f(r.baseYield)+'%');
    if(r.signals.length>1)summary+=term('피크별 수율 차이',f(r.delta)+' %p');
    if(r.residual!=null)summary+=term('잔류 SM',f(r.residual,5)+' mmol')+term('전환율',f(r.conversion)+'%')+
      term('선택성',r.selectivity==null?'—':f(r.selectivity)+'%')+term('물질수지',f(r.balance)+'%');
    let details='';
    if(mode===1){
      const parts=[{name:s.product||'생성물',mg:r.baseMg,n:r.base,wt:r.purity},...r.parts];
      details=info('혼합물 조성',`<div class="nm-bar">${parts.map((p,i)=>`<i style="width:${p.wt}%;background:hsl(${(165+i*73)%360} 55% 62%)"></i>`).join('')}</div>
      <table><thead><tr><th>성분</th><th>mg</th><th>mmol</th><th>wt%</th></tr></thead><tbody>${parts.map((p,i)=>
        `<tr><td><i style="background:hsl(${(165+i*73)%360} 55% 62%)"></i>${esc(p.name)}</td><td>${f(p.mg,3)}</td><td>${f(p.n,5)}</td><td>${f(p.wt)}</td></tr>`).join('')}</tbody></table>`);
    }
    const equation=mode===2?'Σ(분획 mg × wt% / 100) = '+f(r.baseMg,4)+' mg':mode===1?
      esc(s.mass)+' × '+f(r.q,5)+' / '+f(r.weight,5)+' = '+f(r.base,6)+' mmol':
      f(r.standard,6)+' × '+f(r.q,5)+' / '+f(r.refQ,5)+' = '+f(r.base,6)+' mmol';
    box.innerHTML=`<div class="nm-result"><span>${r.extra?'합산 수율':mode?'보정 분리수율':'NMR 수율'}</span>
      <strong id="nm-yield">${f(r.yield)}<small> %</small></strong><dl>${summary}</dl>
      ${r.warnings.map(w=>`<p class="nm-alert">${esc(w)}</p>`).join('')}
      <div class="nm-tools">${btn('결과 복사','copy')}${mode!==2?btn('분획에 담기','transfer'):''}${btn(edit?'수정 저장':'＋ 추가하기','add','','nm-primary')}</div></div>
      ${details}${info('계산 과정','<p>'+equation+'</p><p>'+f(r.n,6)+' / '+f(r.scale,4)+' × 100 = '+f(r.yield)+'%</p>')}`;
  }
  function filtered() {
    const q=query.trim().toLowerCase();
    const out=[];
    db.records.forEach((s,i)=>{
      if(filter&&filter!==s.project)return;
      if(q&&![s.code,s.product,s.project,s.date,s.note,...s.impurities.map(t=>t.name)].join(' ').toLowerCase().includes(q))return;
      out.push({s,i,r:M.calculate(s)});
    });
    if(sort)out.sort((a,b)=>sort*(b.r.yield-a.r.yield));
    return out;
  }
  const pageSize=12;
  function table(){
    const all=filtered(),size=all.length;
    const last=Math.max(0,Math.floor((size-1)/pageSize)*pageSize);
    if(offset<0||offset>last)offset=last;
    const lines=all.slice(offset,offset+pageSize).map(({s,r,i})=>`<tr>
      <td><b>${esc(s.code)}</b><small>${esc(s.project)}</small></td>
      <td>${esc(s.date)}<small>${M.methods[s.mode]}</small></td>
      <td title="${esc(s.note)}">${esc(s.product)||'—'}<small>${esc(s.note.slice(0,30))}</small></td>
      <td>${f(r.mg,3)}</td><td>${f(r.n,5)}</td><td>${f(r.purity)}</td>
      <td class="${r.warnings.length?'nm-alert':'nm-valid'}" title="${esc(r.warnings.join(' '))}">${f(r.yield)}%</td>
      <td>${f(r.conversion)}</td><td>${f(r.selectivity)}</td><td>${f(r.balance)}</td>
      <td><div class="nm-tools">${btn('수정','edit',i)}${btn('복제','clone',i)}${s.mode!==2&&r.purity!=null?btn('분획 +','transfer',i):''}${btn('삭제','remove',i,'nm-danger')}</div></td>
    </tr>`).join('');
    $n('#nm-history').innerHTML=`<div class="nm-scroll"><table><thead><tr>
      <th>실험번호 · 프로젝트</th><th>실험일 · 계산법</th><th>생성물 · 메모</th><th>mg</th><th>mmol</th><th>wt%</th>
      <th>수율</th><th>전환율 %</th><th>선택성 %</th><th>수지 %</th><th>관리</th></tr></thead>
      <tbody>${lines||'<tr><td colspan="11" class="nm-empty">'+(size||db.records.length?'조건에 맞는 기록이 없습니다.':'추가하기를 누르면 첫 번째 샘플이 여기에 표시됩니다.')+'</td></tr>'}</tbody></table></div>
      <div class="nm-footer">${size?offset+1:0}–${Math.min(size,offset+pageSize)} / ${size}건  ·  wt%는 별도 순수분 합산 전 기준
      ${size>pageSize?btn('이전','prev')+btn('다음','next'):''}</div>`;
  }
  function render(){
    const projects=[...new Set(db.records.map(s=>s.project))];
    if(!projects.includes(filter))filter='';
    root.innerHTML=`<div class="nm-line nm-toolbar"><div class="nm-tools">
      ${M.methods.map((label,i)=>btn(label,'mode',i,mode===i?'nm-on':'')).join('')}</div>
      <span id="nm-save" role="status"></span>
      <div class="nm-tools">${btn('화합물','choose')+btn('일괄 입력','batch')+btn('가져오기','import')+btn('계산식','guide')}</div></div>
      <input hidden type="file" id="nm-file" accept=".csv,.pld">
      <div id="nm-notice" role="status"></div>
      ${edit?'<div class="nm-alert">기존 행 수정 중 · '+esc(db.records[editing].code)+' '+btn('수정 취소','cancel')+'</div>':''}
      ${editor(row())}
      <section class="nm-card nm-records"><div class="nm-line">
      <h2>샘플 비교 · 실험 기록</h2><div class="nm-tools">
      <select id="nm-projects" aria-label="프로젝트 필터"><option value="">전체 프로젝트</option>
      ${projects.map(p=>`<option value="${esc(p)}" ${filter===p?'selected':''}>${esc(p)}</option>`).join('')}</select>
      <input type="search" id="nm-search" placeholder="번호, 날짜, 화합물, 메모" aria-label="실험 기록 검색" value="${esc(query)}">
      ${btn(['저장 순서','높은 수율순','낮은 수율순'][sort],'sort')+btn('조회 결과 CSV','export')}</div>
      </div><div id="nm-history"></div></section><dialog id="nm-dialog"></dialog>`;
    status();update();table();
  }
  function tell(msg) {
    const note=$n('#nm-notice');if(note)note.textContent=msg;
    toast(msg);
  }
  const resetFilter=()=>{sort=0;filter='';query='';offset=-1;};
  const top=()=>page.scrollIntoView({block:'start'});
  function add(){
    const s=structuredClone(row());
    s.code=s.code.trim();s.project=s.project.trim();
    const r=M.calculate(s);
    if(exists(s,editing)&&!confirm('같은 프로젝트에 이 실험번호가 있습니다. 그래도 저장할까요?'))return;
    const modifying=editing>=0;
    if(modifying){db.records[editing]=s;editing=-1;edit=null;}
    else {
      M.requireValue(db.records.length<2500,'실험 기록은 최대 2,500개입니다.');
      db.records.push(s);
      drafts[mode]=M.next(s,db.records,db.keep,db.serial);
      // Carry the project and identifier only into untouched forms.
      for(const d of drafts) {
        if(d.mode!==mode&&JSON.stringify(d)===JSON.stringify(M.fresh(d.mode))){
          d.project=s.project;d.code=drafts[mode].code;d.scale=s.scale;
        }
      }
    }
    resetFilter();render();changed();top();
    tell(s.code+'  ·  '+f(r.yield)+'%  ·  '+(modifying?'수정 완료':'비교표에 추가됨'));
    if(!modifying) $n(mode===2?'#nm-cuts-0-mass':'#nm-mass').focus({preventScroll:true});
  }
  function dialog(title,body){
    const d=$n('#nm-dialog');
    d.innerHTML=`<div class="nm-line"><h2>${esc(title)}</h2>${btn('닫기','close')}</div>${body}<p class="nm-alert" id="nm-dialog-error" role="alert"></p>`;
    if(!d.open)d.showModal();
  }
  function guide(){
    dialog('계산식과 사용 기준',`<div class="nm-help">
      <h3>정량과 피크 보정</h3>
      <p>q = (관측 적분 − 겹친 신호의 기여 적분) / 수소 수. 동일 스펙트럼에서 같은 정규화 기준을 사용하세요. 과량 차감은 허용되지 않습니다.</p>
      <p>1,3,5-TMB는 1,3,5-trimethoxybenzene입니다. 방향족은 3H, 메톡시는 9H입니다. 표준 순도 기본값은 100%이며 실제 순도와 적분에 맞게 수정하세요.</p>
      <p>표준 mmol = 표준 mg × (순도 / 100) / MW<br>생성물 mmol = 표준 mmol × q생성물 / q표준</p>
      <p>첫 선택 피크 또는 선택한 q의 산술평균을 씁니다. 피크별 수율은 별도 순수분 합산 전 기준입니다. 최대·최소 수율 차이가 허용 편차를 넘으면 경고합니다. 불확실한 NH 신호는 선택을 해제하세요.</p>
      <h3>혼합물과 분획</h3>
      <p>성분 i의 mmol = 혼합물 mg × qᵢ / Σ(qⱼ × MWⱼ)<br>mg = mmol × MW (g/mol). 순도(wt%) = 100 × 생성물 mg / 시료 mg. 몰분율(mol%) = 100 × qᵢ / Σqⱼ.</p>
      <p>미확인 성분이나 잔류 용매가 있으면 오차가 생깁니다. 같은 성분의 피크를 두 불순물로 넣지 마세요. 시료 질량에 표준과 별도 순수분을 포함하지 마세요.</p>
      <p>분획의 생성물 mg = Σ(질량 × wt% / 100). 분획에 담기는 합산 전 시료만 복사합니다. 순수분은 한 번만 더하세요. 원본을 고치면 기존 분획을 지우고 다시 담으세요.</p>
      <h3>반응 전체 기준 · SM과 생성물 1 대 1</h3>
      <p>총수율 = 100 × (시료 내 생성물 mmol + 별도 순수분 mg / MW) / 초기 SM mmol<br>
      전환율 = 100 × 소모된 SM / 초기 SM<br>선택성 = 100 × 총 생성물 / 소모된 SM<br>
      물질수지 = 100 × (잔류 SM + 총 생성물 + 기타 부산물의 SM 환산량) / 초기 SM</p>
      <p>물질수지는 기질 몰수 기준입니다. 불순물은 자동 합산되지 않습니다. 잔류 SM과 생성물은 같은 반응 전체 기준으로 맞추세요. 시료 일부에만 내부표준을 넣은 경우 자동으로 전체량으로 환산되지 않습니다.</p>
      <h3>저장 및 이전</h3><p>추가하기 또는 Ctrl + Enter로 기록을 확정합니다. 입력 중인 값은 탭 전환 시 유지됩니다. 기록과 화합물은 Nova 설정 폴더의 nmr-v1.json에 보관됩니다.</p>
      <p>가져오기에서 PeakLab CSV 또는 %LOCALAPPDATA%\PeakLab\PeakLab-v1.pld를 선택하세요. PLD는 저장된 실험과 화합물만 가져옵니다. 조회 결과 CSV는 현재 검색된 전체 행을 포함합니다.</p>
      </div>`);
  }
  function batchDialog(){
    const mix=mode===1;
    dialog('엑셀 일괄 입력',`<p>${esc(row().project)} · ${M.methods[mode]} · ${esc(row().scale)} mmol</p>
      <p>제목 행을 제외하고 아래 순서로 복사하세요. 한 행이라도 오류가 있으면 전체 추가를 보류합니다.</p>
      <p class="nm-valid">${mix?'실험번호 / 혼합물 mg / 생성물 적분 / H / 생성물 MW / 불순물 MW / 적분 / H':
      '실험번호 / 표준 mg / 생성물 적분 / H / 표준 적분 / 표준 H / 스케일 / 생성물 MW / 순수분 mg / 생성물 차감 / 표준 차감'}</p>
      <p>${mix?'불순물마다 MW, 적분, H 세 열을 오른쪽에 추가하세요.':'첫 세 열은 필수입니다. H, 표준 적분, 스케일, MW 생략 시 입력 중인 공통값을 씁니다. 순수분과 차감은 기본 0입니다.'}</p>
      <textarea id="nm-paste" aria-label="엑셀 붙여넣기" placeholder="Ctrl + V" rows="9"></textarea>
      ${btn('표 아래에 추가','paste','','nm-primary')}`);
    $n('#nm-paste').focus();
  }
  function chemList(){
    const q=searchChem.toLowerCase();
    $n('#nm-chem-list').innerHTML=db.compounds.map((c,i)=>c.name.toLowerCase().includes(q)?
      `<div class="nm-line"><b>${esc(c.name)}</b><span>${esc(c.mw)} g/mol · ${esc(c.h)} H</span><div class="nm-tools">
       ${chemTo?btn('선택','applyChem',i,'nm-on'):''}${btn('수정','editChem',i)}${btn('삭제','delChem',i,'nm-danger')}</div></div>`:'').join('')||'<p>검색 결과가 없습니다.</p>';
  }
  function chemDialog(){
    const c=db.compounds[chemIndex]||{};
    dialog('화합물 라이브러리',`<div class="nm-chem">
      <label>화합물명<input id="nm-cname" value="${esc(c.name)}" maxlength="100"></label>
      <label>MW (g/mol)<input id="nm-cmw" value="${esc(c.mw)}" maxlength="31"></label>
      <label>기준 수소 수<input id="nm-ch" value="${esc(c.h)}" maxlength="8"></label>
      ${btn(chemIndex<0?'물질 등록':'수정 저장','saveChem','','nm-primary')}
      ${chemIndex>=0?btn('취소','editChem',-1):''}</div>
      <p>생성물은 첫 피크에 H를 적용합니다. 내부표준은 적분도 H와 같은 값으로 바뀝니다.</p>
      <input id="nm-csearch" type="search" aria-label="물질 검색" placeholder="물질명 검색" value="${esc(searchChem)}"><div id="nm-chem-list"></div>`);
    chemList();
  }
  function append(records,compounds=[]) {
    const list=[...db.compounds];
    for(const c of compounds) if(!list.some(x=>x.name===c.name&&+x.mw===+c.mw&&+x.h===+c.h)) list.push(c);
    const added=list.length-db.compounds.length;
    M.requireValue(db.records.length+records.length<=2500&&list.length<=800,'실험 2,500개 또는 화합물 800개 한도를 넘습니다.');
    M.requireValue(added||records.length,'새로 가져올 데이터가 없습니다.');
    const seen=new Set(db.records.map(s=>JSON.stringify([s.project,s.code])));
    let repeated=0;
    for(const s of records){
      const key=JSON.stringify([s.project,s.code]);if(seen.has(key))repeated++;
      seen.add(key);
    }
    if(!confirm('실험 '+records.length+'건, 화합물 '+added+'개를 추가할까요?'+(repeated?'\n같은 프로젝트·실험번호 '+repeated+'건도 별도 행으로 추가됩니다.':'')))return;
    db.records.push(...records);db.compounds=list;
    resetFilter();render();changed();
    $n('.nm-records').scrollIntoView({block:'start'});
    tell('실험 '+records.length+'건과 화합물 '+added+'개를 추가했습니다.');
  }
  function action(cmd,arg) {
    const s=row(),i=Number(arg), rec=db?.records[i];
    const need=(ok,msg)=>M.requireValue(ok,msg);
    const noEdit=()=>need(!edit,'수정 중인 행을 먼저 저장하거나 취소하세요.');
    const refresh=()=>{render();top();};
    const more=(list,max,item,key)=>{
      need(list.length<max,'최대 '+max+'개까지 추가할 수 있습니다.');list.push(item);render();$n('#'+id(key)).focus();
    };
    switch(cmd) {
      case 'reload':
        if(!db||confirm('저장되지 않은 변경을 버리고 다시 불러올까요?'))load();
        return;
      case 'retry':save();return;
      case 'mode':if(i===mode)return;noEdit();mode=i;render();return;
      case 'close':$n('dialog').close();return;
      case 'guide':guide();return;
      case 'batch':noEdit();need(mode!==2,'내부표준법 또는 혼합물 적분비 탭에서 사용하세요.');batchDialog();return;
      case 'paste':append(F.rows($n('#nm-paste').value,s,true));return;
      case 'import':noEdit();$n('#nm-file').click();return;
      case 'export':{
        const out=filtered().map(v=>v.s);
        need(out.length,'내보낼 기록이 없습니다.');
        download('Nova-NMR-'+M.today()+'.csv',F.csv(out),'text/csv;charset=utf-8');return;
      }
      case 'average':s.average=!!i;break;
      case 'sm':s.smMode=arg;break;
      case 'addPeak':more(s.peaks,16,M.peak(),'peaks.'+s.peaks.length+'.area');return;
      case 'addImp':more(s.impurities,48,M.impurity(),'impurities.'+s.impurities.length+'.name');return;
      case 'addCut':more(s.cuts,80,M.fraction(s.cuts.length),'cuts.'+s.cuts.length+'.mass');return;
      case 'delPeak':if(s.peaks.length>1)s.peaks.splice(i,1);break;
      case 'delImp':if(s.impurities.length>1)s.impurities.splice(i,1);break;
      case 'delCut':if(s.cuts.length>1)s.cuts.splice(i,1);break;
      case 'cancel':edit=null;editing=-1;refresh();return;
      case 'clear':if(confirm('이 계산법의 현재 입력만 초기화할까요?')){drafts[mode]=M.fresh(mode,s.project,s.code);refresh();}return;
      case 'add':add();return;
      case 'copy':{
        const r=M.calculate(s);
        copyText([s.project,s.code,M.methods[mode],s.scale+' mmol','수율 '+f(r.yield)+'%',f(r.n,5)+' mmol',r.mg==null?'':f(r.mg,3)+' mg',
          r.purity==null?'':'순도 '+f(r.purity)+' wt%',r.conversion==null?'':'전환율 '+f(r.conversion)+'%',
          r.selectivity==null?'':'선택성 '+f(r.selectivity)+'%',r.balance==null?'':'물질수지 '+f(r.balance)+'%',...r.warnings].filter(Boolean).join('  ·  '));return;
      }
      case 'transfer':{
        need(!edit||edit.mode!==2,'분획 수정을 먼저 완료하세요.');
        const source=arg===''?s:rec;
        drafts[2]=M.transfer(source,drafts[2]);tell(source.code+' 분획을 담았습니다. 별도 순수분은 제외됩니다.');return;
      }
      case 'edit':noEdit();editing=i;mode=rec.mode;edit=structuredClone(rec);refresh();return;
      case 'clone':{
        noEdit();if(!confirm('해당 계산법의 입력란에 이 기록을 복사할까요?'))return;
        mode=rec.mode;drafts[mode]={...structuredClone(rec),date:M.today(),code:M.nextCode(rec.project,rec.code,db.records)};
        refresh();return;
      }
      case 'remove':noEdit();if(!confirm(rec.code+' 기록을 삭제할까요?'))return;db.records.splice(i,1);render();changed();return;
      case 'sort':sort=sort===0?1:sort===1?-1:0;offset=0;render();return;
      case 'prev':offset=Math.max(0,offset-pageSize);table();return;
      case 'next':if(offset+pageSize<filtered().length)offset+=pageSize;table();return;
      case 'choose':chemTo=arg;chemIndex=-1;searchChem='';chemDialog();return;
      case 'editChem':chemIndex=i;chemDialog();return;
      case 'delChem':
        if(!confirm('물질을 삭제할까요? 기존 기록의 값은 유지됩니다.'))return;
        db.compounds.splice(i,1);chemIndex=-1;changed();chemDialog();return;
      case 'saveChem':{
        const entry={name:$n('#nm-cname').value.trim(),mw:$n('#nm-cmw').value.trim(),h:$n('#nm-ch').value.trim()};
        need(entry.name,'화합물명을 입력하세요.');
        M.read(entry.mw,'','MW');M.read(entry.h,'','H','h');
        need(chemIndex>=0||db.compounds.length<800,'최대 800개입니다.');
        db.compounds[chemIndex<0?db.compounds.length:chemIndex]=entry;
        chemIndex=-1;searchChem='';changed();chemDialog();return;
      }
      case 'applyChem':{
        const c=db.compounds[i];
        if(chemTo==='product'){s.product=c.name;s.mw=c.mw;s.peaks[0].h=c.h;}
        else {Object.assign(access(s,chemTo),c);if(chemTo==='standard')s.standard.area=c.h;}
        break;
      }
    }
    render();
  }
  function report(e){
    const msg=e.message||String(e);
    if($n('dialog')?.open) $n('#nm-dialog-error').textContent=msg;
    else {tell(msg);if(e.field)$n('#'+id(e.field))?.focus();}
  }
  root.addEventListener('click',e=>{
    const b=e.target.closest('[data-act]');if(!b)return;
    try{action(b.dataset.act,b.dataset.arg);}catch(err){report(err);}
  });
  root.addEventListener('submit',e=>e.preventDefault());
  root.addEventListener('keydown',e=>{
    if(e.ctrlKey&&e.key==='Enter'&&!e.isComposing){
      e.preventDefault();if(e.repeat)return;
      try{if(e.target.id==='nm-paste')action('paste','');else if(!$n('dialog').open)add();}catch(err){report(err);}
    }
  });
  root.addEventListener('input',e=>{
    const t=e.target,key=t.dataset.key;
    if(t.id==='nm-csearch'){searchChem=t.value;chemList();return;}
    if(t.id==='nm-search'){query=t.value;offset=0;table();return;}
    if(t.id==='nm-projects'){filter=t.value;offset=0;table();return;}
    if(!key)return;
    if(key==='keep'||key==='serial'){db[key]=t.checked;changed();return;}
    const path=key.split('.'),field=path.pop(),dest=path.length?access(row(),path.join('.')):row();
    dest[field]=field==='off'?!t.checked:t.value;
    $n('#nm-notice').textContent='';
    update();
  });
  root.addEventListener('change',async e=>{
    if(e.target.id!=='nm-file')return;
    const file=e.target.files[0];e.target.value='';if(!file)return;
    try {
      const base=row(),isBook=/\.pld$/i.test(file.name);
      M.requireValue(file.size<=(isBook?70:24)*1024*1024,'파일 크기를 확인하세요.');
      const bundle=isBook?F.book(await file.arrayBuffer()):{records:F.rows(await file.text(),base)};
      M.requireValue(!edit,'기록 수정 후 다시 가져오세요.');
      append(bundle.records,bundle.compounds);
    } catch(err) {report(err);}
  });
})(novaNMR,novaNMRFiles);
