// Quiet sounds on the phone: a tap unlocks them, muting is remembered here.
loud = .5;
try { muted = localStorage.getItem('duet-mute') === '1'; } catch {}
// iOS Safari may only honour resume() in touchend or click, not in pointerup
for (const ev of ['pointerup', 'touchend']) addEventListener(ev, () => audio && audio.state !== 'running' && audio.resume().catch(() => {}));
addEventListener('touchstart', () => {}, { passive: true }); // without a listener iOS Safari never shows a button pressed

// Opened from the home screen the game has no browser bars; a one-time hint says how to get there.
const standalone = navigator.standalone || matchMedia('(display-mode: standalone)').matches;

// the neon of the theme: pinks, violets and blues, nothing yellow or lime
const COLORS = ['#ff3d9a', '#ff6f91', '#e85cff', '#9b5cff', '#c4a1ff', '#5b7cff', '#3db8ff', '#2ee6d6'];
const COLOR_NAMES = ['różowy', 'koralowy', 'fuksja', 'fioletowy', 'lawendowy', 'niebieski', 'błękitny', 'turkusowy'];

// Profile lives on the phone so a rescan (or a dropped connection) puts you straight back in.
let me = {};
try { me = JSON.parse(localStorage.getItem('duet') || '{}'); } catch {}
if (!me.id) {
  // not crypto.randomUUID: it is unavailable on plain http
  me.id = [...crypto.getRandomValues(new Uint8Array(16))].map(b => b.toString(16).padStart(2, '0')).join('');
}
if (!COLORS.includes(me.color)) me.color = COLORS[Math.floor(Math.random() * COLORS.length)]; // also a color from the old palette

$('name').value = me.name || '';
let worn = []; // the colors of the others at the table
function drawColors() {
  $('colors').replaceChildren(...COLORS.map((c, i) => h('button', {
    type: 'button', style: '--c:' + c, ariaLabel: `Kolor: ${COLOR_NAMES[i]}${worn.includes(c) ? ' (zajęty)' : ''}`, ariaPressed: c === me.color, disabled: worn.includes(c),
    onclick: () => { me.color = c; drawColors(); },
  })));
}
drawColors();

// "byłeś" or "byłaś": the questions are spelled for the form picked here.
function drawForms() {
  $('forms').replaceChildren($('forms').firstElementChild, ...[['m', 'jak do niego'], ['f', 'jak do niej']].map(([form, label]) => h('button', {
    type: 'button', ariaPressed: me.form === form, onclick: () => { me.form = form; drawForms(); },
  }, label)));
}
drawForms();

// Up to four couples can play at one projector; partners pick the same number.
me.pair ||= 0;
function drawPairs() {
  $('pairs').replaceChildren($('pairs').firstElementChild, ...[0, 1, 2, 3].map(n => h('button', {
    type: 'button', ariaPressed: me.pair === n, onclick: () => { me.pair = n; drawPairs(); },
  }, String(n + 1))));
}
drawPairs();

// The join code comes with the QR link; keep it, so reopening the page without it still works.
me.key = new URLSearchParams(location.search).get('k') || me.key || '';

// true when the game took it, false when it said no (the reason shows), null without a connection
async function post(path, body) {
  $('err').textContent = $('note').textContent = '';
  const stop = new AbortController(), timer = setTimeout(() => stop.abort(), 5000); // not AbortSignal.timeout: missing before iOS 16
  const r = await fetch(path, { method: 'POST', body: JSON.stringify({ id: me.id, ...body }), signal: stop.signal }).catch(() => null);
  clearTimeout(timer);
  if (!r || !r.ok) {
    $('err').textContent = await failure(r);
    $('err').scrollIntoView({ block: 'nearest' }); // below the fold it would go unseen
  }
  return r ? r.ok : null;
}
// a 5xx is the proxy's page while the game restarts, not a reason from the game
const failure = async r => r && r.status < 500 ? r.text() : 'Brak połączenia z grą: sprawdź Wi-Fi i spróbuj jeszcze raz';
// a double tap sends a lobby toggle (bot, list, stats…) once: its step does not change, so the game cannot tell
const inFlight = new Set();
const act = async (act, key, value, step = last.step) => {
  const k = JSON.stringify([act, key, value]);
  if (inFlight.has(k)) return;
  inFlight.add(k);
  try { return await post('/api/act', { act, key, value, step }); } finally { inFlight.delete(k); }
};
async function join() {
  const ok = await post('/api/join', { name: me.name, color: me.color, form: me.form || '', key: me.key, pair: me.pair });
  if (!ok) return ok; // false: refused, null: no connection
  try { localStorage.setItem('duet', JSON.stringify(me)); } catch {}
  return true;
}

let editing = false;
const rerender = () => { lastKey = ''; show(last); }; // draw the screen again even though the state did not change
$('join').onsubmit = async e => {
  e.preventDefault();
  me.name = $('name').value.trim();
  if (await join()) { editing = false; rerender(); }
};
$('cancelEdit').onclick = () => { editing = false; $('name').value = me.name || ''; rerender(); };

// The phone has nothing to do: one clear sign to look at the projector instead.
const eye = icon => h('div', { className: 'eye', ariaHidden: true }, icon);
const look = (text, head = 'Patrz na projektor', sign = eye('👀')) => h('div', { className: 'look' }, sign, h('b', {}, head),
  text && h('p', { className: 'dim', id: 'status' }, text));
const dots = () => h('span', { className: 'dots', ariaHidden: true }, h('i'), h('i'), h('i'));
const btn = (label, onclick, cls = '') => h('button', { className: 'btn ' + cls, type: 'button', onclick }, label);

// The gear the couple has at home, any of the four: a dare that needs other gear is left out. Only the household sees it.
const gearPicker = s => s.canWrite && h('fieldset', { className: 'picker gear' }, h('legend', {}, '🧰 Gadżety do wyzwań, które macie w domu'),
  s.menu.gear.map(o => h('button', { type: 'button', ariaPressed: (s.gear || []).includes(o.id), onclick: () => act('config', 'gear', o.id) }, o.name)));

// ---- the menu: a game, its tone, its length and Start, one screen each; everything else is behind ⚙️ ----
// Each phone goes through the steps on its own; what is picked belongs to both and shows on the projector.
let page = 0, settings = false, back = false; // back: the next screen slides in from the left
const go = (to, open = false) => { back = to < page || settings && !open; page = to; settings = open; rerender(); };
const choose = async (key, value, to) => { if (last.cfg[key] === value || await act('config', key, value)) go(to); };
const menuBar = (title, onback) => h('div', { className: 'menubar' },
  onback ? h('button', { type: 'button', className: 'corner', onclick: onback }, ico('back'), h('span', {}, 'Wstecz')) : h('span'),
  settings ? h('span') : h('button', { type: 'button', className: 'corner', ariaLabel: 'Ustawienia', onclick: () => go(page, true) }, ico('gear')),
  h('h2', {}, title));
// one tile of the menu: an icon, a name and, where there is room, a few words
const tile = (icon, name, text, props) => h('button', { type: 'button', ...props }, h('i', { ariaHidden: true }, icon), h('span', {}, h('b', {}, name), text && h('small', {}, text)));
const picked = (s, tone) => h('p', { className: 'picked' }, `${MODE_INFO[s.cfg.mode][0]} ${optName(s, 'mode')}`, tone && ` · ${TONES[s.cfg.tone][0]} ${optName(s, 'tone')}`);

const TONES = {
  lekko: ['😄', 'Śmiech i codzienność', '#2a8fd8'], romantycznie: ['💕', 'Czułości i wspomnienia', '#e070a8'], pikantnie: ['🌶️', 'Flirt i fantazje', '#ff3d5c'],
  ostro: ['🔥', 'Bez cenzury, tylko we dwoje', '#ff5a1f'], rozkrecanie: ['🎢', 'Z każdą rundą goręcej', '#e85cff'], mieszany: ['🍭', 'Wszystkiego po trochu', '#18a89c'],
};
const LENGTHS = { krotka: ['⚡', 'Szybka partia'], srednia: ['🍿', 'Na spokojnie'], dluga: ['🌙', 'Długi wieczór'] };

