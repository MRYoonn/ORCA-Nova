// Optional local Chromium regression. Intercepts only this test document's desktopAPI calls.
const { chromium } = require('playwright');
const fs=require('fs'),assert=require('node:assert/strict');
const read=f=>fs.readFileSync('assets/'+f,'utf8');
const doc=read('desktop.html').replace('</body>',()=>['<style>',read('nmr.css'),'</style><script>',read('nmr-model.js'),read('nmr-files.js'),read('nmr-ui.js'),'</script><script>',read('out-archive.js'),'</script></body>'].join('\n'));
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROMIUM||undefined,headless:true});
  try{
    const page=await browser.newPage({viewport:{width:1440,height:1080}});
    page.setDefaultTimeout(4500);
    let opened=0,refreshes=0;
    let data=null,revision='',errors=[],writes=0,failSave=false;
    page.on('pageerror',e=>errors.push(String(e)));
    page.on('dialog',d=>d.accept());
    await page.route('**/*',async route=>{
      const req=route.request(),url=new URL(req.url());
      if(url.hostname!=='127.0.0.1')return route.abort();
      if(url.pathname==='/')return route.fulfill({contentType:'text/html; charset=UTF-8',body:doc});
      if(url.pathname.startsWith('/api/outputs')) {
        assert.equal(url.searchParams.get('session'),'test');
        if(url.pathname!=='/api/outputs'){
          assert.equal(req.method(),'POST');assert.equal(req.headers()['x-orca-session'],'test');
          assert.deepEqual(req.postDataJSON(),{});
        }
        if(url.pathname==='/api/outputs/open')opened++;
        if(url.pathname==='/api/outputs/collect')refreshes++;
        return route.fulfill({json:{path:'C:/Jobs/OUT',scanned:true,scanning:false,copied:refreshes,
          unchanged:2,lastCopy:'Demo__opt.out'}});
      }
      if(url.pathname==='/api/nmr') {
        assert.equal(url.searchParams.get('session'),'test');
        if(req.method()==='POST'){
          assert.equal(req.headers()['x-orca-session'],'test');
          if(failSave)return route.fulfill({status:409,json:{error:'conflict'}});
          const body=req.postDataJSON();assert.equal(body.revision,revision);
          revision=String(++writes);data=body.data;
        }
        return route.fulfill({json:{revision,data}});
      }
      return route.fulfill({json:{jobs:[],config:{},notes:{}}});
    });
    const click=async selector=>page.locator(selector).first().click();
    const act=(name,arg='')=>click('#page-nmr [data-act="'+name+'"][data-arg="'+arg+'"]');
    const set=(key,t)=>page.fill('#nm-'+key,t);
    const shown=async expected=>assert.equal(await page.textContent('#nm-yield'),expected+' %');
    const saved=()=>page.waitForSelector('#nm-save:text("이 PC에 보관")');
    await page.goto('http://127.0.0.1/?session=test');
    await click('#nav-nmr');await saved();
    await set('project','검증');await set('code','Test-009');
    await set('mass','33.638');await set('mw','200');await set('peaks-0-area','1.2');
    await shown('60.00');
    await act('sm','2');await set('sm-area','0.25');await set('sm-h','1');await set('side','0.02');
    assert.match(await page.textContent('#nm-summary'),/75.00%.*80.00%.*95.00%/s);
    await act('addPeak');await set('peaks-1-area','0.8');await set('peaks-1-h','1');
    assert.match(await page.textContent('#nm-summary'),/편차|차이가/);
    await act('average','1');await shown('70.00');
    await click('[data-key="peaks.1.off"]');await shown('60.00');
    await click('#nav-results');
    await page.waitForSelector('#out-path:text("C:/Jobs/OUT")');
    await click('#out-collect');
    await page.waitForSelector('#out-state:text("복사 1개")');
    await click('#out-open');
    await click('#nav-calculation');await click('#out-open-quick');
    await click('#nav-nmr');await shown('60.00');
    assert.equal(opened,2);assert.equal(refreshes,1);
    console.log('PASS OUT archive buttons, status, manual collection and inter-tab state');
    await act('add');await saved();assert.equal(data.records.length,1);
    assert.equal(await page.inputValue('#nm-code'),'Test-010');
    await act('mode','1');await set('project','검증');await set('code','Test-010');await set('mw','200');await set('mass','35');
    await set('peaks-0-area','2');await set('impurities-0-mw','100');await set('impurities-0-area','1.5');
    await act('addImp');await set('impurities-1-mw','50');await set('impurities-1-area','2');await set('impurities-1-h','1');
    await shown('50.00');
    for(const w of [1440,1120,1024,768,480]){
      await page.setViewportSize({width:w,height:1050});
      const overs=await page.evaluate(()=>[...document.querySelectorAll('#page-nmr,#nm-form,.nm-card,.nm-imp,.nm-result')].filter(x=>x.scrollWidth>x.clientWidth+2).map(x=>[x.className,x.scrollWidth,x.clientWidth]));
      assert.deepEqual(overs,[],String(w)+' overflow '+JSON.stringify(overs));
      if(process.env.NMR_PREVIEW&&w===1440) await page.screenshot({path:process.env.NMR_PREVIEW});
    }
    await page.setViewportSize({width:1280,height:1050});
    await set('extra','10');await shown('75.00');
    await page.keyboard.press('Control+Enter');await saved();assert.equal(data.records.length,2);
    await act('transfer','1');await act('mode','2');await shown('50.00');
    await act('addCut');await set('cuts-1-mass','10');await set('cuts-1-purity','100');await shown('75.00');await act('add');await saved();
    await act('edit','0');
    const ids=await page.locator('#page-nmr [id]').evaluateAll(els=>els.map(x=>x.id));
    assert.equal(ids.length,new Set(ids).size,'NMR controls must have unique ids');
    await set('note','<b>safe</b>');await act('add');await saved();
    assert.equal(data.records.length,3);assert.equal(data.records[0].note,'<b>safe</b>');
    await act('choose','product');await set('cname','Product');await set('cmw','201');await set('ch','4');
    await act('saveChem');await act('applyChem','2');await saved();
    assert.equal(await page.inputValue('#nm-mw'),'201');
    await page.reload();await click('#nav-nmr');await saved();
    assert.equal(await page.locator('#nm-history tbody tr').count(),3);
    await set('search','safe');assert.equal(await page.locator('#nm-history tbody tr').count(),1);
    const [download]=await Promise.all([page.waitForEvent('download'),act('export')]);
    assert.match(fs.readFileSync(await download.path(),'utf8'),/Test-009/);
    await page.setInputFiles('#nm-file',await download.path().then(path=>({name:'reimport.csv',mimeType:'text/csv',buffer:fs.readFileSync(path)})));
    await page.waitForSelector('#nm-save:text("4건")');
    await act('batch');await set('paste','A\t33.638\t1.2\t2\nB\t33.638\t-1\t2');
    await act('paste');assert.match(await page.textContent('#nm-dialog-error'),/2행/);
    await set('paste','A\t33.638\t1.2\t2\nB\t33.638\t1\t2');await act('paste');await saved();
    assert.equal(data.records.length,6);
    failSave=true;await act('remove','0');await page.waitForSelector('#nm-save:text("conflict")');
    assert.equal(data.records.length,6);
    failSave=false;await act('retry');await saved();assert.equal(data.records.length,5);
    assert.deepEqual(errors,[]);
    console.log('PASS integrated Nova navigation, peak selection, SM, fractions, compound reuse, edit, persistence, CSV round-trip, paste, save retry and responsive layout');
  } finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
