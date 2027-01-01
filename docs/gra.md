# 🎮 Gra od kuchni

[← README](../.github/README.md)

Jak się gra, opisują [Zasady gry](zasady.md). Tutaj jest reszta: ustawienia, drobiazgi i to, co Duet o Was pamięta.

<table>
<tr>
<td width="49%"><img src="../.github/assets/screen-lobby.png" alt="Projektor przed grą: gracze, wybrana gra i kod QR"></td>
<td width="17%"><img src="../.github/assets/phone-menu.png" alt="Telefon: wybór gry"></td>
<td width="17%"><img src="../.github/assets/phone-answer.png" alt="Telefon w trakcie pytania: dwa duże przyciski z odpowiedziami"></td>
<td width="17%"><img src="../.github/assets/phone-reveal.png" alt="Telefon po odpowiedzi: podnieś wzrok"></td>
</tr>
<tr>
<td align="center"><sub>Projektor przed grą</sub></td>
<td align="center"><sub>Menu na telefonie</sub></td>
<td align="center"><sub>Odpowiadanie</sub></td>
<td align="center"><sub>Wynik jest na projektorze</sub></td>
</tr>
</table>

## Dołączanie
- Dołączyć może tylko ktoś, kto ma adres z kodu QR. Telefon zapamiętuje imię, kolor i numer pary.
- Zgaszony telefon trzyma miejsce przez 2 minuty, potem może je zająć ktoś nowy. Głosowanie i **Dalej** czekają na niego 30 sekund.
- Kto wraca z innego telefonu albo z gry dodanej do ekranu początkowego (ma osobną pamięć od Safari), wpisuje to samo imię i siada na swoim miejscu, także w trakcie gry. Dopóki stary telefon jest połączony, nikt nie zajmie jego miejsca samym imieniem.
- Duet działa jak aplikacja po dodaniu do ekranu początkowego (w Safari: Udostępnij, potem „Do ekranu początkowego”). Otwiera się wtedy bez paska przeglądarki. Telefon podpowiada to raz po dołączeniu.

## Menu i ustawienia
Menu ma trzy kroki: gra, ton, długość. W Wieczorze mix przy długości jest lista trybów: **−** i **+** ustawiają liczbę rund, zero wyłącza tryb, a na dole widać sumę i przybliżony czas. Układ zostaje na następny wieczór.

Pod ⚙️ w rogu telefonu są:
- gracze: swoje imię i kolor zmieniasz przyciskiem ✏️, a kogoś, kto zajął miejsce przez pomyłkę, usuwasz przyciskiem ✕;
- wspólna lista TAK, statystyki i profil pary do pokazania na projektorze;
- gadżety, które macie w domu;
- list do kapsuły czasu;
- dźwięki tego telefonu;
- kopia zapasowa.

## Projektor i dźwięk
Ekran dopasowuje się do każdej rozdzielczości i proporcji, a gdy treść się nie mieści, sam ją pomniejsza. Klawisze na projektorze: `+` i `-` zmieniają rozmiar tekstu, `0` przywraca domyślny, `m` wycisza.

Dźwięk gra z urządzenia przy projektorze, ale przeglądarka puści go dopiero po pierwszym kliknięciu albo klawiszu na jego stronie. Telefony tylko cicho klikają. iPhone nie pozwala grze w przeglądarce wibrować, a bez https (sam adres IP) ekran telefonu może gasnąć w trakcie gry; telefon raz o tym podpowiada.

## Przypadkowe stuknięcia
- **Dalej** po wyniku odblokowuje się po 5 sekundach.
- Nowy ekran przez pół sekundy nie reaguje na dotyk, więc podwójne stuknięcie nie odpowie na następne pytanie.
- Po każdej zmianie odpowiedzi odliczanie rusza od nowa. Wyjątkiem jest Wspólne TAK: tam leci dalej, żeby nikt nie poznał, że ktoś się wycofał.
- Przed tym, czego nie da się cofnąć (pominięcie rundy, koniec gry, powrót do menu, czyszczenie rysunku, usunięcie gracza, wczytanie kopii), telefon pyta, czy na pewno.

