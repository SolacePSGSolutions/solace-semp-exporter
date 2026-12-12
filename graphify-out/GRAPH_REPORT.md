# Graph Report - solace-semp-exporter  (2026-12-12)

## Corpus Check
- 136 files · ~73,366 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 19 file(s) not represented in the graph (top: (none) 8, .bru 4, .ini 2)

## Summary
- 1025 nodes · 2968 edges · 64 communities (56 shown, 8 thin omitted)
- Extraction: 86% EXTRACTED · 14% INFERRED · 0% AMBIGUOUS · INFERRED: 403 edges (avg confidence: 0.86)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `70ef674a`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- dispatch_golden_test.go
- golden_test.go
- go_pkg_testing
- config.struct.go
- dev.sh
- dev.ps1
- steps
- semp1fixture.go
- testing.T
- with
- solace-semp-exporter/main.go
- semp1Request_test.go
- updates
- exporter_proxy
- hashicorp_backend.go
- scrapeFunc
- resolver.go
- spec
- context.Context
- env
- Solace SEMP Exporter
- Contributor Covenant Code of Conduct
- github.com/prometheus/client_golang/prometheus.Desc
- Config
- services
- Submitting a Pull Request
- Exporter
- version_test.go
- prometheus_exporter
- solbroker
- exporter/auth_test.go
- newDispatchExporter
- image
- bruno
- handler.go
- AGENTS.md
- HashiCorp Vault setup sample
- AsyncFetcher
- tag.yml
- steps
- endpointOwnershipStatistics.go
- oauth_checker
- check_metric_scrape
- keycloak
- secrets
- OAuth Testing
- 🧩 Modular Endpoints
- binaries
- jobs
- outputs
- Configuration
- Chart.yaml
- ignored_matches
- Sample nginx + solace exporter
- exporter/auth.go
- Running
- healthcheck
- ulimits
- watch-nginx.sh
- prepare-broker.sh
- docker_solace-exporter-proxy/README.md
- metric_check.sh
- solace_semp_exporter

## God Nodes (most connected - your core abstractions)
1. `Semp` - 74 edges
2. `PrometheusMetric` - 67 edges
3. `with` - 33 edges
4. `semp1Escape()` - 33 edges
5. `fetchSemp1Pages()` - 29 edges
6. `Config` - 26 edges
7. `drain()` - 22 edges
8. `encodeMetricMulti()` - 19 edges
9. `Exporter` - 18 edges
10. `AsyncFetcher` - 17 edges

## Surprising Connections (you probably didn't know these)
- `4. Scrape Handlers & SEMP Access` --references--> `AsyncFetcher`  [INFERRED]
  AGENTS.md → internal/exporter/asyncFetcher.go
- `7. Project-Specific Patterns & Invariants` --references--> `AsyncFetcher`  [INFERRED]
  AGENTS.md → internal/exporter/asyncFetcher.go
- `5. Adding a Metric or Scrape Target` --references--> `DataSource`  [INFERRED]
  AGENTS.md → internal/exporter/dataSource.struct.go
- `4. Scrape Handlers & SEMP Access` --references--> `brokerKind`  [INFERRED]
  AGENTS.md → internal/exporter/scrapeTargets.go
- `Backends` --references--> `NewResolverFromConfig()`  [INFERRED]
  docs/CONFIG.md → internal/secret/resolver.go

## Import Cycles
- None detected.

## Communities (64 total, 8 thin omitted)

### Community 0 - "dispatch_golden_test.go"
Cohesion: 0.12
Nodes (17): parseCertTextCN(), TestParseCertTextCN(), mapItems(), queryEscape(), equalUnordered(), TestMapItems(), TestMapItemsErrorListsValidItemsInStableOrder(), TestQueryEscape() (+9 more)

### Community 1 - "golden_test.go"
Cohesion: 0.11
Nodes (21): 4. Scrape Handlers & SEMP Access, 7. Project-Specific Patterns & Invariants, encodeMetricBool(), encodeMetricMulti(), compareGolden(), renderMetrics(), runScenario(), runScenarioOn() (+13 more)

### Community 2 - "go_pkg_testing"
Cohesion: 0.08
Nodes (42): alarmReply(), TestDiskAndAlarmFailurePaths(), TestGetAlarmSemp1ReportsPresence(), TestGetDiskSemp1EmitsPerMountMetrics(), TestGetDiskSemp1NoDisksEmitsNothing(), TestGetDiskSemp1UnparsablePercentFallsBackToZero(), metricValuesByFQName(), newSempReplyingWith() (+34 more)

