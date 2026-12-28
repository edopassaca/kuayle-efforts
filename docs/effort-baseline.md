# F1.D1.WP1 - Baseline riproducibile

Modulo: Effort e capacity planning. Progetto: test-jira.
Data delle prove: 2026-12-28.
Stato: consegna tecnica candidata all'accettazione; non accettazione utente,
merge, readiness produttiva o approvazione globale della WBS.

Questo dossier raccoglie O1-O5 del contratto F1.D1.WP1. Non introduce
funzionalita Effort, schema di dominio, servizi applicativi o nuove regole di
accesso. Le fixture usano soltanto identita e dati sintetici.

## O1 - Manifest della baseline (Activity A1)

Repository: https://github.com/edopassaca/kuayle-efforts.
Branch: `work/f1-d1-wp1-baseline-riproducibile`.
Base dei sorgenti applicativi verificati:
`f88ab20b099f78214a479e5a11221ebd8b12693d` (`v0.5.1` nel messaggio del commit).
Non si attesta la corrispondenza con un'istanza o un'immagine distribuita.
La revisione delle fixture e di questo dossier e il commit della PR che li contiene:
`git log -1 --format=%H -- docs/effort-baseline.md`.
Nessun file applicativo, manifest delle dipendenze o lockfile e aggiornato dal WP.

| Componente | Dichiarazione nei sorgenti | Versione effettivamente osservata |
| --- | --- | --- |
| Go | `BE/go.mod`, `BE/Dockerfile`: 1.26.12 | `go version go1.26.12 linux/amd64` |
| Node | Node 22 nel percorso di verifica del repository; pin locale in `.mise.toml` | 22.24.0 |
| npm | Lockfile UI presente; nessun aggiornamento richiesto | 10.9.9 |
| Svelte | `UI/package.json`: `^5.57.3` | 5.57.3, uguale al lockfile |
| SvelteKit | `UI/package.json`: `^3.2.0` | 3.2.0, uguale al lockfile |
| Vite | `UI/package.json`: `^8.3.8` | 8.3.8, uguale al lockfile |
| TypeScript | `UI/package.json`: `^6.0.3` | 6.0.3, uguale al lockfile |
| Playwright | Dipendenza UI `^1.58.2` | 1.58.2 |
| Chromium | Eseguibile locale esplicito, non browser scaricato da Playwright | 156.0.8078.129 |
| PostgreSQL | `postgres:17-alpine` | 17.12 |
| Redis | `redis:7-alpine` | 7.4.12; healthcheck riuscito e `PING` -> `PONG` |

Il DESIGN/contratto riporta Go 1.26.11 come dichiarazione precedente: il commit
GitHub effettivamente esaminato dichiara gia 1.26.12. Lo scostamento e registrato,
non e un upgrade effettuato da questo WP. I Dockerfile sono inventariati, ma le
immagini applicative di release non sono state costruite o qualificate qui.

Impronte SHA-256 dei manifest applicativi rimasti invariati:

```text
15bd7a8e1a8285570622fc0c4d70e8a8b76c27a45d2197d46d949012ef56c1c9  BE/go.mod
5dda042d8a6d2ce35ec2e511cd4f26e9b6f9ddf0e21d7ee52908794f12ffe92a  BE/go.sum
3b48e100491bd5045fa04d27697e4d90b4a026baf9b5a73e72cf070973d77025  UI/package.json
9276b9a8dd1e01a9aa653a0034b9d41fbedcb26e9ecec669d4c398bdeafc42b1  UI/package-lock.json
```

Le immagini infrastrutturali usano i tag gia previsti dal progetto. I tag sono
mutabili: a una riproduzione confrontare le versioni osservate, senza dichiarare
identita bit-per-bit o aggiornare implicitamente la baseline. Le prove sono
amd64/Linux, non una certificazione multipiattaforma.

## O2 - Ambiente e comandi riproducibili (Activity A2)

Prerequisiti: Go e Node delle versioni sopra indicate, dipendenze UI risolte dal
lockfile, PostgreSQL 17 e Redis 7 dedicati ai dati sintetici. L'utente PostgreSQL
deve poter creare database per le fixture isolate. Non usare dati o URL di
produzione e non caricare automaticamente un `.env` personale.

Il profilo [baseline.compose.yaml](../dev/baseline.compose.yaml) contiene solo
le dipendenze del percorso locale API/UI oggetto di prova. Redis resta presente
anche se oggi e riservato ad altri utilizzi. Le Dev Machines sono opt-in e
disabilitate nello smoke; i relativi servizi e le configurazioni originali del
progetto restano inalterati.

Con Docker Compose locale, dalla radice del checkout:

```sh
docker compose -f dev/baseline.compose.yaml up -d --wait
export DATABASE_URL='postgres://kuayle:kuayle@127.0.0.1:15432/kuayle_baseline?sslmode=disable'
export REDIS_URL='redis://127.0.0.1:16379'
```

