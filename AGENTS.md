# AGENTS.md

Contributor and AI-agent guide for the **solace-semp-exporter** codebase. It captures the conventions,
structure and invariants a change should respect. Read it alongside [`CONTRIBUTING.MD`](CONTRIBUTING.MD) and
[`docs/CONFIG.md`](docs/CONFIG.md).

## 1. Technology Stack

* **Language:** Go (see `go` directive in [`go.mod`](go.mod); module name `solace_semp_exporter`).
* **Metrics:** `github.com/prometheus/client_golang` (the exporter implements `prometheus.Collector`).
* **CLI / logging:** `github.com/alecthomas/kingpin/v2` for flags; `github.com/prometheus/common/promslog` +
  `log/slog` for structured logging; `github.com/prometheus/common/version` for build info.
* **Config:** `gopkg.in/ini.v1` for the INI file; `os.Getenv` for environment overrides.
* **Auth / TLS:** `golang.org/x/oauth2/clientcredentials` for broker OAuth;
  `software.sslmate.com/src/go-pkcs12` for PKCS#12 keystores; standard `crypto/tls`.
* **Concurrency:** `golang.org/x/sync/semaphore` bounds concurrent SEMP connections.
* **SEMP transport:** standard `net/http`, `encoding/xml` (SEMP v1), `encoding/json` (SEMP v2).
* **Build & CI:** the mirrored task scripts [`scripts/dev.sh`](scripts/dev.sh) / [`scripts/dev.ps1`](scripts/dev.ps1)
  own every build, lint, test and scan command; a multi-stage [`Dockerfile`](Dockerfile) produces a `scratch` image.
  GitHub Actions call task names only: `ci.yml` runs `all cov scan` on Linux and Windows (on a tag, and on pull
  requests that touch dependencies, the Dockerfile, the workflows or the dev scripts); `tag.yml` pushes the image
  to GHCR and creates the release when a `vX.Y.Z` tag is pushed. Dependabot PRs run the gate; nothing auto-merges.

## 2. Project Structure

