# AGENTS.md

## Project overview

Kiusan is a small self-hosted scheduling web app. A user creates a meeting
poll (title, contact email, description, candidate dates with optional
times in a per-meeting timezone, and an end date) and gets two random
URL links on the same route: a respondent link `/meet/<key>` to answer
the poll, and an admin link `/meet/<adminKey>` to manage it (the
organizer answers through it too). Respondents are identified by a
per-poll browser cookie — there are no user accounts.

Written in Go with the Fiber v3 web framework (v3.6.1). Storage is pluggable
behind `store.Store` (`store/`, embedding `MeetingStore` + `VoteStore`),
backed by GORM on the relational engines (sqlite — the default — plus
mysql, mariadb, postgres), selected via the app configuration (env vars
over a config file — see Commands → Configuration and `config.go`).
GORM schemas are auto-migrated at startup (additive-only).

Feature state (see `static/index.html`):
- "Schedule Meetings" — implemented end to end: the create/edit form
  (`/meet-form`), the two-link meeting page (respondent answer form
  with the green / yellow / red mark toggles — the red ✗ "no" is an
  explicit stored mark, toggled like the others; unmarked slots
  render neutral (no tint, no glyph) in both form row and matrix —,
  submitted-answers matrix, admin link
  boxes, poll
  edit, answer management), the per-poll identity cookie with CSRF
  token, poll expiry, the prefilled poll edit that keeps both links,
  and the admin-side poll lifecycle (close / re-open / delete, with a
  dedicated 404 page for deleted links). The answers table ends with
  the per-slot totals rows (`Yes`, plus `Yes + Maybe`) with the row's
  highest cells styled like the mark cells (green tint + text), the
  rows labelled a localized `Total` prefix + the mark's symbol (e.g.
  `Total ✓`, `Total ✓ (✓)`) — no totals on a single-signup poll, and
  none on the user page while respondents are hidden (the admin page
  keeps them). The totals block is collapsible (see Gotchas → Totals
  rows): it starts collapsed for every view, a "Total" caption with a
  chevron beneath the table flips it open and closed, and the state
  sticks per poll (a localStorage pin, both links sharing it — a
  viewer who opened the block last keeps it open on later visits).
  A closed poll's admin may mark one or more slot columns
  final (`Meeting.FinalSlots`) — the slot the meeting landed on —
  framed + labelled in both links' answers tables, with the admin's
  check-only toggle buttons in the table's footer row (see Gotchas →
  Final marks); re-opening with
  finals set warns and clears them, and single-signup polls carry no
  final marks. Both meeting pages offer a `.ics` download where the
  content rules carry a slot: a single-signup poll's viewer gets their
  own "yes" slot (the identity cookie is read, not minted; a slot they
  merely marked "no" is not downloadable), a closed
  regular poll's finals are public — zero-length events in the poll's
  zone (date-only slots all-day), named from the title's slug.
- "Vote on Something" — implemented end to end: the create/edit form
  (`/vote-form`; title, contact email, description, up to 20 options
  with stable IDs — each option may also carry an image (see Gotchas →
  Option images: the label is optional while the row has an image) —,
  the four exclusive voting types — `yes/no` (the
  create default), `yes`, `yes/maybe/no`, and "voters may write a note
  per option" — the "pick only one option" and "must answer each
  option" checkboxes that grey out the voting types they are invalid
  with, and an end date), the two-link vote page (the form row + the
  submitted-answers matrix with mark toggles or per-option note
  inputs, the must-answer submit gate, answer edit/delete, admin
  answer management, the prefilled poll edit that keeps both links,
  and the admin lifecycle close / re-open / delete with the dedicated
  404 page for deleted links), the per-vote identity cookie with CSRF
