# ShellyLanMan — Decisions

> Status: **Phases 0–10 done, v0.2.0 released (2026-09-28); MCP server added after it (§18).** Sections 1–7 hold the
> Phase 0 analysis and proposals; where §8 or a later section differs, the later decision wins.
> Related: [`ARCHITECTURE.md`](ARCHITECTURE.md), [`FEATURE_PARITY.md`](FEATURE_PARITY.md).

---

## 1. Technology

### 1.1 What the backend has to do

Poll 10–200 devices concurrently with per-device pacing; HTTP client with Basic and SHA-256 digest
auth; WebSocket client (to devices) and server (to browsers); mDNS browsing on the host's interfaces;
ZIP read/write (`.sbk` backups); JSON everywhere; AES-GCM for secrets; serve a static SPA; run 24/7 in a
small container on amd64, arm64 and ideally armv7 (Raspberry Pi class).

### 1.2 Comparison

Figures are **estimates** from typical deployments of each stack, not measurements of this app; they
are there to show the order of magnitude.

| Criterion | **Go** (stdlib `net/http`) | **Java** Javalin (+ jlink JRE) | Java Spring Boot | **Node.js/TS** (Fastify) | **Python** (FastAPI/uvicorn) |
|---|---|---|---|---|---|
| Simplicity | High: one binary, stdlib covers HTTP/JSON/ZIP/crypto | Medium: small framework, but JVM tuning and packaging | Low: large framework, lots of convention | Medium: simple, but tooling layers (tsc, bundler, runtime) | High for code; packaging/async model add some friction |
| Community size | Large | Very large | Very large | Very large | Very large |
| Maintainability (long run) | High: strong compatibility promise, few deps, `gofmt` | High | Medium: frequent major upgrades | Medium: npm dependency churn | Medium: dependency churn, typing optional |
| Image size | ~25–30 MB | ~90–130 MB | ~180–280 MB | ~60–90 MB | ~70–120 MB |
| Idle memory | ~15–40 MB | ~80–200 MB | ~200–400 MB | ~50–100 MB | ~50–100 MB |
| Startup | < 1 s | 1–3 s | 3–10 s | < 1 s | 1–2 s |
| Multi-arch incl. armv7 | Excellent (cross-compile from one builder, static binary) | Good (arm32 JREs exist, fewer vendors) | Same as Java | Good (official armv7 images) | Good |
| HTTP client/server | stdlib, excellent | Jetty/Javalin, excellent | excellent | excellent | good (httpx/aiohttp) |
| WebSocket | `coder/websocket` (ISC, small) | Jetty (as original) | built in | `ws` | built in (Starlette) |
| mDNS/multicast | ⚠️ libraries exist (hashicorp/mdns, brutella/dnssd, grandcat/zeroconf); none as proven as JmDNS/python-zeroconf — **the weak spot** | JmDNS (what the original uses) | JmDNS | `multicast-dns` / `bonjour-service`, adequate | **python-zeroconf** (used by Home Assistant), excellent |
| Concurrency for polling | Excellent (goroutines, contexts, timeouts) | Excellent (virtual threads on 21+) | Excellent | Good (async I/O, single thread) | Good (asyncio), CPU-bound parts weaker |
| Testability | Excellent (`httptest`, table tests, race detector, one command) | Excellent (JUnit) | Excellent | Good | Excellent (pytest) |
| Readability for newcomers | High, deliberately plain language | High | Medium (annotations/magic) | High | High |
| Fit for small self-hosted app | Excellent | Good | Poor (heavy) | Good | Good |
| Ease of community contribution | Good; Go common in self-hosting/infra | Good; **original author's language** | Good | Very good | Very good |
| Reuse of original's logic | Translation (still derivative) | **Highest**: model and restore code could be ported almost 1:1 after removing Swing couplings (e.g. `DevicesFactory` opens a Swing dialog) | High | Translation | Translation; **aioshelly** (Apache-2.0, HA's Shelly library) could replace much protocol code — but then behaviour follows HA, not ShellyScanner |
| Consistency with MikroDash (the quality reference) | Same stack (Go + TS), same patterns and tooling | Different | Different | TS shared, backend different | Different |

### 1.3 Recommendation: Go backend + TypeScript frontend

Weighting per the brief: maintainability and footprint first, community second, closeness to the
original's language third.

- **Footprint**: Go wins clearly (≈4× smaller image and ≈3–5× less memory than a lean JVM), which
  matters for a 24/7 container on a Pi next to other services.
- **Maintainability**: one static binary, stdlib for almost everything, ~4–6 direct dependencies, and a
  language whose code from ten years ago still compiles. Easy for "me, Claude and a community".
- **Community**: Go is large and is the lingua franca of self-hosted infrastructure; not the largest
  of the five, but no weakness.
- **Closeness to the original**: Java would let the original author read and contribute more easily, and
  would allow the closest port. The cost — heavier image and runtime, JVM packaging — is real but not
  prohibitive; **if the author's direct participation is a priority for you, Javalin + jlink is the
  credible alternative.** Otherwise the original gets full credit as the functional and code reference
  (see §3).
- **The one weak spot, mDNS**, is contained: it is one package behind an interface. Phase 2 starts with a
  spike comparing `hashicorp/mdns` and `brutella/dnssd` against real devices; if neither is solid, a
  small browse-only implementation on `golang.org/x/net/dns/dnsmessage` (~300 lines, tested with
  recorded packets) is the fallback. Only browsing/resolving `_http._tcp` is needed, not advertising.

### 1.4 Frontend

- **TypeScript, no framework**, the way MikroDash does it: a small set of own DOM helpers and components
  (table, modal, tabs, toast, confirm), one module per page. Bundled with esbuild. Runtime deps only
  where they clearly pay for themselves:
  - **Chart.js** (MIT) for charts — also what MikroDash uses.
  - **CodeMirror 6** (MIT) for the script editor, loaded only on the Scripts panel; it gives the
    original IDE's features (auto-indent, bracket matching/closing, block comments, find/replace, dark
    mode, completion) without writing an editor.
  - QR codes are rendered **server-side** (Go, `skip2/go-qrcode`, MIT) so the API/MCP can use them too.
- Alternative worth naming: **Preact + htm** (MIT, ~5 KB) would reduce boilerplate in the ~20 dialogs
  and forms. I lean towards plain TS for consistency with MikroDash and zero framework churn, and would
  revisit only if the dialog code gets repetitive (question Q2).
- Build: in the Dockerfile only (Node stage for `tsc --noEmit` + esbuild, or esbuild's Go API as
  MikroDash does). The host needs only Docker.

### 1.5 Proposed dependencies

| Dependency | Why | Licence |
|---|---|---|
| Go stdlib | HTTP, JSON, ZIP, AES-GCM, templates, embed | BSD-3-Clause |
| `github.com/coder/websocket` | WebSocket server (browsers) and client (device logs, FW progress) | ISC |
| mDNS library (to be chosen in Phase 2) | discovery | MIT (both candidates) |
| `golang.org/x/crypto` | argon2id/scrypt for the optional UI password | BSD-3-Clause |
| `github.com/skip2/go-qrcode` | QR code for the firmware feature | MIT |
| TypeScript, esbuild (build only) | frontend build | Apache-2.0, MIT |
| Chart.js | charts | MIT |
| CodeMirror 6 | script editor | MIT |
| Fonts (vendored subset, no CDN) | UI font(s), mono font | SIL OFL 1.1 |
| Playwright (CI only, optional) | browser smoke tests | Apache-2.0 |

No database: the state is small and file-shaped (settings, archive, backups). SQLite only if a later
feature needs structured history (see Q7).

---

## 2. UI: ShellyScanner functions in MikroDash's visual language

### 2.1 What I plan to reuse from MikroDash (MIT, attributed in `THIRD_PARTY_NOTICES.md`)

- **Design tokens and palettes** from `web/public/app.css`: the CSS custom properties
  (`--bg-deep`, `--bg-card`, `--border`, `--accent-*`, `--text-main/muted`, `--nav-*`) and the named
  palettes with dark/light variants (default, nord, catppuccin, dracula, tokyo, gruvbox, rosé pine,
  one dark, solarized, everforest, kanagawa, monokai, material, palenight, github).
- **Appearance layer** (`web/src/appearance.ts` + its tables): palette, theme, contrast, text and
  background brightness, font and font size, per browser in `localStorage`, applied before first paint.
- **Component styles/patterns**: collapsible sidebar (icon rail ↔ labelled), top bar, card with title +
  count badge (`.card-badge`), summary cards, data tables with sort indicators, row hover, focus ring
  (`:focus-visible`), status pills, confirmation modal, loading/empty/error/stale states, WebSocket
  reconnect behaviour.
- **Engineering practice**: `CLAUDE.md` structure, one verify command, `CHANGELOG.md`, `SECURITY.md`,
  `THIRD_PARTY_NOTICES.md` discipline (licence before asset), `/healthz`, GHCR publishing on version tags
  only, multi-arch buildx with the Go toolchain pinned to the build platform.
- **Not reused**: MikroDash's application code (RouterOS-specific), Tabler CSS (not needed for our
  smaller surface), geo data, AI features.

### 2.2 Mapping

| ShellyScanner element | MikroDash-style web equivalent |
|---|---|
| Main window with toolbar, table, status bar | **App shell**: sidebar (Devices · Checklist · Charts · Firmware · Deferred · Settings · About), top bar (scan state, Rescan, Refresh, deferred badge) |
| Status line "N devices listed – M selected" | **Summary cards** above the table: total, online, offline, not logged, reboot required, updates available, stored (ghost) — counts only; plus "N listed / M selected" in the table card header |
| Devices table (17 columns, sort, filter, column chooser, default/detailed view) | **Table page** "Devices" in a card: sticky header, sortable columns, search box + column selector (All/Type/Device/Name/Keyword), column menu, view-mode toggle, same column names |
| Status icons (online, offline, login, updating, error, ghost, reboot-required) | **Status pills**: green online, red offline, amber not logged, blue pulsing reading, red outline error, grey stored, online + ↻ marker for reboot required |
| Cloud/MQTT "En/Con" columns | Two small badges (enabled / connected) |
| Command column (relays, rollers, lights, thermostat, inputs) | Inline controls in the cell: toggle switches, ▲ ■ ▼ + position slider, brightness slider + colour swatch opening a **light popover**, thermostat stepper |
| Toolbar actions acting on the selection | **Page toolbar** above the table (enabled per selection exactly like `MainView.rowsSelectionManager`): Info, Logs, Scheduler, Charts, Checklist, Web UI, Backup, Restore, Devices conf., Scripts, Reboot, Notes; right side: View mode, Export CSV, Print |
| Context menu (device / ghost) | Row **⋯ menu**: Info, Web UI, Devices conf., Backup, Restore, Notes, Reload/Login; ghosts: Reload, Notes, Remove from archive |
| Selection helpers | "Select ▾" menu (all, online, reboot required, Gen1, Gen2+, Wi-Fi, BLU, stored) |
| Device info dialog (tabs of JSON) | **Right-side detail panel** (or modal on mobile) with tabs per info request, collapsible JSON viewer, copy button, auto refresh |
| Logs dialogs | Detail-panel tab "Logs": snapshot (G1) or live stream with pause/clear/copy (G2+) |
| Devices conf. dialog (FW, Wi-Fi 1/2, login, MQTT, Others) | **Large modal with tabs**, same tab names and fields; result list with coloured per-device outcome |
| Restore flow (questions, password prompts, warnings, reboot offer) | **Restore wizard modal**: file (stored/uploaded) → checks & warnings → passwords/script choices → run → results + optional reboot |
| Checklist window | **Checklist page**: table with ✓/✗/number cells, same columns, row actions toolbar, filter |
| Charts window | **Charts page**: chart card + controls (type, range, series, pause, markers, export) |
| FW update panel | **Firmware page** (all devices) and the FW tab in Devices conf. (selection), with progress cells and the QR button |
| Deferred actions dialog + status-bar button | **Deferred page** (table: time, device, action, status, message, cancel) + sidebar/top-bar badge with waiting count and success/fail colour |
| Scripts & KVS dialog, script IDE | **Full-height modal** with Scripts / KVS tabs; script editor (CodeMirror) with run/stop, save, upload/download |
| Scheduler dialogs | Modal with rule list + cron editor (G2+), profile/rule editor (Wall Display), TRV rules |
| Notes editor | Small modal (note + keyword) |
| Application settings dialog | **Settings page** with tabs: General, Network, Archive, Script editor, Appearance (MikroDash), Security (optional password) |
| About dialog | **About page**: version, credits to usnasoft/ShellyScanner with link, MikroDash credit, licences, trademark and independence notice |
| Confirm dialogs (reboot, delete notes, etc.) | MikroDash confirmation modal; destructive actions use a red primary button with the action's name |

---

## 3. Licensing analysis and attribution plan

*Technical documentation, not legal advice.*

### 3.1 Licences found (checked in the repositories, not assumed)

| Project | Licence evidence | Notes |
|---|---|---|
| ShellyScanner | `COPYING` = GNU GPL v3 text; About text: "Shelly Scanner is distributed under GNU General Public License v3.0"; author Antonio Flaccomio (usnasoft) | Source files carry **no per-file copyright headers**; attribution therefore goes in README, `NOTICE`/`THIRD_PARTY_NOTICES.md`, About page, and headers of our files that are ported |
| usnalib2 | `COPYING` = GNU GPL v3 text | We do not need it (Swing framework + utilities). If any utility is ported (e.g. `IPv4Comparator`), it is treated like ShellyScanner code |
| MikroDash | `LICENSE` = MIT, "Copyright (c) 2026 MikroDash" | MIT is compatible with GPL-3.0; keep its notice with the reused CSS/TS |
| MikroDash fonts | each font under SIL OFL 1.1 (per its `THIRD_PARTY_NOTICES.md`) | If vendored, ship the OFL text |

