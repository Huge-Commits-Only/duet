// Browser test: a projector and two phones play every mode from the menu to the final score.
// It answers whatever the phones ask for, so new modes built from the existing inputs need no changes here.
import { spawn } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { chromium, devices, firefox, webkit } from 'playwright';

const base = process.argv[2];
const engine = process.env.BROWSER || 'chromium'; // webkit = the engine of the players' iPhones
const browser = await { chromium, firefox, webkit }[engine].launch();
const { isMobile, ...plain } = devices['iPhone 16'], iphone = engine === 'firefox' ? plain : { isMobile, ...plain }; // Firefox has no isMobile
const errors = [];
// ctx: a tab opened again on the same phone, which keeps what the page saved
async function open(options, path, refused = false, ctx = null) {
  if (!ctx) {
    ctx = await browser.newContext(options);
    // Dalej stays locked 5 s after each result; 0.3 s here, or the waiting alone would take minutes
    await ctx.addInitScript(() => localStorage.setItem('duet-wait', '300'));
  }
  const page = await ctx.newPage();
  page.on('pageerror', e => errors.push(`${path}: ${e.message}`));
  // a refused request is logged by the browser as an error; expected only where the test provokes one (and while offline)
  page.on('console', m => m.type() === 'error' && !refused && !/ERR_INTERNET_DISCONNECTED|WebKit encountered an internal error|Firefox can.t establish a connection/.test(m.text()) && errors.push(`${path}: ${m.text()}`));
  await page.goto(new URL(path, base).href);
  return page;
}
const check = (ok, what) => { if (!ok) throw new Error(what); };
// SHOTS=/some/dir saves a few screenshots for a look at the layout
const shot = (name, page) => process.env.SHOTS && page.screenshot({ path: `${process.env.SHOTS}/${name}.png` });
const has = async (page, selector) => (await page.locator(selector).count()) > 0;
// The field is there and the answer is not: one look, because the result may come up between two.
const unanswered = (page, field, sent) => page.evaluate(([f, s]) => !!document.querySelector(f) && !document.querySelector(s), [field, sent]);
const text = page => page.locator('#app').innerText();
// the menu of a phone goes step by step: the game, its tone, its length and Start
const games = page => page.locator('.menu.games');
const start = page => page.getByRole('button', { name: 'Start', exact: true });
async function pickGame(page, label, tone = 'Lekko') {
  const back = page.getByRole('button', { name: 'Wstecz' });
  await games(page).or(back).first().waitFor();
  while (!(await has(page, '.menu.games'))) await back.click();
  await games(page).locator('button', { hasText: label }).click();
  const tile = page.locator('.menu.tones button', { hasText: tone });
  await tile.or(start(page)).first().waitFor(); // an anniversary has no tone to pick
  if (await tile.count()) await tile.click();
  await start(page).waitFor();
}
// everything not needed every evening is behind ⚙️
const settings = async page => {
  if (!(await has(page, '.players'))) await page.getByRole('button', { name: 'Ustawienia' }).click();
  await page.locator('.players').waitFor();
};
// before a game with points: what the loser does for you, here nothing
const noStakes = async (...pages) => { for (const p of pages) await p.getByRole('button', { name: 'Bez stawki' }).click(); };
// Whatever cannot be taken back is asked about first.
const confirm = (page, yes) => page.locator('.overlay').getByRole('button', { name: yes, exact: true }).click();
const toMenu = async page => {
  await page.getByRole('button', { name: 'Menu' }).click();
  await confirm(page, 'Wróć do menu');
};
// Skipping costs a penalty, drawn at once and with nobody to ask; some of them the partner picks first.
async function penalty(who, partner) {
  await action(who, 'Pomiń za karę', 'Pomiń');
  await Promise.all([who.getByText('Kara dla Ciebie').waitFor(), partner.getByText('Kara dla', { exact: true }).waitFor()]);
  if (await has(partner, '.pick')) await partner.locator('.pick').first().click();
  await goOn([who, partner]);
}
// Skip, ban and quit live behind ⋯ in the corner of the phone.
const action = async (page, name, yes) => {
  await page.getByRole('button', { name: 'Więcej akcji' }).click();
  await page.getByRole('button', { name }).click();
  await confirm(page, yes);
};
const kick = async (page, name) => {
  const button = page.getByRole('button', { name: `Usuń gracza ${name}` });
  await button.click();
  await confirm(page, 'Usuń');
  await button.waitFor({ state: 'detached' });
};
// a screen that has just appeared ignores taps for a moment: a finger drawing (no click() that waits by itself) has to wait for it
const tappable = page => page.locator('main:not(.guard)').waitFor();
// After a result everyone taps Dalej; the round moves on with the last one.
async function goOn(pages) {
  for (const p of pages) await p.getByRole('button', { name: /^(Dalej|Zobacz wynik)$/ }).click();
}
// The end of a game comes screen by screen: on to the last one, with "Jeszcze raz" and "Menu".
async function toLast(pages) {
  for (;;) {
    const end = await (await pages[0].waitForFunction(() => last.phase === 'end' && last.end)).jsonValue();
    if (end === 'koniec') return;
    await goOn(pages);
    await Promise.all(pages.map(p => p.waitForFunction(was => last.end !== was, end)));
  }
}
// Resolves once the phone shows something else than `before`, i.e. the state update arrived.
const changed = (page, before) => page.waitForFunction(t => document.getElementById('app').innerText !== t, before);
// Sets a slider to `pct` percent of its range: Skala is 0–100, Szacowanie questions have their own maximum.
async function slide(page, pct) {
  const r = page.locator('input[type=range]');
  const min = Number(await r.getAttribute('min') ?? 0), max = Number(await r.getAttribute('max') ?? 100);
  await r.fill(String(min + Math.round((max - min) * pct / 100)));
}

const screen = await open({ viewport: { width: 1280, height: 720 } }, '/screen');

// ---- joining: only with the code from the QR link ----
const stranger = await open(iphone, '/play', true);
await stranger.fill('#name', 'Obcy');
await stranger.click('#join .btn');
await stranger.getByText('zeskanuj kod QR').waitFor();
// the screen stays on: asked for with every tap until the browser agrees, and again once a hidden page lost it
const asked = await stranger.evaluate(async () => {
  let n = 0, lock;
  awake = null;
  Object.defineProperty(navigator, 'wakeLock', { configurable: true, value: { request: async () => {
    if (++n === 1) throw new DOMException('no tap yet', 'NotAllowedError');
    return lock = { released: false };
  } } });
  const tap = async () => { document.body.click(); await new Promise(r => setTimeout(r)); return n; };
  const taps = [await tap(), await tap(), await tap()];
  lock.released = true;
  return [...taps, await tap()].join();
});
check(asked === '1,2,2,3', `the lock that keeps the screen on was asked for wrongly: ${asked}`);
await stranger.close();

// a stream that went silent (the game pings every 25 s) is replaced by a new one, without a reload
const slept = await (await browser.newContext()).newPage();
await slept.clock.install();
let streams = 0;
slept.on('request', r => { if (r.url().includes('/events')) streams++; });
await slept.goto(new URL('/screen', base).href);
await slept.locator('.slot').first().waitFor();
await slept.clock.fastForward(50_000);
check(streams === 1, 'a stream silent for less than a minute stays');
await Promise.all([slept.waitForRequest(/events/), slept.clock.fastForward(20_000)]);
await slept.context().close();

