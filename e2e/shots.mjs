// Screenshots of every screen from PLAN.md "Ekrany i przypadki" in every size where it makes sense, for a UI review.
// Each shot is measured in the browser; only violations are printed (with a selector), then a summary.
// Run through shots.sh: SHOTS=<dir> (required), ONLY=<regex> (optional, matched against "<screen>-<case>"),
// FLOW=<regex> (optional, the name of a flow: each has a server of its own, so several can run side by side).
// Rare states come from the packs in fixtures/questions and the backups in fixtures/, never from a test mode in the game.
import { spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { copyFileSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { chromium, webkit } from 'playwright';

const { SHOTS, ONLY, FLOW, DUET_BIN, DUET_TMP, PORT } = process.env;
const only = ONLY ? new RegExp(ONLY) : null;
const base = `http://127.0.0.1:${PORT}`;
const fixtures = new URL('fixtures/', import.meta.url).pathname;
const sleep = ms => new Promise(r => setTimeout(r, ms));
const started = Date.now();

// ---- sizes: phones and projectors from the plan; variants are names, not sizes ----
const PHONES = ['280x653', '320x480', '320x568', '360x740', '390x844', '430x932', '568x320', '844x390', '768x1024', '1024x768'];
const PHONE = ['320x568', '390x844', '844x390']; // the small one, the usual one and sideways
const ONE = ['390x844'];
const SCREENS = ['800x480', '1024x768', '1280x720', '1440x900', '1920x1080', '2560x1080', '3840x2160', '1080x1920'];
const SCREEN = ['800x480', '1280x720', '1080x1920'];
const WIDE = ['1280x720'];
const EXTRA = ['dpr3', 'zoom200']; // deviceScaleFactor 3 and the page zoomed to 200%
const ZOOM = ['z1.6', 'z0.7']; // the projector's own zoom keys, at their limits
const ENV = ['ruch', 'jasny', 'kontrast', 'font150', 'font200', 'bezczcionek'];

// ---- the scenario list: flows of steps; a step reaches a state, then shoots pages in sizes ----
// A flow has its own server and data, so it can be run alone; with ONLY a flow runs when any of its steps matches,
// and shoots only the matching ones (the others still run: they lead to the state).
const flows = [];
let count = 0;
const flow = (name, setup, ...steps) => flows.push({ name, setup, steps: steps.flat() });
// go() returns a string when the state cannot be reached (the reason); shots: [[page, sizes, options]] or a function giving them
const step = (screen, kase, go, shots = [], o = {}) => ({ nr: String(++count).padStart(3, '0'), id: `${screen}-${kase}`, screen, kase, go, shots, ...o });

// ---- server and data ----
let server = null, w = null;
async function startServer(dir) {
  server = spawn(DUET_BIN, [], { env: { ...process.env, DATA_DIR: dir, PORT, PUBLIC_URL: 'https://duet.twoja-domena.pl' }, stdio: ['ignore', 'ignore', 'pipe'] });
  server.log = '';
  server.stderr.on('data', d => { server.log += d; });
  for (let i = 0; i < 100; i++) {
    if (await fetch(base + '/healthz').then(r => r.ok, () => false)) return;
    await sleep(100);
  }
  throw new Error('the server did not start:\n' + server.log);
}
async function stopServer() {
  if (!server || server.exitCode !== null) return;
  const gone = new Promise(r => server.once('exit', r));
  server.kill();
  await gone;
}
// ids of the built-in questions, as the game derives them (question.id): the edge world bans them all,
// so only the fixture packs are dealt and every rare card comes up
const id = (mode, q) => createHash('sha256').update(`${mode}\0${q.q || ''}\0${q.a || ''}\0${q.b || ''}`).digest('hex').slice(0, 16);
const builtin = () => readdirSync('questions').filter(f => f.endsWith('.json')).flatMap(f => {
  const p = JSON.parse(readFileSync('questions/' + f, 'utf8'));
  return p.items.map(q => id(p.mode, q));
});
// The huge backup is the typical one blown up to the sizes the stats and lists must survive
// (1000 games, 2000 rounds, 200 yeses, 8 letters), built here instead of a 1 MB file in the repo.
function huge() {
  const t = JSON.parse(readFileSync(fixtures + 'typowa.json', 'utf8'));
  const at = (i, step) => new Date(Date.parse('2024-01-01T19:00:00Z') + i * step).toISOString().replace('.000', '');
  const many = (list, n, step) => Array.from({ length: n }, (_, i) => ({ ...list[i % list.length], when: at(i, step) }));
  return {
    ...t,
    history: many(t.history, 1000, 864e5 * .9),
    rounds: many(t.rounds, 2000, 864e5 * .45),
    yes: Array.from({ length: 200 }, (_, i) => ({ text: i ? `Pomysł numer ${i + 1}: ${t.yes[i % t.yes.length].text}` : [...'Konstantynopolitańczykowianeczka ❤️‍🔥 🇵🇱 '.repeat(8)].slice(0, 200).join(''), done: i % 3 === 0 })),
    letters: Array.from({ length: 8 }, (_, i) => ({ ...t.letters[0], name: i % 2 ? 'Kuba' : 'Natalia', when: at(i, 864e5 * 30) })),
  };
}
// A world: a fresh data dir with a backup's files in it (as the game writes them), the fixture packs if asked,
// a running server and the projector page.
async function world({ backup = 'pusta', pack = false, edge = false } = {}) {
  const dir = `${DUET_TMP}/data-${Date.now()}`;
  mkdirSync(`${dir}/questions`, { recursive: true });
  if (pack || edge) for (const f of readdirSync(fixtures + 'questions')) copyFileSync(`${fixtures}questions/${f}`, `${dir}/questions/${f}`);
  const b = JSON.parse(readFileSync(`${fixtures}${backup}.json`, 'utf8'));
  for (const k of ['asked', 'yes', 'history', 'rounds', 'letters']) writeFileSync(`${dir}/${k}.json`, JSON.stringify(b[k]));
  writeFileSync(`${dir}/banned.json`, JSON.stringify(edge ? builtin() : b.banned));
  await startServer(dir);
  w = { dir, p: {}, partner: {} };
  await open('screen', '/screen');
  await w.p.screen.locator('#url').filter({ hasText: 'duet.twoja-domena.pl/j/' }).waitFor();
  w.link = '/j/' + (await w.p.screen.locator('#url').textContent()).split('/j/')[1];
  return w;
}
async function closeWorld() {
  if (!w) return stopServer(); // a server that never answered is still running
  for (const p of Object.values(w.p)) await p.context().close().catch(() => {});
  await stopServer();
  rmSync(w.dir, { recursive: true, force: true });
  w = null;
}

// ---- pages ----
const browser = await chromium.launch();
const phones = process.env.BROWSER === 'webkit' ? await webkit.launch() : browser; // webkit = the engine of the players' iPhones; the projector stays in Chromium
const isPhone = name => !name.startsWith('screen');
const phoneCtx = { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, colorScheme: 'dark' };
const screenCtx = { viewport: { width: 1280, height: 720 }, colorScheme: 'dark' };
async function open(name, path, { hint = false, ctx = {}, cut = false } = {}) {
  const context = await (isPhone(name) ? phones : browser).newContext({ ...(isPhone(name) ? phoneCtx : screenCtx), ...ctx });
  if (cut) await context.route('**/events*', () => {}); // never answered: the page waits for a state for good
  // Dalej stays locked 5 s after a result; the one-time "Pełny ekran" hint only where a step shoots it
  await context.addInitScript(hint => {
    localStorage.setItem('duet-wait', '300');
    if (!hint) localStorage.setItem('duet-a2hs', '1');
  }, hint);
  const page = await context.newPage();
  page.errs = [];
  page.on('pageerror', e => page.errs.push('wyjątek: ' + e.message));
  page.on('console', m => m.type() === 'error' && page.errs.push(m.text()));
  await page.goto(base + path);
  w.p[name] = page;
  return page;
}
async function closePage(name) {
  await w.p[name].context().close();
  delete w.p[name];
}
// Seats a phone: name, form, couple. Returns the error the phone shows, or '' once it is in.
async function join(name, who, { pair = 0, form = '', path = w.link, hint = false } = {}) {
  const page = w.p[name] || await open(name, path, { hint });
  await page.fill('#name', who);
  if (form) await page.getByRole('button', { name: form === 'm' ? 'jak do niego' : 'jak do niej' }).click();
  await page.locator('#pairs button').nth(pair).click();
  for (let color = 0; color < 8; color++) {
    await page.click('#join .btn');
    const out = await Promise.race([page.locator('main.in').waitFor().then(() => ''), page.locator('#err:not(:empty)').waitFor().then(() => page.locator('#err').textContent())]);
    if (!/kolor/.test(out)) return out;
    await page.locator('#colors button').nth(color).click(); // two phones drew the same color at once
  }
  return 'no free color';
}
// the state a page shows: play.js keeps it in `last`, screen.js in `prev`
const st = name => w.p[name].evaluate(phone => phone ? last : prev, isPhone(name));
async function until(name, ok, what = 'state', ms = 15000) {
  for (const end = Date.now() + ms; Date.now() < end; await sleep(60)) {
    const s = await st(name);
    if (s && ok(s)) return s;
  }
  throw new Error(`${name}: no ${what} within ${ms} ms, at ${JSON.stringify(await st(name)).slice(0, 300)}`);
}
// An action through the phone's own act(), as a tap would send it; waits until the next state arrives (if any).
async function act(name, a, key = '', value = '') {
  const page = w.p[name];
  const ok = await page.evaluate(([a, key, value]) => { window.__was = last; return act(a, key, value); }, [a, key, value]);
  await page.waitForFunction(() => last !== window.__was, null, { timeout: 1500 }).catch(() => {});
  return ok;
}
// Sends any request as a phone would and returns the status: for the limits the phone's own fields would stop.
const post = (name, path, body) => w.p[name].evaluate(([path, body]) =>
  fetch(path, { method: 'POST', body: JSON.stringify({ id: JSON.parse(localStorage.getItem('duet') || '{}').id || me.id, ...body }) }).then(r => r.status), [path, body]);
const offline = async (name, on) => {
  await w.p[name].context().setOffline(on);
  await w.p[name].evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
  if (isPhone(name)) await w.p[name].locator(on ? 'body.offline' : 'body:not(.offline)').waitFor({ state: 'attached' });
};

const EIGHT = ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h'];
// the right answers of every quiz card: the game sends them only with the result
const RIGHT = new Set(['questions/', fixtures + 'questions/'].flatMap(d => JSON.parse(readFileSync(d + 'pojedynek.json', 'utf8')).items.filter(q => q.kind === 'quiz').map(q => q.options[0])));

// ---- playing: what each phone would tap next ----
// pol.agree: the two answer alike (a hit, a match) or not; may be a function of the page name.
function move(s, S, n, pol) {
  if (!s || !(s.me >= 0)) return null;
  const ready = s.players[s.me]?.ready;
  if (s.phase === 'reveal') return ready ? null : ['next'];
  if (s.phase === 'stake') return ready ? null : ['stake', '', pol.stake ?? ''];
  if (s.phase === 'end') return s.end === 'koniec' ? null : s.sealed ? (s.winner < 0 || s.winner === s.me ? ['open'] : null) : ready ? null : ['next'];
  if (s.duel) return duelMove(s, pol);
  if (s.phase !== 'question' || s.vote || s.closing || s.players[s.me].ready || (s.active && s.active !== s.pair)) return null;
  const q = s.q, mine = s.me === s.subject, agree = typeof pol.agree === 'function' ? pol.agree(n, s) : pol.agree ?? true;
  const own = pol.answer?.(s, n);
  if (own !== undefined) return own;
  switch (q.kind) {
    case 'choice': case 'yesno':
      if (s.myAnswer != null || s.mode === 'blef' && mine) return null;
      return ['answer', '', String(agree ? 0 : s.me % 2)];
    case 'scale': return s.myAnswer == null ? ['answer', '', String(agree ? Math.round((q.max || 100) / 2) : s.me ? q.max || 100 : 0)] : null;
    case 'text': return s.myAnswer == null ? ['answer', '', agree || s.me === 0 ? 'słońce' : 'deszcz'] : null;
    case 'write': return mine ? ['answer', '', 'Pierogi\nSushi\nŻurek w chlebie'] : null;
    case 'finish': return mine ? ['answer', agree ? '0' : '1', 'psem sąsiadki'] : null;
    case 'draw': {
      if (mine) return null;
      if (!agree) return ['giveup'];
      const word = S[w.partner[n]]?.q?.text;
      return word && word !== q.text ? ['answer', '', word] : null;
    }
    case 'talk': return ['next'];
    case 'pick': return mine ? ['answer', '', pol.truth ? '0' : '1'] : null;
    case 'choose': return mine ? null : ['answer', '', '0'];
    case 'dare':
      if (q.options[0] === 'Finał' || q.options[0] === 'Kara') return ['next'];
      return mine ? null : ['answer', '', pol.pass && !s.noPass ? '1' : '0'];
  }
  return null;
}
// A duel: the first side is always right, the others every other time. pol.late: who judges waits until the time is up.
function duelMove(s, pol) {
  const d = s.duel, well = d.mine === 0 || d.sides[0].points % 2 === 0;
  if (d.stage === 'pause') return d.idle ? ['next'] : null;
  if (d.kind === 'wymien') return d.judge === d.mine && (d.stage === 'judge' || d.stage === 'play' && !pol.late) ? ['answer', '', '1:3000'] : null;
  if (d.stage !== 'play' || d.tap || d.sides[d.mine].done) return null;
  return ['answer', '', d.kind === 'szybko' ? '0:0' : d.kind === 'quiz' ? `${well ? s.q.options.findIndex(o => RIGHT.has(o)) : 0}:2000` : `${well ? 0 : -1}:2000`];
}
const states = async names => Object.fromEntries(await Promise.all(names.map(async n => [n, await st(n)])));
// Plays on until stop(states) holds; names: the phones that play.
async function auto(names, stop, pol = {}) {
  for (let step, since; since === undefined || Date.now() - since < 30000;) { // a game that stands still for that long is stuck
    const S = await states(names);
    if (stop(S)) return S;
    if (step !== S[names[0]].step) { step = S[names[0]].step; since = Date.now(); }
    const n = names.find(n => move(S[n], S, n, pol));
    if (n) await act(n, ...move(S[n], S, n, pol));
    else await sleep(80);
  }
  throw new Error('the game got stuck: ' + JSON.stringify(await st(names[0])).slice(0, 400));
}
const phase = (name, p) => until(name, s => s.phase === p, p);
const seated = () => EIGHT.filter(n => w.p[n]);
// the last screen of a game: everything before it opened and passed with Dalej
const over = S => S.a.phase === 'end' && S.a.end === 'koniec';
// before a game with points everybody says what for: here nothing
async function begin(by = 'a') {
  await until(by, s => ['stake', 'question'].includes(s.phase), 'start');
  if ((await st(by)).phase === 'stake') await auto(seated(), S => S[by].phase === 'question');
}
const again = async (names = ALL) => { // everybody wants a rematch
  await auto(names, over);
  for (const n of names) await act(n, 'again');
  await begin(names[0]);
};
// Configures and starts a game from the phone `by`, then waits for the first question.
async function game(mode, { tone = 'lekko', length = 'krotka', by = 'a' } = {}) {
  for (const [k, v] of [['mode', mode], ['tone', tone], ['length', length]]) if ((await st(by)).cfg[k] !== v) await act(by, 'config', k, v);
  if (!(await act(by, 'start'))) return false;
  await begin(by);
  await w.p.screen.locator('.topbar .pill, #race .race').first().waitFor();
}
// the menu of a phone: which game (0), its tone (1), its length and Start (2), or what is behind the gear
const menu = (name, page, settings = false) => w.p[name].evaluate(([page, settings]) => go(page, settings), [page, settings]);

const toMenu = async (by = 'a', names = ALL) => {
  if (!['lobby', 'end'].includes((await st(by)).phase)) await auto(names, S => S[by].phase === 'end');
  if ((await st(by)).phase === 'end') await act(by, 'quit');
  await phase(by, 'lobby');
};
// A screen that lasts only seconds is shot from a state caught on the way: a page of its own, cut off from the game, draws it at every size.
async function still(name, state) {
  const page = w.p[name + '-stop'] || await open(name + '-stop', isPhone(name) ? w.link : '/screen', { cut: true });
  await page.evaluate(s => show(s), state);
}
const stills = async (key, names = ['screen', ...ALL]) => {
  if (!w.caught[key]) return 'nie wypadło w tym wyścigu';
  for (const n of names) await still(n, w.caught[key][n]);
};
// Plays a duel to its end (or until all of `keys` are caught): the states of every page by "<task>-<stage>".
async function race(names, keys) {
  const caught = {};
  await auto(['screen', ...names], S => {
    const d = S.screen.duel, key = d && (S.screen.phase === 'reveal' ? 'koniec' : `${d.game || d.kind}-${d.stage}`);
    if (d && !caught[key] && names.every(n => S[n].step === S.screen.step)) caught[key] = S;
    return keys ? keys.every(k => caught[k]) : caught.koniec || S.a.phase === 'end';
  }, { late: !keys });
  return caught;
}
// the page whose player the round is about (draws, writes, does the dare), else the first one
const lead = async (names = ['a', 'b']) => {
  for (const n of names) {
    const s = await st(n);
    if (s.me === s.subject) return n;
  }
  return names[0];
};
const other = n => w.partner[n];

// ---- measuring ----
// Runs in the page. Returns violations as { kind, sel, detail }; vw/vh are the viewport as set (a mobile
// browser widens innerWidth to the content); factor: the page zoom, the targets and texts are that much larger.
const measure = ({ phone, vw, vh, factor, at }) => {
  const out = [], notes = { gradient: 0, picture: 0 };
  if ((phone ? last : prev)?.step !== at) return { out, notes }; // the game went on since the picture: this is the next screen, still coming in
  if (!phone) fit(); // the projector scales #app to the stage; what counts is the layout after that
  const sel = el => {
    const parts = [];
    for (let e = el; e && e !== document.body && parts.length < 4; e = e.parentElement) {
      let s = e.tagName.toLowerCase();
      if (e.id) { parts.unshift(s + '#' + e.id); break; }
      if (e.classList.length) s += '.' + [...e.classList].join('.');
      const same = e.parentElement ? [...e.parentElement.children].filter(x => x.tagName === e.tagName) : [];
      if (same.length > 1) s += `:nth-of-type(${same.indexOf(e) + 1})`;
      parts.unshift(s);
    }
    const t = (el.innerText || el.value || el.getAttribute('aria-label') || el.getAttribute('alt') || '').trim().replace(/\s+/g, ' ').slice(0, 24);
    return parts.join(' > ') + (t ? ` „${t}”` : '');
  };
  const add = (kind, el, detail) => out.push({ kind, sel: typeof el === 'string' ? el : sel(el), detail });
  // shown at all: rendered, not invisible, not hidden from people (aria-hidden icons, confetti)
  const shown = el => el.checkVisibility({ opacityProperty: true, visibilityProperty: true }) && !el.closest('[aria-hidden="true"], .confetti');
  // the part of the box that is not clipped away by a scrolling or clipping ancestor
  const visibleBox = (el, r = el.getBoundingClientRect(), from = el.parentElement) => {
    if (!r) return null;
    let x1 = r.left, y1 = r.top, x2 = r.right, y2 = r.bottom;
    for (let e = from; e && e !== document.documentElement; e = e.parentElement) {
      const cs = getComputedStyle(e);
      if (cs.overflowX !== 'visible' || cs.overflowY !== 'visible') {
        const p = e.getBoundingClientRect();
        x1 = Math.max(x1, p.left); y1 = Math.max(y1, p.top); x2 = Math.min(x2, p.right); y2 = Math.min(y2, p.bottom);
      }
    }
    return x2 - x1 > 1 && y2 - y1 > 1 ? { left: x1, top: y1, right: x2, bottom: y2 } : null;
  };
  const inScroller = el => { for (let e = el.parentElement; e; e = e.parentElement) if (/auto|scroll/.test(getComputedStyle(e).overflowX) && e !== document.documentElement && e !== document.body) return true; return false; };
  const posUp = (el, pos) => { for (let e = el; e; e = e.parentElement) if (getComputedStyle(e).position === pos) return true; return false; };
  const fixedUp = el => posUp(el, 'fixed');
  // a sticky bar (Start) floats over whatever scrolls under it: that depends on the scroll position, not the layout
  const scrolls = document.documentElement.scrollHeight > vh + 1;
  const stuck = el => scrolls && posUp(el, 'sticky');
  // an open dialog covers the rest on purpose: only what is in it counts
  const modal = [...document.querySelectorAll('[aria-modal="true"], #over:not(:empty)')].filter(shown).pop(); // #over: the 3-2-1 over the dimmed question
  const scope = modal || document.body;
  const all = [...scope.querySelectorAll('*'), ...(modal?.id === 'over' ? document.querySelectorAll('#foot *') : [])].filter(shown); // the line at the bottom stays above #over
  const texts = all.filter(el => [...el.childNodes].some(n => n.nodeType === 3 && n.textContent.trim()) && !['SCRIPT', 'STYLE', 'OPTION'].includes(el.tagName));
  const textBoxes = el => { // the text itself, line by line: a name wrapped onto the next line is no box spanning both lines
    const r = document.createRange(), out = [];
    for (const n of el.childNodes) {
      if (n.nodeType !== 3 || !n.textContent.trim()) continue;
      r.selectNodeContents(n);
      // the line box is taller than the letters (ascent and descent of the font): stacked lines touching are not overlapping text
      for (const b of r.getClientRects()) if (b.width) out.push({ left: b.left, top: b.top + b.height * .15, right: b.right, bottom: b.bottom - b.height * .15 });
    }
    return out;
  };

  // a value that was never there, printed as a word ("false" where nothing should be)
  for (const el of texts) for (const n of el.childNodes) {
    if (n.nodeType === 3 && /\b(undefined|null|NaN|false|true)\b|\[object /.test(n.textContent)) add('zla-wartosc', el, n.textContent.trim().slice(0, 40));
  }
  // sideways scrolling of the whole page, and the deepest elements that stick out
  const sw = document.documentElement.scrollWidth;
  if (sw > vw + 1) {
    const wide = all.filter(el => el.getBoundingClientRect().right > vw + 1 && !inScroller(el) && ![...el.children].some(c => c.getBoundingClientRect().right > vw + 1));
    add('przewijanie-poziome', wide[0] || 'html', `strona ma ${sw} px przy ekranie ${vw} px${wide.length > 1 ? ` (i ${wide.length - 1} innych)` : ''}`);
  }
  // a chart's label past the edge: what sticks out of an <svg> does not count to the page's width
  for (const el of all) if (el instanceof SVGTextElement && el.getBoundingClientRect().right > vw + 1) add('poza-ekranem', el, `x do ${Math.round(el.getBoundingClientRect().right)} przy szerokości ${vw}`);
  const rgba = c => { const m = c.match(/-?[\d.]+(e-?\d+)?/g)?.map(Number) || [0, 0, 0, 0], k = c.startsWith('color(') ? 255 : 1; return [m[0] * k, m[1] * k, m[2] * k, m[3] ?? 1]; }; // color-mix() is reported as color(srgb 0–1)
  // text cut off: a clipping box whose content is larger, an ellipsis, a line clamp
  for (const el of all) {
    const cs = getComputedStyle(el);
    const clips = /hidden|clip/.test(cs.overflowX + cs.overflowY) || cs.textOverflow === 'ellipsis' || cs.webkitLineClamp !== 'none';
    if (cs.textOverflow === 'ellipsis' || el.tagName === 'CANVAS' || !el.innerText?.trim()) continue; // an ellipsis is a chosen way to shorten
    const exceeds = (a, b) => a > b + Math.max(2, b * .02); // rounding of line heights is not a cut
    // a tile, a button, a panel: nothing in it sticks out of its background (what is pinned to a corner may)
    if (!/auto|scroll|hidden|clip/.test(cs.overflowX + cs.overflowY) && cs.display !== 'inline' && rgba(cs.backgroundColor)[3] > 0) {
      const r = el.getBoundingClientRect(), d = Math.max(2, r.height * .02);
      const b = [...[...el.children].filter(c => shown(c) && !/absolute|fixed/.test(getComputedStyle(c).position)).map(c => c.getBoundingClientRect()), ...textBoxes(el)]
        .find(b => b.width !== 0 && (b.left < r.left - d || b.right > r.right + d || b.top < r.top - d || b.bottom > r.bottom + d));
      if (b) add('wystaje', el, `treść ${[b.left, b.top, b.right, b.bottom].map(Math.round)} w ${[r.left, r.top, r.right, r.bottom].map(Math.round)}`);
    }
    if (!clips) continue;
    if (exceeds(el.scrollWidth, el.clientWidth) || exceeds(el.scrollHeight, el.clientHeight)) add('przyciety-tekst', el, `treść ${el.scrollWidth}x${el.scrollHeight} w ${el.clientWidth}x${el.clientHeight}`);
  }
  // overlapping: controls, texts and the QR code; never an element with its own descendant
  const controls = [...scope.querySelectorAll('button, a[href], input:not([type=hidden]), select, textarea, summary, label.btn, [role=button]')].filter(shown)
    .map(el => el.matches('input[type=radio], input[type=checkbox]') && el.closest('label') || el).filter((el, i, a) => a.indexOf(el) === i);
  const boxes = [...controls.map(el => [el, visibleBox(el)]), ...texts.filter(el => !el.closest('button, a, label.btn, summary')).flatMap(el => textBoxes(el).map(r => [el, visibleBox(el, r, el)])), // an ellipsis hides the rest
    ...[...scope.querySelectorAll('#qr, canvas')].filter(shown).map(el => [el, visibleBox(el)])].filter(([, b]) => b);
  for (let i = 0; i < boxes.length; i++) {
    for (let j = i + 1; j < boxes.length; j++) {
      const [a, ra] = boxes[i], [b, rb] = boxes[j];
      if (a.contains(b) || b.contains(a) || stuck(a) || stuck(b)) continue;
      const x = Math.min(ra.right, rb.right) - Math.max(ra.left, rb.left), y = Math.min(ra.bottom, rb.bottom) - Math.max(ra.top, rb.top);
      if (x > 2 && y > 2) add('nachodzenie', a, `na ${sel(b)} o ${Math.round(x)}x${Math.round(y)} px`);
    }
  }
  // controls off the screen or under something else
  const docH = document.documentElement.scrollHeight;
  for (const el of controls) {
    const r = el.getBoundingClientRect();
    if (!inScroller(el) && (r.left < -1 || r.right > vw + 1)) { add('poza-ekranem', el, `x ${Math.round(r.left)}–${Math.round(r.right)} przy szerokości ${vw}`); continue; }
    // a phone page scrolls down to what is below; the projector and anything fixed do not
    if ((!phone || fixedUp(el)) && (r.top < -1 || r.bottom > vh + 1) || r.bottom > docH + 1) { add('poza-ekranem', el, `y ${Math.round(r.top)}–${Math.round(r.bottom)} przy wysokości ${vh}`); continue; }
    if (getComputedStyle(el).pointerEvents === 'none') continue; // made inert on purpose (offline): taps go through it
    const b = visibleBox(el);
    if (!b || b.top < 0 || b.bottom > vh || b.left < 0 || b.right > vw) continue; // a check needs the middle on the screen
    const hit = document.elementFromPoint((b.left + b.right) / 2, (b.top + b.bottom) / 2);
    const ok = hit && (hit === el || el.contains(hit) || el.tagName === 'LABEL' && el.control === hit || hit.closest('label') === el || stuck(hit));
    if (!ok) add('zasloniety', el, `w środku jest ${hit ? sel(hit) : 'nic'}`);
  }
  // touch targets on a phone (16 colors in two rows are smaller on a narrow one)
  if (phone) for (const el of controls) {
    if (el.closest(':disabled') || el.matches(':disabled')) continue;
    const r = el.getBoundingClientRect();
    if (Math.min(r.width, r.height) * factor < (el.closest('.swatches') ? 30 : 43.5)) add('cel-dotyku', el, `${Math.round(r.width)}x${Math.round(r.height)} px`);
  }
  // text size and contrast
  const over = (top, bottom) => [0, 1, 2].map(i => top[i] * top[3] + bottom[i] * (1 - top[3])).concat(1);
  const lum = c => { const [r, g, b] = c.slice(0, 3).map(v => { v /= 255; return v <= .03928 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4; }); return .2126 * r + .7152 * g + .0722 * b; };
  // the projector's picture is 16:9 and fits the screen: a tall screen is as wide as the picture; whoever chose a smaller text with "-" got it
  const minText = phone ? 14 / factor : .022 * Math.min(vh, vw * .5625) * Math.min(1, +getComputedStyle(document.documentElement).getPropertyValue('--zoom') || 1);
  for (const el of texts) {
    const cs = getComputedStyle(el);
    const size = parseFloat(cs.fontSize) * (el instanceof SVGElement ? el.getScreenCTM().a : el.currentCSSZoom || 1); // a chart's text is drawn at the scale of its viewBox
    const least = phone && el.tagName === 'SMALL' ? 13 / factor : minText; // <small> is a caption: 13 px is enough
    if (size < least - .05 && (phone || !el.children.length)) add('tekst-maly', el, `${size.toFixed(1)} px, najmniej ${least.toFixed(1)}`);
    if (el.closest(':disabled') || rgba(cs.color)[3] === 0) continue; // an inactive control has no contrast requirement; a transparent color is text painted with its background
    // the background layers up to the first opaque one; a gradient counts with its average color, a picture is not measured
    const layers = [];
    let picture = false;
    for (let e = el; e; e = e.parentElement) {
      const bs = getComputedStyle(e), c = rgba(bs.backgroundColor);
      if (/url\(/.test(bs.backgroundImage)) { picture = true; break; }
      const stops = bs.backgroundImage === 'none' ? null : bs.backgroundImage.match(/(rgba?|color)\([^)]*\)/g)?.map(rgba);
      if (c[3] > 0 || stops) layers.push({ c, stops });
      if (c[3] >= 1) break;
    }
    if (picture) { notes.picture++; continue; }
    let bgs = [[255, 255, 255, 1]];
    for (const { c, stops } of layers.reverse()) {
      bgs = bgs.map(b => c[3] > 0 ? over(c, b) : b);
      if (stops) { bgs = bgs.map(b => { const m = stops.map(t => over(t, b)); return [0, 1, 2].map(i => m.reduce((a, c) => a + c[i], 0) / m.length).concat(1); }); notes.gradient++; } // a gradient counts with the average of its stops
    }
    const ratio = Math.min(...bgs.map(bg => { const [l1, l2] = [lum(over(rgba(cs.color), bg)), lum(bg)].sort((a, b) => b - a); return (l1 + .05) / (l2 + .05); }));
    const large = size * factor >= 24 || parseInt(cs.fontWeight) >= 700 && size * factor >= 18.66;
    if (ratio < (large ? 3 : 4.5)) add('kontrast', el, `${ratio.toFixed(2)}:1 (${cs.color} na ${bgs.length > 1 ? 'gradiencie' : `rgb(${bgs[0].slice(0, 3).map(Math.round)})`})`);
  }
  return { out, notes };
};

// ---- shooting ----
const violations = [], unreached = [];
let shots = 0, pictures = 0;
const SIZE = /^(\d+)x(\d+)$/;
// waits for the entrance animations (endless ones, like the waiting dots, never end) and for the moment a new screen ignores taps
// (the ring of a clock that is on never stops)
const settle = page => page.waitForFunction(() => !document.querySelector('.guard, #curtain') && document.getAnimations().every(a => a.playState !== 'running' || a.transitionProperty === 'stroke-dashoffset' || a.effect?.getComputedTiming().endTime === Infinity), null, { timeout: 7000, polling: 100 }).catch(() => {});
async function frame(page) { await page.evaluate(() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)))); }
// A second page that shows the same as `name` (the same phone id, or another projector) in another context.
async function mirror(name, ctx, route) {
  const src = w.p[name];
  const store = await src.evaluate(() => JSON.stringify(Object.entries(localStorage)));
  const context = await (isPhone(name) ? phones : browser).newContext({ ...(isPhone(name) ? phoneCtx : screenCtx), ...ctx });
  await context.addInitScript(s => { for (const [k, v] of JSON.parse(s)) localStorage.setItem(k, v); }, store);
  if (route) await context.route(...route);
  const page = await context.newPage();
  page.errs = [];
  await page.goto(src.url());
  await page.waitForFunction(phone => phone ? last.step !== undefined : prev, isPhone(name)); // the first state arrived
  return page;
}
async function snap(st_, name, size, o = {}) {
  let page = w.p[name], label = size, factor = 1, extra = null, env = o.env;
  const phone = isPhone(name);
  if (SIZE.test(size)) {
    const [, width, height] = size.match(SIZE).map(Number);
    await page.setViewportSize({ width, height });
  } else if (size === 'kb') { // the on-screen keyboard leaves 400 px of a 390x844 phone
    await page.setViewportSize({ width: 390, height: 400 });
    await page.locator(o.focus).first().focus();
    await page.locator(o.focus).first().scrollIntoViewIfNeeded();
    label = '390x400-klawiatura';
  } else if (size === 'zoom200') { // the browser zoomed to 200%: the page lays out in half the CSS pixels
    await page.setViewportSize({ width: 195, height: 422 });
    label = '390x844-zoom200';
    factor = 2;
  } else if (size === 'dpr3') {
    page = extra = await mirror(name, { deviceScaleFactor: 3 });
    label = phone ? '390x844-dpr3' : '1280x720-dpr3';
  } else if (/^z/.test(size)) { // the projector's +/- keys
    await page.setViewportSize({ width: 1280, height: 720 });
    const z = Number(size.slice(1));
    for (let i = 0; i < Math.round(Math.abs(z - 1) * 10); i++) await page.keyboard.press(z > 1 ? '+' : '-');
    label = `1280x720-zoom${z}`;
  }
  if (env === 'bezczcionek') {
    page = extra = await mirror(name, {}, ['**/*.ttf', r => r.abort()]);
    await page.setViewportSize(phone ? { width: 390, height: 844 } : { width: 1280, height: 720 });
  } else if (env === 'ruch') await page.emulateMedia({ reducedMotion: 'reduce' });
  else if (env === 'jasny') await page.emulateMedia({ colorScheme: 'light' });
  else if (env === 'kontrast') await page.emulateMedia({ forcedColors: 'active' });
  else if (env?.startsWith('font')) await page.evaluate(p => { document.documentElement.style.fontSize = p; }, env.slice(4) + '%');
  await frame(page).catch(() => {}); // a page still loading (slow network) has no frame to wait for
  if (!o.now) await settle(page);
  const vp = page.viewportSize();
  const file = `${st_.nr}-${st_.screen}-${st_.kase}${env ? '-' + env : ''}-${phone ? 'telefon-' + name : name.replace('screen', 'projektor')}-${label}.png`;
  const at = await page.evaluate(phone => (phone ? last : prev)?.step, phone).catch(() => {});
  await page.screenshot({ path: `${SHOTS}/${file}` });
  shots++;
  const { out, notes } = await page.evaluate(measure, { phone, vw: vp.width, vh: vp.height, factor, at }).catch(e => ({ out: [{ kind: 'bez-pomiaru', sel: 'html', detail: e.message.split('\n')[0] }], notes: { picture: 0 } }));
  pictures += notes.picture;
  // the same problem on every row of a list is one finding: grouped by kind and selector without positions and texts
  const groups = new Map();
  for (const v of out) {
    const k = v.kind + ' ' + v.sel.replace(/:nth-of-type\(\d+\)/g, '').replace(/ „.*$/, '');
    groups.set(k, [...(groups.get(k) || []), v]);
  }
  for (const [, [v, ...more]] of groups) report(st_, v.kind, `${v.sel}: ${v.detail}${more.length ? ` (i ${more.length} podobnych)` : ''}`, file);
  if (extra) await extra.context().close();
  if (/^z/.test(size)) await page.keyboard.press('0');
  if (env && env !== 'bezczcionek') {
    await page.emulateMedia({ reducedMotion: null, colorScheme: null, forcedColors: null });
    await page.evaluate(() => { document.documentElement.style.fontSize = ''; });
  }
}
function report(st_, kind, what, file) {
  violations.push({ kind, screen: st_.screen, what, file });
  console.log(`  ✗ ${kind} ${what} [${file}]`);
}
// browser errors since the last step; refused requests and lost connections are expected where a step provokes them
function errors(st_) {
  for (const [name, p] of Object.entries(w?.p || {})) {
    for (const e of p.errs.splice(0)) {
      if (st_.net && /ERR_|Failed to load resource|net::/.test(e) || st_.refused && /status of 4\d\d/.test(e)) continue;
      report(st_, 'konsola', `${name}: ${e}`, '-');
    }
  }
}
async function run(st_, shoot) {
  const reason = await st_.go();
  if (typeof reason === 'string') {
    unreached.push(`${st_.nr} ${st_.id}: ${reason}`);
    console.log(`– ${st_.nr} ${st_.id}: nieosiągnięty (${reason})`);
  } else if (shoot) {
    console.log(`● ${st_.nr} ${st_.id}`);
    const list = typeof st_.shots === 'function' ? await st_.shots() : st_.shots;
    for (const [name, sizes, o = {}] of list) {
      for (const size of sizes) await snap(st_, name, size, { ...o, env: undefined });
      for (const env of o.env || []) await snap(st_, name, isPhone(name) ? '390x844' : '1280x720', { ...o, env });
    }
  }
  errors(st_);
}

