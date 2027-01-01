<p align="center">
  <img src="assets/banner.png" alt="Duet, gry i quizy dla par" width="100%">
</p>

<p align="center">
  <a href="../LICENSE"><img src="https://img.shields.io/github/license/Huge-Commits-Only/duet?style=flat-square&color=ff3d9a" alt="Licencja MIT"></a>
  <a href="https://github.com/Huge-Commits-Only/duet/actions/workflows/unit-test.yml"><img src="https://img.shields.io/github/actions/workflow/status/Huge-Commits-Only/duet/unit-test.yml?branch=main&style=flat-square&label=testy" alt="Testy"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/Huge-Commits-Only/duet"><img src="https://img.shields.io/ossf-scorecard/github.com/Huge-Commits-Only/duet?style=flat-square&label=OpenSSF%20Scorecard" alt="OpenSSF Scorecard"></a>
  <a href="https://github.com/Huge-Commits-Only/duet/releases"><img src="https://img.shields.io/github/v/release/Huge-Commits-Only/duet?style=flat-square&color=9b5cff&label=wersja" alt="Wersja"></a>
  <img src="https://img.shields.io/badge/Raspberry%20Pi-arm64-c51a4a?style=flat-square&logo=raspberrypi&logoColor=white" alt="Raspberry Pi">
</p>

<p align="center">
  <img src="assets/demo.gif" alt="Natalia dołącza telefonem, wybiera tryb Co wolisz, oboje odpowiadają, a projektor pokazuje wynik" width="100%">
</p>

Duet to gra w pytania dla par. Projektor albo telewizor pokazuje pytanie, a Wy odpowiadacie na telefonach i sprawdzacie, jak dobrze się znacie. Gracie we dwoje albo z gośćmi, do czterech par przy jednym ekranie. Gra działa w domowej sieci: bez kont, bez chmury i bez instalowania aplikacji.

## 🚀 Uruchomienie w trzech krokach
Potrzebujesz Dockera z Compose na Raspberry Pi albo innym komputerze w domu.

1. Pobierz [`docker-compose.yml`](../docker-compose.yml) do katalogu `duet` i uruchom w nim:
   ```bash
   docker compose pull && docker compose up -d
   ```
2. Otwórz na projektorze `http://<adres-ip>:8080/screen`.
3. Zeskanujcie kod QR telefonami i wybierzcie grę.

> [!WARNING]
> Gra nie ma logowania, więc trzymaj ją wyłącznie w sieci domowej. Kod w adresie z QR nie jest hasłem.

## 🎮 Tryby
Ponad 12 800 pytań w czterech tonach, od lekkich po ostre (18+). Punkty, kary i stawkę opisują [zasady gry](../docs/zasady.md).

<table>
<tr>
<td width="33%" valign="top"><img src="assets/tryby/wolisz.webp" alt="Dwie karty z opcjami"><br><b>🤔 Co wolisz</b><br>Oboje wybieracie jedną z dwóch opcji. Liczy się zgodność.</td>
<td width="33%" valign="top"><img src="assets/tryby/kto.webp" alt="Pytanie i dwie karty z imionami"><br><b>👉 Kto prędzej…</b><br>Oboje wskazujecie, kogo z Was dotyczy pytanie.</td>
<td width="33%" valign="top"><img src="assets/tryby/nigdy.webp" alt="Dwie odpowiedzi: zdarzyło się i nigdy"><br><b>🙊 Nigdy przenigdy</b><br>Zdarzyło się czy nigdy? Ekran odsłania obie odpowiedzi naraz.</td>
</tr>
<tr>
<td valign="top"><img src="assets/tryby/znasz.webp" alt="Pytanie z czterema odpowiedziami"><br><b>🧩 Jak dobrze mnie znasz</b><br>Jedno odpowiada o sobie, drugie zgaduje.</td>
<td valign="top"><img src="assets/tryby/skala.webp" alt="Skala od 0 do 100 z dwoma znacznikami"><br><b>🎚️ Skala</b><br>Jedno ustawia suwak od 0 do 100, drugie celuje jak najbliżej.</td>
<td valign="top"><img src="assets/tryby/szacowanie.webp" alt="Dwie liczby na skali"><br><b>🔢 Szacowanie</b><br>Jedno podaje liczbę o sobie, drugie ją zgaduje.</td>
</tr>
<tr>
<td valign="top"><img src="assets/tryby/telepatia.webp" alt="Dwa takie same skojarzenia"><br><b>🔮 Telepatia</b><br>Oboje wpisujecie skojarzenie i liczycie na to samo słowo.</td>
<td valign="top"><img src="assets/tryby/tak.webp" alt="Pomysł na ekranie"><br><b>✅ Wspólne TAK</b><br>Ekran pokaże tylko te pomysły, na które oboje powiecie tak.</td>
<td valign="top"><img src="assets/tryby/rozmowy.webp" alt="Karta z pytaniem do rozmowy"><br><b>🕯️ Głębokie rozmowy</b><br>Karty do rozmowy na trzech poziomach, bez punktów.</td>
</tr>
<tr>
<td valign="top"><img src="assets/tryby/wyzwania.webp" alt="Zadanie dla jednej osoby"><br><b>🎯 Wyzwania</b><br>Prawda albo zadanie dla jednej osoby. Druga ocenia.</td>
<td valign="top"><img src="assets/tryby/blef.webp" alt="Trzy odpowiedzi, jedna prawdziwa"><br><b>🃏 Blef</b><br>Jedno miesza prawdę ze zmyśleniem, drugie szuka prawdy.</td>
<td valign="top"><img src="assets/tryby/rysowanie.webp" alt="Rysunek żaglówki"><br><b>🎨 Rysowanie</b><br>Jedno rysuje palcem na telefonie, drugie ma 60 sekund, żeby zgadnąć.</td>
</tr>
<tr>
<td valign="top"><img src="assets/tryby/pojedynek.webp" alt="Tor z dwoma pionkami i pytanie quizu"><br><b>⚔️ Pojedynek</b><br>Quiz, refleks i szybkie zadania: wyścig do 15 punktów.</td>
<td valign="top"><img src="assets/tryby/mix.webp" alt="Lista trybów z liczbą rund"><br><b>🎲 Wieczór mix</b><br>Gra przeplata tryby. Ustalacie, które i po ile rund.</td>
<td valign="top"><img src="assets/tryby/rocznica.webp" alt="Pytanie z odpowiedziami sprzed miesięcy"><br><b>🎂 Wieczór rocznicowy</b><br>Pytania z Waszej historii i to, co odpowiedzieliście wtedy.</td>
</tr>
</table>

Masz pomysł na pytanie? [Zaproponuj je przez formularz](https://github.com/Huge-Commits-Only/duet/issues/new?template=pytanie.yml).

## 📚 Dokumentacja
| | |
|---|---|
| [Zasady gry](../docs/zasady.md) | Jak zacząć, tryby, punkty, kary, stawka, kilka par |
| [Gra od kuchni](../docs/gra.md) | Ustawienia, boty, statystyki, profil pary, kapsuła czasu |
| [Instalacja i utrzymanie](../docs/instalacja.md) | Docker, binarka bez Dockera, domena i HTTPS, aktualizacje, kopie |
| [Własne pytania](../docs/pytania.md) | Jak dodać swoje karty |
| [Rozwój](../docs/rozwoj.md) | Architektura, praca lokalna, testy i CI/CD |

---

<p align="center"><sub>Część <a href="https://github.com/Huge-Commits-Only"><b>Huge Commits Only</b></a> · licencja <a href="../LICENSE">MIT</a></sub></p>
