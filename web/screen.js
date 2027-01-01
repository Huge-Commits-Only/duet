function slot(p, i, sub, done) {
  return h('div', { className: 'slot ' + (p ? (p.online ? 'on' : 'off') : 'empty') + (done ? ' done' : ''), style: p ? '--c:' + p.color : '' },
    h('i', { className: 'ini', ariaHidden: true }, p ? [...p.name][0].toUpperCase() : i + 1),
    h('b', {}, p ? p.name : 'Gracz ' + (i + 1)),
    h('small', {}, !p ? 'czeka na telefon' : p.bot ? '🤖 bot' : !p.online ? '📵 brak połączenia' : sub ?? 'w grze'));
}

// Text as big as its length allows, in projector units; fit() scales the whole screen from there.
const sized = (text, most, least) => '--fs:' + Math.max(least, most * (1 - [...text].length / 90)).toFixed(1);
const heading = text => h('h2', { className: 'ask', style: sized(text, 10, 4.6) }, text);

// One answer: the shape and color the phones show on it, the text and, in the reveal, who picked it.
const card = (text, shape, color, cls, who = []) => h('div', { className: 'choice ' + cls, style: '--k:' + color },
  h('i', { className: 'shape', ariaHidden: true }, shape), h('b', { style: sized(text, 7.5, 3.8) }, text), h('div', { className: 'who' }, who));
const tag = (color, text) => h('span', { style: '--c:' + color }, text);
function choice(s, i) {
  const truth = s.mode === 'blef' && s.answers && s.answers[s.subject] === i;
  const told = truth && s.q.options.length === 3; // of three answers this one is the truth; it was not picked by the one bluffing
  const who = s.answers ? s.players.filter((p, seat) => s.answers[seat] === i && !(told && seat === s.subject)) : [];
  return card(s.q.options[i], optShape(s, i), optColor(s, i), truth || who.length === 2 ? 'picked both' : who.length ? 'picked' : '',
    [told && h('span', { className: 'truth' }, 'PRAWDA'), who.map(p => tag(p.color, short(p.name)))]);
}

// The server sends only what the drawing gained: strokes from stroke `from` on, the first `at` numbers of it
// already here. A fresh stream, or one that missed an update, gets it all (from 0).
let sketch = [], inks = [];
function whole(s) {
  const k = s.from || 0, [tail, ...more] = s.strokes || [];
  sketch = tail ? [...sketch.slice(0, k), (sketch[k] || []).slice(0, s.at || 0).concat(tail), ...more] : [];
  inks = [...inks.slice(0, k), ...(s.colors || [])];
  s.strokes = sketch, s.colors = inks;
}

// One canvas for the whole round: each state paints only the points added since the one before
// (repainting everything every 120 ms made the projector stutter). An undo or a clear repaints it all.
let board = null, boardOf = '', done = []; // done: per stroke its length, first point and color, as painted
function drawing(s) {
  const strokes = s.strokes || [], colors = s.colors || [], of = s.step.split(':')[0] + ':' + s.round; // the game and its round
  if (!board || boardOf !== of) {
    board = h('canvas', { className: 'pad', width: 1000, height: 1000 });
    pen(board);
    boardOf = of;
    done = [];
  }
  const c = board.getContext('2d');
  const grown = strokes.length >= done.length && done.every(([n, x, y, k], i) => strokes[i].length >= n && strokes[i][0] === x && strokes[i][1] === y && (colors[i] || 0) === k);
  if (!grown) {
    c.clearRect(0, 0, 1000, 1000);
    done = [];
  }
  strokes.forEach((st, n) => {
    dip(c, colors[n]);
    for (let i = done[n] ? done[n][0] : 0; i < st.length; i += 2) line(c, st[Math.max(0, i - 2)], st[Math.max(1, i - 1)], st[i] + (i ? 0 : .1), st[i + 1]);
    done[n] = [st.length, st[0], st[1], colors[n] || 0];
  });
  return board;
}

// Statistics across the evenings: three headline numbers, compatibility over time and three short lists.
const tile = (value, label) => h('div', { className: 'tile' }, h('b', {}, value), h('small', {}, label));
function statsPanel(st) {
  const lines = (title, items, fmt) => items.length > 0 && h('div', { className: 'statlist' }, h('small', {}, title),
    items.slice(0, 4).map(l => h('p', {}, h('span', {}, l.name), h('b', {}, fmt(l)))));
  // the compatibility of the latest games on a 0-100 scale; the box has the chart's own proportions,
  // so the dots stay round, and the label of the latest game fits in it
  const n = st.series.length, xy = st.series.map((v, i) => [30 + i * 650 / Math.max(1, n - 1), 110 - v * .9]);
  const [lx, ly] = xy[n - 1] || [0, 0];
  const chart = h('div', { className: 'chart' });
  if (n > 1) chart.innerHTML = `<svg viewBox="0 0 780 125" role="img" aria-label="Zgodność w kolejnych grach">
    <polyline points="${xy.join(' ')}"/>${xy.map(([x, y]) => `<circle cx="${x}" cy="${y}" r="7"/>`).join('')}
    <text x="${lx + 18}" y="${ly + 10}">${st.series[n - 1]}%</text></svg>`;
  return [
    h('h2', {}, 'Wasze statystyki'),
    h('div', { className: 'tiles' },
      tile(st.evenings, plural(st.evenings, 'wieczór', 'wieczory', 'wieczorów')),
      tile(st.games, plural(st.games, 'rozegrana gra', 'rozegrane gry', 'rozegranych gier')),
      tile(st.compat + '%', 'średnia zgodność')),
    st.series.length > 1 && [chart, h('p', { className: 'dim' }, `Zgodność w ostatnich ${st.series.length} grach`)],
    h('div', { className: 'statlists' },
      lines('Zgodność w trybach', st.modes, l => `${l.value}% · ${l.note}`),
      lines('Zwycięstwa', st.wins, l => l.value),
      lines('Ostatnie gry', st.recent, l => `${l.value}%` + (l.note ? ` · ${l.note}` : ''))),
    h('p', { className: 'dim' }, 'Ukryjcie na telefonie'),
  ];
}