// ---- the scenarios ----
const ALL = ['a', 'b'];
const both = (sizesA, sizesB = sizesA, o = {}) => [['a', sizesA, o], ['b', sizesB, o]];
// n characters without a space, the longest word a field can hold
const word = n => [...'Konstantynopolitańczykowianeczkaowskiegoprzedwczorajszegoniedźwiedzia'.repeat(2)].slice(0, n).join('');
const NAMES = { long: 'Konstantynopolitańcz', rtl: 'فاطمة الزهراء' }; // 20 characters (the limit), right to left

// 1. Joining: the QR code, the name form, every way a phone can be turned away.
flow('wejscie', () => world(),
  step('projektor', 'pusty', async () => {}, [['screen', [...SCREENS, ...ZOOM]]]),
  step('dolacz', 'formularz', () => open('x', w.link, { hint: true }), [['x', [...PHONES, 'kb', ...EXTRA], { focus: '#name' }]]),
  step('dolacz', 'obcy-bez-kodu', async () => {
    await open('y', '/play');
    await join('y', 'Obcy');
  }, [['y', PHONE]], { refused: true }),
  step('dolacz', 'zly-kod', async () => {
    await open('z', '/j/zlykod');
    await join('z', 'Obcy');
  }, [['z', ONE]], { refused: true }),
  step('dolacz', 'imie-za-dlugie', async () => {
    // the field stops at 20 characters; without it the game must still refuse the 21st
    await w.p.x.evaluate(() => document.getElementById('name').removeAttribute('maxlength'));
    const err = await join('x', 'Konstantynopolitańczy');
    if (!err) throw new Error('the game took a 21-character name');
    console.log('  ✔ serwer odrzucił imię z 21 znaków');
  }, [['x', ONE]], { refused: true }),
  step('lobby', 'jedna-osoba', async () => {
    w.partner = { a: 'b', b: 'a' };
    if (await join('a', NAMES.long, { form: 'm', hint: true })) throw new Error('could not join');
  }, [['a', PHONE], ['screen', SCREEN]]),
  step('lobby', 'podpowiedz-pelny-ekran', async () => {
    await w.p.a.getByText('Pełny ekran').waitFor();
  }, [['a', ['320x480', '390x844']]]),
  step('lobby', 'jedna-para', async () => {
    await w.p.a.getByRole('button', { name: 'Zamknij podpowiedź' }).click();
    await join('b', NAMES.rtl, { form: 'f' });
    await until('a', s => s.players.length === 2 && s.players.every(p => p.online), 'both players');
  }, [['a', [...PHONES, ...EXTRA], { env: ENV }], ['b', PHONE], ['screen', [...SCREENS, ...ZOOM, 'dpr3'], { env: ENV }]]),
  step('lobby', 'ustawienia', () => w.p.a.getByRole('button', { name: 'Ustawienia' }).click(), [['a', [...PHONES, ...EXTRA]]]),
  step('lobby', 'arkusz-gracza', async () => {
    await w.p.a.getByRole('button', { name: 'Zmień imię lub kolor' }).click();
    await w.p.a.locator('#join:visible').waitFor();
  }, [['a', PHONE, { focus: '#name' }]]),
  step('dolacz', 'trzeci-do-pary', async () => {
    await w.p.a.locator('#cancelEdit').click();
    const err = await join('c', 'Trzeci');
    if (!/komplecie/.test(err)) throw new Error('a third phone got into a full couple: ' + err);
  }, [['c', ONE]], { refused: true }),
  step('dolacz', 'to-samo-imie', async () => {
    // a partner with the same name (also in other letter case) is taken for the same person on a new phone
    await closePage('c');
    const err = await join('c', NAMES.long.toUpperCase(), { pair: 0 });
    if (!/innym telefonie|komplecie/.test(err)) throw new Error('same name: ' + err);
  }, [['c', ONE]], { refused: true }),
  step('lobby', 'oboje-to-samo-imie', async () => 'gra odrzuca drugie imię w parze, także różne tylko wielkością liter (ErrTaken); zrzut odmowy: dolacz-to-samo-imie'),
  step('lobby', 'powrot-po-imieniu-nowy-telefon', async () => 'miejsce zwalnia się dopiero 2 min po rozłączeniu (seatHold); powrót przez odświeżenie: lobby-powrot-odswiezenie'),
  step('lobby', 'powrot-odswiezenie', async () => {
    await closePage('c');
    await w.p.a.reload();
    await w.p.a.locator('main.in').waitFor();
  }, [['a', ONE]]),
  step('lobby', 'rozlaczony-partner', async () => {
    await offline('b', true);
    await until('a', s => s.players[1 - s.me] && !s.players[1 - s.me].online, 'partner offline');
    await w.p.screen.locator('.slot.off').waitFor();
  }, [['a', PHONE], ['b', ONE], ['screen', SCREEN]], { net: true }),
  step('lobby', 'menu-ton', async () => {
    await offline('b', false);
    await until('a', s => s.players.every(p => p.online), 'partner back');
    await w.p.a.locator('.menu .mix').click();
    await w.p.a.locator('.menu.tones').waitFor();
  }, [['a', [...PHONES, ...EXTRA]]], { net: true }),
  step('lobby', 'menu-mix', async () => {
    await w.p.a.locator('.menu.tones button').first().click();
    await w.p.a.locator('.mixlist').waitFor();
  }, [['a', [...PHONES, ...EXTRA]], ['screen', WIDE]]),
  step('lobby', 'mix-wylaczony', async () => { // every mode at zero: nothing to start
    for (const m in (await st('a')).mix) await act('a', 'config', 'mix', m + ':0');
    await until('a', s => Object.values(s.mix).every(n => n === 0), 'an empty mix');
    if (await w.p.a.locator('.btn.start').isEnabled()) throw new Error('Start with no rounds at all');
  }, [['a', ONE], ['screen', WIDE]]),
  step('lobby', 'menu-dlugosc', async () => {
    for (const [m, n] of Object.entries((await st('b')).mix)) if (!n) await act('a', 'config', 'mix', m + (m === 'pojedynek' ? ':1' : ':2'));
    await act('a', 'config', 'mode', 'wyzwania');
    await act('a', 'config', 'tone', 'ostro');
    await menu('a', 2);
  }, [['a', [...PHONES, ...EXTRA]], ['screen', WIDE]]),
  ['krotka', 'srednia', 'dluga'].map(l => step('lobby', 'dlugosc-' + l, () => act('a', 'config', 'length', l), [['a', ONE], ['screen', WIDE]])),
  step('lobby', 'menu-pojedynek', () => act('a', 'config', 'mode', 'pojedynek'), [['a', PHONE], ['screen', SCREEN]]),
  step('lobby', 'gadzety-wszystkie', async () => {
    for (const g of ['wiazanie', 'opaska', 'zabawki', 'wosk']) await act('a', 'config', 'gear', g);
    await until('a', s => s.gear?.length === 4, 'all gear');
    await menu('a', 0, true);
  }, [['a', PHONE]]),
  step('stawka', 'wybor', async () => {
    await act('a', 'config', 'mode', 'skala');
    await act('a', 'config', 'tone', 'lekko');
    await act('a', 'start');
    await phase('a', 'stake');
  }, [['a', [...PHONES, ...EXTRA], { env: ['font200'] }], ['screen', SCREENS]]),
  step('stawka', 'najdluzsza', async () => {
    await w.p.a.locator('[name=stake]').fill(word(80));
    const status = await post('a', '/api/act', { act: 'stake', value: 'x'.repeat(81), step: (await st('a')).step });
    if (status < 400) throw new Error('the game took an 81-character stake');
    console.log('  ✔ serwer odrzucił stawkę z 81 znaków');
  }, [['a', [...PHONE, 'kb'], { focus: '[name=stake]' }]], { refused: true }),
  step('stawka', 'ustalona', async () => {
    await w.p.a.getByRole('button', { name: 'Dodaj' }).click();
    await until('a', s => s.players[s.me].ready, 'the stake taken');
  }, [['a', PHONE], ['screen', SCREEN]]),
  step('lobby', 'po-stawce', async () => { await act('a', 'quit'); await act('b', 'quit'); await phase('a', 'lobby'); }, [['a', ONE]]),
  step('lobby', 'trzy-projektory', async () => {
    await open('screen2', '/screen');
    await open('screen3', '/screen');
  }, [['screen', WIDE], ['screen2', ['1920x1080']], ['screen3', ['800x480']]]),
);