```
cmd/solace-semp-exporter/        Entry point: flag parsing, HTTP handler wiring, /solace param parsing
internal/exporter/                Config, the Exporter collector, per-request config, HTTP client, auth, TLS, async prefetch
  config.struct.go                Config struct + ParseConfig (INI + env), endpoint alias parsing
  exporter.struct.go              Exporter type; wires a *semp.Semp per request
  scrapeTargets.go                Scrape-target registry: data source name(s) -> broker kind + SEMP getter call
  exporter.collect.go             CollectPrometheusMetric (dispatch via the registry, solace_up) + Collect()
  exporter.describe.go            Describe() over the metric registry
  dataSource.struct.go            DataSource{Name, VpnFilter, ItemFilter, MetricFilter}
  auth.go / http.go / tlsServer.go  OAuth/basic visitor, HTTP client, HTTPS listener
  asyncFetcher.go                 Prefetch collector used when prefetchInterval > 0
internal/semp/                    SEMP access layer
  getXxxSemp1.go                  One file per SEMP v1 target (POST XML to /SEMP)
  getQueueStatsSemp2.go           SEMP v2 target (GET JSON from /SEMP/v2/monitor/...)
  metricDesc.go                   MetricDesc registry: label sets + all metric Descriptions
  semp.desc.struct.go             Desc, Descriptions, V2Result, field-selection helpers
  prometheusMetric.struct.go      PrometheusMetric wrapper (dedupe key, cardinality checks)
  http.go / helper.go / types/    HTTP verbs, filter escaping, shared XML types
  semp1fixture/                   Generator for the synthetic SEMP v1 replies of the golden tests
  testdata/                       Golden-test data: synthetic replies, realistic scenarios, golden files
  broker*.go                      Transport for the rebuild: BrokerRegistry (one shared http.Transport and connection
                                  limit per broker base URL, path included, bounded; an entry held by an open client is
                                  never evicted), BrokerRegistry.Client / BrokerClient.Close (POST <base>/SEMP under a
                                  per-request timeout, redirects not followed; Fetch pages through showcmd's Pager),
                                  Latch (a broker-level failure stops the scrape's unsent requests), BrokerError reasons.
                                  execute-result is read by internal/flatten, not here
internal/version/                 Link-time build metadata + the solace_exporter_build_info collector
internal/catalog/                 SEMP v1 catalog for the rebuild: types, Load(), embedded catalog.json (generated)
  catalogen/                      Generator: the four XSDs in sempv1/ + overrides/*.txt -> catalog.json and docs
  overrides/                      Curated generator input: policy, labels, names, counters, states, volatile, wildcards,
                                  legacy (today's 49 targets and their metrics under today's names)
internal/showcmd/                 show= grammar for the rebuild: parser, resolver, value validation (the input gate),
                                  policy + allow list, alias table, request kinds, canonical form, Request.Form (command
                                  and keywords, the key of a legacy target), RPC builder, paging
internal/flatten/                 Reply side of the rebuild: streams one SEMP v1 reply page into samples guided by the
                                  catalog (labels, values, info series, duplicates, series cap); golden test in testdata/;
                                  legacy plans (Compile with WithLegacy): the same pass writes today's names from the
                                  legacy targets (legacy.go); Sample.Legacy carries the name, help, type and label names
internal/derive/                  Functions behind derive(...) of legacy.txt (cert dates and CN, version number, local
                                  active, sum, percent), ported from the getters; no catalog or flatten import, no state
internal/brokerauth/              Broker login for the rebuild: wraps the transport's RoundTripper per broker and login
                                  (basic, session token, bearer, oauth2, token file); a process-wide Store reuses SEMP
                                  session cookies per broker base URL (path included), user and keyed password digest,
                                  one login per key; only a 2xx reply counts as a login; 401/529
                                  -> reasons auth/no_session; credentials only to the broker's origin; Secret redacts
internal/collect/                 One scrape against one broker for the rebuild: lines (resolved request, status label,
                                  naming set, alias) -> semp transport -> flatten -> one Result per command, 3 at a
                                  time; an m. line runs its legacy target, a show= line every target of its form and
                                  platform (collect.LegacyTargets); plan cache keyed by command, platform, targets; a
                                  broker-level failure (no 2xx reply) fails the rest unsent with its reason, logged
                                  once; plan cache; solace_exporter_*_total counters
internal/promout/                 Prometheus text / OpenMetrics output of collect results: new names from the catalog,
                                  legacy names written from Sample.Legacy, status series, a stream written as commands finish
                                  (shared families held, deadline from the scrape-timeout header), SnapshotCollector;
                                  legacy solace_up: one endpoint="global" series with today's text for a broker-level
                                  failure
internal/parity/                  Test only, removed with the getters: runs today's 49 getters on the test replies and
                                  drafts the legacy names (testdata/legacy.draft.txt, testdata/unplaced.txt)
internal/web/                     Index page handler/template + exporter Basic Auth wrapper
configs/                          Sample INI config (also baked into the Docker image)
docs/CONFIG.md                    Full settings + scrape-target reference
docs/CATALOG.md, docs/catalog/    Generated reference of every show command and its metrics (do not edit)
examples/                         Grafana dashboards and an NGINX reverse-proxy Helm chart
scripts/                          dev.sh / dev.ps1 task scripts: the only build, lint, test and scan entry point
test/                             Captured SEMP fixtures (test/data) and an OAuth e2e stack (test/oauth)
tools/semp1fixtures/              CLI behind `go generate ./internal/semp` (regenerates the synthetic replies)
tools/catalogen/                  CLI behind `go generate ./internal/catalog` (regenerates the catalog and its docs)
sempv1/                           The four SEMP v1 XSDs (10.26.0; request + reply, software + appliance)
```

## 3. Coding Standards & Conventions

* **Formatting/linting:** code must pass `./scripts/dev.sh vet`: `go vet`, `gofmt -l` (unformatted code fails the
  gate; fix it with `gofmt -w`), `go mod tidy -diff`, `staticcheck` and `errcheck`. The linters are pinned as `tool`
  directives in `go.mod` and run through `go tool`. Keep imports
  grouped (stdlib, then third-party) and use tabs for indentation.
