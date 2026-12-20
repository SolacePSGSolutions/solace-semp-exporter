# Graph Report - solace-semp-exporter  (2026-12-20)

## Corpus Check
- 309 files · ~388,432 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 246 file(s) not represented in the graph (top: .golden 144, .xml 79, (none) 8)
- WARNING: 246 of 572 files seen (43%) have no supported extractor and are missing from this graph entirely. It may look complete while representing only part of the codebase.

## Summary
- 2791 nodes · 9585 edges · 190 communities (177 shown, 13 thin omitted)
- Extraction: 80% EXTRACTED · 20% INFERRED · 0% AMBIGUOUS · INFERRED: 1884 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `d44a48c4`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- dispatch_golden_test.go
- Semp
- go_pkg_testing
- Metrics
- dev.sh
- dev.ps1
- steps
- replyfixture_test.go
- resolver_test.go
- with
- Config
- brokerauth/helper_test.go
- updates
- exporter_proxy
- ReplyNode
- xnode
- encode.go
- spec
- net/http.RoundTripper
- env
- Solace SEMP Exporter
- Contributor Covenant Code of Conduct
- scrapeFunc
- catalog.Platform
- services
- Submitting a Pull Request
- catalogen.go
- catalog.go
- prometheus_exporter
- solbroker
- catalogen_test.go
- docs.go
- image
- bruno
- NewSecret
- transport_test.go
- HashiCorp Vault setup sample
- GrammarNode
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
- main
- Chart.yaml
- ignored_matches
- Sample nginx + solace exporter
- CATALOG.md
- semp1Escape
- healthcheck
- ulimits
- flatten_test.go
- watch-nginx.sh
- prepare-broker.sh
- docker_solace-exporter-proxy/README.md
- metric_check.sh
- solace_semp_exporter
- ValueType
- show clock
- show interface
- show redundancy
- resolve.go
- show bridge
- show client-profile
- show cluster
- show config-sync
- show cspf
- show log
- show message-spool
- show system
- show alarm
- show authentication
- show backup
- show cache-cluster
- show cache-instance
- stream_test.go
- show client-certificate-authority
- show client-username
- show compression
- show console
- show deferred-config
- Exporter
- show distributed-cache
- show dns
- show domain-certificate-authority
- show environment
- show hardware
- show hostname
- show ip
- show jndi
- show kafka
- show kerberos
- show ldap-profile
- show logging
- show memory
- show mqtt
- show oauth-profile
- show process
- show product-key
- show proxy
- show queue
- show queue-template
- show radius-profile
- show replay-log
- show replicated-topic
- show replication
- show router-name
- show routing
- show semp-session
- show sequenced-topic
- show service
- show session
- show smrp
- show snmp
- show ssl
- show stats
- show storage-element
- show syslog
- show telemetry
- testBroker
- show topic-endpoint-template
- show transaction
- show username
- show version
- semp/golden_test.go
- Request
- invalidf
- resolve_test.go
- slots.go
- pageReader
- transport.go
- config.struct.go
- BrokerClient
- testCollector
- version_test.go
- flatten.go
- catalogen/helper_test.go
- TestUptimeSeconds
- flatten/helper_test.go
- pageParser
- familySet
- Configuration
- overrides.go
- Output
- catalogen/metrics.go
- show standard-domain-certificate-authority
- Result
- catalogen/main_test.go
- gen
- semp1fixture.go
- Running
- .MapLegacy
- Store
- .Reason
- sync.Mutex
- node
- flatten/golden_test.go
- time.Duration
- AGENTS.md
- owner
- net/http.ResponseWriter
- failingWriter
- testing.T
- Load
- net/http.Request
- readFailure
- .runLine
- 4. Scrape Handlers & SEMP Access
- newRequest
- handler.go
- regression_test.go
- walk
- Error
- SEMP v1 show command catalog
- catalogen/request_test.go
- originOf
- show client
- show disk
- netTimeout
- failingBody
- TestValidateLabelValues

## God Nodes (most connected - your core abstractions)
1. `Semp` - 74 edges
2. `PrometheusMetric` - 67 edges
3. `GrammarNode` - 59 edges
4. `ReplyNode` - 58 edges
5. `newEnv()` - 56 edges
6. `newTestStore()` - 50 edges
7. `Catalog` - 38 edges
8. `syntheticReply()` - 37 edges
9. `wrap()` - 37 edges
10. `parseBody()` - 34 edges

## Surprising Connections (you probably didn't know these)
- `Request grammar (software)` --references--> `entry`  [INFERRED]
  docs/catalog/message-vpn.md → internal/catalog/catalogen/overrides.go
- `Request grammar (software and appliance)` --references--> `index`  [INFERRED]
  docs/catalog/client.md → internal/showcmd/resolve.go
