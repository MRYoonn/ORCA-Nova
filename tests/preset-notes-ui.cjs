const {chromium}=require('playwright');
const fs=require('fs'),path=require('path'),assert=require('assert');
(async()=>{
 const browser=await chromium.launch({headless:true,...(process.env.CHROMIUM_PATH?{executablePath:process.env.CHROMIUM_PATH}:{}),args:['--no-sandbox']});
 try{
  const page=await browser.newPage({viewport:{width:1600,height:930}}),errors=[],notes={};
  page.on('pageerror',e=>errors.push(e.message));
  await page.route('http://orca.test/**',async route=>{
   const u=new URL(route.request().url());
   if(u.pathname==='/')return route.fulfill({contentType:'text/html',body:fs.readFileSync(path.join(__dirname,'../assets/desktop.html'),'utf8')});
   if(u.pathname==='/api/preset-notes'){
    if(route.request().method()==='POST'){
     const {key,note}=route.request().postDataJSON();
     if(note.trim())notes[key]=note;else delete notes[key];
    }
    return route.fulfill({json:{notes}});
   }
   if(u.pathname==='/api/status')return route.fulfill({json:{config:{workRoot:'/tmp/jobs'},update:{channel:'stable',current:'1.14.0',available:false}}});
   if(u.pathname==='/api/queue')return route.fulfill({json:{jobs:[],paused:true}});
   return route.fulfill({json:{ok:true}});
  });
  await page.goto('http://orca.test/?session=test');
  await page.waitForFunction(()=>presetNotesReady);
  const edit=page.locator('[data-note-key="preset:standard"]');
  await page.locator('[data-preset-filter="all"]').click();
  const before=await page.locator('#editor').inputValue();
  const original=await page.evaluate(()=>active);
  await edit.click();
  await page.locator('#preset-note-value').fill('개인 메모 · ZnI₂ <test>');
  await page.locator('#preset-note-save').click();
  await page.waitForFunction(()=>!$('preset-note-dialog').open);
  assert.equal(await page.locator('[data-note-text="preset:standard"]').textContent(),'개인 메모 · ZnI₂ <test>');
  assert.equal(await page.locator('#editor').inputValue(),before);
  assert.equal(await page.evaluate(()=>active),original);
  await page.locator('#preset-search').fill('ZnI₂');
  assert(await page.locator('[data-preset="standard"]').isVisible());
  await page.locator('#preset-search').fill('');
  await page.locator('#library-toggle').click();
  await page.locator('#calc-nav details[data-group="W"] > summary').click();
  await page.locator('[data-note-key="calc:W2"]').click();
  await page.locator('#preset-note-value').fill('Triplet / ZnI₂');
  await page.locator('#preset-note-save').click();
  await page.waitForFunction(()=>!$('preset-note-dialog').open);
  assert((await page.locator('#batch-editor-preset option[value="W2"]').textContent()).includes('Triplet / ZnI₂'));
  await page.reload();
  await page.waitForFunction(()=>presetNotesReady);
  assert.equal(await page.locator('[data-note-text="preset:standard"]').textContent(),'개인 메모 · ZnI₂ <test>');
  await page.locator('[data-preset-filter="all"]').click();
  await page.locator('[data-note-key="preset:standard"]').click();
  await page.locator('#preset-note-delete').click();
  await page.waitForFunction(()=>!$('preset-note-dialog').open);
  assert(!notes['preset:standard']);assert.equal(notes['calc:W2'],'Triplet / ZnI₂');
  assert.deepEqual(errors,[]);
  console.log('PASS: editable preset notes, search, batch labels, reload, deletion; INP unchanged');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)});
