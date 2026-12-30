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

// One row of options from the menu (mode / tone / length); either phone may change it.
function picker(s, key, title) {
  return h('fieldset', { className: 'picker ' + key }, h('legend', {}, title),
    s.menu[key].map(o => h('button', {
      type: 'button', ariaPressed: s.cfg[key] === o.id, onclick: () => act('config', key, o.id),
    }, o.name)));
}

// The gear the couple has at home, any of the four: a dare that needs other gear is left out. Only the household sees it.
const gearPicker = s => s.canWrite && (s.cfg.mode === 'wyzwania' || s.cfg.mode === 'mix') && h('fieldset', { className: 'picker gear' }, h('legend', {}, 'Gadżety do wyzwań'),
  s.menu.gear.map(o => h('button', { type: 'button', ariaPressed: (s.gear || []).includes(o.id), onclick: () => act('config', 'gear', o.id) }, o.name)));

// The games as a row of cards to swipe through. The row keeps its scroll position across re-renders,
// and the chosen card slides into view when it changes or the menu comes back after a game.
function modeCards(s) {
  const row = h('div', { className: 'picker mode cards', role: 'group', ariaLabel: 'Gra' },
    s.menu.mode.map(o => h('button', {
      type: 'button', className: 'mode-card', ariaPressed: s.cfg.mode === o.id, onclick: () => act('config', 'mode', o.id),
      disabled: (s.solo || []).includes(o.id),
    }, h('span', { className: 'icon', ariaHidden: true }, (MODE_INFO[o.id] || ['🎮'])[0]), h('b', {}, o.name), h('small', {}, (MODE_INFO[o.id] || ['', ''])[1]))));
  requestAnimationFrame(() => { // the row on the page (a re-render keeps the old one, with its scroll position)
    const on = document.querySelector('.picker.mode');
    if (!on || on.shown === s.cfg.mode) return;
    on.querySelector('[aria-pressed="true"]')?.scrollIntoView({ inline: 'center', block: 'nearest', behavior: on.shown && !matchMedia('(prefers-reduced-motion: reduce)').matches ? 'smooth' : 'instant' });
    on.shown = s.cfg.mode; // a property, not an attribute: morph() leaves it alone
  });
  return row;
}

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
    ctx.strokeStyle = PALETTE[penColor][0];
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

let infoOpen = false; // the folded-away "players and backup" section

// no step: a stake typed as the partner taps Start still counts for that game
const saveStake = async () => { if (await post('/api/act', { act: 'stake', value: $('stake').value })) $('note').textContent = '✓ Stawka zapisana'; };
$('stake').onchange = saveStake;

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
};
const ico = name => { const i = h('i', { className: 'ico', ariaHidden: true }); i.innerHTML = `<svg viewBox="0 0 24 24">${ICONS[name]}</svg>`; return i; };
const withIco = (name, label) => [ico(name), h('span', {}, label)];
const quitBtn = () => h('button', { type: 'button', onclick: () => ask('quit', 'Zakończyć grę i wrócić do menu?', 'Zakończ', () => act('quit')) }, withIco('quit', 'Zakończ grę'));
const skipBtn = () => h('button', { type: 'button', onclick: () => ask('skip', 'Pominąć tę rundę? Nikt nie dostanie punktów.', 'Pomiń', () => act('skip')) }, withIco('skip', 'Pomiń rundę'));
// a question you never want again: gone from every later game (the household decides, not guests)
const banBtn = s => s.pair === 1 && h('button', { type: 'button', disabled: !!s.banned,
  onclick: () => ask('ban', 'To pytanie już nigdy nie wróci. Na pewno?', 'Nie pokazuj', () => act('ban')) }, s.banned ? '✓ Nie wróci' : withIco('ban', 'Nie pokazuj więcej'));
const roundLine = s => h('p', { className: 'dim roundline', style: `--p:${100 * s.round / s.rounds}%` }, roundText(s));
// everyone taps Dalej before the game goes on: who is still missing (when couples take turns, only the one playing counts)
const missing = s => {
  const names = (s.phase === 'question' && s.active ? [activePair(s)] : s.pairs).flatMap(x => x.players).filter(o => !o.bot && !o.ready).map(o => o.name);
  return names.length > 2 ? 'Czekamy na pozostałych' : 'Czekamy na: ' + names.join(', ');
};