- `catalog.json` --references--> `Load()`  [INFERRED]
  docs/CATALOG.md → internal/catalog/catalog.go
- `6. Testing` --references--> `TestNoSecretInLogsOrErrors()`  [INFERRED]
  AGENTS.md → internal/brokerauth/transport_test.go
- `4. Scrape Handlers & SEMP Access` --references--> `AsyncFetcher`  [INFERRED]
  AGENTS.md → internal/exporter/asyncFetcher.go

## Import Cycles
- 2-file cycle: `internal/catalog/catalogen/catalogen.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/catalogen.go`
- 2-file cycle: `internal/catalog/catalogen/catalogen_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/catalogen_test.go`
- 2-file cycle: `internal/catalog/catalogen/docs.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/docs.go`
- 2-file cycle: `internal/catalog/catalogen/docs_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/docs_test.go`
- 2-file cycle: `internal/catalog/catalogen/metrics.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/metrics.go`
- 2-file cycle: `internal/catalog/catalogen/metrics_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/metrics_test.go`
- 2-file cycle: `internal/catalog/catalogen/overrides.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/overrides.go`
- 2-file cycle: `internal/catalog/catalogen/overrides_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/overrides_test.go`
- 2-file cycle: `internal/catalog/catalogen/policy.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/policy.go`
- 2-file cycle: `internal/catalog/catalogen/policy_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/policy_test.go`
- 2-file cycle: `internal/catalog/catalogen/reply.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/reply.go`
- 2-file cycle: `internal/catalog/catalogen/reply_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/reply_test.go`
- 2-file cycle: `internal/catalog/catalogen/request.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/request.go`
- 2-file cycle: `internal/catalog/catalogen/request_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/request_test.go`
- 2-file cycle: `internal/catalog/catalogen/slots.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/slots.go`
- 2-file cycle: `internal/catalog/catalogen/slots_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/slots_test.go`
- 2-file cycle: `internal/catalog/catalogen/xsd.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/xsd.go`

## Communities (190 total, 13 thin omitted)

### Community 0 - "dispatch_golden_test.go"
Cohesion: 0.10
Nodes (10): mapItems(), equalUnordered(), TestMapItems(), TestMapItemsErrorListsValidItemsInStableOrder(), getSempV2FieldMapList(), getSempV2FieldsToSelect(), famInfo, sampleInfo (+2 more)

### Community 1 - "Semp"
Cohesion: 0.19
Nodes (4): encodeMetricMulti(), TestEncodeMetricMulti(), PrometheusMetric, Semp

### Community 2 - "go_pkg_testing"
Cohesion: 0.10
Nodes (34): alarmReply(), TestDiskAndAlarmFailurePaths(), TestGetAlarmSemp1ReportsPresence(), TestGetDiskSemp1EmitsPerMountMetrics(), TestGetDiskSemp1NoDisksEmitsNothing(), TestGetDiskSemp1UnparsablePercentFallsBackToZero(), metricValuesByFQName(), newSempReplyingWith() (+26 more)

### Community 3 - "Metrics"
Cohesion: 0.14
Nodes (3): mockCollector, familyCollector, collector

### Community 4 - "dev.sh"
Cohesion: 0.16
Nodes (30): c(), check_stamp(), expand(), finish(), go_test(), has_linux_docker(), host_arch(), host_os() (+22 more)

### Community 5 - "dev.ps1"
Cohesion: 0.14
Nodes (24): Add-LogText(), ConvertTo-Number(), Get-Log(), Get-Now(), Invoke-GoTest(), Invoke-Logged(), Invoke-Trivy(), Build-Image() (+16 more)

### Community 6 - "steps"
Cohesion: 0.06
Nodes (30): NO_COLOR, env, name, runs-on, steps, strategy, jobs, gates (+22 more)

### Community 7 - "replyfixture_test.go"
Cohesion: 0.14
Nodes (35): enumValues(), numberSpecFor(), Generate(), numberText(), fileName(), fits(), fitsNumber(), generateAll() (+27 more)

### Community 8 - "resolver_test.go"
Cohesion: 0.09
Nodes (38): applyJitter(), authenticate(), hasVaultEnv(), lookupTokenRenewability(), maybeStartTokenRenewal(), nextRenewalRetryDelay(), parseTokenRenewability(), startTokenRenewal() (+30 more)

### Community 9 - "with"
Cohesion: 0.07
Nodes (30): with, build-args, cache-from, cache-to, context, exit-code, fetch-depth, file (+22 more)

### Community 10 - "Config"
Cohesion: 0.11
Nodes (21): TestParseDataSources(), doHandle(), doHandleAsync(), logDataSource(), main(), parseDataSources(), AsyncFetcher, AuthType (+13 more)