// The couple's profile: agreement per topic with the trend of the latest month,
// what to talk about after the latest evening, and the badges (the earned ones lit).
function profilePanel(pr) {
  const t = pr.topics, best = t[0], worst = t[t.length - 1];
  const bars = t.length > 0
    ? h('div', { className: 'bars' }, t.map(l => [h('span', {}, l.name.replace(' ', '\u00a0')), h('i', { style: `--v:${l.value}%` }), h('b', {}, l.value + '%'),
        h('small', { className: (l.note || '').startsWith('▲') ? 'up' : 'down' }, l.note || '')]))
    : h('p', { className: 'dim' }, `Temat pojawi się po 3 pytaniach z niego. Na razie: ${pr.rounds} ${plural(pr.rounds, 'pytanie', 'pytania', 'pytań')}.`);
  return [
    h('h2', {}, 'Profil pary'),
    h('div', { className: 'statlists profile' },
      h('div', { className: 'statlist wide' }, h('small', {}, 'Zgodność w tematach'), bars,
        t.length > 1 && h('p', { className: 'dim' }, `Najbardziej zgodni: ${best.name} · najwięcej różnic: ${worst.name}`)),
      // three columns across the whole screen: the room reads the text bigger than one tall column allows
      h('div', { className: 'statlist' },
        pr.talk.length > 0 && [h('small', {}, 'Do pogadania po ostatnim wieczorze'), h('div', { className: 'talk' }, pr.talk.slice(0, 2).map(q => h('p', {}, q)))],
        pr.changed.length > 0 && [h('small', {}, 'Wasza historia: kto zmienił zdanie'), h('div', { className: 'talk' }, pr.changed.slice(0, 2).map(c => h('p', {}, c.text, h('small', {}, `${c.who}: ${c.from} → ${c.to} · pierwszy raz ${c.when}`))))]),
      h('div', { className: 'statlist' },
        h('small', {}, `Odznaki: ${pr.badges.filter(b => b.value).length} z ${pr.badges.length}`),
        h('div', { className: 'medals' }, pr.badges.map(b => h('div', { className: 'medal' + (b.value ? ' on' : '') }, h('b', {}, b.name), h('small', {}, b.note)))))),
    h('p', { className: 'dim' }, 'Ukryjcie na telefonie'),
  ];
}

// The previous month in a few numbers, shown in the menu at the first game of a new one.
function monthPanel(m) {
  return [
    h('h2', {}, `Wasz ${m.name}`),
    h('div', { className: 'tiles' },
      tile(m.evenings, plural(m.evenings, 'wieczór', 'wieczory', 'wieczorów')),
      tile(m.games, plural(m.games, 'gra', 'gry', 'gier')),
      tile(m.compat + '%', 'średnia zgodność')),
    m.best && h('p', {}, `Najbardziej zgodni: ${m.best.name} (${m.best.value}%)`),
    m.change && h('p', {}, `Największa zmiana: ${m.change.name} (${m.change.value > 0 ? '▲' : '▼'} ${Math.abs(m.change.value)})`),
    m.badges.length > 0 && [h('p', { className: 'dim' }, 'Nowe odznaki'), h('div', { className: 'list' }, m.badges.map(b => h('span', {}, b.name)))],
    h('p', { className: 'dim' }, 'Zamknijcie na telefonie'),
  ];
}