function lobbyScreen(s, { p, other, menu, home }) {
  return [
    // the time capsule: a letter written a year ago is waiting
    menu && home && s.lettersDue > 0 && !s.letters && btn(`📬 Otwórzcie ${s.lettersDue > 1 ? 'listy' : 'list'} sprzed roku`, () => act('letters')),
    s.letters && btn('Schowaj listy', () => act('letters'), 'ghost'),
    s.month && btn('Zamknij podsumowanie miesiąca', () => act('month'), 'ghost'),
    homeHint(),
    wakeHint(),
    menu
      ? [modeCards(s),
         picker(s, 'tone', 'Ton'), gearPicker(s), picker(s, 'length', 'Długość'),
         btn('Start', async () => { await saveStake(); play('next'); act('start'); }, 'after start')]
      : other
      ? h('p', { className: 'dim' }, `Czekamy, aż ${other.name} wróci…`)
      : [h('div', { className: 'look' }, eye('📱'), h('b', {}, 'Czekamy na drugą osobę'), h('p', { className: 'dim' }, 'Niech zeskanuje kod QR z projektora'), dots()),
         btn('Zagraj z botem (test w pojedynkę)', () => act('bot'), 'ghost')],
    playersBox(s, other, menu),
    // everything not needed every evening, folded away; stays open across re-renders,
    // or any update would fold it away under your finger
    h('details', { className: 'after', open: infoOpen, ontoggle: e => { infoOpen = e.target.open; } }, h('summary', {}, ico('menu'), h('span', {}, 'Więcej opcji'), h('i', { className: 'chev', ariaHidden: true }, '›')),
      menu && home && s.listLen > 0 && btn(s.list ? 'Ukryj naszą listę' : `Pokaż na ekranie naszą listę (${s.listLen})`, () => act('list'), 'ghost'),
      menu && home && s.hasStats && btn(s.stats ? 'Ukryj statystyki' : 'Pokaż statystyki na ekranie', () => act('stats'), 'ghost'),
      menu && home && s.hasProfile && btn(s.profile ? 'Ukryj profil pary' : 'Pokaż profil pary na ekranie', () => act('profile'), 'ghost'),
      // the saved list is managed here while the projector shows it
      s.list && h('div', { className: 'yes' }, s.list.map(it => h('div', { className: 'row' },
        h('span', { className: it.done ? 'done' : '' }, it.text),
        h('button', { type: 'button', ariaLabel: it.done ? 'Oznacz jako niezrobione' : 'Oznacz jako zrobione', ariaPressed: it.done, onclick: () => act('yesdone', '', it.text) }, '✓'),
        h('button', { type: 'button', ariaLabel: 'Usuń z listy', onclick: () => ask('x', `Usunąć „${it.text}” z listy?`, 'Usuń', () => act('yesdel', '', it.text)) }, '✕')))),
      btn(muted ? '🔊 Włącz dźwięki na telefonie' : '🔇 Wycisz dźwięki na telefonie', () => {
        muted = !muted;
        try { localStorage.setItem('duet-mute', muted ? '1' : ''); } catch {}
        rerender();
      }, 'ghost'),
      menu && capsule(s),
      home && h('small', {}, 'Kopia zapasowa'),
      home && h('a', { className: 'btn ghost', href: '/api/backup?id=' + me.id, download: '' }, 'Pobierz kopię zapasową'),
      home && h('label', { className: 'btn ghost' }, 'Wczytaj kopię zapasową',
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
  return h('section', { className: 'players after' }, h('small', {}, '👥 Gracze'),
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
  write: () => 'Dwie prawdy i jedno kłamstwo o sobie, zaznacz kłamstwo',
  default: (s, q) => s.mode === 'blef' ? (q.mineQ ? 'Zaznaczone zdanie to Twoje kłamstwo' : 'Które zdanie to kłamstwo?')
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
const tiles = (q, list) => h('div', { className: 'padgrid n' + list.length }, list.map(([shape, color, text], i) => h('button', {
  className: 'btn pick' + (text.length > 60 ? ' long' : ''), type: 'button', ariaPressed: q.mine === i, style: '--k:' + color,
  onclick: () => { play('tick'); act('answer', '', String(i)); },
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
  write: (s, q) => q.mineQ && h('form', { className: 'stack', onsubmit: e => {
    e.preventDefault();
    const f = new FormData(e.target);
    act('answer', f.get('lie'), f.getAll('st').map(t => t.replace(/\s+/g, ' ').trim()).join('\n')); // a typed Enter must not split a statement
  } },
    [0, 1, 2].map(i => h('div', { className: 'stmt' },
      h('textarea', { name: 'st', rows: 2, maxLength: 80, required: true, autocomplete: 'off', placeholder: `Zdanie ${i + 1}`, ariaLabel: `Zdanie ${i + 1}` }),
      h('label', {}, h('input', { type: 'radio', name: 'lie', value: i, required: true }), 'kłamstwo'))),
    h('button', { className: 'btn' }, 'Gotowe')),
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
const drawerScreen = s => [
  h('div', { className: 'row' }, h('h2', {}, s.q.text), clock(s)),
  pad(s),
  h('div', { className: 'swatches' }, PALETTE.map(([color, name], i) => h('button', {
    type: 'button', ariaLabel: 'Kolor: ' + name, ariaPressed: penColor === i, style: '--c:' + color,
    onclick: e => { penColor = i; for (const b of e.currentTarget.parentNode.children) b.setAttribute('aria-pressed', b === e.currentTarget); },
  }))),
  h('div', { className: 'row' }, btn('Cofnij kreskę', undoPad, 'ghost'), btn('Wyczyść', () => ask('x', 'Wyczyścić cały rysunek?', 'Wyczyść', clearPad), 'ghost')),
  actions(banBtn(s), quitBtn()),
];

// dares, bluffs and drawings go round the table: the couples whose turn it is not just watch
const watchScreen = s => [
  roundLine(s),
  h('h2', {}, `Teraz gra: ${pairName(activePair(s))}`),
  h('p', { className: 'dim' }, 'Patrzcie na ekran. Wasza kolej zaraz przyjdzie.'),
  actions(skipBtn(), quitBtn()), // the couple whose turn it is may have gone home
];

// What goes on, with a sign in front. As tall as the line with the task, so the answers under it stay where they are.
const bar = (sign, head, text) => h('div', { className: 'waiting' }, sign, h('div', {}, h('b', { id: 'status' }, head), h('small', {}, text)));

function questionScreen(s, c) {
  if (s.active && s.active !== s.pair) return watchScreen(s);
  const k = s.q.kind, q = { ...c, about: subj(s), mineQ: s.me === s.subject, mine: s.myAnswer };
  const dare = k === 'dare' && s.q.options[0]; // Prawda, Wyzwanie, Kara or Finał
  const penalty = k === 'choose' || dare === 'Kara'; // not judged, skipped or banned: Dalej ends it
  const doing = q.mineQ && (dare === 'Prawda' || dare === 'Wyzwanie');
  if (draftOf !== stage(s)) { draft = k === 'text' ? '' : s.myAnswer ?? Math.round((s.q.max || 100) / 2); draftOf = stage(s); }
  if (k === 'draw' && q.mineQ) return drawerScreen(s);
  const more = actions(k !== 'draw' && !s.noPass && !penalty && skipBtn(), !penalty && banBtn(s), quitBtn());
  // a question about one of you: what to do is underlined in the partner's color for the guesser
  const quiz = q.about && (k === 'choice' || k === 'scale') && s.mode !== 'blef';
  // the question itself is read on the projector; the phone is the pad
  const top = [roundLine(s), againLine(s)];
  // (not over your own statements: writing them is the whole screen)
  const turn = q.about && (k === 'pick' || k === 'dare' || k === 'choose' || s.mode === 'blef') && !(k === 'write' && q.mineQ) && spot(
    k === 'dare' || k === 'choose' ? `${k === 'choose' ? 'Kara' : dare} dla${q.mineQ ? ' Ciebie' : ''}` : s.mode === 'blef' ? (q.mineQ ? 'Blefujesz' : 'Blefuje') : q.mineQ ? 'Twoja kolej' : 'Wybiera', q.about);
  // nothing to do on the phone: say so, and point at the projector
  const idle = c.p.ready ? missing(s)
    : s.mode === 'blef' && q.mineQ && q.mine != null ? c.waiting
    : !q.mineQ && k === 'pick' ? 'Zaraz zobaczysz zadanie'
    : doing && s.picked != null ? ['✓ Zaliczone!', '✕ Nie zaliczone'][s.picked]
    : doing && !s.timer && !s.secret ? (dare === 'Prawda' ? 'Odpowiedz szczerze, na głos' : 'Zrób to teraz')
    : q.mineQ && k === 'choose' ? `${c.other.name} wybiera dla Ciebie wyzwanie`
    : !q.mineQ && k === 'write' ? `${q.about.name} pisze dwie prawdy i jedno kłamstwo, potem zgadujesz`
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
let WAIT = 5000, revealAt = {};
try { const w = localStorage.getItem('duet-wait'); if (w && +w >= 0) WAIT = +w; } catch {}
const unlocked = s => Math.min(1, (Date.now() - (revealAt[s.round] ||= Date.now())) / WAIT); // 0-1; with no WAIT at all NaN or Infinity, both unlocked
const nextBtn = s => h('button', { className: 'btn later', type: 'button', disabled: unlocked(s) < 1, style: '--p:' + unlocked(s), onclick: () => act('next') },
  s.round === s.rounds ? 'Zobacz wynik' : 'Dalej');
const revealScreen = (s, { p }) => [
  roundLine(s),
  p.ready ? look(missing(s)) : h('div', { className: 'look up' }, eye('👀'), h('b', {}, 'Podnieś wzrok'), h('p', { className: 'dim' }, 'Wynik jest na projektorze')),
  !p.ready && nextBtn(s),
  actions(banBtn(s), quitBtn()),
];
setInterval(() => { // Dalej fills up while the result is read, then unlocks
  const b = last.phase === 'reveal' && document.querySelector('.btn.later:disabled');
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
const capsuleOnce = s => { // at the end of the first game of the day; after that it waits under "Więcej"
  const day = new Date().toDateString(), here = day + '|' + s.step;
  if (s.canWrite && !capsuleDay.startsWith(day)) {
    capsuleDay = here;
    try { localStorage.setItem('duet-capsule', here); } catch {}
  }
  return capsuleDay === here && capsule(s);
};
// a rematch takes both: the other one may still be reading the result or writing the letter
const endScreen = (s, { p }) => [h('div', { className: 'endcard' }, summary(s, true)),
  h('button', { className: 'btn', type: 'button', disabled: !!p.ready, onclick: () => act('again') }, p.ready ? missing(s) : 'Jeszcze raz'),
  btn('Menu', () => ask('menu', 'Wrócić do menu? Wynik zniknie z ekranu.', 'Wróć do menu', () => act('quit')), 'ghost'), capsuleOnce(s)];

const SCREENS = { lobby: lobbyScreen, question: questionScreen, reveal: revealScreen, end: endScreen };

// skipping a round or ending the game is a vote: the others say yes or no here
function voteBox(v) {
  const what = v.kind === 'skip' ? 'pominąć tę rundę' : 'zakończyć grę';
  // a proposal you have to answer stands out; one you made just waits
  return h('div', { className: 'vote' + (v.agreed ? ' sent' : '') },
    h('div', { className: 'vote-icon' }, ico(v.kind === 'skip' ? 'skip' : 'quit')),
    v.agreed
      ? [h('p', {}, `Czekamy na zgodę: ${v.waiting.join(', ')}`), btn('Wycofaj', () => act('no'), 'ghost')]
      : [h('p', {}, `${v.by} chce ${what}. Zgadzasz się?`),
         h('div', { className: 'vote-buttons' }, h('button', { className: 'btn', type: 'button', onclick: () => act(v.kind) }, iconed('✓', 'Zgoda')),
           h('button', { className: 'btn ghost', type: 'button', onclick: () => act('no') }, iconed('✕', 'Nie')))]);
}

let draft = 50, draftOf = ''; // the slider's position, or the word being changed, kept across re-renders of the same question
let last = { phase: 'lobby', players: [], me: -1 }, lastKey = '', shown = {};
function show(s) {
  last = s;
  if (s.phase !== 'lobby') editing = false; // the name is edited in the menu; a started game takes the phone back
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
  $('stakeBox').hidden = !(menu && s.scored); // a reward needs a winner, so only in games with points
  if (document.activeElement !== $('stake')) $('stake').value = s.myStake || '';
  if (!inGame) { lastKey = ''; return $('app').replaceChildren(); }
  if (s.phase === 'lobby' || s.phase === 'end') revealAt = {}; // the next game counts its rounds from 1 again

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
  const main = document.querySelector('main'), fresh = stage(s) !== shown.stage || shown.editing !== editing;
  if (fresh) {
    main.classList.remove('fresh');
    void main.offsetWidth; // restart the animation
    main.classList.add('fresh');
    sheetOpen = false, asked = null; // a new screen asks anew
    $('err').textContent = ''; // about the screen before
    if (s.phase !== 'lobby') $('note').textContent = ''; // in the menu "Kopia wczytana" comes with a new screen
  }
  if (s.vote) asked = null; // the vote needs its answer first
  shown = { stage: stage(s), editing };
  // (a question over the pad does not count: a line lost right after "Wyczyść" is worse than a stray dot)
  guard([s.step, editing, s.vote?.kind, s.vote?.by, main.classList.contains('drawing') || asked?.text].join('|'));

  // a couple that sat down while a game was on waits for the next one
  if (s.phase !== 'lobby' && !s.pairs.some(x => x.n === s.pair)) {
    return $('app').replaceChildren(h('div', { className: 'badge', style: '--c:' + p.color }, p.name),
      h('p', { className: 'dim' }, 'Gra już trwa. Dołączycie do następnej, patrzcie na ekran.'));
  }

  // one function per screen; a vote to skip or end shows above whatever screen it is
  const kids = (SCREENS[s.phase] || endScreen)(s, { p, other, menu, home, waiting });
  if (s.vote || asked) kids.push(h('div', { className: 'overlay', role: 'alertdialog', ariaModal: true, ariaLabel: asked ? asked.text : 'Głosowanie' }, asked ? askBox(asked) : voteBox(s.vote)));
  // a new screen is built anew; on the same one only what changed is updated
  if (fresh) $('app').replaceChildren(...kids.flat(3).filter(Boolean)); else morph($('app'), kids);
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