const STEPS = [
  s => [
    menuBar('W co gramy?'),
    prizeBox(s),
    h('div', { className: 'menu games', role: 'group', ariaLabel: 'Gra' }, [...s.menu.mode].sort((a, b) => (b.id === 'mix') - (a.id === 'mix')).map(o =>
      tile(MODE_INFO[o.id][0], o.name, o.id === 'mix' && MODE_INFO.mix[1], { className: o.id, style: '--k:' + MODE_INFO[o.id][2], ariaPressed: s.cfg.mode === o.id, disabled: (s.solo || []).includes(o.id),
        onclick: () => choose('mode', o.id, o.id === 'rocznica' ? 2 : 1) }))), // the questions of an anniversary come from your history, whatever the tone
  ],
  s => [
    menuBar('Jaki ton?', () => go(0)),
    picked(s),
    h('div', { className: 'menu tones', role: 'group', ariaLabel: 'Ton' }, s.menu.tone.map(o =>
      tile(TONES[o.id][0], o.name, s.multi && o.id === 'pikantnie' ? 'Do czytania przy znajomych' : TONES[o.id][1], { style: '--k:' + TONES[o.id][2], ariaPressed: s.cfg.tone === o.id, onclick: () => choose('tone', o.id, 2) }))),
  ],
  s => {
    const mix = s.cfg.mode === 'mix', empty = mix && !Object.values(s.mix).some(n => n > 0);
    return [
      menuBar(mix ? 'Ile rund?' : 'Ile gracie?', () => go(s.cfg.mode === 'rocznica' ? 0 : 1)),
      picked(s, s.cfg.mode !== 'rocznica'),
      mix ? mixList(s)
        : s.cfg.mode === 'pojedynek' ? h('div', { className: 'look' }, eye('🏁'), h('b', {}, 'Kto pierwszy do 15?'), h('p', { className: 'dim' }, 'Jeden wyścig bez przerw, ok. 5 minut'))
        : h('div', { className: 'menu lengths', role: 'group', ariaLabel: 'Długość' }, s.menu.length.map(o => tile(LENGTHS[o.id][0], o.name, LENGTHS[o.id][1], { ariaPressed: s.cfg.length === o.id, onclick: () => act('config', 'length', o.id) }))),
      h('div', { className: 'startbar' }, mix && h('p', {}, mixText(s)),
        h('button', { type: 'button', className: 'btn start', disabled: empty, onclick: async () => { await sendMix(); play('next'); act('start'); } }, 'Start')),
    ];
  },
];

// "Wieczór mix": how many rounds of each mode, zero turns it off. The number changes at once; the game hears of it
// when the finger rests for a moment, so quick taps do not race each other.
let mixChange = {}, mixTimer = 0;
const sendMix = () => { const all = Object.entries(mixChange); mixChange = {}; clearTimeout(mixTimer); return Promise.all(all.map(([m, n]) => act('config', 'mix', `${m}:${n}`))); };
function mixList(s) {
  Object.assign(s.mix, mixChange);
  const set = (m, n) => { mixChange[m] = n; clearTimeout(mixTimer); mixTimer = setTimeout(sendMix, 300); rerender(); };
  const on = Object.entries(s.mix).filter(([, n]) => n > 0), most = m => m === 'pojedynek' ? 1 : 10; // mixMax in modes.go
  return h('div', { className: 'mixlist' },
    h('div', { className: 'presets', role: 'group', ariaLabel: 'Rund w każdym trybie' }, [['krotka', 1], ['srednia', 2], ['dluga', 4]].map(([id, n]) => h('button', {
      type: 'button', ariaPressed: on.length > 0 && on.every(([m, k]) => k === Math.min(n, most(m))), onclick: async () => { await sendMix(); act('config', 'length', id); } }, `po ${n}`))),
    s.menu.mode.filter(o => o.id in s.mix).map(o => {
      const n = s.mix[o.id];
      return h('div', { className: 'mixrow' + (n ? '' : ' off') }, h('i', { ariaHidden: true }, MODE_INFO[o.id][0]), h('b', {}, o.name),
        h('button', { type: 'button', ariaLabel: `Mniej rund: ${o.name}`, disabled: n === 0, onclick: () => set(o.id, n - 1) }, '−'),
        h('output', {}, String(n)),
        h('button', { type: 'button', ariaLabel: `Więcej rund: ${o.name}`, disabled: n >= most(o.id), onclick: () => set(o.id, n + 1) }, '+'));
    }));
}

// What was won and not given yet, until somebody ticks it off.
let prizesOpen = false;
const prizeBox = s => (s.prizes || []).length > 0 && h('details', { className: 'prizes', open: prizesOpen, ontoggle: e => { prizesOpen = e.target.open; } },
  h('summary', {}, h('i', { ariaHidden: true }, '🎁'), h('span', {}, `Do odebrania: ${s.prizes.length}`), h('i', { className: 'chev', ariaHidden: true }, '›')),
  s.prizes.map(x => h('div', { className: 'row' }, h('span', {}, h('b', {}, `„${x.text}”`), h('small', {}, `dla: ${x.for}, spełnia: ${x.from}`)),
    h('button', { type: 'button', ariaLabel: `Odebrane: ${x.text}`, onclick: () => ask('gift', `„${x.text}” już odebrane?`, 'Odebrane', () => act('claimed', '', x.id)) }, '✓'))));

// a one-time hint: closed, it stays closed on this phone
const seen = { 'duet-a2hs': standalone, 'duet-wake': !!navigator.wakeLock };
for (const k in seen) try { seen[k] ||= localStorage.getItem(k) === '1'; } catch {}
const hint = (k, text) => !seen[k] && h('div', { className: 'hint' }, h('p', {}, text),
  h('button', { type: 'button', ariaLabel: 'Zamknij podpowiedź', onclick: () => { seen[k] = true; try { localStorage.setItem(k, '1'); } catch {} rerender(); } }, '✕'));
// how to get the game on the home screen (navigator.standalone exists only in iOS Safari)
const homeHint = () => hint('duet-a2hs', navigator.standalone !== undefined ? '📲 Pełny ekran: Udostępnij, potem „Do ekranu początkowego”'
  : '📲 Pełny ekran: menu przeglądarki, potem „Dodaj do ekranu głównego”');
// without https the browser gives no way to keep the screen on (Wake Lock)
const wakeHint = () => hint('duet-wake', '💡 Ekran może gasnąć. Pod adresem https gra go nie wygasza');
// What cannot be taken back is asked about first, on a card over the game like a vote.
let asked = null;
const ask = (icon, text, yes, f) => { asked = { icon, text, yes, f }; rerender(); };
const settled = f => () => { asked = null; rerender(); f?.(); };
const askBox = a => h('div', { className: 'vote' }, h('div', { className: 'vote-icon' }, ico(a.icon)), h('p', {}, a.text),
  h('div', { className: 'vote-buttons' }, btn(a.yes, settled(a.f)), btn('Anuluj', settled(), 'ghost')));

// Whatever has just appeared ignores taps for a moment: the second half of a double tap, or a finger already
// on its way to the screen before, must not answer this one.
let guarded = '', unguard = 0;
function guard(what) {
  if (what === guarded) return;
  guarded = what;
  const main = document.querySelector('main');
  main.classList.add('guard');
  clearTimeout(unguard);
  unguard = setTimeout(() => main.classList.remove('guard'), 600);
}