const DARES = { Prawda: '💬', Wyzwanie: '🔥', Kara: '⚖️', Finał: '🏁' };
// The question itself: who it is about, the text, and the answer cards or the 0-100 scale.
function question(s) {
  const about = subj(s), k = s.q.kind;
  const answers = k === 'scale'
    ? h('div', { className: 'scale' },
        h('div', { className: 'track' }, s.answers && s.players.map((p, i) =>
          h('span', { className: 'mark ' + (i ? 'down' : 'up'), style: `--c:${p.color};--p:${100 * s.answers[i] / (s.q.max || 100)}` }, `${p.name} ${s.answers[i]}`))),
        h('div', { className: 'ends' }, ends(s.q).map(t => h('span', {}, t))))
    : k === 'choice' || k === 'pick'
    ? h('div', { className: 'choices' + (s.answers ? ' revealed' : '') }, (s.q.options || []).map((_, i) =>
        [i > 0 && s.mode === 'wolisz' && h('span', { className: 'or' }, 'czy'), choice(s, i)]))
    : k === 'draw' ? drawing(s)
    : s.texts && h('div', { className: 'who words' }, s.players.map((p, i) => h('span', { style: '--c:' + p.color }, h('small', {}, p.name), s.texts[i])));
  const hint = { write: 'Jedna odpowiedź będzie prawdziwa, dwie zmyślone', finish: 'Koniec zdania będzie prawdą albo ściemą', yesno: 'Chcielibyście? Ekran pokaże tylko wspólne TAK', text: !s.texts && 'Wpiszcie pierwsze skojarzenie ze słowem' }[k];
  return [
    h('div', { className: 'about-it' }, (s.cfg.mode === 'mix' || s.cfg.mode === 'rocznica') && h('p', { className: 'tag' }, modeName(s)),
    (about || k === 'dare') && !ranked(s) && (['pick', 'dare', 'choose', 'write', 'finish', 'draw'].includes(k) || s.mode === 'blef'
      ? s.phase === 'question' && spot(k === 'pick' ? 'Wybiera' : k === 'dare' ? `${DARES[s.q.options[0]]} ${s.q.options[0]} dla` : k === 'choose' ? '⚖️ Kara dla' : s.mode === 'blef' ? '🃏 Blefuje' : '🎨 Rysuje', about)
      : h('p', { className: 'about', style: '--c:' + about.color }, 'Pytanie o ', h('b', {}, accusative(about.name))))),
    hint && h('p', { className: 'dim' }, hint),
    k === 'draw'
      ? s.q.text && h('h2', {}, 'Hasło: ' + s.q.text)
      : k === 'talk' ? h('div', { className: 'talkcard' }, h('small', {}, s.q.options[0]), heading(s.q.text))
      : k === 'text' ? h('h2', { className: 'word', style: '--n:' + s.q.text.length }, s.q.text)
      : s.mode !== 'wolisz' && heading(s.q.text),
    answers,
  ];
}

// ---- the duel ----
// The race stands above the tasks and stays there while they change: a lane for each side, with a pawn on its way to the finish.
const race = d => h('div', { className: 'race' }, d.sides.map(x => h('div', { className: 'lane' + (x.away ? ' off' : x.done ? ' done' : ''), style: `--c:${x.colors[0]};--p:${Math.min(1, x.points / d.goal)}` },
  h('b', {}, sideName(x)),
  h('div', { className: 'road' }, h('i', { ariaHidden: true }, [...x.names[0]][0].toUpperCase()), x.gain > 0 && h('em', {}, '+' + x.gain)),
  h('strong', {}, String(x.points)))));
const sec = ms => (ms / 1000).toFixed(2).replace('.', ',') + ' s';

// The task of the duel that is on: the board announcing it, the task itself, and who scored.
function duel(s) {
  const d = s.duel, [icon, name, how] = taskOf(d), over = d.stage === 'result', head = h('p', { className: 'tag' }, `${icon} ${name}`);
  const board = (icon, text, sub, ...more) => [h('div', { className: 'icon', ariaHidden: true }, icon), h('h2', {}, text), h('p', { className: 'dim' }, sub), more];
  if (d.stage === 'pause') return d.idle ? board('⏸️', 'Gracie dalej?', 'Stuknijcie „Gramy dalej” na telefonie') : board('📵', 'Pojedynek czeka', 'Ruszy, gdy wrócą telefony');
  if (d.stage === 'start') return board(icon, name, d.kind === 'wymien' ? `Wymienia: ${sideName(d.sides[d.side])} · ocenia: ${sideName(d.sides[d.judge])}` : how);
  // a result for each side: a word or a time, and what is under it
  const each = f => h('div', { className: 'results' }, d.sides.map((x, i) => h('div', { className: x.gain ? 'hit' : '', style: '--c:' + x.colors[0] }, h('small', {}, sideName(x)), f(x, i))));
  switch (d.kind) {
    case 'quiz':
      return [head, heading(s.q.text), h('div', { className: 'choices' + (over ? ' revealed' : '') }, s.q.options.map((t, i) => card(t, SHAPES[i], SHAPE_COLORS[i], over && d.right === i + 1 ? 'picked both' : '',
        d.sides.flatMap(x => x.names.map((n, k) => x.taps?.[k]?.[0] === i && tag(x.colors[k], `${short(n)} ${sec(x.taps[k][1])}`))))))];
    case 'szybko': {
      const words = s.q.options;
      if (!over) return [head, h('div', { className: 'choices' }, words.map((t, i) => [i > 0 && h('span', { className: 'or' }, 'czy'), card(t, SHAPES[i], SHAPE_COLORS[i], '')]))];
      if (s.multi) return [head, h('h2', {}, words.join(' czy ') + '?'), each(x => h('b', {}, `+${x.gain || 0}`))];
      return [head, each((x, i) => { // what this one picked, and what the partner expected
        const own = x.taps[0][0], bet = d.sides[1 - i].taps[0][1];
        return [h('b', {}, words[own] ?? 'bez odpowiedzi'), bet != null && h('p', { className: own === bet ? 'hit' : 'miss' }, `${own === bet ? '✓' : '✕'} ${sideName(d.sides[1 - i])}: ${words[bet]}`)];
      })];
    }
    case 'wymien':
      return [spot('🗣️ Wymienia', { name: sideName(d.sides[d.side]), color: d.sides[d.side].colors[0] }), heading(s.q.text),
        over ? h('h2', { className: 'verdict ' + (d.sides[d.side].gain ? 'hit' : 'miss') }, d.sides[d.side].gain ? '✓ Zaliczone!' : '✕ Nie tym razem')
          : d.stage === 'judge' && h('p', {}, `⏰ Czas minął, ocenia: ${sideName(d.sides[d.judge])}`)];
  }
  if (!over) return board(icon, name, 'Patrzcie na telefony');
  return [head, each(x => {
    const best = x.taps.filter(t => t[0] === 0).map(t => t[1]).sort((a, b) => a - b)[0];
    return h('b', {}, best == null ? (x.taps.some(t => t.length) ? { serce: 'falstart', policz: 'pudło' }[d.game] || 'nic' : 'nic') : (d.game === 'stoper' ? '± ' : '') + sec(best));
  })];
}