await screen.locator('#url').filter({ hasText: '/j/' }).waitFor();
const link = '/j/' + (await screen.locator('#url').textContent()).split('/j/')[1];
const a = await open(iphone, link);
const b = await open(iphone, link);
const phones = [a, b];
// A failed run shows what every screen had on it: in the log, and as screenshots in $FAIL_DIR (an artifact in CI).
process.on('uncaughtException', async e => {
  console.error(e);
  for (const [name, p] of [['projector', screen], ['natalia', a], ['kuba', b]]) {
    console.error(`--- ${name} (${p.viewportSize()?.width}x${p.viewportSize()?.height}):\n${await text(p).catch(() => '?')}`);
    if (process.env.FAIL_DIR) await p.screenshot({ path: `${process.env.FAIL_DIR}/${name}.png` }).catch(() => {});
  }
  process.exit(1);
});
// the projector's menu fits the screen: the big join code and both player cards side by side
const fits = async what => check(await screen.evaluate(() => [...document.querySelectorAll('.slot, #qr, #url')].every(e => {
  const r = e.getBoundingClientRect(); return r.left >= -1 && r.right <= innerWidth + 1; })), `the projector menu runs off the screen ${what}:\n${await text(screen)}`);
await a.fill('#name', 'Natalia');
await a.getByRole('button', { name: 'jak do niej' }).click();
await a.click('#join .btn');
await screen.locator('.slot.on').waitFor();
await fits('with one player in');
await b.fill('#name', 'Kuba');
await b.getByRole('button', { name: 'jak do niego' }).click();
await b.click('#join .btn');
await games(a).waitFor();
check((await screen.locator('.slot.on').count()) === 2, 'both players must show as joined on the projector');
await fits('with both players in');

// ---- one step of a game: do whatever a phone is waiting for ----
// Returns false once the game is over. Odd rounds agree or hit, even rounds differ or miss.
let locked = false; // seen Dalej locked while the result shows
const GO_ON = /^(Dalej|Zobacz wynik|Zakończ rozmowę|Zrobione|Otwórz kopertę)$/;
async function step() {
  if (await a.evaluate(() => last.phase === 'question' && !!last.duel)) {
    await Promise.all([race(a, true), race(b, false)]);
    return true;
  }
  // the projector enlarges what fits; nothing may end up off the screen
  // (measured on what #app holds, after the entrance animations: they scale the content for a moment)
  check(await screen.evaluate(() => {
    if (document.getAnimations().some(x => x.playState === 'running' && x.effect.getComputedTiming().endTime !== Infinity)) return true; // the background never rests
    const st = document.querySelector('.stage').getBoundingClientRect();
    return [...document.getElementById('app').children].every(c => { const r = c.getBoundingClientRect(); return !r.height || r.bottom <= st.bottom + 1 && r.top >= st.top - 1 && r.right <= st.right + 1 && r.left >= st.left - 1; });
  }),
    `the projector cut something off:\n${await text(screen)}`);
  for (const p of phones) {
    // a mobile browser widens innerWidth to fit the content, so compare with the screen itself
    check(await p.evaluate(w => document.documentElement.scrollWidth <= w, p.viewportSize().width), `the phone scrolls sideways at ${p.viewportSize().width}x${p.viewportSize().height}:\n${await text(p)}`);
    // both players picked a form, so a phone never shows a double spelling like "zrobiłeś/aś"
    // the guesser reads the question addressed to the partner, so it is clear whose answer it is
    // the phone is a pad: the question itself is read on the projector
    if (await has(p, '.padgrid') && !(await has(p, '.bluff'))) check(!(await has(p, '#app h2')), `the phone must not repeat the question:\n${await text(p)}`);
    const double = (await text(p)).match(/\p{L}+\/aś|\p{L}+\(a\)\p{L}*|\p{L}+y\/a\b/u);
    check(!double, `unresolved form on a phone: ${double}`);
    const other = p === a ? b : a;
    if (await has(p, 'button:text-is("Menu")')) return false;
    const next = p.getByRole('button', { name: GO_ON });
    if (await next.count()) {
      locked ||= await next.first().isDisabled();
      const before = await text(p);
      check(!/Zgodni|Pudło|Trafione|Różnica|Tym razem|Telepatia!|wykryte|Blef się udał|Zgadnięte/.test(before), `the result belongs to the projector, the phone says:\n${before}`);
      const tapped = await next.first().elementHandle();
      await tapped.click();
      // wait until the game took the tap and this button is no longer Dalej (gone, or reused for something else
      // when only part of the screen is updated); any change is not enough,
      // or the next step would tap the same Dalej twice (issue #19)
      await p.waitForFunction(([el, go]) => !el.isConnected || !new RegExp(go).test(el.textContent.trim()), [tapped, GO_ON.source]);
      return true;
    }
    if (await has(p, '.bluff')) { // blef: the truth and two made up answers, or one end of a sentence; the partner sees through it
      const st = p.locator('[name=st]'), three = await st.count() === 3;
      for (const [i, s] of (three ? ['Pierogi', 'Sushi', 'Żurek'] : ['psem sąsiadki']).entries()) await st.nth(i).fill(s);
      await p.getByRole('button', { name: three ? 'Gotowe' : 'To ściema' }).click();
      await Promise.all([p.locator('.bluff').waitFor({ state: 'detached' }), other.locator('.pick').first().waitFor()]);
      await other.locator('.pick', { hasText: three ? 'Pierogi' : 'Ściema' }).click();
      return true;
    }
    if (await has(p, 'canvas.pad')) { // rysowanie: draw, undo, wrong guess, right guess
      const word = (await p.locator('#app h2').textContent()).trim();
      check(!(await text(screen)).includes(word) && !(await text(other)).includes(word), 'only the one drawing may see the word');
      await tappable(p);
      const box = await p.locator('canvas.pad').boundingBox();
      const at = (x, y) => [box.x + box.width * x, box.y + box.height * y];
      // only new strokes arrived: the projector paints them on the canvas it has, it does not rebuild or fit the screen again
      const stroke = async (x0, y0, x1, y1) => { await p.mouse.move(...at(x0, y0)); await p.mouse.down(); await p.mouse.move(...at(x1, y1), { steps: 6 }); await p.mouse.up(); };
      const painted = (x, y) => screen.waitForFunction(([x, y]) => document.querySelector('canvas.pad').getContext('2d').getImageData(x - 4, y - 4, 9, 9).data.some((v, i) => i % 4 === 3 && v > 0), [x, y]);
      await stroke(.9, .1, .9, .2);
      await painted(900, 150); // the screen has taken in everything that came with the round
      await screen.evaluate(() => { window.fitted = 0; const f = fit; window.fit = () => { window.fitted++; f(); }; });
      await stroke(.9, .3, .9, .4);
      await painted(900, 350);
      check(await screen.evaluate(() => window.fitted) === 0, 'a new stroke must only be painted, not fit the projector again');
      for (const [color, pts] of [['czarny', [[.2, .8], [.2, .4], [.8, .4], [.8, .8]]], ['czerwony', [[.1, .1], [.9, .9]]]]) {
        await p.getByRole('button', { name: 'Kolor: ' + color }).click();
        await p.mouse.move(...at(...pts[0]));
        await p.mouse.down();
        for (const pt of pts.slice(1)) await p.mouse.move(...at(...pt), { steps: 6 });
        await p.mouse.up();
      }
      await shot('drawing', p);
      const undo = await p.getByRole('button', { name: 'Cofnij' }).boundingBox();
      check(box.y + box.height <= p.viewportSize().height && undo.y + undo.height <= p.viewportSize().height,
        `the drawing pad and its buttons must fit on a ${p.viewportSize().width}x${p.viewportSize().height} screen`);
      await p.getByRole('button', { name: 'Cofnij' }).click();
      // the projector keeps the black stroke and drops the red one, even when Cofnij came before the last points went out
      // (9x9 pixels around a point of each line; nothing painted there is transparent)
      await screen.waitForFunction(() => document.querySelector('canvas.pad').getContext('2d').getImageData(296, 296, 9, 9).data.every((v, i) => i % 4 !== 3 || v === 0));
      check(await screen.locator('canvas.pad').evaluate(c => { const d = c.getContext('2d').getImageData(196, 596, 9, 9).data; return d.some((v, i) => i % 4 === 3 && v > 200 && d[i - 3] < 60 && d[i - 2] < 60 && d[i - 1] < 60); }),
        'after Cofnij the projector must still show the first stroke');
      await p.getByRole('button', { name: 'Gumka' }).click(); // over the left side of the black line
      await stroke(.1, .6, .3, .6);
      await screen.waitForFunction(() => document.querySelector('canvas.pad').getContext('2d').getImageData(196, 596, 9, 9).data.every(v => v > 200)); // white paint
      check(await p.locator('.swatches button').count() === 16, 'sixteen colors to draw with');
      await other.fill('#word', 'na pewno nie to');
      await other.getByRole('button', { name: 'Wyślij' }).click();
      await screen.getByText('na pewno nie to').waitFor();
      await other.fill('#word', word.toLowerCase().replace(/\s/g, ' ')); // (the page joins one-letter words to the next with no-break spaces)
      await other.getByRole('button', { name: 'Wyślij' }).click();
      await p.locator('canvas.pad').waitFor({ state: 'detached' });
      return true;
    }
    if (await p.getByRole('button', { name: 'Wyzwanie', exact: true }).count()) { // wyzwania: pick truth or dare...
      const before = await text(p);
      await p.getByRole('button', { name: 'Wyzwanie' }).click();
      await Promise.all([changed(p, before), other.getByRole('button', { name: 'Zaliczone', exact: true }).waitFor()]);
      return true;
    }
    if (await p.getByRole('button', { name: 'Zaliczone', exact: true }).count()) { // ...then the partner judges
      await p.getByRole('button', { name: 'Zaliczone', exact: true }).click();
      const picked = p.locator('.pick[aria-pressed="true"]');
      await picked.waitFor(); // it may still be changed for 3 s
      await picked.waitFor({ state: 'detached' });
      return true;
    }
  }
  const before = await text(a);
  const odd = () => a.evaluate(() => last.round % 2 === 1); // asked once the new round is there: in "tak" the last one closes by itself
  if (await has(a, '#word') && await has(b, '#word')) { // telepatia
    await a.fill('#word', 'Słońce');
    await a.getByRole('button', { name: 'Wyślij' }).click();
    await b.fill('#word', await odd() ? 'slonce' : 'deszcz');
    await b.getByRole('button', { name: 'Wyślij' }).click();
  } else if (await unanswered(a, 'input[type=range]', '.waiting') && await has(b, 'input[type=range]')) { // skala (the slider stays after answering: skip a round already answered)
    await slide(a, 60);
    await a.getByRole('button', { name: 'Zatwierdź' }).click();
    await a.locator('.waiting').waitFor(); // the server took the first answer before the second phone moves
    await slide(b, await odd() ? 62 : 10);
    await b.getByRole('button', { name: 'Zatwierdź' }).click();
  } else if (await unanswered(a, '.pick', '.pick[aria-pressed="true"]') && await has(b, '.pick')) { // any choice
    await a.locator('.pick').first().click();
    await b.locator('.pick').nth(await odd() ? 0 : 1).click();
  } else {
    await a.waitForTimeout(200); // the 3-2-1 before a result
    return true;
  }
  await changed(a, before);
  return true;
}

