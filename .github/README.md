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

Duet to gra w pytania dla par: projektor albo telewizor pokazuje pytanie, a Wy odpowiadacie na telefonach i sprawdzacie, jak dobrze się znacie. Telefony są pilotami: dołączacie, skanując kod QR. Gracie we dwoje albo z gośćmi, do czterech par przy jednym ekranie. Całość działa lokalnie w homelabie, bez kont i bez chmury.

## ✨ Funkcje
- Telefon jest padem: kolorowe przyciski w kształtach odpowiedzi z ekranu. Skanujesz kod QR i grasz, bez instalowania aplikacji, kont i logowania; można dodać Duet do ekranu początkowego.
- Przed wynikiem ekran odlicza 3-2-1 i w tym czasie każdy może jeszcze zmienić odpowiedź. Podwójne stuknięcie niczego nie przeskoczy.
- Ponad 15 000 pytań w 14 trybach, od „Co wolisz” przez Blef po rysowanie palcem: lekko, romantycznie, pikantnie (18+), ostro (18+, tylko dla jednej pary, z gadżetami, karami i finałem na koniec), rozkręcanie od lekkich do ostrych albo wszystko naraz. Pytanie wraca dopiero, gdy wyczerpie się cała pula.
- Do czterech par przy jednym ekranie, z rankingiem najbardziej zgranej pary i botami do testów w pojedynkę.
- Profil pary: zgodność w ośmiu tematach, pytania do pogadania po grze i odznaki.
- Pamięć pary: pytania wracają po miesiącach, żeby sprawdzić, kto zmienił zdanie, a listy z kapsuły czasu otwieracie po roku.
- Statystyki wieczorów, lista wspólnych TAK i tajne stawki dla przegranych.
- Jeden plik binarny w Go, obraz `scratch`, około 25 MB RAM na Raspberry Pi.
- Testy w prawdziwej przeglądarce, fuzzing, CodeQL oraz podpisane obrazy i binarki.

## 🚀 Szybki start
Potrzebujesz Dockera z Compose na Raspberry Pi albo innym komputerze w sieci domowej. Pobierz [`docker-compose.yml`](../docker-compose.yml) do katalogu `duet` i uruchom:
```bash
docker compose pull && docker compose up -d
```
Otwórz `http://<adres-ip>:8080/screen` na projektorze i zeskanujcie kod QR telefonami. Bez Dockera: podpisana binarka z [Releases](https://github.com/Huge-Commits-Only/duet/releases). Domena, HTTPS, wersje i kopie zapasowe: [docs/instalacja.md](../docs/instalacja.md).

> [!WARNING]
> Gra nie ma logowania, więc trzymaj ją wyłącznie w sieci domowej. Kod w adresie z QR nie jest hasłem.

## 🎮 Tryby
| Tryb | O co chodzi |
|---|---|
| 🤔 Co wolisz | Oboje wybieracie jedną z dwóch opcji; liczy się zgodność |
| 👉 Kto prędzej… | Oboje wskazujecie, kogo z Was dotyczy pytanie |
| 🙊 Nigdy przenigdy | Oboje w tajemnicy: zdarzyło mi się albo nigdy. Ekran odsłania obie odpowiedzi |
| 💭 Jak dobrze mnie znasz | Jedno odpowiada o sobie, drugie zgaduje |
| 🎚️ Skala | Jedno ustawia suwak 0–100, drugie zgaduje jak najbliżej |
| 🔢 Szacowanie | Jedno podaje liczbę o sobie (np. ile razy w tygodniu…), drugie zgaduje jak najbliżej |
| 🔮 Telepatia | Oboje wpisujecie skojarzenie, punkt za to samo słowo |
| ✅ Wspólne TAK | Tak albo nie dla pomysłów; ekran pokazuje tylko to, na co oboje się zgodziliście, i zapisuje listę |
| 🕯️ Głębokie rozmowy | Karty do rozmowy na trzech poziomach głębi, bez punktów |
| 🎯 Wyzwania | Prawda albo zadanie dla jednej osoby, druga ocenia wykonanie |
| 🃏 Blef | Dwie prawdy i jedno kłamstwo; druga osoba szuka kłamstwa |
| 🎨 Rysowanie | Jedno rysuje palcem na telefonie, drugie zgaduje hasło w 60 sekund |
| 🎲 Wieczór mix | Gra sama przeplata tryby i liczy wspólny wynik |
| 🎂 Wieczór rocznicowy | Pytania z Waszej historii, z odpowiedziami sprzed miesięcy i listami z kapsuły czasu |

Masz pomysł na pytanie? [Zaproponuj je przez formularz](https://github.com/Huge-Commits-Only/duet/issues/new?template=pytanie.yml).

## 📚 Dokumentacja
| | |
|---|---|
| [Gra](../docs/gra.md) | Zrzuty, kilka par, boty, statystyki, stawka, wyłączanie pytań |
| [Instalacja i utrzymanie](../docs/instalacja.md) | Docker, binarki, przeglądarki, wersje, weryfikacja, kopie, Nginx Proxy Manager |
| [Własne pytania](../docs/pytania.md) | Format JSON i pola dla każdego trybu |
| [Rozwój](../docs/rozwoj.md) | Architektura, praca lokalna, CI/CD |

---

<p align="center"><sub>Część <a href="https://github.com/Huge-Commits-Only"><b>Huge Commits Only</b></a> · licencja <a href="../LICENSE">MIT</a></sub></p>