token, and the per-choice totals rows per voting type (`Yes` always,
  `Yes + Maybe` + `Maybe` in yes/maybe/no, `No` in yes/no and
  yes-maybe/no; none for free text) with the row's highest cells
  styled like the mark cells (green / amber / red tint + text), the
  the rows labelled `Total` + the mark's symbol — the admin page keeps
  them while respondents are hidden or the vote form's hide-totals
  option is on. The block is collapsible like the meeting's (see
  Gotchas → Totals rows). An image option's column header renders the label above
  a ~64px thumbnail; clicking the thumbnail opens the full image in a
  lightbox (fit to the viewport, the greyed backdrop, Esc / × /
  backdrop close, the ←/→ keys + the prev/next arrows cycling; the
  controls are positioned by JS around the largest image of the cycle
  so they never cover an image, the arrows hidden on a single-image
  vote). The block is set off from
  the answer rows by a borderless gap row (the vote's totals carry no
  combined yes + maybe row). A closed vote's admin may likewise mark
  one or more option columns final (`Vote.FinalChoices`, keyed by the
  options' stable IDs) — same footer-toggle/frame/warning mechanic on
  every voting type, free text and single-choice included.
- "Email" — the mail backend (the external SMTP relay, `mail.go` + the
  `KIUSAN_SMTP_*` config keys): the forms' optional contact email +
  the answer-notification opt-in below it (a toggle, default off; a
  "leave the field blank to receive no emails" hint) — both hidden
  while the relay is unconfigured, like the polls' contact line on
  their pages —, the create / address-changed confirmation with both
  links, and the respondent add/edit notifications (the organizer's
  own admin-link answer excluded), plain-text localized mails sent
  async (failures logged, never blocking) — see Gotchas → Email.

## Commands

- Build: `go build ./...`
- Vet: `go vet ./...`
- Run: `go run .` (listens on `:8080`, default sqlite storage in
  `./meetings.db`)
- Other backends (the DSN is always assembled from these parts — there
  is no `KIUSAN_DSN` any more):
  - `KIUSAN_STORE=sqlite KIUSAN_DB_NAME=other.db go run .` (a non-default sqlite file)
  - `KIUSAN_STORE=mysql KIUSAN_DB_HOST=localhost KIUSAN_DB_USER=user KIUSAN_DB_PASSWORD=pass KIUSAN_DB_NAME=kiusan go run .`
    (mariadb: the same parts with `KIUSAN_STORE=mariadb`)
  - `KIUSAN_STORE=postgres KIUSAN_DB_HOST=localhost KIUSAN_DB_USER=user KIUSAN_DB_PASSWORD=pass KIUSAN_DB_NAME=kiusan KIUSAN_DB_SSLMODE=disable go run .`
- Test database: `go run ./tools/testdb -o test.db` recreates the seed
  sqlite file (six answer tables at every defined size cap — two 100-slot
  meetings x 100/50 respondents, four 20-option votes covering all voting
  types — 50-year end dates; it prints each table's admin + user links);
  the seed is **committed** (deliberately not gitignored) so a dev can run
  the size-capped tables without generating them — re-running the tool
  overwrites the file; run the server on it with
  `KIUSAN_DB_NAME=test.db go run .` (the sqlite data file is
  `$KIUSAN_DATA_DIR/<db.name>`, default `./meetings.db`).
- Configuration: every key resolves env (`KIUSAN_*`) > the config file
  (`$KIUSAN_DATA_DIR/kiusan.yaml`) > the built-in default. The file
  mirrors the effective settings: on every start, values given via env
  are written into it (overwriting old values), plus the auto-generated
  CSRF secret on first run — 0600, app-managed; hand edits to keys the
  env does not provide survive. Removing an env var does not undo it (the
  persisted value stands) — edit the file to change a persistent setting.
  Keys:
  `KIUSAN_PORT` (listen port, default 8080), `KIUSAN_BASE_URL` (the
  public origin for the copyable link boxes; `https://` enables Secure
  cookies), `KIUSAN_SECRET` (the CSRF secret — while no source sets it
  it is generated once and persisted to the config file), `KIUSAN_DEV`
  (template reload + parse logging + the store's per-operation trace),
  `KIUSAN_STORE` (`sqlite` / `mysql`
  / `mariadb` / `postgres`), `KIUSAN_DB_HOST` / `KIUSAN_DB_PORT` /
  `KIUSAN_DB_USER` / `KIUSAN_DB_PASSWORD` / `KIUSAN_DB_NAME` (relational:
  the database name; sqlite: the data-file name) / `KIUSAN_DB_SSLMODE`
  (postgres, default `disable`), `KIUSAN_FINISHED_TTL` (the retention of
  finished polls in months, default `6`, validated `1`–`120` where the
  value is provided — env and file, before the default can swallow a 0;
  feeds the janitor's purge and the deletion date shown on the poll/vote
  pages), `KIUSAN_SMTP_HOST` / `KIUSAN_SMTP_PORT` (default `587`) /
  `KIUSAN_SMTP_USER` / `KIUSAN_SMTP_PASSWORD` / `KIUSAN_SMTP_FROM` /
  `KIUSAN_SMTP_SSL` (`starttls` / `implicit` / `insecure`, default
  `starttls`) — the external SMTP relay: while `host` + `from` are set
  the mail feature (and the forms' email fields + the polls' contact
  line) is on — see Gotchas → Email, and `KIUSAN_DATA_DIR` (env-only —
  the config file and the sqlite file live there, default `.`).
- Release: to ship a version, edit `VERSION` (the one-line semver at the
  repo root — the single source of truth, embedded into the binary by
  `version.go` and shown in the footer of every page), rebuild, commit,
  and (optionally) tag the commit `v<version>` — the tag is bookkeeping
  only; the version lives in the file, not the tag.
- Tests: `go test ./...` (add `-race` in CI) — `smoke_test.go` runs the app
  in-process (no server, no network) and covers page rendering (the
  footer's release version among them), favicon/static serving, the 404
  fallthrough, a full meeting
  create -> redirect -> read round trip (timezone-aware slots), the form's
  timezone select (alphabetical options, the labels carrying the standard
  UTC offset in parentheses on the entity-decoded body), form validation
  (missing title, zero selected dates, bad/malformed dates and times,
  invalid timezones, encoding), and the
  random URL key contract; `poll_test.go` covers the answer
  lifecycle on the two-link model (identity cookie + CSRF, answering,
  visibility / hide-users, single-slot enforcement, the totals rows
  (placement below the form row, the max-cell highlight, the
  single-signup / hide-users visibility, the collapsed-by-default
  toggle pin), answer edit/delete, admin
  answer management, poll edit with stable links and mark pruning,
  expiry and prolongation, the admin poll lifecycle (close / re-open /
  delete, incl. the dedicated 404 page for deleted links), the
  final-slot marking (the closed-poll toggle, the user-key /
  unknown-slot / open-poll / single-signup gates, the re-open
  clearing, and `TestMeetFinalSlotsPrunedOnEdit` for the edit-time
  pruning + the single-signup wipe), the clickjacking headers, the
  urlencoded-only POST gate, and the .ics download (`TestMeetICS`:
  the single-signup own-slot gate — the stranger / answerless
  identities 404, the download-name headers, the closed regular poll's
  public final slots (timed + all-day), the re-open clearing);
  `vote_test.go` covers the vote form (render, create, the vote-type
  and field validation incl. the mode-checkbox combinations, the
  pre-checked edit form), the vote page per voting type (render, the
  single-choice rules, the neutral unmarked cells of a plain yes/no
  vote), the answer round trips (incl. the type-specific rejections:
  no `n` mark in `yes`, no `m` outside yes/maybe/no, max one yes / note
  in single-choice, the must-answer completeness 400 in mark and
  freetext modes), the totals rows per voting type (the per-type row
  set, the max-cell highlight, no rows on free text, the hide-users
  and hide-totals admin visibility, the hide-totals option stored +
  edit-preserved, the collapsed-by-default toggle pin (incl. no toggle
  on free text)), and the edit semantics (stable option IDs,
  text-change / delete / reorder answer handling, the vote-type flip's
  mark/note pruning, the final-option marking
  (`TestVoteFinalChoices`: the closed-poll toggle, the gates, the
  re-open clearing)); `i18n_test.go` covers the locale resolution
  order (cookie → `Accept-Language` → English) and base-tag matching,
  the dropdown's selected state + `data-implicit` (cookie / header /
  default), the `/i18n/boot` + `/i18n/:lang` contract (merged dicts, the
  English fallback for unshipped tags, 404 for malformed tags), key
  parity between catalogs, and that every `data-i18n*` marker in the
  templates names a key the English catalog defines; `config_test.go`
  covers the configuration layer (the env > file > default precedence
  per key, the 0600 file contract — first-run creation with the generated
  secret + stability, the env values written back over the file's values
  while the file's other values survive, the env-secret persistence, the
  explicit dev-off persistence, a file without a secret gaining one —,
  the data-dir location, the port/file validation errors, the
  `KIUSAN_FINISHED_TTL` precedence + range validation (an out-of-range
  provided value fails before the default swallows it), the startup
  config dump's pinning (`TestConfigLog` / `TestConfigLogGenerated` —
  the per-key source lines, the three redacted secrets, no secret leak)
  + the `TestConfigDSNRedacted` password-masking table, and the
  per-backend DSN construction incl. postgres password escaping + the
  missing-user errors). The end dates the
  suites submit are derived from now (`futureEnd()` / `testEndDate()`
  in `smoke_test.go`) — a fixed calendar date would rot the suite, since
  `parseEndDate` rejects past end dates; the candidate slots stay fixed
  (a slot may be in the past, an end date may not), and the poll-D
  forced expiry is a derived past date the same way. `htmltest_test.go`
  holds the parser-based page assertions shared by the suites:
  `parsePage` (`golang.org/x/net/html`), `hasClass` / `elemsByClass`,
  `answersTable` + `tbodyRows` + `rowTds` + `nodeText`, `totalsRows`,
  `hotCells`, `totalsToggle`, and `tableShape` (the answers table must stay rectangular
  — every row the same column span — the guard against stray injected
  closing tags); the totals-row assertions in `poll_test.go` and
  `vote_test.go` are structural on that tree, and `tableShape` runs on
  the smoke, poll, and vote page reads. `store/store_test.go` covers
  the GORM backend on an in-memory sqlite (the `Open` dispatch: empty
  kind → sqlite + the default data file, missing DSN, unknown kind;
  `Create`'s key minting, the two-link resolution, the field round
  trip, `Delete`; the CAS `Update` / `UpdateVote` — success bumps
  `Generation`, a stale stamp returns `store.ErrConflict`, the
  `final_slots` / `final_choices` fields round-trip through the maps;
  plus AutoMigrate's idempotency on re-open, the `PurgeFinished` /
  `PurgeFinishedVote` retention sweep (the per-state matrix, legacy
  nil-stamp fallback), the `TestStoreTrace` dev-mode operation trace
  (one line per create / load / save / CAS conflict / delete, the lines
  carrying no link key), and `Maintenance`),
  `database/database_test.go`
  the JSON-in-TEXT codec contract of the five list types (`TimeSlice`,
  `StringSlice`, `AnswerList`, `ChoiceList`, `VoteAnswerList`: round
  trips, nil → `[]`, malformed / mistyped `Scan` → error) plus the
  `FinishedAt`/`DeletionDate` retention helpers (the earlier-of rule,
  the legacy nil-stamp fallback, calendar-month arithmetic), and `helpers_test.go`
  table-driven unit tests for the pure helpers (`rowMax`, `slotKey`,
  `parseEndDate` / `endOf`, `matchLang`, `csrfToken`, `absURL`,
  `isFormPost`, `validVoteMark`, `assignChoiceIDs`,
  `voteChoiceImageIDs` / `anyRowHasImage` / `diffImageIDs` (the
  image-ownership helpers), `pruneVoteAnswers`,
  `zoneLabel`, `offsetLabel` / `zoneOptionLabel` (the dropdown labels),
  `collectMarks` / `collectVoteAnswers` through a live form ctx via
  `probeForm`, `toggleFinalSlot` / `pruneFinalSlots`,
  `toggleFinalChoice` / `pruneFinalChoices`, the store-startup policy
  (`nextStoreBackoff`'s 1s → 30s capped sequence, `storeErrIsFatal`'s
  marker classification incl. the wrapped + multi-line pgx forms, and
  `openStoreUntilReady`'s retry + fail-fast with an injected open/sleep);
  `ics_test.go` pins the
  `.ics` builder + the download-name rules (the exact CRLF document on
  a fixed instant, the UTC `Z` and the `VALUE=DATE` all-day shapes,
  the chronological order + byte-stability, the 75-octet fold + the
  text escaping, the filename slug table); `image_test.go` pins the
  option-image upload pipeline (`processUpload`: the shrink-only resize
  into the 256 + 1024 stored sizes with no upscale of a smaller source,
  the two rejection codes, the 20000px gate reading the header alone,
  `flattenAlpha`'s transparent-over-white composite, `encodeJPEG`'s
  byte contract) and `vote-img_test.go` the upload + serve routes
  (the multipart round trip, the per-file result codes in order, the
  oversize gate before decode, the file-count cap, the no-files 400, the
  immutable jpeg serve, the 404 for an unknown ID); the `VoteImage` store
  round trip (`PutVoteImage` / `GetVoteImage` both sizes, the one-entry-
  per-ID info list, `ReferencedVoteImageIDs`, `DeleteVoteImages`, the
  `DeleteVote` cascade) and the `PurgeFinishedVote` retention sweep are
  pinned in `store/store_test.go`; `image.go` + the `janitor` image sweep
  are covered by `image_test.go` + `janitor_test.go`; `mail_test.go`
  pins the mail backend against a tiny in-test plaintext SMTP stub (the
  `insecure` relay mode): `validEmailAddr`'s acceptance, the forms'
  email block + the pages' contact line rendering off on / on the
  relay, an edit keeping a stored email while the relay is off + a
  fresh confirmation on a changed address (none while unchanged), the
  create's confirmation with both links (meeting + vote), the
  respondent's add + edit notifications, the organizer's own
  admin-link answer staying silent, and the malformed-address 400 —
  the send path pinned end to end in-process, no CI change. The suites
  run on GORM-sqlite; each test chdirs into
  `t.TempDir()` and opens a throwaway store, so the dev data files are
  never touched. Coverage: main ~88%, store ~80%, database ~77%.
- CI: `.github/workflows/tests.yml` (push to main + PRs): `go build
  ./...`, `go vet ./...`, `go test -race` with an 80% total-coverage
  floor (currently ~86%) — the coverage run is scoped to the app
  packages (`go list ./... | grep -v '/tools/'`): the dev-only
  `tools/testdb` seed tool has no tests of its own, and a 0% package in
  the combined profile would drag the module total below the floor — and
  the floor check prints a message when it fails, `node --check` on
  every `static/js/*.js`, the jstest npm suite, and the e2e Playwright
  job (Playwright + Chromium installed with `--with-deps`, the suite
  starts its own seeded server — see E2E tests) — sqlite-only, no
  external services; the workflow file is lintable locally with
  `actionlint` (devcontainer) while CI has no such check.
- JS tests: `npm --prefix jstest install && npm --prefix jstest test`
  (a standalone `node --test` package in `jstest/`) — the real
  `static/js/*` scripts are injected inline into jsdom in the browser's
  load order (locale.js from the header, page.js ahead of poll.js /
  vote.js, dater.js on the form page) against DOM fixtures mirroring the
  template markup, and cover: the dater picker (calendar rendering,
  select/deselect, past-day disabling, add-time-to-all, per-date times
  incl. Enter, chip removal, the clear buttons, the submit slot
  serialization, the submit gate (disabled until at least one date is
  selected) + the date hint (visible while empty, the disabled-submit
  click flash, hidden after a pick), the seeded edit-mode prefill, the
  timezone prefill /
  edit-mode keep, the character counters, the single-signup wipe
  warning, the locale-switch re-render), the vote form's choice-row
  picker (`chooser.js`: the submit gate = a label *or* an image per row
  + the gate-hint flash, the per-slot single-image upload (pick =
  first file only with a FormData body check, drop = fill / replace),
  the slot/row drop-scope no-ops + the `dropping` / zone
  `drop-target` drag marks, the multi-image zone's append-a-row-per-
  photo (drop + the live-`FileList` picker snapshot) + its trailing-
  empty-row subsumption, the row's add / remove / move / drag reorder
  (the landing line's
  on-pickup show, the stay-put over the row gaps, the nearest-midpoint
  flip) + the hidden-field reindex, the mode-checkbox interlock, the
  character counters), the poll
  answers-table behaviour (the mark toggles, mark switching, the
  explicit red no mark (toggles like the others — a "no" is stored
  like any mark, unmarked cells stay neutral — and a "no" never marks a
  single-slot poll), the submitted-rows-untouched invariant, the single-slot
  grey-out incl. the disabled-button guard, the edit-row prefill, the
  sticky-header activation (the `table-sticky` class + the measured
  `--th-*` offset vars), the totals toggle (the collapsed default, the
  flip, the pre-footer frame-edge move, the per-poll pin (the open
  write / close removal, the stored-open hydration incl. the frame
  edge, the other-key isolation))), the vote answers-table behaviour (the per-type toggles, the yes vote's
  missing no-button, single-choice yes-exclusivity, the free-text
  note gate, the must-answer submit gate incl. the disabled-submit
  hint flash, the image lightbox (open on the thumbnail, close on the ×
  / backdrop / Esc with the focus return, the ←/→ key cycle + wrap,
  the prev/next button cycle, the controls' positioning around the
  largest image of the cycle, the arrows' hidden state on a
  single-image vote, the vote's totals toggle (collapsed + the flip,
  the per-poll pin (the open write + the stored-open hydration)))),
  and
  the locale display + dictionary swap (the
  cookie → browser resolution, the date-value contract per `data-*` key
  in the poll's zone, the UTC-offset annotation, the marker swaps,
  the `data-i18n-prefix` suffix keep, the select's effective-language
  sync, the dropdown fetch, the pin/un-pin cookie policy (pin on
  deviation from the implicit, delete on return to it), the
  back/forward-restore reconciliation (the stale-dictionary fetch on a
  bfcache hit, the current-dictionary re-apply on a re-parsed stale
  body, the fresh-load no-fetch, the failed-fetch no-ops (in-place and
  on a restore)).
- E2E tests: `npm --prefix e2e install && npm --prefix e2e test` (a
  standalone Playwright package in `e2e/` — the Chromium browser comes
  from the devcontainer's image, `npx --prefix e2e playwright install
  chromium` once on a bare host) — `playwright.config.mjs` starts the
  real server itself on `:8080` with a throwaway `KIUSAN_DATA_DIR` (so
  the dev data files are never touched): the `webServer` command first
  seeds that data dir with `tools/testdb` (the same file as `./test.db`
  for dev, so the specs can use the real size-capped tables) and
  redirects its link list to `<dataDir>/seed.txt`, which the specs read
  via `env.mjs`; `KIUSAN_DB_NAME=test.db` — the webServer's env also
  carries a dummy `KIUSAN_SMTP_*` relay (the forms' email fields render
  only while one is configured; the test server's sends just log a
  refused connection); `reuseExistingServer` is off
  (the suite seeds + mutates that DB, so a reused server would sit on
  the wrong data file). The specs pin what jsdom fakes: the locale
  contract in a real browser (the in-place dropdown switch — no
  navigation, the cookie pin, the un-pin back to the implicit language —
  and the back/forward-restore the jsdom suite fakes with a synthetic
  pageshow), the sticky table header with its real measured offsets (the
  `--th-N` vars, the pinned `thead` after a real scroll of the
  `.table-scroll` region, which scrolls both axes on the seeded 100×100
  meeting), the create → answer → organizer-view golden paths for the
  meeting and the vote (through the real form UIs — calendar + per-date
  time row + submit gate, choice rows + the mode-checkbox interlock —,
  a fresh-identity second context answering through the user link with
  the shipped JS wiring, the matrix + totals + per-row management
  picking the answer up), the theme (theme.js has no other coverage —
  the live `prefers-color-scheme` follow while no cookie is set, the
  toggle's pin + aria-label swap + the pin outliving system changes, the
  server-rendered `theme-dark` class from the cookie on a plain
  response), the admin-side poll/vote lifecycle end to end on the seeded
  tables (the close → final-mark → accent frame on both links → two-step
  re-open that clears the marks; the two-step delete → the dedicated 404
  gone page for both dead links + the identity cookie expiring; a
  single-choice vote keeps the final marks), the submit gates' real-
  coord clicks on the disabled submits (CSS `pointer-events: none` lets
  the click land on the form — the `err` hint flash appears and is
  dropped on `animationend`, the URL never changes; the dater's gate
  lifts and its hint hides once a day is picked, the vote's must-answer
  gate lifts once the answer is complete), the date values against real
  ICU in the poll's zone (the tz annotation's offset computed live in
  the browser — DST-dependent, never hardcoded —, the time cell pinning
  the zone, and the German re-format of the date labels after a locale
  switch), the image-options journey on a real form (a hand-built PNG
  through the file picker + a second through the multi-image zone's
  append, the row's thumbnail + stored ID, the row order becoming the
  column order, the header thumbnails, the lightbox open/close + the
  two-image arrow cycle), the
  back/forward-restore convergence (headless Chromium does
  not bfcache-park these pages, so the spec pins the converged outcome,
  not the parking: the UI strings of a page whose locale was set on a
  later page, the re-synced dropdown, the re-formatted date titles, and
  the answer form live after restore), `totals.spec.mjs` (the totals
  block's flip in a real browser + the submit bar's movement, the
  state sticking across a reload + the per-poll isolation, on a fresh
  small poll — the seeded tables scroll internally), and the
  per-client create rate limit (the 21st creation in a minute 429s — the spec spawns its own
  server on `:8081` with its own data dir and kills the process group
  in teardown, because the shared suite's server serves every spec from
  one IP and its 20/min create budget can't be probed). CI runs it as
  a job (Playwright + Chromium with `--with-deps`), and the suite stays
  fast (a few seconds against the server, one worker, no sleeps).

## Layout

- `main.go` — server setup only: the package-level `db` global
  (`store.Store`, opened in `main` from the config via `store.Open`),
  the per-client rate-limit consts, the store-startup wait loop
  (`openStoreUntilReady` + `nextStoreBackoff` + `storeErrIsFatal` — see
  Gotchas → Store startup), the embedded `data/timezones.txt`
  (loadable-filtered + sorted into `timezoneList` at process start),
  `zoneOptionLabels` (the dropdown option labels — the display name plus
  the standard non-DST UTC offset in parentheses, e.g.
  `Europe/Berlin (UTC+1)` — precomputed at process start), and the
  `zoneLabel` / `standardOffset` / `offsetLabel` / `zoneOptionLabel`
  helpers,
  `initRoutes` (the security-header middleware, the i18n endpoints, the
  four static-dir middlewares, the per-route rate limiters, and all
  page/form routes: `GET/POST /meet-form`, `GET /meet-form/edit/+`
  (admin key only), `GET/POST /vote-form`, `GET /vote-form/edit/+`,
  the vote image routes (`POST /vote-img` — the multipart upload, riding
  the create rate limit —, `GET /vote-img/+/thumb` registered ahead of
  the `GET /vote-img/+` full-image gobbler, the more-specific-first
  pattern of `/meet/+/ics`),
  `GET /meet/+` + `GET /meet/+/ics` (the .ics download, ahead of the
  gobbler) + `POST /meet/+/answer|answer/edit|answer/delete` +
  the admin lifecycle `POST /meet/+/close|reopen|delete|final` (the
  answer/lifecycle routes register the shared `pollOps` builders —
  `meetOps.postAnswer()`, `meetOps.setFinal()`, …), the same routes
  for `/vote/+`, and the 404 fallthrough), and `newApp`
  (template engine, the `zoneOption` + `final` template funcs (the
  precomputed option labels; the final-mark membership test for the
  highlighted cells), a 50 MB `BodyLimit` (the default 4 MB would cut
  the image upload's 20 × 10 MB short), the request logger whose
  `Skip` covers every capability URL (incl. `/vote-img/`) so link keys
  never reach the log). `main` also emits the startup version line
  (`kiusan <version> starting`), wires the store's dev-only operation
  trace (`store.Tracef` → `log.Printf` while `KIUSAN_DEV` is set — see
  `store/`), and logs the store-ready line with the password-masked DSN
  (`Config.dsnRedacted`).
- `config.go` — the runtime configuration: `Config` + `loadConfig`
  (every key resolves env `KIUSAN_*` > `$KIUSAN_DATA_DIR/kiusan.yaml` >
  the built-in default; every start writes the effective values back to
  the 0600 YAML — the file's values merged with the env's, which
  overwrite them — so a later start without the env keeps them; removing
  an env var does not undo it), the DSN
  assembly (`Config.dsn` — the data-dir path for sqlite, the driver
  DSNs for the relational backends; there is no `KIUSAN_DSN` any
  more), and the secret generator. `loadConfig` also resolves every
  key's provenance (`env` / `file` / `default`, the secret's `generated`)
  and ends with the startup config dump (`logConfig` — one line per
  key, value + source; the CSRF secret and the db + smtp passwords are
  redacted to `***`), and `Config.dsnRedacted` is the password-masked
  DSN the store-ready line carries.
- `version.go` — the release version: the root `VERSION` file embedded
  at compile time (`go:embed`) into the package var `Version` (the
  single place a version bump happens); `renderPage` fills it onto
  `pageData.Version`, and the footer (`static/partials/footer.html`)
  renders it on every page.
- `render.go` — the page-rendering plumbing: the `pageData` struct
  (the i18n base + `ThemeClass` + `Version`, filled by `renderPage`, plus exactly
  one of four page pointers per render — `Meet` / `Vote` / `MeetForm` /
  `VoteForm` — the templates reach a page's data through it, e.g.
  `{{.Meet.Tz}}`, `{{.VoteForm.Choices}}`; both it and `answerPage`
  carry the `T` method) and `renderPage` (fills the i18n base, the
  theme class, and renders through `layouts/home`), `formBase` (the
  shared upper section of both create/edit forms — title, contact,
  description, hide-users, end date — embedded by `meetingForm` and
  `voteForm`), `answerPage` (the data shared by the meeting and vote
  pages — header meta, the admin links section, the answer form row,
  the table's aria strings, the `TotalsKey` (the poll's user link key
  — the table's `data-totals-key`, the per-poll totals pin's key, see
  Gotchas → Totals rows), the final-marks state (`FinalAction`,
  `Final`, `HasFinal`, `ReopenWarnKey`) — embedded by `meetingPage`
  and `votePage` and received by the shared partials, which call its
  `T` method as `{{.T "key"}}`), `themeClass`, `absURL` (the public
  origin for the copyable link boxes), `pressAttr`, the shared
  `totalsRow` type (mark label + tooltip word, color/st classes, the
  row's glyphs, per-column values, max, `Last` on the row that ends the
  table — the one the handlers flag `pre-footer` above the footer)
  + `rowMax` (the answers tables' summary rows),
  `homeHandler`, the
  small response helpers (`notFoundHandler`, `linkGone` — the 404 page
  for a deleted poll or vote link, `static/meet-gone.html` rendered
  with a 404 status —, `sendErr`, `sendInternal`, `saveError`), the
  shared form size consts and `validateTextFields` (the title is
  required — the first case rejects an empty one), and
  `parseEndDate`/`endOf`.
- `answers.go` — the shared answer & lifecycle handlers for both link
  shapes: `answerData` (the type-erased submitted payload — per-slot /
  per-choice marks + the free-text notes), `pollOps[T]` (the
  type-specific surface of one answers table — `resolve` (user key
  first, then admin key), `exists`, `keyOf`, `cookie`, `ended` /
  `closed` / `setClosed` (the re-open clears the final marks), `hasAns`,
  `collect`, `upsert` / `remove`, `save`, `purge`, and `finalAllowed` /
  `finalOK` / `toggleFinal` (the final-marks surface), `name` (the
  audit line's word, "meeting" | "vote")), the seven
  generic handlers (`answerPost`, `answerEditPost`, `answerDeletePost`,
  `closePollPost`, `reopenPollPost`, `deletePollPost` (logs the keyless
  `audit: <name> deleted` line — the request-logger's Skip policy
  extends to the log line), `setFinalPost`)
  and the builder methods on `*pollOps[T]` (`postAnswer()`,
  `setFinal()`, …, each returning a `fiber.Handler` so the routes read
  `meetOps.postAnswer()`), and the package vars `meetOps` / `voteOps`.
- `meet-form.go` — the meeting form: the `meetingForm` page struct
  (embeds `formBase`; the timezone list, the prefill fields, the
  calendar labels), `meetFormHandler` (create), `meetFormEditHandler`
  (admin link only, prefilled, keeps both links), `extraTimezone`, and
  `meetFormPostHandler` (create or update-in-place on a `meetingkey`;
  rejects a submission with no selected dates — at least one slot is
  required, mirrored by the picker's client-side submit gate;
  the update prunes the final marks of removed slots and wipes them
  on a single-signup flip; the create logs the keyless
  `audit: meeting created (N slots, zone)` line).
- `meet-page.go` — the meeting page: the table cell types
  (`formSlot` (Key + the slot's date label in the poll's zone, the
  closed admin view's final toggle's tooltip), `timeCell`,
  `headerYear`, `headerDate`, `respCol`), the `meetingPage` struct
  (embeds `answerPage`; the poll's zone, the slot grid, the
  respondent columns, the edit `FormCol`, the per-slot `Totals` rows,
  `HasFooter` — whether the borderless footer row renders, so the
  handler can flag the row above it `pre-footer`, `IcsLink` — the
  `.ics` download on this link, empty while the content rules carry no
  slot), `meetingHandler` (user key → respondent view, admin key →
  admin view), and `meetIcsHandler` (the `GET /meet/+/ics` download:
  the viewer's own single-signup slot through the read-only identity
  cookie, a regular poll's final slots — no downloadable slot, no
  file: a plain 404). The answer & lifecycle endpoints are the shared
  generics in `answers.go`.
- `vote-form.go` — the vote form: the `voteForm` page struct (embeds
  `formBase`; the choices, the two mode checkboxes, the hide-totals
  checkbox, the vote type),
  `voteFormHandler` (create), `voteFormEditHandler` (admin link only,
  prefilled), `voteFormPostHandler` (create or update-in-place on a
  `votekey`; the option rows arrive as `(choiceN, choiceIMG
N, choiceIDN)` triples — a row is present while it carries a label,
  an image, or both; a row's image ID must be this vote's own (on
  edit) or a never-attached upload — another vote's image 400s —;
  the update prunes the final marks of removed options and drops the
  images the edit detached from the store; the create logs the keyless
  `audit: vote created (N options, type)` line).
- `vote-page.go` — the vote page: the `voteCol` cell type, the
  `votePage` struct (embeds `answerPage`; the mode, the choices, the
  vote columns, the edit `VoteFormCol`, the per-choice `Totals` rows,
  `HasFooter` — whether the borderless footer row renders, so the
  handler can flag the row above it `pre-footer`), and `voteHandler`.
  The answer
  & lifecycle endpoints are the shared generics in `answers.go`.
- `poll.go` — the poll plumbing shared by the handlers: the
  per-identity cookie pair shared with the vote's (name-based
  `ensureIdentityCookie` / `dropIdentityCookie` — `kiusan-<userKey>`
  (see `cookieName`/`voteCookieName`), HttpOnly + SameSite=Lax, valid
  until the poll or vote ends; a closed one mints none, like an
  expired one), `isFormPost` (the urlencoded-only POST gate), the
  stateless CSRF token (HMAC-SHA256 over the cookie value, secret from
  the config — env / config file / generated-and-persisted, see
  `config.go`), `slotKey` (the slot's absolute
  UTC instant, seconds stripped), `resolveMeeting` (user key first,
  then admin key — the `pollOps` adapter's resolver), the
  answer-list operations (find/upsert/remove/prune), the
  final-marks helpers `toggleFinalSlot` / `pruneFinalSlots`, the
  generic `saveEntity` CAS round trip (fresh read, mutate,
  compare-and-set `Update`, retry on conflict), `loadMeeting`, the thin
  `saveMeeting` wrapper around it, and `collectMarks`.
- `vote.go` — the vote plumbing, mirroring the poll's: `voteCookieName`
  and `voteEnded`, `validVoteMark` (the marks a type accepts:
  `y` everywhere, `n` in yes-no/yes-maybe-no, `m` in yes-maybe-no
  only) and `collectVoteAnswers` (mark mode reads `a<ID>`; free-text
  mode reads `n<ID>`; must-answer rejects an unanswered option;
  single-choice allows at most one yes / one note), `assignChoiceIDs`
  (the options' stable IDs: an option keeps its ID only while its
  (label, image) pair is unchanged — a changed label *or* a swapped
  image is a new option whose answers are pruned, a deleted row drops
  its ID, reordering carries them; see Gotchas → Option images), the
  image helpers `voteChoiceImageIDs` / `anyRowHasImage` /
  `diffImageIDs` (the ownership guard's own-image set, the lookup
  gate, the edit's detach list), `pruneVoteAnswers` (drops marks/notes
  for removed options and the
  map the vote's type no longer uses, plus the `m` marks of a yes/no
  vote), the final-marks helpers `toggleFinalChoice` /
  `pruneFinalChoices`, `resolveVote` (the vote's `pollOps` resolver),
  `loadVote`, and the thin `saveVote` wrapper around `poll.go`'s
  generic `saveEntity` (compare-and-set `UpdateVote`, retry on
  conflict).
- `ics.go` — the meeting's `.ics` download (votes have none):
  `buildMeetingICS` (one VEVENT per slot, chronologically; a timed
  slot as a zero-length event — the non-UTC zone gets a manual `TZID=`
  property on the wall-clock value, the library's `SetStartAt`
  would normalize to a UTC `Z` — a midnight slot as a zero-length
  all-day `VALUE=DATE` event; the UID is link key + slot instant, so a
  re-download updates in place; CRLF + the 75-octet fold from the
  pinned `github.com/arran4/golang-ical v0.3.8` — zero transitive
  deps) and `icsFilename` (the title's letters/digits as a slug,
  50-char cap, the `meeting.ics` fallback).
- `image.go` — the option-image processing pipeline (votes only): the
  two stored-size caps `imageThumbMax` (256) / `imageFullMax` (1024) +
  the encode quality `imageJPEGQ` (80), and the
  decode-protection cap `imageMaxSide` (20000). `processUpload`
  (decodes an upload, reads the dimensions via a header-only
  `image.DecodeConfig` first — a side beyond `imageMaxSide` is
  rejected `too_big` *before* the full decode —, shrink-only resizes
  into both stored sizes via `golang.org/x/image/draw` CatmullRom
  (a source already at or below a target keeps its native size —
  never upscaled), re-encodes both as JPEG; the rejection codes are
  `not_image` / `too_big`), `flattenAlpha` (composites a
  transparent-over-white base — a transparent PNG must not render
  black in the opaque JPEG output), `encodeJPEG` (quality 80; the
  encoder can't fail for the pipeline's formats, so the error is
  dropped). The blank decoder imports (`image/png`, `image/gif`,
  `golang.org/x/image/webp`) + the `image/jpeg` encode import make every
  `accept`ed format decodable except `image/bmp` — the `accept` lists it
  too, but no decoder exists, so a force-picked BMP is rejected
  `not_image`.
- `mail.go` — the mail backend (the external SMTP relay, on
  `wneessen/go-mail v0.8.2` — the go.mod's `go` line is at 1.26.10 for
  it): `mailTarget` (the recipient + localized subject/body; a zero
  target is not sent), `mailClient` (the client from the config:
  `starttls` = mandatory STARTTLS + the host's `ServerName`, `implicit`
  = direct TLS (465), `insecure` = plaintext `NoTLS`; while a user is set
  the auth is `mail.WithSMTPAuth(mail.SMTPAuthAutoDiscover)` —
  v0.8.x's `WithUsername`/`WithPassword` alone are stored but *never
  used*, no `AUTH` goes out, and the relay rejects the send as "not
  logged in"; auto-discover picks the strongest advertised mechanism
  safe for the connection's encryption state; `mailTimeout` = 10 s),
  `sendMail` (the sender captured before the goroutine — the async send
  never reads the config global —, the goroutine + 10 s context;
  failures logged only — a dead relay never blocks or fails a
  request), `fillText` (the catalogs' single-brace placeholder
  substitution — they never carry `{{...}}`), `confirmMail` (the
  admin's created / address-changed confirmation with both `absURL`
  links, the `email.kindMeeting` / `email.kindVote` word) and
  `notifyAnswerMail` (the respondent's add/edit notification, the
  entity's `Notify` opt-in), `validEmailAddr` (the RFC 5322 gate —
  go-mail's own parser; an empty raw passes, the field is optional). The
  send sites: `meet-form.go` / `vote-form.go` (the confirmation — on
  create, and on an edit that adds or changes the address) and
  `answers.go`' `answerPost` (the notification, the organizer's own
  admin-link answer excluded — the `pollOps.notifyMail` surface, wired
  by `meetOps` / `voteOps`).
- `vote-img.go` — the image upload + serve routes: the upload limits
  (`maxUploadBytes` = 10 MB per file — a phone photo is the largest
  sensible source, everything above is discarded by the resize —,
  `maxUploadFiles` = `maxChoices` = 20), `imageResult` (one file's
  outcome: `id` + the source `w`/`h`, or the `err` code
  `too_large` | `too_big` | `not_image` | `internal` — the form page
  maps the codes onto localized messages), `voteImageUploadHandler`
  (the multipart `files` field; every file is decoded, resized,
  re-encoded, and stored under a fresh `store.RandomKey(12)` ID;
  the per-file outcomes come back as a JSON array in file order), and
  `sendVoteImage` (serves one stored size: the
  immutable `Cache-Control`, the `Content-Type: image/jpeg` via
  `c.Set` — `c.Type` would serve `application/octet-stream` —, 404
  for an unknown ID) with the two route handlers
  `serveVoteImageFull` / `serveVoteImageThumb` (see
  Gotchas → Image upload caps & pipeline).
- `i18n.go` — the interface-localization plumbing: the `translator`
  (`gofiber/contrib/v3/i18n` over `go-i18n/v2` with a YAML
  `EmbedLoader` on the `locales/` directory), the `langHandler` hook
  (locale resolution: `kiusan-locale` cookie → `implicitLang` →
  English; `implicitLang` is the `Accept-Language` → English chain the
  select's `data-implicit` attribute carries), `matchLang` (base-tag
  matching so `de-CH` → `de`), the
  `/i18n/boot` handler (serves `window.I18N = {…}` as same-origin JS),
  and the `/i18n/:lang` handler (serves the JSON dict built live from
  the in-memory bundle with English fallback). The `pageData`,
  `formBase`, and `answerPage` structs (and their `T` methods) live in
  `render.go`.
- `janitor.go` — the database-maintenance loop (see Gotchas →
  Finished-poll retention): `purgeFinished` (one pass — `PurgeFinished`
  + `PurgeFinishedVote` on the store, then the *unreferenced* option-
  image sweep (`VoteImageInfos` + `ReferencedVoteImageIDs` — the
  reference check runs in Go, the choices being a JSON document in a
  TEXT column — + `DeleteVoteImages` for the images past
  `voteImageRetention` = 7 days — the window for a half-filled form's
  uploads, which stay unreferenced until the form submits), then
  `Maintenance` (compact while
  the pass removed anything), errors logged not returned so one bad pass
  can't stop the loop) and `runJanitor` (the goroutine: one pass at
  start, then a `janitorInterval` = 24 h ticker; the interval is
  hardcoded, only the retention `cfg.FinishedTTL` is configurable).
- `database/database.go` — model types only: `Meeting` (incl. the IANA
  `TimeZone` (empty renders as UTC), the `uniqueIndex`ed `AdminKey`, the
  always-set `Expires`, `Closed` (a closed poll stops accepting
  answers, independent of `Expires`) + `ClosedAt` (the closure moment —
  set by the close handler, cleared by re-open, nil on legacy rows),
  `SingleSignup` (at most one slot per answer), `FinalSlots` (the
  slots the admin marked final on a closed poll — a `TimeSlice`;
  see Gotchas → Final marks), `Answers`, and the CAS stamp
  `Generation`), plus the retention helpers `FinishedAt()` (the
  earlier of closure and end date, nil-stamp fallback to `Expires`) and
  `DeletionDate(months)` (`FinishedAt` + calendar months);
  `Answer`/`AnswerList` (submitted answers, marks keyed by `slotKey`;
  a JSON document in a TEXT column) and `TimeSlice` (candidate slots,
  same treatment). `database/vote.go` adds the vote types: `Vote`
  (incl. `VoteType` — `yes` / `yes-no` (the stored default) /
  `yes-maybe-no` / `freetext`, `SingleChoice` (valid only with `yes`
  and `freetext`), `MustAnswer` (valid only with `yes-no`,
  `yes-maybe-no`, and `freetext`; mutually exclusive with
  `SingleChoice`), and `HideTotals` (keeps the totals rows off the
  user page — the admin page keeps them)), `Choice`/`ChoiceList` (the
  options with their stable IDs + the optional `Image` ID — the
  stored option image's ID, empty for text-only rows; see Gotchas →
  Option images), `StringSlice` (the plain-string
  JSON-in-TEXT list behind `Vote.FinalChoices` — the option IDs the
  admin marked final), and `VoteAnswer`/`VoteAnswerList` (answers whose
  `Marks` and `Notes` maps are keyed by choice ID, exactly one of them
  populated per vote type), same JSON-in-TEXT treatment, plus
  `VoteImage` (one stored size of an option image: the composite PK
  `ID` + `Kind` — `VoteImageKindThumb` (~256px, the answers-table
  header) / `VoteImageKindFull` (~1024px, the lightbox), both the
  `processUpload`-produced re-encoded JPEGs — the `Data` bytes + the
  upload timestamp; plain bytes in a column, no codec). No handles
  or globals here. `database_test.go` pins the codec contract of the
  five list types (see Commands → Tests).
- `store/` — `store.Store` (`store.go`, embedding `MeetingStore` +
  `VoteStore`) and its GORM-backed implementation `gorm.go` (sqlite —
  the default — plus mysql/mariadb/postgres; the DSN arrives assembled
  by the app's config layer, defaulting to `./meetings.db` for sqlite;
  schema auto-migrated at
  startup; the admin link is a `uniqueIndex`ed `admin_key` column).
  `Create` mints two unique link keys via the shared `createEntity`
  (collision-checked against both key columns, retry-capped);
  `Get`/`GetAdmin` resolve the two links; `Update` is a compare-and-set
  on `Generation` (`ErrConflict` when stale) and honors a changed admin
  key; the user key never changes (the CAS maps carry the final fields
  `final_slots` / `final_choices` alongside). `VoteStore` (`vote.go`)
  carries the vote mirror — `CreateVote`, `GetVote`/`GetVoteAdmin`,
  `UpdateVote` (the same compare-and-set), `DeleteVote` (cascades to
  the vote's option images), and the option-image surface
  (`PutVoteImage` — both sizes under one ID —, `GetVoteImage` — one
  size by kind —, `DeleteVoteImages`, `VoteImageInfos` +
  `ReferencedVoteImageIDs` — the janitor's unreferenced sweep; see
  Gotchas → Option images). `PurgeFinished` /
  `PurgeFinishedVote` delete the finished rows whose `DeletionDate`
  (earlier of closure and end date, + months) has passed — candidate
  query `closed OR expires <= now` in SQL, the min/+months check per
  row in Go so it stays portable, due rows removed through the regular
  `Delete`/`DeleteVote`; `Maintenance(compact)` is sqlite-only
  (`wal_checkpoint(TRUNCATE)` always, `PRAGMA optimize` + `VACUUM` while
  compact) and a no-op on the relational backends. `Open(kind, dsn)`
  dispatches on the backend kind (the config layer passes it the
  configured store); `RandomKey` in `key.go` builds the URL-safe keys.
  `Tracef` (the dev-only operation-trace hook — `main` wires it to the
  logger while `KIUSAN_DEV` is set) + `trace` emit one line per create /
  load (hit + miss) / save / CAS conflict / delete / option-image op —
  the lines carry no link key (the request-logger's Skip policy extends
  to the trace).
  `store_test.go` pins the backend contract on an in-memory sqlite
  (see Commands → Tests). A new backend = implement `Store` + add a
  case in `Open`.
- `static/` — HTML templates rendered by gofiber/template/html/v3
  (`static/index.html`, `static/meet-form.html`, `static/meet.html`,
  `static/meet-gone.html` — the 404 page for a deleted poll or vote,
  `static/vote-form.html` — the vote create/edit form (incl. the
  `Voting type:` radio group, the hide-totals checkbox, and the
  choice-row picker — a two-line instruction list atop the rows, each
  row a single-image slot (click opens the picker — the first file
  only —, drag & drop, a drop onto a filled slot replaces the image;
  the `chooser.js` target, a hidden file input) beside a label input,
  the add-option button, and a multi-image drop zone below it
  (clickable + drag & drop, one new option row per photo — a hidden
  `multiple` file input) —); both form templates end
  with a `.form-actions` submit/cancel bar — the submit input plus,
  in edit mode only (gated on the stored admin key,
  `.MeetForm.MeetingKey` / `.VoteForm.VoteKey`), a `btn-secondary`
  cancel link back to the poll's admin page (`/meet/<key>` /
  `/vote/<key>`) that discards the unsubmitted DOM edits (the
  `text-decoration: none` on `.btn-secondary` makes the link read as a
  button),
  `static/vote.html` — the vote page (incl. the `#lightbox` dialog —
  the image option's full size over the greyed backdrop + the close /
  prev/next arrow buttons, all positioned by `vote.js` around the
  largest image of the cycle); the required form fields' group
  headings (the
  title label, the meeting form's select-dates legend, the vote form's
  options legend, the answers tables' Name column header while the form
  row is live) carry a red `*` (`.req`, an `aria-hidden` sibling span of
  the `data-i18n` span so the locale swap keeps it); layout:
  `static/layouts/home.html`, partials in `static/partials/` — incl.
  `answers-table.html` (the poll's) and `vote-answers-table.html` (the
  shared answers-table markup the live vote form and the closed
  vote's read-only matrix both render; an image option's column header
  (`th-img`) puts the label (while it has one) above a ~64px
  `.choice-thumb` — the thumbnail button that opens the lightbox;
  both end with the totals block — the `tr.totals-gap` row is the
  block's toggle: the "Total" + chevron caption button (localized,
  `aria-expanded`) in the name cell, per-column cells; the block starts
  collapsed (the table's server-rendered `totals-collapsed` class +
  `data-totals-key` — the poll's user key, the per-poll localStorage
  pin's key) and the caption row is borderless on the page background
  while collapsed
  (the box reads as ending on the last content row), the divider + box
  edges returning while it is open (per-column cells, so the final
  frame runs through it — the final cells' `border-right` a
  transparent spacer there) plus the `tr.totals-row` summary rows below
  the caption; the final columns
  carry the `final` tint + the 2px accent frame on both links and the
  table ends with the borderless `final-footer-row` — the rotated
  `Final!` label below each final column in the user view, a
  check-only toggle button (`.final-btn`) per column in the closed
  admin view, the "Choose final slot(s):" / "Choose final option(s):"
  label in the name cell (the buttons post to the empty `#final-form`
  rendered below the table in the page templates) —), and `links.html` — the
  admin links section (copyable link boxes + copy buttons, the edit
  link, the close/re-open/delete actions with the inline two-step
  warning — the re-open's turns amber (`.reopen-warning`) while final
  marks are set), rendered only in the admin view),
  plus `static/css/`, `static/js/` (the `dater.js` calendar/chip picker
  widget (locale-aware labels via `locale.js`; keeps the form's submit
  button disabled until at least one date is selected and flashes the
  `date-hint` — a `p.must-hint` under the date picker (`form.dateHint`
  key) — when the greyed submit is clicked, the vote page's must-answer
  pattern; the submit `:disabled` rule covers `input[type=submit]` too,
  whose `pointer-events: none` lets the click land on the form for the
  hit-test), `poll.js` — the poll
  page's answer-table toggling + single-slot grey-out, `page.js` — the
  shared page behaviour both page types have in common (the
  answers-table width measurement, the sticky-header row offsets —
  see Gotchas → Sticky table header —, the answer-delete confirmations,
  the two-step delete-poll/vote + re-open warnings (the shared
  `wireTwoStep()` helper), the copy-box selection + copy buttons +
  link-box sizing, the totals toggle (the `totals-collapsed` class flip
  + `aria-expanded`, the `pre-footer` frame edge moved between the last
  totals row and the row above the caption, the per-poll localStorage
  pin — `kiusan-totals-<key>` written on open, removed on close, a
  stored-open poll hydrated open on load, both links sharing it);
  loaded ahead of
  `poll.js`/`vote.js` and providing
  their `t()`/`fill()` globals), `chooser.js` — the vote
  form's choice-row picker (each row an image slot + a label: the
  slot takes one image — click picks the first file only, a drop (also
  onto a filled slot, which it replaces) takes the first file —,
  uploaded to `POST /vote-img` the moment it lands, the row keeping
  the stored image's ID in a hidden `choiceIMGN` field; a multi-image
  zone below the rows (clickable + a drop target, its hidden
  `multiple` input following the same live-`FileList` snapshot rule)
  appends one new option row per photo (subsuming + removing any
  trailing placeholder row with no label and no image — the fresh
  form's starter line, so the photos start the list) — the rest of a
  row takes no drops, there is no list-wide catch-all; rows add /
  remove / move / drag-reorder (the landing line is
  nearest-midpoint over the whole container, the rows' geometry measured
  once on pickup + re-measured on scroll/resize so the per-event target
  is pure math — it shows at the dragged row's own position on pickup,
  stays put over the row's own slot + the gaps, and flips as soon as
  the pointer crosses a midpoint — no dead zones, no delay —) + the
  hidden fields reindex (`choiceN` /
  `choiceIMGN` / `choiceIDN`); the submit gate = a label *or* an
  image per row + the gate-hint flash) and the mode interlock
  (single-choice greys out yes/no + yes/maybe/no and must-answer,
  must-answer greys out yes and single-choice; a selection on a greyed
  radio moves to the mode's default type), `vote.js` — the vote
  page's answers-table behavior (the mark toggles per voting type, the
  single-choice yes-exclusivity, the must-answer submit gate) + the
  image lightbox (open on the thumbnail, close on the × / backdrop /
  Esc with the focus return, the ←/→ keys + the prev/next arrow
  buttons cycling, the controls positioned by `placeControls` around
  the largest image of the cycle — anchored on the images' true
  display sizes (the full images' natural sizes, learned on load — the
  96vw/96vh box never upscales them) — so the arrows stay fixed while
  cycling and nothing overlays an image, hidden on a single-image
  vote),
  `locale.js` — browser-locale date display: rewrites the
  server-rendered date labels (kept as the no-JS fallback) in the
  viewer's locale and owns the site-header Display dropdown
  (`partials/locale-select.html` — the selected option is always the
  effective UI language, the select's `data-implicit` attribute
  carries the cookie-less `Accept-Language` language; see Gotchas →
  Interface localization for the pin/un-pin policy), plus the
  back/forward-restore reconciliation (on `pageshow`: the DOM is
  converged onto the current locale — `window.I18N` re-applied in place
  while it is the current dictionary, fetched first while it is stale,
  the dropdown re-synced in both arms); loaded from
  `partials/header.html`,
  so it runs on every page, and `theme.js` — the light/dark toggle
  (`partials/theme-toggle.html`, a ghost button with a fixed
  sun–slash–moon icon beside the locale select; see Gotchas → Theme) —
  loaded from `partials/head.html`, ahead of `style.css` and ahead of
  `locale.js`; all vanilla, no deps),
  `static/fonts/` (the self-hosted Inter variable font
  `InterVariable.woff2` + its OFL `LICENSE.txt`, served as
  `/InterVariable.woff2`) and `static/favicon/`, all served from the
  site root via the static middleware: one
  `app.Get("/*", static.New(dir))` registration per dir in `initRoutes`
  (a file miss resets the response and calls `c.Next()`, so later
  registrations and routes still run).
  `static/css/style.css` is the design system: all colors are
  `:root` custom properties (warm light theme the `:root` default, plus
  a warm dark theme that re-targets the same tokens — see Gotchas →
  Theme), a single teal accent, semantic green/amber/red answer marks
  (dark glyph on light tint in light mode, light glyph on dark tint in
  dark mode — the form's mark toggles are compact 34px chips, so a
  three-mark stack stays tight; an *unpressed* toggle's glyph already
  carries its mark's color (the tint appears only when pressed — the
  button background and the cell stay neutral), and the hover tints
  the chip its mark's own color (a pressed chip under the cursor
  deepens it via the `--mark-*-bg-hover` tokens), so the hover reads
  the same on set and unset values), the
  final-mark columns' accent tint +
  2px accent frame
  (`.final`, the corners following `--radius-card` where the frame
  touches the table's right edge), the cell-drawn table box — border,
  corners, and surface fill on the cells (the scroll box is a bare
  scroller, so the frame ends where the content does) — and the
  borderless footer row (`.final-footer-row`) sitting on the page
  background outside it, plus the check-only final toggles
  (`.final-btn`), the choice-row image slots (the 64px `.choice-slot`
  and its `.filled` / `.uploading` / `.dropping` / remove-corner
  states, the CSS-drawn 3×3 dot-matrix `.choice-grip`, the empty
  slot's `.choice-slot-icon` photo placeholder (block-level, so it
  centers exactly), the table header's `.choice-thumb`), the
  `.options-intro` instruction list + the `.image-zone` multi-image
  drop zone (dashed frame, the `.drop-target` hover/drag state, the
  `.maxed` cap state) + the lightbox
  (`.lightbox`: `object-fit: contain`, 96vw/vh box, greyed backdrop,
  the `.lightbox-close` +
  `.lightbox-prev` / `.lightbox-next` round controls on the `--lb-ctl-*`
  tokens (a dark chip in light mode, a light chip in the dark themes) —
  the CSS corner/side positions are no-JS fallbacks, the real positions
  come from `vote.js`), the
  shrink-to-fit notice and
  warning boxes (`.closed` / `.ended` / the two-step warnings),
  organized as `@layer theme, base, components`, with a
  global `:focus-visible` ring, `prefers-reduced-motion` and
  `forced-colors` support, and 44px calendar-day targets. The
  collapsible-totals states live here too (the borderless caption row,
  the reveal animation, the collapsed box's bottom corners);
  `static/css/totals-noscript.css` is the no-JS fallback that restores
  the classic expanded look. Templates
  carry the a11y structure: `lang="en"`, a skip link, one `h1`
  (the wordmark) with `h2` page/card titles, a `<main id="main">`
  landmark, and the answers table wrapped in a focusable
  `.table-scroll` region with a visually-hidden `<caption>` — the
  region is the table's bounded vertical scroller (a `max-height`
  near the viewport) whose `thead` pins via `position: sticky`,
  activated by the `table-sticky` class `page.js` applies after
  measuring the header row heights (see Gotchas → Sticky table
  header).
- `locales/` — the i18n YAML catalogs (`en.yaml` is the source of
  truth, `de.yaml` is the German translation; one file per language).
  Embedded via `go:embed` in `i18n.go` and loaded at process start.
  To add a language: create `<lang>.yaml` with the same keys (or a
  subset — missing keys fall back to English) and add the tag to
  `AcceptLanguages` in `i18n.go`. To update a translation: edit the
  YAML and restart. Never use `{{...}}` in values (go-i18n treats it
  as a template action); client-side placeholders use single braces
  (`{name}`, `{date}`).
- `VERSION` — the release version (semver, one line, e.g. `0.5.0`),
  the single file a release bump edits; embedded via `go:embed` by
  `version.go` (the same idiom as `data/timezones.txt`).
- Root docs: `README.md` (the project intro), `INSTALLATION.md` (the
  user-facing setup guide — Docker, manual build, configuration, email,
  database backends; the devcontainer's README links to its email
  section), `LICENSE`.
- `data/timezones.txt` — the IANA zones offered in the form's timezone
  select (a curated list, grouped by UTC offset for maintainers: the 1-2
  most important zones per offset per region, plus UTC; `#` lines are
  comments). Rendered alphabetically in the form (sorted in `main.go`),
  each label carrying the zone's standard (non-DST) UTC offset in
  parentheses — e.g. `Europe/Berlin (UTC+1)`, `Asia/Kolkata (UTC+5:30)` —
  computed in `main.go` from the zone itself, independent of the file
  order; embedded via `go:embed` and validated at process start.
  Hand-edit when the list should change.
- `jstest/` — the standalone npm package for the JS unit tests (see
  Commands → JS tests): `package.json` (the single dev dependency is
  jsdom), `harness.mjs` (the jsdom boot + load order: cookie / navigator
  / I18N seeds as head scripts ahead of the page scripts, the `settled`
  / `tick` / `click` helpers), and the five `*_test.mjs` suites
  (`locale_test.mjs`, `dater_test.mjs`, `poll_test.mjs`,
  `vote_test.mjs`, `chooser_test.mjs`), whose fixtures mirror the
  `static/` template
  markup. `node_modules/` is gitignored.
- `e2e/` — the standalone Playwright package for the real-browser e2e
  tests (see Commands → E2E tests): `package.json` (the single dev
  dependency is `@playwright/test`), `playwright.config.mjs` (one
  worker, the `webServer` hook whose command seeds the throwaway
  `KIUSAN_DATA_DIR` with `tools/testdb` — the link list redirected to
  `<dataDir>/seed.txt` — then starts the real server on `:8080` with it,
  `KIUSAN_DB_NAME=test.db`, `reuseExistingServer` off), `env.mjs` (the
  data-dir path + the seed link parser), and the specs: `locale.spec.mjs`
  (the locale contract: the in-place dropdown switch, the cookie
  pin/un-pin, the back/forward restore of a page whose locale changed on
  a later page), `sticky.spec.mjs` (the sticky header's measured
  `--th-N` offsets + real `.table-scroll` scrolling on the seeded
  100×100 meeting), `meet-journey.spec.mjs` + `vote-journey.spec.mjs`
  (the create → answer → organizer-view golden paths), `theme.spec.mjs`
  (the system follow, the pin, the server-rendered class),
  `clipboard.spec.mjs` (the copy buttons → `navigator.clipboard`),
  `lifecycle.spec.mjs` (the admin-side close / final-mark / two-step
  re-open + two-step delete on the seeded tables, both page types),
  `submit-gate.spec.mjs` (the real-coord clicks on the disabled
  submits), `dates.spec.mjs` (the real-ICU date values in the poll's
  zone), `image.spec.mjs` (the image-options journey on a real form —
  a hand-built PNG through the file picker + a second through the
  multi-image zone's append, the row's thumbnail + stored ID, the row
  order becoming the column order, the header thumbnails, the lightbox
  open/close + the two-image arrow cycle), `bfcache.spec.mjs` (the
  back/forward-restore convergence),
  and `ratelimit.spec.mjs` (the 21st create → 429, on its own `:8081`
  server).
- `.devcontainer/` — the development container: a `Dockerfile` on the
  official Go image adding Node LTS 24 (the jsdom + Playwright suites),
  the sqlite3 CLI, golangci-lint v2, actionlint (the workflow lint), and
  Playwright + Chromium (the
  browsers in the shared `PLAYWRIGHT_BROWSERS_PATH=/ms-playwright`; the
  root-run build step hands its tree — `GOPATH`, which is also Go's
  module cache — back to `vscode` via a `chown` in the same `RUN`, so
  the non-root container user can write to the cache from day one);
  `devcontainer.json` builds it (port 8080 forwarded, a fixed dev
  `KIUSAN_SECRET`); the devcontainer injects no env file — a
  `runArgs --env-file` onto a gitignored `dev.env` can't survive a
  fresh setup (`docker run` resolves the file host-side before the
  container exists, and Zed's devcontainer runner has no pre-create
  hook, the spec's `onBuild` pre-build ignored) — so the SMTP relay's
  dev config lives in the app's own gitignored 0600 `kiusan.yaml`
  (its `smtp:` block, auto-created by the first `go run .`);
  `README.md` documents the three test suites + that flow.
- `docker/` — the deployment image files: the `Dockerfile` (two-stage
  Alpine build `golang:1.27-alpine` → `alpine:3.24`, minor tags — patch
  updates to the base flow in on each rebuild automatically; the static
  `CGO_ENABLED=0` binary — all three DB drivers are pure Go, and the
  `time/tzdata` bundle in `main.go` means no tzdata package at runtime;
  a non-root `kiusan` user pinned to 1000:1000; `KIUSAN_DATA_DIR=/data`
  as the volume for the config file + sqlite file; `static/` ships to
  `/app` — the runtime `WORKDIR`, outside the `/data` volume, so a
  bind-mounted data dir never shadows the templates + assets (the app
  loads views + the static dirs from `./static` relative to its working
  directory); a `wget` healthcheck against `/` with a 60 s start period
  (the store's pre-listen wait — see Gotchas → Store startup)),
  `entrypoint.sh` (copied into the image),
  `docker-compose.yml` (reads a sibling `.env` for the base URL, the
  SMTP block, the uid/gid hint, and the commented db block — the
  `${VAR:-fallback}` form, the fallbacks keeping mail off and the db
  block off while unset), and `.env.example` (the template for it). There is no `USER` directive:
  `entrypoint.sh` starts as root, does `mkdir -p` +
  `chown -R` on the data dir, and drops to `KIUSAN_UID`/`KIUSAN_GID`
  (default 1000:1000 via the baked `kiusan` user) through `gosu`; a
  non-root start (`--user`) skips the setup and runs as-is. The two env
  vars are image-level only (the config layer ignores them — see
  Gotchas → `USER` directive). `docker-compose.yml` is the ready-to-run
  example (the `ghcr.io/subjut/kiusan:latest` service with the `data`
  volume; the external-postgres switch — a commented-out
  `postgres:17-alpine` `db` service plus the `KIUSAN_STORE`/`KIUSAN_DB_*`
  env block — is included but off by default, and the
  `KIUSAN_UID`/`KIUSAN_GID` bind-mount hint is commented out).
  `.dockerignore` stays at the repo root (the build context's root) and
  excludes the compose + example files from the context.
  `.github/workflows/docker.yml` (the `Docker` workflow) builds
  `linux/amd64,linux/arm64` and pushes them to
  `ghcr.io/subjut/kiusan` tagged `v<VERSION>` (read from the `VERSION`
  file) + `latest` — triggered by `workflow_dispatch` (an optional custom
  `tag` input) and by `push: tags: ["v*"]`, which builds the tagged
  commit under the git tag name; `docker/metadata-action`'s
  short-circuit expression picks the git tag on tag pushes and
  `v<VERSION>` / the input on manual runs; `GITHUB_TOKEN` login (the
  package must be toggled to Public in the GitHub package settings for
  pulls), gha build cache; the build step carries `file:
  docker/Dockerfile` (the context stays the repo root).
- `tools/testdb/` — the seed test-database generator (a `main` package,
  see Commands → Test database): it builds `test.db` through the app's
  own `store` package (same GORM schema, same key minting, so the file is
  production-exact) with the size-capped tables, the field-length caps
  (100-char titles, 256-char emails, 5000-char descriptions, 100-char
  option labels, 150-char notes, 50-char names) and a deterministic
  `rand`-seeded mark/notes distribution (slot/option 1 is all-marked,
  option 2 unanswered — both totals edge cases). The produced `test.db`
  is committed (deliberately not gitignored — devs run the size-capped
  tables without generating them); re-running the tool overwrites it.
- Root test files: `smoke_test.go` (the shared `withStore` /
  `newTestApp` / `postForm` helpers + `futureEnd` / `testEndDate`),
  `htmltest_test.go` (the parser-based page assertions, see Commands →
  Tests), `helpers_test.go` (the pure-helper unit tests),
  `image_test.go` + `vote-img_test.go` (the upload pipeline + the
  upload/serve routes, see Commands → Tests), `mail_test.go` (the mail
  backend's in-test SMTP stub pinning, see Commands → Tests),
  `janitor_test.go` (one `purgeFinished` pass: the due finished
  polls + votes are gone, the younger ones survive, the compaction
  loses no data) and the other suites live in the root package; `.github/workflows/tests.yml` is the CI
  definition (see Commands → CI).
- `docs/prompts/` — verbatim log of user prompts, one file per date
  (the project's steering history across agent sessions); entries are
  appended automatically per prompt (see Conventions).
- `meetings.db` — the default runtime data file in the working directory
  (sqlite; gitignored); `test.db` — the committed seed test database
  (deliberately *not* gitignored, see Commands → Test database).

## Conventions

- Go 1.26+ toolchain (go.mod declares `go 1.26.10`, required by the Fiber v3
  and template dependencies). Don't use stdlib or dependency features newer
  than that without bumping go.mod.
- All storage goes through the `db` global (`store.Store`); handlers
  never touch GORM directly, and GORM is imported only inside `store/`.
- Handlers stay thin. In Fiber v3 a handler is `func(c fiber.Ctx) error`
  (`Ctx` is an interface — no `*`). Form fields are bound into
  `database.Meeting` via `c.Bind().Body(form)`; candidate slots arrive as
  repeated form fields named `slot0`, `slot1`, ... (each `YYYY-MM-DD` for
  a midnight slot or `YYYY-MM-DDTHH:MM` for a timed slot — times are
  per date, see `dater.js`) and are bound separately. Redirects go
  through `c.Redirect().To(url)`. There is no `app.Static` any more —
  use the static middleware.
- Pages render with `c.Render("<name>", &pageData{...}, "layouts/home")`
  where `pageData` is a typed struct (exported fields + a `T` method
  that calls `translator.MustLocalize`). Templates reference fields as
  `{{.FieldName}}` (or `{{$.FieldName}}` inside `{{range}}`) and
  localized strings as `{{.T "key"}}` (or `{{$.T "key"}}`).
- **Re-read templates after writing them**: `write_file` has mangled
  nested HTML in this project several times — the call succeeds, but the
  file ends up with stray closing tags injected right after their opens
  (`<thead></thead>`, `<tr></tr>`, `</tbody>` right after `<tbody>`,
  `</td>` right after `<td>`). The result looks plausible at a glance and
  some tests won't catch it. After every `write_file` (or any large
  `edit_file`) of a `.html` file, re-read the written file and check that
  the tag nesting is balanced. If a template looks broken, re-derive the
  markup from `git show HEAD:<path>` (or the nearest known-good commit)
  instead of patching it by guesswork.
- **Prompt logging (automatic)**: after processing every user prompt,
  **before** sending the summary of what was done, append an entry to
  `docs/prompts/<YYYY-MM-DD>.md` (one file per date; when a new day
  starts, create it with the `# Prompt log` header + conventions
  section of an existing file): the prompt quoted verbatim (typos and
  all), numbered sequentially within the file, followed by a one-line
  note of what it produced or decided. No asking, no skipping.

## Gotchas

- **Go time layouts**: HTML `<input type=date>` submits `YYYY-MM-DD`
  (layout `"2006-01-02"`) and `<input type=time>` submits `HH:MM` (layout
  `"15:04"`). In Go's reference time `"01"` is the month and `"02"` is the
  day — swapping them silently produces zero times.
- **Catch-all routes**: Fiber v3 accepts both `+` (required, greedy) and `*`
  (optional, greedy) in route paths, and `c.Params("+")` / `c.Params("*")` are
  both valid lookups for a greedy param. Do not "normalize" `/meet/+` or the
  param lookup; note the static middleware uses the same wildcard form
  (`/*`), registered with `Get`, not `app.Static`.
- **Per-backend data files** (sqlite: `meetings.db`; relational: the
  GORM-created table in the DB) are generated at runtime — never
  hand-edit or commit them.
- **Portable columns only**: the schema must stay engine-agnostic. Dates
  persist via `database.TimeSlice` as a JSON document in a TEXT column —
  don't add engine-specific column types or features.
- **Meeting timezone & server-independence**: slots are absolute instants
  (RFC3339 in `TimeSlice`); `Meeting.TimeZone` (IANA name, e.g.
  `Europe/Berlin`) is where they are authored and rendered, empty
  renders as UTC. Never display with `.Local()` — that leaks the server's
  timezone. `_ "time/tzdata"` in `main.go` bundles zoneinfo for hosts
  without system tzdata. The form's timezone `<select>` is rendered from
  the committed `data/timezones.txt` (embedded with `go:embed`, filtered
  `time.LoadLocation` at process start into `timezoneList` in
  `main.go`, so any name the server cannot load is dropped with a
  startup warning), so every option is loadable by the server — don't
  hardcode zone options in the template. The options are presented in
  alphabetical order (built into `timezoneList` at process start in
  `main.go`, independent of the file's grouping); `static/js/dater.js`
  inserts the browser's own zone at its value-alphabetical position when
  it is not in the list, so the prefill always shows and submits. The
  dropdown labels come from `zoneOptionLabel` (precomputed at startup
  into `zoneOptionLabels`, the `zoneOption` template function in
  `main.go`): the display name (underscores as spaces for locations,
  compact `UTC±N` for an `Etc/GMT` zone — the IANA sign is inverted:
  `Etc/GMT-5` is UTC+5) plus the zone's *standard (non-DST)* UTC offset in
  parentheses — `Europe/Berlin (UTC+1)`, `Asia/Kolkata (UTC+5:30)`, bare
  `UTC` stands alone — the standard offset being the smaller of the zone's
  January/July offsets (DST always advances the clock, true in both
  hemispheres). The poll page's `Timezone:` line uses the bare `zoneLabel`
  (no offset). Option values and stored data keep the real IANA name. Note
  html/template escapes the labels' `+` as `&#43;` in the rendered HTML
  (the browser decodes it; raw-string test assertions must unescape).
- **Locale display (client-side)**: date/time *values* show in the
  viewer's browser locale — `static/js/locale.js` rewrites the
  server-rendered labels (which stay as the no-JS fallback) with
  `Intl.DateTimeFormat`. Locale resolution: the `kiusan-locale` cookie
  (an unpersonalized BCP-47 tag, JS-only, 1-year `Lax`) wins, else
  `navigator.language`; the cookie is written by the site-header Display
  dropdown (`partials/locale-select.html`) only while a pick deviates
  from the device default and deleted while it returns to it (the full
  pin/un-pin policy is under Interface localization below). A page the
  browser brings back on a back/forward navigation keeps the strings of
  its first render while the cookie may have been set since — via a
  back/forward-cache hit (the parked document as-is, no request, scripts
  not re-executing) or via a cached HTML that re-parses (scripts re-run
  and re-sync the dropdown to the cookie, the content stays the stale
  render): on every `pageshow`, `locale.js` converges the DOM onto the
  current locale — while `window.I18N` is already the effective locale's
  dictionary (its `lang` compared onto the shipped tags, as the server
  resolves them), it is re-applied in place (an idempotent no-op on a
  fresh render, the fix for the re-parsing path, where boot has
  re-fetched a current dictionary over a stale body — the observed
  home-page case: the session's first page is the bfcache entry most
  likely to be evicted, so it comes back re-parsed), while it is stale
  (the parked bfcache document) it is fetched first — the same
  dictionary swap, the dropdown re-synced in both arms, falling back to
  a reload while the dictionary is unreachable. Gating on `e.persisted`
  (bfcache-only) misses the re-parsing path; a locale-drift gate misses
  it too (a re-parse resolves the current cookie at parse time, so the
  drift is body-vs-dictionary, not in the locale variable).
  `locale.js` loads from
  the header (before the page body), so its initial reformat waits for
  `DOMContentLoaded`. Every value is formatted with the poll's zone —
  the page container's `data-tz` (IANA name, `UTC` when the poll has
  none); the viewer's own zone is never used for the values. The
  contract: `data-slot` (a `slotKey` instant) on the year/date/time
  header cells, `data-lines` (1|2|3) on date cells, `data-slot` +
  `data-style` (`medium`|`long`|`datetime`) on the `f-date` spans (end
  date, deletion date, ended-notice date — `medium`/`long`; the
  closed-notice's closure moment — `datetime`), and `data-base` on the
  `tz-name` span (the client appends the UTC offset, `longOffset` form
  e.g. `GMT+1`). The form's calendar (`dater.js`)
  formats its wall-clock labels through `Locale.dtf` (no `timeZone`),
  follows the locale's first weekday best-effort
  (`resolvedOptions().firstDay`, Sunday fallback) and re-renders on
  locale change. UI strings are localized via the i18n system below.
- **Interface localization (i18n)**: UI strings are server-rendered in
  the viewer's language (no-JS stays localized) and switchable
  client-side without a reload (half-filled forms survive). The
  `kiusan-locale` cookie (the same one that drives date-value
  formatting) is the single locale setting: it drives both the UI
  language (server-side, via the `LangHandler` hook: cookie →
  `Accept-Language` → English) and the date-value locale (client-side,
  `Intl.DateTimeFormat`). The `<html lang>` attribute and the page
  `<title>` are localized. Templates carry `data-i18n` (text content),
  `data-i18n-ph` (placeholder), `data-i18n-title` (title attr),
  `data-i18n-aria` (aria-label), `data-i18n-meta` (meta content), and
  `data-i18n-prefix` (title prefix, keeps `data-suffix` = user's poll
  title) markers. The client swapper (`locale.js` `applyDict`) uses
  only `textContent`/`setAttribute` — no innerHTML — and re-renders
  the `dater.js`/`poll.js`/`vote.js` widget strings. Language switch: the
  dropdown `change` handler fetches `GET /i18n/<tag>` (JSON dict
  built live from the in-memory bundle, English fallback for missing
  keys) and calls `applyDict` — no page reload. The dropdown has no
  "Browser default" row: the selected option is always the effective UI
  language — the server renders `selected` on the option matching the
  resolved language (the same chain the page content uses) and carries
  the cookie-less implicit language (`Accept-Language` → shipped →
  English) in the select's `data-implicit` attribute; `locale.js`
  re-syncs the selection on load (cookie pin → browser language
  matched onto a shipped option → English, overwriting the
  server-rendered selection on a navigator/header divergence). A
  dropdown change writes the `kiusan-locale` pin only while the pick
  deviates from `data-implicit` and deletes it while it returns to the
  implicit language — a pin stores a deviation only. The initial dict is
  served by `GET /i18n/boot` as `window.I18N = {…}` (same-origin JS
  file, CSP `script-src 'self'` — no inline scripts). Catalogs are
  YAML in `locales/` (embedded, loaded at startup); maintenance =
  edit YAML + restart. Per-viewer language is intentional (no
  global setting). Base-tag auto-match: `de-CH` → `de`, `pt-BR` →
  `pt` (unshipped → English). The "never `{{` in YAML" rule prevents
  go-i18n template-action parse failures.
- **Theme (light/dark)**: no flash on load, and the toggle needs no
  reload. The `kiusan-theme` cookie (`dark`/`light`, 1-year, `Lax`,
  JS-only) is the viewer's explicit choice; `render.go`'s `themeClass`
  reads it in `renderPage` and `static/layouts/home.html` renders it as
  a class on `<html>` (`theme-dark`/`theme-light`, no class when the
  cookie is absent). The CSS dark theme is the same `:root` tokens
  re-targeted (two identical blocks in `style.css` — edit them
together): one under `@media (prefers-color-scheme: dark)` scoped to
  `:root:not(.theme-light)`, one scoped to `:root.theme-dark`. Without
  the cookie the media query follows the system setting (the default);
  `static/js/theme.js` (loaded in `partials/head.html`) then follows
  live system changes while no cookie is set, and the header toggle
  (`partials/theme-toggle.html`, beside the locale select) flips the
  theme, mirrors it onto the same classes, and persists it to the
  cookie. The toggle's icon is one fixed symbol (sun top-left,
  diagonal slash, moon bottom-right — all `currentColor`, always
  visible; only its color changes with the theme, no icon swapping),
  and its localized `aria-label` is managed by `theme.js` from
  `window.I18N` (not a `data-i18n-aria` marker) and re-applied on
  language changes via `Locale.onChange`. `meta theme-color` in `partials/head.html`
  colors the mobile browser chrome per system scheme.
- **AutoMigrate is additive-only**: it creates tables and adds columns at
  startup but does not drop or modify anything; destructive schema changes
  need explicit SQL migrations (none exist yet).
- **Template engine** `Reload`/`Debug` are gated on the dev flag
  (`KIUSAN_DEV` / the config file's `dev` key) — while set, template
  edits do not require a restart; without it the templates render as
  parsed at startup.
- **Slices before indexing**: `meeting.Dates` must be checked for empty
  before indexing (handlers must not panic on malformed stored data).
- **Template action quotes & range root**: never put quoted string
  literals inside `{{...}}` actions that sit inside an attribute value —
  html/template mis-tokenizes and the parse failure surfaces somewhere
  odd ("in attribute name"); precompute such values in the handler.
  Inside a nested `{{range}}` the page data root is `$.`, not `.` (the
  loop variable shadows it).
- **Checkbox binding**: the schema binder accepts only `on` or a
  parseable bool for `bool` fields, so the form's checkboxes use
  `value="true"` and the handler reads them via
  `c.FormValue(name) != ""` instead of the binder — an unparseable
  checkbox value 400s the whole submission.
- **The end-date field is `enddate`**: deliberately not named after
  `Meeting.Expires` — the binder would feed a `YYYY-MM-DD` value into
  `*time.Time` (RFC3339-only `TextUnmarshaler`) and 400 the form.
- **Answers mark instants, not rows**: marks are keyed by
  `slotKey(slot)` (the slot's absolute UTC instant, seconds stripped), so
  editing the poll (adding/removing slots) never shifts stored marks;
  `pruneAnswers` drops marks for slots that no longer exist, and both
  links survive every edit.
- **Marks: the explicit red "no"**: the form cells offer the green /
  yellow / red toggles, and the red ✗ "no" is a *stored mark* in its
  own right (a vote's explicit no is the same idea — a prior design
  made red the unmarked state; that was walked back). `collectMarks`
  accepts `""`, `g`, `y`, `r`; pressing a mark's button toggles it, so
  "no" is set and cleared exactly like green/yellow. Unmarked cells
  are *neutral* — no tint, no glyph, no pressed button (`respCol.Fcls`
  / `Csls` carry `st-` only for a set mark; a cell's class list is
  built with `{{if …}}` guards around `st-{{…}}` so a neutral cell
  never renders `class="cell st-"`). Single-signup: a "no" never
  counts as a signup, so an answer may carry any number of `r` plus
  at most one `g` (a `y` is rejected); a `g` mark greys out the rest
  of the form row, an `r` does not. The `.ics` download is the viewer's
  *yes* slot only (the handler filters the marks to `g`, the link
  renders while a `g` exists — `ownYes` + `marksOf`). Totals count `g`
  and `g`+`y` as before; `r` and empty are uncounted. The small legend
  above the table (`meet.legend`) documents the glyphs, which are
  rendered at 1.25rem inside the fixed 44px columns (the buttons are
  34px chips — see the `style.css` layout note).
- **The edit form row is the table's last respondent row**: when
  editing an answer (`?edit=<id>`), the respondent's row is *not*
  rendered in place — it is skipped in the `{{range .Cols}}` loop and
  rendered as the table's last respondent row (prefilled from
  `meetingPage.FormCol`, the matching `respCol`), directly above the
  save/cancel bar and the totals rows (which stay the table's last
  rows), so long tables need no scrolling. Saving/canceling navigates
  to the plain page, where the row renders in its normal list position
  again; the move is a render-only choice, never persisted.
- **Two links, one route**: `meetingHandler` tries the user key, then the
  admin key, to pick the view. The admin link is a capability URL:
  admin-keyed endpoints (answer edit/delete, the poll edit form and its
  `meetingkey` field) are authorized by the key alone and carry no CSRF
  token; the cookie-identity endpoints (answering, deleting the own
  answer) require the `csrftoken` form field.
- **CSRF secret**: resolves env `KIUSAN_SECRET` > the config file's
  `secret` > auto-generated (while no source sets it); the effective
  value is persisted to the 0600 `kiusan.yaml` on every start (the env
  is the setter-of-record), so tokens survive restarts out of the box.
  The secret is plaintext in the file — the 0600 permission is the
  protection (no encrypted secrets store: a local key beside local
  ciphertext adds nothing).
- **Rate limiting & link keys in the log**: the unauthenticated write
  routes carry per-client limits (20 creates / 30 answers per minute,
  consts in `main.go`) on top of the per-poll size caps; the request
  logger's `Skip` covers every capability URL (`/meet/`, `/vote/`,
  `/vote-img/`, `/meet-form/edit/`, `/vote-form/edit/`) so link keys
  never reach the log.
- **Store startup (waiting for the database)**: `main()` does not
  `log.Fatalf` on a first `store.Open` failure — `openStoreUntilReady`
  retries it (connect + AutoMigrate) with a capped exponential backoff
  (1s → 2s → … → 30s max) until the store opens, and only then does the
  server start listening: a slow-starting database (e.g. a compose
  postgres still initializing/upgrading its data dir) used to turn the
  container into a crash loop (fatal → docker restart → backoff →
  repeat), and while waiting the app serves no 500s at all — the port
  is simply not open yet, which the healthcheck reports as
  connection-refused (the image's 60 s start period keeps the state at
  "starting" through a normal wait). The fail-fast classifier
  `storeErrIsFatal` gives up (a single `log.Fatalf`) on errors that will
  not heal by waiting: the database answered but rejected the config
  (auth rejection, a missing `database`/`role`, no `pg_hba` match, a
  mysql/mariadb `Access denied for user`) and an unresolvable hostname
  (`no such host`); everything else (dial refused, timeout, a locked
  sqlite file) keeps waiting. The classification is message-based on the
  final error string — the GORM/pgx error chain is not reliably
  type-traversable past the driver's wrappers.
- **Expiry**: `Expires` is end-of-day (23:59:59) in the meeting's
  timezone; the form's `enddate` is optional and defaults to three
  months, so every poll has one — `parseEndDate` rejects a past date and
  a date more than five years out ("End date is too far in the
  future"), so the horizon is bounded. An ended poll answers with 410, mints
  no new identity cookie, and hides the form — but the admin page keeps
  its edit button, so the organizer can prolong the poll and reopen
  answering.
- **Poll lifecycle (close / re-open / delete)**: `Meeting.Closed` is
  independent of `Expires`. A closed poll answers like an expired one
  (410 on all three answer endpoints, no new identity cookie, no form
  row), but both links keep rendering the answers table as a static
  matrix (the shared `partials/answers-table.html`; the row
  edit/delete icons render only while the poll is open). An expired
  (not closed) poll keeps the old display: the notice only, no table.
  The admin page shows "Close poll" while the poll is open, "Re-open
  poll" while it is closed, and always a "Delete poll" button that
  opens an inline warning (`role=alert`, a JS-gated two-step confirm —
  the confirm button is the only submit path). The lifecycle routes are
  capability URLs (admin key only, no CSRF) like the other admin
  endpoints. Delete purges the row — with every answer and its stored
  identity — and expires the requesting browser's identity cookie in
  the redirect to `/`.
- **Final marks (closed polls)**: on a *closed* poll the admin marks
  where the decision landed — one or more slot columns (meeting) /
  option columns (vote) — and both links frame them: the `final`
  cells (header + body + totals) get the accent tint + a 2px accent
  frame (inset shadows — left/right on every final cell, top on the
  column's single final header cell (`final-top`: the date cell for a
  single-slot column, the time cell otherwise; the choice cell for the
  vote), bottom on the last content row — the `pre-footer` class the
  handlers flag on the row above the footer (a class, not `:has()`, so
  it works in every browser); the frame's right bar sits 1px inside the
  final cells' normal `border-right` — the grid line the final column
  keeps like every other column — and in the borderless gap row only,
  that line is a transparent spacer of the same width
  (`tr.totals-gap td.final:not(:last-child)`), so the bar lines up top
  to bottom without a visible line). The table *box itself* is
  cell-drawn — the
  `.table-scroll` div is a bare scroller (no border/fill/radius, no
  `has-footer` class any more): the surface fill sits on the cells
  (the header's `--bg`, the row hover, the mark tints, and the footer
  row's `--bg` all paint over it), the edges are cell borders (top on
  the first header row — the sticky pin keeps it in view while
  scrolling —, left on the name column, right on every cell's
  border-right, bottom on the last row's border-bottom), and the card
  radius sits on the four corner cells (the `totals-gap` keeps its
  left/right edge borders so the side lines run through it, its bottom
  border is the grid line above the totals block). That is what lets
  the borderless footer row sit outside the box on the page background
  with nothing flanking it. The frame's corners
  follow `--radius-card` where they meet the table's right edge
  (`th.final-top:last-child` + the corner-cell rules). Trade-off: while
  a long table scrolls past the port's bottom, no bottom edge line is
  visible until the table's end (the port is bare — a port-pinned line
  would need the old div border). The table ends with a borderless
  `final-footer-row`: the rotated `Final!`
  label (reads bottom-up, no box) below each final column in the user
  view, and — in the closed admin view alone — a check-only toggle
  button (`.final-btn`, icon-only, aligned with its column) in every
  slot/option cell, the localized "Choose final slot(s):" / "Choose
  final option(s):" label in the name cell (wrapping, `white-space`
  normal overrides the name column's `nowrap`, width-capped so the
  max-content table never stretches the column); each button
  posts its own `slot` / `choice` value to the empty `#final-form` the
  page templates render below the table (the HTML5 `form` attribute —
  it works without JS). Storage:
  `Meeting.FinalSlots` (the slots' `TimeSlice` instants) and
  `Vote.FinalChoices` (the options' stable IDs, a `StringSlice`), both
  JSON-in-TEXT like the other lists. Toggling goes through
  `POST /meet/+/final` / `POST /vote/+/final` (capability URLs, admin
  key only, no CSRF — like close/reopen/delete): a user key 404s, an
  open poll 400s, and a single-signup meeting 400s (the feature is off
  for that shape entirely). Re-opening always clears the marks — the
  decision is invalidated — and the re-open button turns into the
  amber two-step warning (`.reopen-warning`, the shared
  `wireTwoStep()` helper in `page.js`) while any are set. Edits prune:
  a removed slot/option takes its mark with it (`pruneFinalSlots` /
  `pruneFinalChoices` in both form handlers), and flipping a meeting
  to single-signup wipes the marks with the answers. Single-choice
  *votes* do keep the feature (a picked option can be final). The
  frame/label is render-only: it touches no totals, answers, or
  lifecycle state.
- **Deleted-poll 404**: a link key that resolves to no poll or vote
  renders `static/meet-gone.html` with status 404 (`linkGone`), for
  `GET /meet/+`, `GET /vote/+`, and the two form edit routes (`GET
  /meet-form/edit/+`, `GET /vote-form/edit/+`) — a full page,
  deliberately different from the plain-text 404 of an unknown path.
  Fiber v3's `c.Render` only sets the body and content type, so the
  404 status set on the ctx around it is the one that ships; POST
  answer/lifecycle endpoints keep the plain 404.
- **Totals rows**: both answers tables end with per-column summary
  rows (`tr.totals-row`, one cell per slot/choice, one row per counted
  mark): the meeting counts green (`Yes`) and green + yellow
  (`Yes + Maybe`) per slot; the vote counts per choice in the type's
  order (`Yes` always, `Maybe` in yes-maybe-no, `No` in yes-no +
  in yes-no + yes-maybe-no; free text has no marks, no rows — the vote's totals
  carry no combined yes + maybe row, only the meeting does). Each
  row's max cell(s) get the `.totals-hot` class + the answer cells'
  `st-*` styling (tint background + mark text color, via the
  precomputed `Mark`/`Cls` on `totalsRow` — attribute-value template
  actions may not carry quoted literals; the meeting's combined row
  is green); ties highlight together, an all-zero row highlights
  nothing, and non-max cells are dimmed to `--text-2` so the max
  stands out. The label cell is a localized `Total` prefix
  (`totals.total`) + the row's mark symbol in its mark color
  (`tot-g` / `tot-y` / `tot-r`: `✓`, `(✓)`, `✗`; the combined row
  carries `✓ (✓)`), the mark's word as a title tooltip (precomputed
  `Name`/`NameKey`, swapped on language change via `data-i18n-title` —
  html/template escapes the `+` in `Yes + Maybe` as `&#43;` in the
  attribute). The totals are the table's *last* rows — below the
  form row, which then sits second-to-last — set off from the answer
  rows by the `tr.totals-gap` spacer's bottom border (border-collapsed
  tables can't take row margins; per-column cells so the final frame
  runs through it). As everywhere else in the table, every horizontal
  grid line is the row above's border-bottom — the totals cells carry
  no border-top of their own (a top border there would double the
  line between two totals rows), and the final column's totals cells
  keep the normal grid lines like every other column. Counts cover stored answers only (the form row's
  in-flight state is not part of it). Visibility: always on the admin
  page; on the user page they are hidden by a single-signup meeting,
  by `Vote.HideTotals` (the vote form's hide-totals option), or by
  hidden respondents on either page type. Collapsible: the block starts
  collapsed for every view (the server-rendered `totals-collapsed` class
  on the table); the `tr.totals-gap` row is the toggle — a "Total" +
  chevron caption button (localized via `totals.total`, `aria-expanded`).
  The caption's `Total` word is indented to the name column's left edge
  (the base cell's `0.75rem` padding on the gap row's first cell —
  aligned in both states, so it never touches the box's left edge).
  Collapsed, the caption row is fully borderless on the page background
  (the box reads as ending on the last content row, whose bottom corners
  take the card radius via the `form-row`/`last-row` rules); expanded,
  the divider + frame edges return and the rows fade in (150 ms,
  `prefers-reduced-motion` aware). The word never moves (the rows open
  below it), and the submit bar (below the table) moves with the state.
  While the `final-footer-row` renders, the `pre-footer` frame edge moves
  with the state (the last totals row while open; the form / last-answer
  row above the caption while closed). `page.js` wires the toggle; the
  no-JS fallback `static/css/totals-noscript.css` restores the classic
  expanded look. The state sticks per poll as a display preference
  (not answer data — it works while the viewer has never answered):
  `page.js` pins the open state in localStorage under
  `kiusan-totals-<key>`, the key the table's `data-totals-key` carries
  (the poll's user link — so both links share one setting); opening
  writes it, closing removes it (closed is the default, the entry's
  absence), and a stored-open poll hydrates open on load (the server
  always renders the collapsed fallback).
- **Voting types & the mode checkboxes**: `Vote.VoteType` is `yes`
  (a yes-toggle only — there is no no-button, unselected is neutral),
  `yes-no` (the stored default), `yes-maybe-no`, or `freetext`. Two
  checkboxes shape it, each valid only with specific types:
  `SingleChoice` (max one yes / one note) with `yes` and `freetext` —
  the form greys the other radios out and moves the selection to
  `yes`; `MustAnswer` (every option needs a mark/note before submit)
  with `yes-no`, `yes-maybe-no`, and `freetext` — it greys out `yes`
  (which would force a yes on every option), and the vote page keeps
  the submit button disabled until the answer is complete. The two
  checkboxes disable each other (vice versa). `voteFormPostHandler`
  and `collectVoteAnswers` re-check every combination (400), and
  `validVoteMark` restricts the accepted marks per type (`n` not in
  `yes`, `m` not outside `yes-maybe-no`). An unmarked option is
  neutral in every type — there is no implicit no anywhere (the old
  single-choice "rest become no" normalization is gone). A vote-type
  edit re-shapes stored answers via `pruneVoteAnswers`: to `yes` drops
  the `n`/`m` marks, to `yes-no` drops the `m` marks, to freetext
  drops the marks, from freetext drops the notes.
- **Option images (vote options)**: a vote option may carry an image.
  The form page's choice rows each pair a label input with an image
  slot (one image: click-to-pick and drag & drop both take the first
  file only, a drop onto a filled slot *replaces* the image — the
  image uploads to `POST /vote-img` the moment it lands and the row
  keeps the stored image's ID in a hidden `choiceIMGN` field; the slot
  is the only drop target on a row, the list itself takes no drops);
  a multi-image drop zone below the rows (clickable + drag & drop)
  appends one new option row per photo, removing the trailing empty
  placeholder rows it subsumes (the fresh form's starter line among
  them); a row is valid while it carries a label *or* an image (both
  the
  client's submit gate and the server's row loop enforce it — the
  label is optional *only* while the row has an image), and the row
  order is the answers table's column order. Identity:
  `assignChoiceIDs` keeps a row's stable ID only while the option's
  (label, image) pair is unchanged — a changed label *or* a swapped
  image is a new option (a fresh ID, so the old option's answers are
  pruned by `pruneVoteAnswers`); reordering carries every ID. The pair
  is the identity because a label-less option *is* its image — a
  photo swap keeping the old answers would silently point them at a
  new picture. Ownership: on submit a row's image ID must be this
  vote's own (on edit) or a never-attached upload — a hand-built form
  borrowing another vote's image 400s (`voteChoiceImageIDs` +
  `ReferencedVoteImageIDs`). Detach: an edit drops the images it
  detached from the store right after the save lands (`diffImageIDs`
  → `DeleteVoteImages`), `DeleteVote` cascades to the vote's images,
  and the janitor sweeps *unreferenced* images after the 7-day
  retention (`voteImageRetention` — the window for a half-filled
  form's uploads, which stay unreferenced until the form submits;
  see Finished-poll retention). The vote page: an image option's
  column header (`th-img`) renders the label (while it has one) above
  a ~64px thumbnail; clicking the thumbnail opens the full size in the
  lightbox (`#lightbox` in `static/vote.html`, wired by `vote.js`:
  `object-fit: contain` so the image is always completely visible, the
  greyed backdrop, Esc / × / backdrop close with the focus
  returned to the thumbnail, the ←/→ keys + the prev/next arrows
  cycling through the image options). The controls are positioned by
  JS (`placeControls`) around the *largest* image of the cycle — the
  close just above + to the right of its top-right corner, the arrows
  just outside its widest edges, a 4px gap off the image, clamped to
  the viewport — computed from each image's *true* display size: the
  stored full images are ≤ 1024px and the 96vw × 96vh box never
  upscales them (`max-*`), so on a normal viewport an image renders at
  its natural size, which the thumbnails' aspect ratios can't predict
  (anchoring on the box-fitted size is what sent the controls hundreds
  of px from the image); the sizes are learned as each full image loads
  (a small up-front preload + the main image's `load` event, the anchor
  re-placed on every arrival), so the arrows stay in one place while
  cycling (a moving button is a moving target) and nothing ever overlays
  an image; the arrows are hidden on a single-image vote. The buttons ride the
  `--lb-ctl-*` tokens (a dark chip in light mode, a light chip in the
  dark themes) so they read over the greyed backdrop in both. The form
  page's drag landing line is
  nearest-midpoint over the whole `#choice-rows` container, tracked on
  the container (the rows + gaps bubble up to it): the rows' geometry
  (the dragged row's own band + every other row's midpoint) is measured
  *once* on pickup and re-measured on scroll/resize, so the
  per-pointer-event target is pure math — re-reading the rows' rects on
  every `dragover` forced a layout per event, and *that* is the line's
  perceived delay. The line appears at the dragged row's own position
  the moment the row is picked up, stays put while the pointer sits over
  the dragged row itself, the row gaps, or off the list, and flips to
  the neighbouring zone as soon as the pointer crosses a midpoint; the
  mark class is only touched while its target row/side changes (a
  clear+re-add churn flickers it), and the dragged row is never its own
  target (a computed target there would just erase the line — that was
  the "disappears while moving" judder). Don't "simplify" it back to an
  `e.target`-based hit test — that is what created the dead zones + the
  perceived delay.
  The stored bytes are two re-encoded JPEGs per image
  (`database.VoteImage`, composite PK `ID` + `Kind`) — the upload's
  original bytes never reach the store.
- **Image upload caps & pipeline**: `POST /vote-img` (on the create
  rate limit — an unauthenticated write like the form submit it feeds)
  takes the multipart `files` field with up to `maxUploadFiles`
  (= `maxChoices`, 20) files of `maxUploadBytes` (10 MB) each — a
  phone photo (10–16 MP) is the largest sensible source, everything
  above is discarded by the resize; the app's `BodyLimit` is 50 MB so
  a legal 20 × 10 MB upload is not cut short by the default 4 MB. Per
  file: over 10 MB is rejected `too_large` before it is read;
  `processUpload` reads the dimensions via a header-only
  `image.DecodeConfig` first, so a side beyond `imageMaxSide` (20000px
  — decoding one costs up to a couple of GiB of RGBA) is rejected
  `too_big` *before* the full decode; anything the decoders can't read
  is `not_image` (the blank `image/png` / `image/gif` /
  `golang.org/x/image/webp` imports cover every `accept`ed format except
  `image/bmp`, which has no decoder). The per-file outcomes come back as a JSON array in
  file order (`imageResult`: `id` + source `w`/`h`, or the `err` code)
  and the form maps the codes onto localized messages. On success the
  upload is resized *shrink-only* into the two stored sizes (256px
  thumb + 1024px full — a source at or below a target keeps its native
  size, never upscaled), flattened over white (a transparent PNG must
  not render black in the opaque JPEG output), and re-encoded as JPEG
  q80 under a fresh `store.RandomKey(12)` ID. Don't move the 20000px
  gate after the full decode, and don't raise a cap without checking
  the body limit.
- **The image picker snapshots a live `FileList`**: in `chooser.js`
  the file inputs' `change` handlers (the per-row slot's and the
  zone's) must snapshot `input.files`
  (`Array.prototype.slice.call`) *before* clearing `input.value` —
  the clear is what makes re-picking the same file re-fire `change`,
  and `files` is a live list, so a read after the clear is empty in a
  real browser and nothing uploads. jsdom's `FileList` is not live, so
  jsdom can't catch this — `chooser_test.mjs`'s regression test fakes
  a live list with a getter.
- **Sticky table header (bounded scroll box)**: `.table-scroll` is the
  table's vertical scroller, too (`overflow: auto` + `max-height:
  clamp(320px, calc(100dvh − 18rem), 100dvh)`, `vh` fallback line), so a
  long table scrolls in place while the page keeps its natural height
  for everything else. The `thead` pins via `position: sticky` on the
  `th`s, one row at a time — each row's `top` is the sum of the rows
  above it, measured in `page.js` (the `--th-2` / `--th-3` CSS vars on
  the table; the date label wraps to 1–3 lines, so CSS can't know the
  offsets). Pinning activates only with the `table-sticky` class the
  same code applies after measuring — without JS every offset would be
  0px and the rows would stack on top of each other, so a no-JS browser
  keeps the plain page-scrolled table. `.answers-table` uses
  `border-collapse: separate` (`border-spacing: 0`) — collapse mode
  drops a sticky `thead`'s borders in Chrome; cells draw only their
  right + bottom borders, so nothing doubles and nothing is lost. The
  pinned `th`s take the opaque `--surface` background. The offsets are
  re-measured on table resize (the same `ResizeObserver` as the `--tw`
  width) and on `Locale.onChange` (a locale switch rewrites the date
  labels and can change a row's height). The meeting's `th-name` cell
  keeps its `rowspan="2|3"` — the spanning cell pins with the first row
  while the other rows pin at the exact offsets that tile it; if a
  browser misrenders the sticky span, the fallback is a per-row
  spacer cell in the templates instead of the rowspan.
- **Finished-poll retention (the janitor)**: a poll or vote is finished
  when it is closed or past its end date; its row is purged by the
  `janitor.go` loop once `now >= FinishedAt() + KIUSAN_FINISHED_TTL`
  months (the earlier of closure and end date + the retention,
  calendar months via `AddDate`). The closure moment is stamped in
  `ClosedAt` by the close handler and cleared by re-open; a legacy
  closed row without a stamp falls back to `Expires` (deletion only
  ever later). The loop runs one pass at start, then every 24 h
  (hardcoded); only the retention is configurable. The min/+months
  math runs in Go per candidate row (portable SQL); `Maintenance`
  compacts the sqlite file only after a pass removed rows (no-op on
  the relational backends). The meta line of both page types always
  shows the resulting deletion date (an `f-date` span, `data-style`
  `medium`), and the closed notice shows the closure moment as a
  datetime (`data-style` `datetime`, the `meet.closed` key — the ended
  notice uses `meet.ended`; both are bare pre-date text, no
  "no longer accepts answers" tail, no date-less legacy fallback).
  `purgeFinished` is the pure, directly
  testable core (`janitor_test.go`); `runJanitor` wraps it in the
  goroutine. `VACUUM` is only ever issued by `Maintenance`, which must
  run outside a transaction (the pooled connections sit idle between
  queries in this single-process app, so it holds).
- **The image has no `USER` directive**: `entrypoint.sh` runs as root,
  normalizes the data dir's ownership (`mkdir -p` + `chown -R` on
  `KIUSAN_DATA_DIR`), and drops to `KIUSAN_UID`/`KIUSAN_GID` (default
  the baked `kiusan` user, pinned 1000:1000 in the `Dockerfile`) via
  `gosu`. Don't re-add `USER`, and don't set compose's `user:` /
  `docker run --user` for uid matching — a non-root start skips the
  ownership setup (`--user` still works on an already correctly owned
  dir). `KIUSAN_UID`/`KIUSAN_GID` are image-level only: no
  `kiusan.yaml` keys, the config layer's fixed key list ignores them.
- **Email (the SMTP relay)**: `wneessen/go-mail` behind the
  `KIUSAN_SMTP_*` keys (see Commands → Configuration); "configured" =
  `host` + `from` set (the port defaults 587, the transport
  `starttls`; `insecure` = plaintext for the local test relay,
  `implicit` = direct TLS on 465). **Auth gotcha**: go-mail v0.8.x's
  `WithUsername`/`WithPassword` are stored but *never used* on their
  own — without an explicit `mail.WithSMTPAuth(…)` the client's auth
  type stays at its `NoAuth` default and no `AUTH` command is sent, so
  the relay accepts the session, lets `MAIL FROM` through, and only
  rejects at `RCPT TO` with `553 5.7.1 … Sender address rejected: not
  logged in` (Proton's relay does exactly this). `mailClient` therefore
  pairs the credentials with `mail.SMTPAuthAutoDiscover`, which picks
  the strongest advertised mechanism safe for the connection's
  encryption state (SCRAM over plaintext, PLAIN/LOGIN over TLS —
  Proton answers PLAIN). The `mail_test.go` stub mirrors the gate
  (advertises CRAM-MD5, completes the handshake, 553s an
  unauthenticated delivery) so a dropped `AUTH` exchange fails the
  suite. While unconfigured the whole
  feature is off: the forms' email field + hint + notify checkbox
  render nowhere, the polls' contact line stays off their pages — and
  a form edit must not wipe a stored email (the field is simply
  absent, the handlers keep the stored value + flag). The address is
  optional; a non-empty one is gated by `validEmailAddr` (go-mail's
  RFC 5322 parser) → the plain-text 400 `Email address is malformed`
  (server-side, independent of the UI gate). Sends: the confirmation
  on create + on an edit that adds or changes the address (both links
  via `absURL`), the respondent's add/edit notification (the `Notify`
  opt-in, the organizer's own admin-link answer excluded); always
  plain-text, localized in the submitter's locale (`email.*` keys),
  async (a goroutine, 10 s) — a dead relay is logged, never
  surfaced, and never blocks the request. The relay's password
  persists to the 0600 `kiusan.yaml` like the CSRF secret. Dev: the
  relay is configured in that same file (its `smtp:` block, the
  devcontainer's README documents the flow) — the earlier
  `dev.env` + `runArgs --env-file` wiring is gone: `docker run`
  resolves the file host-side *before* the container exists, and
  Zed's devcontainer runner has no pre-create hook (it ignores the
  spec's `onBuild` pre-build), so a gitignored file can never survive
  a fresh setup.