// ---- the end of a game, screen by screen ----
const counter = n => h('b', { className: 'count', to: n }, String(n));
// the points run up from zero; the winner is named when they stop
function countUp() {
  const from = performance.now(), all = [...document.querySelectorAll('.count')];
  if (!still.matches && all.length) (function tick(now) {
    const p = Math.min(1, Math.max(0, now - from) / 1600);
    for (const el of all) el.textContent = Math.round(el.to * (1 - (1 - p) ** 2));
    if (p < 1) requestAnimationFrame(tick);
  })(from);
}
const finale = s => ({
  wygrana: () => [
    h('h2', { className: 'verdict hit' }, h('span', { ariaHidden: true }, '🏆 '), winnerText(s)),
    s.multi ? ranking(s) : h('div', { className: 'podium' }, s.players.map((p, i) => h('div', { className: s.winner < 0 || s.winner === i ? 'win' : '', style: `--c:${p.color};--h:${s.points[i] / Math.max(1, ...s.points)}` },
      counter(s.points[i]), h('i'), h('span', {}, p.name)))),
  ],
  zgodnosc: () => [
    h('h2', {}, matchName(s)),
    s.cfg.mode === 'tak' ? h('div', { className: 'big' }, counter(s.matches))
      : ring(s.matches / (s.rounds || 1), 'gauge', h('div', { className: 'big' + (COUNTS[s.cfg.mode] ? ' half' : '') }, COUNTS[s.cfg.mode] ? matchText(s) : [counter(percent(s)), '%'])),
    s.found && [s.cfg.mode !== 'tak' && h('p', { className: 'dim' }, 'Wasze wspólne TAK z tego wieczoru'), chips(s.found)],
  ],
  pogadanie: () => [
    s.talk && [h('h2', {}, '💬 Do pogadania'), h('p', { className: 'dim' }, 'Tu Wasze odpowiedzi różniły się najbardziej'), h('div', { className: 'talk' }, s.talk.map(q => h('p', {}, q)))],
    s.letters && [h('h2', {}, '📬 Listy z kapsuły czasu'), letterList(s.letters)],
  ],
  koniec: () => [recap(s), h('p', { className: 'dim' }, 'Jeszcze raz czy menu? Wybierzcie na telefonie')],
}[s.end])();

// The prize over the whole screen: an envelope that trembles until the winner opens it on the phone, then what was inside.
function prize(s) {
  if (s.phase !== 'end' || s.end !== 'wygrana' || !s.sealed && !s.stakes?.some(Boolean)) return null;
  const env = h('div', { className: 'envelope', ariaHidden: true });
  env.innerHTML = '<svg viewBox="0 0 300 200"><rect width="300" height="200" rx="14"/><path d="M6 194 120 92M294 194 180 92"/><path class="flap" d="M4 8 150 122 296 8z"/><text x="150" y="122">💗</text></svg>';
  if (s.sealed) return h('div', { className: 'prize sealed' }, env, h('p', {}, s.winner < 0 ? 'Remis! Otwórzcie kopertę na telefonie' : `${s.players[s.winner].name}, otwórz kopertę na telefonie`));
  const won = s.players.flatMap((p, i) => s.stakes[i] ? [[p, s.stakes[i], s.players[1 - i]]] : []);
  return h('div', { className: 'prize' }, env, won.map(([p, text, by]) => h('div', { style: '--c:' + p.color },
    h('small', {}, `🎁 Nagroda dla: ${p.name}`), h('b', { style: sized(text, won.length > 1 ? 13 : 20, won.length > 1 ? 7 : 9) }, `„${text}”`), h('small', {}, `Spełnia: ${by.name}`))));
}

// A board over the whole screen for a second and a half: the mode that starts now, a penalty, the finale.
let series = '';
function curtain(s) {
  const what = s.q.kind === 'choose' || s.q.kind === 'dare' && ['Kara', 'Finał'].includes(s.q.options[0]) ? s.q.options?.[0] === 'Finał' ? 'Finał' : 'Kara' : s.mode;
  if (what === series) return false;
  if (what !== 'Kara') series = what; // after a penalty the same mode goes on
  if (!prev) return false; // the page was opened in the middle of a game
  const [icon, text] = { Kara: ['⚖️', subj(s) ? `Dla: ${subj(s).name}` : ''], Finał: ['🏁', 'Jedno wyzwanie dla Was obojga'] }[what] || MODE_INFO[what];
  const el = h('div', { id: 'curtain', ariaHidden: true }, h('i', {}, icon), h('b', {}, MODE_INFO[what] ? modeName(s) : what), h('p', {}, text));
  $('curtain')?.remove();
  main.append(el);
  setTimeout(() => { el.remove(); $('app').classList.add('fresh'); }, 1700); // the question comes in when the board is gone
  return true;
}