// every game is played on another phone screen: iPhone SE, 13, 15 Pro Max, 13 turned sideways (drawing lands here)
const sizes = [[320, 568], [390, 844], [430, 932], [844, 390]];
let round = 0;
async function play(label, expectAtEnd, { setup, stakes = noStakes, atEnd } = {}) {
  const [width, height] = sizes[round++ % sizes.length];
  for (const p of phones) await p.setViewportSize({ width, height });
  await pickGame(a, label);
  await setup?.();
  await screen.locator('.rule').waitFor(); // the menu explains the rules
  await start(a).click();
  await a.waitForFunction(() => last.phase !== 'lobby');
  if (await a.evaluate(() => last.phase === 'stake')) await stakes(a, b);
  // the rules are read in the menu, never again in a round
  await screen.locator('.topbar .pill, #race .race').first().waitFor(); // the projector is in the game, past the menu
  check((await screen.locator('.rule').count()) === 0, `${label}: the first round must not repeat the rules`);
  const ends = new Set(); // the final screens, one after another
  const look = async () => {
    const now = await screen.evaluate(() => {
      for (const el of document.querySelectorAll('.count')) el.textContent = el.to; // what the numbers run up to
      return prev.phase === 'end' && document.getElementById('app').innerText;
    });
    if (now) ends.add(now.replace(/\n+/g, ' | ').replace(/\u00a0/g, ' '));
  };
  for (let steps = 0; await step(); steps++) {
    check(steps < 600, `${label}: stuck at\n${await text(a)}\n---\n${await text(b)}`);
    await look();
  }
  await screen.waitForFunction(() => prev.end === 'koniec');
  await look();
  const end = [...ends].join(' ⏭ ');
  check(expectAtEnd.test(end), `${label}: unexpected final screens: ${end}`);
  console.log(`✔ ${label}: ${[...ends].pop()}`);
  await atEnd?.();
  await toMenu(a);
  for (const p of phones) await games(p).waitFor();
}

