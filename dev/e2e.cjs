// End-to-end check of the UI in headless Chromium against the fake backends.
//   node dev/e2e.cjs <app-url-with-token> <screenshot-dir>
// Fake endpoints: http://127.0.0.1:7812/{honest,cheap,mixed,limited,error200,quota,html,busy}/v1, key test-key.
const path = require('path');
const { chromium } = require(process.env.PW || 'playwright');

const [url, shots] = process.argv.slice(2);
const F = 'http://127.0.0.1:7812';
const results = [];
const consoleErrors = [];
function check(name, ok, info) { results.push({ name, ok: !!ok, info: info || '' }); }

async function fill(page, o) {
  await page.evaluate(() => document.getElementById('navTest').click());
  await page.waitForSelector('#start', { state: 'visible' });
  await page.evaluate((o) => {
    const set = (id, v) => { const e = document.getElementById(id); e.value = v; e.dispatchEvent(new Event('input')); };
    document.querySelector('#mode button[data-v=' + (o.ref ? 'reference' : 'official') + ']').click();
    set('base', o.base); set('model', o.model || 'claude-opus-5.5'); set('key', o.key || 'test-key');
    if (o.ref) { set('refBase', o.ref); set('refModel', 'claude-opus-5-5'); set('refKey', 'test-key'); }
    else document.querySelector('.model[data-id="' + (o.claim || 'claude-opus-5.5') + '"]').click();
    document.querySelector('#tier button[data-v=' + (o.tier || 'quick') + ']').click();
    const wk = document.getElementById('workers'); wk.value = o.workers || 5;
    wk.dispatchEvent(new Event('input')); wk.dispatchEvent(new Event('change'));
    // test items
    const want = o.dims || ['fingerprint', 'intelligence', 'safety', 'integrity'];
    const ids = ['fingerprint', 'intelligence', 'safety', 'integrity'];
    document.querySelectorAll('.dim-opt input').forEach((inp, i) => {
      if (inp.checked !== want.includes(ids[i])) inp.click();
    });
  }, o);
}

async function run(page, o, name) {
  await fill(page, o);
  const t0 = Date.now();
  await page.click('#start');
  await page.waitForFunction(() => !document.getElementById('vResult').classList.contains('hidden') ||
    (!document.getElementById('vSetup').classList.contains('hidden') && document.getElementById('err').textContent.trim() !== ''), null, { timeout: 120000 });
  const secs = (Date.now() - t0) / 1000;
  const res = await page.evaluate(() => ({
    result: !document.getElementById('vResult').classList.contains('hidden'),
    verdict: (document.querySelector('#report .verdict') || {}).innerText || '',
    conclusion: (document.querySelector('#report .conclusion') || {}).innerText || '',
    err: document.getElementById('err').innerText,
    text: document.getElementById('report').innerText,
  }));
  if (shots) { await page.waitForTimeout(1300); await page.screenshot({ path: path.join(shots, name + '.png'), fullPage: true }); }
  return Object.assign(res, { secs });
}