// 2. Bots: alone with one, a couple of bots, four couples filled up with bots.
flow('boty', () => world(),
  step('lobby', 'sama-z-botem', async () => {
    await join('a', 'Ola', { form: 'f' });
    await act('a', 'bot');
    await until('a', s => s.players.length === 2, 'bot');
  }, [['a', PHONE], ['screen', SCREEN]]),
  step('lobby', 'para-botow', async () => {
    await act('a', 'botpair');
    await until('a', s => s.pairs.length === 2, 'bot couple');
  }, [['a', ONE], ['screen', SCREEN]]),
  step('lobby', '4-pary-z-botami', async () => {
    for (const [n, pair] of [['c', 2], ['e', 3]]) {
      await join(n, n === 'c' ? 'Kasia' : 'Ewa', { pair });
      await act(n, 'bot');
    }
    await until('a', s => s.pairs.length === 4 && s.pairs.every(p => p.players.length === 2), 'four couples');
  }, [['a', PHONE], ['c', ONE], ['screen', SCREENS]]),
  step('pytanie', 'boty-4-pary', async () => {
    await game('wolisz', { by: 'a' });
  }, [['screen', SCREEN], ['a', ONE]]),
  step('koniec', 'boty-4-pary', async () => {
    await auto(['a', 'c', 'e'], over);
  }, [['screen', SCREEN], ['a', ONE]]),
);

