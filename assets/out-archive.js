// OUT copies are made in the desktop backend even when Results is hidden.
(() => {
  'use strict';
  const page = workspacePages.results;
  const panel = document.createElement('section');
  panel.id = 'out-archive';
  panel.className = 'desktop-app-panel';
  panel.setAttribute('aria-label', 'OUT 자동 모음');
  panel.innerHTML =
    '<div class="workspace-inline" style="margin:0;gap:10px">' +
      '<h2 style="font-size:15px;margin:0 auto 0 0">OUT 자동 모음</h2>' +
      '<button type="button" class="btn small ghost" id="out-collect">기존 OUT 모으기</button>' +
      '<button type="button" class="btn small folder-open" id="out-open">OUT 폴더 열기</button>' +
    '</div>' +
    '<div id="out-path" class="workspace-result-path" style="margin:10px 0"></div>' +
    '<div class="hint">단일·Batch 계산의 각 단계가 끝나면 .out 파일만 복사합니다. 실패·중단 기록도 포함합니다. 원본은 작업 폴더에 남습니다.</div>' +
    '<div id="out-state" role="status" style="margin-top:8px;overflow-wrap:anywhere;color:#8fdace"></div>' +
    '<div id="out-error" role="alert" style="color:var(--warn);overflow-wrap:anywhere"></div>';
  page.querySelector('.workspace-description').after(panel);
  const quick = document.createElement('button');
  quick.type = 'button';
  quick.id = 'out-open-quick';
  quick.className = 'btn small folder-open';
  quick.textContent = 'OUT 폴더 열기';
  document.getElementById('desktop-reveal-quick').after(quick);

  const collect = panel.querySelector('#out-collect');
  const notice = panel.querySelector('#out-state');
  const error = panel.querySelector('#out-error');
  const path = panel.querySelector('#out-path');
  let generation = 0, timer, scanning = false;
  function schedule() {
    clearTimeout(timer);
    if (!page.hidden) timer = setTimeout(() => refresh(), scanning ? 900 : 5000);
  }
  async function refresh(action = '') {
    const serial = ++generation;
    clearTimeout(timer);
    if (action === 'collect') collect.disabled = true;
    try {
      const s = action ? await desktopAPI('outputs/' + action, {}) : await desktopAPI('outputs');
      if (serial !== generation) return;
      path.textContent = s.path || '';
      scanning = !!s.scanning;
      const messages = [];
      if (scanning) messages.push('기존 OUT을 확인하는 중…');
      if (s.scanned) {
        messages.push('기존 파일 복사 ' + s.copied + '개', '동일 파일 ' + s.unchanged + '개');
        if (s.skipped) messages.push('실행 중인 폴더 ' + s.skipped + '개 제외');
      }
      if (s.lastCopy) messages.push('최근 복사  ' + s.lastCopy);
      notice.textContent = messages.join('  ·  ');
      error.textContent = s.lastError ? '복사 실패 ' + s.failed + '건  ·  ' + s.lastError : '';
    } catch (e) {
      if (serial !== generation) return;
      scanning = false;
      error.textContent = e.message;
      if (action) toast(e.message);
    } finally {
      if (serial === generation) {
        collect.disabled = scanning;
        schedule();
      }
    }
  }
  quick.onclick = panel.querySelector('#out-open').onclick = () => refresh('open');
  collect.onclick = () => refresh('collect');
  collect.title = '설정된 작업 폴더와 바로 아래 하위 폴더의 OUT만 확인합니다. 같은 내용은 건너뛰고 다른 내용은 번호를 붙여 보관합니다.';
  new MutationObserver(() => {
    if (!page.hidden) refresh();
    else clearTimeout(timer);
  }).observe(page, {attributes:true, attributeFilter:['hidden']});
})();
