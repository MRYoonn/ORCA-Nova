// Regression for per-XYZ Batch presets and readable, scientifically cautious OUT summaries.
const {chromium}=require('playwright');
const fs=require('fs'),path=require('path'),assert=require('assert');
const xyz='3\nwater\nO 0 0 0\nH 0.757 0.586 0\nH -0.757 0.586 0\n';
(async()=>{
 const browser=await chromium.launch({headless:true,...(process.env.CHROMIUM_PATH?{executablePath:process.env.CHROMIUM_PATH}:{}),args:['--no-sandbox']});
 try{
  const page=await browser.newPage(),errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  await page.route('http://orca.test/**',route=>{
   const u=new URL(route.request().url());
   if(u.pathname==='/')return route.fulfill({contentType:'text/html',body:fs.readFileSync(path.join(__dirname,'../assets/desktop.html'),'utf8')});
   if(u.pathname==='/api/queue')return route.fulfill({json:{jobs:[],paused:false}});
   if(u.pathname==='/api/status')return route.fulfill({json:{config:{orcaExe:'/tmp/orca',workRoot:'/tmp/jobs'}}});
   return route.fulfill({json:{ok:true}});
  });
  await page.goto('http://orca.test/?session=x');await page.locator('#nav-batch').click();
  await page.evaluate(()=>{active='A4';$('cores').value='2';$('maxcore').value='500';});
  await page.locator('#batch-files').setInputFiles(['monomer','dimer','control'].map(name=>({name:name+'.xyz',mimeType:'text/plain',buffer:Buffer.from(xyz)})));
  await page.waitForFunction(()=>batchMolecules.length===3);
  assert.deepEqual(await page.evaluate(()=>batchMolecules.map(x=>x.presetId)),['A4','A4','A4']);
  await page.getByRole('button',{name:'monomer.xyz INP 열기',exact:true}).click();
  await page.locator('#batch-editor-preset').selectOption('W2');
  assert.deepEqual(await page.evaluate(()=>batchMolecules.map(x=>x.presetId)),['W2','A4','A4']);
  assert.deepEqual(await page.evaluate(()=>batchMolecules.map(x=>x.request.stages.length)),[2,1,1]);
  assert.equal(await page.evaluate(()=>active),'A4');
  // Global A4 must never silently replace a selected W2 draft.
  await page.evaluate(()=>{batchMolecules[0].selected=true;batchUpdateSelection()});
  await page.locator('#batch-apply').click();
  assert.equal(await page.evaluate(()=>batchMolecules[0].presetId),'W2');
  await page.locator('.batch-bulk summary').click();
  const grid=await page.evaluate(()=>batchMolecules[0].request.files.filter(f=>f.name.endsWith('.inp')).every(f=>f.content.includes('DEFGRID3'))?'DEFGRID2':'DEFGRID3');
  await page.locator('#batch-bulk-grid').selectOption(grid);
  await page.locator('#batch-bulk-preview').click();
  await page.locator('#batch-review-confirm').click();
  await page.waitForFunction(g=>batchMolecules[0].request.files.filter(f=>f.name.endsWith('.inp')).every(f=>f.content.includes(g)),grid);
  const preserved=await page.evaluate(()=>({preset:batchMolecules[0].presetId,stages:batchMolecules[0].request.stages,inputs:batchMolecules[0].request.files.filter(f=>f.name.endsWith('.inp')).map(f=>f.content)}));
  assert.equal(preserved.preset,'W2');
  assert.equal(preserved.stages.length,2);
  assert(preserved.inputs[0].includes('* xyzfile 0 1'));
  assert(preserved.inputs[1].includes('* xyzfile 0 3'));
  assert(preserved.inputs[1].includes('SpinDens'));
  assert.deepEqual(await page.evaluate(()=>batchMolecules.map(x=>x.presetId)),['W2','A4','A4']);
  await page.evaluate(()=>{batchMolecules[0].selected=false;batchUpdateSelection()});

  await page.getByRole('button',{name:'dimer.xyz INP 열기',exact:true}).click();
  await page.locator('#batch-editor-preset').selectOption('A2');
  assert.deepEqual(await page.evaluate(()=>batchMolecules.map(x=>x.presetId)),['W2','A2','A4']);
  const check=await page.evaluate(()=>batchPayload().jobs.map(x=>({label:x.label,stages:x.stages.map(z=>z.name),input:x.files.filter(f=>f.name.endsWith('.inp')).map(f=>f.content)})));
  assert(check[0].label.endsWith('_W2'));
  assert(check[1].label.endsWith('_A2'));
  assert(check[2].label.endsWith('_A4'));
  assert(check[0].input.some(x=>x.includes('* xyzfile 0 3')),'triplet stage must preserve multiplicity');
  await page.getByRole('button',{name:'monomer.xyz INP 열기',exact:true}).click();
  const editor=page.locator('#batch-editor');
  await editor.fill('! PBE0 def2-SVP\n%maxcore 500\n* xyzfile 0 1 monomer.xyz\n');
  assert(await page.evaluate(()=>batchMolecules[0].custom));
  page.once('dialog',d=>d.dismiss());
  await page.getByRole('button',{name:'monomer.xyz INP 열기',exact:true}).click();
  await page.locator('#batch-editor-preset').selectOption('B4');
  assert.equal(await page.evaluate(()=>batchMolecules[0].presetId),'W2');
  assert(await page.evaluate(()=>batchMolecules[0].custom));
  assert.equal(await page.locator('#batch-editor-preset').inputValue(),'W2');
  page.once('dialog',d=>d.accept());
  await page.getByRole('button',{name:'monomer.xyz INP 열기',exact:true}).click();
  await page.locator('#batch-editor-preset').selectOption('B4');
  assert.equal(await page.evaluate(()=>batchMolecules[0].presetId),'B4');
  assert(!(await page.evaluate(()=>batchMolecules[0].custom)));
  assert.deepEqual(await page.evaluate(()=>batchMolecules.map(x=>x.presetId)),['B4','A2','A4']);
  // Imported INP must remain untouched unless the user explicitly chooses a new preset.
  const imported='! PBE0 D4 def2-SVP\n%maxcore 500\n* xyzfile 0 1 dimer.xyz\n';
  page.once('dialog',d=>d.accept());
  await page.getByRole('button',{name:'dimer.xyz INP 열기',exact:true}).click();
  await page.locator('#batch-files').setInputFiles([{name:'imported.inp',mimeType:'text/plain',buffer:Buffer.from(imported)}]);
  await page.waitForFunction(()=>batchMolecules[1].preset==='Imported INP');
  assert.equal(await page.locator('#batch-editor-preset').inputValue(),'__imported__');
  assert((await page.evaluate(()=>batchMolecules[1].request.files.find(f=>f.name==='imported.inp').content))===imported);
  page.once('dialog',d=>d.accept());
  await page.getByRole('button',{name:'dimer.xyz INP 열기',exact:true}).click();
  await page.locator('#batch-editor-preset').selectOption('A1');
  assert.equal(await page.evaluate(()=>batchMolecules[1].presetId),'A1');
  assert(!(await page.evaluate(()=>batchMolecules[1].custom)));
  assert.equal(await page.evaluate(()=>batchMolecules[2].presetId),'A4');
  // Readable result cards: exact OUT values, no guessing or scientific state conflation.
  const data={sources:[{name:'triplet.out',analysis:{
   Status:'Completed',Normal:true,SCFConverged:true,Optimized:true,Method:'PBE0 D4 def2-SVP Opt CPCM(acetonitrile)',
   Geometry:'triplet.xyz',Electronic:-123.45678912,Gibbs:-123.34567891,Enthalpy:-123.399991,ZPE:0.0511,Multiplicity:3,Charge:0,S2:2.01234,ImaginaryCount:0,
   Roots:[{Kind:'singlet',Root:1,EV:3.20,WavelengthNM:387.45,OscillatorStrength:0.12}],
   Populations:{Mulliken:[{Index:5,Element:'C',Spin:-0.4},{Index:2,Element:'C',Spin:0.8}]},
   Warnings:['Check <img src=x onerror=alert(1)>']
  },pes:[],warnings:[]}]};
  await page.evaluate(x=>vizSetModel(x),data);
  await page.locator('#nav-results').click();
  const summary=page.locator('#viz-summary');
  assert((await summary.innerText()).includes('계산 정상 종료'));
  assert((await summary.innerText()).includes('-123.45678912 Eh'));
  assert((await summary.innerText()).includes('Gibbs Free Energy'));
  assert((await summary.innerText()).includes('2.01234'));
  assert((await summary.innerText()).includes('TD-DFT Vertical'));
  // Energy differences are easiest to read in kcal/mol, while original energies stay Eh.
  assert.equal(await page.locator('#viz-unit').inputValue(),'kcal/mol','default relative energy must use kcal/mol');
  assert((await summary.innerText()).includes('Excitation (kcal/mol)'));
  assert((await summary.innerText()).includes('73.79'),'3.20 eV -> 73.79 kcal/mol');
  assert((await summary.innerText()).includes('3.2000'),'also retain spectroscopy eV');
  const rootPlot=await page.evaluate(()=>{
   $('viz-kind').value='roots';
   const kcal=vizSeries();
   $('viz-unit').value='eV';
   const ev=vizSeries();
   $('viz-unit').value='kcal/mol';
   return {kcalY:kcal.rows[0].y,kcalAxis:kcal.ylabel,evY:ev.rows[0].y,evAxis:ev.ylabel};
  });
  assert(Math.abs(rootPlot.kcalY-73.7937563744)<1e-6);
  assert.equal(rootPlot.kcalAxis,'Vertical Excitation Energy (kcal/mol)');
  assert.equal(rootPlot.evY,3.20);
  assert.equal(rootPlot.evAxis,'Vertical Excitation Energy (eV)');
  const batchSample=await page.evaluate(()=>batchVertical({Roots:[{Root:1,Kind:'singlet',EV:3.20}],Status:'Completed'},'singlet'));
  assert(batchSample.includes('73.79 kcal/mol (3.2 eV)'));
  assert((await summary.innerText()).includes('-123.45678912 Eh'),'source absolute energy retains Eh');
  const profileDisplay=await page.evaluate(()=>{
   const example={kind:'adiabatic',energy:'Electronic',gapKJ:216.15,warnings:[]};
   const reaction={kind:'reaction',energy:'Gibbs',barrierKJ:83.68,reactionKJ:-41.84,warnings:[]};
   visualizationModel.profile={...example,points:[{x:0,y:0,label:'S0',energyEh:-123.45},{x:1,y:216.15,label:'T1',energyEh:-123.36}]};
   $('viz-kind').value='profile';
   const series=vizSeries();
   return {adiabatic:vizProfileSummaryText(example),reaction:vizProfileSummaryText(reaction),series,original:visualizationModel.profile.points[1].y};
  });
  assert(profileDisplay.adiabatic.includes('51.66 kcal/mol'));
  assert(profileDisplay.adiabatic.includes('216.15 kJ/mol'));
  assert(profileDisplay.reaction.includes('20.00 kcal/mol'));
  assert(profileDisplay.reaction.includes('-10.00 kcal/mol'));
  assert.equal(profileDisplay.series.ylabel,'Relative Electronic (kcal/mol)');
  assert(Math.abs(profileDisplay.series.rows[1].y-216.15/4.184)<1e-8);
  assert.equal(profileDisplay.original,216.15,'backend kJ raw profile remains intact');

  assert((await summary.innerText()).includes('0-based'));
  assert.equal(await summary.locator('img').count(),0);
  assert.equal(await summary.locator('.viz-report-energy').count(),4);
  assert.equal(await summary.locator('details').count(),2);
  assert.equal(await summary.locator('pre').first().isVisible(),false); // advanced JSON hidden
  const spinRows=await summary.locator('section').last().locator('tr').allInnerTexts();
  assert(spinRows.length>=3);
  assert(spinRows[1].includes('2'),'absolute-spin sorted atom index 2 first');
  await page.evaluate(()=>vizSetModel({sources:[{name:'missing.out',analysis:{Status:'Failed',Normal:false,Electronic:null,Gibbs:null,Roots:[],Populations:{}},warnings:[]}]}));
  const missing=await summary.innerText();
  assert(missing.includes('계산 실패 / 미완료'));
  assert(missing.includes('Not calculated'));
  assert(!missing.includes('-123.45678912'));
  assert.deepEqual(errors,[]);
  console.log('PASS Batch per-molecule preset isolation/imported INP guard and readable scientific results with safe unavailable states');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)});
