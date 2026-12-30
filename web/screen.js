function slot(p, i, sub, done) {
  return h('div', { className: 'slot ' + (p ? (p.online ? 'on' : 'off') : 'empty') + (done ? ' done' : ''), style: p ? '--c:' + p.color : '' },
    h('i', { className: 'ini', ariaHidden: true }, p ? [...p.name][0].toUpperCase() : i + 1),
    h('b', {}, p ? p.name : 'Gracz ' + (i + 1)),
    h('small', {}, !p ? 'czeka na telefon' : p.bot ? '🤖 bot' : !p.online ? '📵 brak połączenia' : sub ?? 'w grze'));
}

// One answer card; in the reveal it lists who picked it.
function choice(s, i) {
  const blef = s.mode === 'blef', lie = blef && s.answers && s.answers[s.subject] === i;
  // in "blef" the bluffer's pick is the lie itself, so it is labelled instead of named
  const who = s.answers ? s.players.filter((p, seat) => s.answers[seat] === i && !(blef && seat === s.subject)) : [];
  // the shape and color the phones show on the same answer
  return h('div', { className: 'choice' + (lie ? ' lie' : who.length === 2 ? ' both' : '') + (who.length || lie ? ' picked' : ''), style: '--k:' + optColor(s, i) },
    h('i', { className: 'shape', ariaHidden: true }, optShape(s, i)),
    s.q.options[i],
    h('div', { className: 'who' }, lie && h('span', { className: 'lie-tag' }, 'KŁAMSTWO'),
      who.map(p => h('span', { style: '--c:' + p.color }, short(p.name)))));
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
    c.strokeStyle = PALETTE[colors[n] || 0][0];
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
  return [
    h('div', { className: 'about-it' }, (s.cfg.mode === 'mix' || s.cfg.mode === 'rocznica') && h('p', { className: 'tag' }, modeName(s)),
    about && !ranked(s) && (k === 'pick' || k === 'dare' || k === 'choose' || k === 'write' || k === 'draw' || s.mode === 'blef'
      ? s.phase === 'question' && spot(k === 'pick' ? 'Wybiera' : k === 'dare' ? `${DARES[s.q.options[0]]} ${s.q.options[0]} dla` : k === 'choose' ? '⚖️ Kara dla' : s.mode === 'blef' ? '🃏 Blefuje' : '🎨 Rysuje', about)
      : h('p', { className: 'about', style: '--c:' + about.color }, 'Pytanie o ', h('b', {}, accusative(about.name))))),
    k === 'write' && h('p', { className: 'dim' }, 'Dwie prawdy i jedno kłamstwo na temat:'),
    k === 'text' && !s.texts && h('p', { className: 'dim' }, 'Wpiszcie pierwsze skojarzenie ze słowem'),
    k === 'yesno' && h('p', { className: 'dim' }, 'Chcielibyście? Ekran pokaże tylko wspólne TAK'),
    k === 'draw'
      ? s.q.text && h('h2', {}, 'Hasło: ' + s.q.text)
      : k === 'talk' ? h('div', { className: 'talkcard' }, h('small', {}, s.q.options[0]), h('h2', { className: s.q.text.length > 60 ? 'long' : '' }, s.q.text))
      : s.mode !== 'wolisz' && h('h2', { className: k === 'text' ? 'word' : s.q.text.length > 40 ? 'long' : '', style: k === 'text' ? '--n:' + s.q.text.length : '' }, s.q.text),
    answers,
  ];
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
function sounds(s) {
  if (!prev) return;
  const online = x => x.players.filter(p => p.online).length, done = x => (x.answered || []).filter(Boolean).length;
  const newRound = s.round !== prev.round || s.phase !== prev.phase;
  if (s.phase === 'end' && prev.phase !== 'end') play('end');
  else if (s.phase === 'reveal' && prev.phase !== 'reveal') play((ranked(s) ? s.pairs.some(p => p.hit) : verdict(s).hit) ? 'hit' : 'miss', s.q.kind === 'scale' && !ranked(s) ? 1.2 : .5); // with the verdict (style.css)
  else if (s.phase === 'question' && newRound) {
    // modes without a reveal: the result of the previous card is known only now
    const scored = (s.found || []).length > (prev.found || []).length || s.points[0] + s.points[1] > prev.points[0] + prev.points[1];
    play(prev.phase === 'question' && scored ? 'hit' : 'next');
  } else if (s.timer === 'done' && prev.timer === 'on') play('ring');
  else if (s.phase === 'question' && done(s) > done(prev)) play('tick');
  else if (s.phase === 'question' && (s.guesses || []).join() !== (prev.guesses || []).join()) play('miss');
  else if (online(s) > online(prev)) play('join');
}
setInterval(() => { // last seconds of a timed round
  const left = msLeft('timer');
  if (prev && prev.phase === 'question' && (prev.mode === 'rysowanie' || prev.timer === 'on') && left > 0 && left < 5500) play('clock');
}, 1000);

// The bottom line: what to do now, or who everybody still waits for.
function foot(s) {
  if (s.phase === 'lobby') return [];
  const gone = s.pairs.flatMap(p => p.players).filter(p => !p.online).map(p => p.name).join(', ');
  const lost = gone && h('p', { className: 'phones lost' }, `📵 Brak połączenia: ${gone}`);
  if (s.vote) return [h('p', { className: 'rule' }, `${s.vote.by} chce ${s.vote.kind === 'skip' ? 'pominąć rundę' : 'zakończyć grę'}${s.vote.waiting.length ? ` · czekamy na: ${s.vote.waiting.join(', ')}` : ''}`), lost];
  const k = s.q?.kind, what = k === 'dare' && s.q.options[0], who = guesser(s), line = text => h('p', { className: 'phones' }, text);
  const ready = p => p.bot || p.ready;
  // a card for everyone at once: each couple; otherwise the two who play
  const people = (yes, no, done = ready) => s.multi && !(s.active && s.phase === 'question')
    ? h('div', { className: 'list' }, s.pairs.map(p => { const ok = done === ready ? p.players.every(ready) : p.done; return h('span', { className: ok ? '' : 'wait' }, (ok ? '✓ ' : '⏳ ') + pairName(p)); }))
    : h('div', { className: 'slots mini' }, s.players.map((p, i) => slot(p, i, done(p, i) ? '✓ ' + yes : no, done(p, i))));
  // cards without an answer: what to do, and once somebody is done, who is still missing
  const both = (yes, no, text) => s.pairs.some(p => p.players.some(x => x.ready)) ? people(yes, no) : text && line(text);
  const now = s.phase === 'end' ? both('jeszcze raz', 'ogląda wynik')
    : s.phase === 'reveal' ? people('dalej', 'ogląda wynik')
    : k === 'talk' ? both('dalej', 'jeszcze rozmawia', '💬 Porozmawiajcie, a potem oboje stuknijcie „Dalej”')
    : what === 'Finał' ? both('gotowe', 'jeszcze chwila', '📱 Gdy skończycie, oboje dotknijcie „Zrobione”')
    : what === 'Kara' ? both('dalej', 'jeszcze chwila', '📱 Kary się nie ocenia. Po wszystkim oboje stuknijcie „Dalej”')
    : k === 'write' ? line(`✍️ ${subj(s).name} pisze na telefonie…`)
    : k === 'draw' ? line(s.guesses ? `${who.name}: ${s.guesses.join(' · ')}` : `📱 ${who.name} zgaduje na telefonie`)
    : k === 'pick' || k === 'choose' ? line(`📱 ${(k === 'pick' ? subj(s) : who).name} wybiera na telefonie`)
    : what ? line((s.noPass ? '🔒 Bez pasa · ' : '') + (s.timer === 'ready' ? '📱 Dotknijcie Start na telefonie' : `${s.timer === 'done' ? '⏰ Czas minął ·' : '📱'} ${who.name} ocenia na telefonie`))
    : people('gotowe', 'myśli…', (p, i) => s.answered[i]);
  return [now, now && !now.matches('.slots') && lost]; // the two who play have it on their cards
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
let shown = '', points = '', won = ''; // the score on show; the step that opened with a match on the card before it
function render(s) {
  shown = shape(s);
  timeLeft(s);
  sounds(s);
  // a burst of confetti for a match and for the end of a game
  if (prev && s.phase !== prev.phase && (s.phase === 'end' || s.phase === 'reveal' && !ranked(s) && verdict(s).hit)) confetti();
  if (prev && !s.multi && (s.found || []).length > (prev.found || []).length && s.phase === 'question') { won = s.step; confetti(); }
  // entrance animations only when a new screen appears, not on every small update
  const fresh = !prev || stage(s) !== stage(prev) || !!s.list !== !!prev.list || !!s.stats !== !!prev.stats || !!s.profile !== !!prev.profile || !!s.month !== !!prev.month || !!s.letters !== !!prev.letters;
  const was = fresh && prev && prev.phase === 'question' && s.phase === 'reveal' ? parts().map(el => el.getBoundingClientRect()) : [];
  $('app').classList.remove('fresh');
  $('unsaved').hidden = !s.unsaved;
  prev = s;
  // ready: at least one couple, and nobody still waiting for a partner or offline
  const both = s.pairs.length > 0 && s.pairs.every(p => p.players.length === 2 && p.players.every(x => x.online));
  // the code stays up in the menu, so another couple can still join; it only shrinks once someone is ready
  // in a game the code comes back when someone drops out, so a phone that lost its seat can take it again
  $('joinbox').hidden = s.phase !== 'lobby' && both || !!s.list || !!s.stats || !!s.profile || !!s.month || !!s.letters;
  $('qr').classList.toggle('small', both);
  document.querySelector('main').classList.toggle('ingame', s.phase !== 'lobby'); // small title: the game gets the room
  joinCode(s.key);
  $('url').textContent = link && link.endsWith('k=' + s.key) ? link : `${location.host}/play?k=${s.key}`; // for a phone that cannot scan the code
  const m = s.mode;
  // the round on the left (its background fills up as the game goes), the score on the right, out of the way of the question
  const round = () => {
    const info = s.active ? `teraz: ${activePair(s).players.map(p => short(p.name)).join(' i ')}` : m === 'rozmowy' || s.multi ? '' : m === 'tak' ? `wspólne TAK: ${(s.found || []).length}`
      : s.scored ? `${short(s.players[0].name)} ${s.points[0]} : ${s.points[1]} ${short(s.players[1].name)}` : s.round - (s.phase === 'question') > 0 ? `zgodność ${s.matches}/${s.round - (s.phase === 'question')}` : '';
    const news = info !== points && (points || s.phase === 'reveal');
    points = info;
    return h('div', { className: 'topbar' }, h('span', { className: 'pill round', style: `--p:${100 * s.round / s.rounds}%` }, roundText(s)), info && h('span', { className: 'pill' + (news ? ' news' : '') }, info));
  };
  morph($('top'), s.phase === 'question' || s.phase === 'reveal' ? [round()] : []);
  let kids;
  if (s.phase === 'lobby') {
    kids = [
      s.stats || s.list || s.profile || s.month || s.letters ? null // these need the whole screen
        : s.multi
        ? h('div', { className: 'pairs' }, s.pairs.map(p => h('div', { className: 'pairbox' }, h('small', {}, 'Para ' + p.n),
            [0, 1].map(i => slot(p.players[i], i)))))
        : h('div', { className: 'slots lobby' }, slot(s.players[0], 0, both && s.scored ? (s.stakeSet[0] ? '✓ stawka wpisana' : 'bez stawki') : undefined),
            h('span', { className: 'heart', ariaHidden: true }, '💞'), slot(s.players[1], 1, both && s.scored ? (s.stakeSet[1] ? '✓ stawka wpisana' : 'bez stawki') : undefined)),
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
        : both
        ? [h('div', { className: 'modecard' },
             h('div', { className: 'icon', ariaHidden: true }, (MODE_INFO[s.cfg.mode] || ['🎮'])[0]),
             h('div', {}, h('h2', {}, optName(s, 'mode')), h('p', { className: 'rule' }, s.rule),
               h('p', { className: 'chips' }, h('span', {}, optName(s, 'tone')), h('span', {}, optName(s, 'length'))))),
           h('p', { className: 'dim' }, 'Ustawcie grę na telefonie i naciśnijcie Start')]
        : s.players.length < 2 && h('p', { className: 'dim' }, 'Zeskanujcie kod QR telefonami'), // someone who dropped out shows on their card
    ];
  } else if (s.phase === 'question') {
    kids = [
      againLine(s),
      told(s),
      won === s.step && h('p', { className: 'again hit' }, `💞 Wspólne TAK: ${s.found[s.found.length - 1]}`),
      question(s),
      (m === 'rysowanie' || s.timer === 'on') && clock(s),
    ];
  } else if (s.phase === 'reveal' && ranked(s)) {
    kids = [
      h('h2', { className: 'long' }, s.q.text),
      ranking(s, true),
    ];
  } else if (s.phase === 'reveal') {
    const v = verdict(s);
    kids = [
      // the headline big, the points on a line of their own: a long name never breaks the headline
      (([, head, rest]) => h('div', { className: 'verdict-box' }, h('h2', { className: 'verdict ' + (v.hit ? 'hit' : 'miss') }, h('span', { ariaHidden: true }, v.hit ? '💞 ' : '🙈 '), head.replace(/ ·$/, '')),
        rest && h('p', { className: 'points ' + (v.hit ? 'hit' : 'miss') }, rest)))(v.text.match(/^(.*?(?:!| ·))\s*(.*)$/) || [, v.text, '']),
      question(s),
      againLine(s),
    ];
  } else {
    kids = [summary(s), told(s)];
  }
  // a new screen is built anew, with its entrance; on the same one only what changed is updated
  if (fresh) $('app').replaceChildren(...kids.flat(3).filter(Boolean)); else morph($('app'), kids);
  morph($('foot'), foot(s));
  // everyone answered: 3-2-1 over the question, and in a dare what was decided
  const k = s.q?.kind, said = s.picked == null ? '' : k === 'pick' ? optShape(s, s.picked) + ' ' + s.q.options[s.picked] : k === 'choose' ? '⚖️ Wybrane' : ['✓ Zaliczone!', '✕ Nie zaliczone'][s.picked];
  document.querySelector('main').classList.toggle('closing', !!s.closing);
  morph($('over'), s.closing ? [countdown('closing'), said && h('b', { className: k === 'dare' && s.picked ? 'miss' : 'hit' }, said)] : []);
  fit();
  glide(was);
  $('app').classList.toggle('fresh', fresh); // only now: fit() must not measure an answer that has yet to slide in
}

// Whatever the projector's resolution, the screen never scrolls and nothing is cut off:
// the content is scaled to fill the stage, shrunk when it is too tall and, in a game, enlarged
// (up to 1.5×) when it would leave the screen half empty, so it reads well from the sofa.
function fit() {
  const app = $('app'), stage = app.parentElement;
  app.style.zoom = 1;
  const most = document.querySelector('main').classList.contains('ingame') || $('joinbox').hidden ? 1.5 : 1; // the menu shares the room with the QR code
  // the join code beside the menu takes part of the stage's width (above it, on a tall screen: of its height)
  const box = $('joinbox'), cs = getComputedStyle(stage), col = cs.flexDirection === 'column';
  const side = box.hidden || getComputedStyle(box).position === 'absolute' ? 0 : (col ? box.offsetHeight : box.offsetWidth) + parseFloat(cs.columnGap);
  const room = stage.clientWidth - (col ? 0 : side), tall = stage.clientHeight - (col ? side : 0);
  let z = Math.min(most, tall / app.scrollHeight, room / app.scrollWidth * most);
  app.style.zoom = z;
  // a shrunk menu is as wide as the stage allows and re-wraps shorter (couples in one row, not four): back up once
  z = Math.max(z, Math.min(most, tall / (app.getBoundingClientRect().height / z)));
  app.style.zoom = z;
  // text re-wraps at the new size: one more pass, in real pixels, takes back whatever overflows
  // (#app must not have a max-height: capped at the stage, it would hide the overflow from this pass)
  // (a long word that cannot wrap sticks out of #app's box, and glyph widths do not scale exactly: count scrollWidth too)
  const r = app.getBoundingClientRect(), w = Math.max(r.width, app.scrollWidth * z);
  if (r.height > tall + 1 || w > room + 1) {
    app.style.zoom = z * Math.min(tall / r.height, room / w);
  }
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
let link = '', shownKey = '';
function joinCode(key) {
  if (!key || key === shownKey) return;
  const first = !shownKey;
  shownKey = key;
  if (!first) $('qr').src = '/qr.png?k=' + key; // a new address, so the browser fetches the new image
  fetch('/link').then(r => r.ok && r.text()).then(t => { if (t) $('url').textContent = link = t; }).catch(() => {});
}
function show(s) {
  whole(s);
  // new strokes only: paint them on the canvas already there, no rebuild and no fit() (a stroke comes every 120 ms)
  if (prev && s.q?.kind === 'draw' && s.strokes.length >= done.length && shape(s) === shown) { timeLeft(s); prev = s; return drawing(s); }
  render(s);
}
live('/events', show);