// ---- the duel: every task is played with real taps; Natalia knows everything, Kuba is always wrong or late ----
const RIGHT = new Map(JSON.parse(readFileSync(new URL('../questions/pojedynek.json', import.meta.url), 'utf8')).items.filter(q => q.kind === 'quiz').map(q => [q.q, q.options[0]]));
async function race(p, knows) {
  const tile = p.locator('.pick'), named = name => p.getByRole('button', { name, exact: true });
  p.setDefaultTimeout(9000); // no task takes longer
  for (let played = '', end = Date.now() + 10 * 60_000; ;) {
    if (Date.now() > end) throw new Error(`the duel got stuck:\n${await text(screen)}`);
    const d = await p.evaluate(() => last.phase === 'question' && { ...last.duel, at: last.step, text: last.q.text, options: last.q.options });
    if (!d) return p.setDefaultTimeout(30000);
    if (d.at === played || d.tap || d.sides[d.mine].done || !(d.stage === 'play' || d.stage === 'judge') || d.kind === 'wymien' && d.judge !== d.mine) { await p.waitForTimeout(50); continue; }
    played = d.at;
    try {
      if (d.kind === 'quiz') await tile.nth((d.options.indexOf(RIGHT.get(d.text)) + (knows ? 0 : 1)) % d.options.length).click();
      else if (d.kind === 'szybko') { // one's own choice, then a guess of the partner's
        await tile.first().click();
        await p.getByText('Co wybierze').waitFor();
        await tile.nth(knows ? 0 : 1).click();
      } else if (d.kind === 'wymien') await named(knows ? 'Nie zaliczone' : 'Zaliczone').click(); // the other side judges
      else if (d.game === 'serce') await p.locator(knows ? '.heartgame.on' : '.heartgame').click();
      else if (d.game === 'policz') {
        const hearts = await p.evaluate(() => document.querySelectorAll(`.field path[d="${HEART}"]`).length);
        await named(String(knows ? hearts : d.ask.slice(1).find(n => n !== hearts))).click();
      } else if (d.game === 'inny') {
        const all = await p.locator('.oddgame button').allInnerTexts(), odd = all.findIndex(t => all.indexOf(t) === all.lastIndexOf(t));
        if (!knows) { // a wrong tap costs a second
          await p.locator('.oddgame button').nth(odd ? 0 : 1).click();
          await p.locator('.oddgame:not(.wrong)').waitFor();
        }
        await p.locator('.oddgame button').nth(odd).click();
      } else { // stop the clock at 5.00
        if (knows) await p.waitForFunction(() => took() > 4800);
        await named('Stop').click();
      }
    } catch (e) {
      if (await p.evaluate(at => last.step === at, d.at)) throw e; // otherwise the task was over before a slow computer got to it
    }
  }
}

// ---- secret stakes: kept while the partner sends theirs, seen by nobody else ----
async function secretStakes() {
  const field = p => p.locator('[name=stake]');
  await field(a).pressSequentially('masaż');
  await field(b).fill('tydzień zmywania');
  await b.getByRole('button', { name: 'Dodaj' }).click();
  await screen.getByText('✓ gotowe').waitFor();
  await field(a).pressSequentially(' stóp');
  check((await field(a).inputValue()) === 'masaż stóp', 'typing a stake must survive a state update');
  check(!/masaż|tydzień zmywania/.test(await text(screen)) && !(await text(a)).includes('tydzień zmywania') && !(await text(b)).includes('masaż'), 'a stake is a secret until the envelope opens');
  await a.getByRole('button', { name: 'Dodaj' }).click();
}

// ---- every mode ----
// no points, so no reward either; the rounds where the two chose differently are left to talk about
// at the end of the first game of the day each phone may leave a letter for a year from now, which nobody else sees
await play('Co wolisz', /Do pogadania \|.* ⏭ .*Wasza zgodność \| 50%/, { atEnd: async () => {
  await a.getByLabel('List do Was za rok').fill('Za rok gramy dalej');
  await a.getByRole('button', { name: 'Schowaj do kapsuły' }).click();
  await a.getByText('List czeka w kapsule').waitFor();
  check(!(await text(b)).includes('Za rok gramy') && !(await text(screen)).includes('Za rok gramy'), 'a letter must stay secret until it opens');
} });
await play('Kto prędzej', /Wasza zgodność \| 50%/);
await play('Nigdy przenigdy', /Wasza zgodność \| 50%/);
await play('Jak dobrze mnie znasz', /Wygrywa|Remis/);
// Kuba guesses in the odd rounds, which are the close ones: Kuba opens the envelope, and the other stake stays secret
await play('Skala', /^(?!.*masaż)(?=.*Wygrywa Kuba!)(?=.*tydzień zmywania)/, { stakes: secretStakes });
// the prize waits in the menu until somebody ticks it off
await b.getByText('Do odebrania: 1').click();
await b.getByRole('button', { name: 'Odebrane: tydzień zmywania' }).click();
await confirm(b, 'Odebrane');
for (const p of phones) await p.locator('.prizes').waitFor({ state: 'detached' });
await play('Szacowanie', /Wygrywa|Remis/);
await play('Telepatia', /Wasza zgodność \| 50%/);
await play('Wspólne TAK', /Wspólne TAK \| 4/);
await play('Głębokie rozmowy', /Koniec rozmowy/);
await play('Wyzwania', /Zaliczone zadania \| 6 z 6/);
await play('Blef', /4 z 4/);
await play('Rysowanie', /Odgadnięte hasła \| 4 z 4/);
await play('Pojedynek', /Wygrywa Natalia!/);
// one round of seven modes: the ones turned off do not come up
await play('Wieczór mix', /Wspólny wynik/, { setup: async () => {
  await a.getByRole('button', { name: 'po 1' }).click();
  await a.locator('.presets button[aria-pressed="true"]', { hasText: 'po 1' }).waitFor();
  for (const m of ['Pojedynek', 'Rysowanie', 'Blef', 'Wyzwania', 'Szacowanie']) await a.getByRole('button', { name: `Mniej rund: ${m}` }).click();
  for (const p of [a, screen]) await p.getByText('7 rund, ok.').waitFor();
} });
// the anniversary evening is made of tonight's questions, each with what the two said the first time
await play('Wieczór rocznicowy', /Wspólny wynik/);
for (const p of phones) await p.setViewportSize(iphone.viewport);
check(locked, 'Dalej must be locked while the result is shown');

// ---- the saved list of mutual yeses: show, tick off, remove ----
await settings(a);
await a.getByRole('button', { name: /^Nasza lista wspólnych TAK/ }).click();
await screen.getByText('Wasze wspólne TAK').waitFor();
const saved = await screen.locator('.list span').count();
check(saved >= 4, 'mutual yeses must be saved between games');
await b.locator('.yes button[aria-label="Oznacz jako zrobione"]').first().click();
await screen.locator('.list .done').waitFor();
await b.locator('.yes button[aria-label="Usuń z listy"]').first().click();
await confirm(b, 'Usuń');
await screen.locator('.list span').nth(saved - 1).waitFor({ state: 'detached' });
await a.getByRole('button', { name: 'Ukryj naszą listę' }).click();