* **Logging:** use the injected `*slog.Logger` with key/value pairs (`logger.Error("msg", "err", err, "broker",
  uri)`), not `fmt`/`log`. Do not `panic` in a scrape path (see §7).
* **Errors:** wrap with `%w` (`fmt.Errorf("...: %w", err)`); return early. Config parsing returns
  `(..., *Config, error)` and fails fast on invalid/incomplete input.
* **Metrics namespace:** every metric name is prefixed with `solace_` — this is applied once in
  `NewSemDesc` (do not repeat the prefix in call sites). The one exception is `internal/version`, which describes
  the exporter process rather than a broker and therefore spells out `solace_exporter_build_info` directly.
* **Build metadata:** `internal/version.{Version,Commit,BuildDate}` are set via `-ldflags -X` by the dev scripts'
  `build` task and by `Dockerfile` build args that `.github/workflows/tag.yml` fills in from the tag. The git tag is
  the version (`v1.4.2`; the image tag drops the `v`) and `--version` prints it. Never hardcode a version in
  source; change the injection point instead.
* **Value types:** pick `prometheus.CounterValue` for monotonic counters and `prometheus.GaugeValue` for gauges
  when emitting via `semp.NewMetric`.
* **No magic values:** durations, page sizes and channel capacities are named constants (`longQuery`,
  `capMetricChan`, `metricCacheChunkSize`, ...).
* **Security exceptions:** the SEMP HTTP client intentionally uses `InsecureSkipVerify` (broker certs are often
  self-signed); it is annotated `//nolint:gosec`. Do not remove the annotation without changing the behaviour.

## 4. Scrape Handlers & SEMP Access

* **Handler wiring (`main.go`):** `/metrics` serves process metrics plus `solace_exporter_build_info` (registered
  on the default registry only, so the constant series is not repeated on every alias endpoint); `/solace` parses `m.<Target>` GET params into
  `[]exporter.DataSource`; each `[endpoint.<alias>]` config section becomes its own handler. Every handler is
  wrapped with `web.WrapWithAuth` (exporter Basic Auth). When `prefetchInterval > 0`, alias handlers are served by
  an `AsyncFetcher` from cache instead of scraping inline.
* **Parameter grammar:** a `/solace` value is `vpnFilter|itemFilter[|metricFilter,...]`; fewer than two
  `|`-separated parts is skipped/rejected with a log. The metric filter (third part) is SEMP v2 only.
* **Dispatch (`scrapeTargets.go`, `exporter.collect.go`):** `CollectPrometheusMetric` looks up `DataSource.Name` in
  the `scrapeTargets` registry. Each target is registered under its bare name and a `...V1` alias (e.g.
  `"VpnStats", "VpnStatsV1"`) with a `brokerKind`: `softwareBrokerOnly` / `hardwareBrokerOnly` targets are gated on
  `e.config.IsHWBroker` and emit an explanatory error otherwise, as do unknown names.
* **SEMP v1 getters:** build an `<rpc><show>...</rpc>` command and let the shared helpers in `semp1Request.go` do
  the request: `semp.fetchSemp1` POSTs it to `<brokerURI>/SEMP`, decodes the XML into a local `Data` struct (which
  embeds `types.Reply` for `more-cookie`/`execute-result`), checks the execute-result and maps failures to the `up`
  contract. Paged calls use `fetchSemp1Pages` with `<num-elements>` = `sempPageSize`; it follows the more-cookie
  and hands every page to a callback that emits the metrics.
* **SEMP v2 getters:** `GET` `<brokerURI>/SEMP/v2/monitor/...` via `semp.getHTTPbytes`, decode JSON, check
  `Meta.ResponseCode == 200`, follow `Meta.Paging.NextPageURI`. Field selection uses `select=`, filtering uses
  `where=`. Unlike v1, v2 does **not** support `*` wildcards.
* **Auth:** requests are decorated by `httpRequestVisitor` from `Config.setAuthHeader` — Basic Auth or an OAuth
  bearer (optionally issuer-prefixed). The visitor is always non-nil.
* **Return contract:** getters return `(up float64, err error)`: `up >= 1` success, `up == 0` recoverable failure
  for this target, `up == -1` unrecoverable (e.g. broker unreachable) which aborts the remaining targets and is
  reported under the `global` endpoint.