// Sound is on from the start; the browser still wants one click or key anywhere before it plays.
const unlock = e => audio && e.target.id !== 'snd' && e.key !== 'm' && audio.resume().then(soundButton, () => {}); // no audio device: stay silent
addEventListener('pointerdown', unlock);
addEventListener('keydown', unlock);
function soundButton() {
  // a line icon in the pill style of the top bar (an emoji sits lower than the text next to it)
  $('snd').innerHTML = !audio ? '' : `<svg viewBox="0 0 24 24"><path d="M4 9h4l5-4v14l-5-4H4z"/>${audible() ? '<path d="M16.5 8.5a5 5 0 0 1 0 7M19 6a8.5 8.5 0 0 1 0 12"/>' : '<path d="M16 9l5 6M21 9l-5 6"/>'}</svg>`;
  $('snd').title = audible() ? 'Wycisz dźwięk (M)' : 'Włącz dźwięk (M)';
  $('snd').setAttribute('aria-label', $('snd').title);
}
$('snd').onclick = async () => {
  if (!audio) return;
  if (audio.state !== 'running') { await audio.resume().catch(() => {}); muted = false; } else muted = !muted;
  soundButton();
  play('join');
};
if (audio) audio.onstatechange = soundButton;
soundButton();

// a secret dare, once judged: what it was
const told = s => s.told && h('p', { className: 'rule' }, `🤫 To było sekretne wyzwanie: ${s.told}`);

// What changed since the previous state decides which sound to play.
let prev = null;
function sounds(s, board) {
  if (!prev) return;
  const online = x => x.players.filter(p => p.online).length, done = x => (x.answered || []).filter(Boolean).length;
  const moved = stage(s) !== stage(prev);
  if (s.phase === 'end') {
    if (moved && !prev.sealed) play(s.end === 'wygrana' || s.end === 'zgodnosc' ? 'count' : 'next');
    if (moved && s.end === 'wygrana') play('end', prev.sealed ? .6 : 2.1); // with the winner's name, or with the prize
  } else if (s.phase === 'reveal' && moved) {
    if (!s.duel) play('roll');
    play(s.duel || (ranked(s) ? s.pairs.some(p => p.hit) : verdict(s).hit) ? 'hit' : 'miss', verdictAt(s));
  } else if (board) play('board');
  else if (s.duel && moved) play({ start: 'next', play: 'go', judge: 'ring', result: s.duel.sides.some(x => x.gain) ? 'hit' : 'miss', pause: 'tick' }[s.duel.stage]);
  else if (s.phase === 'question' && (s.round !== prev.round || s.phase !== prev.phase)) {
    // modes without a reveal: the result of the previous card is known only now
    const scored = (s.found || []).length > (prev.found || []).length || s.points[0] + s.points[1] > prev.points[0] + prev.points[1];
    play(prev.phase === 'question' && scored ? 'hit' : 'next');
  } else if (s.timer === 'done' && prev.timer === 'on') play('ring');
  else if (s.phase === 'question' && done(s) > done(prev)) play('tick');
  else if (s.phase === 'question' && (s.guesses || []).join() !== (prev.guesses || []).join()) play('miss');
  else if (online(s) > online(prev)) play('join');
}
const ticking = s => s.phase === 'question' && (s.mode === 'rysowanie' || s.timer === 'on' || s.duel?.stage === 'play'); // a clock is on the screen
setInterval(() => { // last seconds of a timed round
  const left = msLeft('timer');
  if (prev && ticking(prev) && left > 0 && left < (prev.duel ? 3500 : 5500)) play('clock');
}, 1000);

// The bottom line: what to do now, or who everybody still waits for.
function foot(s) {
  if (s.phase === 'lobby') return [];
  const gone = s.pairs.flatMap(p => p.players).filter(p => !p.online).map(p => p.name).join(', ');
  const lost = gone && h('p', { className: 'phones lost' }, `📵 Brak połączenia: ${gone}`);
  if (s.vote) return [h('p', { className: 'rule' }, `${s.vote.by} chce zakończyć grę${s.vote.waiting.length ? ` · czekamy na: ${s.vote.waiting.join(', ')}` : ''}`), lost];
  if (s.duel && s.phase === 'question') return [lost];
  const k = s.q?.kind, what = k === 'dare' && s.q.options[0], who = guesser(s), line = text => h('p', { className: 'phones' }, text);
  const ready = p => p.bot || p.ready;
  // a card for everyone at once: each couple; otherwise the two who play
  const people = (yes, no, done = ready) => s.multi && !(s.active && s.phase === 'question')
    ? h('div', { className: 'list' }, s.pairs.map(p => { const ok = done === ready ? p.players.every(ready) : p.done; return h('span', { className: ok ? '' : 'wait' }, (ok ? '✓ ' : '⏳ ') + pairName(p)); }))
    : h('div', { className: 'slots mini' }, s.players.map((p, i) => slot(p, i, done(p, i) ? '✓ ' + yes : no, done(p, i))));
  // cards without an answer: what to do, and once somebody is done, who is still missing
  const both = (yes, no, text) => s.pairs.some(p => p.players.some(x => x.ready)) ? people(yes, no) : text && line(text);
  const now = s.phase === 'stake' ? people('gotowe', 'wybiera stawkę…')
    : s.phase === 'end' ? s.sealed ? null : both(s.end === 'koniec' ? 'jeszcze raz' : 'dalej', 'ogląda wynik')
    : s.phase === 'reveal' ? people('dalej', 'ogląda wynik')
    : k === 'talk' ? both('dalej', 'jeszcze rozmawia', '💬 Porozmawiajcie, a potem oboje stuknijcie „Dalej”')
    : what === 'Finał' ? both('gotowe', 'jeszcze chwila', '📱 Gdy skończycie, oboje dotknijcie „Zrobione”')
    : what === 'Kara' ? both('dalej', 'jeszcze chwila', '📱 Kary się nie ocenia. Po wszystkim oboje stuknijcie „Dalej”')
    : k === 'write' || k === 'finish' ? line(`✍️ ${subj(s).name} pisze na telefonie…`)
    : k === 'draw' ? line(s.guesses ? `${who.name}: ${s.guesses.join(' · ')}` : `📱 ${who.name} zgaduje na telefonie`)
    : k === 'pick' || k === 'choose' ? line(`📱 ${(k === 'pick' ? subj(s) : who).name} wybiera na telefonie`)
    : what ? line((s.noPass ? '🔒 Bez pasa · ' : '') + (s.timer === 'ready' ? '📱 Dotknijcie Start na telefonie' : `${s.timer === 'done' ? '⏰ Czas minął ·' : '📱'} ${who.name} ocenia na telefonie`))
    : people('gotowe', 'myśli…', (p, i) => s.answered[i]);
  return [now, !now?.matches('.slots') && lost]; // the two who play have it on their cards
}