// 3. Several couples: names at the edges, rankings tied on top and all zero, taking turns, dropped phones.
const EDGE_NAMES = [['Ł', NAMES.long.toUpperCase()], ['😀😎🔥', '👨‍👩‍👧‍👦🇵🇱🏳️‍🌈'], ['Z̷a̶l̸g̵o̴ Żółć', '王小明'], [NAMES.rtl, '<b>&amp;</b>']];
flow('pary', () => world(),
  step('lobby', '2-pary', async () => {
    for (let i = 0; i < 4; i++) {
      w.partner[EIGHT[2 * i]] = EIGHT[2 * i + 1];
      w.partner[EIGHT[2 * i + 1]] = EIGHT[2 * i];
    }
    for (let i = 0; i < 4; i++) for (const s of [0, 1]) if (i < 2) await join(EIGHT[2 * i + s], EDGE_NAMES[i][s], { pair: i, form: s ? 'f' : 'm' });
    await until('screen', s => s.pairs.length === 2 && s.pairs.every(p => p.players.length === 2), 'two couples');
  }, [['screen', SCREENS], ['a', ONE]]),
  step('lobby', '3-pary', async () => {
    for (const s of [0, 1]) await join(EIGHT[4 + s], EDGE_NAMES[2][s], { pair: 2 });
    await until('screen', s => s.pairs.length === 3 && s.pairs.every(p => p.players.length === 2), 'three couples');
  }, [['screen', SCREEN]]),
  step('lobby', '4-pary-imiona-skrajne', async () => {
    for (const s of [0, 1]) await join(EIGHT[6 + s], EDGE_NAMES[3][s], { pair: 3 });
    await until('screen', s => s.pairs.length === 4 && s.pairs.every(p => p.players.length === 2), 'four couples');
  }, [['screen', [...SCREENS, ...ZOOM]], ['a', [...PHONE, ...EXTRA], { env: ['font200'] }], ['h', ONE]]),
  step('lobby', 'ton-bez-ostro', async () => {
    await menu('a', 1);
    if (await w.p.a.getByRole('button', { name: /^Ostro/ }).count()) throw new Error('Ostro offered with guests at the table');
  }, [['a', PHONE]]),
  step('lobby', 'gracze-w-wielu-parach', () => menu('a', 0, true), [['a', PHONE]]),
  step('lobby', 'to-samo-imie-w-dwoch-parach', async () => {
    // a rename keeps the seat: only a new phone is checked against the names in its couple
    await w.p.f.evaluate(() => { me.name = 'Ł'; return join(); });
    await w.p.h.evaluate(() => { me.name = 'ł'; return join(); });
    await until('screen', s => s.pairs.flatMap(p => p.players).filter(p => p.name.toLowerCase() === 'ł').length === 3, 'renamed');
  }, [['screen', SCREEN]]),
  step('pytanie', '4-pary', () => game('wolisz'), [['screen', SCREENS], ['a', PHONE]]),
  step('pytanie', '4-pary-czekanie-na-pary', async () => {
    for (const n of ['a', 'b', 'c', 'd']) await act(n, 'answer', '', '0');
    await until('a', s => s.myAnswer != null, 'answered');
  }, [['screen', SCREEN], ['a', ONE]]),
  step('wynik', '4-pary-ranking', async () => {
    await auto(EIGHT, S => S.a.phase === 'reveal');
    await w.p.screen.locator('.ranking').waitFor();
  }, [['screen', SCREENS], ['a', ONE]]),
  step('koniec', 'ranking-remis-na-szczycie', async () => {
    await auto(EIGHT, S => S.a.phase === 'end');
    await w.p.screen.getByText('Remis na szczycie').waitFor({ timeout: 5000 }).catch(() => {});
  }, [['screen', SCREENS], ['a', PHONE], ['h', ONE]]),
  step('koniec', 'ranking-same-zera', async () => {
    await auto(EIGHT, over);
    await again(EIGHT);
    await auto(EIGHT, over, { agree: false });
  }, [['screen', SCREEN], ['a', ONE]]),
  // eight phones and four pawns on the track
  step('pojedynek', '4-pary', async () => {
    await toMenu('a', EIGHT);
    await game('pojedynek');
    w.caught = await race(EIGHT, ['quiz-play', 'quiz-result']);
  }),
  step('pojedynek', '4-pary-quiz', () => stills('quiz-play', ['screen', 'a']), [['screen-stop', SCREENS], ['a-stop', PHONE]]),
  step('pojedynek', '4-pary-wynik', () => stills('quiz-result', ['screen', 'a']), [['screen-stop', SCREENS], ['a-stop', PHONE]]),
  step('rysowanie', 'kolejka-par', async () => {
    await act('a', 'quit');
    for (const n of EIGHT.slice(1)) if ((await st('a')).phase !== 'lobby') await act(n, 'quit');
    await phase('a', 'lobby');
    await game('rysowanie');
    const S = await states(EIGHT);
    if (!EIGHT.some(n => S[n].active && S[n].active !== S[n].pair)) return 'no couple waiting for its turn';
  }, async () => {
    const S = await states(EIGHT), watcher = EIGHT.find(n => S[n].active !== S[n].pair);
    return [['screen', SCREEN], [watcher, PHONE]];
  }),
  step('lobby', 'wszyscy-rozlaczeni-poza-jednym', async () => {
    await act('a', 'quit');
    await act('b', 'quit');
    await until('a', s => s.phase === 'lobby', 'lobby', 8000).catch(async () => { for (const n of EIGHT.slice(1)) await act(n, 'quit'); await phase('a', 'lobby'); });
    for (const n of EIGHT.slice(1)) await offline(n, true);
    await until('screen', s => s.pairs.flatMap(p => p.players).filter(p => p.online).length === 1, 'one online');
  }, [['screen', SCREENS], ['a', PHONE]], { net: true }),
);