// ---- skipping a round and coming back after a reload ----
await pickGame(a, 'Co wolisz');
await start(a).click();
await a.getByText('Runda 1 z 8').waitFor();
await action(a, 'Nie pokazuj więcej', 'Nie pokazuj'); // this one never comes back
await b.getByRole('button', { name: 'Więcej akcji' }).click();
await b.getByRole('button', { name: '✓ Nie wróci' }).waitFor();
// the panels are plain divs: focus goes into the sheet, Escape closes it and focus is back on the button that opened it
const focused = (page, sel) => page.evaluate(sel => !!document.activeElement.closest(sel), sel);
check(await focused(b, '.sheet'), 'focus must move into the sheet when it opens');
await b.keyboard.press('Escape');
await b.locator('.sheet').waitFor({ state: 'detached' });
check(await b.evaluate(() => document.activeElement.getAttribute('aria-label')) === 'Więcej akcji', 'focus must return to the button that opened the sheet');
await action(b, 'Zakończ grę', 'Zakończ');
await a.getByText('Kuba chce zakończyć grę. Zgadzasz się?').waitFor(); // ending the game is a vote
// the same for the vote: focus goes in, Escape is "Nie" (for the proposer: takes it back), focus goes back to ⋯
check(await focused(a, '.overlay'), 'focus must move into the vote when it appears');
await b.locator('.overlay').waitFor();
await b.keyboard.press('Escape');
await Promise.all([a.locator('.overlay').waitFor({ state: 'detached' }), b.locator('.overlay').waitFor({ state: 'detached' })]);
check(await b.evaluate(() => document.activeElement.getAttribute('aria-label')) === 'Więcej akcji', 'focus must leave the vote for the button that opened it');
await penalty(b, a);
await a.getByText('Runda 2 z 8').waitFor();
await a.reload();
await a.getByText('Runda 2 z 8').waitFor(); // straight back in, no name form
// a lost connection shows up on the phone, and coming back to the tab brings the game back
await a.context().setOffline(true);
await a.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
await a.locator('body.offline').waitFor({ state: 'attached' });
await screen.locator('.slot.off').waitFor(); // the projector marks who dropped out...
await screen.locator('#joinbox').waitFor(); // ...and brings the QR code back for them
await a.context().setOffline(false);
await a.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
await a.locator('body:not(.offline)').waitFor({ state: 'attached' });
await screen.locator('.slot.off').waitFor({ state: 'detached' });
await a.getByText('Runda 2 z 8').waitFor();
await action(a, 'Zakończ grę', 'Zakończ');
await screen.getByText('Natalia chce zakończyć grę').waitFor();
await b.getByRole('button', { name: 'Zgoda', exact: true }).click();
await games(b).waitFor();

// ---- statistics across the games just played ----
await settings(a);
await a.getByRole('button', { name: 'Statystyki' }).click();
await screen.getByText('Wasze statystyki').waitFor();
check(Number(await screen.locator('.tile b').nth(1).textContent()) === 15, 'every finished game must be counted, the abandoned one not');
check((await screen.locator('.chart polyline').count()) === 1, 'compatibility over time must be drawn');
await shot('stats', screen);
await a.getByRole('button', { name: 'Ukryj statystyki' }).click();
await screen.getByText('Ustawcie grę').waitFor();

// ---- the couple's profile: agreement per topic, what to talk about, badges ----
await settings(a);
await a.getByRole('button', { name: 'Profil pary' }).click();
await screen.getByText('Profil pary').waitFor();
check((await screen.locator('.bars i').count()) >= 2, 'agreement must be shown for the topics played');
check((await screen.locator('.talk p').count()) > 0, 'the widest differences of the evening must be listed');
check((await screen.locator('.medal').count()) === 6 && (await screen.locator('.medal.on').count()) > 0, 'every badge must be listed, the earned ones lit');
await shot('profile', screen);
await a.getByRole('button', { name: 'Ukryj profil pary' }).click();
await screen.getByText('Ustawcie grę').waitFor();

// ---- a second couple sits down: everyone answers at once, couples are ranked ----
const c = await open(iphone, link);
const d = await open(iphone, link);
for (const [page, name] of [[c, 'Kasia'], [d, 'Tomek']]) {
  await page.fill('#name', name);
  await page.locator('#pairs button', { hasText: '2' }).click();
  await page.click('#join .btn');
}
await games(d).waitFor();
await screen.getByText('Para 2').waitFor();
// four couples fit: eight phones, eight different colors
const guests = [];
for (const [name, n] of [['Ewa', '3'], ['Piotr', '3'], ['Zosia', '4'], ['Adam', '4']]) {
  const page = await open(iphone, link);
  await page.fill('#name', name);
  await page.locator('#pairs button', { hasText: n }).click();
  await page.click('#join .btn');
  await screen.locator('.slot', { hasText: name }).waitFor();
  guests.push(page);
}
await screen.getByText('Para 4').waitFor();
// a ninth phone is told the table is full; it is not sent after a color, which are all taken too
const ninth = await open(iphone, link, true);
await ninth.fill('#name', 'Ola');
await ninth.locator('#pairs button', { hasText: '4' }).click();
await ninth.click('#join .btn');
await ninth.getByText('wszystkie pary są już w komplecie').waitFor();
await ninth.context().close();
// the projector may show a player before that phone has saved its profile: wait for the save
const colors = await Promise.all([a, b, c, d, ...guests].map(async p => (await p.waitForFunction(() => JSON.parse(localStorage.getItem('duet') || '{}').color)).jsonValue()));
check(new Set(colors).size === 8, 'eight players need eight colors: ' + colors);
await settings(a);
for (const name of ['Ewa', 'Piotr', 'Zosia', 'Adam']) await kick(a, name);
for (const page of guests) await page.context().close();
await shot('lobby-two-couples', screen);
// whatever the projector's shape, everything is on screen and nothing scrolls
for (const [width, height] of [[1024, 768], [1280, 720], [1920, 1080]]) {
  await screen.setViewportSize({ width, height });
  await screen.waitForTimeout(100);
  const fits = await screen.evaluate(() => {
    const r = document.getElementById('app').getBoundingClientRect();
    return r.bottom <= innerHeight + 1 && r.right <= innerWidth + 1 && document.documentElement.scrollHeight <= innerHeight + 1;
  });
  check(fits, `the projector must fit everything at ${width}x${height}`);
}
await screen.setViewportSize({ width: 1280, height: 720 });
await c.locator('.menu.games button:disabled', { hasText: 'Głębokie rozmowy' }).waitFor(); // a talk is for one couple only
await c.locator('.menu.games button', { hasText: 'Co wolisz' }).click();
await c.locator('.menu.tones button', { hasText: 'Pikantnie' }).waitFor();
check((await c.locator('.menu.tones button', { hasText: 'Ostro' }).count()) === 0, 'Ostro must not be offered with guests at the table');
await pickGame(c, 'Co wolisz');
await start(c).click();
for (let i = 1; i <= 8; i++) {
  for (const page of [a, b, c, d]) await page.getByText(`Runda ${i} z 8`).waitFor();
  await a.locator('.pick').first().click(); // Natalia and Kuba always agree,
  await b.locator('.pick').first().click();
  await c.locator('.pick').first().click(); // Kasia and Tomek never do
  if (i === 1) {
    // (waited for: the state update may still be on its way)
    await screen.getByText('⏳ Kasia i Tomek').waitFor(); // the projector shows which couple is still answering
    await a.getByText('Czekamy na pozostałe pary').waitFor(); // a couple that is done waits for the others
  }
  await d.locator('.pick').nth(1).click();
  await screen.locator('.ranking').waitFor();
  if (i === 1) await shot('round-ranking', screen);
  await goOn([a, b, c, d]);
}
await screen.getByText('Wygrywają Natalia i Kuba!').waitFor();
const final = (await text(screen)).replace(/\s+/g, ' ');
check(/1\. Natalia i Kuba 8 pkt 2\. Kasia i Tomek 0 pkt/.test(final), `unexpected ranking: ${final}`);
await shot('final-ranking', screen);
await toLast([a, b, c, d]);
await shot('final-phone', c);
console.log(`✔ dwie pary: ${final}`);