The new project: **GPL-3.0-or-later** (decided, Q19). ShellyScanner's text is the plain GPL v3 without
an "or later" statement; ported code stays under its original terms, which GPL-3.0-or-later is
compatible with. Every dependency's licence goes into
`THIRD_PARTY_NOTICES.md` before it is added (MikroDash's rule), and CI checks the Go module list.

### 3.2 Classification per component

| Category | Meaning | Components (planned) |
|---|---|---|
| 1. Copied | ShellyScanner code copied verbatim | **None planned.** Different language; nothing is copied. Label strings for terminology are reused as short phrases/UI terms (e.g. "Devices conf.", "Restricted login") — treated as category 2 for attribution |
| 2. Translated / ported (derivative work) | Logic taken from the Java code and re-expressed in Go/TS | Model registry (IDs, type names, per-model parsing and quirks); FW version regex; restore order and per-model restore logic; backup ZIP layout; checklist semantics; deferred-task model; discovery follow-ups (range extender, BLU) |
| 3. Clean re-implementation from functional analysis | Behaviour reproduced from the Shelly API docs and observed behaviour, without following the Java code's structure | Protocol clients (Gen1 REST, Gen2+ RPC, digest auth per Shelly's published spec), poller, mDNS, WebSocket hub |
| 4. Entirely new | No counterpart in the original | Web UI, HTTP API, `/data` store and encryption, auth, Docker/CI, simulator, firmware index/cache/QR and server-side version comparison, chart ring buffer, i18n (EN/NL), future MCP/HA adapters |

Because ShellyLanMan is itself GPL-3.0, category 2 is fully permitted; the classification exists for
**honest attribution** and so the original author can see what came from where. Ported Go files get a
header like:

```go
// Portions derived from ShellyScanner (https://github.com/usnasoft/shellyscanner),
// Copyright (C) Antonio Flaccomio / usnasoft, licensed under GPL-3.0.
```

A `docs/PROVENANCE.md` table (package → category → Java source) is kept up to date from Phase 1.

### 3.3 Attribution and trademark

- README "Credits" section and About page: "Based on ShellyScanner by usnasoft (Antonio Flaccomio)",
  link to the repository and https://www.usna.it/shellyscanner/.
- README and About: "ShellyLanMan is an independent project. It is not ShellyScanner, and it is not
  affiliated with or endorsed by Shelly Group (formerly Allterco Robotics). Shelly® is a trademark of its
  owner." (exact owner name to be verified before release).
- MikroDash credited in `THIRD_PARTY_NOTICES.md` and the About page for design tokens/appearance code.
- Risk noted in §7: the project name itself contains the "Shelly" mark.

---

## 4. Firmware: how it works today, and the QR feature

### 4.1 How ShellyScanner does it (verified in code)

- **The device does all of it.** ShellyScanner only asks the device and tells it to update:
  - Gen1: `GET /ota/check` (device queries Shelly cloud), then `GET /ota` → `old_version`, `has_update`,
    `new_version`, `beta_version`, `status` (`updating`). Update: `/ota?update=true` or `/ota?beta=true`.
  - Gen2+: `Shelly.CheckForUpdate` → `{stable:{version,build_id}, beta:{…}}` plus `Shelly.GetDeviceInfo`
    for the current `ver`/`fw_id`. Update: `Shelly.Update {"stage":"stable"|"beta"}`. Progress over the
    device WebSocket (`ota_progress` %, `ota_success`, `scheduled_restart`).
  - BLU TRV: via the gateway, `BluTrv.CheckForUpdates` / `BluTrv.UpdateFirmware` (no stage, no URL).
  - Offline/battery devices: the update is queued as a deferred task; stored JSON supplies the
    current version.
- ShellyScanner **never downloads firmware** and never serves it.

### 4.2 Official sources (checked 2026-09-26)

| Source | Status | Content |
|---|---|---|
| Device-side APIs (`/ota`, `Shelly.CheckForUpdate`, `Shelly.Update`) | **Documented** (Gen2+ docs: `Shelly.Update` takes **either** `stage` **or** `url`) | The supported path |
| `https://api.shelly.cloud/files/firmware` | Public, **undocumented** | JSON map Gen1 `type` → `{url, version, beta_url?, beta_ver?}`; file URLs are **plain HTTP** (`http://firmware.shelly.cloud/gen1/<TYPE>.zip`) |
| `https://updates.shelly.cloud/update/<app>` | Public, **undocumented** | JSON `{stable:{version, build_id, url}, beta?, name, desc, alt:{<app variant>:{…}}}`; `url` on `https://fwcdn.shelly.cloud/gen2-ntest/<app>/<64-hex>` (the 64-hex path looks like a SHA-256 of the file — to verify). `alt` lists alternative firmware (e.g. Zigbee `S1PMG4ZB` next to Matter `S1PMG4`) |

Reliability: the two indexes are what Shelly's own tooling uses, but they are not a documented public
API and can change without notice. The feature must fail soft (clear message, no effect on the rest).

Mapping firmware ↔ device: Gen1 by `type` (`SHSW-1`), Gen2+ by **`app`** from `/shelly` — including for
Gen4, which ShellyScanner identifies by `model` but whose firmware is keyed by `app`. A device running an
alternative firmware (Zigbee vs Matter) reports its own `app`, and we use exactly that; no cross-variant
flashing.

### 4.3 Risks

- **Wrong image → bricked device.** Only ever map from the device's own reported `type`/`app`; no manual
  file picking in the first version.
- **Integrity.** Gen1 files come over HTTP: fetch the index over HTTPS and prefer an HTTPS file URL where
  the host serves one; verify size; for Gen2+ verify the SHA-256 against the URL hash if that holds.
  Whether devices verify signatures themselves is **unknown** (to research; do not rely on it).
- **Compatibility.** Some old Gen1 firmware may require intermediate versions; Gen2+ `Shelly.Update {url}`
  with a plain-HTTP LAN URL must be verified on hardware per generation.
- **Exposure.** The download endpoint must be reachable **without a UI session** (a phone or a device
  fetches it), so it uses short-lived signed URLs and serves only cached official files.
- **Licence of firmware files.** They are Shelly's. We download on the user's behalf for their own
  device and cache locally; nothing is bundled in the image or redistributed.

### 4.4 Design (decided scope: QR/download + server-side version comparison, stable only)

