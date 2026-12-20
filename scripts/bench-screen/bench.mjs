// Measures the big screen: where its time goes, at a given crowd and size.
//
// Driven by run.sh, which stages a room (scripts/screenshots -guests N) and
// starts headless Chromium with a DevTools port. For each variant it opens
// /chat/screen, lets it settle, then records frames, main-thread time and a
// CPU profile, and takes a screenshot. The number that matters is
// main-thread milliseconds per frame (busyMsPerFrame): it says how much of
// the 16.7 ms a 60 fps frame has the page needs, whatever the GPU does.
//
//   node bench.mjs --port 9222 --invites invites.json --out bench-out [--seconds 10]

import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const args = Object.fromEntries(
  process.argv.slice(2).reduce((pairs, arg, i, all) => (arg.startsWith('--') ? [...pairs, [arg.slice(2), all[i + 1]]] : pairs), []),
);
const port = args.port ?? '9222';
const seconds = Number(args.seconds ?? 10);
const out = args.out ?? 'bench-out';
const invites = JSON.parse(readFileSync(args.invites, 'utf8'));
const guestLink = invites.guest;
const base = new URL(guestLink).origin;
mkdirSync(out, { recursive: true });

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

/** One DevTools session on a fresh tab. */
async function open() {
  const target = await (await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: 'PUT' })).json();
  const ws = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => {
    ws.addEventListener('open', resolve);
    ws.addEventListener('error', reject);
  });
  let id = 0;
  const pending = new Map();
  // Warnings and errors the page logs: a shader that does not compile says
  // so here and quietly falls back to the blobs.
  const warnings = [];
  ws.addEventListener('message', (event) => {
    const msg = JSON.parse(event.data);
    if (msg.method === 'Runtime.consoleAPICalled' && ['warning', 'error'].includes(msg.params.type)) {
      warnings.push(msg.params.args.map((arg) => arg.value ?? arg.description ?? '').join(' ').slice(0, 300));
    }
    if (msg.id && pending.has(msg.id)) {
      pending.get(msg.id)(msg);
      pending.delete(msg.id);
    }
  });
  const call = (method, params = {}) =>
    new Promise((resolve) => {
      const n = ++id;
      pending.set(n, resolve);
      ws.send(JSON.stringify({ id: n, method, params }));
    });
  const evaluate = async (expression) =>
    (await call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })).result?.result?.value;
  return { ws, call, evaluate, targetId: target.id, warnings };
}

const metricsOf = async (call) =>
  Object.fromEntries((await call('Performance.getMetrics')).result.metrics.map((m) => [m.name, m.value]));

/** Top functions by self time from a CPU profile. */
function topOf(profile, count = 15) {
  const nodes = new Map(profile.nodes.map((node) => [node.id, node]));
  const self = new Map();
  profile.samples.forEach((id, k) => {
    const frame = nodes.get(id).callFrame;
    const key = `${frame.functionName || '(anonymous)'} ${frame.url.split('/').pop().split('?')[0]}:${frame.lineNumber + 1}`;
    self.set(key, (self.get(key) ?? 0) + (profile.timeDeltas[k] ?? 0));
  });
  const total = [...self.values()].reduce((a, b) => a + b, 0);
  return [...self.entries()]
    .sort((a, b) => b[1] - a[1])
    .slice(0, count)
    .map(([name, us]) => ({ name, ms: Math.round(us / 1000), share: +((100 * us) / total).toFixed(1) }));
}

/** Measures one variant: a viewport, a look, and CSS hiding parts. */
async function measure({ name, width, height, dpr, query = '', css = '' }) {
  const { ws, call, evaluate, targetId, warnings } = await open();
  await call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: dpr, mobile: false });
  await call('Performance.enable');
  await call('Page.enable');
  await call('Runtime.enable');
  await call('Page.navigate', { url: guestLink });
  await sleep(1500);
  await call('Page.navigate', { url: `${base}/chat/screen${query}` });
  // The taste map, drawings and the layout settle.
  await sleep(8000);
  if (css) {
    await evaluate(`(() => { const s = document.createElement('style'); s.textContent = ${JSON.stringify(css)}; document.head.append(s); })()`);
    await sleep(1000);
  }

  const before = await metricsOf(call);
  const frames = await evaluate(`new Promise((done) => {
    const times = []; const end = performance.now() + ${seconds * 1000};
    const tick = (t) => { times.push(t); if (t < end) requestAnimationFrame(tick); else done(times); };
    requestAnimationFrame(tick);
  })`);
  const after = await metricsOf(call);

  const gaps = frames.slice(1).map((t, i) => t - frames[i]).sort((a, b) => a - b);
  const pct = (p) => +(gaps[Math.min(gaps.length - 1, Math.floor((p / 100) * gaps.length))] ?? 0).toFixed(1);
  const per = (key) => +((after[key] - before[key]) / seconds).toFixed(3);
  const busy = after.TaskDuration - before.TaskDuration;

  await call('Profiler.enable');
  await call('Profiler.setSamplingInterval', { interval: 250 });
  await call('Profiler.start');
  await sleep(3000);
  const { result } = await call('Profiler.stop');

  const counts = await evaluate(`({ dom: document.querySelectorAll('*').length,
    people: document.querySelectorAll('.people li').length })`);
  const shot = await call('Page.captureScreenshot', { format: 'png' });
  writeFileSync(join(out, `${name}.png`), Buffer.from(shot.result.data, 'base64'));

  ws.close();
  await fetch(`http://127.0.0.1:${port}/json/close/${targetId}`);

  return {
    name,
    fps: +(frames.length / seconds).toFixed(1),
    frameMs: { p50: pct(50), p95: pct(95) },
    busyMsPerFrame: +((busy * 1000) / Math.max(1, frames.length)).toFixed(2),
    perSecond: {
      busy: per('TaskDuration'),
      script: per('ScriptDuration'),
      layout: per('LayoutDuration'),
      style: per('RecalcStyleDuration'),
      layouts: per('LayoutCount'),
    },
    dom: counts.dom,
    warnings,
    top: topOf(result.profile),
  };
}

// The song's own look varies, so the variants pin one: smoke, a shader most
// songs get; 'off' measures the screen without any background.
const variants = [
  { name: '1080p', width: 1920, height: 1080, dpr: 1, query: '?look=smoke' },
  { name: '1080p-no-background', width: 1920, height: 1080, dpr: 1, query: '?look=off' },
  { name: '4k', width: 1920, height: 1080, dpr: 2, query: '?look=smoke' },
];
if (args.looks) {
  for (const look of args.looks.split(',')) {
    variants.push({ name: `1080p-${look}`, width: 1920, height: 1080, dpr: 1, query: `?look=${look}` });
  }
}

const results = [];
for (const variant of variants) {
  const result = await measure(variant);
  results.push(result);
  console.log(
    `${result.name.padEnd(22)} ${String(result.fps).padStart(5)} fps  ${String(result.busyMsPerFrame).padStart(7)} ms/frame busy` +
      `  (script ${result.perSecond.script}s/s, layout ${result.perSecond.layout}s/s, ${result.perSecond.layouts} layouts/s, ${result.dom} DOM nodes)`,
  );
  for (const warning of result.warnings) console.log(`  warning: ${warning}`);
}
writeFileSync(join(out, 'results.json'), JSON.stringify(results, null, 2));
console.log(`details: ${join(out, 'results.json')}`);