(async () => {
  const browser = await chromium.launch({ executablePath: process.env.CHROME || undefined });
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 860 }, colorScheme: 'light', acceptDownloads: true, locale: 'zh-CN' });
  const page = await ctx.newPage();
  page.on('console', (m) => { if (m.type() === 'error') consoleErrors.push(m.text()); });
  page.on('pageerror', (e) => consoleErrors.push('pageerror: ' + e.message));
  await page.goto(url);
  await page.waitForSelector('.model');
  // a fresh install starts in Chinese; English is one click away in settings
  const first = await page.evaluate(() => ({ h1: document.querySelector('#vSetup h1').textContent, lang: document.documentElement.lang }));
  check('starts in Chinese', first.h1.startsWith('检测 AI 接口') && first.lang === 'zh-CN', first.h1);
  await page.click('#openSettings');
  const langs = await page.$$eval('#setLang button', (b) => b.map((x) => x.textContent));
  check('language choices: 中文, then English', langs.join('|') === '中文|English', langs.join('|'));
  await page.click('#closeSettings');
  if (shots) await page.screenshot({ path: path.join(shots, 'setup-light.png'), fullPage: true });

  // calls at once: slider 1-100, default 5, time follows it, choice is kept
  const slide = async (v) => page.evaluate((v) => {
    const wk = document.getElementById('workers'); wk.value = v;
    wk.dispatchEvent(new Event('input')); wk.dispatchEvent(new Event('change'));
    return { time: document.getElementById('sumTime').textContent, shown: document.getElementById('workersVal').textContent, hint: document.getElementById('workersHint').textContent };
  }, v);
  await page.evaluate(() => document.querySelector('.model[data-id="claude-opus-5.5"]').click());
  const w0 = await page.evaluate(() => ({ v: document.getElementById('workers').value, min: document.getElementById('workers').min, max: document.getElementById('workers').max }));
  check('concurrency slider 1-100, default 5', w0.v === '5' && w0.min === '1' && w0.max === '100', JSON.stringify(w0));
  const at1 = await slide(1), at5 = await slide(5), at50 = await slide(50), at100 = await slide(100);
  const secs = (t) => { const m = /(\d+) 分钟/.exec(t), s = /(\d+) 秒/.exec(t); return (m ? +m[1] * 60 : 0) + (s ? +s[1] : 0); };
  check('time estimate follows the slider', secs(at1.time) > secs(at5.time) && secs(at5.time) > secs(at50.time) && secs(at50.time) >= secs(at100.time) && at100.shown === '100',
    [at1, at5, at50, at100].map((x) => x.shown + ':' + x.time).join(' '));
  if (shots) {
    await slide(30);
    await page.locator('.conc').screenshot({ path: path.join(shots, 'concurrency.png') });
  }
  await page.reload(); await page.waitForSelector('.model');
  check('slider value kept after reload', await page.evaluate(() => document.getElementById('workers').value) === '30');

  // settings: English, then back to Chinese
  const pickSetting = async (group, v) => { await page.click('#openSettings'); await page.click('#' + group + ' button[data-v="' + v + '"]'); };
  await pickSetting('setLang', 'en');
  if (shots) await page.locator('#settings').screenshot({ path: path.join(shots, 'settings-en.png') });
  await page.click('#closeSettings');
  const en = await page.evaluate(() => ({ h1: document.querySelector('#vSetup h1').textContent, start: document.getElementById('start').textContent.trim(), dims: document.getElementById('dims').innerText, lang: document.documentElement.lang }));
  check('English interface', en.h1.startsWith('Is your AI API') && en.start === 'Start test' && en.dims.includes('Fingerprint') && !/[\u4e00-\u9fff]/.test(en.dims) && en.lang === 'en', JSON.stringify(en).slice(0, 160));
  if (shots) await page.screenshot({ path: path.join(shots, 'setup-en.png'), fullPage: true });
  let rEn = await run(page, { base: F + '/cheap/v1' }, 'cheap-en');
  check('English report', /Inconsistent/.test(rEn.verdict) && !/[\u4e00-\u9fff]/.test(rEn.text.replace(/claude-opus-5-5-20261101|ModelProof/g, '')), rEn.verdict + ' | ' + (rEn.text.match(/[^\n]*[\u4e00-\u9fff][^\n]*/) || [''])[0]);
  await pickSetting('setLang', 'zh');
  await page.click('#closeSettings');
  check('back to Chinese', await page.evaluate(() => document.querySelector('#vResult .verdict').textContent.includes('不一致') && document.getElementById('navTest').textContent === '检测'));

  let r = await run(page, { base: F + '/honest/v1' }, 'honest');
  check('honest → 一致', r.result && r.verdict.includes('一致') && !r.verdict.includes('不一致'), r.verdict + ' | ' + r.conclusion);
  r = await run(page, { base: F + '/cheap/v1' }, 'cheap');
  check('cheap → 不一致', r.verdict.includes('不一致'), r.verdict + ' | ' + r.conclusion);
  r = await run(page, { base: F + '/mixed/v1' }, 'mixed');
  check('mixed → 混合路由', r.verdict.includes('混合'), r.verdict);
  r = await run(page, { base: F + '/limited/v1', workers: 40 }, 'limited');
  check('seller limited to 4 at once, 40 chosen → finishes, 一致, says it slowed down', r.result && r.verdict.includes('一致') && !r.verdict.includes('不一致') && r.text.includes('自动降到'),
    r.verdict + ' (' + r.secs.toFixed(1) + 's) ' + (r.text.match(/接口限流[^\n]*/) || [''])[0]);
  r = await run(page, { base: F + '/honest/v1', dims: ['safety'] }, 'partial');
  check('safety only → 部分', r.verdict.includes('部分'), r.verdict + ' | ' + r.conclusion);
  r = await run(page, { base: F + '/cheap/v1', ref: F + '/honest/v1' }, 'ref-cheap');
  check('reference cheap vs honest → 不一致', r.verdict.includes('不一致') && r.verdict.includes('对照'), r.verdict);
  const refOfficial = (r.text.match(/官方/g) || []).length;
  r = await run(page, { base: F + '/honest/v1', ref: F + '/honest/v1' }, 'ref-honest');
  check('reference honest vs honest → 一致', r.verdict.includes('一致') && !r.verdict.includes('不一致'), r.verdict);

  for (const [name, base, want] of [['error200', F + '/error200/v1', '上游'], ['quota', F + '/quota/v1', '余额'], ['html', F + '/html/v1', '不是模型回答'],
    ['down', 'http://127.0.0.1:7899/v1', '连不上'], ['badkey', F + '/honest/v1', 'Key']]) {
    r = await run(page, { base, key: name === 'badkey' ? 'bad-key' : 'test-key' }, 'fail-' + name);
    check('failure ' + name + ' → "' + want + '" within 15s', !r.result && r.err.includes(want) && r.secs < 15, r.err.split('\n')[0] + ' (' + r.secs.toFixed(1) + 's)');
  }

  // exports
  await run(page, { base: F + '/cheap/v1' }, 'cheap2');
  const [dl] = await Promise.all([page.waitForEvent('download'), page.click('#exportHtml')]);
  const html = require('fs').readFileSync(await dl.path(), 'utf8');
  check('HTML export self-contained, no key', html.includes('renderReport') && !html.includes('test-key') && !/src="http/.test(html), dl.suggestedFilename());

  // history, back, delete
  await page.click('#navHist');
  await page.waitForSelector('.hist-row');
  const rows = await page.$$eval('.hist-row', (r) => r.length);
  check('history lists the 9 finished runs (failures are not saved)', rows === 9, rows + ' rows');
  await page.click('.hist-row');
  await page.waitForFunction(() => !document.getElementById('vResult').classList.contains('hidden'));
  await page.goBack();
  await page.waitForTimeout(500);
  check('browser Back returns to history', await page.evaluate(() => !document.getElementById('vHistory').classList.contains('hidden')), await page.evaluate(() => location.hash));
  const before = rows;
  await page.click('.hist-row .del');
  await page.click('.hist-row .del.confirm');
  await page.waitForTimeout(800);
  const after = await page.$$eval('.hist-row', (r) => r.length);
  check('delete with in-app confirm', after === before - 1, before + ' → ' + after);

  // validation
  await page.click('#navTest');
  await page.evaluate(() => { document.getElementById('key').value = ''; document.getElementById('key').dispatchEvent(new Event('input')); });
  await page.click('#start');
  check('empty key blocked', (await page.innerText('#err')).includes('Key'), await page.innerText('#err'));

  // dark + phone screenshots
  if (shots) {
    await page.emulateMedia({ colorScheme: 'dark' });
    await page.evaluate(() => document.documentElement.removeAttribute('data-theme'));
    await page.screenshot({ path: path.join(shots, 'setup-dark.png'), fullPage: true });
    await page.click('#navHist'); await page.waitForSelector('.hist-row');
    await page.click('.hist-row'); await page.waitForFunction(() => !document.getElementById('vResult').classList.contains('hidden'));
    await page.waitForTimeout(1300);
    await page.screenshot({ path: path.join(shots, 'report-dark.png'), fullPage: true });
    await page.setViewportSize({ width: 375, height: 812 });
    await page.waitForTimeout(400);
    await page.screenshot({ path: path.join(shots, 'report-phone.png'), fullPage: true });
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    check('no horizontal scroll at 375px', overflow <= 0, 'overflow ' + overflow);
    await page.click('#navTest'); await page.waitForTimeout(300);
    await page.screenshot({ path: path.join(shots, 'setup-phone.png'), fullPage: true });
  }
  check('no console errors', consoleErrors.length === 0, consoleErrors.slice(0, 3).join(' | '));
  await browser.close();
  let bad = 0;
  for (const c of results) { console.log((c.ok ? 'PASS ' : 'FAIL ') + c.name + (c.info ? '  — ' + c.info : '')); if (!c.ok) bad++; }
  console.log(bad ? bad + ' failed' : 'all passed', '| 官方 mentions in reference report:', refOfficial);
  process.exit(bad ? 1 : 0);
})().catch((e) => { console.error(e); process.exit(2); });
