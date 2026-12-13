// NMR quantitation in mg, mmol and g/mol. No DOM, ORCA job or network dependency.
const novaNMR = (() => {
  'use strict';
  const methods = ['내부표준법', '혼합물 적분비', '분획 합산'];
  const today = () => {
    const d = new Date();
    return new Date(d.getTime()-60000*d.getTimezoneOffset()).toISOString().slice(0,10);
  };
  const peak = (h='') => ({area:'', h, sub:'', off:false});
  const impurity = () => ({...peak(), name:'', mw:''});
  const fraction = i => ({name:'F'+(i+1), mass:'', purity:''});
  const fresh = (mode=0,project='Project 01',code='Sample-001') => ({
    mode,project,code,date:today(),product:'',note:'',scale:'0.2',mw:'',mass:'',sample:'',extra:'',
    standard:{...peak('3'),area:'3.00',name:'1,3,5-TMB',mw:'168.19',purity:'100'},
    peaks:[peak('2')],impurities:[{...impurity(),h:'3'}],cuts:[fraction(0)],
    average:false,threshold:'5',smMode:'0',residual:'',side:'',sm:peak()
  });
  const blank = s => s==null || String(s).trim()==='';
  function requireValue(test, message, field) {
    if (!test) throw Object.assign(new Error(message),{field});
  }
  function read(value,key,label,kind='positive') {
    const s=String(value??'').trim();
    if(!s && kind==='optional') return 0;
    requireValue(s,label+'을(를) 입력하세요.',key);
    const n=Number(s);
    requireValue(/^\+?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?$/i.test(s) && n<=1e12 &&
      (n>=1e-12 || (n===0&&!/[1-9]/.test(s.split(/e/i)[0]))),label+'의 숫자 범위를 확인하세요.',key);
    if(kind==='h') requireValue(Number.isInteger(n)&&n>=1&&n<=100000,label+'는 양의 정수여야 합니다.',key);
    if(kind==='positive'||kind==='pct') requireValue(n>0,label+'은(는) 0보다 커야 합니다.',key);
    if(kind==='pct'||kind==='wt') requireValue(n<=100,label+'은(는) 100% 이하여야 합니다.',key);
    return n;
  }
  function normalized(p,path,label) {
    const n=read(p.area,path+'.area',label+' 적분','zero');
    const h=read(p.h,path+'.h',label+' 수소 수','h');
    const sub=read(p.sub,path+'.sub',label+' 차감량','optional');
    requireValue(sub<=n,label+' 차감량이 관측 적분을 넘습니다.',path+'.sub');
    return (n-sub)/h;
  }
  function calculate(s) {
    const mix=s.mode===1, cuts=s.mode===2, warnings=[];
    requireValue([0,1,2].includes(s.mode),'계산법을 확인하세요.');
    requireValue(!blank(s.project),'프로젝트를 입력하세요.','project');
    requireValue(!blank(s.code),'실험번호를 입력하세요.','code');
    if(s.date) requireValue(/^\d{4}-\d{2}-\d{2}$/.test(s.date)&&Number.isFinite(Date.parse(s.date))&&
      new Date(s.date).toISOString().slice(0,10)===s.date,'실험일을 확인하세요.','date');
    const scale=read(s.scale,'scale','스케일'), extra=read(s.extra,'extra','별도 순수분','optional');
    const mw=(!s.mode&&!extra&&blank(s.sample)&&blank(s.mw))?null:read(s.mw,'mw','생성물 MW');
    const r={warnings,scale,extra,mw,bulk:null,standard:null,purity:null,mol:null,parts:[],signals:[],
      delta:null,residual:null,conversion:null,selectivity:null,balance:null};
    if(cuts) {
      requireValue(s.cuts.length>=1&&s.cuts.length<=80,'분획은 1~80개까지 가능합니다.');
      r.bulk=0;
      r.parts=s.cuts.map((c,i)=>{
        const key='cuts.'+i, title='분획 '+(i+1);
        const mass=read(c.mass,key+'.mass',title+' 질량'), wt=read(c.purity,key+'.purity',title+' 순도','wt');
        r.bulk+=mass;
        return {name:c.name||title,mass,n:mass*wt/100/mw,mg:mass*wt/100,wt};
      });
      r.base=r.parts.reduce((a,c)=>a+c.mg,0)/mw;
    } else {
      const mass=read(s.mass,'mass',mix?'혼합물 질량':'내부표준 질량');
      let factor,weight=0,sumQ=0;
      if(mix) {
        requireValue(s.impurities.length>=1&&s.impurities.length<=48,'불순물은 1~48종까지 가능합니다.');
        r.bulk=mass;
        r.parts=s.impurities.map((c,i)=>{
          const key='impurities.'+i, title='불순물 '+(i+1);
          const w=read(c.mw,key+'.mw',title+' MW'),q=normalized(c,key,title);
          weight+=q*w; sumQ+=q;
          return {name:c.name||title,mw:w,q};
        });
      } else {
        const ref=s.standard;
        const w=read(ref.mw,'standard.mw','표준 MW'), purity=read(ref.purity,'standard.purity','표준 순도','pct');
        r.refQ=normalized(ref,'standard','표준');
        requireValue(r.refQ>0,'차감 후 표준 적분은 양수여야 합니다.','standard.area');
        r.standard=mass*purity/100/w;
        factor=r.standard/r.refQ;
        if(!blank(s.sample)) r.bulk=read(s.sample,'sample','표준 제외 시료 질량');
      }
      const moles=q=>{
        if(!mix) return factor*q;
        requireValue(weight+mw*q>0,'모든 성분의 보정 적분이 0입니다.');
        return mass*q/(weight+mw*q);
      };
      requireValue(s.peaks.length>=1&&s.peaks.length<=16,'생성물 피크는 1~16개까지 가능합니다.');
      s.peaks.forEach((p,i)=>{
        if(p.off) return;
        const q=normalized(p,'peaks.'+i,'P'+(i+1));
        r.signals.push({index:i,q,yield:100*moles(q)/scale});
      });
      requireValue(r.signals.length,'사용할 생성물 피크를 선택하세요.');
      r.q=s.average?r.signals.reduce((a,p)=>a+p.q,0)/r.signals.length:r.signals[0].q;
      const ys=r.signals.map(p=>p.yield);
      r.delta=Math.max(...ys)-Math.min(...ys);
      if(s.peaks.length>1&&r.delta>read(s.threshold,'threshold','피크 편차 기준','zero')+1e-9)
        warnings.push('피크별 수율 차이가 기준을 넘습니다. 중첩과 배정을 확인하세요.');
      r.base=moles(r.q);
      if(mix) {
        r.weight=weight+r.q*mw;
        r.mol=100*r.q/(sumQ+r.q);
        for(const c of r.parts) {
          c.n=c.q*mass/r.weight;
          c.mg=c.n*c.mw;
          c.wt=100*c.mg/mass;
          c.mol=100*c.q/(sumQ+r.q);
        }
      } else if(s.smMode==='2') r.residual=factor*normalized(s.sm,'sm','잔류 SM');
    }
    r.baseMg=mw===null?null:r.base*mw;
    if(r.bulk!==null) r.purity=100*r.baseMg/r.bulk;
    r.baseYield=100*r.base/scale;
    r.mg=mw===null?null:r.baseMg+extra;
    r.n=r.base+(extra?extra/mw:0);
    r.yield=100*r.n/scale;
    if(r.yield>100.0000001) warnings.push('수율 100% 초과');
    if(r.purity>100.0000001) warnings.push('순도 100% 초과');
    requireValue(['0','1','2'].includes(s.smMode)&&(!s.mode||s.smMode!=='2'),'잔류 SM 정량 방식을 확인하세요.');
    if(s.smMode!=='0') {
      if(s.smMode==='1') r.residual=read(s.residual,'residual','잔류 SM','zero');
      const side=read(s.side,'side','부산물 SM 환산량','optional');
      requireValue(r.residual<=scale*(1+1e-10),'잔류 SM이 초기량을 초과합니다.',s.smMode==='1'?'residual':'sm.area');
      const used=scale-r.residual<1e-10*scale?0:scale-r.residual;
      r.conversion=100*used/scale;
      if(used) r.selectivity=100*r.n/used;
      else warnings.push('전환율 0%에서는 선택성이 정의되지 않습니다.');
      r.balance=100*(r.n+r.residual+side)/scale;
      if(r.selectivity>100.0000001||r.balance>100.0000001) warnings.push('선택성 또는 물질수지가 100%를 넘습니다.');
    }
    return r;
  }
  function nextCode(project,code,rows) {
    const taken=new Set(rows.filter(x=>x.project===project).map(x=>x.code));
    let value=code.trim();
    do {
      value=/\d+$/.test(value)?value.replace(/\d+$/,n=>String(BigInt(n)+1n).padStart(n.length,'0')):value+'-01';
    } while(taken.has(value));
    return value;
  }
  function next(s,rows,keep,serial) {
    const out=fresh(s.mode,s.project,serial?nextCode(s.project,s.code,rows):s.code);
    if(keep) {
      for (const k of ['scale','mw','product','average','threshold']) out[k]=s[k];
      out.standard={...s.standard,sub:''};
      out.peaks=s.peaks.map(p=>({...peak(p.h),off:p.off}));
      out.impurities=s.impurities.map(c=>({...impurity(),name:c.name,h:c.h,mw:c.mw}));
    }
    return out;
  }
  function transfer(s,target) {
    const r=calculate(s);
    requireValue(!s.mode||s.mode===1,'합산된 분획을 다시 더할 수 없습니다.');
    requireValue(r.bulk&&r.purity!=null&&r.purity<=100.0000001,'시료 질량과 생성물 MW, 순도를 확인하세요.');
    const d=structuredClone(target);
    const first=d.cuts.length===1&&blank(d.cuts[0].mass)&&blank(d.cuts[0].purity);
    if(first) Object.assign(d,{project:s.project,product:s.product,mw:s.mw,scale:s.scale,code:s.code+'-total',cuts:[]});
    requireValue(d.project===s.project&&Number(d.mw)===r.mw&&Number(d.scale)===r.scale&&
      (!s.product||!d.product||s.product===d.product),'프로젝트, 생성물, MW와 반응 스케일이 일치해야 합니다.');
    requireValue(!d.cuts.some(x=>x.name===s.code),'이미 담은 실험번호입니다.');
    requireValue(d.cuts.length<80,'분획은 최대 80개입니다.');
    d.cuts.push({name:s.code,mass:String(r.bulk),purity:String(Math.min(100,r.purity))});
    return d;
  }
  return {methods,today,fresh,peak,impurity,fraction,read,calculate,nextCode,next,transfer,requireValue};
})();
if(typeof module!=='undefined'&&module.exports) module.exports=novaNMR;