### Community 11 - "brokerauth/helper_test.go"
Cohesion: 0.11
Nodes (10): 6. Testing, closeTracker, fakeBroker, seenRequest, TestSecretRedaction(), assertNoSecret(), loginErrorOf(), newFakeBroker() (+2 more)

### Community 12 - "updates"
Cohesion: 0.11
Nodes (18): update-types, prefix, patterns, update-types, actions-minor, docker-images, go-minor, dependency-name (+10 more)

### Community 13 - "exporter_proxy"
Cohesion: 0.12
Nodes (16): exporter_proxy, cpuMax, cpuMin, hostname, imageVersion, memoryMax, memoryMin, useCache (+8 more)

### Community 14 - "ReplyNode"
Cohesion: 0.27
Nodes (4): labelEntry, metricBuilder, walkCtx, matchPath()

### Community 15 - "xnode"
Cohesion: 0.22
Nodes (16): LeafKind, replySchema, requestSchema, schemaDoc, xnode, buildReply(), builtinKind(), childTags() (+8 more)

### Community 16 - "encode.go"
Cohesion: 0.10
Nodes (41): lineWriter, NodeKind, Schema, wireCatalog, wireCommand, wireCommandHeader, wireExcluded, wireGrammar (+33 more)

### Community 17 - "spec"
Cohesion: 0.13
Nodes (14): apiVersion, kind, metadata, name, name, port, protocol, targetPort (+6 more)

### Community 18 - "net/http.RoundTripper"
Cohesion: 0.11
Nodes (10): fakeBroker, asBrokerauth(), newBaseTransport(), normalizeBrokerURL(), TestNormalizeBrokerURL(), wrapWith(), Broker, BrokerRegistry (+2 more)

### Community 19 - "env"
Cohesion: 0.14
Nodes (15): env, BUILD_TARGETS, DOCKERFILE, GH_TOKEN, LATEST, NO_COLOR, PLATFORMS, REF (+7 more)

### Community 20 - "Solace SEMP Exporter"
Cohesion: 0.14
Nodes (14): Build information, Building & Testing, Contributing, Endpoints & Scrape Modes, Features, Grafana dashboards, License, Metrics (+6 more)

### Community 21 - "Contributor Covenant Code of Conduct"
Cohesion: 0.15
Nodes (12): 1. Correction, 2. Warning, 3. Temporary Ban, 4. Permanent Ban, Attribution, Contributor Covenant Code of Conduct, Enforcement, Enforcement Guidelines (+4 more)

### Community 22 - "scrapeFunc"
Cohesion: 0.22
Nodes (17): 5. Adding a Metric or Scrape Target, brokerKind, metricChan, scrapeFunc, scrapeTarget, targetRegistration, buildScrapeTargets(), byItem() (+9 more)

### Community 23 - "catalog.Platform"
Cohesion: 0.11
Nodes (20): Command, wireGrammarHeader, PlanCache, planKey, goldenRun, TestLookups(), goldenRuns(), allowSuggestion() (+12 more)

### Community 24 - "services"
Cohesion: 0.15
Nodes (9): networks, solace_msg_net, services, external, oauth_check.sh script, TOKEN, REALM, prepare-keycloak.sh script (+1 more)

### Community 25 - "Submitting a Pull Request"
Cohesion: 0.17
Nodes (12): <a name="features"></a> **Do you have an ideas for a new feature or a change to an existing one?**, <a name="issue"></a> Did you find a issue?, <a name="questions"></a> Do you have questions about the source code?, <a name="submitting"></a> Did you write a patch that fixes a bug?, How to contribute, Step 1: Fork, Step 2: Branch, Step 3: Commit (+4 more)

### Community 26 - "catalogen.go"
Cohesion: 0.19
Nodes (20): Options, platformInput, assemble(), build(), commandNames(), dedup(), extraDocs(), Generate() (+12 more)

### Community 27 - "catalog.go"
Cohesion: 0.15
Nodes (18): MetricKind, addUnitTokens(), cleanUnit(), isAnnotation(), isMetricChar(), perUnitWord(), PromName(), removeToken() (+10 more)

### Community 28 - "prometheus_exporter"
Cohesion: 0.17
Nodes (12): context, dockerfile, oauth_checker, condition, build, depends_on, entrypoint, hostname (+4 more)

### Community 29 - "solbroker"
Cohesion: 0.17
Nodes (12): keycloak, condition, solbroker, depends_on, env_file, hostname, image, networks (+4 more)

### Community 30 - "catalogen_test.go"
Cohesion: 0.18
Nodes (22): metricRow, buildFixture(), grammarOutline(), metricRows(), TestBuildFailures(), TestBuildGrammarAndPolicy(), TestBuildInfoNameOverride(), TestBuildJoinsErrors() (+14 more)

