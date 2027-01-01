# ✏️ Własne pytania

[← README](../.github/README.md)

> [!TIP]
> Masz pomysł na pytanie, ale nie chcesz pisać JSON-a? [Zaproponuj je przez formularz](https://github.com/Huge-Commits-Only/duet/issues/new?template=pytanie.yml).

Wrzuć plik JSON do `/data/questions/` w wolumenie. Gra wczyta go przy następnym starcie rundy, bez restartu:

```json
{
  "mode": "wolisz",
  "items": [
    { "tone": "lekko", "a": "Kawa", "b": "Herbata" }
  ]
}
```

```bash
docker cp moje-pytania.json duet:/data/questions/moje-pytania.json
```

`tone` to `lekko`, `romantycznie`, `pikantnie` albo `ostro`. Formy zależne od płci zapisuj tak jak w gotowych paczkach („zrobiłeś/aś", „chciał(a)byś", „pewny/a"), a gra sama wybierze właściwą. Opcjonalne `topic` przypisuje pytanie do tematu w [profilu pary](gra.md#statystyki-i-profil-pary): `codziennosc`, `podroze`, `pieniadze`, `przyszlosc`, `rozrywka`, `uczucia`, `charakter` albo `seks`. Pola zależą od trybu (`mode`):

| Tryb | `mode` | Pola pytania |
|---|---|---|
| Co wolisz | `wolisz` | `a`, `b`: dwie możliwości |
| Kto prędzej… | `kto` | `q`: pytanie; odpowiedziami są Wasze imiona |
| Nigdy przenigdy | `nigdy` | `q`: „Zdarzyło ci się…?” z bezokolicznikiem, np. „Zdarzyło ci się spać w namiocie?” |
| Jak dobrze mnie znasz | `znasz` | `q` + `options` (2–4 odpowiedzi) |
| Skala | `skala` | `q`; opcjonalnie `a` i `b` jako opisy końców skali |
| Szacowanie | `szacowanie` | `q` + `max` (1–1000): najwyższa możliwa liczba |
| Telepatia | `telepatia` | `q`: słowo, do którego wpisujecie skojarzenie |
| Wspólne TAK | `tak` | `q`: pomysł, na który każde mówi tak albo nie |
| Głębokie rozmowy | `rozmowy` | `q` + `level` (1–3, głębia pytania) |
| Wyzwania | `wyzwania` | `q` + `kind`: `prawda` (pytanie) albo `wyzwanie` (zadanie) |
| Blef | `blef` | `q`: pytanie o sobie, na które odpowiada się 1–3 słowami; z `kind: "zdanie"` początek zdania do dokończenia, np. „Do dziś boję się…” |
| Rysowanie | `rysowanie` | `q`: hasło do narysowania (jedno słowo, bo partner wpisuje je z klawiatury); opcjonalnie `alt`: lista słów też uznawanych za trafienie |
| Pojedynek | `pojedynek` | `kind: "quiz"`: `q` + `options` (cztery odpowiedzi, poprawna pierwsza, gra je tasuje); `kind: "wymien"`: `q`, czyli dalszy ciąg słów „Wymień 3”, np. „rzeczy, które robisz przed snem” |

„Wieczór mix” nie ma własnych pytań, tylko losuje rundy z pozostałych trybów. „Wieczór rocznicowy” bierze pytania z Waszej historii, a zadanie „Kto kogo lepiej zna” w Pojedynku krótkie pary z Co wolisz.

## ✍️ Jak pisać pytania

Te zasady trzymają wbudowane paczki. Test `TestBuiltinPacks` pilnuje tych, które da się sprawdzić automatem, więc pytanie łamiące zasadę nie przejdzie CI.

- **Jedno pytanie, jedna myśl.** Krótko i konkretnie: najwyżej 90 znaków (Wyzwania 100, quiz 80, Nigdy przenigdy 76, Blef 70, Wspólne TAK, „wymień 3” i stawka 60, Telepatia 20, Rysowanie 14), odpowiedzi w Co wolisz do 48, opcje w Jak dobrze mnie znasz i w quizie do 36, końce skali do 16.
- **Mówimy do „ty”, małą literą:** „ty”, „ci”, „twój”, jak na czacie. Partner to „partner” (gra zamieni go na „partnerkę”), nigdy „go”, „mu”, „niego”: te zostałyby w rodzaju męskim. Drugi raz w zdaniu „partnera” się pomija, jak w mowie: „Zawiąż partnerowi oczy i całuj po całym ciele”. Przy kobiecie „partnera” zmienia się w „partnerkę” albo „partnerki” zależnie od słowa przed nim, więc każde takie słowo musi być na liście dopełniacza (`genitiveBefore` w `forms.go`: „obok partnera”) albo biernika (`accusativeBefore` w teście: „pocałuj partnera”); strażnik wskaże brakujące. Słowa o partnerze nie mogą mieć rodzaju: zamiast „żeby partner był dumny” czy „Partner, który słucha” pisz w czasie teraźniejszym albo przebuduj zdanie („Partner słucha mnie w ciszy”).
- **Formy płci tylko takie, jakie gra umie zamienić:** „łeś/aś”, „ł(a)” („chciał(a)byś”), „sam(a)”, „pewny/a”, „ym/ą”, „mógłbyś/mogłabyś”, „powinieneś/powinnaś”, „nastolatek/ka”. Po „żebym” i „gdybym” w środku zdania mówi partner, więc gra bierze jego formę. W Kto prędzej form płci nie ma wcale: „Kto pierwszy powiedział…?” pasuje do każdego.
- **Bez powtórek.** To samo pytanie nie może być w dwóch tonach ani w dwóch trybach. Ten sam motyw w innym trybie pisz z innej strony: „Seks na stole” jako pomysł w Wspólnym TAK, „Seks na kuchennym blacie” jako przeżycie w Nigdy przenigdy.
- **Różne początki.** Najwyżej co czwarte pytanie w tonie zaczyna się tymi samymi dwoma słowami („Kto prędzej…”, „Jak bardzo…”).
- **Znaki:** cudzysłów „…”, bez pauzy „—”, półpauza tylko w zakresach liczb („2–3”). Pytania w Kto prędzej, Nigdy przenigdy, Skali, Szacowaniu, Rozmowach, quizie i Blefie kończą się znakiem zapytania, zdanie do dokończenia w Blefie wielokropkiem, a zadanie w Wyzwaniach kropką. Hasła w TAK i Telepatii oraz pomysły na stawkę są bez kropki.
- **Pikantnie znaczy wprost.** Seks i fantazje nazywamy po imieniu, bez eufemizmów i bez „zróbmy to”: „seks na stole”, „minetka”, „na pieska”.
- **Zasady trybów:**

| Tryb | Dobre pytanie |
|---|---|
| Co wolisz | dwie równie kuszące albo równie trudne możliwości w tej samej skali |
| Kto prędzej… | zachowanie, które da się przypisać jednej osobie z pary |
| Nigdy przenigdy | konkretne przeżycie, które mogło się zdarzyć każdemu, bez względu na płeć |
| Jak dobrze mnie znasz | 2–4 wyraźnie różne odpowiedzi, z których każda pasuje do kogoś |
| Skala | natężenie albo częstość; pytania o częstość i tempo mają własne końce skali (`a`, `b`) |
| Szacowanie | liczba z jednostką w pytaniu; `max` to 2–3 razy typowa odpowiedź |
| Telepatia | jedno słowo z mocnymi, wspólnymi skojarzeniami, bez dwóch znaczeń |
| Wspólne TAK | pomysł do zrobienia razem, brzmi jak punkt na liście |
| Głębokie rozmowy | jedno otwarte pytanie; poziom 1 na rozgrzewkę, 2 wartości i wybory, 3 lęki i najgłębsze potrzeby |
| Wyzwania | prawda: pytanie, na które trzeba szczerze odpowiedzieć; wyzwanie: zadanie teraz, w domu, do 2 minut, z jasnym warunkiem zaliczenia |
| Blef | pytanie, przy którym zmyślona odpowiedź brzmi równie prawdopodobnie jak prawda („Przezwisko w szkole?”), a nie szczegół, do którego trudno cokolwiek wymyślić |
| Pojedynek | quiz: jeden pewny fakt, który się nie zmienia, i trzy wiarygodne pomyłki; „wymień 3”: rzeczy, których w 10 sekund da się znaleźć trzy, a druga osoba umie je ocenić |
| Rysowanie | konkretny rzeczownik do narysowania w minutę; `alt` to synonimy, bo zdrobnienia i inne formy gra uznaje sama; tylko przy słowach z trzech liter zdrobnienie też idzie do `alt` (Kot → Kotek) |

### 🔥 Ostro 18+

`tone: "ostro"` to najostrzejszy ton, dostępny tylko gdy gra jedna para (przy kilku parach gra go pomija). Pikantnie to rozgrzewka, Ostro to sam seks. Treść bez ograniczeń tematów, bo to fantazje: dominacja i rozkazy, ostry seks, wulgarny dirty talk, upokarzanie i uległość, kontrola orgazmu, odgrywanie ról, ból i ślady (gryzienie, klamerki, wosk), seks w ryzykownych miejscach, wytrysk i połykanie, anal, podduszanie.

- **Krótkie polecenie jak na karcie.** Bez eufemizmów, ozdobników i scenariuszy z pornosa, bez „jeśli chcesz”. Wzór: „Zrób partnerowi loda, aż dojdzie.”, „Zrób partnerce minetę, aż dojdzie.”, „69 przez minutę. Kto pierwszy przestanie, dostaje dziesięć klapsów.”
- **Słownictwo potoczne:** „loda”, „minetę”, „seks od tyłu”. Wulgarne („ruchać”, „cipka”, „kutas”) rzadko i tylko tam, gdzie brzmi naturalnie. Słowo „partner” zawsze małą literą.
- **Granice:** tylko dorośli (żadnych ról ani aluzji do nieletnich), bez zwierząt, bez kazirodztwa, bez prawdziwych znanych osób w scenach seksu; przymus tylko jako umówiona gra pary.

### 🧩 Pola dodatkowe

- **`who` i `to` (`m` albo `f`).** `who` to osoba, której karta dotyczy: ta, która robi albo odpowiada. `to` to jej partner, o którym jest mowa. Karta trafia tylko do pary, w której płci pasują. Wolno tam, gdzie pytanie jest o jedną osobę: Jak dobrze mnie znasz, Skala, Szacowanie, Wyzwania i Blef. W pozostałych trybach odpowiadacie oboje na to samo, więc karta musi pasować do obojga i nie ma `who` ani `to`. Tekst pod płeć pisz od razu w dobrej formie („Zrób partnerce minetę…”), bez podwójnych końcówek typu „zrobiłeś/aś”. Płeć każdy wybiera przy dołączaniu, nieobowiązkowo; kto jej nie poda, dostaje tylko pytania wspólne, bez `who` i `to`. W Ostro ok. 1/3 kart ma `who` albo `to`, w innych tonach mniej.
  - Wyzwanie: „Zrób partnerowi loda, aż dojdzie.” (`to: m`); „Zrób partnerce minetę, aż dojdzie.” (`to: f`); „Usiądź partnerowi na twarzy i nie schodź, dopóki nie dojdziesz.” (`who: f`)
  - Prawda (partner pyta w 1. osobie): „Gdzie najbardziej lubisz, jak kończę: w ustach, na twarzy, na cyckach czy w środku?” (`who: f`, `to: m`); „Co byś mi zrobił, gdybym była skuta i nie mogła nic powiedzieć?” (`who: m`, `to: f`); bez płci: „Jak mam do ciebie mówić, kiedy jest ostro?”
  - Jak dobrze mnie znasz: „Co najbardziej lubisz, kiedy robisz loda?” (Trzymanie za włosy / Kontakt wzrokowy / Jego jęki / Kiedy kończy w ustach; `to: m`)
- **`need`: lista gadżetów, które karta wymaga.** Gra rozdaje ją tylko, gdy para zaznaczyła je pod ⚙️ (na start nic nie jest zaznaczone). Są cztery: `wiazanie` (kajdanki i sznur), `opaska` (opaska na oczy), `zabawki` (wibrator i dildo, też korek), `wosk` (wosk, lód i olejek, też lubrykant). Dobierz gadżet do tego, co karta każe robić, np. „Skuj partnera kajdankami i przez 3 minuty rób, co chcesz.” (`need: ["wiazanie"]`), „Doprowadź partnerkę wibratorem na skraj orgazmu i przerwij. Trzy razy. Za czwartym może dojść.” (`to: f`, `need: ["zabawki"]`), „Zrób partnerce minetę z palcem w jej tyłku przez 2 minuty.” (`to: f`, `need: ["wosk"]`, `secs: 120`). Kilka gadżetów naraz: `["wiazanie", "opaska"]`.
- **`secs` (10–900, tylko przy `kind: "wyzwanie"`)** to czas w sekundach; stoper rusza po dotknięciu Start, a na koniec gra daje dźwięk. Wpisuj go, gdy tekst podaje czas: „69 przez minutę. Kto pierwszy przestanie, dostaje dziesięć klapsów.” (`secs: 60`), „Seks od tyłu przez 2 minuty, z ciągnięciem za włosy.” (`secs: 120`), „Seks na misjonarza przez 2 minuty, z dłonią na szyi partnerki.” (`to: f`, `secs: 120`). Czas w pytaniu i w `secs` muszą się zgadzać.
- **`secret: true` (tylko przy wyzwaniu).** Treść widzi tylko robiący, projektor pokazuje „Sekretne wyzwanie”. Ok. 1/10 wyzwań, np. „Usiądź partnerowi na twarzy i nie schodź, dopóki nie dojdziesz.” (`who: f`, `secret`). Pisz je tak, żeby miały sens bez kontekstu.
- **`guests: true` (tylko w Pikantnie)** znaczy, że kartę można przeczytać na głos przy znajomych. Gdy gra kilka par, z tonu Pikantnie idą tylko takie karty. Nie łączy się z `who`, `to` ani `need`.
- **`kind: "final"`, `kind: "kara"` i `kind: "stawka"`** (tylko w Wyzwaniach). Piszesz sam tekst, bez przedrostków „Kara:” i „Finał:”: dokłada je ekran, jak „Prawda” i „Wyzwanie”.
  - `final` to ostatnia runda gry na Ostro i w Rozkręcaniu: jedno duże wyzwanie dla obojga, bez `secs`: „Seks na jeźdźca, aż oboje dojdziecie.”; „Zwiąż partnerce ręce, zasłoń jej oczy i doprowadź ją do dwóch orgazmów.” (`to: f`, `need: ["wiazanie", "opaska"]`)
  - `kara` to skutek pominięcia rundy w każdym trybie i odmowy w Wyzwaniach. Karta ma być w nastroju tonu, krótka i wykonalna od ręki: „Zrób 10 przysiadów.” (Lekko), „Zdejmij majtki i oddaj je partnerowi.” (Ostro)
  - `stawka` to pomysł na to, co przegrany zrobi dla zwycięzcy, jako hasło bez kropki: „Śniadanie do łóżka”, „Tydzień bez zmywania”
- **Wyzwania dla obojga i długości.** W Ostro ok. 1/3 wyzwań dotyczy obojga naraz („Kto pierwszy przestanie…”, „aż oboje dojdziecie”). Długość mieszaj: ok. połowa krótkich (do 2 minut), reszta dłuższych, w tym „aż dojdzie” albo kilka rund: „Przez 3 rundy klęczysz przy partnerze i odzywasz się tylko, gdy pozwoli.” Wyzwanie „na kilka rund” nie dostaje `secs`.

**Poprawka istniejącego pytania** zmienia jego id, więc w `prev` dopisz stare id, żeby historia par poszła za nowym tekstem. Jak policzyć id, opisuje [rozwój](rozwoj.md#id-pytania).