## 5. Adding a Metric or Scrape Target

To add or extend a target:

1. **Describe the metrics** in `internal/semp/metricDesc.go`: add entries to an existing `Descriptions` block or a
   new one, using `NewSemDesc(fqName, sempV2field, help, variableLabels)`, and register the block under a key in the
   `MetricDesc` map. Reuse an existing `variableLabels...` slice where the label set matches.
2. **Implement the getter** as `internal/semp/getXxxSemp1.go` (or a `...Semp2.go`), following the pattern in §4:
   inner struct with `xml:`/`json:` tags (embedding `types.Reply` for SEMP v1), `fetchSemp1`/`fetchSemp1Pages`,
   `ch <- semp.NewMetric(...)`, return `(up, err)`.
3. **Wire the dispatch** by adding `target("Xxx", anyBroker, byVpnAndItemPaged((*semp.Semp).GetXxxSemp1))` to
   `scrapeTargets` in `scrapeTargets.go`: `target` also registers the `XxxV1` alias, the adapter (`noFilter`,
   `byItem`, `byVpn`, `byVpnAndItem`, `...Paged`) passes the matching `DataSource` filters and
   `e.config.SempPageSize`. Use `hardwareBrokerOnly` / `softwareBrokerOnly` if the target is broker-type specific,
   and add the names to `dispatchTargets` in `dispatch_golden_test.go` (a test enforces this).
4. **Document it** by adding a row to the "Supported Scrape Targets" table in `docs/CONFIG.md`, the table in
   `internal/web/templates/index.html`, and the metric groups table in `README.md`.
5. **Test it** by registering the getter in `semp1Getters` (`internal/semp/golden_test.go`), running
   `go generate ./internal/semp` to create its synthetic reply and then generating its golden file (see §6).

To add a new named endpoint, no code change is needed — add an `[endpoint.<name>]` section to the config file.

## 6. Testing

* **Run:** `./scripts/dev.sh test` (`go test -race -count=1 ./...`). `./scripts/dev.sh cov` runs the suite with
  coverage, writes `coverage.html` and fails when the total drops below the last recorded one (an intended drop is
  stated in the change and `scripts/logs/cov.log` deleted). Every task logs to `scripts/logs/<task>.log`;
  `./scripts/dev.sh all cov scan` is what CI runs.
* **Style:** table-driven tests; shared helpers live in `helper_test.go`.
* **Golden (characterization) tests:** `internal/semp/golden_test.go` runs every SEMP getter against a fake broker
  (happy path, paged reply, HTTP error, malformed body, failed execute-result) and compares the SEMP requests sent,
  the `(up, err)` result and every emitted metric with `internal/semp/testdata/golden/*.golden`. Replies live in
  `testdata/semp1/` (synthetic, one unique number per field, generated from the getters' reply structs by
  `go generate ./internal/semp`; a test fails if they are outdated) and `testdata/semp1-scenarios/` (hand-written,
  realistic values for string-dependent branches). Metric names, help texts and labels are pinned in
  `testdata/golden/metric_descriptions.golden`. A diff in a golden file is a behaviour change: only regenerate with
  `go test ./internal/semp -run TestGolden -update` when the change is intended, and review the diff.
* **Catalog:** `internal/catalog/catalog.json`, `docs/CATALOG.md` and `docs/catalog/` are generated from `sempv1/`
  and `internal/catalog/overrides/` by `tools/catalogen`; `TestCatalogIsUpToDate` fails when they are stale.
  Regenerate with `CATALOG_UPDATE=1 ./scripts/dev.sh test` (or `go generate ./internal/catalog`) and review the
  diff. The format of each override file is described at its top; an entry that matches no schema path fails the
  generation. `TestCatalogCoversCapturedReplies` checks that every element in the captured replies is in the catalog.
* **Show requests:** `internal/showcmd` turns a `show=` value or an `m.<Name>` alias into the SEMP v1 RPC. Every user
  value is checked against its catalog value type and the RPC is written with `encoding/xml`; never build an RPC by
  string formatting. `regression_test.go` expands the legacy alias table (`testdata/aliases.ini`, today's 49 targets
  and their `...V1` names) and compares each RPC with the request the old getter sends in its golden file; every
  difference is a named exception with its reason.