// The answers glide from the question to their places in the result, instead of jumping there.
const parts = () => [...$('app').querySelectorAll('.tag, .about, .choice, .track, h2:not(.verdict)')];
function glide(was) {
  const zoom = +$('app').style.zoom, now = parts();
  if (matchMedia('(prefers-reduced-motion: reduce)').matches || was.length !== now.length) return;
  now.forEach((el, i) => {
    const a = was[i], b = el.getBoundingClientRect();
    el.animate([{ transform: `translate(${(a.x + a.width / 2 - b.x - b.width / 2) / zoom}px, ${(a.y + a.height / 2 - b.y - b.height / 2) / zoom}px) scale(${a.width / b.width})` }, {}],
      { duration: 500, easing: 'cubic-bezier(.2, .9, .3, 1)' });
  });
}

// What a state looks like without the drawing and the clock: when only that differs from the last one rendered, the screen stays as it is.
const shape = s => { const { strokes, colors, from, at, left, ...rest } = s; return JSON.stringify(rest); };
const main = document.querySelector('main');
let shown = '', points = '', won = ''; // the score on show; the step that opened with a match on the card before it
function render(s) {
  shown = shape(s);
  timeLeft(s);
  tint(s.mode);
  // entrance animations only when a new screen appears, not on every small update
  const fresh = !prev || stage(s) !== stage(prev) || !!s.list !== !!prev.list || !!s.stats !== !!prev.stats || !!s.profile !== !!prev.profile || !!s.month !== !!prev.month || !!s.letters !== !!prev.letters;
  const was = fresh && prev && prev.phase === 'question' && s.phase === 'reveal' ? parts().map(el => el.getBoundingClientRect()) : [];
  if (s.phase !== 'question' && s.phase !== 'reveal') series = '';
  const board = fresh && s.phase === 'question' && curtain(s);
  sounds(s, board);
  // the verdict, the winner and the prize burst with confetti; everything that waits for them waits for --t
  const hit = s.phase === 'reveal' && !(ranked(s) && !s.duel) && verdict(s).hit;
  main.style.setProperty('--t', (s.phase === 'reveal' ? verdictAt(s) : 2.1) + 's');
  main.classList.toggle('missed', s.phase === 'reveal' && !hit && !ranked(s));
  if (prev && fresh && (hit || s.end === 'wygrana')) confetti(s.phase === 'reveal' ? verdictAt(s) : prev.sealed ? .6 : 2.1);
  if (prev && !s.multi && (s.found || []).length > (prev.found || []).length && s.phase === 'question') { won = s.step; confetti(board ? 1.7 : 0); }
  $('app').classList.remove('fresh');
  $('unsaved').hidden = !s.unsaved;
  prev = s;
  // ready: at least one couple, and nobody still waiting for a partner or offline
  const both = s.pairs.length > 0 && s.pairs.every(p => p.players.length === 2 && p.players.every(x => x.online));
  // the code stays up in the menu, so another couple can still join; it only shrinks once someone is ready
  // in a game the code comes back when someone drops out, so a phone that lost its seat can take it again (not under the prize, which covers it)
  const gift = prize(s);
  $('joinbox').hidden = s.phase !== 'lobby' && both || !!gift || !!s.list || !!s.stats || !!s.profile || !!s.month || !!s.letters;
  $('qr').classList.toggle('small', both || s.phase !== 'lobby');
  main.classList.toggle('ingame', s.phase !== 'lobby'); // small title: the game gets the room
  joinCode(s.key);
  const m = s.mode;
  // the round on the left (its background fills up as the game goes), the score on the right, out of the way of the question
  const round = () => {
    const info = s.active ? `teraz: ${activePair(s).players.map(p => short(p.name)).join(' i ')}` : m === 'rozmowy' || s.multi ? '' : m === 'tak' ? `wspólne TAK: ${(s.found || []).length}`
      : s.scored ? `${short(s.players[0].name)} ${s.points[0]} : ${s.points[1]} ${short(s.players[1].name)}` : s.round - (s.phase === 'question') > 0 ? `zgodność ${s.matches}/${s.round - (s.phase === 'question')}` : '';
    const news = info !== points && (points || s.phase === 'reveal');
    points = info;
    return h('div', { className: 'topbar' }, s.rounds > 1 ? h('span', { className: 'pill round', style: `--p:${100 * s.round / s.rounds}%` }, roundText(s)) : h('span'), info && !s.duel && h('span', { className: 'pill' + (news ? ' news' : '') }, info));
  };
  morph($('top'), s.phase === 'question' || s.phase === 'reveal' ? [round()] : []);
  morph($('race'), s.duel ? [race(s.duel)] : []);
  let kids;
  if (s.phase === 'lobby') {
    kids = [
      s.stats || s.list || s.profile || s.month || s.letters ? null // these need the whole screen
        : s.multi
        ? h('div', { className: 'pairs' }, s.pairs.map(p => h('div', { className: 'pairbox' }, h('small', {}, 'Para ' + p.n),
            [0, 1].map(i => slot(p.players[i], i)))))
        : [s.players.length < 2 && [h('h2', {}, 'Zeskanujcie kod'), h('p', { className: 'dim' }, 'Aparatem telefonu, każde swoim')], // someone who dropped out shows on their card
           h('div', { className: 'slots lobby' }, slot(s.players[0], 0), h('span', { className: 'heart', ariaHidden: true }, '💞'), slot(s.players[1], 1))],
      s.letters
        ? [h('h2', {}, `📬 ${s.letters.length > 1 ? 'Listy' : 'List'} sprzed roku`), letterList(s.letters), h('p', { className: 'dim' }, 'Schowajcie na telefonie')]
        : s.month
        ? monthPanel(s.month)
        : s.profile
        ? profilePanel(s.profile)
        : s.stats
        ? statsPanel(s.stats)
        : s.list
        ? [h('h2', {}, 'Wasze wspólne TAK'),
           // the rest stays on the phone: 200 items would shrink the screen to a strip
           h('div', { className: 'list' }, s.list.slice(0, 12).map(it => h('span', { className: it.done ? 'done' : '' }, (it.done ? '✓ ' : '') + it.text))),
           s.list.length > 12 && h('p', { className: 'dim' }, `…i ${s.list.length - 12} więcej na telefonie`),
           h('p', { className: 'dim' }, 'Odhaczanie, usuwanie i ukrycie listy na telefonie')]
        : both && [h('div', { className: 'modecard' },
             h('div', { className: 'icon', ariaHidden: true }, (MODE_INFO[m] || ['🎮'])[0]),
             h('div', {}, h('h2', {}, optName(s, 'mode')), h('p', { className: 'rule' }, s.rule),
               m === 'mix' && h('p', { className: 'mixed' }, s.menu.mode.map(o => s.mix[o.id] > 0 && h('span', {}, `${MODE_INFO[o.id][0]} ${s.mix[o.id]}`))),
               h('p', { className: 'chips' }, m !== 'rocznica' && h('span', {}, optName(s, 'tone')),
                 m !== 'pojedynek' && h('span', {}, m === 'mix' ? mixText(s) : optName(s, 'length'))))),
           h('p', { className: 'dim' }, 'Ustawcie grę na telefonie i naciśnijcie Start')],
    ];
  } else if (s.phase === 'stake') {
    kids = [h('div', { className: 'icon', ariaHidden: true }, '🤫'), h('h2', {}, 'O co gracie?'),
      h('p', {}, 'Każde z Was wybiera na telefonie, co zrobi dla niego przegrany'), h('p', { className: 'dim' }, 'Stawkę zwycięzcy odsłoni koperta na końcu')];
  } else if (s.phase === 'question') {
    kids = s.duel ? [duel(s), ['play', 'judge'].includes(s.duel.stage) && clock(s)] : [
      againLine(s),
      told(s),
      won === s.step && h('p', { className: 'again hit' }, `💞 Wspólne TAK: ${s.found[s.found.length - 1]}`),
      question(s),
      (m === 'rysowanie' || s.timer === 'on') && clock(s),
    ];
  } else if (s.phase === 'reveal' && ranked(s) && !s.duel) {
    kids = [
      heading(s.q.text),
      ranking(s, true),
    ];
  } else if (s.phase === 'reveal') {
    const v = verdict(s);
    kids = [
      // the headline big, the points on a line of their own: a long name never breaks the headline
      (([, head, rest]) => h('div', { className: 'verdict-box' }, h('h2', { className: 'verdict ' + (v.hit ? 'hit' : 'miss') }, h('span', { ariaHidden: true }, s.duel ? '🏁 ' : v.hit ? '💞 ' : '🙈 '), head.replace(/ ·$/, '')),
        rest && h('p', { className: 'points ' + (v.hit ? 'hit' : 'miss') }, rest)))(v.text.match(/^(.*?(?:!| ·))\s*(.*)$/) || [, v.text, '']),
      s.duel ? s.cfg.mode !== 'pojedynek' && h('p', { className: 'dim' }, '+3 punkty do wyniku wieczoru') : [question(s), againLine(s)],
    ];
  } else {
    kids = [finale(s), told(s)];
  }
  // a new screen is built anew, with its entrance; on the same one only what changed is updated
  if (fresh) $('app').replaceChildren(...kids.flat(Infinity).filter(Boolean)); else morph($('app'), kids);
  morph($('foot'), foot(s));
  // everyone answered: 3-2-1 over the question, and in a dare what was decided; at the end the prize
  const k = s.q?.kind, said = s.picked == null ? '' : k === 'pick' ? optShape(s, s.picked) + ' ' + s.q.options[s.picked] : k === 'choose' ? '⚖️ Wybrane' : ['✓ Zaliczone!', '✕ Nie zaliczone'][s.picked];
  main.classList.toggle('closing', !!s.closing);
  const over = [s.closing ? [countdown('closing'), said && h('b', { className: k === 'dare' && s.picked ? 'miss' : 'hit' }, said)] : gift];
  if (fresh) $('over').replaceChildren(...over.flat(2).filter(Boolean)); else morph($('over'), over);
  fit();
  glide(was);
  if (fresh && s.phase === 'end' && !(s.end === 'wygrana' && !s.sealed && s.stakes?.some(Boolean))) countUp();
  $('app').classList.toggle('fresh', fresh && !board); // only now: fit() must not measure an answer that has yet to slide in
}