// ---- couples take turns: a drawing goes round the table ----
await toMenu(d);
await games(c).waitFor();
await pickGame(c, 'Rysowanie');
await start(c).click(); // straight to the first round: stakes are for a single couple
const partner = new Map([[a, b], [b, a], [c, d], [d, c]]);
for (let i = 1; i <= 8; i++) {
  await screen.getByText(`Runda ${i} z 8`).waitFor();
  let drawer;
  for (let tries = 0; !drawer && tries < 200; tries++) {
    for (const page of [a, b, c, d]) if (await has(page, 'canvas.pad')) drawer = page;
    if (!drawer) await a.waitForTimeout(50);
  }
  check(drawer, 'someone must be drawing');
  const guesser = partner.get(drawer), watchers = [a, b, c, d].filter(p => p !== drawer && p !== guesser);
  const word = (await drawer.locator('#app h2').textContent()).trim();
  for (const w of watchers) {
    await w.getByText('Teraz gra:').waitFor();
    check(!(await text(w)).includes(word), 'the couple that watches must not see the word');
    check(!/\b(false|undefined|null|NaN)\b/.test(await text(w)), `a value printed as a word:\n${await text(w)}`);
  }
  if (i === 1) {
    await shot('turns-screen', screen);
    // the couple that only watches has a say in ending the game too
    await action(drawer, 'Zakończ grę', 'Zakończ');
    for (const w of watchers) await w.getByText('zakończyć grę. Zgadzasz się?').waitFor();
    await watchers[0].getByRole('button', { name: 'Nie', exact: true }).click();
    for (const p of [drawer, ...watchers]) await p.locator('.vote').waitFor({ state: 'detached' });
    // the line follows one finger, whatever a second one or a palm does
    await drawer.evaluate(() => {
      const c = document.querySelector('canvas.pad'), r = c.getBoundingClientRect();
      let held; // there is no real pointer to capture
      c.setPointerCapture = id => { held = id; };
      c.hasPointerCapture = id => id === held;
      for (const [type, id, x, y] of [['down', 1, .1, .1], ['move', 1, .2, .1], ['down', 2, .9, .9], ['move', 2, .8, .9], ['move', 1, .3, .1], ['up', 2, .8, .9], ['move', 1, .4, .1], ['up', 1, .4, .1],
        ['down', 3, .1, .5], ['move', 3, .2, .5], ['up', 3, .2, .5]]) { // the second line: a finger that is not the first on the page, as a thumb holds the phone beside the pad
        c.dispatchEvent(new PointerEvent('pointer' + type, { pointerId: id, isPrimary: id === 1, clientX: r.left + r.width * x, clientY: r.top + r.height * y }));
      }
    });
    await screen.waitForFunction(() => JSON.stringify(sketch) === '[[100,100,200,100,300,100,400,100],[100,500,200,500]]');
  }
  const guess = async () => {
    await guesser.fill('#word', word.replace(/\s/g, ' '));
    await guesser.getByRole('button', { name: 'Wyślij' }).click();
    await screen.getByText('Zgadnięte!').waitFor();
  };
  if (i === 2) { // guessed in the middle of a line, over slow Wi-Fi: points still on their way go with the round, without an error
    await tappable(drawer);
    await drawer.route('**/api/act', async r => { await new Promise(f => setTimeout(f, 150)); await r.continue(); });
    const { x, y } = await drawer.locator('canvas.pad').boundingBox();
    await drawer.mouse.move(x + 40, y + 40);
    await drawer.mouse.down();
    let over = false;
    await Promise.all([guess().finally(() => { over = true; }), (async () => {
      for (let n = 0; !over; n++) await drawer.mouse.move(x + 40 + n % 50 * 4, y + 60 + n % 7 * 9);
    })()]);
    await drawer.mouse.up();
    await drawer.waitForFunction(() => !queue.length && !sending);
    check(await drawer.locator('#err').textContent() === '', 'the drawer sees an error after a guessed drawing');
    await drawer.unroute('**/api/act');
  } else await guess();
  await goOn([a, b, c, d]); // the couple that watched taps Dalej too
}
await screen.getByText('Remis na szczycie!').waitFor();
const turns = (await text(screen)).replace(/\s+/g, ' ');
check(/1\. .* 4 pkt 1\. .* 4 pkt/.test(turns), `unexpected ranking after turns: ${turns}`);
console.log(`✔ pary po kolei: ${turns}`);
await toLast([a, b, c, d]);

// ---- the folded-away corner of the menu: removing a player, backup and restore ----
await toMenu(a);
await games(a).waitFor();
await settings(a);
check(!(await has(a, 'a[download]')), 'with guests at the table the backup must be hidden');
await kick(a, 'Tomek');
await d.locator('#join:visible').waitFor(); // Tomek is back at the name form and does not bounce in again
await screen.locator('.slot', { hasText: 'Tomek' }).waitFor({ state: 'detached' });
await kick(a, 'Kasia'); // the guests are gone: the household's data is back
// the settings stay open across the update, so the download link is right there
const [download] = await Promise.all([a.waitForEvent('download'), a.locator('a[download]').click()]);
const backup = JSON.parse(readFileSync(await download.path(), 'utf8'));
check(backup.history.length >= 13 && Object.keys(backup.asked).length > 50 && Array.isArray(backup.yes), 'the backup must hold history, asked questions and the list');
await a.locator('input[type=file]').setInputFiles(await download.path());
await confirm(a, 'Wczytaj');
await a.getByText('Kopia wczytana.').waitFor();
await a.locator('input[type=file]').setInputFiles({ name: 'film.json', mimeType: 'application/json', buffer: Buffer.alloc((10 << 20) + 1) });
await confirm(a, 'Wczytaj');
await a.getByText('plik jest za duży').waitFor();
console.log(`✔ kopia zapasowa: ${backup.history.length} gier, ${Object.keys(backup.asked).length} zadanych pytań`);

// ---- text size on the projector ----
await screen.keyboard.press('+');
check((await screen.evaluate(() => document.documentElement.style.getPropertyValue('--zoom'))) === '1.1', 'the + key must enlarge the projector view');
await screen.keyboard.press('0');

// ---- alone with a bot: one phone is enough to try the game out ----
for (const page of [b, c, d]) await page.context().close(); // everyone else leaves
await settings(a);
await a.getByRole('button', { name: 'Zmień imię lub kolor' }).click();
await a.locator('#pairs button', { hasText: '3' }).click(); // an empty couple, to sit alone
await a.click('#join .btn');
await a.getByRole('button', { name: 'Wstecz' }).click(); // out of the settings
await a.getByRole('button', { name: /Zagraj z botem/ }).click();
await games(a).waitFor();
await screen.locator('.slot small', { hasText: 'bot' }).first().waitFor();
await pickGame(a, 'Jak dobrze mnie znasz');
await start(a).click();
await noStakes(a);
for (let i = 1; i <= 8; i++) {
  await a.getByText(`Runda ${i} z 8`).waitFor();
  await a.locator('.pick').first().click();
  await a.getByRole('button', { name: i === 8 ? 'Zobacz wynik' : 'Dalej', exact: true }).click(); // appears once the bot answered (exact: an answer may say "idę dalej")
}
await toLast([a]);
await screen.getByText('Wasza zgodność').waitFor();
console.log('✔ sama z botem: ' + (await text(screen)).replace(/\n+/g, ' | '));
await a.getByRole('button', { name: 'Jeszcze raz' }).click(); // the same game once more, straight away
await noStakes(a);
await a.getByText('Runda 1 z 8').waitFor();