## Jak gra dobiera pytania
- **Bez powtórek.** Najpierw losuje pytania, których jeszcze nie było, a zadane wracają dopiero po wyczerpaniu puli, od najdawniejszych. W Telepatii i Rysowaniu liczy się też inna forma tego samego słowa, np. „plaża” i „plaży”.
- **Rozkręcanie** bierze po równo z każdego tonu: 36 rund to po 9. Ostro ma ponad 3400 kart we wszystkich trybach.
- **Pod płeć.** Przy dołączaniu można podać, jak się do kogoś zwracać. Część kart, głównie w Ostro, jest pisana pod konkretną osobę albo jej partnera i trafia tylko do pary, w której płci pasują. Kto nic nie wybierze, dostaje karty wspólne.
- **Kara w nastroju.** Losuje się z kart tego tonu, w którym było pominięte pytanie. W Wyzwaniach kara może też brzmieć: „następnym razem bez pasa”.
- **Nie pokazuj więcej** usuwa pytanie ze wszystkich następnych gier. Gdy w nowej wersji poprawimy jego treść, historia i ukrycie przechodzą na nową.

## Goście i gospodarze
Para 1 to domownicy. Tylko ona widzi listę wspólnych TAK, statystyki, profil pary, nagrody do odebrania i kopię zapasową, i tylko wtedy, gdy nie siedzi nikt inny. Ona też usuwa każdego gracza i ukrywa pytania; gość usuwa tylko kogoś ze swojej pary i boty. Gdy w trybie granym po kolei grająca para wyjdzie, pozostali mogą pod ⋯ pominąć jej rundę bez kary.

## Gra z botem
Kto siedzi w parze sam, widzi przycisk **Zagraj z botem**. Bot zajmuje miejsce partnera i odpowiada losowo po krótkiej chwili. Pod ⚙️ można jeszcze dosadzić parę botów, żeby zobaczyć ranking kilku par. Gry z botem nie liczą się do statystyk i nie zużywają pytań, a prawdziwy partner po dołączeniu zastępuje bota.

## Statystyki i profil pary
Każda dokończona gra trafia do historii. **Statystyki** pokazują liczbę wieczorów i gier, średnią zgodność, jej wykres w ostatnich grach, zgodność w poszczególnych trybach, bilans zwycięstw i ostatnie wyniki.

**Profil pary** korzysta z pytań, na które oboje odpowiadacie to samo albo nie (Co wolisz, Kto prędzej, Nigdy przenigdy, Jak dobrze mnie znasz, Skala, Szacowanie, Wspólne TAK). Każde ma temat: codzienność, podróże, pieniądze i praca, przyszłość, rozrywka i znajomi, uczucia, charakter albo seks. Na projektorze widać:

- zgodność w każdym temacie (od trzech pytań z tematu) i zmianę w ostatnich 30 dniach;
- najmocniejszy i najsłabszy temat;
- „Do pogadania” z ostatniego wieczoru i „Waszą historię”, czyli kto zmienił zdanie przy pytaniu zadanym ponownie;
- odznaki: serie zgodnych odpowiedzi, grę bez jednej różnicy, 10 wieczorów, wszystkie tematy i wszystkie tryby.

Gry z botem i z gośćmi się nie liczą.

## Pamięć pary
- **Powtórki.** Raz na grę wraca pytanie, na które odpowiadaliście co najmniej dwa miesiące temu, z dopiskiem „🔁 To pytanie już było w marcu”. Przy wyniku projektor pokazuje, co każde z Was odpowiedziało wtedy.
- **Kapsuła czasu.** Na koniec pierwszej gry dnia (a potem pod ⚙️) każde z Was może zostawić jedno zdanie, do 200 znaków, do przeczytania za rok. Nikt go nie zobaczy wcześniej, także partner. Po roku w menu pojawia się przycisk „📬 Otwórzcie list sprzed roku”.
- **Wieczór rocznicowy.** Najpierw pytania, przy których najbardziej się różniliście, potem najdawniejsze. Na koniec projektor pokazuje otwarte już listy z kapsuły. Wymaga co najmniej czterech pytań z Waszej historii. Gra w nim tylko jedna para, bez botów.
- **Wasz miesiąc.** Przy pierwszej grze w nowym miesiącu projektor podsumowuje poprzedni: wieczory, gry, średnią zgodność, najbardziej zgodny temat, największą zmianę i nowe odznaki. Znika po zamknięciu albo po starcie gry.
- **Do odebrania.** Wygrane stawki i kupony na życzenie czekają w menu, aż je odhaczycie.

Wszystko to leży w plikach JSON w wolumenie i wchodzi do [kopii zapasowej](instalacja.md#kopia-zapasowa).