### Community 3 - "config.struct.go"
Cohesion: 0.12
Nodes (30): ExporterAuthConfig, oAuthTokenCache, clearSolaceEnv(), TestParseConfigBasicAuthFromEnv(), TestParseConfigEndpointsFromIni(), TestParseConfigMissingScrapeURIFails(), TestParseConfigOAuthFromEnv(), TestParseConfigPartialOAuthFails() (+22 more)

### Community 4 - "dev.sh"
Cohesion: 0.15
Nodes (32): c(), check_stamp(), expand(), finish(), go_test(), has_linux_docker(), host_arch(), host_os() (+24 more)

### Community 5 - "dev.ps1"
Cohesion: 0.14
Nodes (26): Add-LogText(), ConvertTo-Number(), Get-Log(), Get-Now(), Invoke-GoTest(), Invoke-Logged(), Invoke-Trivy(), Build-Image() (+18 more)

### Community 6 - "steps"
Cohesion: 0.06
Nodes (30): NO_COLOR, env, name, runs-on, steps, strategy, jobs, gates (+22 more)

### Community 7 - "semp1fixture.go"
Cohesion: 0.10
Nodes (10): TestSemp1FixturesAreUpToDate(), Generate(), identName(), replyFor(), TestGenerateFillsEveryFieldWithUniqueValuesAndRepeatsTheLastListElement(), xmlTag(), element, generator (+2 more)

### Community 8 - "testing.T"
Cohesion: 0.13
Nodes (29): TestEveryScrapeTargetIsCharacterized(), NewResolver(), restoreEnv(), saveAndClearEnv(), TestApplyJitter(), TestAuthenticateNeitherSet(), TestAuthenticateTokenEnv(), TestAuthenticateTokenFile() (+21 more)

### Community 9 - "with"
Cohesion: 0.07
Nodes (30): with, build-args, cache-from, cache-to, context, exit-code, fetch-depth, file (+22 more)

### Community 10 - "solace-semp-exporter/main.go"
Cohesion: 0.13
Nodes (17): newMockBroker(), TestConcurrentScrapesDoNotLeakCredentials(), TestParseDataSources(), scrapeUp(), TestDoHandleEndToEnd(), TestDoHandleExporterAuthProtectsEndpoint(), doHandle(), doHandleAsync() (+9 more)

### Community 11 - "semp1Request_test.go"
Cohesion: 0.16
Nodes (16): newFakeBroker(), firstCommand(), TestFetchSemp1DecodesReplyWithEmbeddedEnvelope(), TestFetchSemp1FailedResultIsTyped(), TestFetchSemp1PagesFollowsMoreCookie(), TestFetchSemp1PagesStopsOnFailingPageAndKeepsEarlierPages(), TestFetchSemp1ReturnContract(), testReplyXML() (+8 more)

### Community 12 - "updates"
Cohesion: 0.11
Nodes (18): update-types, prefix, patterns, update-types, actions-minor, docker-images, go-minor, dependency-name (+10 more)

### Community 13 - "exporter_proxy"
Cohesion: 0.12
Nodes (16): exporter_proxy, cpuMax, cpuMin, hostname, imageVersion, memoryMax, memoryMin, useCache (+8 more)

### Community 14 - "hashicorp_backend.go"
Cohesion: 0.24
Nodes (11): applyJitter(), authenticate(), hasVaultEnv(), lookupTokenRenewability(), maybeStartTokenRenewal(), newHashicorpBackend(), nextRenewalRetryDelay(), parseTokenRenewability() (+3 more)

### Community 15 - "scrapeFunc"
Cohesion: 0.25
Nodes (16): 5. Adding a Metric or Scrape Target, brokerKind, metricChan, scrapeFunc, scrapeTarget, targetRegistration, buildScrapeTargets(), byItem() (+8 more)

### Community 16 - "resolver.go"
Cohesion: 0.12
Nodes (12): Backends, 🛠 Custom Endpoint Aliases (INI Config), 💡 Examples, Per-request backend override, 🔐 Secret Management, IsRef(), parseCertTextTime(), TestParseCertTextTime() (+4 more)

### Community 17 - "spec"
Cohesion: 0.13
Nodes (14): apiVersion, kind, metadata, name, name, port, protocol, targetPort (+6 more)

### Community 18 - "context.Context"
Cohesion: 0.28
Nodes (4): countingBackend, hashicorpBackend, Resolver, stubBackend

### Community 19 - "env"
Cohesion: 0.14
Nodes (15): env, BUILD_TARGETS, DOCKERFILE, GH_TOKEN, LATEST, NO_COLOR, PLATFORMS, REF (+7 more)

