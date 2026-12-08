const {chromium} = require('playwright');
const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');

(async () => {
 const browser = await chromium.launch({headless:true,...(process.env.CHROMIUM_PATH?{executablePath:process.env.CHROMIUM_PATH}:{}),args:['--no-sandbox']});
 try {
  const page = await browser.newPage({viewport:{width:1100,height:850}});
  const html = fs.readFileSync(path.join(__dirname,'../assets/desktop.html'),'utf8');
  const errors = [];
  let submitted, saved, reviewed;
  page.on('pageerror', e=>errors.push(e.message));
  await page.route('http://orca.test/**', route => {
   const url = new URL(route.request().url());
   if(url.pathname==='/')return route.fulfill({contentType:'text/html',body:html});
   if(url.pathname==='/api/queue/draft'){
    if(route.request().method()==='POST')saved=route.request().postDataJSON();
    return route.fulfill({json:saved||{molecules:[]}});
   }
   if(url.pathname==='/api/queue/resources')return route.fulfill({json:{cpu:4,supported:true,availableMB:12000,budgetMB:9000}});
   if(url.pathname==='/api/status')return route.fulfill({json:{config:{orcaExe:'/tmp/orca',workRoot:'/tmp/jobs'}}});
   if(url.pathname==='/api/queue/preflight'){
    const req=route.request().postDataJSON();
    reviewed=req.jobs.map((job,i)=>({...job,files:job.files.filter(f=>f.name.endsWith('.inp')).map(f=>({...f,content:req.auto?.eligible[i]
     ?f.content.replace(/nprocs \d+/,'nprocs 1').replace(/%maxcore \d+/,'%maxcore 2000'):f.content}))}));
    return route.fulfill({json:{ok:true,preview:reviewed,approval:'review-token',reports:[]}});
   }
   if(url.pathname==='/api/queue'){
    if(route.request().method()==='POST')submitted=route.request().postDataJSON();
    return route.fulfill({json:{ok:true,jobs:[],paused:false}});
   }
   return route.fulfill({json:{ok:true}});
  });
  await page.goto('http://orca.test/?session=mock');
  await page.locator('#nav-batch').click();
  await page.evaluate(()=>{active='A1';$('solvmodel').value='SMD';$('solvent').value='water';$('functional').value='PBE0';$('basis').value='def2-TZVP';$('scf').value='TightSCF';});
  const xyz='3\nwater\nO 0 0 0\nH 0.757 0.586 0\nH -0.757 0.586 0\n';
  await page.locator('#batch-files').setInputFiles(['neutral','anion','control'].map(name=>({name:name+'.xyz',mimeType:'text/plain',buffer:Buffer.from(xyz)})));
  const rows=page.locator('.batch-draft-row');
  const edit=page.locator('#batch-editor');
  await page.getByRole('button',{name:'anion.xyz INP 열기',exact:true}).click();
  await page.locator('#batch-editor-charge').fill('-1');await page.locator('#batch-editor-charge').press('Tab');
  await page.locator('#batch-editor-mult').fill('2');await page.locator('#batch-editor-mult').press('Tab');
  assert((await page.locator('#batch-editor-info').textContent()).includes('11 전자'));
  assert((await page.locator('#batch-line-numbers').textContent()).includes('2'));
  assert(await page.locator('#batch-highlight .inp-keyword').count());
  await page.getByText('이 Job의 참조 파일',{exact:true}).click();
  await page.locator('#batch-reference-files').setInputFiles({name:'seed.gbw',mimeType:'application/octet-stream',buffer:Buffer.from([0,128,255])});
  await page.getByRole('button',{name:'seed.gbw 제거',exact:true}).waitFor();
  assert.equal(await page.evaluate(()=>batchEditing.request.files.find(f=>f.name==='seed.gbw').data),'AID/');
  await page.getByRole('button',{name:'seed.gbw 제거',exact:true}).click();
  await page.getByText('INP 검색 및 치환',{exact:true}).click();
  await page.locator('#batch-find').fill('PBE0');
  await page.locator('#batch-replacement').fill('B3LYP');
  await page.locator('#batch-find-next').click();
  await page.locator('#batch-replace').click();
  assert((await edit.inputValue()).includes('B3LYP'));
  await page.locator('#batch-undo').click();
  assert((await edit.inputValue()).includes('PBE0'));
  await page.locator('#batch-redo').click();
  assert((await edit.inputValue()).includes('B3LYP'));
  await page.locator('#batch-undo').click();
  await edit.fill((await edit.inputValue())+'\n# edited anion');
  assert(await page.evaluate(()=>batchPrepareClose()));
  await page.waitForFunction(()=>$('batch-draft-state').textContent==='초안 저장됨');
  assert(await page.locator('#batch-modified').isVisible());
  assert(saved.molecules[1].request.files.some(f=>f.content.includes('# edited anion')));
  await page.reload();await page.locator('#nav-batch').click();
  await page.getByRole('button',{name:'anion.xyz INP 열기',exact:true}).click();
  assert((await edit.inputValue()).includes('# edited anion'));
  assert((await edit.inputValue()).includes('* xyzfile -1 2 anion.xyz'));

  await rows.nth(0).locator('[aria-label="목록 선택"]').check();
  await rows.nth(1).locator('[aria-label="목록 선택"]').check();
  await page.locator('.batch-bulk summary').click();
  await page.locator('#batch-bulk-functional').selectOption('M06-2X');
  await page.locator('#batch-bulk-basis').selectOption('def2-SVP');
  await page.locator('#batch-bulk-solvmodel').selectOption('CPCM');
  await page.locator('#batch-bulk-solvent').selectOption('acetonitrile');
  await page.locator('#batch-bulk-dispersion').selectOption('None');
  await page.locator('#batch-bulk-grid').selectOption('Auto');
  await page.locator('#batch-bulk-scf').selectOption('VeryTightSCF');
  await page.locator('#batch-bulk-opt').selectOption('TightOpt');
  await page.locator('#batch-bulk-preview').click();
  assert((await page.locator('#batch-review-before').textContent()).includes('SMD(water)'));
  assert((await page.locator('#batch-review-after').textContent()).includes('CPCM(acetonitrile)'));
  await page.locator('#batch-review-cancel').click();
  assert((await edit.inputValue()).includes('SMD(water)'));
  await page.locator('#batch-bulk-preview').click();
  await page.locator('#batch-review-confirm').click();
  await page.waitForFunction(()=>$('batch-editor').value.includes('CPCM(acetonitrile)'));
  for(const expected of ['CPCM(acetonitrile)','TightOpt','M062X','def2-SVP','VeryTightSCF','DEFGRID3','* xyzfile -1 2 anion.xyz','# edited anion'])assert((await edit.inputValue()).includes(expected),expected);
  assert(!(await edit.inputValue()).includes('SMD('));
  assert(!/\bD4\b/.test((await edit.inputValue()).split('\n').find(line=>line.startsWith('!'))));
  const regression=await page.evaluate(()=>{const raw='! D4 M062X def2-TZVP Opt Freq CPCM(dmf)\n* xyzfile 1 1 model.xyz';const fixed=batchPatchInput(raw,{dispersion:'None',grid:'Auto'});let rejected=false;try{batchPatchInput(raw,{grid:'DEFGRID3'})}catch(e){rejected=/D4/.test(e.message)}return {fixed,rejected}});
  assert(regression.rejected);
  assert(regression.fixed.includes('DEFGRID3'));
  assert(regression.fixed.includes('* xyzfile 1 1 model.xyz'));
  assert(!/\bD4\b/.test(regression.fixed));
  assert(await page.evaluate(()=>batchMolecules[2].request.files.find(f=>f.name.endsWith('.inp')).content.includes('SMD(water)')));

  await page.locator('#batch-apply').click();
  assert((await edit.inputValue()).includes('# edited anion'));
  await edit.fill((await edit.inputValue()).replace('VeryTightSCF','TightSCF'));
  await page.locator('#batch-editor-auto').uncheck();
  assert.equal(await page.evaluate(()=>batchPayload().auto.eligible[1]),false);
  await page.locator('#batch-editor-auto').check();
  assert.equal(await page.evaluate(()=>batchPayload().auto.eligible[1]),true);
  await rows.nth(2).locator('[aria-label="Batch 실행 포함"]').uncheck();
  await page.locator('#batch-start').click();
  assert.equal(submitted,undefined,'opening a preview cannot submit');
  await page.locator('#batch-review-stage').selectOption('1');
  assert.equal(await page.locator('#batch-review-after').textContent(),reviewed[1].files[0].content);
  assert((await page.locator('#batch-review-after').textContent()).includes('%maxcore 2000'));
  assert((await page.locator('#batch-review-warnings').textContent()).includes('anion.xyz'));
  await page.locator('#batch-review-confirm').click();
  await page.waitForFunction(()=>$('batch-status').textContent.includes('등록했습니다'));
  assert.equal(submitted.approval,'review-token');
  assert.deepEqual(submitted.auto.eligible,[true,true]);
  assert.equal(submitted.jobs.length,2);
  await page.setViewportSize({width:590,height:800});
  const list=await page.locator('.batch-molecule-list').boundingBox(),editor=await page.locator('.batch-stage-panel').boundingBox();
  assert(editor.y>list.y,'narrow layout should stack the panels');
  // Import an external orbital seed shared by two independent jobs.
  const ref={name:'shared.gbw',mimeType:'application/octet-stream',buffer:Buffer.alloc(5*1024*1024,7)};
  const input=name=>({name:name+'.inp',mimeType:'text/plain',buffer:Buffer.from('! UKS PBE0 def2-SVP Opt MOREAD\n%moinp "shared.gbw"\n* xyzfile 0 3 '+name+'.xyz\n')});
  await page.locator('#batch-files').setInputFiles([
   ...['pair','scan'].map(name=>({name:name+'.xyz',mimeType:'text/plain',buffer:Buffer.from(xyz)})),input('pair'),input('scan'),ref
  ]);
  await page.waitForFunction(()=>['pair.xyz','scan.xyz'].every(name=>batchMolecules.find(m=>m.name===name)?.request.files.some(f=>f.name==='shared.gbw')));
  const imported=await page.evaluate(()=>batchMolecules.filter(m=>['pair.xyz','scan.xyz'].includes(m.name)).map(m=>({
    name:m.name,stage:m.request.stages[0],refs:m.request.files.filter(f=>f.name==='shared.gbw').map(f=>f.data.length)
  })));
  assert.equal(imported.length,2);
  for(const m of imported){assert.equal(m.stage.source,m.name);assert.notEqual(m.stage.input.replace(/\.inp$/i,'.xyz'),m.name);assert.equal(m.refs.length,1);assert(m.refs[0]>5*1024*1024);}
  assert.deepEqual(errors,[]);
  console.log('PASS mixed neutral/radical anion, saved per-stage drafts, selected bulk SMD→CPCM and TightOpt, manual Auto, final preview and warnings');
 } finally {
  await browser.close();
 }
})().catch(e=>{console.error(e);process.exit(1)});
