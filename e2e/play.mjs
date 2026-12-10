// Browser test: a projector and two phones play every mode from the menu to the final score.
// It answers whatever the phones ask for, so new modes built from the existing inputs need no changes here.
import { readFileSync } from 'node:fs';
import { chromium, devices, webkit } from 'playwright';

const base = process.argv[2];
const browser = await (process.env.BROWSER === 'webkit' ? webkit : chromium).launch(); // webkit = the engine of the players' iPhones
const errors = [];
async function open(options, path, refused = false) {
  const ctx = await browser.newContext(options);
  // Dalej stays locked 5 s after each result; 0.3 s here, or the waiting alone would take minutes
  await ctx.addInitScript(() => localStorage.setItem('duet-wait', '300'));
  const page = await ctx.newPage();
  page.on('pageerror', e => errors.push(`${path}: ${e.message}`));
  // a refused request is logged by the browser as an error; expected only where the test provokes one (and while offline)
  page.on('console', m => m.type() === 'error' && !refused && !/ERR_INTERNET_DISCONNECTED|WebKit encountered an internal error/.test(m.text()) && errors.push(`${path}: ${m.text()}`));
  page.on('dialog', d => d.accept());
  await page.goto(base + path);
  return page;
}
const check = (ok, what) => { if (!ok) throw new Error(what); };
// SHOTS=/some/dir saves a few screenshots for a look at the layout
const shot = (name, page) => process.env.SHOTS && page.screenshot({ path: `${process.env.SHOTS}/${name}.png` });
const has = async (page, selector) => (await page.locator(selector).count()) > 0;
const text = page => page.locator('#app').innerText();
// the rarely used buttons live under "Więcej" in the phone menu; it stays open once opened
const more = async page => {
  const box = page.locator('details');
  if (!(await box.evaluate(d => d.open))) await box.locator('summary').click();
};
// Leaving the end screen takes a second tap, so a slip on the sofa does not end the evening's summary.
const toMenu = async page => {
  await page.getByRole('button', { name: 'Menu' }).click();
  await page.getByRole('button', { name: 'Na pewno? Stuknij jeszcze raz' }).click();
};
// Skip, ban and quit live behind ⋯ in the corner of the phone.
const action = async (page, name) => {
  await page.getByRole('button', { name: 'Więcej akcji' }).click();
  await page.getByRole('button', { name }).click();
};
// After a result everyone taps Dalej; the round moves on with the last one.
async function goOn(pages) {
  for (const p of pages) await p.getByRole('button', { name: /^(Dalej|Zobacz wynik)$/ }).click();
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
const stranger = await open(devices['iPhone 16'], '/play', true);
await stranger.fill('#name', 'Obcy');
await stranger.click('#join .btn');
await stranger.getByText('zeskanuj kod QR').waitFor();
await stranger.close();

await screen.locator('#url').filter({ hasText: '/play?k=' }).waitFor();
const link = '/play?k=' + (await screen.locator('#url').textContent()).split('k=')[1];
const a = await open(devices['iPhone 16'], link);
const b = await open(devices['iPhone 16'], link);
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
await a.getByRole('button', { name: 'Start' }).waitFor();
check((await screen.locator('.slot.on').count()) === 2, 'both players must show as joined on the projector');
await fits('with both players in');

// ---- one step of a game: do whatever a phone is waiting for ----
// Returns false once the game is over. Odd rounds agree or hit, even rounds differ or miss.
let locked = false; // seen Dalej locked while the result shows
async function step() {
  // the projector enlarges what fits; nothing may end up off the screen
  // (measured on what #app holds, after the entrance animations: they scale the content for a moment)
  check(await screen.evaluate(() => {
    if (document.getAnimations().some(x => x.playState === 'running')) return true;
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
    if (await has(p, '.padgrid')) check(!(await has(p, '#app h2')), `the phone must not repeat the question:\n${await text(p)}`);
    const double = (await text(p)).match(/\p{L}+\/aś|\p{L}+\(a\)\p{L}*|\p{L}+y\/a\b/u);
    check(!double, `unresolved form on a phone: ${double}`);
    const other = p === a ? b : a;
    if (await has(p, 'button:text-is("Menu")')) return false;
    const next = p.getByRole('button', { name: /^(Dalej|Zobacz wynik|Zakończ rozmowę)$/ });
    if (await next.count()) {
      locked ||= await next.first().isDisabled();
      const before = await text(p);
      check(!/Zgodni|Pudło|Trafione|Różnica|Tym razem|Telepatia!|wykryte|Blef się udał|Zgadnięte/.test(before), `the result belongs to the projector, the phone says:\n${before}`);
      const tapped = await next.first().elementHandle();
      await tapped.click();
      // wait until the game took the tap and this button is no longer Dalej (gone, or reused for something else
      // when only part of the screen is updated); any change is not enough: the 3-2-1 changes the screen too,
      // and the next step would tap the same Dalej twice (issue #19)
      await p.waitForFunction(el => !el.isConnected || !/^(Dalej|Zobacz wynik|Zakończ rozmowę)$/.test(el.textContent.trim()), tapped);
      return true;
    }
    if (await has(p, '.stmt')) { // blef: write three statements, the partner guesses
      const st = p.locator('[name=st]');
      for (const [i, s] of ['Byłem w Japonii', 'Mam trzy koty', 'Boję się gęsi'].entries()) await st.nth(i).fill(s);
      await p.locator('input[name=lie]').nth(1).check();
      await p.getByRole('button', { name: 'Gotowe' }).click();
      await Promise.all([p.locator('.stmt').first().waitFor({ state: 'detached' }), other.locator('.pick').first().waitFor()]);
      check(!(await text(other)).includes('kłamstwo jest'), 'the guesser must not be told which statement is the lie');
      await other.locator('.pick').nth(1).click();
      return true;
    }
    if (await has(p, 'canvas.pad')) { // rysowanie: draw, undo, wrong guess, right guess
      const word = (await p.locator('#app h2').textContent()).trim();
      check(!(await text(screen)).includes(word) && !(await text(other)).includes(word), 'only the one drawing may see the word');
      const box = await p.locator('canvas.pad').boundingBox();
      const at = (x, y) => [box.x + box.width * x, box.y + box.height * y];
      for (const [color, pts] of [['czarny', [[.2, .8], [.2, .4], [.8, .4], [.8, .8]]], ['czerwony', [[.1, .1], [.9, .9]]]]) {
        await p.getByRole('button', { name: 'Kolor: ' + color }).click();
        await p.mouse.move(...at(...pts[0]));
        await p.mouse.down();
        for (const pt of pts.slice(1)) await p.mouse.move(...at(...pt), { steps: 6 });
        await p.mouse.up();
      }
      await shot('drawing', p);
      const undo = await p.getByRole('button', { name: 'Cofnij kreskę' }).boundingBox();
      check(box.y + box.height <= p.viewportSize().height && undo.y + undo.height <= p.viewportSize().height,
        `the drawing pad and its buttons must fit on a ${p.viewportSize().width}x${p.viewportSize().height} screen`);
      await p.getByRole('button', { name: 'Cofnij kreskę' }).click();
      // the projector keeps the black stroke and drops the red one, even when Cofnij came before the last points went out
      // (9x9 pixels around a point of each line; nothing painted there is transparent)
      await screen.waitForFunction(() => document.querySelector('canvas.pad').getContext('2d').getImageData(296, 296, 9, 9).data.every((v, i) => i % 4 !== 3 || v === 0));
      check(await screen.locator('canvas.pad').evaluate(c => { const d = c.getContext('2d').getImageData(196, 596, 9, 9).data; return d.some((v, i) => i % 4 === 3 && v > 200 && d[i - 3] < 60 && d[i - 2] < 60 && d[i - 1] < 60); }),
        'after Cofnij the projector must still show the first stroke');
      await other.fill('#word', 'na pewno nie to');
      await other.getByRole('button', { name: 'Wyślij' }).click();
      await screen.getByText('na pewno nie to').waitFor();
      await other.fill('#word', word.toLowerCase());
      await other.getByRole('button', { name: 'Wyślij' }).click();
      await p.locator('canvas.pad').waitFor({ state: 'detached' });
      return true;
    }
    if (await p.getByRole('button', { name: 'Prawda', exact: true }).count()) { // wyzwania: pick truth or dare...
      const before = await text(p);
      await p.getByRole('button', { name: 'Wyzwanie' }).click();
      await Promise.all([changed(p, before), other.getByRole('button', { name: 'Zaliczone', exact: true }).waitFor()]);
      return true;
    }
    if (await p.getByRole('button', { name: 'Zaliczone', exact: true }).count()) { // ...then the partner judges
      const before = await text(p);
      await p.getByRole('button', { name: 'Zaliczone', exact: true }).click();
      await changed(p, before);
      return true;
    }
  }
  const before = await text(a);
  const round = (await a.locator('#app p').first().textContent().catch(() => '')) || '';
  const odd = Number((round.match(/\d+/) || [1])[0]) % 2 === 1;
  if (await has(a, '#word') && await has(b, '#word')) { // telepatia
    await a.fill('#word', 'Słońce');
    await a.getByRole('button', { name: 'Wyślij' }).click();
    await b.fill('#word', odd ? 'slonce' : 'deszcz');
    await b.getByRole('button', { name: 'Wyślij' }).click();
  } else if (await has(a, 'input[type=range]') && await has(b, 'input[type=range]') && !(await has(a, '.waiting'))) { // skala (the slider stays after answering: skip a round already answered)
    await slide(a, 60);
    await a.getByRole('button', { name: 'Zatwierdź' }).click();
    await a.getByText(/myśli|Wysłane|Czekamy/).waitFor(); // the server took the first answer before the second phone moves
    await slide(b, odd ? 62 : 10);
    await b.getByRole('button', { name: 'Zatwierdź' }).click();
  } else if (await has(a, '.pick') && await has(b, '.pick') && !(await has(a, '.pick[aria-pressed="true"]'))) { // any choice
    await a.locator('.pick').first().click();
    await b.locator('.pick').nth(odd ? 0 : 1).click();
  } else {
    await a.waitForTimeout(50);
    return true;
  }
  await changed(a, before);
  return true;
}

// every game is played on another phone screen: iPhone SE, 13, 15 Pro Max, 13 turned sideways (drawing lands here)
const sizes = [[320, 568], [390, 844], [430, 932], [844, 390]];
let games = 0;
async function play(label, expectAtEnd, atEnd) {
  const [width, height] = sizes[games++ % sizes.length];
  for (const p of phones) await p.setViewportSize({ width, height });
  const pick = a.locator('.picker button', { hasText: label });
  await pick.click();
  await a.locator('.picker button[aria-pressed="true"]', { hasText: label }).waitFor();
  await screen.locator('.rule').waitFor(); // the menu explains the rules
  await a.getByRole('button', { name: 'Start' }).click();
  await a.getByRole('button', { name: 'Start' }).waitFor({ state: 'detached' });
  // the rules are read in the menu, never again in a round
  await screen.locator('.topbar').waitFor(); // the projector is in the game, past the menu
  check((await screen.locator('.rule').count()) === 0, `${label}: the first round must not repeat the rules`);
  for (let steps = 0; await step(); steps++) check(steps < 600, `${label}: stuck at\n${await text(a)}\n---\n${await text(b)}`);
  await screen.locator('.count').waitFor({ state: 'detached' }); // the 3-2-1 before a result
  const end = (await text(screen)).replace(/\n+/g, ' | ');
  check(expectAtEnd.test(end), `${label}: unexpected final screen: ${end}`);
  console.log(`✔ ${label}: ${end}`);
  if (atEnd) await atEnd();
  await toMenu(a);
  await b.getByRole('button', { name: 'Start' }).waitFor();
}

// ---- a secret stake, kept while the partner changes settings ----
await a.locator('.picker button', { hasText: 'Skala' }).click();
await a.locator('#stake').waitFor();
await a.locator('#stake').pressSequentially('masaż');
await b.locator('.picker button', { hasText: 'Romantycznie' }).click();
await a.locator('.picker button[aria-pressed="true"]', { hasText: 'Romantycznie' }).waitFor();
await a.locator('#stake').pressSequentially(' stóp');
check((await a.locator('#stake').inputValue()) === 'masaż stóp', 'typing a stake must survive a state update');
await a.locator('#stake').blur();
await screen.getByText('✓ stawka wpisana').waitFor();
await b.fill('#stake', 'tydzień zmywania');
await b.locator('#stake').blur();
await screen.locator('.slot small', { hasText: '✓ stawka wpisana' }).nth(1).waitFor();
await b.locator('.picker button', { hasText: 'Lekko' }).click();

// ---- every mode ----
// no points, so no reward either; the rounds where the two chose differently are left to talk about
// at the end of the first game of the day each phone may leave a letter for a year from now, which nobody else sees
await play('Co wolisz', /Wasza zgodność \| 50% \| Do pogadania \| .+\?$/, async () => {
  await a.getByLabel('List do Was za rok').fill('Za rok gramy dalej');
  await a.getByRole('button', { name: 'Schowaj do kapsuły' }).click();
  await a.getByText('List czeka w kapsule').waitFor();
  check(!(await text(b)).includes('Za rok gramy') && !(await text(screen)).includes('Za rok gramy'), 'a letter must stay secret until it opens');
});
await play('Kto prędzej', /Wasza zgodność \| 50%/);
await play('Nigdy przenigdy', /Wasza zgodność \| 50%/);
await play('Jak dobrze mnie znasz', /Wygrywa|Remis/);
// Kuba guesses in the odd rounds, which are the close ones: only the winner's reward is revealed
await play('Skala', /Wygrywa Kuba! \| Natalia 0 : 12 Kuba \| Nagroda dla: Kuba · tydzień zmywania \| Do pogadania \| /);
await play('Szacowanie', /Wygrywa|Remis/);
await play('Telepatia', /Wasza zgodność \| 50%/);
await play('Wspólne TAK', /Wspólne TAK \| 4/);
await play('Głębokie rozmowy', /Koniec rozmowy/);
await play('Wyzwania', /Zaliczone zadania \| 6 z 6/);
await play('Blef', /Wykryte kłamstwa \| 4 z 4/);
await play('Rysowanie', /Odgadnięte hasła \| 4 z 4/);
await play('Wieczór mix', /Wspólny wynik/);
// the anniversary evening is made of tonight's questions, each with what the two said the first time
await play('Wieczór rocznicowy', /Wspólny wynik/);
for (const p of phones) await p.setViewportSize(devices['iPhone 16'].viewport);
check(locked, 'Dalej must be locked while the result is shown');

// ---- the saved list of mutual yeses: show, tick off, remove ----
await more(a);
await more(b);
await a.getByRole('button', { name: /Pokaż na ekranie naszą listę/ }).click();
await screen.getByText('Wasze wspólne TAK').waitFor();
const saved = await screen.locator('.list span').count();
check(saved >= 4, 'mutual yeses must be saved between games');
await b.locator('.yes button[aria-label="Oznacz jako zrobione"]').first().click();
await screen.locator('.list .done').waitFor();
await b.locator('.yes button[aria-label="Usuń z listy"]').first().click();
await screen.locator('.list span').nth(saved - 1).waitFor({ state: 'detached' });
await a.getByRole('button', { name: 'Ukryj naszą listę' }).click();

// ---- skipping a round and coming back after a reload ----
await a.locator('.picker button', { hasText: 'Co wolisz' }).click();
await a.locator('.picker button[aria-pressed="true"]', { hasText: 'Co wolisz' }).waitFor();
await a.getByRole('button', { name: 'Start' }).click();
await a.getByText('Runda 1 z 8').waitFor();
await action(a, 'Nie pokazuj więcej'); // this one never comes back
await b.getByRole('button', { name: 'Więcej akcji' }).click();
await b.getByRole('button', { name: '✓ Nie wróci' }).waitFor();
await b.getByRole('button', { name: 'Pomiń rundę' }).click();
await a.getByText('Kuba chce pominąć tę rundę. Zgadzasz się?').waitFor(); // skipping is a vote
await screen.getByText('Kuba chce pominąć rundę').waitFor();
await a.getByRole('button', { name: 'Zgoda' }).click();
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
await action(a, 'Zakończ grę');
await b.getByRole('button', { name: 'Zgoda' }).click(); // ending the game too
await b.getByRole('button', { name: 'Start' }).waitFor();

// ---- statistics across the games just played ----
await more(a);
await a.getByRole('button', { name: 'Pokaż statystyki na ekranie' }).click();
await screen.getByText('Wasze statystyki').waitFor();
check(Number(await screen.locator('.tile b').nth(1).textContent()) === 14, 'every finished game must be counted, the abandoned one not');
check((await screen.locator('.chart polyline').count()) === 1, 'compatibility over time must be drawn');
await shot('stats', screen);
await a.getByRole('button', { name: 'Ukryj statystyki' }).click();
await screen.getByText('Ustawcie grę').waitFor();

// ---- the couple's profile: agreement per topic, what to talk about, badges ----
await a.getByRole('button', { name: 'Pokaż profil pary na ekranie' }).click();
await screen.getByText('Profil pary').waitFor();
check((await screen.locator('.bars i').count()) >= 2, 'agreement must be shown for the topics played');
check((await screen.locator('.talk p').count()) > 0, 'the widest differences of the evening must be listed');
check((await screen.locator('.medal').count()) === 6 && (await screen.locator('.medal.on').count()) > 0, 'every badge must be listed, the earned ones lit');
await shot('profile', screen);
await a.getByRole('button', { name: 'Ukryj profil pary' }).click();
await screen.getByText('Ustawcie grę').waitFor();

// ---- Ostro: a dare against the clock, then a penalty for passing (the cards come from e2e/run.sh) ----
for (const label of ['Wyzwania', 'Ostro 18+', 'Opaska na oczy']) {
  await a.locator('.picker button', { hasText: label }).click();
  await a.locator('.picker button[aria-pressed="true"]', { hasText: label }).waitFor();
}
await a.getByRole('button', { name: 'Start' }).click();
for (const p of phones) await p.getByText('Runda 1 z 2').waitFor();
const [doer, judge] = await a.getByRole('button', { name: 'Prawda', exact: true }).count() ? [a, b] : [b, a];
await doer.getByRole('button', { name: 'Wyzwanie', exact: true }).click();
await doer.getByRole('button', { name: 'Start', exact: true }).waitFor(); // both phones start the clock
await judge.getByRole('button', { name: 'Start', exact: true }).click();
await screen.locator('.timer').waitFor();
await screen.getByText('Czas minął').waitFor({ timeout: 15000 });
await judge.getByRole('button', { name: 'Zaliczone', exact: true }).click();
await judge.getByText('Runda 2 z 2').waitFor();
await judge.getByRole('button', { name: 'Prawda', exact: true }).click();
await doer.getByRole('button', { name: 'Nie zaliczone', exact: true }).click();
await Promise.all([screen.getByText('Kara dla').waitFor(), doer.getByText('Kara dla').waitFor()]);
if (await doer.getByText('Wybierz wyzwanie').count()) { // the partner picks one of two dares, judged as usual
  await doer.locator('.stack .btn').first().click();
  await doer.getByRole('button', { name: 'Zaliczone', exact: true }).click();
} else await judge.getByRole('button', { name: 'Dalej', exact: true }).click(); // a penalty card, a coupon or no pass: not judged
await screen.getByText('Zaliczone zadania').waitFor();
const ostro = (await text(screen)).replace(/\n+/g, ' | ');
check(/Zaliczone zadania \| [12] z 2/.test(ostro), `Ostro: unexpected final screen: ${ostro}`);
console.log(`✔ Ostro, stoper i kara: ${ostro}`);
await toMenu(a);
await a.locator('.picker button', { hasText: 'Lekko' }).click();

// ---- a second couple sits down: everyone answers at once, couples are ranked ----
const c = await open(devices['iPhone 16'], link);
const d = await open(devices['iPhone 16'], link);
for (const [page, name] of [[c, 'Kasia'], [d, 'Tomek']]) {
  await page.fill('#name', name);
  await page.locator('#pairs button', { hasText: '2' }).click();
  await page.click('#join .btn');
}
await d.getByRole('button', { name: 'Start' }).waitFor();
await screen.getByText('Para 2').waitFor();
// four couples fit: eight phones, eight different colors
const guests = [];
for (const [name, n] of [['Ewa', '3'], ['Piotr', '3'], ['Zosia', '4'], ['Adam', '4']]) {
  const page = await open(devices['iPhone 16'], link);
  await page.fill('#name', name);
  await page.locator('#pairs button', { hasText: n }).click();
  await page.click('#join .btn');
  await screen.locator('.slot', { hasText: name }).waitFor();
  guests.push(page);
}
await screen.getByText('Para 4').waitFor();
// the projector may show a player before that phone has saved its profile: wait for the save
const colors = await Promise.all([a, b, c, d, ...guests].map(async p => (await p.waitForFunction(() => JSON.parse(localStorage.getItem('duet') || '{}').color)).jsonValue()));
check(new Set(colors).size === 8, 'eight players need eight colors: ' + colors);
await more(a);
for (const name of ['Ewa', 'Piotr', 'Zosia', 'Adam']) {
  const before = await text(a);
  await a.getByRole('button', { name: `Usuń gracza ${name}` }).click();
  await changed(a, before);
}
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
await a.locator('.picker button:disabled', { hasText: 'Głębokie rozmowy' }).waitFor(); // a talk is for one couple only
check((await a.locator('#stakeBox:visible').count()) === 0, 'rewards are for a single couple');
await c.locator('.picker button', { hasText: 'Co wolisz' }).click();
await c.getByRole('button', { name: 'Start' }).click();
for (let i = 1; i <= 8; i++) {
  for (const page of [a, b, c, d]) await page.getByText(`Runda ${i} z 8`).waitFor();
  await a.locator('.pick').first().click(); // Natalia and Kuba always agree,
  await b.locator('.pick').first().click();
  await c.locator('.pick').first().click(); // Kasia and Tomek never do
  if (i === 1) {
    // (waited for: the state update may still be on its way)
    await screen.getByText('… Kasia i Tomek').waitFor(); // the projector shows which couple is still answering
    await a.getByText('Czekamy na pozostałe pary').waitFor(); // a couple that is done waits for the others
  }
  await d.locator('.pick').nth(1).click();
  await screen.locator('.ranking').waitFor();
  if (i === 1) await shot('round-ranking', screen);
  await goOn([a, b, c, d]);
}
await screen.getByText('Najbardziej zgrana para').waitFor();
const final = (await text(screen)).replace(/\s+/g, ' ');
check(/Natalia i Kuba 1\. Natalia i Kuba 8 pkt 2\. Kasia i Tomek 0 pkt/.test(final), `unexpected ranking: ${final}`);
await shot('final-ranking', screen);
await shot('final-phone', c);
console.log(`✔ dwie pary: ${final}`);

// ---- couples take turns: a drawing goes round the table ----
await toMenu(d);
await c.getByRole('button', { name: 'Start' }).waitFor();
await c.locator('.picker button', { hasText: 'Rysowanie' }).click();
await c.locator('.picker button[aria-pressed="true"]', { hasText: 'Rysowanie' }).waitFor();
await c.getByRole('button', { name: 'Start' }).click();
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
  }
  if (i === 1) await shot('turns-screen', screen);
  await guesser.fill('#word', word);
  await guesser.getByRole('button', { name: 'Wyślij' }).click();
  await screen.getByText('Zgadnięte!').waitFor();
  await goOn([a, b, c, d]); // the couple that watched taps Dalej too
}
await screen.getByText('Najbardziej zgrana para').waitFor();
const turns = (await text(screen)).replace(/\s+/g, ' ');
check(/Remis na szczycie! 1\. .* 4 pkt 2\. .* 4 pkt/.test(turns), `unexpected ranking after turns: ${turns}`);
console.log(`✔ pary po kolei: ${turns}`);

// ---- the folded-away corner of the menu: removing a player, backup and restore ----
await toMenu(a);
await more(a);
check(!(await has(a, 'text=Pobierz kopię zapasową')), 'with guests at the table the backup must be hidden');
await a.getByRole('button', { name: 'Usuń gracza Tomek' }).click();
await d.locator('#join:visible').waitFor(); // Tomek is back at the name form and does not bounce in again
await screen.locator('.slot', { hasText: 'Tomek' }).waitFor({ state: 'detached' });
await a.waitForFunction(() => !document.getElementById('app').innerText.includes('Tomek ·')); // gone from the list too
await a.getByRole('button', { name: 'Usuń gracza Kasia' }).click(); // the guests are gone: the household's data is back
// the section stays open across the update, so the download link is right there
const [download] = await Promise.all([a.waitForEvent('download'), a.getByText('Pobierz kopię zapasową').click()]);
const backup = JSON.parse(readFileSync(await download.path(), 'utf8'));
check(backup.history.length >= 13 && Object.keys(backup.asked).length > 50 && Array.isArray(backup.yes), 'the backup must hold history, asked questions and the list');
await a.locator('details input[type=file]').setInputFiles(await download.path());
await a.getByText('Kopia wczytana.').waitFor();
console.log(`✔ kopia zapasowa: ${backup.history.length} gier, ${Object.keys(backup.asked).length} zadanych pytań`);

// ---- text size on the projector ----
await screen.keyboard.press('+');
check((await screen.evaluate(() => document.documentElement.style.getPropertyValue('--zoom'))) === '1.1', 'the + key must enlarge the projector view');
await screen.keyboard.press('0');

// ---- alone with a bot: one phone is enough to try the game out ----
for (const page of [b, c, d]) await page.context().close(); // everyone else leaves
await more(a);
await a.getByRole('button', { name: 'Zmień imię lub kolor' }).click();
await a.locator('#pairs button', { hasText: '3' }).click(); // an empty couple, to sit alone
await a.click('#join .btn');
await a.getByRole('button', { name: /Zagraj z botem/ }).click();
await a.getByRole('button', { name: 'Start' }).waitFor();
await screen.locator('.slot small', { hasText: 'bot' }).first().waitFor();
await a.locator('.picker button', { hasText: 'Jak dobrze mnie znasz' }).click();
await a.locator('.picker button[aria-pressed="true"]', { hasText: 'Jak dobrze mnie znasz' }).waitFor();
await a.getByRole('button', { name: 'Start' }).click();
for (let i = 1; i <= 8; i++) {
  await a.getByText(`Runda ${i} z 8`).waitFor();
  await a.locator('.pick').first().click();
  await a.getByRole('button', { name: i === 8 ? 'Zobacz wynik' : 'Dalej' }).click(); // appears once the bot answered
}
await screen.getByText('Wasza zgodność').waitFor();
console.log('✔ sama z botem: ' + (await text(screen)).replace(/\n+/g, ' | '));
await a.getByRole('button', { name: 'Jeszcze raz' }).click(); // the same game once more, straight away
await a.getByText('Runda 1 z 8').waitFor();

await browser.close();
if (errors.length) {
  console.error('Browser errors:\n' + errors.join('\n'));
  process.exit(1);
}
console.log('✔ no browser errors');