// The drawing pad of "rysowanie": one canvas per round, kept across re-renders.
// Points are queued and sent in order, a batch at a time, so strokes arrive as drawn; "Cofnij" and
// "Wyczyść" wait in the same queue, so on a slow connection they never land before the stroke they mean.
let padEl, padKey = '', padStep = '', queue = [], sending = false, ink = [], inkColors = [], penColor = 0; // ink: own strokes, to repaint after an undo
function pad(s) {
  // the round and its word: round 1 of the next game is a new pad, even on a phone that missed the end of the last one
  const key = s.step.split(':')[0] + ':' + s.round + '|' + s.q.text; // the game too: "Jeszcze raz" may deal the same word
  if (padEl && padKey === key) return padEl;
  padKey = key;
  padStep = s.step;
  queue = [];
  ink = (s.strokes || []).map(st => [...st]); // a page opened again mid-round gets its drawing from the game
  inkColors = [...(s.colors || [])];
  const c = padEl = h('canvas', { className: 'pad', width: 1000, height: 1000 }), ctx = pen(c);
  paint(ctx, ink, inkColors);
  const at = e => {
    const r = c.getBoundingClientRect(), fit = v => Math.max(0, Math.min(1000, Math.round(v * 1000)));
    return [fit((e.clientX - r.left) / r.width), fit((e.clientY - r.top) / r.height)];
  };
  let last = null, finger; // one finger draws: a second one, or a palm, would drag its line across the pad
  c.onpointerdown = e => {
    if (last && c.hasPointerCapture(finger)) return;
    c.setPointerCapture(finger = e.pointerId);
    last = at(e);
    dip(ctx, penColor);
    line(ctx, ...last, last[0] + .1, last[1]); // a tap leaves a dot
    queue.push({ k: 'new:' + penColor, p: [...last] });
    ink.push([...last]);
    inkColors.push(penColor);
  };
  c.onpointermove = e => {
    const p = at(e);
    if (!last || e.pointerId !== finger || p[0] === last[0] && p[1] === last[1]) return;
    line(ctx, ...last, ...p);
    last = p;
    ink[ink.length - 1].push(...p);
    const tail = queue[queue.length - 1];
    if (tail && !tail.a && tail.p.length < 200) tail.p.push(...p); else queue.push({ k: '', p });
  };
  c.onpointerup = c.onpointercancel = e => { if (e.pointerId === finger) { last = null; flush(); } };
  return c;
}
async function flush() {
  if (sending) return;
  sending = true;
  try {
    while (queue.length) {
      const b = queue.shift(); // out of the queue while it travels: new points start a batch of their own
      b.id ||= Math.random().toString(36).slice(2, 10); // sent again with the same id: the game takes it once
      b.step ||= padStep; // still on its way when the partner guesses: the game drops it with the round
      if (await act(b.a || 'draw', b.id + '|' + b.k, b.p.join(','), b.step) === null) { queue.unshift(b); break; } // no connection: again on the next tick
    }
  } finally {
    sending = false;
  }
}
setInterval(flush, 120);
function clearPad() {
  queue = [{ a: 'clear', k: '', p: [] }]; // points not sent yet would be cleared anyway
  ink = [];
  inkColors = [];
  paint(padEl.getContext('2d'), ink);
  flush();
}
function undoPad() {
  ink.pop();
  inkColors.pop();
  paint(padEl.getContext('2d'), ink, inkColors);
  queue.push({ a: 'undo', k: '', p: [] }); // after the batches of the stroke it takes back
  flush();
}

// ---- the screens of the phone: show() picks one by phase; c = { p, other, menu, home, waiting } ----

// The rare actions hide behind ⋯ in the top corner; a panel slides up with them.
// A tap on any of its buttons (or next to the panel) closes it.
let sheetOpen = false;
// A plain div is no <dialog>: focus goes into the panel by hand and back to ⋯ when it closes (Escape closes it too, see below).
const toggleSheet = open => { sheetOpen = open; rerender(); if (!asked) document.querySelector(open ? '.sheet button' : 'button.more')?.focus(); };
const actions = (...bs) => [
  h('button', { className: 'more', type: 'button', ariaLabel: 'Więcej akcji', ariaExpanded: sheetOpen, onclick: () => toggleSheet(!sheetOpen) }, ico('more')),
  sheetOpen && h('div', { className: 'sheet-bg', onclick: e => { if (e.target === e.currentTarget || e.target.closest('button')) toggleSheet(false); } },
    h('div', { className: 'sheet', role: 'dialog', ariaModal: true, ariaLabel: 'Więcej akcji' }, bs.filter(Boolean), h('button', { type: 'button', className: 'cancel' }, 'Anuluj'))),
];
// an icon in front of a label; screen readers read the label only
const iconed = (icon, label) => [h('span', { ariaHidden: true }, icon + ' '), label];
// line icons in the color of the text (emoji would each bring their own colors)
const ICONS = {
  skip: '<path d="M5 5l9 7-9 7z"/><path d="M19 5v14"/>',
  ban: '<circle cx="12" cy="12" r="8.5"/><path d="M6 6l12 12"/>',
  quit: '<path d="M14 4h4a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-4"/><path d="M10 16l-4-4 4-4"/><path d="M6 12h10"/>',
  more: '<circle cx="6" cy="12" r="1.3"/><circle cx="12" cy="12" r="1.3"/><circle cx="18" cy="12" r="1.3"/>',
  menu: '<path d="M4 7h16M4 12h16M4 17h16"/>',
  x: '<path d="M6 6l12 12M18 6L6 18"/>',
  load: '<path d="M12 4v11M7 10l5 5 5-5M5 20h14"/>',
  back: '<path d="M15 5l-7 7 7 7"/>',
  gift: '<path d="M4 11h16v9H4zM3 7h18v4H3zM12 7v13M12 7c-5 0-5-4-2.5-4S12 7 12 7s0-4 2.5-4S17 7 12 7"/>',
  gear: '<circle cx="12" cy="12" r="3"/><circle cx="12" cy="12" r="7"/><circle cx="12" cy="12" r="9.5" stroke-width="3.2" stroke-linecap="butt" stroke-dasharray="3.73"/>',
};
const ico = name => { const i = h('i', { className: 'ico', ariaHidden: true }); i.innerHTML = `<svg viewBox="0 0 24 24">${ICONS[name]}</svg>`; return i; };
const withIco = (name, label) => [ico(name), h('span', {}, label)];
const quitBtn = () => h('button', { type: 'button', onclick: () => ask('quit', 'Zakończyć grę i wrócić do menu?', 'Zakończ', () => act('quit')) }, withIco('quit', 'Zakończ grę'));
// whoever skips gets a penalty at once, with nobody to ask; free: the couple playing went home, and nobody is to blame
const skipBtn = (s, free) => s.maySkip && h('button', { type: 'button', onclick: () => ask('skip', free ? 'Pominąć tę rundę?' : 'Pominąć? Od razu wylosujesz karę.', 'Pomiń', () => act('skip')) }, withIco('skip', free ? 'Pomiń rundę' : 'Pomiń za karę'));
// a question you never want again: gone from every later game (the household decides, not guests)
const banBtn = s => s.pair === 1 && h('button', { type: 'button', disabled: !!s.banned,
  onclick: () => ask('ban', 'To pytanie już nigdy nie wróci. Na pewno?', 'Nie pokazuj', () => act('ban')) }, s.banned ? '✓ Nie wróci' : withIco('ban', 'Nie pokazuj więcej'));
const roundLine = s => h('p', { className: 'dim roundline', style: `--p:${100 * s.round / s.rounds}%` }, s.rounds > 1 ? roundText(s) : optName(s, 'mode'));
// everyone taps Dalej before the game goes on: who is still missing (when couples take turns, only the one playing counts)
const missing = s => {
  const names = (s.phase === 'question' && s.active ? [activePair(s)] : s.pairs).flatMap(x => x.players).filter(o => !o.bot && !o.ready).map(o => o.name);
  return names.length > 2 ? 'Czekamy na pozostałych' : 'Czekamy na: ' + names.join(', ');
};