### Community 31 - "docs.go"
Cohesion: 0.16
Nodes (23): Catalog, cell(), constraints(), dedupSorted(), distinctMetrics(), intText(), keywordSummary(), occursText() (+15 more)

### Community 32 - "image"
Cohesion: 0.18
Nodes (11): permissions, if, needs, outputs, permissions, runs-on, image, ref (+3 more)

### Community 33 - "bruno"
Cohesion: 0.18
Nodes (11): command, depends_on, hostname, image, networks, secrets, volumes, working_dir (+3 more)

### Community 34 - "NewSecret"
Cohesion: 0.07
Nodes (20): Credentials, failingSource, FieldError, fixedSource, Login, Secret, TokenFile, TokenSource (+12 more)

### Community 35 - "transport_test.go"
Cohesion: 0.19
Nodes (37): basicHeader(), basicLogin(), cookieOf(), mustScrape(), newTestStore(), scrape(), wrap(), TestEvictionByIdleTime() (+29 more)

### Community 36 - "HashiCorp Vault setup sample"
Cohesion: 0.14
Nodes (14): Backends, Config examples, 🛠 Custom Endpoint Aliases (INI Config), Dynamic secrets, 💡 Examples, HashiCorp Vault setup sample, KV layout, Per-request backend override (+6 more)

### Community 37 - "GrammarNode"
Cohesion: 0.30
Nodes (10): Excluded, matchSegments(), applyPolicy(), atLeast(), globMatch(), policyRank(), propagatePolicy(), requiredPolicy() (+2 more)

### Community 38 - "tag.yml"
Cohesion: 0.22
Nodes (8): concurrency, cancel-in-progress, group, name, on, push, permissions, tags

### Community 39 - "steps"
Cohesion: 0.39
Nodes (9): steps, steps, steps, steps, id, if, name, run (+1 more)

### Community 40 - "endpointOwnershipStatistics.go"
Cohesion: 0.40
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
Cohesion: 0.20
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

### Community 50 - "main"
Cohesion: 0.43
Nodes (7): ExporterAuthConfig, basicAuth(), newTestHandler(), TestWrapWithAuthBasicAuthFailure(), TestWrapWithAuthBasicAuthSuccess(), TestWrapWithAuthNoAuthRequired(), WrapWithAuth()

### Community 51 - "Chart.yaml"
Cohesion: 0.33
Nodes (5): apiVersion, appVersion, description, name, version

### Community 52 - "ignored_matches"
Cohesion: 0.33
Nodes (5): match, name, secret, ignored_matches, version

### Community 53 - "Sample nginx + solace exporter"
Cohesion: 0.40
Nodes (4): How to scrape those endpoints, Purpose, Sample nginx + solace exporter, Usage

### Community 54 - "CATALOG.md"
Cohesion: 0.15
Nodes (9): Metrics (software and appliance), Request grammar (software and appliance), show acl-profile, Metrics (software and appliance), Request grammar (software and appliance), show topic-endpoint, Metrics (software and appliance), Request grammar (software and appliance) (+1 more)

### Community 55 - "semp1Escape"
Cohesion: 0.13
Nodes (9): encodeMetricBool(), TestEncodeMetricBool(), parseCertTextCN(), TestParseCertTextCN(), semp1Escape(), TestSemp1EscapeKeepsWellFormedFiltersUnchanged(), fetchSemp1Pages(), TestWithLegacyResultErrorTextOnlyRewritesFailedResults() (+1 more)

### Community 56 - "healthcheck"
Cohesion: 0.60
Nodes (5): retries, start_period, test, healthcheck, healthcheck

### Community 57 - "ulimits"
Cohesion: 0.40
Nodes (5): hard, soft, ulimits, memlock, nofile

### Community 58 - "flatten_test.go"
Cohesion: 0.21
Nodes (18): collector, Sample, TestPageAcrossPages(), TestPageErrorCauses(), TestPageFailedResult(), TestPageFragmentedText(), TestPageMoreCookieForms(), TestPageRejections() (+10 more)

### Community 64 - "ValueType"
Cohesion: 0.25
Nodes (7): bigText(), bound(), checkInteger(), checkValue(), integerRange(), TestCheckValue(), TestCheckValueBases()

### Community 65 - "show clock"
Cohesion: 0.33
Nodes (5): Metrics (appliance), Metrics (software), Request grammar (appliance), Request grammar (software), show clock

### Community 66 - "show interface"
Cohesion: 0.33
Nodes (5): Metrics (appliance), Metrics (software), Request grammar (appliance), Request grammar (software), show interface

### Community 67 - "show redundancy"
Cohesion: 0.33
Nodes (5): Metrics (appliance), Metrics (software), Request grammar (appliance), Request grammar (software), show redundancy