Le credenziali pubbliche di questo profilo valgono solo per il DB sintetico e
le porte sono pubblicate su loopback. Non esporre questo stack in rete.
Se si usa un runner remoto, avviare lo stesso file come ambiente
`effort-wp1-baseline`, attendere che entrambi i servizi siano healthy e usare
gli indirizzi di accesso del runner al posto degli indirizzi loopback. Le prove
registrate sotto hanno usato questo percorso; il comando Docker locale non e
stato eseguito separatamente. La definizione finale e stata validata e avviata.

`.mise.toml` fissa Go 1.26.12 e Node 22.24.0; con mise anteporre `mise exec --`
ai comandi Go/Node/npm. Da un checkout senza dipendenze UI, eseguire prima:

```sh
cd UI
PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 npm ci
cd ..
```

Nella verifica corrente `node_modules` era gia presente; `npm ci` non e stato
rieseguito. Tutti i 387 pacchetti installati sono stati confrontati con le
versioni di `UI/package-lock.json`; risultano assenti 80 pacchetti opzionali.
Non e stato installato alcun
browser: usare un Chromium gia disponibile.

Comandi di compilazione e verifica, dalla radice del checkout:

```sh
mkdir -p tmp/effort-baseline-current
(
  cd BE
  GOMAXPROCS=2 go build -mod=readonly -p 2 -o ../tmp/effort-baseline-current/server ./cmd/server
  ../tmp/effort-baseline-current/server migrate up
  ../tmp/effort-baseline-current/server migrate version
  GOMAXPROCS=2 go test -mod=readonly -p 2 \
    ./migrations ./internal/repository ./internal/middleware \
    -run '^(TestBaselineMigrationRunner|TestBaselineTransactionCommitRollback|TestPrivacyDatabaseFixturesAreIsolated|TestPasswordResetRevokesPersonalAccessTokensPostgres)$' \
    -count=1 -timeout=8m -v
)
(
  cd UI
  npm run check
  npm run test:unit
  PUBLIC_DEMO_MODE=false NODE_OPTIONS=--max-old-space-size=3072 npm run build
)
BASELINE_DISPOSABLE=1 \
  BASELINE_CHROMIUM_PATH=/usr/lib/chromium/chromium \
  node dev/baseline-smoke.mjs
node AGENTS/TOOLS/check-harness.mjs
git diff --check
```

Gli URL esportati devono essere disponibili in ciascuna shell. Lo smoke
richiede esplicitamente `BASELINE_DISPOSABLE=1`, avvia il binario appena compilato
su 8080 e il preview della build UI su 4174, usa richieste reali e li arresta
anche in caso di asserzione fallita. Rifiuta porte gia occupate, senza
contattare o terminare il relativo processo. Il JWT di prova e generato in
memoria, non salvato nel repository. Gli account sintetici e il workspace
creati dallo smoke restano nel solo volume di test; ciascuna prova usa nuovi ID.
Non eseguire in parallelo due smoke sullo stesso host.

Per arrestare le dipendenze senza cancellare il volume:

```sh
docker compose -f dev/baseline.compose.yaml stop
```

Con il runner usare l'operazione Stop dell'ambiente. Non sono necessari
servizi permanenti dopo la verifica.

## O3 - Migration runner (Activity A3)

Runner verificato: il sottocomando `migrate` del vero `BE/cmd/server`.
`BE/migrations/baseline_test.go` compila e invoca questo eseguibile; non
sostituisce il runner con SQL alternativo dichiarandolo equivalente.

| Base sintetica | Stato iniziale | Prova e risultato |
| --- | --- | --- |
| Vuota e isolata | Nuovo DB senza schema applicativo | `migrate up`, poi `version`: versione 221, dirty false; 209 file `*.up.sql`, con numerazione non contigua |
| Vuota, seconda applicazione | Schema gia a 221 | Nuovo `migrate up` riuscito, versione ancora 221 e dirty false |
| Copia rappresentativa popolata | Template migrato a 201, due tenant sintetici con utenti, workspace, team, progetti e issue | Copia DB reale; upgrade 201 -> 221; snapshot prima/dopo identico sui campi verificati dei cinque insiemi, dirty false |

Per entrambe le basi sono verificate le relazioni `users`, `workspaces`,
`teams`, `projects`, `issues`, `personal_access_tokens`. I database e il
template del test vengono eliminati con cleanup esplicito. La copia e
interamente sintetica, non un dump produttivo. Non si verifica il downgrade
globale ne l'intero universo di dati applicativi.

Anche il DB sintetico dell'applicazione ha risposto al runner:

```text
Migrations applied successfully
Version: 221, Dirty: false
```

## O4 - Fixture tecniche eseguibili (Activity A4)

| Fixture | Runner e asserzioni |
| --- | --- |
| Identita | `TestPasswordResetRevokesPersonalAccessTokensPostgres`: account sintetici, token validi accettati, token revocati rifiutati, altro utente non coinvolto |
| Isolamento dei DB | `TestPrivacyDatabaseFixturesAreIsolated`: una scrittura nel primo DB non compare nel secondo |
| Commit e rollback | `TestBaselineTransactionCommitRollback`: scrittura visibile nella transazione ma non fuori prima della chiusura; persiste dopo commit, non persiste dopo rollback |
| Accessi applicativi reali | Smoke: anonimo 401; owner autenticato 200; outsider autenticato 403 in lettura e modifica del workspace; nome verificato invariato dopo la modifica negata |
| Browser integrato | Chromium reale, nessun mock API: form login -> autenticazione 200 -> inbox del workspace; area principale visibile e nessun `pageerror` |