function lobbyScreen(s, c) {
  const { other, menu, home } = c;
  if (settings) return settingsScreen(s, c);
  // what is up on the projector instead of the menu: first put it away
  const open = [s.letters && ['letters', 'Schowaj listy'], s.month && ['month', 'Zamknij podsumowanie miesiąca'], s.list && ['list', 'Ukryj naszą listę'], s.stats && ['stats', 'Ukryj statystyki'], s.profile && ['profile', 'Ukryj profil pary']].find(Boolean);
  if (open) return [menuBar(''), look(''), s.list && yesList(s), btn(open[1], () => act(open[0]))];
  if (menu) return [
    // the time capsule: a letter written a year ago is waiting
    page === 0 && home && s.lettersDue > 0 && btn(`📬 Otwórzcie ${s.lettersDue > 1 ? 'listy' : 'list'} sprzed roku`, () => act('letters')),
    STEPS[page](s),
  ];
  return [
    menuBar(''),
    other ? look('', `Czekamy, aż ${other.name} wróci`, eye('📵'))
      : [h('div', { className: 'look' }, eye('📱'), h('b', {}, 'Czekamy na drugą osobę'), h('p', { className: 'dim' }, 'Niech zeskanuje kod z projektora'), dots()),
         btn('Zagraj z botem (test w pojedynkę)', () => act('bot'), 'ghost')],
    homeHint(),
    wakeHint(),
  ];
}
// the saved list is managed here while the projector shows it
const yesList = s => h('div', { className: 'yes' }, s.list.map(it => h('div', { className: 'row' },
  h('span', { className: it.done ? 'done' : '' }, it.text),
  h('button', { type: 'button', ariaLabel: it.done ? 'Oznacz jako niezrobione' : 'Oznacz jako zrobione', ariaPressed: it.done, onclick: () => act('yesdone', '', it.text) }, '✓'),
  h('button', { type: 'button', ariaLabel: 'Usuń z listy', onclick: () => ask('x', `Usunąć „${it.text}” z listy?`, 'Usuń', () => act('yesdel', '', it.text)) }, '✕'))));

// ⚙️: everything not needed every evening
function settingsScreen(s, { other, menu, home }) {
  const show = (what, label) => btn(label, async () => { if (await act(what)) go(0); }, 'ghost'); // on the projector; this phone then offers to hide it
  return [
    menuBar('Ustawienia', () => go(page)),
    playersBox(s, other, menu),
    menu && home && (s.listLen > 0 || s.hasStats || s.hasProfile) && h('section', { className: 'group' }, h('small', {}, '📽️ Pokaż na projektorze'),
      s.listLen > 0 && show('list', `Nasza lista wspólnych TAK (${s.listLen})`), s.hasStats && show('stats', 'Statystyki'), s.hasProfile && show('profile', 'Profil pary')),
    gearPicker(s),
    menu && capsule(s),
    h('section', { className: 'group' }, h('small', {}, '📱 Ten telefon'),
      btn(muted ? '🔊 Włącz dźwięki' : '🔇 Wycisz dźwięki', () => {
        muted = !muted;
        try { localStorage.setItem('duet-mute', muted ? '1' : ''); } catch {}
        rerender();
      }, 'ghost'),
      homeHint(),
      wakeHint()),
    home && h('section', { className: 'group' }, h('small', {}, '💾 Kopia zapasowa'),
      h('a', { className: 'btn ghost', href: '/api/backup?id=' + me.id, download: '' }, 'Pobierz'),
      h('label', { className: 'btn ghost' }, 'Wczytaj',
        h('input', { type: 'file', accept: 'application/json,.json', hidden: true, onchange: e => {
          const file = e.target.files[0];
          e.target.value = ''; // the same file can be picked again
          if (file) ask('load', 'Wczytanie kopii zastąpi zapisane pytania, listę i statystyki. Kontynuować?', 'Wczytaj', () => restore(file));
        } }))),
  ];
}
async function restore(file) {
  $('err').textContent = $('note').textContent = '';
  if (file.size > 10 << 20) return $('err').textContent = 'To nie jest kopia Duet: plik jest za duży'; // maxBackup in server.go; cut off midway, the browser would only say there is no connection
  const r = await fetch('/api/restore?id=' + me.id, { method: 'POST', body: file }).catch(() => null);
  if (r && r.ok) $('note').textContent = '✓ Kopia wczytana. Poprzednie dane są w restore-prev.json na serwerze.';
  else $('err').textContent = await failure(r);
}

// Everyone at the table as a card: color, initial, name and state. Your own card edits your name and color,
// the others can be removed (their seat is freed): by the household anyone, by a guest their partner and bots.
function playersBox(s, other, menu) {
  return h('section', { className: 'players' }, h('small', {}, '👥 Gracze'),
    s.pairs.flatMap(x => x.players.map((o, seat) => {
      const mine = x.n === s.pair && seat === s.me;
      return h('div', { className: 'player' + (o.online ? '' : ' off'), style: '--c:' + o.color },
        h('i', { className: 'ini', ariaHidden: true }, [...o.name][0].toUpperCase()),
        h('span', {}, h('b', {}, mine ? `${o.name} (Ty)` : o.name),
          h('small', {}, [o.bot ? '🤖 bot' : o.online ? 'w grze' : '📵 brak połączenia', s.multi && `para ${x.n}`].filter(Boolean).join(' · '))),
        mine
          ? h('button', { type: 'button', ariaLabel: 'Zmień imię lub kolor', onclick: () => { editing = true; rerender(); } }, '✏️')
          : (s.pair === 1 || x.n === s.pair || o.bot) && h('button', { type: 'button', ariaLabel: `Usuń gracza ${o.name}`,
              onclick: () => ask('x', `Usunąć z gry: ${o.name}? Miejsce się zwolni.`, 'Usuń', () => act('kick', String(x.n), String(seat))) }, '✕'));
    })),
    // trying things out alone: the bot partner can go, and a couple of bots can join for the ranking
    menu && other.bot && h('div', { className: 'row' },
      btn('Usuń bota', () => act('bot'), 'ghost'),
      btn(s.pairs.some(x => x.players.every(o => o.bot)) ? 'Usuń parę botów' : 'Dodaj parę botów', () => act('botpair'), 'ghost')));
}

// Before the first question of a game with points: what the loser does for you. The partner does not see it.
let restake = ''; // the step at which a stake already set is being changed
const stakeScreen = (s, { p }) => {
  const set = async value => { if (await act('stake', '', value)) { restake = ''; rerender(); } };
  if (p.ready && restake !== s.step) return [look(missing(s), s.myStake ? `„${s.myStake}”` : 'Grasz bez stawki', eye('🤫')), btn('Zmień', () => { restake = s.step; rerender(); }, 'ghost'), actions(quitBtn())];
  return [
    h('p', { className: 'dim roundline', style: '--p:0%' }, 'Stawka'),
    h('h2', {}, 'Co zrobi dla Ciebie przegrany?'),
    h('p', { className: 'dim' }, 'Partner tego nie widzi. Jeśli wygrasz, wyskoczy z koperty.'),
    h('div', { className: 'menu ideas' }, (s.ideas || []).map(t => h('button', { type: 'button', ariaPressed: s.myStake === t, onclick: () => set(t) }, h('b', {}, t)))),
    h('form', { className: 'own', onsubmit: e => { e.preventDefault(); set(e.target.stake.value); } },
      h('input', { name: 'stake', maxLength: 80, required: true, autocomplete: 'off', enterKeyHint: 'done', placeholder: 'Własny pomysł', ariaLabel: 'Własna stawka' }), h('button', { className: 'btn' }, 'Dodaj')),
    btn('Bez stawki', () => set(''), 'ghost'),
    actions(quitBtn()),
  ];
};

