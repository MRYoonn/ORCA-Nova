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