Si riusano repository, migrazioni, middleware e API esistenti: nessun ACL o
writer effort parallelo. Le richieste browser fuori dall'origine locale sono
bloccate nello smoke. Queste fixture non provano l'atomicita dei futuri writer
business ne cambiano lo stato dei 284 casi TEST_SPEC.

## O5 - Evidenze, esiti e limiti (Activity A5)

Per i comandi sotto l'atteso e il codice 0 e l'osservato e 0, salvo
la prova negativa indicata esplicitamente.

| Comando / verifica | Risultato osservato |
| --- | --- |
| Build Go con `-mod=readonly` | Binario prodotto; avviato realmente nello smoke |
| `server migrate up` e `server migrate version` | Migrazione riuscita; 221, dirty false |
| `go test` con il selettore sopra | Quattro test principali riusciti, inclusi i sottocasi di migrazione e transazione; nessuno saltato |
| `npm run check` | 0 errori e 0 warning di svelte-check |
| `npm run test:unit` | 718 pass, 0 fail, 0 skipped |
| `npm run build` | Build statica completata; output `UI/build` |
| `node dev/baseline-smoke.mjs` | `BASELINE_SMOKE_PASS`, dopo controllo API e navigazione reale |
| Invocazione con `BASELINE_DISPOSABLE=0` | Rifiutata con codice 1 prima dell'avvio; il test esterno che verifica il rifiuto termina con 0 |
| Chromium indicato con percorso inesistente | Rifiuto con codice 1 dopo l'avvio API/UI; verifica esterna delle due porte nuovamente libere riuscita, codice 0 |
| `node AGENTS/TOOLS/check-harness.mjs` | Link, metadata e discovery delle istruzioni validi |
| `git diff --check` | Nessun errore di whitespace |
| Diff dei quattro manifest rispetto a `origin/main` | Vuoto; nessun aggiornamento di dipendenze |

I log locali sono in `tmp/effort-baseline-current/`: `backend-tests.log`,
`migrate-up.log`, `migrate-version.log`, `ui-check.log`, `ui-unit.log`,
`ui-build.log`, `smoke.log`, `backend-smoke.log`, `frontend-smoke.log` e
`browser-smoke.png`. Sono esclusi da Git, come binario e output di build; il
presente dossier conserva gli esiti e i comandi riproducibili senza segreti.

Durante la preparazione si sono verificati e sono stati corretti due errori
di invocazione/verifica: primo build Go dalla directory senza modulo e prima
asserzione smoke che presumeva un wrapper JSON `data` non previsto dalle API.
Le prove finali sono successive alle correzioni; quei tentativi non sono PASS.
Una verifica diff ha inoltre incontrato un riferimento `origin/main` non
ancora disponibile: e stato recuperato esplicitamente, senza alterare la base.

La build UI segnala gia deprecazione di `config.alias`, avvisi di dipendenze
e dimensione dei chunk. Non sono errori di svelte-check e non sono stati nascosti
o corretti fuori scope. Un tentativo aggiuntivo con `go test -race` non e stato
eseguibile: CGO e disabilitato e manca un compilatore C. I test finali sopra
sono stati eseguiti senza `-race`; non si attesta copertura del race detector.
Non si attestano CI verde, suite backend completa,
scansioni, immagini di release, Dev Machines, accessibilita completa o browser
diversi da Chromium. La verifica CI della PR e separata dalle prove locali.

### Matrice di consegna

| Criterio del contratto | Evidenza tecnica |
| --- | --- |
| AC-01 | O1: base, versioni, lockfile e impronte; scostamento Go esplicito |
| AC-02 | O2/O5: build riuscite, avvio reale API/UI e readiness collegata al DB; inbox esistente |
| AC-03 | O3: DB vuoto, upgrade della copia popolata, relazioni e snapshot controllati |
| AC-04 | O4: identita, accessi positivi/negativi, persistenza commit/rollback |
| AC-05 | O2/O5: comandi, attesi, osservati, codici d'uscita e limiti |
| AC-06 | Solo profilo di test, pin toolchain, fixture, smoke e documentazione; nessun comportamento business modificato |
| AC-07 | O1-O5 collegati ad A1-A5; supporto a comp-001, comp-002, comp-010 e comp-012, non loro implementazione integrale |

Le evidenze supportano la revisione della consegna; non sostituiscono
l'accettazione esplicita dell'utente. DA-10 privacy, DA-11 benchmark, regole
delle durate di assenza e rimozione dell'Original Estimate restano aperti.
WBS e costi non sono approvati da questa consegna. Nessuna prova prestazionale
e stata avviata e nessun dato produttivo e stato usato.