// What the phone asks you to do, per kind of question; q = c plus { about, mineQ, mine }.
// Choices and scales (and any new kind) fall through to TASK.default.
const TASK = {
  pick: () => 'Szczera odpowiedź czy zadanie do zrobienia?',
  draw: (s, q) => `Co rysuje ${q.about.name}? Patrz na projektor i zgaduj`,
  text: () => 'Pierwsze skojarzenie, jedno słowo',
  yesno: () => 'Tajne: ekran pokaże tylko wspólne TAK',
  dare: (s, q) => s.q.options[0] === 'Finał' ? 'Gdy skończycie, oboje dotknijcie „Zrobione”' : s.q.options[0] === 'Kara' ? 'Kary się nie ocenia. Po wszystkim oboje stuknijcie „Dalej”'
    : s.timer === 'ready' ? 'Dotknij Start, gdy zaczynacie' : s.timer === 'done' ? '⏰ Czas minął, oceń'
    : q.mineQ ? '🤫 Sekretne, tylko Ty to widzisz' : 'Oceń, gdy skończy',
  choose: (s, q) => `Wybierz wyzwanie, które zrobi ${q.about.name}`,
  write: () => 'Napisz prawdę i dwa zmyślenia, po 1–3 słowa',
  finish: () => 'Dokończ zdanie: prawdą albo ściemą',
  default: (s, q) => s.mode === 'blef' ? (s.q.options.length === 3 ? 'Która odpowiedź jest prawdziwa?' : 'Prawda czy ściema?')
    : !q.about ? 'Wybierz w tajemnicy' : q.mineQ ? '🙋 Pytanie o Ciebie, odpowiedz szczerze' : `🔮 Zgadujesz, co odpowie ${q.about.name}`,
};

// The word form of "telepatia" and of guessing a drawing.
const wordForm = (s, q) => q.mine != null
  ? [h('div', { className: 'badge', style: '--c:' + q.p.color }, s.myText), btn('Zmień słowo', () => { draft = s.myText; act('change'); }, 'ghost')]
  : h('form', { className: 'stack', onsubmit: e => {
      e.preventDefault();
      const word = $('word').value;
      $('word').value = ''; // cleared at once, so the next guess in "rysowanie" can be typed right away
      act('answer', '', word);
    } },
      s.q.kind === 'draw' && clock(s),
      h('input', { id: 'word', maxLength: 30, required: true, autocapitalize: 'off', autocomplete: 'off', enterKeyHint: 'send', ariaLabel: 'Twoje skojarzenie', placeholder: s.q.kind === 'draw' ? 'Co to jest?' : 'Twoje słowo', value: s.q.kind === 'draw' ? '' : draft }),
      h('button', { className: 'btn' }, 'Wyślij'));

// The pad: a tile for each answer, in the shape and color the projector shows it, with its text so a tap is never a guess.
const tiles = (q, list, send = i => act('answer', '', String(i))) => h('div', { className: 'padgrid n' + list.length }, list.map(([shape, color, text], i) => h('button', {
  className: 'btn pick' + (text.length > 60 ? ' long' : ''), type: 'button', ariaPressed: q.mine === i, style: '--k:' + color,
  onclick: () => { play('tick'); send(i); },
}, h('i', { className: 'shape', ariaHidden: true }, shape), h('span', {}, text))));

// Moving the slider takes longer than the 3-2-1 before the result: an answer already sent is taken back first,
// and the new one waits for that, so it never gets there before it.
let taking = null, sent = null; // on their way: taking the answer back, and the answer
const takeBack = (step = last.step) => { if (last.myAnswer != null || sent) taking ||= Promise.resolve(sent).then(() => act('change', '', '', step)).finally(() => { taking = null; }); };

// How you answer, per kind of question. Choices fall through to ANSWER.default. Until the 3-2-1 before
// the result ends, everything stays in place and the answer may still be changed.
const ANSWER = {
  talk: s => btn(s.round === s.rounds ? 'Zakończ rozmowę' : 'Dalej', () => act('next')),
  dare: (s, q) => s.q.options[0] === 'Finał' ? btn('Zrobione', () => act('next'))
    : s.q.options[0] === 'Kara' ? btn('Dalej', () => act('next'))
    : [s.timer === 'ready' && btn('Start', () => act('timer')),
    // the partner may judge at any time: the one doing it can give up before the clock ends; "bez pasa" leaves only Zaliczone
    !q.mineQ && tiles(q, [['✓', '#3dffa8', 'Zaliczone'], ['✕', '#ff3d9a', 'Nie zaliczone']].slice(0, s.noPass ? 1 : 2)),
    !q.mineQ && s.noPass && h('p', { className: 'dim' }, '🔒 Bez pasa: tym razem nie ma „Nie zaliczone”')],
  // (a typed Enter must not split an answer)
  write: (s, q) => q.mineQ && h('form', { className: 'stack bluff', onsubmit: e => {
    e.preventDefault();
    act('answer', '', new FormData(e.target).getAll('st').map(t => t.replace(/\s+/g, ' ').trim()).join('\n'));
  } },
    h('h2', {}, s.q.text),
    ['Prawda', 'Zmyślenie', 'Zmyślenie'].map((label, i) => h('label', { className: i ? '' : 'true' }, h('small', {}, label),
      h('input', { name: 'st', maxLength: 60, required: true, autocomplete: 'off', enterKeyHint: i < 2 ? 'next' : 'send' }))),
    h('button', { className: 'btn' }, 'Gotowe')),
  finish: (s, q) => q.mineQ && h('form', { className: 'stack bluff', onsubmit: e => e.preventDefault() },
    h('h2', {}, s.q.text),
    h('input', { name: 'st', maxLength: 60, required: true, autocomplete: 'off', enterKeyHint: 'done', ariaLabel: 'Koniec zdania', placeholder: 'kilka słów' }),
    // which of the two it is: a button each, as Enter alone must not choose
    tiles(q, [['✓', '#3dffa8', 'To prawda'], ['🤥', '#ff3d9a', 'To ściema']], i => { const f = document.querySelector('.bluff'); if (f.reportValidity()) act('answer', String(i), f.st.value.replace(/\s+/g, ' ').trim()); })),
  text: wordForm,
  draw: wordForm,
  scale: (s, q) => [h('div', { className: 'stack' }, h('div', { className: 'big', id: 'val' }, String(draft)),
    h('input', { type: 'range', min: 0, max: s.q.max || 100, value: draft, ariaLabel: s.q.text,
      oninput: e => { draft = +e.target.value; $('val').textContent = draft; takeBack(); } }),
    h('div', { className: 'ends' }, ends(s.q).map(t => h('span', {}, t)))),
    h('button', { className: 'btn', type: 'button', disabled: q.mine === draft, onclick: async () => { play('tick'); await taking; await (sent ||= act('answer', '', String(draft))); sent = null; } }, q.mine === draft ? '✓ Wysłane' : 'Zatwierdź')],
  yesno: (s, q) => tiles(q, [['✓', '#3dffa8', s.q.options[0]], ['✕', '#ff3d9a', s.q.options[1]]]),
  default: (s, q) => tiles(q, s.q.options.map((text, i) => [optShape(s, i), optColor(s, i), text])),
};

// drawing needs the whole phone screen: just the word, the clock and the pad
const swatch = (color, name, i, label) => h('button', {
  type: 'button', className: label ? 'eraser' : '', ariaLabel: label ? null : 'Kolor: ' + name, ariaPressed: penColor === i, style: '--c:' + color,
  onclick: () => { penColor = i; for (const b of document.querySelectorAll('.swatches button, .eraser')) b.setAttribute('aria-pressed', b.pen === i); }, pen: i,
}, label);
const drawerScreen = s => [
  h('div', { className: 'row' }, h('h2', {}, s.q.text), clock(s)),
  pad(s),
  h('div', { className: 'swatches' }, PALETTE.slice(0, ERASER).map(([color, name], i) => swatch(color, name, i))),
  h('div', { className: 'row tools' }, swatch('#fff', 'gumka', ERASER, 'Gumka'), btn('Cofnij', undoPad, 'ghost'), btn('Wyczyść', () => ask('x', 'Wyczyścić cały rysunek?', 'Wyczyść', clearPad), 'ghost')),
  actions(banBtn(s), quitBtn()),
];

// dares, bluffs and drawings go round the table: the couples whose turn it is not just watch
const watchScreen = s => [
  roundLine(s),
  h('h2', {}, `Teraz gra: ${pairName(activePair(s))}`),
  h('p', { className: 'dim' }, 'Patrzcie na ekran. Wasza kolej zaraz przyjdzie.'),
  actions(skipBtn(s, true), quitBtn()), // the couple whose turn it is may have gone home
];

// What goes on, with a sign in front. As tall as the line with the task, so the answers under it stay where they are.
const bar = (sign, head, text) => h('div', { className: 'waiting' }, sign, h('div', {}, h('b', { id: 'status' }, head), h('small', {}, text)));