// ---- the edges, on a server of our own that the test may stop and start again ----
const port2 = Number(new URL(base).port) + 1, base2 = `http://127.0.0.1:${port2}`;
const data2 = mkdtempSync(join(tmpdir(), 'duet-'));
let server2;
process.on('exit', () => { server2?.kill(); rmSync(data2, { recursive: true, force: true }); });
async function start2() {
  check(!(await fetch(base2 + '/healthz').then(r => r.ok, () => false)), `port ${port2} is taken: the second server would be another run's`);
  server2 = spawn(new URL('../bin/duet', import.meta.url).pathname, { env: { ...process.env, DATA_DIR: data2, PORT: String(port2), PUBLIC_URL: '' }, stdio: 'ignore' });
  for (let i = 0; !(await fetch(base2 + '/healthz').then(r => r.ok, () => false)); i++) {
    check(i < 100, 'the second server never started');
    await new Promise(r => setTimeout(r, 100));
  }
}
await start2();
// (refused: these pages see the server go away, and phones turned away)
const s2 = await open({ viewport: { width: 1280, height: 720 } }, base2 + '/screen', true);
await s2.locator('#url').filter({ hasText: '/j/' }).waitFor();
const link2 = base2 + '/j/' + (await s2.locator('#url').textContent()).split('/j/')[1];
let x = await open(iphone, link2, true);
const y = await open(iphone, link2, true);
for (const [p, name] of [[x, 'Ola'], [y, 'Jan']]) {
  await p.fill('#name', name);
  await p.click('#join .btn');
}
for (const p of [x, y]) await games(p).waitFor();
await s2.locator('.slot.on').nth(1).waitFor();
// A reload brings back the very same screen on the phones and the projector: the state lives in the game.
// The projector is checked again at the end, as a phone that reloads drops out of it for a moment.
async function same(what, ...pages) {
  // the clock line is left out: a slower browser (WebKit) is a second behind after the reload, and the clock has moved on
  const noClock = t => t.replace(/^\d+$/gm, '');
  // past the board with the name of a mode, and with the numbers that run up at the end standing still
  await Promise.all(pages.map(p => p.waitForFunction(() => !document.getElementById('curtain') && [...document.querySelectorAll('.count')].every(e => +e.textContent === e.to))));
  const before = await Promise.all(pages.map(async p => noClock(await text(p))));
  const back = (p, i) => p.waitForFunction(t => document.getElementById('app').innerText.replace(/^\d+$/gm, '') === t, before[i])
    .catch(async () => check(false, `${what}: the screen is not the same after a reload:\n${before[i]}\n---\n${await text(p)}`));
  for (const [i, p] of pages.entries()) {
    await p.reload();
    await back(p, i);
  }
  for (const [i, p] of pages.entries()) await back(p, i);
}
// every screen shows round n (the projector in its top bar, outside #app)
const atRound = (n, ...pages) => Promise.all(pages.map(p => p.locator('body', { hasText: `Runda ${n} z 8` }).waitFor()));
// a double tap: both taps go out before the state changes, and the game must take only one
// (waits until the game answered every tap: play.js keeps the taps on their way in inFlight)
async function twice(page, locator) {
  await locator.dblclick();
  await page.waitForFunction(() => inFlight.size === 0);
}

// a second phone with a name already playing, then with a new name in a couple that is complete
const z = await open(iphone, link2, true);
await z.fill('#name', 'ola');
await z.click('#join .btn');
await z.getByText('to imię gra już na innym telefonie').waitFor();
await z.fill('#name', 'Ewa');
await z.click('#join .btn');
await z.getByText('ta para jest już w komplecie').waitFor();
await z.context().close();
await same('lobby', s2, x, y);

await pickGame(x, 'Co wolisz');
await start(x).click();
await atRound(1, s2, x, y);
await same('question', s2, x, y);
// (the place in the layout: the screen slides in after a reload, and that must not count)
const tileTop = () => x.locator('.pick').first().evaluate(async e => {
  await document.fonts.ready;
  let top = 0;
  for (; e; e = e.offsetParent) top += e.offsetTop;
  return top;
});
const untapped = await tileTop();
await twice(x, x.locator('.pick').first());
await x.getByText('Jan jeszcze myśli').waitFor();
await s2.getByText('✓ gotowe').waitFor();
await same('answered', s2, x, y);
check(Math.abs(await tileTop() - untapped) < 2, 'the answers must not move under the finger once one is picked');
await twice(y, y.locator('.pick').first());
await s2.locator('.revealed').waitFor();
// the answers stay on the projector in every frame, also in the last animation of a result (from 0.8 s on)
check(await s2.evaluate(() => new Promise(done => {
  const end = Date.now() + 1500;
  (function look() {
    if ([...document.querySelectorAll('.choice')].some(e => { const r = e.getBoundingClientRect(); return r.left < 0 || r.right > innerWidth; })) return done(false);
    if (Date.now() > end) return done(true);
    requestAnimationFrame(look);
  })();
})), 'an answer leaves the projector while it moves');
for (const p of [x, y]) await p.getByRole('button', { name: 'Dalej', exact: true }).waitFor();
await same('result', s2, x, y);
// the next question ignores a finger that is still on its way to Dalej: the moment it appears, nothing on it can be tapped
const through = x.evaluate(() => new Promise(done => new MutationObserver(() => {
  const r = document.querySelector('.pick')?.getBoundingClientRect();
  if (r) done(!!document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2)?.closest('.pick'));
}).observe(document.getElementById('app'), { childList: true })));
for (const p of [x, y]) await twice(p, p.getByRole('button', { name: 'Dalej', exact: true }));
await atRound(2, s2, x, y);
check(!(await through), 'a question that has just appeared must not take a tap yet');
// whoever skips gets a penalty, and a double tap skips one round only
await x.getByRole('button', { name: 'Więcej akcji' }).click();
await x.getByRole('button', { name: 'Pomiń za karę' }).click();
await twice(x, x.locator('.overlay').getByRole('button', { name: 'Pomiń', exact: true }));
await x.getByText('Kara dla Ciebie').waitFor();
await y.getByText('Kara dla', { exact: true }).waitFor();
await same('penalty', s2, x, y);
if (await has(y, '.pick')) await y.locator('.pick').first().click(); // the partner picks the dare
await goOn([x, y]);
await atRound(3, s2, x, y);
// ending the game is a vote; the one who proposed it reloads while it waits
await action(x, 'Zakończ grę', 'Zakończ');
await y.getByText('Ola chce zakończyć grę').waitFor();
await x.getByText('Czekamy na zgodę: Jan').waitFor();
await s2.getByText('Ola chce zakończyć grę').waitFor();
await same('vote', s2, x);
await y.getByRole('button', { name: 'Nie', exact: true }).click();
await x.locator('.vote').waitFor({ state: 'detached' });

// Ola answers and closes the tab; the round still ends, and she comes back to it on the same phone
await x.locator('.pick').first().click();
await x.getByText('Jan jeszcze myśli').waitFor();
const ctx = x.context();
await x.close();
await s2.locator('.slot.off').waitFor();
await y.locator('.pick').first().click();
x = await open(null, link2, true, ctx);
await goOn([x, y]);
await x.getByText('Runda 4 z 8').waitFor();