### Community 20 - "Solace SEMP Exporter"
Cohesion: 0.14
Nodes (14): Build information, Building & Testing, Contributing, Endpoints & Scrape Modes, Features, Grafana dashboards, License, Metrics (+6 more)

### Community 21 - "Contributor Covenant Code of Conduct"
Cohesion: 0.15
Nodes (12): 1. Correction, 2. Warning, 3. Temporary Ban, 4. Permanent Ban, Attribution, Contributor Covenant Code of Conduct, Enforcement, Enforcement Guidelines (+4 more)

### Community 23 - "Config"
Cohesion: 0.28
Nodes (4): Config, TestIssuerPrefixedToken(), TestSetAuthHeaderBasic(), NewExporter()

### Community 24 - "services"
Cohesion: 0.15
Nodes (9): networks, solace_msg_net, services, external, oauth_check.sh script, TOKEN, REALM, prepare-keycloak.sh script (+1 more)

### Community 25 - "Submitting a Pull Request"
Cohesion: 0.17
Nodes (12): <a name="features"></a> **Do you have an ideas for a new feature or a change to an existing one?**, <a name="issue"></a> Did you find a issue?, <a name="questions"></a> Do you have questions about the source code?, <a name="submitting"></a> Did you write a patch that fixes a bug?, How to contribute, Step 1: Fork, Step 2: Branch, Step 3: Commit (+4 more)

### Community 26 - "Exporter"
Cohesion: 0.30
Nodes (5): DataSource, Exporter, collectAll(), scrapeClientMessageSpoolStats(), scrapeQueueStatsV2()

### Community 27 - "version_test.go"
Cohesion: 0.27
Nodes (8): NewCollector(), TestCollectorEmitsExactlyOneSeries(), TestCollectorExposesBuildInfo(), TestCollectorIsRegisterable(), TestFallbacksWhenNotInjected(), TestStringCarriesAllThreeStamps(), TestStringFallbacksWhenNotInjected(), withBuildInfo()

### Community 28 - "prometheus_exporter"
Cohesion: 0.17
Nodes (12): context, dockerfile, oauth_checker, condition, build, depends_on, entrypoint, hostname (+4 more)

### Community 29 - "solbroker"
Cohesion: 0.17
Nodes (12): keycloak, condition, solbroker, depends_on, env_file, hostname, image, networks (+4 more)

### Community 30 - "exporter/auth_test.go"
Cohesion: 0.29
Nodes (7): newOAuthConfig(), newOAuthTokenServer(), TestCloneIsolatesCredentials(), TestGetOAuthTokenIsCachedAcrossConcurrentRequests(), TestGetOAuthTokenNilCacheReturnsError(), TestOAuthTokenCacheIsSharedAcrossClones(), TestSetAuthHeaderOAuthReFetchesToken()

### Community 31 - "newDispatchExporter"
Cohesion: 0.22
Nodes (8): dispatchBroker, compareGolden(), newDispatchBroker(), newDispatchExporter(), runDispatch(), TestGoldenDispatch(), fakeBroker, mockBroker

### Community 32 - "image"
Cohesion: 0.18
Nodes (11): permissions, if, needs, outputs, permissions, runs-on, image, ref (+3 more)

### Community 33 - "bruno"
Cohesion: 0.18
Nodes (11): command, depends_on, hostname, image, networks, secrets, volumes, working_dir (+3 more)

### Community 34 - "handler.go"
Cohesion: 0.29
Nodes (4): NewHandler(), EndpointView, Handler, TemplateData

### Community 35 - "AGENTS.md"
Cohesion: 0.22
Nodes (8): 1. Technology Stack, 2. Project Structure, 3. Coding Standards & Conventions, 6. Testing, 8. Example, graphify, Related Projects, NewSemDesc()

### Community 36 - "HashiCorp Vault setup sample"
Cohesion: 0.22
Nodes (9): Config examples, Dynamic secrets, HashiCorp Vault setup sample, KV layout, Static secret caching, Token options, Token renewal, Vault env vars (+1 more)

### Community 37 - "AsyncFetcher"
Cohesion: 0.36
Nodes (5): AsyncFetcher, NewAsyncFetcher(), readMetrics(), TestDeprecateAllAndDeleteDeprecated(), TestNewAsyncFetcher()

### Community 38 - "tag.yml"
Cohesion: 0.22
Nodes (8): concurrency, cancel-in-progress, group, name, on, push, permissions, tags

### Community 39 - "steps"
Cohesion: 0.39
Nodes (9): steps, steps, steps, steps, id, if, name, run (+1 more)

