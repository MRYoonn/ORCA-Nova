// Dependency-free syntax and provenance guard for embedded HTML UI scripts.
// Does not replace real Chromium / Windows WebView2 behavioral testing.
const fs = require('fs');
const vm = require('vm');
const assert = require('assert');
const html = fs.readFileSync('assets/desktop.html','utf8');
const scripts=[...html.matchAll(/<script(?:\s[^>]*)?>([\s\S]*?)<\/script>/gi)].map(m=>m[1]);
assert(scripts.length>=3,'embedded scripts unexpectedly missing');
for (let i=0;i<scripts.length;i++){
  try {new vm.Script(scripts[i],{filename:`desktop-inline-${i}.js`})}
  catch(e){throw new Error(`Inline script ${i+1}: ${e.message}`)}
}
for (const id of ['viz-profile-kind','viz-profile-energy','viz-role-a','viz-role-b',
  'viz-role-c','viz-profile-confirm','viz-profile-run','viz-profile-result']){
  assert(html.includes(`id="${id}"`),`missing energy profile control ${id}`);
}
assert(html.includes("D3ZERO"),'Hartmann published D3zero keyword missing');
assert(html.includes("def2-QZVPPD"),'Hartmann published SP basis missing');
assert(html.includes("10.1002/anie.9565676"),'DOI provenance missing');
assert(html.includes('function presetClass(p)'),'preset category classification missing');
assert(html.includes('const PRESET_CATEGORIES='),'ordered preset sections missing');
assert(html.includes('preset-group-grid'),'two-column preset grouping missing');
assert(html.includes('id="library-toggle"'),'default-folded calculation library toggle missing');
console.log(`Inline JS parsed: ${scripts.length} scripts; profile controls and DOI present.`);

// Run the real generator and bulk-patch helpers from the embedded source.
const helperSource=html.slice(html.indexOf('const ORCA6_FUNCTIONALS='),html.indexOf('function gloriusInput('));
const patchSource=html.slice(html.indexOf('const batchFunctionalTokens='),html.indexOf("$('batch-bulk-preview').onclick="));
const ctx=vm.createContext({assert});
vm.runInContext(helperSource+'\n'+patchSource+String.raw`
function batchKeywords(inp){return (inp.match(/^[\t ]*![^#\r\n]*/gm)||[]).flatMap(l=>l.slice(l.indexOf('!')+1).trim().split(/\s+/).filter(Boolean))}
function batchHasOptimization(inp){return batchKeywords(inp).some(t=>/^(Opt|OptTS|TightOpt|LooseOpt)$/i.test(t))}
const td='! M062X def2-TZVP DEFGRID3 Opt CPCM(acetonitrile)\n%tddft\n IRoot 1\nend\n* xyzfile 0 1 s0.xyz\n';
const patched=novaMetaGradientInput(td);
assert(!batchKeywords(patched).includes('M062X'));
assert(patched.includes('Exchange hyb_mgga_x_m06_2x'));
assert(patched.includes('Correlation mgga_c_m06_2x'));
assert(patched.includes('* xyzfile 0 1 s0.xyz'));
assert.equal(novaMetaGradientInput(patched),patched);
const pbe=batchPatchInput(patched,{functional:'PBE0'});
assert(batchKeywords(pbe).includes('PBE0'));
assert(!pbe.includes('%method'));
const back=batchPatchInput(pbe,{functional:'M06-2X',grid:'Auto',dispersion:'None'});
assert(back.includes('Exchange hyb_mgga_x_m06_2x'));
assert(back.includes('DEFGRID3'));
const t1='! UKS M062X def2-TZVP Opt Freq\n* xyzfile 0 3 s0.xyz\n';
assert.equal(novaMetaGradientInput(t1),t1);
const vertical=td.replace(' Opt ',' ');
assert.equal(novaMetaGradientInput(vertical),vertical);
`,ctx);
console.log('PASS meta-GGA root-opt LibXC generation and bulk functional round-trip; UKS and vertical unchanged');