* **Reply flattening:** `internal/flatten` turns a reply page into samples with the catalog's labels and values. Its
  golden test flattens every reply in `test/data/semp1-*.txt`, the getter scenarios and synthetic replies of
  `internal/semp/testdata/` and the catalog-generated replies in `internal/flatten/testdata/synthetic/`, and lists every
  sample, skip (unknown element, duplicate series, page conflict, unknown state, bad value, long label) and the stats
  in `internal/flatten/testdata/golden/`. The synthetic replies must emit every metric of their tree and skip nothing;
  regenerate them with `go generate ./internal/flatten/...` after a catalog change. A diff in a golden file is a
  behaviour change: regenerate with `go test ./internal/flatten -run TestFlattenGolden -update` and review it.
  `FuzzPage` runs its seeds in the gate; fuzz longer by hand with `go test ./internal/flatten -run '^$' -fuzz FuzzPage`.
* **Transport:** `internal/semp/broker_test.go` and `brokerpages_test.go` run the new transport against an `httptest`
  fake broker: paging (no cap by default, a cap, a repeated or cyclic more-cookie ends with `page_limit`), every
  reason, broker-level failures and the Latch (one request per scrape with one connection), body closing, the
  connection limit, registry eviction on an injected clock (never of an entry held by an open client), and no
  credentials in errors, a malformed broker URL included.
* **Broker login:** `internal/brokerauth` tests use an `httptest` fake broker that issues `Session` and `ProxySession`
  cookies and counts logins, a fake OAuth2 token endpoint and an injected clock; waits on another request's login run
  in `testing/synctest`. `TestNoSecretInLogsOrErrors` and `TestSecretRedaction` fail if a password, token or cookie
  reaches a log line, an error text or any fmt/slog/JSON form.
* **Collect and output:** `internal/collect` and `internal/promout` tests run end to end through an `httptest` fake
  broker with the replies of `internal/flatten/testdata/synthetic/` and `test/data/semp1-*.txt`, and parse every reply
  back with `expfmt` (text and OpenMetrics). A failed command has exactly one reason from `collect.Reasons`, delivers
  no samples, and the HTTP status stays 200; changing the reason list changes the status series, so update
  `collect.Reasons`, the docs and the tests together. Streaming tests block a command in the fake broker to prove that
  a finished command's families are written first and a shared family is held.
* **Legacy plans:** `internal/flatten/legacy_test.go` runs hand-written definitions over the `widget` fixture of
  `helper_test.go`: every value form, option, filter operator and label source, rows whose inputs arrive in any order,
  a definition parked at an enclosing row, absent elements, bad values, duplicates, the series cap and `Compile`
  errors; `legacy_catalog_test.go` compiles every target of the catalog; `FuzzLegacyPage` fuzzes one legacy plan.
  `internal/catalog/catalogen/legacy_test.go` checks the parse of `legacy.txt` and every validation error against the
  fixture (`testdata/basic/overrides/legacy.txt`); `internal/catalog/legacy_test.go` the encode round trip, the parse
  errors and the label rule (`Reply.Resolve`); `internal/derive` each function against the getter's semantics.
  `internal/collect` tests which targets a line selects and the plan cache keys; `internal/promout` tests write
  legacy samples (counters included) in both formats and parse them back. A change to `legacy.txt` needs
  `CATALOG_UPDATE=1 ./scripts/dev.sh test`. A `*` path segment in `legacy.txt` expands to every child element that
  resolves (the client targets use `client/*/client/...`); `legacy_test.go` of catalogen tests the expansion.