### Community 40 - "endpointOwnershipStatistics.go"
Cohesion: 0.44
Nodes (5): main(), newHTTPClient(), postHTTP(), queueStats(), topicEndpointStats()

### Community 41 - "oauth_checker"
Cohesion: 0.22
Nodes (9): condition, bruno, command, depends_on, image, networks, volumes, working_dir (+1 more)

### Community 42 - "check_metric_scrape"
Cohesion: 0.22
Nodes (9): command, depends_on, image, networks, volumes, working_dir, prometheus_exporter, condition (+1 more)

### Community 43 - "keycloak"
Cohesion: 0.22
Nodes (9): command, environment, hostname, image, networks, ports, secrets, volumes (+1 more)

### Community 44 - "secrets"
Cohesion: 0.22
Nodes (9): file, file, file, secrets, keycloak_server.crt, keycloak_server.key, root_ca.crt, solace_server.pem (+1 more)

### Community 45 - "OAuth Testing"
Cohesion: 0.22
Nodes (9): Different export approach, docker compose, Keycloak, OAuth Testing, Reuse existing keycloak realm, Solace, Start Keycloak and create user using admin token, Testing Calls (+1 more)

### Community 46 - "🧩 Modular Endpoints"
Cohesion: 0.25
Nodes (8): Configuration Guide, Dynamic Configuration via URL Parameters or HTTP Headers, ⚠️ Metric Collisions, 🧩 Modular Endpoints, Parameter Syntax, SEMP v1 vs. SEMP v2 Endpoints, ⚙️ Settings, Supported Scrape Targets

### Community 47 - "binaries"
Cohesion: 0.25
Nodes (8): if, needs, runs-on, strategy, binaries, target, fail-fast, matrix

### Community 48 - "jobs"
Cohesion: 0.25
Nodes (8): needs, uses, jobs, gates, release, if, needs, runs-on

### Community 49 - "outputs"
Cohesion: 0.29
Nodes (7): plan, latest, ship_binaries, ship_image, ship_library, outputs, runs-on

### Community 50 - "Configuration"
Cohesion: 0.29
Nodes (7): Command-line flags, Configuration, Endpoint alias sections, OAuth 2.0 client credentials (broker auth), Protecting the exporter's own endpoints, Serving over TLS, The `[solace]` section

### Community 51 - "Chart.yaml"
Cohesion: 0.33
Nodes (5): apiVersion, appVersion, description, name, version

### Community 52 - "ignored_matches"
Cohesion: 0.33
Nodes (5): match, name, secret, ignored_matches, version

### Community 53 - "Sample nginx + solace exporter"
Cohesion: 0.40
Nodes (4): How to scrape those endpoints, Purpose, Sample nginx + solace exporter, Usage

### Community 55 - "Running"
Cohesion: 0.40
Nodes (5): Binary, Docker, Kubernetes, Prometheus scrape config, Running

### Community 56 - "healthcheck"
Cohesion: 0.60
Nodes (5): retries, start_period, test, healthcheck, healthcheck

### Community 57 - "ulimits"
Cohesion: 0.40
Nodes (5): hard, soft, ulimits, memlock, nofile

## Knowledge Gaps
- **6 isolated node(s):** `solace_semp_exporter`, `NO_COLOR`, `TOKEN`, `TOKEN`, `REALM` (+1 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 307 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **8 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `dev.sh script` connect `dev.sh` to `tag.yml`?**
  _High betweenness centrality (0.141) - this node is a cross-community bridge._
- **What connects `solace_semp_exporter`, `NO_COLOR`, `TOKEN` to the rest of the system?**
  _6 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `dispatch_golden_test.go` be split into smaller, more focused modules?**
  _Cohesion score 0.11542952460383653 - nodes in this community are weakly interconnected._
- **Why does `jobs` connect `jobs` to `image`, `outputs`, `tag.yml`, `binaries`?**
  _High betweenness centrality (0.132) - this node is a cross-community bridge._
- **Should `golden_test.go` be split into smaller, more focused modules?**
  _Cohesion score 0.10809996988858778 - nodes in this community are weakly interconnected._
- **Why does `7. Project-Specific Patterns & Invariants` connect `golden_test.go` to `dispatch_golden_test.go`, `AGENTS.md`, `AsyncFetcher`, `exporter/auth_test.go`?**
  _High betweenness centrality (0.093) - this node is a cross-community bridge._
- **Should `go_pkg_testing` be split into smaller, more focused modules?**
  _Cohesion score 0.08134920634920635 - nodes in this community are weakly interconnected._