// a reload or a lost connection of the one still to vote does not push the vote through:
// the game waits voteHold (30 s, tested in Go) for the phone to come back
await action(y, 'Zakończ grę', 'Zakończ');
await x.getByText('Jan chce zakończyć grę').waitFor();
await s2.getByText('Jan chce zakończyć grę').waitFor();
await y.getByText('Czekamy na zgodę: Ola').waitFor();
await same('vote, the one asked reloads', s2, x, y);
await x.context().setOffline(true);
await x.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
await s2.getByText('Brak połączenia: Ola').waitFor(); // next to the vote the projector says who dropped out
await x.context().setOffline(false);
await x.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
await s2.getByText('Brak połączenia: Ola').waitFor({ state: 'detached' });
await x.getByRole('button', { name: 'Nie', exact: true }).click();
await y.locator('.vote').waitFor({ state: 'detached' });
await atRound(4, s2, x, y);

// everyone answered: for 3 s anybody may still change their mind, and then the 3-2-1 starts again
await x.locator('.pick').first().click();
await y.locator('.pick').first().click();
await Promise.all([s2, x, y].map(p => p.locator('#closing').waitFor()));
await x.locator('.pick').nth(1).click({ force: true }); // at once: a busy machine spends the 3 s on waiting for the page to be still
await s2.locator('.revealed').waitFor();
await s2.getByText('Tym razem inaczej').waitFor();
await goOn([x, y]);
await atRound(5, s2, x, y);

// the server restarts (docker stop, then start) mid-round: the game and the answer given come back
await x.locator('.pick').first().click();
await x.getByText('Jan jeszcze myśli').waitFor();
await s2.getByText('✓ gotowe').waitFor();
const before = await Promise.all([s2, x, y].map(text));
server2.kill('SIGTERM');
const code = await new Promise(r => server2.once('exit', r));
check(code === 0, `the server must save and stop on SIGTERM, exit code ${code}`);
await x.locator('body.offline').waitFor({ state: 'attached' });
await start2();
for (const [i, p] of [s2, x, y].entries()) {
  await p.locator('body:not(.offline)').waitFor({ state: 'attached' });
  await p.waitForFunction(t => document.getElementById('app').innerText === t, before[i])
    .catch(async () => check(false, `the screen is not the same after a restart:\n${before[i]}\n---\n${await text(p)}`));
}
await y.locator('.pick').first().click();
await goOn([x, y]);
for (let r = 6; r <= 8; r++) {
  await x.getByText(`Runda ${r} z 8`).waitFor();
  await x.locator('.pick').first().click();
  await y.locator('.pick').first().click();
  await goOn([x, y]);
}
for (const p of [x, y]) await p.waitForFunction(() => last.end === 'zgodnosc');
await s2.waitForFunction(() => prev.end === 'zgodnosc');
await same('compatibility', s2, x, y);
await toLast([x, y]);
for (const p of [x, y]) await p.getByRole('button', { name: 'Menu', exact: true }).waitFor();
await s2.getByText('Jeszcze raz czy menu?').waitFor();
await same('end', s2, x, y);
// a rematch takes both: the other one may still be reading the result
await x.getByRole('button', { name: 'Jeszcze raz' }).click();
await x.getByText('Czekamy na: Jan').waitFor();
await s2.getByText('✓ jeszcze raz').waitFor();
await y.getByRole('button', { name: 'Jeszcze raz' }).click();
await atRound(1, s2, x, y);
await action(x, 'Zakończ grę', 'Zakończ');
await y.getByRole('button', { name: 'Zgoda', exact: true }).click();
// the slider after a reload stands where the answer was sent, and moving it takes the answer back
await games(x).waitFor();
await pickGame(x, 'Skala');
await start(x).click();
await noStakes(x);
await x.getByText('Czekamy na: Jan').waitFor();
await s2.getByText('✓ gotowe').waitFor();
await same('stakes', s2, x, y);
await noStakes(y);
await atRound(1, s2, x, y);
await slide(x, 70);
await x.getByRole('button', { name: 'Zatwierdź' }).click();
await s2.getByText('✓ gotowe').waitFor();
await x.reload();
await x.getByRole('button', { name: '✓ Wysłane' }).waitFor();
check(await x.locator('#val').textContent() === '70', 'the slider must show the answer sent, not the middle');
await slide(x, 30);
await x.getByRole('button', { name: 'Zatwierdź' }).waitFor();
await s2.getByText('✓ gotowe').waitFor({ state: 'detached' });
await action(x, 'Zakończ grę', 'Zakończ');
await y.getByRole('button', { name: 'Zgoda', exact: true }).click();
await games(x).waitFor();
console.log('✔ krawędzie: przeładowanie, podwójne stuknięcie, zmiana odpowiedzi, rozłączenie, głosowanie, restart serwera, rewanż, suwak');

// a drawing survives a reload of the one drawing, the one guessing and the projector
await pickGame(x, 'Rysowanie');
await start(x).click();
await noStakes(x, y);
await s2.locator('canvas.pad').waitFor();
for (const p of [x, y]) await p.locator('canvas.pad, #word').waitFor();
const drawer = await has(x, 'canvas.pad') ? x : y, guesser = drawer === x ? y : x;
await tappable(drawer);
const box = await drawer.locator('canvas.pad').boundingBox();
await drawer.mouse.move(box.x + box.width * .2, box.y + box.height * .5);
await drawer.mouse.down();
await drawer.mouse.move(box.x + box.width * .8, box.y + box.height * .5, { steps: 6 });
await drawer.mouse.up();
const inked = page => page.waitForFunction(() => document.querySelector('canvas.pad').getContext('2d').getImageData(0, 0, 1000, 1000).data.some((v, i) => i % 4 === 3 && v > 0));
await inked(s2);
await same('drawing', s2, drawer, guesser);
await inked(drawer);
await inked(s2);
// the pad takes a line right after "Wyczyść", and only that line is left
await tappable(drawer);
await drawer.getByRole('button', { name: 'Wyczyść' }).click();
await confirm(drawer, 'Wyczyść');
await drawer.mouse.move(box.x + box.width * .2, box.y + box.height * .8);
await drawer.mouse.down();
await drawer.mouse.move(box.x + box.width * .8, box.y + box.height * .8, { steps: 6 });
await drawer.mouse.up();
await s2.waitForFunction(() => {
  const at = y => document.querySelector('canvas.pad').getContext('2d').getImageData(496, y - 4, 9, 9).data.some((v, i) => i % 4 === 3 && v > 0);
  return at(800) && !at(500);
});
await action(guesser, 'Zakończ grę', 'Zakończ');
await drawer.getByRole('button', { name: 'Zgoda', exact: true }).click();
await games(x).waitFor();
console.log('✔ rysunek po przeładowaniu');
server2.kill(); // a child still running would keep this test from ending
await new Promise(r => server2.once('exit', r)); // it may be saving: the data dir goes only after

await browser.close();
if (errors.length) {
  console.error('Browser errors:\n' + errors.join('\n'));
  process.exit(1);
}
console.log('✔ no browser errors');