### Community 68 - "resolve.go"
Cohesion: 0.12
Nodes (24): commandDocs(), buildItems(), checkValues(), combine(), editDistance(), indexGrammar(), introducedParam(), isPagingSequence() (+16 more)

### Community 69 - "show bridge"
Cohesion: 0.40
Nodes (4): Metrics (appliance), Metrics (software), Request grammar (software and appliance), show bridge

### Community 70 - "show client-profile"
Cohesion: 0.40
Nodes (4): Metrics (appliance), Metrics (software), Request grammar (software and appliance), show client-profile

### Community 71 - "show cluster"
Cohesion: 0.40
Nodes (4): Metrics (appliance), Metrics (software), Request grammar (software and appliance), show cluster

### Community 72 - "show config-sync"
Cohesion: 0.40
Nodes (4): Metrics (appliance), Metrics (software), Request grammar (software and appliance), show config-sync

### Community 73 - "show cspf"
Cohesion: 0.40
Nodes (4): Metrics (appliance), Metrics (software), Request grammar (software and appliance), show cspf

### Community 74 - "show log"
Cohesion: 0.40
Nodes (4): Metrics (software and appliance), Request grammar (appliance), Request grammar (software), show log

### Community 75 - "show message-spool"
Cohesion: 0.40
Nodes (4): Metrics (appliance), Metrics (software), Request grammar (software and appliance), show message-spool

### Community 76 - "show system"
Cohesion: 0.40
Nodes (4): Metrics (software and appliance), Request grammar (appliance), Request grammar (software), show system

### Community 77 - "show alarm"
Cohesion: 0.50
Nodes (3): Metrics (appliance), Request grammar (appliance), show alarm

### Community 78 - "show authentication"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show authentication

### Community 79 - "show backup"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show backup

### Community 80 - "show cache-cluster"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show cache-cluster

### Community 81 - "show cache-instance"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show cache-instance

### Community 82 - "stream_test.go"
Cohesion: 0.10
Nodes (77): NameSet, capturedReply(), TestFamiliesAreCachedPerCommandAndPlatform(), TestNewNeedsItsDependencies(), accept(), aliasLine(), byCommand(), capturedReply() (+69 more)

### Community 83 - "show client-certificate-authority"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show client-certificate-authority

### Community 84 - "show client-username"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show client-username

### Community 85 - "show compression"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show compression

### Community 86 - "show console"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show console

### Community 87 - "show deferred-config"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show deferred-config

### Community 88 - "Exporter"
Cohesion: 0.24
Nodes (7): Exporter, collectAll(), compareGolden(), newDispatchExporter(), runDispatch(), TestGoldenDispatch(), scrapeQueueStatsV2()

### Community 89 - "show distributed-cache"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show distributed-cache

### Community 90 - "show dns"
Cohesion: 0.50
Nodes (3): Metrics (appliance), Request grammar (appliance), show dns

### Community 91 - "show domain-certificate-authority"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show domain-certificate-authority

### Community 92 - "show environment"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show environment

### Community 93 - "show hardware"
Cohesion: 0.50
Nodes (3): Metrics (appliance), Request grammar (appliance), show hardware

### Community 94 - "show hostname"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show hostname

### Community 95 - "show ip"
Cohesion: 0.50
Nodes (3): Metrics (appliance), Request grammar (appliance), show ip

### Community 96 - "show jndi"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show jndi

### Community 97 - "show kafka"
Cohesion: 0.50
Nodes (3): Metrics (software), Request grammar (software), show kafka

### Community 98 - "show kerberos"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show kerberos

### Community 99 - "show ldap-profile"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show ldap-profile

### Community 100 - "show logging"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show logging

### Community 101 - "show memory"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show memory

### Community 102 - "show mqtt"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show mqtt

### Community 103 - "show oauth-profile"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show oauth-profile

### Community 104 - "show process"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show process

### Community 105 - "show product-key"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show product-key

### Community 106 - "show proxy"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show proxy

### Community 107 - "show queue"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show queue

### Community 108 - "show queue-template"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show queue-template

### Community 109 - "show radius-profile"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show radius-profile

### Community 110 - "show replay-log"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show replay-log

### Community 111 - "show replicated-topic"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show replicated-topic

### Community 112 - "show replication"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show replication

### Community 113 - "show router-name"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show router-name

### Community 114 - "show routing"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show routing

### Community 115 - "show semp-session"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show semp-session

### Community 116 - "show sequenced-topic"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show sequenced-topic

### Community 117 - "show service"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show service

### Community 118 - "show session"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show session

### Community 119 - "show smrp"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show smrp

### Community 120 - "show snmp"
Cohesion: 0.50
Nodes (3): Metrics (appliance), Request grammar (appliance), show snmp

### Community 121 - "show ssl"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show ssl

### Community 122 - "show stats"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show stats