// 4. Every mode at its edges: the fixture packs only (the built-in questions are banned), the longest names.
// the usual round of a mode where both answer: question, one answered, the 3-2-1, a hit, a miss, the last round, the end
// the modes where each phone answers on its own (the rest: one writes, draws or reads aloud), and those with a result screen
const SEPARATE = ['wolisz', 'kto', 'nigdy', 'znasz', 'skala', 'szacowanie', 'telepatia', 'tak'];
const NO_REVEAL = ['tak', 'rozmowy'];
const roundSteps = mode => [
  step(mode, 'pytanie', async () => { await toMenu(); await game(mode); }, async () => [['screen', SCREENS], [await lead(), [...PHONES, 'dpr3']], [other(await lead()), PHONE]]),
  step(mode, 'odpowiedz-oddana', async () => {
    const S = await states(ALL), n = ALL.find(n => move(S[n], S, n, {}));
    if (!n || !['choice', 'yesno', 'scale', 'text'].includes(S[n].q.kind)) return 'w tym trybie nikt nie odpowiada osobno';
    await act(n, ...move(S[n], S, n, {}));
    w.answered = n;
  }, async () => [[w.answered, PHONE], [other(w.answered), ONE], ['screen', SCREEN]]),
  step(mode, 'odliczanie', async () => { // everybody answered: 3 s to change your mind
    await auto(ALL, S => S.a.closing || S.a.phase !== 'question' || S.a.round > 1);
    if (!(await st('a')).closing) return 'tryb bez odliczania';
  }, [['a', ONE, { now: true }], ['screen', WIDE, { now: true }]]),
  step(mode, 'wynik-trafiony', async () => {
    await auto(ALL, S => S.a.phase === 'reveal');
    await phase('screen', 'reveal');
  }, [['screen', SCREENS], ['a', PHONE]]),
  step(mode, 'ostatnia-runda', async () => {
    await auto(ALL, S => S.a.phase === 'question' && S.a.round === S.a.rounds || S.a.phase === 'end');
    if ((await st('a')).phase === 'end') return 'ostatnia runda minęła bez pytania';
  }, [['screen', WIDE], ['a', ONE]]),
  step(mode, 'wynik-pudlo', async () => {
    if ((await st('a')).phase === 'end') return 'gra już się skończyła';
    await auto(ALL, S => S.a.phase !== 'question', { agree: false });
    if ((await st('a')).phase !== 'reveal') return 'tryb bez odsłaniania wyniku';
    await phase('screen', 'reveal');
  }, [['screen', SCREEN], ['b', ONE]]),
  step(mode, 'koniec', () => auto(ALL, over), [['screen', SCREENS], ['a', PHONE], ['b', ONE]]),
].filter(s => (SEPARATE.includes(mode) || s.kase !== 'odpowiedz-oddana') && (!NO_REVEAL.includes(mode) || !/wynik/.test(s.kase)) && (!['rozmowy', 'rysowanie'].includes(mode) || s.kase !== 'odliczanie'));
// a finished game shows up in the statistics and the profile
// what the projector shows from the menu (statistics, profile, list, letters): toggled as the phone's button does
// (a projector that fails to draw it is shot as it is: the exception is reported with the step)
const show = async (what, title) => {
  await menu('a', 0);
  await act('a', what);
  await w.p.screen.getByText(title).first().waitFor({ timeout: 5000 }).catch(() => {});
};
const hide = (what, title) => async () => {
  await act('a', what);
  await w.p.screen.getByText(title).first().waitFor({ state: 'detached' });
};
// a couple with the longest names there can be
const duo = (name, ...steps) => flow(name, async () => {
  await world({ edge: true });
  w.partner = { a: 'b', b: 'a' };
  await join('a', NAMES.long, { form: 'm' });
  await join('b', NAMES.rtl, { form: 'f' });
  await until('a', s => s.players.length === 2 && s.players.every(p => p.online), 'both players');
}, ...steps);
duo('tryby',
  step('lobby', 'imiona-najdluzsze', () => {}, [['screen', SCREEN], ['a', ONE]]),
  step('statystyki', '0-gier', async () => {
    await menu('a', 0, true);
    if (await w.p.a.getByRole('button', { name: 'Statystyki' }).count()) throw new Error('stats offered with no game played');
    return 'bez żadnej gry przycisk statystyk jest ukryty (hasStats); sprawdzone, że go nie ma';
  }),
  step('lista-tak', 'pusta', async () => 'pusta lista nie ma przycisku pokazania (listLen 0)'),
  step('profil', 'brak-rund', async () => 'bez żadnej rundy przycisk profilu jest ukryty (hasProfile)'),
  roundSteps('wolisz'),
  step('kapsula', 'pisanie-listu', async () => {
    if (!(await w.p.a.getByLabel('List do Was za rok').count())) return 'kapsuła pokazuje się raz dziennie po pierwszej grze';
    await w.p.a.getByLabel('List do Was za rok').fill([...'Za rok 🔥 '.repeat(25)].slice(0, 200).join('')); // 200 characters, the limit
    const status = await post('a', '/api/act', { act: 'letter', value: 'x'.repeat(201) });
    if (status < 400) throw new Error('the game took a 201-character letter');
    console.log('  ✔ serwer odrzucił list z 201 znaków');
  }, [['a', [...PHONE, 'kb'], { focus: '#app textarea' }]], { refused: true }),
  step('statystyki', '1-gra', async () => {
    await toMenu();
    await show('stats', 'Wasze statystyki');
  }, [['screen', SCREENS]]),
  step('profil', 'pusty', async () => {
    await hide('stats', 'Wasze statystyki')();
    await show('profile', 'Profil pary');
  }, [['screen', SCREEN]]),
  step('menu', 'po-profilu', hide('profile', 'Profil pary')),
  step('koniec', 'zgodnosc-100', async () => {
    await toMenu();
    await game('wolisz');
    await auto(ALL, S => S.a.end === 'zgodnosc');
  }, [['screen', SCREEN]]),
  step('koniec', 'zgodnosc-0', async () => {
    await toMenu();
    await game('wolisz');
    await auto(ALL, S => S.a.end === 'zgodnosc', { agree: false });
  }, [['screen', SCREEN]]),
  ['kto', 'nigdy', 'znasz'].map(m => roundSteps(m)).flat(),
  step('rocznica', 'pytanie', async () => {
    await toMenu();
    if (await game('rocznica') === false) return 'za mało wspólnej historii';
  }, [['screen', SCREENS], ['a', ONE]]),
  step('rocznica', 'wynik-z-przeszloscia', async () => {
    await auto(ALL, S => S.a.phase === 'reveal');
    await phase('screen', 'reveal');
  }, [['screen', SCREEN]]),
  step('rocznica', 'koniec', () => auto(ALL, over), [['screen', SCREENS], ['a', ONE]]),
);
duo('tryby-suwaki',
  ['skala', 'szacowanie', 'telepatia', 'tak', 'rozmowy'].map(m => roundSteps(m)).flat(),
  step('skala', 'koniec-remis-0-0', async () => {
    await toMenu();
    await game('skala');
    await auto(ALL, S => S.a.phase === 'end', { agree: false });
  }, [['screen', SCREENS], ['a', ONE]]),
  step('telepatia', 'slowa-najdluzsze', async () => {
    await toMenu();
    await game('telepatia');
    const long = 'Konstantynopolitańczykowianecz'; // 30, the limit
    if (await post('a', '/api/act', { act: 'answer', value: long + 'k', step: (await st('a')).step }) < 400) throw new Error('the game took a 31-character word');
    console.log('  ✔ serwer odrzucił słowo z 31 znaków');
    await w.p.a.locator('#word').fill(long);
    await act('a', 'answer', '', long);
    await act('b', 'answer', '', long.toUpperCase());
    await phase('a', 'reveal');
    await phase('screen', 'reveal');
  }, [['screen', SCREENS], ['b', ONE]], { refused: true }),
);
duo('tryby-tworcze',
  roundSteps('blef'),
  roundSteps('rysowanie'),
  step('blef', 'pisanie', async () => {
    await toMenu('a');
    await game('blef');
    w.writer = await lead();
  }, async () => [[other(w.writer), PHONE]]),
  // both kinds of a bluff, at the limit of what one may write: three answers, and one end of a sentence
  ['write', 'finish'].flatMap(kind => [
    step('blef', kind + '-formularz', async () => {
      const found = () => auto(ALL, S => S.a.q?.kind === kind || S.a.phase === 'end');
      if ((await found()).a.phase === 'end') { // the two cards of the pack come in random order
        await toMenu();
        await game('blef');
        await found();
      }
      w.writer = await lead();
    }, async () => [[w.writer, [...PHONES, 'kb'], { focus: '[name=st]' }], ['screen', SCREENS]]),
    step('blef', kind + '-najdluzsze', async () => {
      const p = w.p[w.writer], long = word(60), texts = kind === 'write' ? [long, 'Zjadłem kiedyś rybę fugu, która mogła mnie zabić od razu!!', [...long].reverse().join('')] : [long];
      if (await post(w.writer, '/api/act', { act: 'answer', key: '0', value: [word(61), 'b', 'c'].slice(0, texts.length).join('\n'), step: (await st(w.writer)).step }) < 400) throw new Error('the game took a 61-character bluff');
      console.log('  ✔ serwer odrzucił odpowiedź Blefu z 61 znaków');
      for (const [i, s] of texts.entries()) await p.locator('[name=st]').nth(i).fill(s);
      await p.getByRole('button', { name: kind === 'write' ? 'Gotowe' : 'To ściema' }).click();
      await until(other(w.writer), s => s.q?.kind === 'choice', 'the bluff');
    }, async () => [['screen', SCREENS], [other(w.writer), PHONE]], { refused: true }),
    step('blef', kind + '-wynik', async () => {
      await act(other(w.writer), 'answer', '', '1');
      await phase('a', 'reveal');
      await phase('screen', 'reveal');
    }, [['screen', SCREENS]]),
  ]),
  step('rysowanie', 'pusty-rysunek', async () => {
    await toMenu();
    await game('rysowanie');
    w.drawer = await lead();
  }, async () => [[w.drawer, PHONES], [other(w.drawer), [...PHONE, 'kb'], { focus: '#word' }], ['screen', SCREENS]]),
  step('rysowanie', 'gesty-rysunek', async () => {
    if ((await st('a')).phase !== 'question') { // the clock ran out while the shots before were taken
      await toMenu();
      await game('rysowanie');
      w.drawer = await lead();
    }
    const p = w.p[w.drawer], box = await p.locator('canvas.pad').boundingBox();
    for (let i = 0; i < 12; i++) { // strokes on the phone's own pad...
      await p.mouse.move(box.x + box.width * Math.random(), box.y + box.height * Math.random());
      await p.mouse.down();
      for (let k = 0; k < 8; k++) await p.mouse.move(box.x + box.width * Math.random(), box.y + box.height * Math.random(), { steps: 3 });
      await p.mouse.up();
    }
    // ...and the rest straight to the game, up to its limit of 12000 numbers in a drawing
    await p.evaluate(async () => {
      for (let i = 0; i < 70; i++) {
        const pts = Array.from({ length: 200 }, () => Math.round(Math.random() * 1000));
        await act('draw', Math.random().toString(36).slice(2, 10) + '|new:' + (i % PALETTE.length), pts.join(','));
      }
    });
    await act(other(w.drawer), 'answer', '', 'na pewno nie to');
    await act(other(w.drawer), 'answer', '', 'Konstantynopolitańczykowianecz');
    await w.p.screen.getByText('na pewno nie to').waitFor();
  }, async () => [[w.drawer, [...PHONE, '568x320', '1024x768']], [other(w.drawer), ONE], ['screen', SCREENS]], { refused: true }),
  step('rysowanie', 'po-zgadnieciu', async () => {
    await auto(ALL, S => S.a.phase === 'reveal');
  }, [['screen', SCREEN], ['a', ONE]]),
);
duo('wieczor',
  // an evening for the longest stakes there can be, then its end screen by screen
  step('mix', 'pytanie', async () => {
    await toMenu();
    for (const m in (await st('a')).mix) await act('a', 'config', 'mix', m + (m === 'pojedynek' ? ':0' : ':1'));
    await act('a', 'config', 'mode', 'mix');
    await act('a', 'start');
    await phase('a', 'stake');
    await act('a', 'stake', '', word(80));
    await act('b', 'stake', '', 'Śniadanie do łóżka w sobotę, z kawą i świeżymi rogalikami z piekarni na rogu ul.');
    await phase('a', 'question');
  }, [['screen', SCREEN], ['a', ONE]]),
  step('mix', 'koperta', () => auto(ALL, S => S.a.phase === 'end', { agree: (n, s) => s.round % 3 > 0 }), async () => [['screen', SCREENS], ['a', PHONE], ['b', PHONE]]),
  step('mix', 'koperta-bez-telefonu', async () => { // the line about the lost phones stays clear of it
    const s = await st('screen'), off = ps => ps.map(p => ({ ...p, online: false }));
    await still('screen', { ...s, players: off(s.players), pairs: s.pairs.map(p => ({ ...p, players: off(p.players) })) });
  }, [['screen-stop', SCREENS]]),
  step('mix', 'nagroda', async () => {
    await auto(ALL, S => S.a.end === 'wygrana' && !S.a.sealed);
    w.prize = await until('screen', s => s.end === 'wygrana' && !s.sealed, 'the prize');
  }, [['screen', SCREENS], ['a', PHONE]]),
  step('mix', 'nagroda-remis', () => still('screen', { ...w.prize, winner: -1, stakes: [word(80), 'Śniadanie do łóżka'] }), [['screen-stop', SCREENS]]),
  step('mix', 'zgodnosc', () => auto(ALL, S => S.a.end === 'zgodnosc'), [['screen', SCREENS], ['a', ONE]]),
  step('mix', 'pogadanie', () => auto(ALL, S => S.a.end === 'pogadanie'), [['screen', SCREENS], ['a', ONE]]),
  step('mix', 'koniec', () => auto(ALL, over), [['screen', SCREENS], ['a', PHONE]]),
  step('lobby', 'do-odebrania', async () => {
    await toMenu();
    await w.p.a.locator('.prizes summary').click();
  }, [['a', PHONES]]),
);
duo('pojedynek',
  // The duel: no screen of it lasts long, so its states are caught on the way and shot from pages cut off from the game.
  step('pojedynek', 'wyscig', async () => {
    await game('pojedynek');
    w.caught = await race(ALL);
    // a race has only some of the small games in it: the others are drawn from the states of one that was
    for (const stage of ['play', 'result']) {
      const S = ['serce', 'policz', 'inny', 'stoper'].map(g => w.caught[`${g}-${stage}`]).find(Boolean);
      for (const game of ['serce', 'policz', 'inny', 'stoper']) w.caught[`${game}-${stage}`] ||= Object.fromEntries(Object.entries(S).map(([n, s]) => [n, { ...s, duel: { ...s.duel, game } }]));
    }
  }),
  ['quiz-start', 'quiz-play', 'quiz-result', 'szybko-play', 'szybko-result', 'wymien-start', 'wymien-play', 'wymien-judge', 'wymien-result', 'serce-play', 'serce-result',
    'policz-play', 'inny-play', 'stoper-play', 'stoper-result', 'koniec'].map(k => step('pojedynek', k, () => stills(k), [['screen-stop', k === 'quiz-play' ? SCREENS : SCREEN], ['a-stop', /play/.test(k) ? PHONES : ONE], ['b-stop', ONE]])),
  step('pojedynek', 'przerwa', async () => {
    await toMenu();
    await game('pojedynek');
    await offline('b', true);
    await until('a', s => s.duel?.stage === 'pause', 'pause', 40000); // the task that is on goes to its end first
  }, [['screen', SCREEN], ['a', ONE]], { net: true }),
  step('pojedynek', 'po-przerwie', async () => {
    await offline('b', false);
    await until('a', s => s.duel && s.duel.stage !== 'pause', 'the race goes on');
    await act('a', 'quit');
    await act('b', 'quit');
    await phase('a', 'lobby');
  }, [], { net: true }),
);
duo('wyzwania',
  // Wyzwania: truth, the clock, a secret dare, every penalty, the finale. The cards come in random order,
  // so a long game is played until each was seen (and once more if one did not come up).
  step('wyzwania', 'prawda-czy-wyzwanie', async () => {
    await toMenu();
    await game('wyzwania', { tone: 'ostro', length: 'srednia' });
    w.doer = await lead();
  }, async () => [[w.doer, [...PHONES, 'dpr3']], [other(w.doer), PHONE], ['screen', SCREENS]]),
  step('wyzwania', 'wybrane', async () => { await act(w.doer, 'answer', '', '0'); }, async () => [[w.doer, ONE, { now: true }], ['screen', WIDE, { now: true }]]),
  step('wyzwania', 'prawda', async () => {
    await until(w.doer, s => s.q.kind === 'dare', 'the truth');
  }, async () => [[w.doer, PHONE], [other(w.doer), PHONE], ['screen', SCREENS]]),
  dareSteps().slice(0, 7),
);
duo('wyzwania-kary',
  step('wyzwania', 'kary', () => game('wyzwania', { tone: 'ostro', length: 'srednia' })),
  dareSteps(['sekretne', 'stoper-gotowy']).slice(7),
);
// The dare states as steps; one driver plays the game and stops at each state not yet shot.
function dareSteps(shot = []) {
  const seen = new Set(shot);
  const kindOf = s => {
    if (s.phase === 'end') return 'koniec';
    if (s.phase !== 'question' || s.mode !== 'wyzwania') return null;
    const q = s.q;
    if (q.kind === 'choose') return 'kara-wybor';
    if (q.kind !== 'dare') return null;
    if (q.options[0] === 'Finał') return 'final';
    if (q.options[0] === 'Kara') return /kupon/.test(q.text) ? 'kara-kupon' : /bez pasa/.test(q.text) ? 'kara-bez-pasa' : 'kara-karta';
    if (s.secret) return 'sekretne';
    if (s.timer === 'ready' && /Zatańcz/.test(q.text)) return 'stoper-gotowy'; // the 10 s one: its last seconds can be waited for
    if (s.noPass) return 'bez-pasa';
    return null;
  };
  // plays until the state `want` shows (the others pass, which is what draws the penalties)
  const reach = want => async () => {
    for (let games = 0; games < 3; games++) {
      const S = await auto(ALL, S => [S.a, S.b].some(s => kindOf(s) === want) || S.a.phase === 'end' && want !== 'koniec', { pass: true, answer: (s, n) => {
        // the finale and the end only once everything else came up: finish the dares that are wanted later
        const k = kindOf(s);
        if (k && k !== want && !seen.has(k) && ['sekretne', 'stoper-gotowy'].includes(k) && s.me !== s.subject) return ['answer', '', '0'];
        return undefined;
      } });
      if ([S.a, S.b].some(s => kindOf(s) === want)) {
        seen.add(want);
        w.doer = await lead();
        return;
      }
      if (want === 'koniec') return;
      await again();
    }
    return 'nie wypadło w trzech grach';
  };
  const shots = (doer = PHONE, partner = ONE, screen = SCREEN) => async () => [[w.doer, doer], [other(w.doer), partner], ['screen', screen]];
  return [
    step('wyzwania', 'sekretne', reach('sekretne'), shots(PHONE, PHONE, SCREENS)),
    step('wyzwania', 'ocena', async () => { await act(other(w.doer), 'answer', '', '0'); }, async () => [[other(w.doer), ONE, { now: true }], [w.doer, ONE, { now: true }], ['screen', WIDE, { now: true }]]),
    step('wyzwania', 'sekretne-ocenione', async () => {
      await w.p.screen.getByText('Sekretne wyzwanie:').waitFor();
    }, [['screen', SCREEN]]),
    step('wyzwania', 'stoper-gotowy', reach('stoper-gotowy'), shots()),
    step('wyzwania', 'stoper-leci', async () => {
      await act(w.doer, 'timer');
      w.timerAt = Date.now();
      await until(w.doer, s => s.timer === 'on', 'clock on');
    }, async () => [['screen', SCREEN], [w.doer, ONE], [other(w.doer), ONE]]), // the 10 s must last for all of them
    step('wyzwania', 'stoper-ostatnie-3-s', async () => {
      // the 10 s clock started at timerAt; the shots of the step before took some of it
      const left = w.timerAt + 7500 - Date.now();
      if (left < -1500) return 'stoper minął przy poprzednich zrzutach';
      await sleep(left);
    }, shots(ONE, ONE, WIDE)),
    step('wyzwania', 'stoper-koniec', async () => {
      await until(w.doer, s => s.timer === 'done', 'time up');
    }, shots(PHONE, PHONE, SCREEN)),
    step('wyzwania', 'kara-kupon', reach('kara-kupon'), shots()),
    step('wyzwania', 'kara-bez-pasa', reach('kara-bez-pasa'), shots()),
    step('wyzwania', 'bez-pasa', reach('bez-pasa'), shots(ONE, PHONE, WIDE)),
    step('wyzwania', 'kara-karta', reach('kara-karta'), shots(PHONE, ONE, SCREENS)),
    step('wyzwania', 'kara-wybor', reach('kara-wybor'), shots(ONE, PHONE, SCREEN)),
    step('wyzwania', 'final', reach('final'), shots(PHONE, PHONE, SCREENS)),
    step('wyzwania', 'koniec', reach('koniec'), [['screen', SCREENS], ['a', ONE]]),
  ];
}

