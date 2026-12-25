const fs = require('fs');
const path = require('path');
const http = require('http');
const { chromium } = require('@playwright/test');

const ROOT = path.resolve('testdata/obscura-obstacle');
const manifest = JSON.parse(fs.readFileSync(path.join(ROOT, 'manifest.json'), 'utf8'));
const runs = process.env.PW_RUNS ? parseInt(process.env.PW_RUNS, 10) : manifest.runs;
const warmup = process.env.PW_WARMUP ? parseInt(process.env.PW_WARMUP, 10) : manifest.warmup;
const waitMs = (manifest.wait_secs || 3) * 1000;
const outPath = process.env.PW_JSON || 'benchmark/logs/playwright-obstacle.json';

function nowMs() { return Number(process.hrtime.bigint()) / 1e6; }
function round1(v) { return Math.round(v * 10) / 10; }
function median(vals) {
  const s = [...vals].sort((a, b) => a - b);
  const mid = Math.floor(s.length / 2);
  return s.length % 2 ? s[mid] : (s[mid - 1] + s[mid]) / 2;
}

function fixtureServer() {
  const server = http.createServer((req, res) => {
    const rel = decodeURIComponent(req.url.split('?')[0]).replace(/^\/+/, '');
    const file = path.resolve(ROOT, rel);
    if (!file.startsWith(ROOT)) { res.writeHead(404); res.end(); return; }
    fs.readFile(file, (err, data) => {
      if (err) { res.writeHead(404); res.end(); return; }
      const ext = path.extname(file).toLowerCase();
      const types = { '.html': 'text/html', '.js': 'text/javascript', '.json': 'application/json', '.css': 'text/css' };
      res.setHeader('Content-Type', types[ext] || 'application/octet-stream');
      res.end(data);
    });
  });
  return new Promise(resolve => server.listen(0, '127.0.0.1', () => resolve(server)));
}

function checkDump(st, out) {
  const missing = (st.expect_contains || []).filter(s => !out.includes(s));
  const unexpected = (st.expect_excludes || []).filter(s => out.includes(s));
  if (missing.length) return [false, `missing ${JSON.stringify(missing)}`];
  if (unexpected.length) return [false, `should not contain ${JSON.stringify(unexpected)}`];
  return [true, st.desc || ''];
}

const settleEnabled = process.env.PW_SETTLE === '1';

async function waitKiteSettle(page) {
  const start = Date.now();
  let initMut = 0;
  while (true) {
    const st = await page.evaluate(() => ({
      r: document.readyState,
      n: window.__kite_mut ? window.__kite_mut.n : -1,
    }));
    if (st.r === 'complete') { initMut = st.n; break; }
    if (Date.now() - start > 10000) break;
    await new Promise(r => setTimeout(r, 25));
  }
  const settleStart = Date.now();
  let last = initMut;
  let stableSince = settleStart;
  let quiet = 100;
  while (true) {
    if (Date.now() - stableSince >= quiet) return;
    if (Date.now() - settleStart >= 10000) return;
    await new Promise(r => setTimeout(r, 25));
    const n = await page.evaluate(() => window.__kite_mut ? window.__kite_mut.n : -1);
    if (n !== last) {
      last = n;
      stableSince = Date.now();
      if (Date.now() - settleStart < 1000) quiet = 300;
    }
  }
}

async function runStage(page, base, st) {
  const start = nowMs();
  const url = `${base}/${st.file}`;
  try {
    await page.goto(url, { waitUntil: 'load', timeout: 20000 });
    if (settleEnabled) await waitKiteSettle(page);
  } catch (e) {
    return { pass: false, detail: 'navigate: ' + e.message, ms: nowMs() - start };
  }
  if ((st.type || 'eval') === 'dump') {
    let out = '';
    if (st.mode === 'html') out = await page.content();
    else if (st.mode === 'links') out = await page.evaluate(() => Array.from(document.querySelectorAll('a[href]')).map(a => a.href).join('\n'));
    else if (st.mode === 'text') out = await page.evaluate(() => document.body ? document.body.innerText : '');
    else if (st.mode === 'markdown') return { pass: false, detail: 'Playwright has no built-in markdown extraction', ms: nowMs() - start };
    else return { pass: false, detail: 'unknown dump mode ' + st.mode, ms: nowMs() - start };
    const [pass, detail] = checkDump(st, out);
    return { pass, detail, ms: nowMs() - start };
  }
  const deadline = Date.now() + waitMs;
  let lastGot = '';
  let lastErr = '';
  while (true) {
    try {
      const raw = await page.evaluate(st.check);
      try { lastGot = JSON.parse(raw); } catch { lastGot = raw; }
      if (lastGot === st.expect) return { pass: true, detail: st.desc || '', ms: nowMs() - start };
    } catch (e) {
      lastErr = String(e);
    }
    if (Date.now() > deadline) break;
    await new Promise(r => setTimeout(r, 20));
  }
  if (lastErr && !lastGot) return { pass: false, detail: 'eval error: ' + lastErr, ms: nowMs() - start };
  return { pass: false, detail: `expected ${JSON.stringify(st.expect)}, got ${JSON.stringify(lastGot)}`, ms: nowMs() - start };
}

(async () => {
  const server = await fixtureServer();
  const base = `http://127.0.0.1:${server.address().port}`;
  const browser = await chromium.launch({ headless: true, channel: 'chrome' });
  const context = await browser.newContext({ timezoneId: 'Europe/Berlin', locale: 'en-US' });
  const page = await context.newPage();
  if (settleEnabled) {
    await page.addInitScript(() => {
      if (window.__kite_mut) return;
      const st = { n: 0, last: Date.now() };
      window.__kite_mut = st;
      const bump = () => { st.n++; st.last = Date.now(); };
      try {
        new MutationObserver(bump).observe(document, { subtree: true, childList: true, attributes: true, characterData: true });
      } catch (e) {}
      document.addEventListener('DOMContentLoaded', bump, true);
      window.addEventListener('load', bump, true);
    });
  }
  const results = [];
  let passed = 0;
  for (const st of manifest.stages) {
    for (let i = 0; i < warmup; i++) await runStage(page, base, st);
    const times = [];
    let last = { pass: false, detail: '', ms: 0 };
    for (let i = 0; i < runs; i++) {
      last = await runStage(page, base, st);
      times.push(last.ms);
    }
    if (last.pass) passed++;
    const rec = {
      name: st.name, category: st.category || '', type: st.type || 'eval',
      pass: last.pass, min_ms: round1(Math.min(...times)), median_ms: round1(median(times)),
      detail: last.detail,
    };
    results.push(rec);
    console.log(`${st.name.padEnd(24)} ${(st.category || '').padEnd(10)} ${(rec.pass ? 'PASS' : 'FAIL').padEnd(4)} min=${rec.min_ms.toFixed(1).padStart(7)}ms med=${rec.median_ms.toFixed(1).padStart(7)}ms  ${rec.detail}`);
  }
  await browser.close();
  server.close();
  const report = { engine: 'playwright', runs, warmup, stages: manifest.stages.length, passed, results };
  fs.writeFileSync(outPath, JSON.stringify(report, null, 2) + '\n');
  console.log(`summary: ${passed}/${manifest.stages.length} stages passed; runs=${runs} warmup=${warmup}`);
  process.exit(passed === manifest.stages.length ? 0 : 1);
})().catch(e => { console.error(e); process.exit(1); });