### Community 123 - "show storage-element"
Cohesion: 0.50
Nodes (3): Metrics (software), Request grammar (software), show storage-element

### Community 124 - "show syslog"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show syslog

### Community 125 - "show telemetry"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show telemetry

### Community 126 - "testBroker"
Cohesion: 0.15
Nodes (27): NewBrokerRegistry(), TestConnectionLimit(), TestPostAcceptsEvery2xxAsAReply(), TestPostErrors(), TestPostRequestAsSent(), TestPostTimeouts(), TestPostTransportErrors(), TestRegistryClientWrap() (+19 more)

### Community 127 - "show topic-endpoint-template"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show topic-endpoint-template

### Community 128 - "show transaction"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show transaction

### Community 129 - "show username"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show username

### Community 130 - "show version"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show version

### Community 131 - "semp/golden_test.go"
Cohesion: 0.19
Nodes (20): compareGolden(), newFakeBroker(), renderMetrics(), runScenario(), runScenarioOn(), semp2QueueReply(), TestGoldenMetricDescriptions(), TestGoldenSemp1Getters() (+12 more)

### Community 132 - "Request"
Cohesion: 0.09
Nodes (15): checkCookieShape(), keywordText(), scopeElements(), writeCookie(), escapeValue(), writeParts(), canonical(), TestTokenWriter() (+7 more)

### Community 133 - "invalidf"
Cohesion: 0.12
Nodes (24): parseAlias(), splitPlaceholders(), invalidf(), Classify(), TestClassify(), checkName(), checkText(), isXMLChar() (+16 more)

### Community 134 - "resolve_test.go"
Cohesion: 0.08
Nodes (37): NewAliasTable(), TestAliasExpandErrors(), TestAliasTable(), TestNewAliasTableErrors(), NewAllowList(), TestNewAllowList(), TestNewAllowListErrors(), seq50() (+29 more)

### Community 135 - "slots.go"
Cohesion: 0.16
Nodes (30): GrammarNode, grammarParam, TestPropagatePolicy(), acceptsValue(), applyWildcards(), checkWildcard(), grammarParams(), paramPath() (+22 more)

### Community 136 - "pageReader"
Cohesion: 0.20
Nodes (6): pageReader, newPageParser(), newPageReader(), readErr(), xmlChar(), TestPageReader()

### Community 137 - "transport.go"
Cohesion: 0.30
Nodes (9): basicMethod, bearerMethod, bodySource, method, sessionMethod, transport, acceptedStatus(), discard() (+1 more)

### Community 138 - "config.struct.go"
Cohesion: 0.15
Nodes (23): oAuthTokenCache, clearSolaceEnv(), TestParseConfigBasicAuthFromEnv(), TestParseConfigEndpointsFromIni(), TestParseConfigMissingScrapeURIFails(), TestParseConfigOAuthFromEnv(), TestParseConfigPartialOAuthFails(), iniKeyValue() (+15 more)

### Community 139 - "BrokerClient"
Cohesion: 0.11
Nodes (16): TestLatchStopsTheRequestsOfTheScrape(), isTimeout(), newBrokerError(), redirectTarget(), requestFailed(), statusError(), statusReason(), statusSummary() (+8 more)

### Community 140 - "testCollector"
Cohesion: 0.20
Nodes (34): New(), TestACommandThatPanicsFailsAlone(), TestADeliverThatPanicsLeavesTheOthers(), TestAtMostThreeInFlight(), TestBodyCutShortDoesNotStopTheScrape(), TestBrokerLevelFailureStopsTheScrape(), TestContextAlreadyDone(), TestContextEndsTheScrape() (+26 more)

### Community 141 - "version_test.go"
Cohesion: 0.20
Nodes (12): gatherCounter(), statsOf(), NewMetrics(), TestMetricsCounters(), NewCollector(), TestCollectorEmitsExactlyOneSeries(), TestCollectorExposesBuildInfo(), TestCollectorIsRegisterable() (+4 more)

### Community 142 - "flatten.go"
Cohesion: 0.14
Nodes (13): Options, replyError, Run, seriesEntry, seriesKey, Skip, SkipKind, Compile() (+5 more)

### Community 143 - "catalogen/helper_test.go"
Cohesion: 0.42
Nodes (8): parseReply(), replyXSD(), TestRowNamedByItsVPN(), lookupAny(), TestBuildReplyBranches(), TestBuildReplyErrors(), TestBuildReplyKinds(), TestBuildReplyStructureErrors()

### Community 144 - "TestUptimeSeconds"
Cohesion: 0.24
Nodes (7): uptime, decimalLiteral(), parseNumber(), TestParseNumber(), TestUptimeSeconds(), uptimePart(), uptimePartNames()

