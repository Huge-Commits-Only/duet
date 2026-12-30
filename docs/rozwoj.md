# 🛠️ Rozwój

[← README](../.github/README.md)

## Architektura

```mermaid
flowchart LR
    P["📽️ Projektor<br/>/screen"] <-- "strumień zdarzeń (SSE)" --> S
    T["📱 Telefony<br/>/play"] <-- "akcje + SSE" --> S
    S["🎯 Serwer Go<br/>jeden plik binarny"] --> D[("💾 /data<br/>historia, lista TAK,<br/>stan gry")]
    Q["🗂️ Paczki pytań<br/>JSON"] --> S
```

| Technologia | Rola | Szczegóły |
|---|---|---|
| **Go** | Serwer | Jeden plik binarny, frontend wbudowany, ok. 25 MB RAM |
| **HTML / CSS / JS** | Ekran i pilot | Bez frameworka i bez kroku budowania, zero zasobów z internetu; czcionka Quicksand wbudowana w grę (SIL OFL 1.1, `web/quicksand-license.txt`) |
| **Docker** | Kontener | Obraz `scratch`, multi-arch (amd64 / arm64 dla Raspberry Pi) |
| **GitHub Actions** | CI/CD | Testy, lint, skany bezpieczeństwa, publikacja obrazu |
| **GHCR** | Rejestr | `ghcr.io/huge-commits-only/duet` |

```
duet/
├── cmd/duet/            # punkt startowy programu
├── internal/
│   ├── game/            # gra: stan, tryby, punktacja, zapis (bez HTTP)
│   └── server/          # HTTP: strony, strumień zdarzeń, API dla telefonów
├── questions/           # paczki pytań, jeden plik JSON na tryb
├── web/                 # ekran projektora i pilot na telefon
├── e2e/                 # test w przeglądarce (Playwright)
├── docs/                # dokumentacja
├── .github/             # workflowy CI/CD, README i grafiki
├── Dockerfile
└── docker-compose.yml
```

## Praca lokalna
```bash
go vet ./... && go test ./...
DATA_DIR=./data PORT=18080 go run ./cmd/duet   # http://localhost:18080/screen

# test w przeglądarce: wszystkie tryby, projektor + dwa telefony
(cd e2e && npm ci && npx playwright install chromium)
go build -o bin/duet ./cmd/duet && ./e2e/run.sh
BROWSER=webkit PORT=18081 ./e2e/run.sh   # WebKit (silnik Safari) albo BROWSER=firefox; na innym porcie może działać równolegle

# losowe wieczory: 1-4 pary, przypadkowe stuknięcia, zrywane połączenia i restarty serwera
EVENINGS=200 go test -run TestRandomEvenings ./internal/game
```

## Id pytania
Id to pierwsze 16 znaków szesnastkowych SHA-256 z trybu i tekstów pytania połączonych bajtem zerowym. Gra trzyma po nim historię, więc po poprawce tekstu stare id trafia do `prev`:
```bash
printf 'wolisz\0\0Kawa\0Herbata' | sha256sum | cut -c1-16   # tryb, q, a, b
```

## CI/CD
| Workflow | Plik | Kiedy | Co robi |
|---|---|---|---|
| Go Verification | `go-test.yml` | PR | `go mod verify`, `go mod tidy -diff`, `gofmt`, kompilacja |
| Unit Test Verification | `unit-test.yml` | PR | `go test -race`, fuzzing akcji z telefonów i kopii zapasowej (po 30 s), podsumowanie pokrycia i próg minimalny (85%) |
| Lint Verification | `lint-test.yml` | PR | `golangci-lint` |
| Security Verification | `security-test.yml` | PR | `govulncheck` + Trivy (podatności, sekrety, konfiguracja) |
| CodeQL Verification | `codeql.yml` | PR, `main`, co tydzień | CodeQL `security-extended` dla Go, JS i workflowów; nowy alert o wadze wysokiej lub krytycznej blokuje merge |
| Container Verification | `container-test.yml` | PR | Buduje obraz, sprawdza czy kontener startuje, skanuje go Trivy |
| E2E Verification | `e2e-test.yml` | PR | Playwright: projektor i dwa telefony rozgrywają każdy tryb w Chromium, Firefoksie i WebKicie (Safari) |
| Workflow Verification | `workflow-test.yml` | PR | `actionlint` dla workflowów |
| Dependabot Auto-Merge | `dependabot-auto-merge.yml` | PR od Dependabota | Łatki i drobne wersje scalają się same po przejściu wymaganych checków; duże wersje czekają na człowieka. Merge tokenem workflowu nie uruchamia workflowów na `main`, więc obraz z nową zależnością powstaje przy następnym merge'u |
| PR Automation | `pr-automation.yml` | nowy PR | Przypisuje autora i reviewera, nadaje etykiety z nazwy brancha, ustawia milestone |
| Release Draft | `release-draft.yml` | `main` | Aktualizuje szkic notatek wydania |
| Docker Image Publish | `docker-build.yml` | `main` | Buduje obraz amd64 + arm64, publikuje do GHCR (`latest` + `sha-<commit>`) z podpisaną atestacją pochodzenia i SBOM |
| Release Assets | `release-assets.yml` | opublikowanie wydania | Binarki linux amd64 + arm64, `SHA256SUMS` i podpisana atestacja pochodzenia dołączone do wydania |
| Release Image | `release-image.yml` | opublikowanie wydania, ręcznie | Daje obrazowi z commita wydania tag wersji (`1.4.2`) bez przebudowy, więc skrót i atestacja zostają te same; ręcznie naprawia tag starszego wydania |
| Scorecard Verification | `scorecard.yml` | `main`, co tydzień | OpenSSF Scorecard: ocena bezpieczeństwa łańcucha dostaw, wynik na scorecard.dev |

**Etykiety z nazwy brancha:** `feat/*`, `feature/*` → `enhancement` · `fix/*`, `bug/*` → `bug` · `docs/*` → `documentation` · `chore/*` → `chore` · `deps/*` → `dependencies`

**Ruleset na `main`:** tylko PR ze squashem, aktualna gałąź i wymagane checki: `Build & Modules`, `Go Tests`, `golangci-lint`, `govulncheck & Trivy`, `Trivy Image Scan`, `Playwright Game Run`, `Actionlint` i trzy joby `CodeQL`. Release Drafter zbiera PR-y od ostatniego *opublikowanego* wydania, więc nie usuwaj opublikowanych wydań, bo szkic będzie pusty.
