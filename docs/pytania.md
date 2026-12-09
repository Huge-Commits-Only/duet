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

`tone` to `lekko`, `romantycznie` albo `pikantnie`. Formy zależne od płci zapisuj tak jak w gotowych paczkach („zrobiłeś/aś", „chciał(a)byś", „pewny/a"), a gra sama wybierze właściwą. Opcjonalne `topic` przypisuje pytanie do tematu w [profilu pary](gra.md#profil-pary): `codziennosc`, `podroze`, `pieniadze`, `przyszlosc`, `rozrywka`, `uczucia`, `charakter` albo `seks`. Pola zależą od trybu (`mode`):

| Tryb | `mode` | Pola pytania |
|---|---|---|
| Co wolisz | `wolisz` | `a`, `b`: dwie możliwości |
| Kto prędzej… | `kto` | `q`: pytanie; odpowiedziami są Wasze imiona |
| Nigdy przenigdy | `nigdy` | `q`: rzecz, która się zdarzyła albo nie |
| Jak dobrze mnie znasz | `znasz` | `q` + `options` (2–4 odpowiedzi) |
| Skala | `skala` | `q`; opcjonalnie `a` i `b` jako opisy końców skali |
| Szacowanie | `szacowanie` | `q` + `max` (1–1000): najwyższa możliwa liczba |
| Telepatia | `telepatia` | `q`: słowo, do którego wpisujecie skojarzenie |
| Wspólne TAK | `tak` | `q`: pomysł, na który każde mówi tak albo nie |
| Głębokie rozmowy | `rozmowy` | `q` + `level` (1–3, głębia pytania) |
| Wyzwania | `wyzwania` | `q` + `kind`: `prawda` (pytanie) albo `wyzwanie` (zadanie) |
| Blef | `blef` | `q`: temat, na który piszecie dwie prawdy i kłamstwo |
| Rysowanie | `rysowanie` | `q`: hasło do narysowania (jedno słowo, bo partner wpisuje je z klawiatury); opcjonalnie `alt`: lista słów też uznawanych za trafienie |

„Wieczór mix" nie ma własnych pytań, tylko losuje rundy z pozostałych trybów. „Wieczór rocznicowy" bierze pytania z Waszej historii.

## ✍️ Jak pisać pytania

Te zasady trzymają wbudowane paczki. Test `TestBuiltinPacks` pilnuje tych, które da się sprawdzić automatem, więc pytanie łamiące zasadę nie przejdzie CI.

- **Jedno pytanie, jedna myśl.** Krótko i konkretnie: najwyżej 90 znaków (nigdy i tak 60, wyzwania 100), odpowiedzi w Co wolisz do 48, opcje w Jak dobrze mnie znasz do 36, końce skali do 16.
- **Mówimy do „ty”, małą literą:** „ty”, „ci”, „twój”, jak na czacie. Partner to „partner” (gra zamieni go na „partnerkę”), nigdy „go”, „mu”, „niego”: te zostałyby w rodzaju męskim. Drugi raz w zdaniu „partnera” się pomija, jak w mowie: „Zawiąż partnerowi oczy i całuj po całym ciele”. Przy kobiecie „partnera” zmienia się w „partnerkę” albo „partnerki” zależnie od słowa przed nim, więc każde takie słowo musi być na liście dopełniacza (`genitiveBefore` w `forms.go`: „obok partnera”) albo biernika (`accusativeBefore` w teście: „pocałuj partnera”); strażnik wskaże brakujące. Słowa o partnerze nie mogą mieć rodzaju: zamiast „żeby partner był dumny” czy „Partner, który słucha” pisz w czasie teraźniejszym albo przebuduj zdanie („Partner słucha mnie w ciszy”).
- **Formy płci tylko takie, jakie gra umie zamienić:** „łeś/aś”, „ł(a)” („chciał(a)byś”), „sam(a)”, „pewny/a”, „ym/ą”, „mógłbyś/mogłabyś”, „powinieneś/powinnaś”, „nastolatek/ka”.
- **Bez powtórek.** To samo pytanie nie może być w dwóch tonach ani w dwóch trybach. Ten sam motyw w innym trybie pisz z innej strony: „Seks na stole” jako pomysł w Wspólnym TAK, „Seks na kuchennym blacie” jako przeżycie w Nigdy przenigdy.
- **Różne początki.** Najwyżej co czwarte pytanie w tonie zaczyna się tymi samymi dwoma słowami („Kto prędzej…”, „Jak bardzo…”).
- **Znaki:** cudzysłów „…”, bez pauzy „—”, półpauza tylko w zakresach liczb („2–3”). Pytania w Kto prędzej, Skali, Szacowaniu i Rozmowach kończą się znakiem zapytania, hasła w Nigdy, TAK, Telepatii i Blefie są bez kropki, zadanie w Wyzwaniach kończy kropka.
- **Pikantnie znaczy wprost.** Seks i fantazje nazywamy po imieniu, bez eufemizmów i bez „zróbmy to”: „seks na stole”, „minetka”, „na pieska”.
- **Zasady trybów:**

| Tryb | Dobre pytanie |
|---|---|
| Co wolisz | dwie równie kuszące albo równie trudne możliwości w tej samej skali |
| Kto prędzej… | zachowanie, które da się przypisać jednej osobie z pary |
| Nigdy przenigdy | konkretne przeżycie, które się zdarzyło albo nie |
| Jak dobrze mnie znasz | 2–4 wyraźnie różne odpowiedzi, z których każda pasuje do kogoś |
| Skala | natężenie albo częstość; pytania o częstość i tempo mają własne końce skali (`a`, `b`) |
| Szacowanie | liczba z jednostką w pytaniu; `max` to 2–3 razy typowa odpowiedź |
| Telepatia | jedno słowo z mocnymi, wspólnymi skojarzeniami, bez dwóch znaczeń |
| Wspólne TAK | pomysł do zrobienia razem, brzmi jak punkt na liście |
| Głębokie rozmowy | jedno otwarte pytanie; poziom 1 na rozgrzewkę, 2 wartości i wybory, 3 lęki i najgłębsze potrzeby |
| Wyzwania | prawda: pytanie, na które trzeba szczerze odpowiedzieć; wyzwanie: zadanie teraz, w domu, do 2 minut, z jasnym warunkiem zaliczenia |
| Blef | temat na trzy krótkie zdania o sobie |
| Rysowanie | konkretny rzeczownik do narysowania w minutę; `alt` to synonimy, bo zdrobnienia i inne formy gra uznaje sama; tylko przy słowach z trzech liter zdrobnienie też idzie do `alt` (Kot → Kotek) |

**Poprawka istniejącego pytania** zmienia jego id, więc w `prev` dopisz stare id, żeby historia par poszła za nowym tekstem. Jak policzyć id, opisuje [rozwój](rozwoj.md#id-pytania).