// 5. The household's data: a typical backup, then the huge one restored from the phone.
flow('dane', () => world({ backup: 'typowa', pack: true }),
  step('lobby', 'z-danymi', async () => {
    w.partner = { a: 'b', b: 'a' };
    await join('a', 'Natalia', { form: 'f' });
    await join('b', 'Kuba', { form: 'm' });
    await until('a', s => s.players.length === 2 && s.players.every(p => p.online), 'both players');
    await menu('a', 0, true);
  }, [['a', PHONE], ['screen', WIDE]]),
  step('kapsula', 'jeden-list', async () => {
    const s = await st('a');
    if (s.month) await act('a', 'month'); // the summary of last month waits until closed
    await show('letters', 'List sprzed roku');
  }, [['screen', SCREENS], ['a', ONE]]),
  step('statystyki', 'typowe', async () => {
    await act('a', 'letters');
    await show('stats', 'Wasze statystyki');
  }, [['screen', SCREENS]]),
  step('profil', 'typowy', async () => {
    await hide('stats', 'Wasze statystyki')();
    await show('profile', 'Profil pary');
  }, [['screen', SCREENS]]),
  step('lista-tak', 'typowa', async () => {
    await hide('profile', 'Profil pary')();
    await show('list', 'Wasze wspólne TAK');
    await w.p.a.locator('.yes').scrollIntoViewIfNeeded();
  }, [['screen', SCREEN], ['a', PHONE]]),
  step('skala', 'koniec-najwyzszy-wynik', async () => {
    await act('a', 'list');
    await game('skala');
    await auto(ALL, S => S.a.phase === 'end');
    for (const n of ['screen', 'a']) await still(n, { ...await st(n), points: [1080, 1079], winner: 0 });
  }, [['screen-stop', SCREENS], ['a-stop', PHONE]]),
  step('kopia', 'za-dluga-lista', async () => {
    await toMenu();
    const bad = JSON.parse(readFileSync(fixtures + 'pusta.json', 'utf8'));
    bad.yes = [{ text: 'x'.repeat(201), done: false }];
    writeFileSync(`${DUET_TMP}/za-dluga.json`, JSON.stringify(bad));
    await menu('a', 0, true);
    await w.p.a.locator('input[type=file]').setInputFiles(`${DUET_TMP}/za-dluga.json`);
    await w.p.a.getByRole('button', { name: 'Wczytaj', exact: true }).click();
    await w.p.a.locator('#err:not(:empty)').waitFor();
    console.log('  ✔ serwer odrzucił kopię z pozycją listy z 201 znaków');
  }, [['a', ONE]], { refused: true }),
  step('kopia', 'wczytana-ogromna', async () => {
    writeFileSync(`${DUET_TMP}/ogromna.json`, JSON.stringify(huge()));
    await w.p.a.locator('input[type=file]').setInputFiles(`${DUET_TMP}/ogromna.json`);
    await w.p.a.getByRole('button', { name: 'Wczytaj', exact: true }).click();
    await w.p.a.getByText('Kopia wczytana.').waitFor();
  }, [['a', PHONE]]),
  step('kapsula', 'wiele-listow', async () => {
    const s = await until('a', s => s.lettersDue > 0, 'letters due');
    if (s.month) await act('a', 'month');
    await show('letters', 'List sprzed roku');
  }, [['screen', SCREENS], ['a', ONE]]),
  step('statystyki', '1000-gier', async () => {
    await act('a', 'letters');
    await show('stats', 'Wasze statystyki');
  }, [['screen', SCREENS]]),
  step('profil', 'pelny', async () => {
    await hide('stats', 'Wasze statystyki')();
    await show('profile', 'Profil pary');
  }, [['screen', SCREENS]]),
  step('lista-tak', '200-pozycji', async () => {
    await hide('profile', 'Profil pary')();
    await show('list', 'Wasze wspólne TAK');
    await w.p.a.locator('.yes').scrollIntoViewIfNeeded();
  }, [['screen', SCREENS], ['a', PHONE]]),
  step('rocznica', 'z-kopii', async () => {
    await act('a', 'list');
    if (await game('rocznica') === false) return 'za mało wspólnej historii';
  }, [['screen', SCREEN], ['a', ONE]]),
);