function questionScreen(s, c) {
  if (s.duel) return duelScreen(s, c);
  if (s.active && s.active !== s.pair) return watchScreen(s);
  const k = s.q.kind, q = { ...c, about: subj(s), mineQ: s.me === s.subject, mine: s.myAnswer };
  const dare = k === 'dare' && s.q.options[0]; // Prawda, Wyzwanie, Kara or Finał
  const penalty = k === 'choose' || dare === 'Kara'; // not judged, skipped or banned: Dalej ends it
  const doing = q.mineQ && (dare === 'Prawda' || dare === 'Wyzwanie');
  if (draftOf !== stage(s)) { draft = k === 'text' ? '' : s.myAnswer ?? Math.round((s.q.max || 100) / 2); draftOf = stage(s); }
  if (k === 'draw' && q.mineQ) return drawerScreen(s);
  const more = actions(skipBtn(s), !penalty && banBtn(s), quitBtn());
  // a question about one of you: what to do is underlined in the partner's color for the guesser
  const quiz = q.about && (k === 'choice' || k === 'scale') && s.mode !== 'blef';
  // the question itself is read on the projector; the phone is the pad
  const top = [roundLine(s), againLine(s)];
  // (not over your own answers: writing them is the whole screen)
  const writes = k === 'write' || k === 'finish';
  const turn = (q.about || k === 'dare') && (k === 'pick' || k === 'dare' || k === 'choose' || s.mode === 'blef') && !(writes && q.mineQ) && spot(
    k === 'dare' || k === 'choose' ? `${k === 'choose' ? 'Kara' : dare} dla${q.mineQ ? ' Ciebie' : ''}` : s.mode === 'blef' ? (q.mineQ ? 'Blefujesz' : 'Blefuje') : q.mineQ ? 'Twoja kolej' : 'Wybiera', q.about);
  // nothing to do on the phone: say so, and point at the projector
  const idle = c.p.ready ? missing(s)
    : s.mode === 'blef' && q.mineQ && q.mine != null ? c.waiting
    : !q.mineQ && k === 'pick' ? 'Zaraz zobaczysz zadanie'
    : doing && s.picked != null ? ['✓ Zaliczone!', '✕ Nie zaliczone'][s.picked]
    : doing && !s.timer && !s.secret ? (dare === 'Prawda' ? 'Odpowiedz szczerze, na głos' : 'Zrób to teraz')
    : q.mineQ && k === 'choose' ? `${c.other.name} wybiera dla Ciebie wyzwanie`
    : !q.mineQ && writes ? `${q.about.name} pisze, a potem zgadujesz, co jest prawdą`
    : null;
  if (idle) return [top, turn, look(idle), more];
  const secret = doing && s.secret && h('h2', {}, s.q.text);
  if (doing && s.timer === 'on') return [top, turn, secret, look('', 'Czas leci', clock(s)), more];
  if (doing && s.timer === 'done') return [top, turn, secret, look(`${c.other.name} ocenia`, 'Czas minął', eye('⏰')), more];
  // a talk card: read it on the projector, talk, then Dalej here
  if (k === 'talk') return [top, look(`${s.q.options[0]} · porozmawiajcie`), ANSWER.talk(s), more];
  return [
    top,
    turn,
    // answered: who is still missing, then the 3-2-1 before the result
    q.mine != null ? bar(s.closing ? countdown('closing') : dots(), c.waiting, k === 'scale' ? 'przesuń suwak, żeby zmienić' : 'możesz zmienić zdanie')
      : s.timer === 'on' ? bar(clock(s), 'Czas leci', 'możesz ocenić wcześniej')
      : h('p', { className: 'do', id: 'status', style: '--c:' + (quiz && !q.mineQ ? q.about.color : c.p.color) }, (TASK[k] || TASK.default)(s, q)),
    secret,
    (ANSWER[k] || ANSWER.default)(s, q),
    k === 'draw' && btn('Poddaję się, pokaż hasło', () => ask('skip', 'Pokazać hasło? Nikt nie dostanie punktów.', 'Poddaję się', () => act('giveup')), 'ghost'),
    more,
  ];
}

// The result belongs to the projector: the phone does not spoil it, it says to look up. Everyone taps Dalej to
// go on, but Dalej stays locked for WAIT, so nobody skips the result before it was read
// (the browser test shortens it in localStorage, or it would wait minutes in total).
let WAIT = 5000, since = {};
try { const w = localStorage.getItem('duet-wait'); if (w && +w >= 0) WAIT = +w; } catch {}
const unlocked = s => Math.min(1, (Date.now() - (since[stage(s)] ||= Date.now())) / (s.phase === 'end' ? WAIT * .8 : WAIT)); // 0-1; with no WAIT at all NaN or Infinity, both unlocked
const nextBtn = (s, label = 'Dalej') => h('button', { className: 'btn later', type: 'button', disabled: unlocked(s) < 1, style: '--p:' + unlocked(s), onclick: () => act('next') }, label);
const lookUp = text => h('div', { className: 'look up' }, eye('👀'), h('b', {}, 'Podnieś wzrok'), h('p', { className: 'dim' }, text));
const revealScreen = (s, { p }) => [
  roundLine(s),
  p.ready ? look(missing(s)) : lookUp('Wynik jest na projektorze'),
  !p.ready && nextBtn(s, s.round === s.rounds ? 'Zobacz wynik' : 'Dalej'),
  actions(!s.duel && banBtn(s), quitBtn()),
];
setInterval(() => { // Dalej fills up while the result is read, then unlocks; the envelope waits for the winner's name the same way
  const b = document.querySelector('.btn.later:disabled, .soon');
  if (b && unlocked(last) < 1) b.style.setProperty('--p', unlocked(last)); else if (b) rerender();
}, 100);

// a letter for a year from now: only its writer sees it before then
const capsule = s => s.canWrite && h('form', { className: 'capsule', onsubmit: e => { e.preventDefault(); act('letter', '', e.target.letter.value); } },
  h('p', {}, '📬 List do Was za rok'),
  h('textarea', { name: 'letter', rows: 3, maxLength: 200, required: true, value: s.myLetter || '', placeholder: 'Jedno zdanie, które przeczytacie za rok', ariaLabel: 'List do Was za rok' }),
  h('button', { className: 'btn ghost' }, s.myLetter ? 'Popraw list' : 'Schowaj do kapsuły'),
  s.myLetter && h('p', { className: 'dim' }, '✓ List czeka w kapsule. Otworzycie go za rok.'));
let capsuleDay = ''; // the day it was shown, and the end screen it was shown on: a reload of that screen keeps it
try { capsuleDay = localStorage.getItem('duet-capsule') || ''; } catch {}
const capsuleOnce = s => { // at the end of the first game of the day; after that it waits behind ⚙️
  const day = new Date().toDateString(), here = day + '|' + s.step;
  if (s.canWrite && !capsuleDay.startsWith(day)) {
    capsuleDay = here;
    try { localStorage.setItem('duet-capsule', here); } catch {}
  }
  return capsuleDay === here && capsule(s);
};
const menuBtn = (cls = '') => h('button', { type: 'button', className: cls, onclick: () => ask('menu', 'Wrócić do menu? Wynik zniknie z ekranu.', 'Wróć do menu', () => act('quit')) }, cls ? 'Menu' : withIco('menu', 'Wróć do menu'));
function endScreen(s, { p }) {
  // a rematch takes both: the other one may still be reading the result or writing the letter
  if (s.end === 'koniec') return [h('div', { className: 'endcard' }, recap(s)),
    h('button', { className: 'btn', type: 'button', disabled: !!p.ready, onclick: () => act('again') }, p.ready ? missing(s) : 'Jeszcze raz'), menuBtn('btn ghost'), capsuleOnce(s)];
  const more = actions(menuBtn());
  if (s.sealed) {
    if (unlocked(s) < 1) return [h('div', { className: 'soon' }, lookUp('Liczymy punkty')), more]; // the projector names the winner first
    const winner = s.players[s.winner], mine = !winner || s.winner === s.me;
    return [mine ? look('Nagroda czeka na projektorze', winner ? 'Wygrana!' : 'Remis!', eye('💌')) : look(`Kopertę otwiera: ${winner.name}`),
      (mine || winner.bot || !winner.online) && btn('Otwórz kopertę', () => act('open'), 'open'), more];
  }
  return [p.ready ? look(missing(s)) : lookUp(s.end === 'pogadanie' ? 'Pogadajcie o tym, a potem Dalej' : 'Wynik jest na projektorze'), !p.ready && nextBtn(s), more];
}