// Research workflows: execute the actual registry and charge-state helpers.
const groupsSource=html.slice(html.indexOf('const GROUPS=['),html.indexOf('// One user-selected CPU budget'));
const stateSource=html.slice(html.indexOf('function reductionState('),html.indexOf('// The literature/UI spelling'));
const researchStates=vm.createContext({assert,num:(id,d)=>id==='charge'?0:1,stageOptions:s=>s[5]||{}});
vm.runInContext(groupsSource+'\n'+stateSource+String.raw`
for (const id of ['E6','E8','E9','E10','E11']){
 const method=DATA.find(m=>m.id===id);
 assert(method&&method.researchRedox,'missing '+id);
 for (const [i,s] of method.steps.entries()){
  const opts=s[5]||{};
  if(Number.isInteger(opts.from))assert(opts.from<i,'invalid geometry dependency');
  const state=effectiveChargeMult(s,s[1]);
  assert.equal(state.charge,opts.oxidation?1:opts.reduction?-1:0);
  assert.equal(state.mult,opts.oxidation||opts.reduction?2:1);
  if(s[1]==='A2')assert(opts.pureSP);
 }
}
`,researchStates);
assert(html.includes("!opts.pureSP&&addOnChecked('extra-freq',base)"),'vertical SP must not inherit Freq');
const nodes=new Map();
function node(id){if(!nodes.has(id))nodes.set(id,{value:'',textContent:'',tagName:'INPUT',addEventListener(){}});return nodes.get(id);}
const research=html.slice(html.indexOf('const researchKcal='),html.indexOf('function pcetEstimate('));
const researchCtx=vm.createContext({$:node,document:{querySelectorAll:()=>[]}});
vm.runInContext(research,researchCtx);
function runResearch(id,values){
 for(const [k,v] of Object.entries(values))node('rm-'+id+'-'+k).value=String(v);
 node('rm-'+id+'-run').onclick();
 return node('rm-'+id+'-out').textContent;
}
assert.match(runResearch('set',{ox:0.2,red:1.2,context:'MeCN Fc'}),/-23\.0605/);
assert.match(runResearch('eff',{pka:0,e:0,c:50,t:298.15,b:89,context:'test'}),/39\.0000/);
assert.match(runResearch('binding',{a:-1,b:-2,ab:-3,c:-4,ac:-5,bconc:1,cconc:1,t:298.15,context:'1 M'}),/33\.3333 \/ 33\.3333 \/ 33\.3333/);
assert.match(runResearch('binding',{bconc:-1}),/오류/);
assert.match(runResearch('marcus',{aa:-1,bb:-2,ab:-0.99,ba:-1.98,lambda:20,dg:-10,context:'test'}),/1\.2500/);
assert.match(runResearch('marcus',{lambda:0}),/오류/);
assert.match(runResearch('pt',{xh:-2,b:-1,x:-1,bh:-2,pka:10,t:298.15,context:'test'}),/10\.0000/);
console.log('PASS research workflow state/dependency guards and manual thermochemistry calculators');


const multiCtx=vm.createContext({assert});
const multiSource=html.slice(html.indexOf('const multiSpeciesModes='),html.indexOf('function multiSpeciesRender('));
const compareSource=html.slice(html.indexOf('function comparableEnergy('),html.indexOf('const batchReactionCoefficients='));
const reactionSource=html.slice(html.indexOf('function reactionDifference('),html.indexOf("$('batch-reaction-run').onclick="));
const associationSource=html.slice(html.indexOf('function multiSpeciesAssociation('),html.indexOf("$('assoc-out-run').onclick="));
vm.runInContext(multiSource+'\n'+compareSource+'\n'+reactionSource+'\n'+associationSource+String.raw`
const xyz=(...symbols)=>symbols.length+'\nfixture\n'+symbols.map((s,i)=>s+' '+i+' 0 0').join('\n');
const entry=(role,atoms,charge,mult)=>({role,xyz:xyz(...atoms),charge,mult});
const set=[entry('A',['Ir'],1,1),entry('B',['H','H'],0,1),entry('C',['He'],0,1),entry('AB',['Ir','H','H'],1,1),entry('AC',['Ir','He'],1,1)];
assert.equal(multiSpeciesValidate('binding',set,true).length,5);
assert.throws(()=>multiSpeciesValidate('binding',set.map(e=>e.role==='AB'?{...e,charge:0,mult:2}:e),false),/불균형/);
assert.throws(()=>multiSpeciesValidate('binding',set.map(e=>e.role==='B'?{...e,mult:2}:e),false),/불일치/);
assert.throws(()=>multiSpeciesValidate('binding',set.map(e=>e.role==='AB'?{...e,mult:3}:e),true),/singlet/);
const pcet=[entry('XH',['H','H'],0,1),entry('XHox',['H','H'],1,2),entry('Xdep',['H'],-1,1),entry('Xrad',['H'],0,2)];
assert.equal(multiSpeciesValidate('pcet',pcet,false).length,4);
assert.throws(()=>multiSpeciesValidate('pcet',pcet.map(e=>e.role==='Xrad'?{...e,xyz:xyz('H','H','H')}:e),false),/불균형/);
const row=(key,formula,charge,g)=>({key,analysis:{Status:'Completed',Normal:true,SCFConverged:true,MolecularFormula:formula,Charge:charge,Multiplicity:1,Settings:'test',Temperature:298.15,ImaginaryCount:0,Gibbs:g}});
const rows={A:row('A','Ir',1,-1),B:row('B','H2',0,-2),C:row('C','He',0,-3),AB:row('AB','H2Ir',1,-3),AC:row('AC','HeIr',1,-4),ABC:row('ABC','H2HeIr',1,-6)};
const z=multiSpeciesAssociation(rows,'1m',1,1);
assert.deepEqual(z.population,[25,25,25,25]);
const corrected=multiSpeciesAssociation(rows,'1atm',null,null);
assert(Math.abs(corrected.ab+1.894)<0.005);
assert(Math.abs(corrected.abc-2*corrected.ab)<1e-8);
assert.throws(()=>multiSpeciesAssociation({...rows,AB:{...rows.AB,analysis:{...rows.AB.analysis,ImaginaryCount:1}}},'1m',null,null),/최소점/);
assert.throws(()=>multiSpeciesAssociation(rows,'1m',-1,1),/농도/);
`,multiCtx);
console.log('PASS multi-species charge/atom balance, stationary point and association standard-state guards');

// The embedded NMR model is always tested. The browser QA job also installs
// Playwright, so exercise the assembled workspace there without a Go server.
require('./nmr-model.cjs');
if (process.env.GITHUB_ACTIONS && process.env.RUNNER_OS === 'Linux') {
  let browserQA = false;
  try { require.resolve('playwright'); browserQA = true; } catch {}
  if (browserQA) require('./nmr-workspace.cjs');
}