### Community 145 - "flatten/helper_test.go"
Cohesion: 0.35
Nodes (9): failingReader, TestNewAndCompileErrors(), fixtureCommandOf(), fixtureTree(), fxElem(), fxLabel(), fxLeaf(), fxMetric() (+1 more)

### Community 146 - "pageParser"
Cohesion: 0.13
Nodes (12): frame, kind, longValue, Page, pageParser, sibling, quote(), cut() (+4 more)

### Community 147 - "familySet"
Cohesion: 0.23
Nodes (7): newFamilySet(), TestFamilySet(), addOutcome, family, familySet, seriesValue, streamState

### Community 148 - "Configuration"
Cohesion: 0.29
Nodes (7): Command-line flags, Configuration, Endpoint alias sections, OAuth 2.0 client credentials (broker auth), Protecting the exporter's own endpoints, Serving over TLS, The `[solace]` section

### Community 149 - "overrides.go"
Cohesion: 0.13
Nodes (24): constEntry, entry, overrides, pathEntry, policyEntry, stateEntry, valueEntry, wildcardEntry (+16 more)

### Community 150 - "Output"
Cohesion: 0.21
Nodes (9): Line, Options, newStreamState(), descKey, LegacyMapper, Options, Output, producesKey (+1 more)

### Community 151 - "catalogen/metrics.go"
Cohesion: 0.13
Nodes (25): recorded, unitSuffix, endsInInfo(), heuristicKey(), inferUnit(), isMetricKind(), isPlural(), labelSafe() (+17 more)

### Community 152 - "show standard-domain-certificate-authority"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show standard-domain-certificate-authority

### Community 154 - "Result"
Cohesion: 0.16
Nodes (6): Result, TestLegacyErrorFallbacks(), legacyError(), statusSamples(), upSample(), SnapshotCollector

### Community 155 - "catalogen/main_test.go"
Cohesion: 0.16
Nodes (13): TestTranslatePattern(), TestTranslatePatternErrors(), translateEscape(), translateOne(), translatePattern(), loadSchema(), newSchemaDoc(), TestNewSchemaDocErrors() (+5 more)

### Community 156 - "gen"
Cohesion: 0.32
Nodes (6): ReplyNode, booleanForms(), generateReply(), ownLabel(), plainText(), gen

### Community 157 - "semp1fixture.go"
Cohesion: 0.11
Nodes (10): TestSemp1FixturesAreUpToDate(), Generate(), identName(), replyFor(), TestGenerateFillsEveryFieldWithUniqueValuesAndRepeatsTheLastListElement(), xmlTag(), element, generator (+2 more)

### Community 158 - "Running"
Cohesion: 0.40
Nodes (5): Binary, Docker, Kubernetes, Prometheus scrape config, Running

### Community 159 - ".MapLegacy"
Cohesion: 0.18
Nodes (6): TestNoLegacyIsEmpty(), newSample(), fakeLegacy, NoLegacy, panickingFamilies, Sample

### Community 160 - "Store"
Cohesion: 0.11
Nodes (7): entry, flight, loginResult, Options, Store, NewStore(), TestNewStoreRefusesNegativeBounds()

### Community 161 - ".Reason"
Cohesion: 0.10
Nodes (7): reasoned, RejectedError, Error, TestRejectedErrorText(), NotSentError, reasoner, reasonErr

### Community 162 - "sync.Mutex"
Cohesion: 0.07
Nodes (23): fakeClock, invalidator, lockedBuffer, OAuth2Config, OAuth2Source, tokenEndpoint, syncBuffer, dispatchBroker (+15 more)

### Community 163 - "node"
Cohesion: 0.30
Nodes (7): Label, LabelRole, compiler, labelDef, node, target, textLeaf()

### Community 164 - "flatten/golden_test.go"
Cohesion: 0.23
Nodes (13): goldenResult, goldenSource, FuzzPage(), BenchmarkPage(), checkSynthetic(), compareGolden(), flattenGolden(), goldenSources() (+5 more)

### Community 165 - "time.Duration"
Cohesion: 0.15
Nodes (10): firstNonEmpty(), resolveRequestConfig(), TestFirstNonEmpty(), TestCloneIsolatesCredentials(), scrapeDeadline(), newHashicorpBackend(), Backend, countingBackend (+2 more)

### Community 166 - "AGENTS.md"
Cohesion: 0.12
Nodes (12): 1. Technology Stack, 2. Project Structure, 3. Coding Standards & Conventions, 7. Project-Specific Patterns & Invariants, 8. Example, graphify, Related Projects, requestText() (+4 more)

### Community 167 - "owner"
Cohesion: 0.33
Nodes (6): owner, Metrics (appliance), Metrics (software), Request grammar (appliance), Request grammar (software), show message-vpn

### Community 168 - "net/http.ResponseWriter"
Cohesion: 0.20
Nodes (7): blackHole(), byCommand(), gatherCrossDup(), newBroker(), env, fakeBroker, gate

