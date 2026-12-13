// Exchange inputs, never trust data previously calculated in a spreadsheet.
const novaNMRFiles = (M => {
  'use strict';
  const {methods,calculate,fresh,requireValue:check}=M;
  const fixed=['PeakLab Desktop 1','실험번호','프로젝트','날짜','계산법','생성물','반응 스케일 (mmol)','생성물 MW',
    '표준 또는 혼합물 mg','시료 mg','별도 순수 mg','표준 이름','표준 MW','표준 순도 %','표준 I','표준 H','표준 차감',
    '피크 평균 사용','허용 편차 %p','SM 방식','SM 직접 mmol','SM 적분','SM H','SM 차감','부산물 SM 환산 mmol','메모',
    '합산 전 mg','합산 전 mmol','합산 전 수율 %','순도 wt%','생성물 mol%','총 생성물 mg','총 생성물 mmol','수율 %',
    '피크 편차 %p','잔류 SM mmol','전환율 %','선택성 %','물질수지 %','주의','피크 수','불순물 수','분획 수','피크 열','불순물 열','분획 열'];
  const groups=['peaks','impurities','cuts'], limits=[16,48,80], widths=[5,9,4];
  function header(lengths) {
    const h=fixed.slice();
    const cols=[['적분','H','차감','제외','수율 %'],['이름','MW','I','H','차감','mg','mmol','wt%','mol%'],['이름','mg','순도 %','생성물 mg']];
    lengths.forEach((n,k)=>{
      for(let i=1;i<=n;i++) for(const label of cols[k]) h.push(['P','불순물 ','분획 '][k]+i+' '+label);
    });
    return h;
  }
  function cell(x) {
    let s=String(x??'');
    if(typeof x==='string'&&/^[\s\u0000-\u001f]*[=+@\-＝＋－＠]/.test(s)) s="'"+s;
    return '"'+s.replaceAll('"','""')+'"';
  }
  function csv(rows) {
    const lengths=groups.map(key=>rows.reduce((m,s)=>Math.max(m,s[key].length),1));
    const lines=[header(lengths)];
    for(const s of rows) {
      const r=calculate(s), b=s.standard;
      const row=[1,s.code,s.project,s.date,methods[s.mode],s.product,s.scale,s.mw,s.mass,s.sample,s.extra,
        b.name,b.mw,b.purity,b.area,b.h,b.sub,+s.average,s.threshold,s.smMode,s.residual,s.sm.area,s.sm.h,s.sm.sub,s.side,s.note,
        r.baseMg,r.base,r.baseYield,r.purity,r.mol,r.mg,r.n,r.yield,r.delta,r.residual,r.conversion,r.selectivity,r.balance,
        r.warnings.join(' '),...groups.map(key=>s[key].length),...lengths];
      lengths.forEach((n,k)=>{
        for(let i=0;i<n;i++) {
          const p=s[groups[k]][i],c=r.parts[i];
          if(!p||[s.mode===2,s.mode!==1,s.mode!==2][k]) row.push(...Array(widths[k]).fill(''));
          else if(k===0) row.push(p.area,p.h,p.sub,+p.off,r.signals.find(t=>t.index===i)?.yield);
          else if(k===1) row.push(p.name,p.mw,p.area,p.h,p.sub,c.mg,c.n,c.wt,c.mol);
          else row.push(p.name,p.mass,p.purity,c.mg);
        }
      });
      lines.push(row);
    }
    return '\uFEFF'+lines.map(row=>row.map(cell).join(',')).join('\r\n')+'\r\n';
  }
  function parse(text,sep=',') {
    const lines=[]; let row=[],v='',quote=false,end=false;
    text=text.replace(/^\uFEFF/,'').replace(/\r\n?/g,'\n')+'\n';
    for(let i=0;i<text.length;i++) {
      const c=text[i];
      if(quote) {
        if(c!=='"') v+=c;
        else if(text[i+1]==='"') {v+='"';i++;}
        else {quote=false; end=true;}
      } else if(c===sep||c==='\n') {
        row.push(v.replace(/^'(?=[\s\u0000-\u001f]*[=+@\-＝＋－＠])/,''));
        v='';end=false;
        check(row.length<=1000,'열 개수를 확인하세요.');
        if(c==='\n'){
          if(row.some(x=>x.trim())) lines.push(row);
          row=[];
          check(lines.length<=2501,'파일당 최대 2,500개 기록을 가져올 수 있습니다.');
        }
      } else if(c==='"'&&!v&&!end) quote=true;
      else {check(!end,'따옴표를 확인하세요.'); v+=c;}
    }
    check(!quote,'닫히지 않은 따옴표가 있습니다.');
    return lines;
  }
  function count(x,max) {
    check(/^\d+$/.test(x)&&+x>=1&&+x<=max,'입력 행 수를 확인하세요.');
    return Number(x);
  }
  function desktop(c,h) {
    const s=fresh(methods.indexOf(c[4]),c[2],c[1]);
    const n=limits.map((m,i)=>count(c[40+i],m));
    const size=limits.map((m,i)=>count(c[43+i],m));
    check(c[0]==='1'&&n.every((x,i)=>x<=size[i])&&header(size).join('\t')===h.join('\t'),'PeakLab CSV의 열과 순서를 확인하세요.');
    check(['0','1'].includes(c[17]),'피크 평균 설정이 잘못되었습니다.');
    Object.assign(s,{date:c[3],product:c[5],scale:c[6],mw:c[7],mass:c[8],sample:c[9],extra:c[10],
      standard:{name:c[11],mw:c[12],purity:c[13],area:c[14],h:c[15],sub:c[16]},
      average:c[17]==='1',threshold:c[18],smMode:c[19],residual:c[20],sm:{area:c[21],h:c[22],sub:c[23]},side:c[24],note:c[25]});
    let j=46;
    if(s.mode!==2) s.peaks=Array.from({length:n[0]},(_,i)=>{
      const [area,h,sub,off]=c.slice(j+5*i,j+5*i+4);
      check(off==='0'||off==='1','피크 제외 설정을 확인하세요.');
      return {area,h,sub,off:off==='1'};
    });
    j+=size[0]*5;
    if(s.mode===1) s.impurities=Array.from({length:n[1]},(_,i)=>{
      const [name,mw,area,h,sub]=c.slice(j+9*i,j+9*i+5);return {name,mw,area,h,sub};
    });
    j+=size[1]*9;
    if(s.mode===2) s.cuts=Array.from({length:n[2]},(_,i)=>{
      const [name,mass,purity]=c.slice(j+4*i,j+4*i+3);return {name,mass,purity};
    });
    return s;
  }
  function legacy(c,project) {
    const s=fresh(methods.indexOf(c[1]),project,c[0]);
    check(c.length>=36&&[0,1].includes(s.mode),'이전 CSV 형식을 확인하세요.');
    Object.assign(s,{date:'',scale:c[3],mass:s.mode?c[10]:c[4],mw:c[11],extra:c[31],note:c[2],
      peaks:[{area:c[12],h:c[13],sub:c[18],off:false}]});
    if(!s.mode) {
      Object.assign(s.standard,{mw:c[5],area:c[6],h:c[7],purity:c[8],sub:c[19]});
      s.sample=c[9];
    } else {
      const n=c.length===36?1:count(c[36],48);
      s.impurities=[{name:c[37]||'',mw:c[14],area:c[15],h:c[16],sub:c[19]}];
      for(let i=1;i<n;i++) {
        const j=42+10*(i-1);
        check(c.length>=j+10,'불순물 열이 누락되었습니다.');
        const [name,mw,area,h,sub]=c.slice(j,j+5);s.impurities.push({name,mw,area,h,sub});
      }
    }
    return s;
  }
  function batch(c,base) {
    const s=fresh(base.mode,base.project,c[0]);
    check(!s.mode?c.length>=3&&c.length<=11:c.length>=8&&(c.length-5)%3===0,'붙여넣은 열 개수를 확인하세요.');
    s.mw=base.mw;s.product=base.product;s.scale=base.scale;s.mass=c[1];
    s.peaks=[{area:c[2],h:c[3]||base.peaks[0].h,sub:'',off:false}];
    if(!s.mode) {
      s.standard={...base.standard,area:c[4]||base.standard.area,h:c[5]||base.standard.h,sub:c[10]||''};
      s.scale=c[6]||s.scale; s.mw=c[7]||s.mw; s.extra=c[8]||''; s.peaks[0].sub=c[9]||'';
    } else {
      s.mw=c[4];s.impurities=[];
      for(let j=5;j<c.length;j+=3){
        const [mw,area,h]=c.slice(j,j+3);
        if(mw||area||h) s.impurities.push({name:'',mw,area,h,sub:''});
      }
    }
    return s;
  }
  function rows(text,base,tsv=false) {
    const data=parse(text,tsv?'\t':','),h=tsv?null:data.shift();
    check(data.length,'가져올 행이 없습니다.');
    if(!tsv) check(h[0]===fixed[0]||(h[0]==='샘플명'&&h[1]==='계산법'&&h[11]==='생성물 MW (g/mol)'&&h[31]==='별도 순수 생성물 (mg)'),'PeakLab 또는 Nova CSV를 선택하세요.');
    return data.map((c,i)=>{
      try {
        if(!tsv) check(c.length===h.length,'열 개수를 확인하세요.');
        const s=tsv?batch(c,base):h[0]===fixed[0]?desktop(c,h):legacy(c,base.project);
        calculate(s);return s;
      } catch(e) {throw Error((i+(tsv?1:2))+'행 · '+e.message);}
    });
  }

  // Read only explicitly selected, checksummed PeakLab 1.0 little-endian Book files.
  // Offsets and strides match PeakLab's Book, Row, Peak, Imp and Cut structures.
  function book(buffer) {
    const bytes=new Uint8Array(buffer), view=new DataView(buffer);
    const u=i=>view.getUint32(i,true), invalid='PeakLab 1.0 데이터 형식 또는 체크섬이 올바르지 않습니다.';
    check(bytes.length>=217452&&u(0)===0x32424c50&&u(4)===217436&&u(8)===27672,invalid);
    const n=u(16),nc=u(20);
    check(n<=2500&&nc<=800&&bytes.length===16+u(4)+n*u(8),invalid);
    let hash=2166136261;
    for(let i=16;i<bytes.length;i++) hash=Math.imul(hash^bytes[i],16777619)>>>0;
    check(hash===u(12),invalid);
    const decoder=new TextDecoder('utf-8',{fatal:true});
    function str(start,width=32) {
      const slot=bytes.subarray(start,start+width),end=slot.indexOf(0);
      check(end>=0,invalid);
      return decoder.decode(slot.subarray(0,end));
    }
    function signal(t) {
      check(u(t+96)<2,invalid);
      return {area:str(t),h:str(t+32),sub:str(t+64),off:!!u(t+96)};
    }
    const compounds=Array.from({length:nc},(_,i)=>{
      const t=36+3*u(8)+168*i;
      const c={name:str(t,104),mw:str(t+104),h:str(t+136)};
      M.read(c.mw,'','MW');M.read(c.h,'','H','h');check(c.name,invalid);return c;
    });
    const records=Array.from({length:n},(_,i)=>{
      const t=16+u(4)+i*u(8);
      const s=fresh(u(t),str(t+128,104),str(t+24,104));
      const np=count(u(t+4),16),ni=count(u(t+8),48),nf=count(u(t+12),80);
      Object.assign(s,{average:!!u(t+16),smMode:String(u(t+20)),product:str(t+232,104),date:str(t+440,24),note:str(t+464,320),
        scale:str(t+784),mass:str(t+816),mw:str(t+848),extra:str(t+880),threshold:str(t+912),
        standard:{...signal(t+1104),name:str(t+336,104),mw:str(t+944),purity:str(t+976)},
        sample:str(t+1008),residual:str(t+1040),side:str(t+1072),sm:signal(t+1204)});
      s.peaks=Array.from({length:np},(_,k)=>signal(t+1304+k*100));
      s.impurities=Array.from({length:ni},(_,k)=>{
        const p=t+2904+236*k;return {name:str(p,104),mw:str(p+104),...signal(p+136)};
      });
      s.cuts=Array.from({length:nf},(_,k)=>{
        const p=t+14232+168*k;return {name:str(p,104),mass:str(p+104),purity:str(p+136)};
      });
      calculate(s);return s;
    });
    return {records,compounds};
  }
  return {csv,rows,book};
})(typeof module!=='undefined'&&module.exports?require('./nmr-model.js'):novaNMR);
if(typeof module!=='undefined'&&module.exports) module.exports=novaNMRFiles;