// Whatever the projector's resolution, the screen never scrolls and nothing is cut off:
// the content is scaled to fill the stage, shrunk when it is too tall and, in a game, enlarged
// (up to 2×) when it would leave the screen half empty, so it reads well from the sofa.
function fit() {
  const app = $('app'), stage = app.parentElement;
  app.style.minHeight = '';
  const most = main.classList.contains('ingame') ? 2 : $('joinbox').hidden ? 1.5 : 1; // the menu shares the room with the QR code
  // the join code beside the menu takes part of the stage's width (above it, on a tall screen: of its height)
  const box = $('joinbox'), cs = getComputedStyle(stage), col = cs.flexDirection === 'column';
  const side = box.hidden || getComputedStyle(box).position === 'absolute' ? 0 : (col ? box.offsetHeight : box.offsetWidth) + parseFloat(cs.columnGap);
  const room = stage.clientWidth - (col ? 0 : side), tall = stage.clientHeight - (col ? side : 0);
  // text and couples re-wrap at every size, so the largest one that fits is searched for, in real pixels
  // (#app must not have a max-height: capped at the stage, it would hide the overflow)
  // (a long word that cannot wrap sticks out of #app's box: count scrollWidth too)
  const fits = z => { app.style.zoom = z; const r = app.getBoundingClientRect(); return r.height <= tall + 1 && Math.max(r.width, app.scrollWidth * z) <= room + 1; };
  let z = most;
  if (!fits(z)) {
    for (let small = .1, big = most, i = 0; i < 9; i++) if (fits((small + big) / 2)) small = z = (small + big) / 2; else big = (small + big) / 2, z = small;
    app.style.zoom = z;
  }
  if (most === 2) app.style.minHeight = tall / z + 'px'; // the answers grow into the room that is left (see .choices)
}
// a window being resized fires many events: one fit a frame
let fitting = 0;
const fitSoon = () => { cancelAnimationFrame(fitting); fitting = requestAnimationFrame(fit); };
addEventListener('resize', fitSoon);
$('qr').onload = fit;
document.fonts?.ready.then(fit); // the font swaps in after the first fit and changes every width
// the title shrinks when a game starts (a .4 s transition): fit again once the stage has its final height
document.querySelector('.screen h1').addEventListener('transitionend', fit);