* **Legacy parity:** `internal/parity` holds a table of today's targets (a test keeps it equal to `scrapeTargets.go`
  and `internal/showcmd/testdata/aliases.ini`) and runs each getter on its synthetic reply, the scenarios and the
  captured replies. `PARITY_DRAFT=1 go test ./internal/parity -run TestDraftLegacy` rewrites the draft mapping and
  the list of what it could not place; the output is deterministic, so review its diff like a golden file.
  `compare_test.go` is the parity comparison: for every target on every reply of its platform (synthetic, scenarios,
  catalog-generated, captured) it runs the new side (alias -> showcmd -> catalog legacy targets -> legacy plan ->
  promout, text and OpenMetrics) and today's getter with today's dedupe, parses both (text with `expfmt`,
  OpenMetrics with a small parser that `TestOpenMetricsParserAgreesWithExpfmt` holds to `expfmt`, which is too slow
  under `-race`) and compares families (name, help, type) and series (labels, value). Every difference must match one entry of the exception
  table in that file, with its reason: a getter bug fix (getter file:line), an element absent from the reply, or a
  difference the human decided (`decided by the human:`); a new kind of difference is the human's to decide. The test fails on a difference no entry covers and on an entry that no
  longer occurs; it also fails when a family of a target is never proven equal on some reply. A completeness test
  checks that every family of `internal/semp/testdata/golden/metric_descriptions.golden` (but QueueStatsV2 and
  `solace_up`) has a metric line in `legacy.txt`. The scenarios in `internal/semp/testdata/semp1-scenarios/` carry the
  branches (`<Getter>-enums-exact|case|unlisted`, `-lag`, `-flows`, `-primary-vr`/`-backup-vr`, ...).
* **Frozen legacy goldens:** `internal/flatten/legacy_golden_test.go` (`TestFlattenGoldenLegacy`, the same `-update`
  flag) runs every legacy target on the replies of the golden sources and compares each legacy sample, skip and the
  stats with `internal/flatten/testdata/golden-legacy/`; a diff is a change of today's names: review it.
* **Where test data lives:** `test/data/` holds payloads captured from real brokers (with the `curl` command that
  produced them) and is shared by hand-written unit tests and docs. `internal/<package>/testdata/` holds data
  generated for or by tests of that package (Go convention; ignored by `go build`): synthetic replies, scenarios and
  golden files.
* **Static checks:** `./scripts/dev.sh vet` must pass; it also fails when `go.mod`/`go.sum` are not tidy, so run
  `go mod tidy` after touching dependencies. `./scripts/dev.sh scan` runs `govulncheck` and a trivy scan of a
  freshly built image.
* **End-to-end:** the dev scripts do not start a broker; checks against a live broker use an existing test broker.
  `test/oauth/docker-compose.yaml` (Keycloak + a Solace broker + a scrape check for the OAuth path) stays as an
  example to run by hand with `docker compose`. Neither is part of CI.

## 7. Project-Specific Patterns & Invariants

* **Config isolation:** the shared base `*Config` is never mutated after startup. The `/solace` handler derives a
  per-request `Config.Clone()` and overrides `Username`/`Password`/`ScrapeURI`/`Timeout` on the copy so concurrent
  scrapes cannot clobber each other's credentials.
* **Shared OAuth cache:** `Config.oAuthToken` is intentionally shared by pointer across clones so the token stays
  warm; the token is read fresh from the cache on every request (it refreshes shortly before expiry).
* **Never crash the process:** `Collect` and the async fetcher wrap `CollectPrometheusMetric` in `recover()` — a
  malformed broker reply must degrade to fewer metrics, not take down the exporter (which may front many brokers).
  The auth visitor must therefore always be non-nil.
* **Deduplication:** `Collect` keeps a `map[string]PrometheusMetric` keyed by `PrometheusMetric.Name()` (fqName +
  label values) and emits the last value per key. Two enabled targets that produce the same metric name with
  different label sets collide — avoid combining them (see the metric-collision note in `docs/CONFIG.md`).
* **Label cardinality:** `semp.NewMetric` panics if the number of label values differs from the `Desc`'s
  `variableLabels`, or if a value is not valid UTF-8. Pass label values in the exact order of the label slice.
* **`solace_up`:** emitted once per target with `error` and `endpoint` labels; `up == -1` is reported under
  `endpoint="global"` and stops processing further targets.
* **Prefetch semantics:** `AsyncFetcher` deprecates all cached metrics before each poll and deletes the ones not
  refreshed, so stale series disappear. All prefetch endpoints honour the same exporter Basic Auth.