// 6. Around the game: lost connection in every phase, a slow network, a server restart, votes, the action sheet,
// and the media settings (reduced motion, light, forced colors, larger text, no web fonts) on the main screens.
flow('otoczenie', () => world(),
  step('lobby', 'bez-polaczenia', async () => {
    w.partner = { a: 'b', b: 'a' };
    await join('a', 'Ola', { form: 'f' });
    await join('b', 'Jan', { form: 'm' });
    await until('a', s => s.players.length === 2 && s.players.every(p => p.online), 'both players');
    await offline('a', true);
  }, [['a', PHONE], ['screen', WIDE]], { net: true }),
  step('lobby', 'polaczenie-wraca', () => offline('a', false), [['a', ONE]], { net: true }),
  step('pytanie', 'otoczenie', async () => { await game('znasz'); }, async () => [['screen', WIDE, { env: ENV }], [await lead(), [...EXTRA], { env: ENV }]]),
  step('pytanie', 'bez-polaczenia', () => offline('a', true), [['a', PHONE], ['screen', SCREEN]], { net: true }),
  step('pytanie', 'polaczenie-wraca', () => offline('a', false), [['a', ONE]], { net: true }),
  step('pytanie', 'arkusz-akcji', async () => {
    await w.p.a.getByRole('button', { name: 'Więcej akcji' }).click();
    await w.p.a.locator('.sheet').waitFor();
  }, [['a', [...PHONE, '280x653']]]),
  step('pytanie', 'potwierdzenie', async () => {
    await w.p.a.getByRole('button', { name: 'Pomiń za karę' }).click();
  }, [['a', [...PHONE, '280x653']]]),
  step('kara', 'za-pominiecie', async () => { // at once, nobody is asked
    await w.p.a.getByRole('button', { name: 'Pomiń', exact: true }).click();
    await until('b', s => ['choose', 'dare'].includes(s.q?.kind), 'the penalty');
  }, [['b', PHONE], ['a', ONE], ['screen', SCREEN]]),
  step('glosowanie', 'zakonczyc', async () => {
    await act('b', 'quit');
    await until('a', s => s.vote, 'the vote');
  }, [['a', [...PHONE, 'zoom200']], ['b', ONE], ['screen', SCREEN]]),
  step('glosowanie', 'glosujacy-rozlaczony', async () => {
    await offline('b', true);
    await until('a', s => !s.players[1 - s.me].online, 'b offline');
  }, [['a', ONE], ['screen', WIDE]], { net: true }),
  step('wynik', 'otoczenie', async () => {
    await offline('b', false);
    await until('a', s => s.players.every(p => p.online), 'b back');
    if ((await st('a')).vote) await act('a', 'no');
    await auto(ALL, S => S.a.phase === 'reveal');
    await phase('screen', 'reveal');
  }, [['screen', WIDE, { env: ENV }], ['a', EXTRA, { env: ENV }]], { net: true }),
  step('wynik', 'bez-polaczenia', () => offline('a', true), [['a', ONE], ['screen', WIDE]], { net: true }),
  step('wynik', 'polaczenie-wraca', () => offline('a', false), [['a', ONE]], { net: true }),
  step('restart-serwera', 'w-trakcie-rundy', async () => {
    w.round = (await auto(ALL, S => S.a.phase === 'question' && S.a.round > 1)).a.round;
    await act('a', 'answer', '', '0');
    await stopServer();
    await w.p.a.locator('body.offline').waitFor({ state: 'attached' });
  }, [['a', PHONE], ['screen', SCREEN]], { net: true }),
  step('restart-serwera', 'po-powrocie', async () => {
    await startServer(w.dir);
    await w.p.a.locator('body:not(.offline)').waitFor({ state: 'attached', timeout: 30000 });
    await until('a', s => s.phase === 'question' && s.round === w.round, 'the round back', 30000);
  }, [['a', ONE], ['b', ONE], ['screen', WIDE]], { net: true }),
  step('wolna-siec', 'ladowanie', async () => {
    // a third phone on a slow network: every request 2 s late
    const ctx = await phones.newContext(phoneCtx);
    await ctx.route('**/*', async r => { await sleep(2000); await r.continue().catch(() => {}); });
    const page = await ctx.newPage();
    page.errs = [];
    await page.goto(base + w.link); // the page is there, its state is still on the way
    w.p.slow = page;
  }, [['slow', ONE, { now: true }]], { net: true }),
  step('wolna-siec', 'odpowiedz-w-drodze', async () => {
    await closePage('slow');
    await w.p.b.context().route('**/api/**', async r => { await sleep(2000); await r.continue().catch(() => {}); });
    await w.p.b.locator('.pick').first().click().catch(() => {});
    await sleep(300);
  }, [['b', ONE, { now: true }]], { net: true }),
  step('koniec', 'otoczenie', async () => {
    await until('b', s => s.myAnswer != null || s.phase !== 'question', 'the slow answer'); // or auto() answers again and the late one is refused
    await w.p.b.context().unroute('**/api/**');
    await auto(ALL, over);
  }, [['screen', WIDE, { env: ENV }], ['a', ['390x844'], { env: ENV }]]),
  step('koniec', 'czeka-na-rewanz', () => act('a', 'again'), [['a', ONE], ['screen', SCREEN]]),
  step('koniec', 'bez-polaczenia', () => offline('a', true), [['a', ONE]], { net: true }),
  step('koniec', 'polaczenie-wraca', () => offline('a', false), [['a', ONE]], { net: true }),
  step('lobby', 'otoczenie', () => toMenu(), [['screen', WIDE, { env: ENV }], ['a', [], { env: ENV }]]),
);