### Community 170 - "testing.T"
Cohesion: 0.06
Nodes (44): newMockBroker(), TestConcurrentScrapesDoNotLeakCredentials(), scrapeUp(), TestDoHandleEndToEnd(), TestDoHandleExporterAuthProtectsEndpoint(), TestResolveRequestConfig(), newTestResolver(), TestErrorTexts() (+36 more)

### Community 171 - "Load"
Cohesion: 0.19
Nodes (13): Load(), loadCatalog(), loadShared(), resolve(), NewPlanCache(), TestPlanCache(), TestPlanCacheConcurrentUse(), TestPlanCacheDoesNotCacheACompileFailure() (+5 more)

### Community 172 - "net/http.Request"
Cohesion: 0.13
Nodes (10): authRT, loginRT, reply(), withoutCredentials(), silent(), authRT, loginRT, checkGetBody (+2 more)

### Community 174 - ".runLine"
Cohesion: 0.23
Nodes (6): Collector, Metrics, notSentResult(), reasonOf(), runAllCtx(), add()

### Community 175 - "4. Scrape Handlers & SEMP Access"
Cohesion: 0.18
Nodes (8): 4. Scrape Handlers & SEMP Access, queryEscape(), TestQueryEscape(), semp1Reply, testReply, ExecuteResult, MoreCookie, Reply

### Community 177 - "newRequest"
Cohesion: 0.30
Nodes (12): roundTripFunc, newRequest(), mustLead(), TestCookieOfNon2xxIsNotFollowed(), TestLoginWithoutA2xxIsNotAccepted(), TestOtherOriginLosesCallerCredentials(), TestPanickingLoginEndsItsFlight(), TestStoredSessionRefusedTwice() (+4 more)

### Community 178 - "handler.go"
Cohesion: 0.29
Nodes (4): NewHandler(), EndpointView, Handler, TemplateData

### Community 179 - "regression_test.go"
Cohesion: 0.44
Nodes (8): differsOnlyBy(), goldenRPC(), readAliasGolden(), readAliasINI(), readLines(), TestLegacyAliasRegression(), aliasException, aliasGolden

### Community 180 - "walk"
Cohesion: 0.29
Nodes (8): inCatalog(), load(), replyPaths(), TestCatalogCoversCapturedReplies(), TestCatalogPins(), TestCatalogPolicyPropagation(), walk(), freeze()

### Community 182 - "SEMP v1 show command catalog"
Cohesion: 0.33
Nodes (6): catalog.json, Commands, How the catalog is derived, Left out: no reply schema, SEMP v1 show command catalog, Unit inference

### Community 183 - "catalogen/request_test.go"
Cohesion: 0.53
Nodes (5): parseRequest(), requestXSD(), TestBuildRequest(), TestBuildRequestErrors(), TestBuildRequestStructureErrors()

### Community 184 - "originOf"
Cohesion: 0.40
Nodes (4): brokerScope(), originOf(), TestBrokerScope(), TestOriginOf()

### Community 185 - "show client"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show client

### Community 186 - "show disk"
Cohesion: 0.50
Nodes (3): Metrics (appliance), Request grammar (appliance), show disk

## Knowledge Gaps
- **6 isolated node(s):** `TOKEN`, `REALM`, `TOKEN`, `NO_COLOR`, `TOKEN` (+1 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 557 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **13 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `SEMP v1 show command catalog` connect `SEMP v1 show command catalog` to `CATALOG.md`?**
  _High betweenness centrality (0.137) - this node is a cross-community bridge._
- **What connects `TOKEN`, `REALM`, `TOKEN` to the rest of the system?**
  _6 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `dispatch_golden_test.go` be split into smaller, more focused modules?**
  _Cohesion score 0.09652246012778617 - nodes in this community are weakly interconnected._
- **Why does `6. Testing` connect `brokerauth/helper_test.go` to `transport_test.go`, `flatten/golden_test.go`, `AGENTS.md`, `walk`, `catalogen.go`?**
  _High betweenness centrality (0.090) - this node is a cross-community bridge._
- **Should `go_pkg_testing` be split into smaller, more focused modules?**
  _Cohesion score 0.10420168067226891 - nodes in this community are weakly interconnected._
- **Why does `Load()` connect `Load` to `resolve_test.go`, `replyfixture_test.go`, `testing.T`, `encode.go`, `stream_test.go`, `walk`, `SEMP v1 show command catalog`, `catalog.go`, `testBroker`, `docs.go`?**
  _High betweenness centrality (0.081) - this node is a cross-community bridge._
- **Should `Metrics` be split into smaller, more focused modules?**
  _Cohesion score 0.1368421052631579 - nodes in this community are weakly interconnected._