* **Filters:** SEMP v1 supports `*` wildcards in VPN and item filters; SEMP v2 needs a concrete VPN (falling back to
  `defaultVpn` when the filter is `*`) and uses `where=`/`select=` query filters instead.
* **Untrusted filters:** VPN/item filters come from the scrape request. In SEMP v1 commands always wrap them in
  `semp1Escape(...)` and pass them as `%s` arguments, never inside a `fmt.Sprintf` format string;
  `TestSemp1CommandsEscapeFilters` checks every getter registered in `semp1Getters`.

## 8. Example

A minimal SEMP v1 target — metric description, getter and dispatch wiring:

```go
// internal/semp/metricDesc.go
var Memory = Descriptions{
    "physical_memory_usage_percent": NewSemDesc("system_memory_physical_usage_percent", NoSempV2Ready,
        "Physical memory usage percentage.", nil),
}
// ... registered in the MetricDesc map:
//   "Memory": Memory,
```

```go
// internal/semp/getMemorySemp1.go
func (semp *Semp) GetMemorySemp1(ch chan<- PrometheusMetric) (float64, error) {
    type Data struct {
        RPC struct {
            Show struct {
                Memory struct {
                    PhysicalUsagePercent float64 `xml:"physical-memory-usage-percent"`
                } `xml:"memory"`
            } `xml:"show"`
        } `xml:"rpc"`
        types.Reply // more-cookie and execute-result
    }

    var target Data
    // up is -1 if the broker is unreachable (aborts the remaining targets), 0 for a bad reply or failed result.
    if up, err := semp.fetchSemp1("<rpc><show><memory/></show></rpc>", "MemorySemp1", 1, &target); err != nil {
        return up, err
    }

    ch <- semp.NewMetric(MetricDesc["Memory"]["physical_memory_usage_percent"],
        prometheus.GaugeValue, target.RPC.Show.Memory.PhysicalUsagePercent)
    return 1, nil
}
```

```go
// internal/exporter/scrapeTargets.go — inside the scrapeTargets registry
target("Memory", anyBroker, noFilter((*semp.Semp).GetMemorySemp1)),
```

Scrape it via `http://<host>:9628/solace?m.Memory=*|*`, or add `Memory = *|*` to an `[endpoint.<alias>]` section.

## Related Projects

Public ecosystem projects this exporter integrates with:

* [Prometheus](https://prometheus.io/) — scrapes and stores the exposed metrics.
* [Grafana](https://grafana.com/) — dashboards for the metrics (see [`examples/grafana`](examples/grafana)).
* [Solace PubSub+ & the SEMP API](https://docs.solace.com/Admin/SEMP/Using-SEMP.htm) — the monitored broker and its
  management protocol.

## graphify

This project has a knowledge graph at graphify-out/ with god nodes, community structure, and cross-file relationships.

When the user types `/graphify`, use the installed graphify skill or instructions before doing anything else.

Rules:
- When graphify-out/graph.json exists, run `graphify query "<question>"` before your first grep, search or source-file read for a codebase question, and put this rule in every subagent prompt that explores code. Read raw files only for lines the graph or an earlier read already located. Use `graphify path "<A>" "<B>"` for relationships and `graphify explain "<concept>"` for focused concepts. When the answer is under a Markdown heading, `graphify section "<heading>"` prints that section's text, so the .md need not be opened. These return a scoped subgraph, usually much smaller than GRAPH_REPORT.md or raw grep output.
- Dirty graphify-out/ files are expected after hooks or incremental updates; dirty graph files are not a reason to skip graphify. Only skip graphify if the task is about stale or incorrect graph output, or the user explicitly says not to use it.
- If graphify-out/wiki/index.md exists, use it for broad navigation instead of raw source browsing.
- Read graphify-out/GRAPH_REPORT.md only for broad architecture review or when query/path/explain do not surface enough context.
- After modifying code, run `graphify update .` to keep the graph current (AST-only, no API cost).
- A committed graphify-out/graph.json is rewritten whole on every build, so a large diff to it in a pull request is expected. Do not flag it as churn or suggest skipping the graph rebuild or its hooks.