// ---- run ----
let failed = 0;
for (const f of flows) {
  if (only && !f.steps.some(s => only.test(s.id)) || FLOW && !new RegExp(FLOW).test(f.name)) continue;
  console.log(`\n=== ${f.name}`);
  try {
    await f.setup();
    for (const [i, s] of f.steps.entries()) {
      try {
        await run(s, !only || only.test(s.id));
      } catch (e) {
        failed++;
        console.log(`✗ ${s.nr} ${s.id}: AWARIA ${e.message.split('\n')[0]}`);
        for (const r of f.steps.slice(i)) unreached.push(`${r.nr} ${r.id}: awaria w ${s.id}: ${e.message.split('\n')[0]}`);
        // what each page had on it, to see where it got stuck
        for (const [name, p] of Object.entries(w?.p || {})) console.log(`--- ${name}: ${(await p.locator('#app').innerText().catch(() => '?')).replace(/\s+/g, ' ').slice(0, 300)}${p.errs.length ? '\n    błędy: ' + p.errs.join(' | ') : ''}`);
        break;
      }
    }
  } catch (e) {
    failed++;
    console.log(`✗ ${f.name}: AWARIA ${e.message}`);
  }
  await closeWorld();
}
await browser.close();
await phones.close();

// ---- summary ----
const time = Math.round((Date.now() - started) / 1000);
console.log(`\n==== Podsumowanie\nZrzuty: ${shots} w ${SHOTS} · scenariusze: ${count} · czas: ${Math.floor(time / 60)} min ${time % 60} s`);
const byKind = {};
for (const v of violations) ((byKind[v.kind] ||= {})[v.screen] = (byKind[v.kind][v.screen] || 0) + 1);
console.log(`Naruszenia: ${violations.length}${pictures ? ` (kontrast pominięty przy ${pictures} tekstach na obrazie)` : ''}`);
for (const [kind, screens] of Object.entries(byKind).sort((a, b) => Object.values(b[1]).reduce((x, y) => x + y) - Object.values(a[1]).reduce((x, y) => x + y))) {
  console.log(`  ${kind}: ` + Object.entries(screens).sort((a, b) => b[1] - a[1]).map(([s, n]) => `${s} ${n}`).join(', '));
}
console.log(`Nieosiągnięte: ${unreached.length}`);
for (const u of unreached) console.log('  ' + u);
process.exit(failed ? 1 : 0);