The use case (from Wim's existing setup, §4.5): devices whose internet OTA fails, typically because of
unstable Wi-Fi, are updated **locally through the device's own temporary access point**. The phone
first needs the right firmware file; the QR code gets it there in one scan.

1. The Firmware page stays exactly as the original (device-driven check, update to stable/beta,
   progress, deferral).
2. **Server-side version comparison (a).** The server reads the Shelly index for each device's
   `type`/`app` and shows "latest stable (Shelly index)" next to the device's own check. This fills the
   gap for devices that cannot run `Shelly.CheckForUpdate`/`/ota/check` themselves. Index results are
   cached (e.g. 6 h) and only fetched while the feature is used.
3. For a device where the index has a newer **stable** version, a **"Local download" (⚡)** action opens
   a modal with a **QR code**, the link as copyable text, the **device name, model and target version**
   (as a badge, so it can be compared with the device's own update page).
4. The link points **to ShellyLanMan**: `http://<server>/fw/<token>/<original-file-name>`. On first
   request the server downloads the file to `/data/firmware/`, verifies it and serves it; later requests
   come from the cache (bounded: latest stable per `type`/`app`, oldest evicted). The phone therefore
   needs the LAN, not the internet, at download time, and the file is guaranteed to be the one the server
   resolved.
5. Sources:
   - **Gen2+**: `https://updates.shelly.cloud/update/<app>` → use **`stable.url`** and
     **`stable.version` only** — never `alt.*`, never the JSON page itself. Request with the real host
     name (a proxy that forwarded a different `Host` header got a test channel with version 1.7.5 back).
   - **Gen1**: official index `https://api.shelly.cloud/files/firmware` → `data.<TYPE>.url/version`
     first; **fallback** to the community archive `http://archive.shelly-tools.de/archive.php?type=<TYPE>`
     (list of versions, sorted **alphabetically** → sort as versions, take the highest stable) and
     `http://archive.shelly-tools.de/version/<version>/<TYPE>.zip`. The UI shows which source was used.
   - **BLU TRV**: not supported (updated only through its gateway).
6. `<server>` comes from a "base URL for phones" setting, defaulting to the address the browser used;
   the modal warns if that is `localhost` or not reachable from the LAN.
7. **Not in scope (b)**: telling a device to update from our URL (`Shelly.Update {url}` / `/ota?url=`).
   Can be proposed later as a separate feature.

### 4.5 Reference: Wim's current `⚡FW` menu (from memory, 25 Sept 2026)

Wim already has a hand-made version of this on `shelly.wimmme.net/menu.html` (static site on
dockerhostvm:8998): per device a ⚡ link opening `qr.html?data=<firmware-url>&name=&model=&version=`,
rendered client-side with qrcodejs; for Gen2+ the page fetches the index live through a HAProxy proxy
(`fwproxy.wimmme.net`, needed for CORS and to fix the `Host` header); Gen1 links are static, built from
shelly-tools archive versions (v1.14.0 for all six Gen1 types in the house on 25 Sept). Lessons carried
over: point at `stable.url`, not the index page and not `alt`; version-sort Gen1 archive lists; show the
version badge; a server-side fetch avoids the CORS and `Host` issues entirely. Observation: app `Plus1`
is still offered `1.7.5` as stable by Shelly's index (possibly a renamed app ID in the 2.0 line — to
investigate in Phase 7). ShellyLanMan replaces this menu once the feature is done.

---

## 5. Test strategy

- **One command, locally and in CI**: `make verify` (or `tools/verify.sh`) runs everything **inside
  Docker** (`docker build --target test .`), so the host needs only Docker: `gofmt` check, `go vet`,
  `go test -race ./...`, `tsc --noEmit`, frontend unit tests, smoke tests. CI runs the same target and
  fails on any failure. New tests are discovered automatically (Go `_test.go`, `web/test/*.test.ts`).
- **Fixtures** in `testdata/`: `gen1/<TYPE>/`, `gen2/<app>/`, `gen3/<app>/`, `gen4/<model>/`,
  `blu/<model>/`, each holding the recorded responses for every call in `FEATURE_PARITY.md` §3 that the
  model supports (`shelly.json`, `settings.json`, `status.json`, `Shelly.GetConfig.json`, …), plus
  sample `.sbk` backups. A small `cmd/record` tool reads a real device and writes a
  fixture set with **MAC, IP, SSID, names, cloud IDs, keys and passwords scrubbed**; CI rejects fixtures
  that match credential/MAC patterns (the repo is public).
- **Simulator** `cmd/shellysim`: fake Gen1/Gen2+/BLU-gateway devices driven by fixtures, stateful for
  writes (relay/cover/light state, config, scripts, KVS, schedules, webhooks), with Basic and digest
  auth, `/debug/log` and RPC WebSocket (including `ota_progress` events), multiple devices on multiple
  ports (range extender), "sleeping" battery devices (going offline and back), slow and erroring
  devices, and **mDNS announcement** when run with host networking. It backs integration tests and
  doubles as a demo mode.
- **Unit tests**: parsers per model (fixture in → model out), version regex (with the examples from
  `FirmwareManager`), digest auth (vectors), restore ordering (recorded call sequence vs expected),
  backup ZIP layout, backup retention, settings
  encryption round-trip.
- **Integration tests**: HTTP API and WebSocket against the simulator (discovery → poll → control →
  config → backup/restore → firmware flow → deferred tasks).
- **Frontend smoke tests**: the page loads, the device table fills from the simulator, a toggle round-
  trips, a confirm dialog blocks a reboot. Playwright in CI (dev-only dependency).
- **Real hardware**: for every phase that touches devices, a short checklist for you (exact commands,
  what to look for), results recorded in `docs/hardware-tests.md`. CI never touches real devices.
- **Parity gate**: no row in `FEATURE_PARITY.md` gets ✅ without its tests.

---

## 6. Phased plan

| Phase | Deliverable | Exit criteria |
|---|---|---|
| 0 | This analysis + open questions | Your answers and approval |
| 1 Skeleton | Repo layout, Go server with `/healthz`, themed empty SPA (shell, sidebar, appearance), WebSocket hub, `/data` store with key generation and encrypted settings, first-run page, Dockerfile (multi-arch), compose file, test target, simulator stub, CI (test on PR; publish on tag), `CLAUDE.md`, README Quick Start, CHANGELOG, SECURITY, THIRD_PARTY_NOTICES, LICENSE | `make verify` green in CI; image runs with only a `/data` volume |
| 2 Discovery | mDNS spike + discovery, IP scan, offline mode, identification + registry, range extender, BLU via gateways, poller, statuses, archive, interface picker, per-device credentials + global default, login flow, polling modes (browser connected / presence) | Simulator e2e; hardware check with your devices |
| 3 Read-only info | Devices table with all columns, filters, sort, column chooser, views, device info panel, logs, meters, °C/°F, uptime formats | Fixture-based parsers for every owned model; hardware check |
| 4 Controls | Command column for every module kind, reboot | Simulator + hardware |
| 5 Configuration | Devices conf. (Wi-Fi, login, MQTT, others), checklist, deferred tasks | Simulator + careful hardware test on a spare device |
| 6 Backup/restore | `.sbk` backup/restore (single, multi), restore wizard, deferred backup/restore | Round-trip against simulator; retention setting; hardware (Grondwaterpomp) |
| 7 Firmware + QR | FW check/update/progress/deferred, then the QR/local download | Hardware (one device per generation) |
| 8 Advanced | Scripts + IDE, KVS, schedulers, charts (server ring buffer), export CSV/print, notes | Simulator + hardware |
| 9 Parity review | Walk `FEATURE_PARITY.md` against ShellyScanner side by side | Every row ✅ or an agreed ⚠️ |
| 10 Release | Production multi-arch image on GHCR on version tags, upgrade docs | Tagged release |

---

## 7. Risks and unknowns

| # | Risk / unknown | Impact | Mitigation |
|---|---|---|---|
| R1 | Go mDNS libraries are less proven than JmDNS / python-zeroconf | Discovery gaps | Phase 2 spike on real devices; fallback minimal implementation; IP scan always available |
| R2 | Bridge networking silently breaks mDNS | "No devices found" support issues | Host networking default; detection + banner |
| R3 | Polling every 2 s **24/7** (the original only polls while its window is open) loads devices, Wi-Fi and battery gateways far more than the desktop app ever did | Device instability, especially Gen1 | Decided (Q8): full rate only while a browser is connected, slow presence check otherwise |
| R4 | Generalising ~76 Gen2+ Java classes into a registry loses a per-model quirk | Wrong values/restores for some model | Map every Java class explicitly; fixtures per model; parity review |
| R5 | Restore is complex and model-specific (add-ons, profiles, dynamic components, BTHome) | Misconfigured devices | Replicate order exactly; call-sequence tests vs simulator; confirmation + spare-device hardware tests |
| R6 | Undocumented firmware indexes change | QR feature breaks | Fail soft; isolate in `internal/firmware` |
| R7 | Gen2+ acceptance of `Shelly.Update {url}` over plain HTTP, and device-side signature checks, are unverified | Local update path may not work | Hardware test before committing to (b) in §4.4 |
| R8 | Fixtures leak personal data into a public repo | Privacy | Scrubbing recorder + CI pattern check |
| R9 | I cannot test models you don't own | Untested parsers | Ask community for fixture contributions via `cmd/record`; mark "untested on hardware" |
| R10 | The project name contains the "Shelly" trademark | Name change later | Your call (Q20); keep name out of logos/branding lookalikes; clear disclaimer |
| R11 | Several people using the UI at once (the original is single-user) | Conflicting writes (notes, config) | Last-write-wins, documented; per-device operation lock while a write runs |
| R12 | Device passwords at rest with the key in the same volume | Limited protection | Documented honestly in `SECURITY.md`; optional UI password; never expose secrets over the API |
| R13 | TLS to Shelly's cloud from inside the image (CA roots) | Firmware index fetch fails | `ca-certificates` in the image; tested in CI with a network-free fallback |
| R14 | Original's behaviour I have not yet traced in full (per-model restores, scheduler hints, IDE autocomplete, EM data pages) | Parity gaps discovered late | Each phase starts with a focused read of the relevant Java classes, recorded in `FEATURE_PARITY.md` |

---

## 8. Decisions taken (answers of 2026-09-26)

Answered interactively by Wim. These override any proposal above that says otherwise.

| # | Question | Decision |
|---|---|---|
| Q1 | Backend technology | **Go + TypeScript** |
| Q2 | Frontend library | **Plain TypeScript**, no framework (as MikroDash) |
| Q3 | Host and architectures | **Linux + Docker Engine**; images for **amd64 and arm64** (no armv7). Target host: dockerhostvm (192.168.0.12, x86_64), next to the current `shellyscanner` container (bridge, port 8404) |
| Q4 | Networking default | **Host networking** in the compose file; bridge + IP scan documented as alternative |
| Q5 | Default port | **3082** (checked free on the target host) |
| Q6 | Repository / image / branch | `github.com/wimmme/shellylanman`, `ghcr.io/wimmme/shellylanman`, default branch **`main`** (rename the empty `master` before the first commit) |
| Q7 | Charts | **Server-side ring buffer** (in memory) so charts open with history — new behaviour, recorded as ⚠️ in `FEATURE_PARITY.md` G5. Retention/resolution to be proposed in Phase 8; note that sampling is slower while no browser is connected (Q8) |
| Q8 | Polling 24/7 | **Configured rate only while at least one browser is connected**; otherwise a slow presence check (proposal: 60 s) that keeps online status and deferred tasks working |
| Q9 | Device credentials | **Per device, with a global default**; stored encrypted in `/data` |
| Q10 | Deferred tasks | **Persisted** in `/data/deferred.json` (secrets encrypted) |
| Q11 | Migration from ShellyScanner | **No import** of `.arc` or `~/.shellyScanner`. `.sbk` byte-compatibility is **not required**; we keep the same ZIP layout anyway where it costs nothing, but may diverge |
| Q12 | Backup retention | **Configurable number of backups per device, default 10** (0 = unlimited); older ones deleted automatically |
| Q13 | Local mDNS scan | **Interface picker**: "full" (all interfaces) or one chosen interface |
| Q14 | Command line | **None.** The HTTP API covers backup/restore/list; no CLI subcommands. `-graphs` → API only |
| Q15 | Deviations D18, D3, T4, T17, L7, A5 | **All accepted** |
| Q16 | Details from "the other project" | Found in memory: Wim's `⚡FW` QR menu on `shelly.wimmme.net` (25 Sept 2026) — see §4.5 |
| Q17 | QR scope | QR/download **plus (a) server-side version comparison** with the Shelly index (for devices that cannot check themselves). **Not (b)** "update from ShellyLanMan". **Stable only** |
| Q18 | Own update check | **GitHub releases of ShellyLanMan, opt-in** (off by default) |
| Q19 | Licence | **GPL-3.0-or-later** |
| Q20 | Name / trademark | **Keep "ShellyLanMan"**, with a clear disclaimer; no Shelly logo or look-alike branding |
| Q21 | UI languages | **English + Dutch** from the start (string catalogue per language) |
| Q22 | Help | **Own short in-app help**; usna.it linked from the About page |
| Q23 | Contact original author | **Not needed.** Observations O1–O10 stay recorded as open points; handled per phase by analysing the code and testing on hardware |
| Q24 | Test device | **Grondwaterpomp** may be used for configuration/restore/firmware tests (from memory: not yet physically installed; model to be read during Phase 2). Other devices: read-only unless Wim says otherwise. Device inventory will come from Phase 2 discovery |
| Q25 | UI authentication | **One optional admin password**, off by default with a warning |

Future MCP note: the existing `shelly-mcp` (dockerhostvm:8933) currently gets its device list from
ShellyScanner's `menu.html`; ShellyLanMan's API is the natural future source for it (and for an
MCP server of our own, §2.8 of `ARCHITECTURE.md`).

## 9. Decisions taken during Phase 2 (2026-09-26)

Technical choices made while building discovery, within the scope agreed above.

| # | Decision | Why |
|---|---|---|
| P2-1 | **mDNS: own browse-only implementation** on `golang.org/x/net` (dnsmessage + ipv4), not a third-party mDNS library | Settles risk R1: it only has to browse `_http._tcp` and resolve SRV/A; ~300 lines, unit-tested with constructed packets, verified on the real network (43 instances, all 25 Shellies found and identified within 25 s). Shares UDP 5353 with the host's responder via SO_REUSEADDR/SO_REUSEPORT (`golang.org/x/sys`). |
| P2-2 | "Full mDNS scan" **skips container/VM bridge interfaces** (`docker*`, `br-*`, `veth*`, `virbr*`, `cni*`, `flannel*`, `podman*`, `vnet*`) | With host networking a Docker host has dozens of bridges (44 on dockerhostvm); no Shelly is behind them. They can still be picked in "Local mDNS scan". |
| P2-3 | **Scan-setting changes apply at once** (rescan) instead of "at next start" | ShellyScanner needs a restart because of JmDNS; restarting a server container is worse UX. Errors retry (30 s) and archive auto reload (45 s) are scheduled per (re)scan. |
| P2-4 | IDs: the MAC (upper case, no separators); unmanaged hosts without a MAC in their name get `addr:<ip:port>` | ShellyScanner uses an empty MAC there, which would merge unrelated devices. |
| P2-5 | Gen2+ reads use `GET /rpc/<Method>` with HTTP Digest (SHA-256) | Documented Shelly transport; one mechanism for all reads. Writes (Phase 4+) will use the same connection. |
| P2-6 | Devices are refreshed with `/status`+`/settings` (Gen1) or `Shelly.GetStatus`+`Shelly.GetConfig` (Gen2+) exactly like ShellyScanner, and the raw answers are kept for Phase 3 | The device table's remaining columns (Phase 3) parse the same payloads. |

## 10. Decisions taken during Phase 3 (2026-09-26)

| # | Decision | Why |
|---|---|---|
| P3-1 | **Per-model parsing as a table in `internal/parse`**, ported class by class: Gen2+ grouped in ~20 families (relay, dimmer, 2PM profiles, EM tri/mono, RGBW profiles, H&T, …), Gen1 one function per type, add-ons and BLU sensors separate | Faithful to each ShellyScanner class (meter types, order, labels, temperature source) without 100 files; every model owned by Wim is tested against its recorded fixture |
| P3-2 | Display preferences of ShellyScanner's General tab (uptime format, temperature unit, double-click action, default filter column) and the column layout are **per browser** | They are view preferences; several people may use one server |
| P3-3 | The **Command column is read-only** in Phase 3 (state text per module); controls come in Phase 4 | Read before write |
| P3-4 | Sensor Add-on peripherals are read with `SensorAddon.GetPeripherals` at every configuration refresh when an add-on is fitted (and always for the Plus UNI, whose add-on is integrated) | Same calls as ShellyScanner; one extra request per configuration refresh |
| P3-5 | Device info lists the generation's standard info requests; model-specific extras of a few classes (e.g. Matter, XMOD, EM data, KNX) are not listed yet | Those classes are not in this installation; added when their features are ported (FEATURE_PARITY I1 🔨) |
| P3-6 | Live logs are relayed by the server (`/ws/log/{id}`); "On/Off" connects/disconnects without writing to the device; enabling the websocket debug log itself is a configuration change (Phase 5, Checklist) | Read-only phase |

## 11. Decisions taken during Phase 4 (2026-09-26)

| # | Decision | Why |
|---|---|---|
| P4-1 | Each module carries a **`key`** (the component the command goes to: `switch:0`, `relay/0`, `cover:1`, `xt1:202:202:C`, …) and each device a **`layout`**: the array type the Java model returns from `getModules()` (`relay`, `roller`, `rgbcct`, `rgbw`, `rgb`, `thermostat`, `trvg1`, `cb`, `mixed`) | `DevicesCommandCellEditor` chooses its panels by that array type; carrying it keeps the web cell identical per model without re-deriving Java's class hierarchy in the browser |
| P4-2 | One endpoint `POST /api/v1/devices/{id}/command {key, action, value, rgb, white, event, confirm}`; the **service maps (kind, key, action) to the exact Shelly call** of the Java module: GET `/rpc/<Method>?…` where ShellyScanner uses `getJSON`, POST `/rpc` with the JSON-RPC `auth` object where it uses `postCommand`, Gen1 REST GETs | Same requests on the wire as the original; MCP/HA can use the same service later |
| P4-3 | After a successful command the device **status is read once at once** | The Java modules update their state from the command's answer (or assume it); one status read gives the same result for every module kind without per-kind answer parsing |
| P4-4 | **Reboot** (`POST /api/v1/devices/reboot {ids, confirm:true}`): per device refresh pauses, status "reading", reboot sent, 3 s pause, then an immediate refresh | `Devices.reboot`; the immediate refresh replaces "wait for the next tick" so the row does not stay on "reading" up to 60 s when no browser is connected |
| P4-5 | Input event buttons: the **server** GETs the URLs configured on the device (Gen1 action URLs; Gen2+ and BLU webhooks with `http://127.0.0.1`/`localhost` rewritten to the device or gateway), 10 s timeout, http/https only; the URLs never go to the browser | O5: the original's behaviour, kept; URLs come only from the device and run only on an explicit click |
| P4-6 | The circuit breaker toggle needs `confirm:true` in the API as well as the dialog in the UI; a locked breaker (`safety`) cannot be toggled | Same confirmation as ShellyScanner, enforced server-side too |
| P4-7 | The table does not redraw while a slider in a Command cell or the lights editor is being dragged; it catches up on release | Device updates arrive every 2 s; redrawing would drop the slider under the pointer |
| P4-8 | Where the original sends a request that looks wrong we send the corrected one and list it for Wim: Gen1 bulb on/off without index (O14), `Thermostat.SetConfig` with `=` instead of `:` in its JSON (O15) | The JSON one cannot be sent as-is by a JSON encoder; the bulb one is a one-character difference. Both flagged, not silently fixed |

## 12. Decisions taken during Phase 5 (2026-09-27)

| # | Decision | Why |
|---|---|---|
| P5-1 | **Settings dialog as a modal** opened from the device table ("Settings" with a selection), tabs Wi-Fi 1, Wi-Fi 2, Restricted login, MQTT, Others; the FW Update tab arrives with Phase 7 | Same structure as DialogDeviceSettings; each tab reads the devices when shown and reports one result line per device |
| P5-2 | API: `GET /api/v1/config/{section}?ids=` (common values, excluded devices, MQTT/login variant) and `POST /api/v1/config/{section}` (results). The service decides the variant (G1 / G2 / mixed MQTT panel), the prefix rule for several devices and which devices are queued, exactly as the Java panels | One place for the rules; the browser only draws the form |
| P5-3 | Wi-Fi changes need `confirm:true` in the API (the original's warning dialog) | Wrong values disconnect devices |
| P5-4 | After a login change the new credentials are stored encrypted for that device (disable: removed) and used at once | LoginManager*.set/disable update the app's authentication the same way |
| P5-5 | Deferred tasks: `/data/deferred.json`, parameters (passwords included) sealed with AES-256-GCM bound to the task id; keyed by device ID; not cancelled by a rescan (O22); at most 200 kept (oldest finished dropped); a task interrupted by a restart is marked failed; "Deferred" page with the waiting count on the sidebar | Q10 and a server that runs for months |
| P5-6 | Checklist page: from the device table for the selection (`#/checklist?ids=`) or from the sidebar for all devices; rows computed on the server with the same requests as CheckListView; right-click menu per column; Scripts edit waits for Phase 8 | The sidebar entry has no selection to work from |
| P5-7 | Gen1 "reboot required" after an eco-mode change is remembered by the server until the device is rebooted (Gen1 does not report it) | AbstractG1Device.setEcoMode sets rebootRequired |
| P5-8 | MQTT `-slow` becomes a setting (tenths of a second between devices) on the Network settings page | Q14: no command line |

## 13. Decisions taken during Phase 6 (2026-09-27)

| # | Decision | Why |
|---|---|---|
| P6-1 | Backups are kept on the server in `/data/backups/<device id>/<hostname>-<yyyymmdd-hhmmss>.sbk`, newest first, the last N per device (setting `backupKeep`, default 10, 0 = all); every backup can be downloaded | Q12; the browser has no folder to choose, the server does |
| P6-2 | The `.sbk` layout is the one of ShellyScanner (same entry names, scripts as `<name>.mjs`), so backups can be moved between both programs | Costs nothing (Q11) |
| P6-3 | JSON of backups is handled with an ordered model (`internal/ojson`) so Gen1 restores send parameters in the backup's order and numbers keep their literal text, like Jackson in the original | Some Gen1 firmware is order-sensitive |
| P6-4 | Restore source: a backup of the device itself, a backup of another device or an uploaded `.sbk` (base64 in the JSON request, 24 MB limit) | Replaces the file chooser |
| P6-5 | The restore wizard asks the questions of RestoreAction in the same order (other host → error → warnings → passwords login / Wi-Fi 1 / Wi-Fi 2 / AP / MQTT → script conflicts → enable scripts), then an explicit confirmation (brief: destructive actions); API needs `confirm:true`; after success the reboot offer when a setting needs it | Original flow + the brief's rule |
| P6-6 | Multi restore uses **the newest stored backup of each device** (the original: one file per host name in a chosen folder); the UI keeps the per-device "other host" question and warnings, passwords are not asked, scripts are overwritten and enabled; `POST /api/v1/restore/multi` is the non-interactive variant (nonInteractiveRestoreDevice: a question or error stops that device) | No folder on the server side; newest backup is what "restore all" means here — accepted by Wim 2026-09-27 |
| P6-7 | Backup of an off-line / not-logged-in / archived device and restore of an archived device are queued as deferred tasks (backup data and answers sealed); an archived device is checked from the file alone (GhostDevice.restoreCheck); the check of a reachable device that turns out to be off line is an error, as in the original | Same behaviour, persistent queue (P5-5) |
| P6-8 | Refresh of a device is paused while its backup or restore runs, and it is refreshed right after | model.pauseRefresh / activateRefresh |

## 14. Decisions taken during Phase 7 (2026-09-27)

| # | Decision | Why |
|---|---|---|
| P7-1 | **FW Update is the first tab of Devices settings** (as in ShellyScanner) and the same panel is the **Firmware page** (sidebar: all devices; `#/firmware?ids=`); only the page has the "Shelly index" column with the ⚡ local download | Original layout; the QR feature is new and stays out of the ported dialog |
| P7-2 | Firmware check and update run on the server, 35 devices in parallel (the original's thread pool); progress from the device's RPC WebSocket (`ota_progress`, `ota_success`, `scheduled_restart`) is pushed to the browsers as `firmware.row` events; an update is followed for at most 15 minutes | PanelFWUpdate / FMUpdateListener, but server-side so every open browser sees it |
| P7-3 | Archived and unmanaged devices get an "any" checkbox that queues a deferred update to stable; a device that is off line when the update is sent is queued as well (FW_UPDATE task) | createTableRow / updateDeviceFW |
| P7-4 | **Plus1 and `1.7.5`:** not a renamed app — Shelly's index offers 1.7.5 as stable for `Plus1` and the device's own `Shelly.CheckForUpdate` offers nothing newer; Plus (ESP32) devices stay on 1.7.x while Gen3/Gen4 are on 2.0.1 | Answer to the question in §4.5, checked on the device 2026-09-27 |
| P7-5 | **Shelly's Gen2+ firmware hosts (`updates.shelly.cloud`, `fwcdn.shelly.cloud`) use certificates of a private CA ("Allterco") without a subject alternative name**; no standard client (Go included) accepts them. We **pin the hosts' public keys** (SPKI SHA-256; certificates valid until 2031 / 2033) instead of trusting any certificate; a changed key makes the feature fail soft with a clear message | Keeps a real check on who answers; the CA itself is only inside device firmware — accepted by Wim 2026-09-27 |
| P7-6 | **File verification before serving:** Gen2+: SHA-256 of the file equals the 64-hex name in `stable.url` (verified on real files) and `manifest.json` name = device app, version = index version; Gen1 (plain HTTP only — `firmware.shelly.cloud` has no HTTPS): manifest `build_id` = index build and every part's `cs_sha256` matches | Wrong image → bricked device (§4.3) |
| P7-7 | Links: `http://<phone base>/fw/<token>/<file>`, the token sealed with the server key (AES-GCM) holding type/app, version and expiry (24 h); a link whose version is no longer the latest answers 410; served without UI session; file names `<TYPE>.zip` (Gen1) and `<app>-<version>.zip` (Gen2+, the CDN name is only a hash) | §4.4 item 4 and 6 |
| P7-8 | The ⚡ button appears only when the index has a **newer** stable version than the device reports (stable only, `alt.*` and beta never used); index answers cached 6 h, files: the 20 most recently used kept in `/data/firmware` | §4.4 scope |
| P7-9 | Dependency `github.com/skip2/go-qrcode` (MIT, planned in §1.5); QR rendered server-side as PNG (data URI, allowed by the CSP) | API/MCP can use it too |

## 15. Decisions taken during Phase 8 (2026-09-27)

| # | Decision | Why |
|---|---|---|
| P8-1 | Notes and keyword: only with the archive in use (as the original's Notes action); saved with the archive (every minute and at shutdown, not only when the program exits) | NotesEditor, P2 archive rules |
| P8-2 | CSV exports (table and charts) quote a value that contains the separator, a quote or a line break (O29); separator per browser | Device names can contain commas |
| P8-3 | Scripts dialog: Scripts and KVS tabs as in the original; the script editor is CodeMirror 6 (planned in §1.4), in its own bundle loaded only when the editor opens; editor settings (tab size, font size, indent, auto-close, dark) per browser; "Open"/"Save" use the browser's file picker and download | The original's own Swing editor cannot be ported; the browser has no file system |
| P8-4 | The scheduler runs the device calls from the browser through one server endpoint `POST /api/v1/devices/{id}/rpc` (Gen2+; for a BLU TRV through its gateway as `BluTrv.Call`) — it is also the original's "test method" button; the apply logic of G2SchedulerPanel / WDThermSchedulerPanel / TRVSchedulerDialog is ported in the browser | Same structure as the original (the dialogs call the schedule managers directly) |
| P8-5 | Charts: Chart.js with the zoom plugin (MIT) in their own bundle; readings kept on the server per device for 24 h (at most 20 000 per device) in memory, not on disk; the EM chart reads EMData / EM1Data once a minute like the original | Q7, Q8 |
| P8-6 | Keyboard shortcuts kept where the browser allows them: filter (Ctrl+F/E/S), editor, notes (Ctrl+S, Ctrl+K), charts (Ctrl+R/P/C); menu mnemonics and window focus shortcuts are not ported | A11 |
| P8-7 | Help: a short help per function on the About page, plus the "?" help in the scheduler, the script editor and the charts; the online manuals of usna.it are linked from About | Q22 |
| P8-8 | The `-graphs` stream (L6) is covered by `GET /api/v1/samples` and the `device.upsert` WebSocket events | Q14 |

## 16. Decisions taken during Phases 9 and 10 (2026-09-28)

| # | Decision | Why |
|---|---|---|
| P9-1 | A device that could not be read when discovered is retried every 2 minutes (after the first retry at 30 s) | O33, extension agreed by Wim |
| P9-2 | `GET /api/v1/devices?gen=` replaces `-gen` | L5, Q14 |
| P10-1 | Release check: GitHub releases of ShellyLanMan, setting never (default) / stable / all, once a day and after a settings change, banner with release notes link and "skip this version"; a `dev` build is never told to update | A8, Q18 |
| P10-2 | Images for `linux/amd64` and `linux/arm64` on GHCR from `vX.Y.Z` tags (workflow of Phase 1): tags `X.Y.Z`, `X.Y`, `latest`; the arm64 binary is cross-compiled (checked), the final Alpine stage runs under QEMU on GitHub | Brief phase 10 |
| P10-3 | Upgrade instructions in the README: `docker compose pull && up -d`, pinning a release line, saving the data volume before a major version | Brief phase 10 |

## 17. Decisions after v0.1.0 (2026-09-28, Wim's feedback)

| # | Decision | Why |
|---|---|---|
| F1 | The devices table is updated in place (`dom.patch`): unchanged rows and cells stay; row mouse handling is delegated and reads the rows as last drawn | Hover flicker and lost checkbox clicks during refreshes |
| F2 | Web server port is a setting (Settings → General, `PUT /api/v1/server` with `confirm`); the server opens the new port, saves it, and closes the old one after 3 s. `SHELLYLANMAN_LISTEN` wins and locks it; the health check reads the saved port | Wim asked; not in ShellyScanner (a desktop program has no port) |
| F3 | UI languages: en, nl, de, fr, es, it, bg, zh. ShellyScanner has only English labels (its Italian bundle holds URLs only), so the translations are our own | Wim asked; extends Q21 |
| F4 | About page: description, version and release-check state, uptime, system information, support links (Buy me a coffee, PayPal — plain links, no external scripts or images, CSP), release notes from the embedded CHANGELOG, dependencies (Go build info + `deps.json` from package-lock), licence and notices from the binary. ShellyScanner and MikroDash under Based on and Credits, both "deserve a coffee", no donation link for them | Wim asked, MikroDash as example without copying it |
| F5 | The no-auth banner is dismissed per browser (localStorage) | Wim asked |
| F6 | New logo (Wim's): transparent icon for sidebar/favicon/About, the full logo in the README | Wim asked |

## 18. MCP server (2026-09-28, Wim's go)

| # | Decision | Why |
|---|---|---|
| M1 | MCP server in the same binary (`internal/mcp`) at `/mcp`, Streamable HTTP, stateless, JSON responses only (no SSE, no sessions); protocol versions 2025-06-18, 2025-03-26, 2024-11-05. Written on the standard library, no SDK dependency | ARCHITECTURE §2.8; dependencies: stdlib first |
| M2 | Local only: tools call the service layer, which reaches devices on the LAN like the UI does; no Shelly cloud | Wim: "local, not with the Shelly cloud account" |
| M3 | Off by default; a bearer token is always required (32 random bytes, stored encrypted as a secret, shown once, replaceable); requests with a foreign browser `Origin` are refused (DNS rebinding) | The UI has no login; an MCP client is a program that can hold a token |
| M4 | Access "read" (default) or "control"; control tools are not even listed in read mode. Reboot and firmware update also need `confirm: true`; every control call is logged at Info | Safety pattern of Buggy1111/shelly-mcp (reference, MIT; no code taken) |
| M5 | Tool set: list/get device, readings (samples, ≤120 points), firmware check, checklist, backups, `shelly_rpc_read` limited to `Get*`/`List*`/`CheckForUpdate`; switch, light, cover, thermostat, backup; reboot, firmware update. No restore, settings, scripts or generic RPC writes for now | Start with what is safe and useful; more on request |
| M6 | Devices are named by id/MAC, IP, host name, exact name or a unique part of the name; ambiguous names are refused with the candidates | An assistant says "the kitchen", not a MAC |

## 19. After v0.3.0 (2026-10-01)

| # | Decision | Why |
|---|---|---|
| R1 | The publish workflow creates the GitHub release of a `vX.Y.Z` tag after the image is pushed, with that version's section of `CHANGELOG.md` as notes (`tools/release-notes.sh`); verify and CI fail when a released version has no notes. v0.1.0–v0.3.0 got their releases afterwards | The in-app release check (P10-1) reads GitHub releases; only tags and images existed, so it never reported an update |

## 20. Phase 11 — Home Assistant and MCP parity (2026-10-01, Wim's answers to `docs/phase-11-ha-mcp.md` §4)

| # | Decision | Why |
|---|---|---|
| P11-1 | Order: 11a MCP parity with the Shelly-MCP → 11b ShellyLanMan as an HA app → 11c HA integration (entities on the Shelly devices, Assist); discovery hand-off (B) later | Q1; parity pays off in Claude Code right away, 11c builds on 11a |
| P11-2 | MCP access levels read / control / **configure**; configure covers scripts, KVS, schedules, webhooks, virtual components and RPC writes | Q2 |
| P11-3 | Scenes stored in ShellyLanMan (`/data`), as in the Shelly-MCP | Q3, parity |
| P11-4 | The HA app and the HA integration live in a separate repository (`shellylanman-ha`); both repositories document how they work together, the API contract and version compatibility | Q4; Python, own releases, HACS layout |
| P11-5 | MCP tools beyond ShellyScanner's feature set are approved up to the Shelly-MCP's set (webhooks, virtual components, scenes, script eval, …), LAN only | Wim: "at least the functions of the Shelly-MCP" |
| P11-6 | 11a tool design: lists and reads of KVS, schedules, scripts, webhooks and components stay with `shelly_rpc_read` (fewer tools for assistants such as HA Assist); new read tools `shelly_get_status` / `shelly_get_config` (raw, Gen1 too, passwords masked), `shelly_list_components`, `shelly_script_code`, `shelly_energy_history` (EMData/EM1Data), `shelly_scenes` | Parity with fewer tools |
| P11-7 | `confirm: true` for every delete, script code upload and eval, RPC write and device login; `shelly_rpc_write` refuses read methods (use `shelly_rpc_read`) and `Shelly.SetAuth` (use `shelly_device_login`, which stores the new password like Settings → Login), and factory reset / Wi-Fi reset / delete-all also need `allow_data_loss: true` | Same gates as the Shelly-MCP; ShellyLanMan must keep reaching protected devices |
| P11-8 | Scenes live in the service layer (`scenes.json`): actions are a command on a device module (planned from the same arguments as `shelly_switch` / `shelly_light` / `shelly_cover` / `shelly_thermostat`, so Gen1 works too) or a Gen2+ RPC method that is a plain write (no restart, update, delete, code, credentials or system config); a run tries every action and reports ok / partial / failed; toggles give a warning | Parity; safe to run twice |
| P11-9 | Relay flip-back timer (`timer_s`: Gen1 `timer`, Gen2+ `toggle_after`) and light fade (`transition_s`: Gen1 `transition` in ms, Gen2+ `transition_duration`) added to the service's Command, so the UI could use them later | Parity (`switch_set` / `light_set` of the Shelly-MCP) |
| P11-10 | Not taken over from the Shelly-MCP: the Shelly cloud account (no cloud, idea parked in `docs/phase-11-ha-mcp.md`), a reboot delay, a separate `list_methods` (`shelly_rpc_read` Shelly.ListMethods) and `version` (in the MCP handshake) | Covered otherwise or out of scope |
| P11-11 | Fix: a protected Gen2+ device with firmware 2.0+ answers POST /rpc with an empty 401 and the challenge only in `WWW-Authenticate`. `Conn.Call` now answers that with an HTTP Digest header (POST, `/rpc`, nonce reused with a growing `nc`, as for GET) and keeps the JSON-body challenge for older firmware. ShellyScanner gets the header case from Jetty's `DigestAuthentication` (`AbstractG2Device`, authentication store); our port had only the body fallback, so every POST RPC to a protected 2.x device failed and the repeated failures set off the device's brute-force lock (429) | Found in the 11a hardware test (ShellyTestPlug, 2.0.1) |
| P11-12 | 11b: ShellyLanMan as a Home Assistant app (HA OS) from `shellylanman-ha`: thin image on the main image (entry script fixes `/data` ownership, then runs ShellyLanMan as uid 10001 with `su-exec`), `host_network` (mDNS), ingress on `172.30.32.1:8099` accepting only the Supervisor `172.30.32.2` (`SHELLYLANMAN_INGRESS`, `SHELLYLANMAN_INGRESS_FROM`), the LAN port as before; the frontend uses relative URLs; the no-auth banner is hidden under ingress; the MCP settings show the LAN address under ingress; through ingress framing is allowed for the same origin only (`frame-ancestors 'self'`, `X-Frame-Options: SAMEORIGIN`) because Home Assistant shows the app in an iframe, elsewhere it stays forbidden | `docs/phase-11-ha-mcp.md` §5 |
| P11-13 | Palette "Home Assistant" (dark and light, colours of HA's default themes); inside Home Assistant (path `/api/hassio_ingress/…`) and with no stored palette or theme it is the default, light or dark following `prefers-color-scheme` until the user chooses | Wim's request; per-browser like every appearance setting |
| P11-14 | 11c as in `docs/phase-11-ha-mcp.md` §6: checklist entities **read-only** (Q7); enabled by default: ShellyLanMan status, last backup and the backup button, the checklist items disabled by default (Q8); a "ShellyLanMan" device with counters, version and a Rescan button (Q9) | Wim, 2026-10-01 |
| P11-15 | The discovery handoff to the official Shelly integration (option B) is **not** part of 11c. If it is ever started it gets its own phase, beginning with a thorough, documented analysis of what the Shelly config flow allows (which steps can be pre-filled, credentials, confirmation per device) before anything is built | Wim: "als we ooit B starten moet dat héél goed gedocumenteerd worden" |
| P11-16 | 11c details: the integration polls ShellyLanMan (devices, backups every 30 s from its cache; checklist every 30 min) instead of keeping `/ws` open, which would count as a viewer and make ShellyLanMan poll every device every 2 s; entities use only `default_*` device info so they never rename the Shelly integration's device; the app's token-less MCP listens on `127.0.0.1:8097` (app option `mcp_local`, default on); Home Assistant 2026.9's MCP integration has no `async_step_hassio` (it shows the discovery but asks for the URL), 2026.10 confirms with one click; the instance id is a hash of the secret key (no new state) | Phase 11c, tested on `ha-test` (HA 2026.9.4) |

## 21. Phase 12 — First use (2026-10-03, Wim's answers to `docs/phase-12-first-use.md` §5)

| # | Decision | Source |
|---|---|---|
| P12-1 | ShellyLanMan **deliberately leaves ShellyScanner's page logic** where it came from a fat client that grew organically. ShellyScanner stays the reference for what a feature does and which Shelly API it uses; how the pages work together is ShellyLanMan's own. Affected `FEATURE_PARITY.md` rows get a "deliberately different (P12-x)" note | Wim, 2026-10-03 |
| P12-2 | **One shared selection** for Devices, Checklist and Firmware (per browser tab). A page opened with a selection shows those devices with a *Show all* banner, without a selection all devices; the scope is taken when the page opens, unticking does not hide a row. Checklist gets checkboxes like Devices. Firmware's version checkboxes stay update choices. `?ids=` keeps working | Q1 |
| P12-3 | Checklist buttons keep ShellyScanner's enable rules; a disabled button says **why** in its tooltip | Q2 (option a) |
| P12-4 | **Tooltips explain enough, throughout the app**: every button says what it does and, when disabled, why. Preferred over renaming or dimming | Q4, Q10 |
| P12-5 | Devices toolbar: selection ▾, Checklist, Firmware (if there is room), then actions for several devices, then actions for one device; Refresh and Rescan on the right. *Reload* keeps its name with a clear tooltip | Q3, Q4 |
| P12-6 | *Refresh* follows the selection (all when nothing is selected); *Rescan* stays global and enabled | Q10 |
| P12-7 | Rescan: known devices keep their row as **searching**, are probed at their last address at once, and become archived (or removed without archive) only after the search window — the end of the IP scan, 30 s for mDNS | Q9 |
| P12-8 | Start look everywhere: palette *Home Assistant*, light or dark following the system until the user chooses; stored choices are kept. Today's *Default* palette is renamed **Midnight** (MikroDash calls it "Default"), with a one-time migration of the stored id | Q5 |
| P12-9 | Phone: a **☰ menu** instead of the bottom bar / icon rail at narrow widths | Q8 |
| P12-10 | PWA: web app manifest and icons, no caching service worker; installable over HTTPS or localhost, a home-screen shortcut otherwise | §3.8 |
| P12-11 | External links show ↗; per-browser setting *open device pages in a new tab / in this tab*, default new tab | Q11 |
| P12-12 | As a Home Assistant app, ShellyLanMan **logs a successful discovery announcement** at info level (today only failures are logged) | Q6 |
| P12-13 | Positioning, from now on: "started from ShellyScanner and built on its basis, then developed further as a web application" on the About page, READMEs and GitHub; replaces the planned "Inspired by". GPL attributions unchanged | Q7 |
| P12-14 | English writes *online* / *offline* | item 21 |

## 22. Phase 13 — Option B (2026-10-04, Wim's answers to `docs/phase-13-option-b.md` §6)

| # | Decision | Source |
|---|---|---|
| P13-1 | Both: confirm Home Assistant's own Shelly discoveries in one go (§4.1) and offer the Shellys Home Assistant missed (§4.2) | Q1 |
| P13-2 | Missed Shellys are added through the Shelly integration's **manual** flow (user → manual → host/port → credentials), after the user's choice in our dialog (§4.2-B); no synthetic zeroconf discoveries | Q2 |
| P13-3 | **Passwords are passed on**: for a protected Shelly the integration answers the Shelly credentials step with the credentials ShellyLanMan stores. ShellyLanMan hands them out only on a trusted path (see the phase document §8), never on its open LAN port | Q3 |
| P13-4 | In the integration's **Configure** (options flow): *Add Shellys to Home Assistant*, a list with the reason per device and a result step; plus a repair issue while Shellys are missing | Q4 |
| P13-5 | First find out why Home Assistant did not offer six Shellys on `ha-test`: Shelly/zeroconf debug logging there for a while, read only | Q5 |

## 23. Phase 14 — relayed BLU devices and "Identify BLU devices" (2026-10-05, Wim's answers to `docs/phase-14-blu-relay.md` §4)

| # | Decision | Source |
|---|---|---|
| P14-1 | BLU devices a gateway only relays to the Shelly Cloud (`BLE.CloudRelay.ListInfos`) get rows of their own, read only, with readings decoded from their BTHome data and the model identified, seen (object `0xF0`) or estimated. New beyond ShellyScanner (Wim, 2026-10-04) | Wim |
| P14-2 | Such a row is **online** once a gateway heard it, like other BLU rows; the last time heard is in the tooltip | Q1 |
| P14-3 | Their name is a **name field in ShellyLanMan's archive**, editable in Notes (they have no name of their own outside the Shelly Cloud) | Q2 |
| P14-4 | A wizard "Identify BLU devices" (on those rows and in the checklist's Bluetooth dialog) runs `BTHome.StartDeviceDiscovery` on a gateway while the user puts the device in pairing mode, shows what answers, and stores the model in the archive; nothing changes on device or gateway | Wim, 2026-10-04 |
| P14-5 | Rows and wizard ship together in one release, before going public | Q3 |

## 24. Phase 15 — optional UI password (2026-10-05, Wim's answers to `docs/phase-15-ui-password.md` §5)

| # | Decision | Source |
|---|---|---|
| P15-1 | One optional password (no user name), off by default, set in *Settings → Security* (DECISIONS Q25). It protects the UI, `/api/v1` and `/ws`; `/healthz` and `/mcp` (own token) stay as they are | Wim, Q25 |
| P15-2 | No ShellyLanMan login through Home Assistant ingress (Home Assistant's login applies); the app's LAN port and a standalone ShellyLanMan ask for the password | Q1 |
| P15-3 | A valid MCP token also opens `/api/v1` (the Home Assistant integration keeps working; it needs the token once a password is set) | Q2 |
| P15-4 | Session: a checkbox *Stay logged in* (30 days since the last use); without it the session ends when the browser closes | Q3 |
| P15-5 | Forgotten password: the environment variable `SHELLYLANMAN_RESET_PASSWORD=1` removes it at start (logged as a warning); remove the variable again afterwards | Q4 |
| P15-6 | Wrong passwords per client address: after 5, waits of 1 s, 2 s, 4 s … up to 60 s, logged as a warning | Q5 |
| P15-7 | A password has at least 8 characters and at least one capital letter; punctuation and digits are not required but raise the strength shown by a **strength indicator** while the password is chosen | Q6, Wim |
| P15-8 | The Home Assistant app's loopback listener (`127.0.0.1:8097`, only in the app, only reachable on the Home Assistant host) also serves the integration's calls (`about`, `devices`, `checklist`, `backups`, `backup`, `scan`) without a token, so the integration in Home Assistant keeps working when a UI password is set; the integration falls back to it on "login required" when it talks to ShellyLanMan on the same host | Wim, 2026-10-05 (option A) |
| P15-9 | Under Home Assistant ingress the password can be changed or switched off without the current one: the user is logged in to Home Assistant, and the app cannot get `SHELLYLANMAN_RESET_PASSWORD` | Wim, 2026-10-05 |

## 25. Full or minimal sidebar (2026-10-05, Wim's proposal)

| # | Decision | Source |
|---|---|---|
| P16-1 | On screens wider than 900px a button at the top left of the sidebar switches between full (icons and labels) and minimal (icons only, with tooltips), with Home Assistant's icons (hamburger with an arrow / hamburger); remembered per browser, full by default; the logo moves to the right of the name. Below 900px the ☰ drawer of P12-9 stays | Wim |

## 26. Ports: one setting, shown in ShellyLanMan (2026-10-06, Wim, after the first install on his production Home Assistant)

| # | Decision | Source |
|---|---|---|
| P17-1 | The web UI's port has **one** setting: `SHELLYLANMAN_PORT` — in Docker in `docker-compose.yml` / `docker run -e`, in the Home Assistant app the option `port` (its start script sets the variable). The settings page no longer changes the port: *Settings → General → Ports* shows the ports in use and where they are set. `SHELLYLANMAN_LISTEN` and the port saved by the settings page are dropped, without compatibility (no installations to keep) | Wim |
| P17-2 | Home Assistant app: `ingress_port: 0` — the Supervisor chooses a free port, ShellyLanMan asks for it at start (`/addons/self/info`); a fixed 8099 clashed with another app on Wim's production host | Wim's production install |
| P17-3 | Home Assistant app: options `mcp_local` and `mcp_local_port` (default 8097) for the token-less loopback listener; the integration finds it in the open `GET /api/v1/status` (`localUrl`) | Wim |
| P17-4 | A port that is taken stops ShellyLanMan with a message that names the port and where to set another one | Wim |
| P17-5 | Every option is in the `docker-compose.yml` template (optional ones in comments) and in the README; the app's options in its `DOCS.md` and translations | Wim |

## 27. A Log page for ShellyLanMan's own log (2026-10-06, Wim)

| # | Decision | Source |
|---|---|---|
| P18-1 | A page **Log** in the sidebar, above *Settings*, shows ShellyLanMan's own log: the last 1000 lines in a ring buffer **in memory**, only for the current run (gone after a restart, nothing on disk). New beyond ShellyScanner (Wim, 2026-10-06). It is not the devices' logs (I3/I4, Checklist → Logs) | Wim |
| P18-2 | The server keeps what its log handler accepts and still writes the same lines to stdout (`docker logs`, the Home Assistant app's log). `GET /api/v1/log[?after=<seq>]` returns the lines; new lines arrive as `log.entry` events on `/ws` (only while a browser is connected) | Wim |
| P18-3 | Level **info and up** (what the log has always held); debug lines are not kept. The page filters by level (information and up, warnings and errors, errors only) and by text, can pause, clear (hides what is there; the server keeps it) and copy | Wim |
| P18-4 | No extra protection: behind the optional UI password like the rest of the UI, so without a password anyone on the LAN can read it, as with the rest of the UI | Wim |

## 28. Update arrow and an OpenAPI description (2026-10-07, Wim; `docs/roadmap.md` §2.1, §2.2)

| # | Decision | Source |
|---|---|---|
| P19-1 | A device that says a newer **stable** firmware exists gets **↑** after its status, next to ↻ (reboot needed); tooltip *firmware update available: <version>*; a summary chip *Updates*; a selection *Firmware update available*; the MCP device list says `update_available`. The device says it itself (Gen1 `has_update`/`update.new_version` in `/status`, Gen2+ `sys.available_updates.stable` in `Shelly.GetStatus`): no extra request, nothing leaves the LAN. Beta alone gives no arrow. The value is what the device last found (it checks now and then); the Firmware page's check refreshes it. New beyond ShellyScanner (its red dot) only in being shown in the status | Wim |
| P19-2 | The REST API is described in **OpenAPI 3.1**, as JSON at `GET /api/v1/openapi.json`, made by the server: a table of operations with the words (`internal/httpapi/openapi.go`, `openapi_docs.go`) and schemas generated from the Go types the handlers use (`openapi_schema.go`); the request bodies are named types (`bodies.go`) that the handlers decode, so the description cannot drift from them. A test compares the table with the registered routes in both directions, checks the references, and an external validator was run over the output (`docs/WORKFLOW.md`) | Wim, 2026-10-07 |
| P19-3 | The description is behind the same login as the rest of `/api/v1`: open when no UI password is set, otherwise a session or the MCP token; `servers` is the address the request came to. A link on the About page. No interactive viewer (no new dependency): the JSON works in any tool | Wim, 2026-10-07 |
| P19-4 | Found while describing the routes: `/ws/log/{id}` (a device's live log) was reachable without the UI password, because the login check let every path outside `/api/` and other than `/ws` through as "the page". Now every `/ws…` path needs the login; the page and the phones' `/fw/` link (it carries a token) still do not | found by review |
| P19-5 | The raw RPC endpoint (`POST /api/v1/devices/{id}/rpc`: the scheduler's calls and its *test method* button) no longer passes every method on. By the existing classes (`service.ClassifyRPC`, as the MCP tools use them): reads and ordinary changes pass; **risky** methods (restart, update, delete, code, credentials, settings blocks) need `confirm: true` (`428` without; the test button asks in a dialog); **data-loss** methods (factory reset, Wi-Fi reset, delete-all) are refused (`400`), confirm or not — they have their own confirmed flows. `Schedule.Delete` stays free: it is how the scheduler edits its own entries. A deviation from the original (which passes anything), accepted by Wim as a security risk, 2026-10-07 | Wim |

## 29. Two wizards for a device's own access point (2026-10-07, Wim's answers; `docs/phase-20-ap-wizards.md`)

| # | Decision | Source |
|---|---|---|
| P20-1 | **Two wizards**, not one: *Update firmware through the AP* and *Set up a new Shelly*. They follow the same pattern (the phone joins the device's AP and opens `192.168.33.1`, the wizard on the computer's screen shows QR codes) and share their parts; provisioning needs no firmware, the firmware update needs no profile | Wim |
| P20-2 | The steps are those of the phase document §table: for the firmware update the file first, then AP, page, upload, wait for the device; for provisioning a profile first, then AP, page, Wi-Fi entered by the user, then ShellyLanMan applies the profile to the device that appears on the LAN | Wim |
| P20-3 | A **profile** holds: name pattern, login, MQTT, NTP, cloud on/off, the checklist's eco/LED/AP/roaming settings, an AP password (see §3 of the phase document); it is set up in ShellyLanMan and used for new devices | Wim |
| P20-4 | The wizard reads the **model from the AP name or the MAC** where it can; when it cannot, the user chooses | Wim |
| P20-5 | The AP of a device may get a **password**, a default the user gives in the profile; sharing it with the home Wi-Fi is allowed only as a visible choice, and nothing here may become a security risk: the home Wi-Fi's password is not kept in the profile and not sent to the browser | Wim (direction); details proposed |
| P20-6 | Replaces P20-5: the AP stays **open, as from the factory**; no AP password in the profile or the wizards (the join QR is `nopass`). The home Wi-Fi's password is typed by the user in the device's page, not kept and not shown. Checked read only on a Gen1 and a Gen3 device: the AP name is `Shelly<app>-<MAC>` (Gen2+) or the host name (Gen1), `wifi_ap.key` exists on Gen1, both test devices have their AP switched off | Wim, 2026-10-07 |
| P20-7 | **The firmware wizard** is built first (`web/src/panels/apwizard.ts`): five steps — device, firmware file, join the access point, open the page, wait for the device. It opens from the ⚡ of the Firmware page (a device in the list) and from a button there (an access point name, also of a device ShellyLanMan does not know). The model is read from the name (`model.ParseAPName`: Gen2+ `Shelly<App>-<MAC>`, Gen1 a slug table) or picked from a list; the firmware link works from a model (`POST /api/v1/firmware/local`). `GET /api/v1/ap/guide` gives the access point (read from the device when it can be reached: its name, on or off, open) and the QR codes (join: `WIFI:T:nopass`; page: `http://192.168.33.1`) | Wim, 2026-10-07 |
| P20-8 | When the access point of a device in the list is **off** (both test devices), the wizard offers to switch it on: the checklist's action `ap` (Gen2+ `WiFi.SetConfig ap.enable`; for Gen1 now also `/settings/ap?enabled=`, not in the original, which shows "-" there). It is a configuration write and is only offered for a device ShellyLanMan reaches | Wim, 2026-10-07 |
| P20-9 | "Wait for the device" is: the device is online and either was not before or has restarted since the wait began (its uptime dropped); a device that is not in the list is found by the scan. Then the version is read (`GET /api/v1/firmware`) and shown next to the file's version | Wim, 2026-10-07 |
| P20-10 | Replaces the Gen1 part of P20-8: **ShellyLanMan does not switch a Gen1 device's access point on.** On 2026-10-07, `/settings/ap?enabled=true` on the Gen1 test plug (Grondwaterpomp) took it off the LAN (no answer for minutes, not found again by the scan). The wizard says how to do it in the device's own page. For Gen2+ the checklist's `WiFi.SetConfig ap.enable` stays (the original has it; not tested on a Gen2+ device yet) | found by testing |
| P20-11 | **Profiles** (`internal/store/profiles.go`, `internal/service/profiles.go`, `/api/v1/profiles`): `profiles.json` holds name, name pattern (`{model}`, `{mac}`, `{mac4}`, `{gen}`, `{host}`), the home Wi-Fi's SSID as a reminder, login, MQTT, NTP server, cloud, and the checklist's eco, LED off, AP, roaming and automatic firmware update; a field that is absent is left alone on the device. The passwords (login, MQTT) are secrets of the store, write-only in the API (only "is set" comes back). Applying (`POST /api/v1/profiles/{id}/apply`, `confirm: true`) runs the steps in this order — name, eco, LED, AP, roaming, auto firmware, NTP, cloud, MQTT, login — with the code of the settings dialogs and the checklist; a step the device has no setting for is **skipped**, one that fails is reported and the others still run; the login comes last and its new login is kept for the device. `GET …/plan?device=` shows what would be done and changes nothing | Wim, 2026-10-07 |
| P20-12 | **The provisioning wizard** ("Set up a new Shelly", a button on the Devices page) has four steps — profile (and, optionally, the access point's name), join the access point, open the page (the user enters the home Wi-Fi there; the profile's SSID is shown as a reminder, the password never is), and "Set up": ShellyLanMan waits for a device that comes onto the network (online now and not online when the step began, or restarted since — also an archived device that is back), shows what the profile would do (`GET /api/v1/profiles/{id}/plan`) and, after the user's confirmation, applies it (`POST …/apply`, `confirm: true`) and shows each step's result. The profiles are made in **Settings → Profiles**; the last one used is remembered per browser | Wim, 2026-10-07 |

## 30. A profile made from a device (2026-10-07, Wim's idea and answers)

| # | Decision | Source |
|---|---|---|
| P21-1 | **Create profile**: select one device on the Devices page and click *Create profile…* (a button next to Notes); ShellyLanMan reads the device and lists what a profile can take over, each with a tick: eco, LED, access point, roaming, automatic firmware update, time server, cloud, MQTT, login. Only one device at a time (no "common profile of several") | Wim |
| P21-2 | **Ticked at first: only what differs from a Shelly as it leaves the factory** — eco on; LED off (Gen1); access point off (Gen2+); roaming on (Gen1) or off (Gen2+); automatic firmware update stable/beta; a time server other than `time.google.com`; cloud off; MQTT on; login on. The factory values are assumptions from the API documentation, not measured on a factory-new device (roaming on Gen2+ in particular). The list shows for each line whether it differs | Wim; defaults proposed |
| P21-3 | After *Continue* the normal profile editor opens with the ticked settings filled in. There the **profile's name is a required field** (marked `*`, with a hint) and starts empty; the device-name pattern and the Wi-Fi reminder start empty too (a pattern taken over would give every new device the same name). **Passwords cannot be read from a device**: where a login or an MQTT user is ticked the editor says to type the password | Wim |
| P21-4 | `GET /api/v1/profiles/from-device?device=` (`ProfileFromDevice`) only reads and returns `{device, profile, deviating}`; saving is the existing `POST /api/v1/profiles`. Not offered for BLU devices or devices that cannot be reached. No MCP tool (not asked for) | |
| P21-5 | **The Home Assistant app's release check looks at `wimmme/shellylanman-ha`**, not `wimmme/shellylanman` (`update.HomeAssistantApp`, when the Supervisor is there): an app is updated through Home Assistant, which sees a new version only when that repository has a release. The banner and the About page then link to the app's release, and **"Skip this version" is not offered** (it would only hide ShellyLanMan's own line while Home Assistant keeps showing the update; the server ignores `skipVersion` there). `Status.app` tells the UI. The setting stays opt-in | Wim |

## 31. Before v1.0.0: versioned data files and coded API errors (2026-10-12, Wim; `docs/roadmap.md` §4)

| # | Decision | Source |
|---|---|---|
| P22-1 | **Every JSON file under `/data` carries a version**: `settings.json`, `archive.json` (`ver`), `deferred.json`, `scenes.json`, `profiles.json` (new: `version: 1`; a file without it is read as the same layout) and `sessions.json` (now `{version, sessions}`; the bare map of 0.9.6 and earlier is still read). **A build that finds a newer version than it understands does not start** and names the file (`store.Open`, `store.ErrNewerFile`), instead of misreading it and later writing over it (the archive and the deferred tasks were logged and then overwritten). **Sessions are the exception**: a newer `sessions.json` is dropped (everyone logs in again). A newer layout that an older build can still read gets the same version number; migration code is written when a version actually changes | Wim (roadmap §4 "ok") |
| P22-2 | **REST errors carry a code**: `{"error": {"code": "device_offline", "message": "…", "retryAfter": 4}}` instead of `{"error": "…"}`. The **code** is part of the API's promise (snake_case, a fixed list in `internal/httpapi/errors.go`, published as an `enum` in the OpenAPI `Error` schema; a test keeps the list complete); the **message** is for people and may change; new codes may be added and a client treats an unknown one by the HTTP status. A known error of the layers below has its own code (`device_not_found`, `device_unauthorized`, `confirm_required`, `invalid`, …), any other the code of its status (`bad_request`, `device_offline` for 504, …). The login's codes become `wrong_password`, `too_many_tries`, `password_too_short`, `password_no_capital`. The device-log WebSocket sends its error in the same shape. Not changed: the firmware download for phones (plain text, read by a device) and the ingress refusal before the router. The Home Assistant integration reads both shapes (so it works with older ShellyLanMan versions) and recognises `login_required` by its code | Wim (roadmap §4 "ok") |
| P22-3 | **A data file that cannot be read is moved aside, never written over** (from a hostile review of 0.9.7): `archive.json`, `deferred.json`, `scenes.json`, `profiles.json` and `sessions.json` that are broken JSON (or have a version that is no number) are renamed to `<name>.broken-<unix time>`, the log says so, and that part starts empty; the user can get notes or tasks back from the moved file. A file that could not even be read (I/O, permissions) stays where it is and is **not written over** in that run (archive, deferred tasks). `settings.json` is not moved: a broken one stops the start, as before. A start refused because of a newer file says which version runs and what to do (install the newer one again or restore a backup) | review 2026-10-12; Wim: fix everything, stabilise |
| P22-4 | **Error codes are constants, and only listed ones reach a client**: every code is a `Code…` constant in `internal/httpapi/errors.go`; a test refuses a code written as a string anywhere else (also in the OpenAPI texts, which take them through `codeNote`), and `writeCoded` turns an unlisted code into the status's code (and logs it). An error answered as `bad_request` without a code of its own is logged at debug level, to find those before 1.0. **`invalid` names its field**: `error.field` (`name`, `mqttServer`, `wrongIP`, …) from `service.FieldError`; the UI translates from the field, no longer from the message text | review 2026-10-12 |
| P22-5 | **A page open while ShellyLanMan is updated asks to be loaded again**: when the WebSocket's `hello` after a reconnect names another version than the page loaded with, a banner says so with a *Reload* button. It does not reload by itself (a script being edited would be lost) | review 2026-10-12 |

## 32. MCP on by default; Home Assistant offered MCP only while it is on (2026-10-22, Wim)

Wim's production install of 0.9.11: Home Assistant offered *Model Context Protocol* (the app's announcement),
adding it failed with "unexpected error" — MCP was off (404, which Home Assistant's MCP client reads as
"Session terminated").

| # | Decision | Why |
|---|---|---|
| P23-1 | **The MCP server is on by default, read only** (replaces M3's "off by default"; the rest of M3 stays). A fresh installation has no token: over the LAN `/mcp` answers 401 until the user makes one (*New token*; the page says so). The Home Assistant app's loopback listener needs no token, so Assist can read at once. An installation that stored MCP off keeps it off (only `Defaults()` changed) | Wim: MCP is a feature, like the REST API, which is open by default; without a token nothing is exposed on the LAN |
| P23-2 | **The app announces MCP to Home Assistant only while the MCP server is on**: at start when it is on, and when it is switched on in *Settings → MCP*. Switching it off does **not** withdraw the announcement: on a withdrawal the Supervisor tells Home Assistant to delete the config entries made from it, and the MCP integration's entry has the announcement's uuid as its unique id — the user's MCP integration would disappear | Wim; withdrawal checked in the Supervisor and Home Assistant sources (2026-10-22) |

## 33. The app and the integration get their own versions (2026-10-22, Wim)

Home Assistant showed two updates for every release: the app (from `config.yaml` on `main`, through the Supervisor)
and the integration (from HACS, which takes the newest GitHub release of `shellylanman-ha`). Both had the same
version, so the integration was "updated" also when it had not changed (0.9.12: "No changes to the integration").
Joining them into one update is not possible: they come from two sources. HACS (`repositories/base.py`, read
2026-10-22) uses GitHub releases, not tags: the first release that is no draft and no pre-release, whatever its tag.

| # | Decision | Why |
|---|---|---|
| P24-1 | **The app and the integration are released separately**, from 0.9.13 on. The **app** keeps ShellyLanMan's version (`X.Y.Z`, `X.Y.Z-N` for a fix in the app only); its tag is `app-vX.Y.Z`, which builds and publishes the image, and it gets **no GitHub release**. The **integration** has its own version, raised only when it changes; its tag is `vX.Y.Z` and its GitHub release (made after the tests, hassfest and the HACS check) has the integration's changelog only. Replaces "version = ShellyLanMan version" for the integration (`shellylanman-ha` COMPATIBILITY.md). The image tags of `ghcr.io/wimmme/shellylanman-ha` stay `X.Y.Z` | Wim: the app will change more often than the integration; a HACS update without a change is noise |
| P24-2 | Replaces the source of P21-5: **the app's release check reads the `app-v` tags** (`git/matching-refs/tags/app-v`) and links to the version's section of the app's changelog; the rest of P21-5 stays. An app fix (`-N`) runs the same ShellyLanMan and does not count as newer than it. The standalone release check (`wimmme/shellylanman` releases) is unchanged. Apps of 0.9.12 and older keep reading the releases, so their banner only follows the integration's from now on; Home Assistant still shows the app update | follows from P24-1 |
| P24-3 | **Which ShellyLanMan an integration needs** stays in its changelog ("Works with ShellyLanMan X or newer"), as before; no check in the integration | Wim: the proposal as given |
| P24-4 | **v1.0.0 is a release that was first released as 0.9.x, installed and tested**, with no other change | Wim |


## 34. Firmware through ShellyLanMan, and one status colour scheme (2026-10-27, Wim)

For Shellys in a VLAN without internet: they cannot see or fetch their updates. ShellyLanMan already finds the
newest stable firmware in Shelly's index and keeps a verified copy (§4.4, the access-point wizard §29); it can now
also tell a device to update from that copy. The Shelly API allows it: Gen2+ `Shelly.Update` takes `url` instead of
`stage`, Gen1 has `/ota?url=`. **Replaces Q17 (b)** ("not update from ShellyLanMan") for the new local mode only.

| # | Decision | Why |
|---|---|---|
| P25-1 | New tab **Settings → Firmware**, after Network, with a choice: *the devices themselves (online)* — as before, the default — or *ShellyLanMan (the Shellys have no internet access)*. The phone address of the local download moved here from Settings → Network. Setting `firmware.mode` (`device`/`local`) | Wim |
| P25-2 | In local mode an update is sent **through the API with a link on ShellyLanMan** (Gen1 `/ota?url=`, Gen2+ `Shelly.Update {url}`), for one or many devices, with the same confirmation and `confirm: true` as before. ShellyLanMan fetches and verifies the file *before* it sends the command. **Stable only**: the Firmware page shows the index's newest stable version and no beta. BLU devices keep their gateway's update. The access-point wizard stays for devices that cannot reach ShellyLanMan | Wim: API with a local URL; stable only |
| P25-3 | The address devices fetch from is **automatic** (ShellyLanMan's own address on the route to each device, with its web port) **and can be set** (`firmware.deviceBaseURL`, `http://host:port`, http only: devices cannot fetch from https on a name they do not trust). The link is short (`/fw/<16 hex>/<file>`, kept in memory for an hour) because Gen1 has little room for a URL | Wim: automatic + overridable |
| P25-4 | In local mode ShellyLanMan asks the index **once a day and when the Firmware page opens** (index cache 6 h); the update mark on Devices, the *Updates* chip and the selection *Firmware update available* then come from the index, not from the device. Back in device mode the device's own word returns at its next refresh | Wim |
| P25-5 | **One status scheme on Devices, Checklist and Firmware**: green online, red offline, grey archived, **blue while a device is read or updated** (the Checklist showed green while reading, the Firmware page red while a device restarted). A newer stable firmware: the green pill gets an **orange ring and an orange ⚡** after the label, instead of the green ↑ (P19-1), also on Checklist and Firmware. ↻ (restart needed) stays | Wim: the arrow did not stand out |
| P25-6 | A **copy button** after each available version (stable and beta) on the Firmware page copies its download link: in local mode the stable version's link on ShellyLanMan (as for a phone, valid 24 h, on the phone address); otherwise, and for beta, Shelly's own link from the index. Betas from the index are only handed on as a link, never downloaded or verified. Copying also works on a plain http address (the Clipboard API needs https) | Wim (2026-10-28) |
| P25-7 | Access-point wizard, Wim's texts: step 1 says it is easiest on the phone itself, on the home Wi-Fi, with a **QR code (⅔ size) that opens the wizard there** (`#/firmware?apw=<id>` on the phone address; hidden on touch screens); step 2 in three short paragraphs; step 3 says the password is the one set in the device's web UI; step 4 has the address in the sentence and a ⅔-size QR code for a computer | Wim (2026-10-28) |
| P25-8 | The status pill has the same hover text on Devices, Checklist and Firmware, and the device name gets the small turning circle while a device is read or updated, on all three. A device back from an update has its configuration read again at once (in local mode its running version, so the ⚡, comes from it). The backups-per-device setting moves from Settings → Network to **Settings → Archive**, under its buttons; the Archive tab's boxes stand in front of their text | Wim (2026-10-28) |
| P25-9 | Wim's second test (2026-10-28). **A device being updated is "back" only when its uptime went down** (or, without a known uptime, by the original's rules: a changed status, or a restart announced more than 3 s ago); after a local update a device that missed a poll while downloading was read again with its old version. An `ota_error` event ends the follow-up and reads the device as it is. The turning circle stands **after the status**, not after the name (Devices, Checklist, Firmware). The Archive tab's buttons are grey, *Clear archive* in red letters. The AP wizard's firmware step has the ⅔-size QR code too. Its last step no longer waits for ShellyLanMan before it shows, reads the list again every 4 s, and the page's event connection reconnects at once on the browser's `online` event or when the tab is shown again after 10 s or while down: phones that switch networks keep a dead connection without a close event | Wim (2026-10-28) |
| P25-10 | The **Firmware page's status column follows the device list live** (the WebSocket), as on Devices; the row's own status is only a fallback for a device not in the list. It is redrawn only when a shown device's status or marks change. Wim's third test: right after the restart the device answered one read with an error, and the row kept "error" until *Check* | Wim (2026-10-28) |
| P25-11 | **Switching on the access point (Checklist, AP wizard)**: first `WiFi.SetConfig {ap:{enable:true}}` as before; when firmware 2.x refuses it with -103 "Invalid argument 'pass': should not be empty!" (an AP that is not open and has no password), again with `is_open: true` (open, as from the factory, phase-20 §3). Only then, so a password someone set is never removed. Tested on Wim's i4 G3 (fw 2.0.3, with his yes): `{enable:true}` refused; `{enable:true,is_open:true}` accepted (yet `GetConfig` still says `is_open:false`); `{pass:null}` refused with the same error; afterwards `{enable:true}` alone was accepted. Whether the AP is then really open is for Wim's phone to tell. A refusal left over is shown in the page's language (`apw.join.needsPass`), not in the device's English | Wim (2026-10-28) |
| P25-12 | Wim's fourth test (2026-10-28, the AP procedure on his phone, the device's AP with a password he set): the wizard's last step kept waiting although the list showed the device online and up to date. The step compared the uptime with the one when the step was shown; the phone was back on the home Wi-Fi, and the list read again, before that. **A device also counts as back when its uptime is shorter than the time since the wizard was opened.** Step 4's text (Wim): upload, update, wait for the restart; then close the device's tab (http://192.168.33.1) and connect to your own Wi-Fi again, in two paragraphs | Wim (2026-10-28) |
| P25-13 | Wim's fifth test (2026-10-28): on Android the last step still did not notice the device for a minute after the phone was back home; a pull to refresh did. Not reproduced in Chromium with the network switched off (`tools/screenshots/check-apwait.py`: back in 4 s), so the likely cause is a phone on a network that does not reach the server: requests hang instead of failing and fill the browser's six connections per server, new ones wait behind them. **The step's reads end after 8 s, a WebSocket that is not open after 10 s is dropped and tried again, and a *Look again* button** (reconnect + read now) stands under the spinner with "Still waiting while your phone is back on your own Wi-Fi?". Not "pull to refresh": that closes the wizard | Wim (2026-10-28) |


## 35. Every action in the log (2026-10-30, Wim)

Wim started a firmware update that did not take, and nothing showed it afterwards: the result line said *ok* (the
device accepted the command) and the log had nothing. Nor do backups, reboots, script changes, checklist switches
(eco, access point, Bluetooth, roaming, automatic update, …) leave a trace. Wim's answers to the design questions:
no settings for it, always log; switching too; also a file in `/data`; the source and the client's address.

| # | Decision | Why |
|---|---|---|
| P26-1 | **Every action of the service layer is one log line per device**, always, without a setting: `action <name>` at *info* (worked, or queued for later) or *warning* (failed), with `device`, `name`, what was done, `result` (`ok`, `queued`, `fail`, …) and `error`. That covers firmware updates, backup, restore, reboot, the checklist, Devices settings (Wi-Fi, login, MQTT, others), scripts and KVS, switching and other commands, RPC calls that are not reads, scenes, profiles, credentials, notes, the archive and deferred tasks (when queued and when run). **No secrets**: no passwords, no RPC parameters, no KVS values, of script code only its length. Who wants fewer lines filters the container log | Wim: "je wil dat toch loggen" |
| P26-2 | Each line says **who asked**: `source` `web` (UI or REST API), `ingress` (UI in Home Assistant's sidebar), `mcp`, `integration` (the app's loopback listener), `deferred` or `system` (a follow-up of ShellyLanMan's own), and `addr`, the client's address. Behind the ingress that is the first address of `X-Forwarded-For` (the browser's, or what a proxy in front of Home Assistant passed on): for the log only, never for a decision | Wim: with the browser's address |
| P26-3 | The log (all of it, as on stdout) also goes to **`/data/logs/shellylanman.log`**, 1 MB per file, 5 files (`.1` … `.4`), so it survives a restart. A file that cannot be written never stops the log on stdout. The Log page stays as P18-1 (this run, in memory). Replaces P18-1's "nothing on disk" | Wim |
| P26-4 | **A firmware update is followed to its end in the log**: `firmware.update` when it is sent, then `firmware.result` — `ok` with the old and new version, `unchanged` (back on line with the firmware it had: the update did not take, the case Wim saw; Gen1 never says why), `fail` (the device's `ota_error`, with its message) or `timeout` (not back within 15 minutes) | The reason for this section |
| P26-5 | **ShellyLanMan's own settings are actions too** (Wim, 2026-10-30): `settings` with the changed top-level settings and their new values (`changed=scan,archive scan={…}`; nothing when a save changes nothing; the settings hold no secrets), `mcp.settings`, `mcp.token` (never the token), `login` (wrong passwords as a failed `login` with the number of tries), `logout`, `password.set`, `password.off` (never a password) and `scan` (a rescan, also by the integration). The earlier free-form lines for the UI password became these action lines | Wim: "goed idee" |
| P26-6 | **What the devices do is logged as well**, as `event device.<what>` (actions stay `action …`), all four that were proposed (Wim, 2026-10-30): `device.offline` (warning; info with a note within 20 minutes of a reboot or update ShellyLanMan sent) and `device.online` with how long it was gone, only for a device that was on line and not on battery (those sleep); `device.restart` (warning) when the uptime went down without a restart by ShellyLanMan (power cut, crash, watchdog), with the uptime before; `device.new` for a device not in the archive (only with the archive in use) and `device.address` when its IP changed; `device.login` (warning) when it refuses the credentials; `device.firmware` once per version when a newer stable firmware is offered. Without a browser open the devices are read every 60 s (Q8), so an outage shows up to a minute late | Wim |

## 36. Release tarballs for running without Docker (2026-11-01, Wim)

A reaction on the announcement asked for a Proxmox container script on community-scripts.org. Their rules for a
new script (DevScripts pull request template, 2026-11): the application is at least 6 months old, actively
maintained, has 600+ GitHub stars and publishes official release tarballs; the script installs it bare-metal in the
LXC (no Docker) and fetches releases with `fetch_and_deploy_gh_release`. ShellyLanMan is a month old with a handful
of stars, so a script there waits. Wim: answer that, and provide the tarballs already, so that people without Docker
can go ahead; a README section on setting up a Proxmox container yourself. Wim builds a Proxmox host to test on.

| # | Decision | Why |
|---|---|---|
| P27-1 | **Every release gets tarballs** next to the image: `shellylanman_X.Y.Z_linux_amd64.tar.gz` and `…_linux_arm64.tar.gz`, each one directory with the static binary (the image's, from the Dockerfile's `binary` target), the systemd unit, `LICENSE` and `THIRD_PARTY_NOTICES.md`; and `SHA256SUMS`. Built by `tools/dist.sh` in the release job of the publish workflow. The names fit community-scripts' `prebuild` mode (a glob such as `shellylanman_*_linux_amd64.tar.gz`; the one top directory is stripped) | Wim; and community-scripts' "official release tarballs" |
| P27-2 | **A systemd unit** `packaging/shellylanman.service`: runs as a system user `shellylanman`, data in `/var/lib/shellylanman` (`StateDirectory`, `SHELLYLANMAN_DATA`), options with `systemctl edit`. No sandbox options beyond `NoNewPrivileges` for now: namespace options can fail in an unprivileged LXC; tightened once tested on Proxmox | Works the same in a Proxmox LXC and on any systemd Linux |
| P27-3 | **README *Without Docker (Proxmox LXC, any Linux)***: create the container, install from the latest release with checksum check, update, options, forgotten password. In an LXC the container has its own LAN address, so mDNS works without host networking | Wim |
| P27-4 | **No community-scripts script yet**: it is submitted when the requirements are met (spring 2027 at the earliest), after testing on Wim's Proxmox host | Their requirements |

## 37. Czech, the ninth UI language (2026-11-01, Wim)

A contribution: KissmanCZ (Jan Pichrt) translated the UI to Czech (pull request #8, merged by Wim). Extends F3: the
UI languages are en, nl, de, fr, es, it, bg, zh and **cs**; new UI strings go into all nine catalogues (the test
enforces equal keys and placeholders). The Home Assistant integration keeps its own eight for now.

Addendum (2026-11-02, Wim): the Home Assistant integration gets Czech too, for its 1.0.0 (shellylanman-ha
`translations/cs.json`); the app's option texts stay en and nl.

Addendum (2026-11-02, Wim): the app's option texts too, in all nine languages: everything ShellyLanMan ships for Home
Assistant is translated where the UI is.

## 38. One layout for the device tables, and the tables on a phone (2026-11-03, Wim)

Wim tests on a 1920 px screen, an ultrawide and a phone: the tables were too wide on a phone, Checklist did not fit
1920 px, and Devices had its sideways scroll bar below every row. A UI change, not a new feature.

| # | Decision | Why |
|---|---|---|
| P28-1 | **Devices, Checklist and Firmware start alike**: the tick box, **Status** (now with its heading), then **Device**: the name with the host name under it in brackets (ShellyScanner's extended host name on two lines); the other columns are each page's own. On Devices this joins ShellyScanner's *Device* and *Name* columns (T1): the joined column sorts by name (else host name), is always shown (not in the column chooser), the filter still has *Device* and *Name* apart, and the CSV keeps the two columns | Wim: one UI; the name is what people know a device by |
| P28-2 | **On a phone (below 640 px) each row is a card**: tick box, name and status on top, the other columns below with their heading before the value (Checklist two per line; Devices leaves empty values out; Firmware keeps its "-"). No sorting on a phone (no headings); CSS only, the desktop tables are unchanged | Wim: no scrolling sideways on a phone |
| P28-3 | **On the desktop only the Devices and Checklist tables scroll**, inside a card that fills the screen: one scroll bar each way, the sideways one always in view, headings that stay put | Wim's test at 1920 px |
| P28-4 | **Tab bars wrap** to a second line when they do not fit | Settings and About ran off a phone's screen |

## 39. Betas through ShellyLanMan too (2026-11-03, Wim)

Wim: with *Settings → Firmware → ShellyLanMan* the Firmware page showed no betas, with the devices checking themselves
it did; and the ⚡ button should always be there and follow the tick. Changes P25-2 (stable only) and §4.4 / F7.

| # | Decision | Why |
|---|---|---|
| P29-1 | **Local mode offers the beta too**: the newest beta in Shelly's index, when it is newer than the device's version, in the *New beta* column; an update to it comes from ShellyLanMan like a stable one (`/ota?url=`, `Shelly.Update {url}`), as do the copy button's link and the wizard's file. The beta file is checked like the stable one: Gen2+ by the SHA-256 in its URL (a beta whose URL is not on Shelly's file host for that model is left out), Gen1 by its build id and the SHA-256 of every part | Wim: the same choice as when the devices check themselves |
| P29-2 | **The *Local update* column always has ⚡** for a model in the index. It follows the tick: the beta when beta is ticked, else the stable version; greyed, with the reason, when that version is not newer than the device's. The wizard (and its phone link, `&stage=beta`) then gives that version | Wim |

Addendum (2026-11-03, Wim): **P29-3 — the wizard may flash the same (or an older) version again.** ⚡ is not greyed
when the device already runs the ticked version: the tooltip and the wizard say it is a re-flash, needed only in
exceptional cases. Greyed only when the index has no beta for a beta tick. An update through the API (*Update*,
MCP) still only goes to a newer version.

## 40. Shelly's release notes on the Firmware page (2026-11-11, Wim)

Wim: a clear reference to Shelly's release notes, with a link and a sign that it opens a new tab, above the table
and under the introduction of the Firmware page; not on every row.

| # | Decision | Why |
|---|---|---|
| P30-1 | **One line under the introduction**: "Shelly's release notes: Gen2 and newer · Gen1", each a link to Shelly's API documentation (`gen2/changelog/`, `gen1/#changelog`), in a new tab, with the ↗ every external link has and a tooltip that says so. Not per row: Shelly's changelog has one page per API generation, no anchor per model or version | Wim; Gen1 added because the page also updates Gen1 devices |
| P30-2 | Nothing is fetched: a plain link the user follows. No change to "no cloud" | The release notes stay Shelly's |

## 41. The right-click menu is for one row (2026-11-11, Wim)

Wim: with several devices selected, a right-click on one of them showed the menu for the whole selection, and
*Web UI* opened the pages of all of them; not what a right-click does. ShellyScanner (and ShellyLanMan until now)
keeps the selection when the clicked row is in it. Changes T16.

| # | Decision | Why |
|---|---|---|
| P31-1 | **A right-click on Devices or Checklist makes the clicked row the selection** (inside or outside the old selection) and shows the menu for that device only: one Web UI page, one device's settings or backup. Several devices: select them and use the buttons above or below the table | Wim: the usual behaviour of a right-click |

## 42. Checking the addresses for phones and devices (2026-11-12, Wim)

Wim: the address for phones (Settings → Firmware) was set to Home Assistant's own port (8123) instead of
ShellyLanMan's. The QR code of the firmware wizard then opened Home Assistant's start page, and the local
firmware download on that address cannot work either. An easy mistake: make it hard to miss.

| # | Decision | Why |
|---|---|---|
| P32-1 | **Settings → Firmware checks the saved addresses** for phones and for devices, when the page opens and after each save: ShellyLanMan asks `/healthz` there (redirects followed, as a phone does) and compares the random id of its own process in the `X-ShellyLanMan-Instance` header. *ok*: a short note; *other* (something else answers, or another ShellyLanMan): a warning with ShellyLanMan's own port; *unreachable*: a note that ShellyLanMan itself could not reach it, which phones or devices still may (another VLAN, NAT). Saving is never refused. Only the saved addresses are asked, never one from the request | Wim: prevent the mistake; a check that refused to save would block setups where ShellyLanMan cannot reach its own public address |
| P32-2 | **The help texts say it**: both QR codes (wizard and download) use the address for phones, and it is ShellyLanMan's own address and port, not Home Assistant's (8123). The section is now called *Address for phones* | Wim |

## 43. A device that refuses the login is asked less often (2026-11-26, Wim)

Until now a device that answers 401 was asked at every refresh, every 2 s while a page is
open, as in ShellyScanner. With a wrong password each ask is a failed login, and firmware
2.x locks the device for longer after each one (10 s up to 5 min; roadmap §1.1): the device
stayed locked, also for its owner on its own web page. Roadmap §1.4 item 2.

| # | Decision | Why |
|---|---|---|
| P33-1 | **After a 401 the device is asked again after 30 s, 1 min, 2 min and then every 5 min**; one round of reads counts once. Refresh, Login and new credentials ask at once; any other answer starts the waits from the beginning. The status tip says why and when: *asks for a password and none is set* or *refused the password*, and *asked again at …*. The same for BLU devices whose gateway asks for the login. The REST device has `loginRefused` and `loginRetry` | Wim: a good proposal; the longest wait equals the longest lockout |

## 44. From ShellyScanner 1.3.5 and shelly-mcp 0.1.3 (2026-11-26, Wim)

A first look at what changed upstream since ShellyLanMan started (ShellyScanner 1.3.4,
`a8e9b93`). ShellyScanner's branch `1.3.5_status` (up to `993b4ccb`, 2026-11-25) is still
"1.3.5 alpha"; Wim chose to take the small device changes now and leave the bigger
features until 1.3.5 is released.

| # | Decision | Why |
|---|---|---|
| P34-1 | **Taken from ShellyScanner 1.3.5**: Shelly i4 Gen4 `S4SN-0A24X` (as the i4 G3: four inputs with their webhooks, Sensor Add-on, backup and restore; `ShellyI4G4`); LOQED Gateway `S0GW-0ABT001` listed without modules (`LoquedGateway`, named "Loqued Gateway" there); BLU model ids 0x18 KB, 0x20/0x21 Door/Window Mini/Outdoor ZB, 0x28 B2, 0x203A "Blu X", "Door/Window" spelling, and an unknown id takes the component's `attrs.model_idname` (`BTHomeDevice`); restore sets `Modbus.SetConfig {enable}` when the backup has it (`AbstractG2Device`). The 2PM on 24 V DC fix (missing `pf`/`voltage` as 0) was already so here; a test now says it | Wim: the small device things |
| P34-2 | **Not taken (yet)**: an XT1 with an unknown service type becomes an unmanaged device in 1.3.5 (here still "XT1", with backup) — asked; the alternative-firmware panel, bulk Input mode / Power-on default, the "ask credentials" option, Select ghosts, the table filter — wait for the 1.3.5 release | A behaviour change, and alpha features |
| P34-3 | **From shelly-mcp 0.1.3** (reference only, no code): `shelly_schedule_set` accepts the device's whole timespec grammar (5/6/7 fields, @ shorthands, @sunrise/@sunset with offset and days, @random — Shelly API docs) and refuses more than 5 calls | Wim |

## 45. From ShellyScanner 1.3.5 beta: restore and Nolu (2026-12-12, Wim)

`1.3.5_status` up to `21b9a3be` (2026-12-11, beta).

| # | Decision | Why |
|---|---|---|
| P35-1 | **Restore sends `sys.ui_data` (without `device_revision`) and `sys.rpc_udp`** in the same `Sys.SetConfig`, when the backup has them (`AbstractG2Device.restoreCommonConfig`). RPC over UDP applies after a restart of the device (Shelly API docs) | Wim: a restore lost them without a message |
| P35-2 | **Nolu Floor/Mosaic/Hexo/Trigon/Bars and the IR Controller** are known models. A known model can be restored, so their restore steps come with the names: inputs and `LedStrip.SetConfig`, `IR.SetConfig`. Learned IR codes are in the backup but not restored, as in 1.3.5 beta. No readings or control of the strip and the IR codes: no device or fixture | Wim: the names; a name alone would give a restore that silently does half |
| P35-3 | **`Zigbee.SetConfig` stays in the restore**, though 1.3.5 comments it out (since `efd836f6`, 2026-10-26, no reason given) | Until the reason is known |

## 46. Devices that only speak HTTPS (2026-12-21, Wim)

GitHub issue #18: a user whose ~100 devices use TLS. Reproduced on the test plug (Plug S Gen3,
2.2.0): with `enhanced_security` every plain HTTP request, the WebSocket upgrade too, answers
`307` to the same path on `https://`; ShellyLanMan then calls the device offline (*certificate
signed by unknown authority*). See `docs/roadmap.md` §1.2. ShellyScanner has no HTTPS.

| # | Decision | Why |
|---|---|---|
| P36-1 | **HTTPS is found, not configured**: a device stays at its `ip:port`; when it answers `307`/`308` with a `Location` on `https://` and the same host, ShellyLanMan remembers that address's HTTPS port (in memory) and talks HTTPS and `wss://` to it from then on. Discovery stays on port 80: the device always listens there | Devices with and without HTTPS live side by side; nothing to set per device |
| P36-2 | **Trust, in order**: (1) a CA the user loads (Settings → Security, PEM, one or more certificates; e.g. the mkcert root): a certificate that chains to it and names the device's address is accepted; (2) otherwise the device's pinned certificate: its SHA-256 fingerprint, as `openssl x509 -fingerprint -sha256` and browsers show it, per IP address | Wim: both |
| P36-3 | **Pin on first contact is a setting, on by default**. Off: a new HTTPS device stays in status *certificate* until the user trusts it | Wim: the user's choice; ~100 devices one by one is unworkable as default |
| P36-4 | **A changed certificate is never accepted automatically**: the device gets status *certificate*, the Devices page shows a banner, and the user trusts the new one in a prompt that shows the old and new fingerprint, subject and validity (API: `confirm: true` and the fingerprint shown) | Wim: an update, then a prompt |
| P36-5 | **Before trust only `GET /shelly`** (no credentials) is sent to an untrusted certificate, so the device can be listed and named; nothing else and never a password | A device must be visible to be trusted |
| P36-6 | **Pins are kept in `/data/certpins.json`** (not secret) and listed in Settings → Security with *Forget*; the CA in `settings.json`. No MCP tool trusts a certificate: that is the user's decision in the UI or REST API | A security decision stays with the person |
| P36-7 | **Not now**: uploading certificates to devices (`Shelly.PutHTTPServerCert`…), switching `enhanced_security`, firmware from this server to an HTTPS-only device (untested) | Roadmap §1.4 out of scope / to test |

## 47. A locked device counts as a refused login (2026-12-21, Wim: "doe maar")

Hardware test on the ShellyTestPlug (Plug S Gen3, 2.2.0, enhanced security, a password set;
`docs/hardware-tests.md`): after about four wrong logins the device answers
`429 Too Many Requests` to **every** client, also to the right password, for about 15 s,
then 26 s, up to about 5 min; requests during the lock keep it locked. ShellyLanMan 1.3.0
showed such a device as *error* (`device HTTP 429`), and that answer restarted the waits of
P33-1, so it kept asking: the owner's own login failed about one time in six.

| # | Decision | Why |
|---|---|---|
| P37-1 | **HTTP 429 from a device is a refused login** (`shelly.ErrLocked`, wraps `ErrUnauthorized`): status *login*, `loginRefused`, and the waits of P33-1 keep growing (30 s, 1 min, 2 min, 5 min) | the same robustness as P33-1; measured after the change: status stays *login*, the waits grow, the device is locked only briefly after each of ShellyLanMan's tries |

## 48. The Pro 3EM with Matter (2026-12-21, Wim: "doe maar", GitHub issue #21)

Newer Shelly Pro 3EM units (sold as Pro 3EM v2) report `app: "Pro3EMM"` instead of `Pro3EM`:
the same model (`SPEM-003CEBEU`), the same profiles and components, an extra `matter` field in
`Shelly.GetDeviceInfo`. Shelly's update index lists it separately as "Pro 3 EM with Matter"
(`updates.shelly.cloud/update/Pro3EMM`, with an add-on variant `Pro3EMMProAddon`), with its own
builds of the same versions. ShellyScanner (up to its 1.3.5 branches of 2026-12-18) does not know
the app either and shows these units as *Generic G2*; so did ShellyLanMan 1.4.1.

| # | Decision | Why |
|---|---|---|
| P38-1 | **`Pro3EMM` and `Pro3EMMProAddon` are handled as a Pro 3EM** in the registry (type name *Shelly Pro 3EM (Matter)*, Pro device), the readings (three phases + neutral, Sensor Add-on) and backup/restore; the type id stays what the device reports, so firmware is looked up under its own app | the same device with another firmware; a name of its own keeps the two apart in the type column and in the access-point firmware wizard. A backup of one restores only onto the same app (`compatibleModels`), as for every other model. Tested with a fixture and against a real Pro 3EM (no Pro3EMM available) |

## 49. No unidentified row next to a listed device (2026-12-23, Wim: "goed idee")

After a firmware update the ShellyTestPlug (custom mDNS name `ShellyTestPlug`, no MAC in it)
announced itself while it was still starting; the probe timed out and an unidentified row
(`addr:192.168.0.150:80`, *Generic*, error) was added next to the listed plug. It only left when a
retry (every 2 min) identified the plug, which with a flaky Wi-Fi took long.

| # | Decision | Why |
|---|---|---|
| P39-1 | **An unidentified row is not added at an address where an identified device is listed** (one ShellyLanMan talks to: online, offline, login, searching; not a stored ghost). Rows already there leave when any identified device, also an unknown model (*Generic G2*), is created at that address | the address is that device; the row only stood in error next to it. Accepted (Wim): another, unidentifiable Shelly that takes the IP of a listed device that is away is not shown as an error row |

## 50. Feedback on checklist actions (2026-12-27, Wim: "je mag dat al bouwen"; roadmap 3.1)

Two devices ticked, then **AP**: the page showed nothing while the request ran, so Wim clicked
again; each click still used the table as drawn before and sent the same change (11 times in the
log, every one `result=ok`).

| # | Decision | Why |
|---|---|---|
| P40-1 | **Every checklist action that writes asks first**: the dialog names the setting, the new state and the devices (up to five names); Cancel sends nothing. **While it runs** every action button waits (Web UI stays) and the clicked one shows a spinner; afterwards a toast gives the result (`ok` and `failed` counts), and failures still open the error list | Wim: confirmation and feedback; the wait also stops the repeated requests. ShellyScanner's toolbar acts without asking; ShellyLanMan's own |