// ---- the duel: a short task after another; the phone runs and times them, so a slow connection costs nobody a point ----
// task: what this phone did in the stage on now; began: when it started, own: the first pick of "szybko", el: the game of "refleks"
let task = { of: '' };
const took = () => Math.max(0, Math.round(performance.now() - task.began));
function duelScreen(s, c) {
  const d = s.duel, [icon, name, how] = taskOf(d), me = d.sides[d.mine], more = actions(quitBtn());
  if (task.of !== stage(s)) task = { of: stage(s), began: performance.now() - Math.max(0, s.secs * 1000 - (s.left || 0)) };
  const score = h('div', { className: 'scores' }, d.sides.map((x, i) => h('span', { className: i === d.mine ? 'mine' : '', style: '--c:' + x.colors[0] }, h('small', {}, sideName(x)), h('b', {}, String(x.points)))));
  const send = value => act('answer', '', value);
  const options = (s.q.options || []).map((text, i) => [SHAPES[i], SHAPE_COLORS[i], text]);
  if (d.stage === 'pause') return [score, d.idle ? [look('', 'Gracie dalej?', eye('⏸️')), btn('Gramy dalej', () => act('next'))] : look('Pojedynek ruszy, gdy wszyscy wrócą', 'Chwila przerwy', eye('📵')), more];
  if (d.stage === 'result') return [score, h('div', { className: 'gain' + (me.gain ? ' hit' : '') }, h('b', {}, me.gain ? '+' + me.gain : '0'), h('p', {}, me.gain ? plural(me.gain, 'punkt', 'punkty', 'punktów') : 'Tym razem nic')), more];
  if (d.kind === 'wymien') {
    const who = sideName(d.sides[d.side]), late = d.stage === 'judge';
    if (d.judge === d.mine && d.stage !== 'start') return [score, bar(clock(s), late ? 'Czas minął' : 'Słuchaj i licz', `Trzy rzeczy: ${who}`),
      tiles({}, [['✓', '#3dffa8', 'Zaliczone'], ['✕', '#ff3d9a', 'Nie zaliczone']], i => send(`${1 - i}:${took()}`)), more];
    if (d.stage === 'start') return [score, look(d.side === d.mine ? 'Trzy rzeczy na głos, masz 10 sekund' : d.judge === d.mine ? `Mówi: ${who}. Ty oceniasz.` : `Mówi: ${who}`, d.side === d.mine ? 'Twoja kolej!' : name, eye(icon)), more];
    return [score, d.side === d.mine ? look('Hasło jest na projektorze', late ? 'Czas minął' : 'Wymień 3 na głos!', clock(s)) : look(''), more];
  }
  if (d.stage === 'start') return [score, look(how, name, eye(icon)), more];
  if (d.kind === 'quiz') return [score, bar(clock(s), me.done ? 'Poszło!' : 'Kto pierwszy?', 'pytanie jest na projektorze'),
    h('div', { className: 'once' + (me.done ? ' done' : '') }, tiles({ mine: d.tap?.[0] }, options, i => send(`${i}:${took()}`))), more]; // with two on a side the first tap counts for both
  if (d.tap) return [score, d.kind === 'refleks' ? look('', d.tap[0] < 0 ? { serce: 'Falstart!' }[d.game] || 'Pudło!' : (d.game === 'stoper' ? '± ' : '') + (d.tap[1] / 1000).toFixed(2).replace('.', ',') + ' s', eye(d.tap[0] < 0 ? '🙈' : '👍')) : look('Jeszcze chwila', 'Gotowe!', eye('👍')), more];
  if (d.kind === 'szybko') return [score, bar(clock(s), task.own == null ? 'Co wolisz?' : `Co wybierze ${c.other.name}?`, task.own == null ? 'najpierw Twój wybór' : 'zgadnij'),
    tiles({}, options, i => { if (task.own == null) { task.own = i; rerender(); } else send(`${task.own}:${i}`); }), more];
  return [score, bar(clock(s), name, how), task.el ||= GAMES[d.game](d, send), more];
}

// The small games. Every phone gets the same picture: the same numbers out of the same seed (mulberry32).
const dice = seed => () => {
  seed = seed + 0x6D2B79F5 | 0;
  let t = Math.imul(seed ^ seed >>> 15, 1 | seed);
  t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t;
  return ((t ^ t >>> 14) >>> 0) / 4294967296;
};
const HEART = 'M12 21C6 16.5 2 13 2 8.5 2 5.5 4.3 3.5 7 3.5c2 0 3.8 1 5 3 1.2-2 3-3 5-3 2.7 0 5 2 5 5 0 4.5-4 8-10 12.5z';
const TWINS = ['OQ', 'bd', 'EF', '69', 'mn', '8B', 'pq', 'CG', 'VY', 'ij'];
const GAMES = {
  // the heart lights up after d.ask[0] ms; a tap before that is a false start
  serce(d, send) {
    const hit = () => send(el.classList.contains('on') ? `0:${Math.max(0, took() - d.ask[0])}` : '-1:0');
    const el = h('button', { type: 'button', className: 'heartgame', ariaLabel: 'Serce', onpointerdown: hit, onclick: hit });
    el.innerHTML = `<svg viewBox="0 0 24 24"><path d="${HEART}"/></svg>`;
    setTimeout(() => el.classList.add('on'), Math.max(0, d.ask[0] - took()));
    return el;
  },
  // d.ask: how many hearts there are, then the numbers to pick from; a few other signs hide among them
  policz(d, send) {
    const r = dice(d.seed), [n, ...numbers] = d.ask;
    const cells = Array.from({ length: 42 }, (_, i) => [r(), i]).sort((a, b) => a[0] - b[0]).slice(0, n + 12).map(x => x[1]);
    const other = ['M12 3 22 21H2z', 'M12 2 21 12 12 22 3 12z', 'M4 4h16v16H4z', 'M12 2a10 10 0 1 0 .1 0z'];
    const field = h('div', { className: 'field', ariaHidden: true });
    field.innerHTML = `<svg viewBox="0 0 210 180">${cells.map((at, i) => `<path transform="translate(${at % 7 * 30 + 3} ${Math.floor(at / 7) * 30 + 3}) rotate(${Math.round(r() * 50 - 25)} 12 12)" d="${i < n ? HEART : other[i % 4]}"/>`).join('')}</svg>`;
    return h('div', { className: 'countgame' }, field, h('div', { className: 'numbers' }, numbers.map(k => h('button', { type: 'button', onclick: () => send(`${k === n ? 0 : -1}:${took()}`) }, String(k)))));
  },
  // one letter of thirty differs; a wrong tap costs a second
  inny(d, send) {
    const r = dice(d.seed), twins = [...TWINS[Math.floor(r() * TWINS.length)]], odd = twins.splice(Math.floor(r() * 2), 1)[0], at = Math.floor(r() * 30);
    const el = h('div', { className: 'oddgame' }, Array.from({ length: 30 }, (_, i) => h('button', { type: 'button', onclick: () => {
      if (i === at) return send(`0:${took()}`);
      el.classList.add('wrong');
      setTimeout(() => el.classList.remove('wrong'), 1000);
    } }, i === at ? odd : twins[0])));
    return el;
  },
  // stop at 5.00; the digits fade away after three seconds
  stoper(d, send) {
    const face = h('b', {}), stop = () => send(`0:${Math.min(60000, Math.abs(took() - 5000))}`);
    const el = h('div', { className: 'stopgame' }, face, h('button', { type: 'button', className: 'btn', onpointerdown: stop, onclick: stop }, 'Stop'));
    const of = task.of;
    (function run() {
      face.textContent = (took() / 1000).toFixed(2).replace('.', ',');
      face.classList.toggle('gone', took() > 3000);
      if (task.of === of && last.phase === 'question') requestAnimationFrame(run);
    })();
    return el;
  },
};