// Text size for the room: + and - change it, 0 resets; remembered on this device.
let zoom = 1;
try { zoom = +localStorage.getItem('duet-zoom') || 1; } catch {}
function setZoom(z) {
  zoom = Math.min(1.6, Math.max(.7, Math.round(z * 10) / 10));
  document.documentElement.style.setProperty('--zoom', zoom); // scales the projector unit, see style.css
  try { localStorage.setItem('duet-zoom', zoom); } catch {}
  fit();
}
setZoom(zoom);
addEventListener('keydown', e => {
  if (e.ctrlKey || e.metaKey || e.altKey) return; // Ctrl and + is the browser's own zoom
  if (e.key === '+' || e.key === '=') setZoom(zoom + .1);
  else if (e.key === '-') setZoom(zoom - .1);
  else if (e.key === '0') setZoom(1);
  else if (e.key === 'm') $('snd').click();
});

// the same address as in the QR code (PUBLIC_URL, https), not whatever this page was opened with.
// The join code is new after the game's data was wiped: the code and the address follow it without a reload.
let shownKey = '';
function joinCode(key) {
  if (!key || key === shownKey) return;
  const first = !shownKey;
  shownKey = key;
  $('url').textContent = `${location.host}/j/${key}`; // until the game says what address the code has (PUBLIC_URL)
  if (!first) $('qr').src = '/qr.svg?k=' + key; // a new address, so the browser fetches the new image
  fetch('/link').then(r => r.ok && r.text()).then(t => { if (t) $('url').textContent = t.replace(/^https?:\/\//, ''); }).catch(() => {});
}
function show(s) {
  whole(s);
  // new strokes only: paint them on the canvas already there, no rebuild and no fit() (a stroke comes every 120 ms)
  if (prev && s.q?.kind === 'draw' && s.strokes.length >= done.length && shape(s) === shown) { timeLeft(s); prev = s; return drawing(s); }
  render(s);
}
live('/events', show);