const SCREENS = { lobby: lobbyScreen, stake: stakeScreen, question: questionScreen, reveal: revealScreen, end: endScreen };

// ending the game is a vote: the others say yes or no here
function voteBox(v) {
  // a proposal you have to answer stands out; one you made just waits
  return h('div', { className: 'vote' + (v.agreed ? ' sent' : '') },
    h('div', { className: 'vote-icon' }, ico('quit')),
    v.agreed
      ? [h('p', {}, `Czekamy na zgodę: ${v.waiting.join(', ')}`), btn('Wycofaj', () => act('no'), 'ghost')]
      : [h('p', {}, `${v.by} chce zakończyć grę. Zgadzasz się?`),
         h('div', { className: 'vote-buttons' }, h('button', { className: 'btn', type: 'button', onclick: () => act('quit') }, iconed('✓', 'Zgoda')),
           h('button', { className: 'btn ghost', type: 'button', onclick: () => act('no') }, iconed('✕', 'Nie')))]);
}

// After a hit the whole phone flashes green, together with the verdict on the projector.
function flash(delay) {
  if (still.matches) return;
  const el = h('div', { className: 'flash', ariaHidden: true, style: `--t:${delay}s` });
  document.body.append(el);
  setTimeout(() => el.remove(), delay * 1000 + 900);
}

let draft = 50, draftOf = ''; // the slider's position, or the word being changed, kept across re-renders of the same question
let last = { phase: 'lobby', players: [], me: -1 }, lastKey = '', shown = {};
function show(s) {
  last = s;
  tint(s.mode);
  if (s.phase !== 'lobby') editing = settings = back = false, page = 0; // a started game takes the phone back
  const p = s.players[s.me], other = s.players[1 - s.me];
  const inGame = p && !editing;
  const menu = inGame && s.phase === 'lobby' && other && other.online;
  const home = s.pair === 1 && !s.multi; // the saved list, stats and backup: couple 1, no guests around
  $('join').hidden = !!inGame;
  $('cancelEdit').hidden = !p;
  document.querySelector('main').classList.toggle('in', !!inGame);
  document.querySelector('main').classList.toggle('drawing',
    !!inGame && s.phase === 'question' && s.q.kind === 'draw' && s.me === s.subject);
  const taken = s.pairs.flatMap(x => x.players).filter(o => !(p && o.name === p.name && o.color === p.color)).map(o => o.color);
  const free = COLORS.find(c => !taken.includes(c)); // none at a full table: keep the color, the game says why there is no seat
  if (!inGame && (taken.includes(me.color) && free || taken.join() !== worn.join())) { // the projector tells you apart by color
    if (taken.includes(me.color) && free) me.color = free;
    worn = taken;
    drawColors();
  }
  if (!inGame) { lastKey = ''; return $('app').replaceChildren(); }

  // Who has answered changes while you are still choosing: update that line only,
  // so a re-render never interrupts dragging the slider.
  const waiting = s.phase !== 'question' || s.myAnswer == null ? ''
    : s.closing ? (s.mode === 'wyzwania' || s.mode === 'tak' && s.round < s.rounds ? 'Zaraz gramy dalej' : 'Zaraz wynik')
    : !s.answered[1 - s.me] ? `${other.name} jeszcze myśli…` : s.multi ? 'Czekamy na pozostałe pary…' : '✓ Wysłane';
  // ...and a partner's phone locking must not wipe what you are typing.
  timeLeft(s);
  // (Fields are removed rather than overwritten: a field that appears later would change the key order.)
  const { answered, left, guesses, closing, ...rest } = s;
  const key = JSON.stringify({ ...rest, closing: !!closing, players: s.players.map(o => o.name + o.color + !!o.ready), menu });
  if (key === lastKey) {
    if ($('status') && s.myAnswer != null) $('status').textContent = waiting;
    return;
  }
  lastKey = key;
  // a new screen slides in; small updates of the same one do not
  const main = document.querySelector('main'), here = [stage(s), editing, page, settings, restake, task.own != null && task.of === stage(s)].join(), fresh = here !== shown.here;
  if (fresh) {
    main.classList.remove('fresh');
    void main.offsetWidth; // restart the animation
    main.classList.add('fresh');
    main.classList.toggle('back', back);
    back = false;
    scrollTo(0, 0);
    const hit = s.duel ? s.duel.side === s.duel.mine : s.phase === 'reveal' && verdict(s).hit;
    if (shown.here && s.phase === 'reveal' && hit) flash(verdictAt(s));
    if (shown.here && s.phase === 'question' && (s.found || []).length > shown.found) flash(0);
    sheetOpen = false, asked = null; // a new screen asks anew
    $('err').textContent = ''; // about the screen before
    if (s.phase !== 'lobby') $('note').textContent = ''; // in the menu "Kopia wczytana" comes with a new screen
  }
  if (s.vote) asked = null; // the vote needs its answer first
  shown = { here, found: (s.found || []).length };
  // (a question over the pad does not count: a line lost right after "Wyczyść" is worse than a stray dot)
  guard([s.step, here, s.vote?.by, main.classList.contains('drawing') || asked?.text].join('|'));

  // a couple that sat down while a game was on waits for the next one
  if (s.phase !== 'lobby' && !s.pairs.some(x => x.n === s.pair)) {
    return $('app').replaceChildren(h('div', { className: 'badge', style: '--c:' + p.color }, p.name),
      h('p', { className: 'dim' }, 'Gra już trwa. Dołączycie do następnej, patrzcie na ekran.'));
  }

  // one function per screen; a vote to skip or end shows above whatever screen it is
  const kids = (SCREENS[s.phase] || endScreen)(s, { p, other, menu, home, waiting });
  if (s.vote || asked) kids.push(h('div', { className: 'overlay', role: 'alertdialog', ariaModal: true, ariaLabel: asked ? asked.text : 'Głosowanie' }, asked ? askBox(asked) : voteBox(s.vote)));
  // a new screen is built anew; on the same one only what changed is updated
  if (fresh) $('app').replaceChildren(...kids.flat(Infinity).filter(Boolean)); else morph($('app'), kids);
  // the vote is a plain div too: focus goes into it when it appears and back to where it was (or to ⋯) when it goes
  const ov = $('app').querySelector('.overlay');
  if (ov && !ov.contains(document.activeElement)) { voteFrom ||= document.activeElement; ov.querySelector('button').focus(); }
  else if (!ov && voteFrom) { (voteFrom.isConnected ? voteFrom : document.querySelector('button.more'))?.focus(); voteFrom = null; }
}
let voteFrom = null;
// Escape closes what is open: a vote means "Nie" (or takes back one's own proposal), the sheet just closes
addEventListener('keydown', e => {
  if (e.key !== 'Escape') return;
  if (asked) settled()(); else if ($('app').querySelector('.overlay')) act('no'); else if (sheetOpen) toggleSheet(false);
});

let first = true;
live('/events?id=' + me.id, s => {
  // A phone that played before goes straight in when the page opens. Only then:
  // someone removed from the table later must not bounce right back.
  if (first && s.me < 0 && me.name) join().then(ok => {
    const mine = s.pairs.find(x => x.n === me.pair + 1);
    if (ok === false && mine && mine.players.length === 2 && !mine.players.some(o => o.name.toLowerCase() === me.name.toLowerCase())) {
      $('err').textContent = `Twoje miejsce w parze ${mine.n} zajął ktoś inny. Poproś parę 1 o usunięcie tamtego gracza (✕ w menu) i stuknij Dołącz albo wybierz inną parę.`;
    }
  });
  first = false;
  try { show(s); } catch (e) { lastKey = ''; throw e; } // a screen that failed to build is built again by the next state
});
