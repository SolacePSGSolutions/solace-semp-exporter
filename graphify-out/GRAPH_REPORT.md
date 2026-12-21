# Graph Report - solace-semp-exporter  (2026-12-21)

## Corpus Check
- 318 files · ~412,043 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 246 file(s) not represented in the graph (top: .golden 144, .xml 79, (none) 8)
- WARNING: 246 of 583 files seen (42%) have no supported extractor and are missing from this graph entirely. It may look complete while representing only part of the codebase.

## Summary
- 2946 nodes · 10328 edges · 188 communities (174 shown, 14 thin omitted)
- Extraction: 81% EXTRACTED · 19% INFERRED · 0% AMBIGUOUS · INFERRED: 1981 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `cbcb3135`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- dispatch_golden_test.go
- Semp
- testing.T
- Metrics
- dev.sh
- dev.ps1
- steps
- replyfixture_test.go
- resolver_test.go
- with
- AsyncFetcher
- brokerauth/helper_test.go
- updates
- exporter_proxy
- ReplyNode
- catalogen.go
- encode.go
- spec
- net/http.RoundTripper
- env
- Solace SEMP Exporter
- Contributor Covenant Code of Conduct
- scrapeFunc
- Catalog
- services
- Submitting a Pull Request
- draft_test.go
- catalog.go
- prometheus_exporter
- solbroker
- catalogen_test.go
- match_test.go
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
- .draftTarget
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
- Config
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
- probeTarget
- catalogen/metrics.go
- target
- Output
- .start
- gen
- semp1fixture.go
- targetDraft
- .MapLegacy
- Store
- .Reason
- sync.Mutex
- node
- Platform
- doHandle
- AGENTS.md
- match_unit_test.go
- gate
- Metrics
- parseDataSources
- run
- net/http.Request
- readFailure
- Result
- 4. Scrape Handlers & SEMP Access
- time.Duration
- handler.go
- newDraftEnv
- show topic-endpoint
- Error
- show web-manager
- show client
- show disk
- netTimeout
- failingBody

## God Nodes (most connected - your core abstractions)
1. `Semp` - 85 edges
2. `ReplyNode` - 60 edges
3. `GrammarNode` - 59 edges
4. `newEnv()` - 56 edges
5. `newTestStore()` - 50 edges
6. `Platform` - 48 edges
7. `Catalog` - 42 edges
8. `wrap()` - 37 edges
9. `syntheticReply()` - 37 edges
10. `parseBody()` - 34 edges

## Surprising Connections (you probably didn't know these)
- `Request grammar (software and appliance)` --references--> `index`  [INFERRED]
  docs/catalog/client.md → internal/showcmd/resolve.go
- `catalog.json` --references--> `Load()`  [INFERRED]
  docs/CATALOG.md → internal/catalog/catalog.go
- `How the catalog is derived` --references--> `PromName()`  [INFERRED]
  docs/CATALOG.md → internal/catalog/catalog.go
- `Metrics (appliance)` --references--> `owner`  [INFERRED]
  docs/catalog/message-vpn.md → internal/catalog/catalogen/metrics.go
- `Metrics (software)` --references--> `owner`  [INFERRED]
  docs/catalog/message-vpn.md → internal/catalog/catalogen/metrics.go

## Import Cycles
- 2-file cycle: `internal/catalog/catalogen/catalogen.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/catalogen.go`
- 2-file cycle: `internal/catalog/catalogen/catalogen_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/catalogen_test.go`
- 2-file cycle: `internal/catalog/catalogen/docs.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/docs.go`
- 2-file cycle: `internal/catalog/catalogen/docs_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/docs_test.go`
- 2-file cycle: `internal/catalog/catalogen/metrics.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/metrics.go`
- 2-file cycle: `internal/catalog/catalogen/overrides.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/overrides.go`
- 2-file cycle: `internal/catalog/catalogen/overrides_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/overrides_test.go`
- 2-file cycle: `internal/catalog/catalogen/policy.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/policy.go`
- 2-file cycle: `internal/catalog/catalogen/policy_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/policy_test.go`
- 2-file cycle: `internal/catalog/catalogen/reply.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/reply.go`
- 2-file cycle: `internal/catalog/catalogen/reply_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/reply_test.go`
- 2-file cycle: `internal/catalog/catalogen/slots.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/slots.go`
- 2-file cycle: `internal/catalog/catalogen/slots_test.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/slots_test.go`
- 2-file cycle: `internal/catalog/catalogen/xsd.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/xsd.go`

## Communities (188 total, 14 thin omitted)

### Community 0 - "dispatch_golden_test.go"
Cohesion: 0.11
Nodes (9): mapItems(), equalUnordered(), TestMapItems(), TestMapItemsErrorListsValidItemsInStableOrder(), getSempV2FieldMapList(), getSempV2FieldsToSelect(), Descriptions, unexpectedResultError (+1 more)

### Community 1 - "Semp"
Cohesion: 0.16
Nodes (7): encodeMetricBool(), TestEncodeMetricBool(), encodeMetricMulti(), TestEncodeMetricMulti(), TestValidateLabelValues(), validateLabelValues(), Semp

### Community 2 - "testing.T"
Cohesion: 0.06
Nodes (69): TestErrorTexts(), TestNewTokenFileRefuses(), writeFile(), TestBrokerScope(), TestOriginOf(), TestMatchPath(), TestReasonOf(), TestReasonsMatchTheContract() (+61 more)

### Community 3 - "Metrics"
Cohesion: 0.12
Nodes (4): mockCollector, constCollector, familyCollector, collector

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
Nodes (34): enumValues(), numberSpecFor(), Generate(), plainText(), fileName(), fits(), fitsNumber(), generateAll() (+26 more)

### Community 8 - "resolver_test.go"
Cohesion: 0.09
Nodes (41): Backends, applyJitter(), authenticate(), hasVaultEnv(), lookupTokenRenewability(), maybeStartTokenRenewal(), newHashicorpBackend(), nextRenewalRetryDelay() (+33 more)

### Community 9 - "with"
Cohesion: 0.07
Nodes (30): with, build-args, cache-from, cache-to, context, exit-code, fetch-depth, file (+22 more)

### Community 10 - "AsyncFetcher"
Cohesion: 0.15
Nodes (16): doHandleAsync(), logDataSource(), main(), AsyncFetcher, ExporterAuthConfig, NewAsyncFetcher(), readMetrics(), TestDeprecateAllAndDeleteDeprecated() (+8 more)

### Community 11 - "brokerauth/helper_test.go"
Cohesion: 0.14
Nodes (9): 6. Testing, fakeBroker, seenRequest, TestSecretRedaction(), assertNoSecret(), loginErrorOf(), newFakeBroker(), testSecrets() (+1 more)

### Community 12 - "updates"
Cohesion: 0.11
Nodes (18): update-types, prefix, patterns, update-types, actions-minor, docker-images, go-minor, dependency-name (+10 more)

### Community 13 - "exporter_proxy"
Cohesion: 0.12
Nodes (16): exporter_proxy, cpuMax, cpuMin, hostname, imageVersion, memoryMax, memoryMin, useCache (+8 more)

### Community 14 - "ReplyNode"
Cohesion: 0.23
Nodes (7): ReplyNode, labelEntry, metricBuilder, walkCtx, lookup(), matchPath(), collectMetrics()

### Community 15 - "catalogen.go"
Cohesion: 0.06
Nodes (63): LeafKind, Options, platformInput, replySchema, requestSchema, schemaDoc, xnode, assemble() (+55 more)

### Community 16 - "encode.go"
Cohesion: 0.10
Nodes (41): lineWriter, NodeKind, Schema, wireCatalog, wireCommand, wireCommandHeader, wireExcluded, wireGrammar (+33 more)

### Community 17 - "spec"
Cohesion: 0.13
Nodes (14): apiVersion, kind, metadata, name, name, port, protocol, targetPort (+6 more)

### Community 18 - "net/http.RoundTripper"
Cohesion: 0.18
Nodes (7): newBaseTransport(), normalizeBrokerURL(), TestNormalizeBrokerURL(), wrapWith(), Broker, BrokerRegistry, ClientOptions

### Community 19 - "env"
Cohesion: 0.14
Nodes (15): env, BUILD_TARGETS, DOCKERFILE, GH_TOKEN, LATEST, NO_COLOR, PLATFORMS, REF (+7 more)

### Community 20 - "Solace SEMP Exporter"
Cohesion: 0.11
Nodes (19): Binary, Build information, Building & Testing, Contributing, Docker, Endpoints & Scrape Modes, Features, Grafana dashboards (+11 more)

### Community 21 - "Contributor Covenant Code of Conduct"
Cohesion: 0.15
Nodes (12): 1. Correction, 2. Warning, 3. Temporary Ban, 4. Permanent Ban, Attribution, Contributor Covenant Code of Conduct, Enforcement, Enforcement Guidelines (+4 more)

### Community 22 - "scrapeFunc"
Cohesion: 0.25
Nodes (15): 5. Adding a Metric or Scrape Target, brokerKind, metricChan, scrapeFunc, scrapeTarget, targetRegistration, buildScrapeTargets(), byItem() (+7 more)

### Community 23 - "Catalog"
Cohesion: 0.07
Nodes (37): Catalog, catalog.json, Commands, How the catalog is derived, Left out: no reply schema, SEMP v1 show command catalog, Unit inference, Load() (+29 more)

### Community 24 - "services"
Cohesion: 0.15
Nodes (9): networks, solace_msg_net, services, external, oauth_check.sh script, TOKEN, REALM, prepare-keycloak.sh script (+1 more)

### Community 25 - "Submitting a Pull Request"
Cohesion: 0.17
Nodes (12): <a name="features"></a> **Do you have an ideas for a new feature or a change to an existing one?**, <a name="issue"></a> Did you find a issue?, <a name="questions"></a> Do you have questions about the source code?, <a name="submitting"></a> Did you write a patch that fixes a bug?, How to contribute, Step 1: Fork, Step 2: Branch, Step 3: Commit (+4 more)

### Community 26 - "draft_test.go"
Cohesion: 0.16
Nodes (19): allEqual(), argText(), canonicalPath(), catalogHas(), isRowIndex(), labelNames(), labelSetKey(), pick() (+11 more)

### Community 27 - "catalog.go"
Cohesion: 0.14
Nodes (23): Metric, MetricKind, addUnitTokens(), cleanUnit(), isAnnotation(), isMetricChar(), perUnitWord(), PromName() (+15 more)

### Community 28 - "prometheus_exporter"
Cohesion: 0.17
Nodes (12): context, dockerfile, oauth_checker, condition, build, depends_on, entrypoint, hostname (+4 more)

### Community 29 - "solbroker"
Cohesion: 0.17
Nodes (12): keycloak, condition, solbroker, depends_on, env_file, hostname, image, networks (+4 more)

### Community 30 - "catalogen_test.go"
Cohesion: 0.09
Nodes (42): metricRow, extraDocs(), Generate(), sortedKeys(), Stale(), buildFixture(), grammarOutline(), metricRows() (+34 more)

### Community 31 - "match_test.go"
Cohesion: 0.14
Nodes (21): fixLabelOrder(), intersectStrings(), intersectValues(), labelMatches(), levenshtein(), matchPattern(), matchSegments(), nearest() (+13 more)

### Community 32 - "image"
Cohesion: 0.18
Nodes (11): permissions, if, needs, outputs, permissions, runs-on, image, ref (+3 more)

### Community 33 - "bruno"
Cohesion: 0.18
Nodes (11): command, depends_on, hostname, image, networks, secrets, volumes, working_dir (+3 more)

### Community 34 - "NewSecret"
Cohesion: 0.11
Nodes (10): Credentials, failingSource, Secret, TokenSource, bearerProblem(), cookieProblem(), validBearerToken(), validCookieValue() (+2 more)

### Community 35 - "transport_test.go"
Cohesion: 0.14
Nodes (53): fixedSource, Login, roundTripFunc, NewSecret(), TestCredentialsString(), TestValidateAccepts(), TestValidateRefuses(), basicHeader() (+45 more)

### Community 36 - "HashiCorp Vault setup sample"
Cohesion: 0.15
Nodes (13): Config examples, 🛠 Custom Endpoint Aliases (INI Config), Dynamic secrets, 💡 Examples, HashiCorp Vault setup sample, KV layout, Per-request backend override, 🔐 Secret Management (+5 more)

### Community 37 - "GrammarNode"
Cohesion: 0.35
Nodes (12): Policy, PolicyClass, policyEntry, TestStronger(), applyPolicy(), atLeast(), globMatch(), policyRank() (+4 more)

### Community 38 - "tag.yml"
Cohesion: 0.22
Nodes (8): concurrency, cancel-in-progress, group, name, on, push, permissions, tags

### Community 39 - "steps"
Cohesion: 0.39
Nodes (9): steps, steps, steps, steps, id, if, name, run (+1 more)

### Community 40 - "endpointOwnershipStatistics.go"
Cohesion: 0.13
Nodes (13): FieldError, invalidator, OAuth2Config, OAuth2Source, textProblem(), invalid(), NewOAuth2Source(), TestNewOAuth2SourceRefuses() (+5 more)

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

### Community 50 - ".draftTarget"
Cohesion: 0.19
Nodes (13): target(), hwVariants(), newBroker(), runToday(), scenarioReplies(), sortedKeys(), splitReplies(), syntheticReply() (+5 more)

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
Cohesion: 0.22
Nodes (6): Metrics (software and appliance), Request grammar (software and appliance), show acl-profile, Metrics (software and appliance), Request grammar (software and appliance), show standard-domain-certificate-authority

### Community 55 - "semp1Escape"
Cohesion: 0.15
Nodes (7): parseCertTextCN(), TestParseCertTextCN(), semp1Escape(), TestSemp1EscapeKeepsWellFormedFiltersUnchanged(), fetchSemp1Pages(), TestWithLegacyResultErrorTextOnlyRewritesFailedResults(), withLegacyResultErrorText()

### Community 56 - "healthcheck"
Cohesion: 0.60
Nodes (5): retries, start_period, test, healthcheck, healthcheck

### Community 57 - "ulimits"
Cohesion: 0.40
Nodes (5): hard, soft, ulimits, memlock, nofile

### Community 58 - "flatten_test.go"
Cohesion: 0.18
Nodes (17): collector, TestPageAcrossPages(), TestPageErrorCauses(), TestPageFailedResult(), TestPageFragmentedText(), TestPageMoreCookieForms(), TestPageRejections(), TestPageSeriesLimit() (+9 more)

### Community 64 - "Config"
Cohesion: 0.16
Nodes (8): AuthType, Config, oAuthTokenCache, TestCloneIsolatesCredentials(), TestGetOAuthTokenNilCacheReturnsError(), TestIssuerPrefixedToken(), TestSetAuthHeaderBasic(), NewExporter()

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
Nodes (26): commandDocs(), checkValues(), combine(), editDistance(), freeze(), indexGrammar(), introducedParam(), isPagingSequence() (+18 more)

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
Cohesion: 0.08
Nodes (81): NameSet, TestFamiliesAreCachedPerCommandAndPlatform(), TestNewNeedsItsDependencies(), accept(), aliasLine(), byCommand(), capturedReply(), decodeAll() (+73 more)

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
Cohesion: 0.20
Nodes (10): DataSource, Exporter, collectAll(), compareGolden(), newDispatchBroker(), newDispatchExporter(), runDispatch(), TestGoldenDispatch() (+2 more)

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
Nodes (28): NewBrokerRegistry(), TestConnectionLimit(), TestPostAcceptsEvery2xxAsAReply(), TestPostErrors(), TestPostRequestAsSent(), TestPostTimeouts(), TestPostTransportErrors(), TestRegistryClientWrap() (+20 more)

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
Cohesion: 0.18
Nodes (21): compareGolden(), newFakeBroker(), renderMetrics(), runScenario(), runScenarioOn(), semp2QueueReply(), TestGoldenMetricDescriptions(), TestGoldenSemp1Getters() (+13 more)

### Community 132 - "Request"
Cohesion: 0.09
Nodes (18): checkCookieShape(), keywordText(), scopeElements(), writeCookie(), escapeValue(), quoteText(), TestQuoteText(), writeParts() (+10 more)

### Community 133 - "invalidf"
Cohesion: 0.14
Nodes (23): NewAliasTable(), parseAlias(), splitPlaceholders(), forbiddenf(), invalidf(), checkName(), checkText(), isXMLChar() (+15 more)

### Community 134 - "resolve_test.go"
Cohesion: 0.10
Nodes (34): TestAliasExpandErrors(), TestAliasTable(), TestNewAliasTableErrors(), TestFollowUp(), TestFollowUpRefused(), realCatalog(), testEngine(), wantErr() (+26 more)

### Community 135 - "slots.go"
Cohesion: 0.11
Nodes (40): Grammar, GrammarNode, ValueType, grammarParam, TestPropagatePolicy(), acceptsValue(), applyWildcards(), checkWildcard() (+32 more)

### Community 136 - "pageReader"
Cohesion: 0.31
Nodes (3): pageReader, readErr(), xmlChar()

### Community 137 - "transport.go"
Cohesion: 0.20
Nodes (12): basicMethod, bearerMethod, bodySource, method, sessionMethod, transport, acceptedStatus(), brokerScope() (+4 more)

### Community 138 - "config.struct.go"
Cohesion: 0.17
Nodes (22): clearSolaceEnv(), TestParseConfigBasicAuthFromEnv(), TestParseConfigEndpointsFromIni(), TestParseConfigMissingScrapeURIFails(), TestParseConfigOAuthFromEnv(), TestParseConfigPartialOAuthFails(), iniKeyValue(), ParseConfig() (+14 more)

### Community 139 - "BrokerClient"
Cohesion: 0.11
Nodes (17): TestLegacyErrorFallbacks(), legacyError(), TestLatchStopsTheRequestsOfTheScrape(), isTimeout(), newBrokerError(), redirectTarget(), requestFailed(), statusError() (+9 more)

### Community 140 - "testCollector"
Cohesion: 0.18
Nodes (35): TestACommandThatPanicsFailsAlone(), TestADeliverThatPanicsLeavesTheOthers(), TestAtMostThreeInFlight(), TestBodyCutShortDoesNotStopTheScrape(), TestBrokerLevelFailureStopsTheScrape(), TestContextAlreadyDone(), TestContextEndsTheScrape(), TestDeliveredOneAtATimeAsTheyFinish() (+27 more)

### Community 141 - "version_test.go"
Cohesion: 0.27
Nodes (9): TestStoreForgetsOnlyTheRefusedCookie(), NewCollector(), TestCollectorEmitsExactlyOneSeries(), TestCollectorExposesBuildInfo(), TestCollectorIsRegisterable(), TestFallbacksWhenNotInjected(), TestStringCarriesAllThreeStamps(), TestStringFallbacksWhenNotInjected() (+1 more)

### Community 142 - "flatten.go"
Cohesion: 0.17
Nodes (13): Options, Run, Sample, seriesEntry, seriesKey, Skip, SkipKind, formatValue() (+5 more)

### Community 143 - "catalogen/helper_test.go"
Cohesion: 0.36
Nodes (8): replyXSD(), TestRowNamedByItsVPN(), lookupAny(), TestBuildReplyBranches(), TestBuildReplyEnums(), TestBuildReplyErrors(), TestBuildReplyKinds(), TestBuildReplyStructureErrors()

### Community 144 - "TestUptimeSeconds"
Cohesion: 0.22
Nodes (8): uptime, decimalLiteral(), parseNumber(), TestParseNumber(), TestUptimeSeconds(), uptimePart(), uptimePartNames(), part

### Community 145 - "flatten/helper_test.go"
Cohesion: 0.35
Nodes (9): failingReader, TestNewAndCompileErrors(), fixtureCommandOf(), fixtureTree(), fxElem(), fxLabel(), fxLeaf(), fxMetric() (+1 more)

### Community 146 - "pageParser"
Cohesion: 0.16
Nodes (9): frame, longValue, Page, pageParser, sibling, cut(), newSample(), parseBool() (+1 more)

### Community 147 - "familySet"
Cohesion: 0.22
Nodes (7): newFamilySet(), TestFamilySet(), addOutcome, family, familySet, seriesValue, streamState

### Community 148 - "Configuration"
Cohesion: 0.29
Nodes (7): Command-line flags, Configuration, Endpoint alias sections, OAuth 2.0 client credentials (broker auth), Protecting the exporter's own endpoints, Serving over TLS, The `[solace]` section

### Community 149 - "overrides.go"
Cohesion: 0.17
Nodes (16): State, constEntry, entry, overrides, pathEntry, stateEntry, valueEntry, wildcardEntry (+8 more)

### Community 150 - "probeTarget"
Cohesion: 0.19
Nodes (13): dedupe(), descLabelNames(), toSeries(), allIndices(), enumTexts(), groupIndices(), newProbeResult(), probeTarget() (+5 more)

### Community 151 - "catalogen/metrics.go"
Cohesion: 0.13
Nodes (26): recorded, unitSuffix, unitTable(), endsInInfo(), heuristicKey(), inferUnit(), isMetricKind(), isPlural() (+18 more)

### Community 152 - "target"
Cohesion: 0.37
Nodes (13): byItem(), byItemPaged(), byVpn(), byVpnAndItem(), byVpnAndItemPaged(), byVpnPaged(), getterName(), noFilter() (+5 more)

### Community 154 - "Output"
Cohesion: 0.13
Nodes (8): newStreamState(), scrapeDeadline(), TestScrapeDeadline(), descKey, Output, producesKey, RunFunc, SnapshotCollector

### Community 155 - ".start"
Cohesion: 0.22
Nodes (4): kind, replyError, quote(), resize()

### Community 156 - "gen"
Cohesion: 0.25
Nodes (6): booleanForms(), generateReply(), numberText(), ownLabel(), TestNumberTextBounds(), gen

### Community 157 - "semp1fixture.go"
Cohesion: 0.11
Nodes (10): TestSemp1FixturesAreUpToDate(), Generate(), identName(), replyFor(), TestGenerateFillsEveryFieldWithUniqueValuesAndRepeatsTheLastListElement(), xmlTag(), element, generator (+2 more)

### Community 158 - "targetDraft"
Cohesion: 0.20
Nodes (14): enumNames(), quoteField(), renderDraft(), renderUnplaced(), statsOf(), TestDraftLegacy(), enumKey(), TestDraftIsDeterministicAndPlaces() (+6 more)

### Community 159 - ".MapLegacy"
Cohesion: 0.18
Nodes (7): TestNoLegacyIsEmpty(), fakeLegacy, LegacyMapper, NoLegacy, Options, panickingFamilies, Sample

### Community 160 - "Store"
Cohesion: 0.09
Nodes (11): entry, fakeClock, flight, loginResult, Options, Store, NewStore(), TestNewStoreRefusesNegativeBounds() (+3 more)

### Community 161 - ".Reason"
Cohesion: 0.07
Nodes (12): reasoned, RejectedError, Error, TestRejectedErrorText(), seq50(), TestPager(), TestPagerNoCapAndRepeats(), cookieAt() (+4 more)

### Community 162 - "sync.Mutex"
Cohesion: 0.09
Nodes (14): closeTracker, lockedBuffer, tokenEndpoint, TokenFile, syncBuffer, dispatchBroker, NewTokenFile(), newOAuth2() (+6 more)

### Community 163 - "node"
Cohesion: 0.17
Nodes (13): Label, LabelRole, owner, Metrics (appliance), Metrics (software), Request grammar (appliance), Request grammar (software), show message-vpn (+5 more)

### Community 164 - "Platform"
Cohesion: 0.10
Nodes (28): Command, Excluded, Platform, Reply, wireGrammarHeader, PlanCache, planKey, goldenResult (+20 more)

### Community 165 - "doHandle"
Cohesion: 0.20
Nodes (12): newMockBroker(), TestConcurrentScrapesDoNotLeakCredentials(), scrapeUp(), TestDoHandleEndToEnd(), TestDoHandleExporterAuthProtectsEndpoint(), doHandle(), firstNonEmpty(), resolveRequestConfig() (+4 more)

### Community 166 - "AGENTS.md"
Cohesion: 0.12
Nodes (12): 1. Technology Stack, 2. Project Structure, 3. Coding Standards & Conventions, 7. Project-Specific Patterns & Invariants, 8. Example, graphify, Related Projects, requestText() (+4 more)

### Community 167 - "match_unit_test.go"
Cohesion: 0.20
Nodes (13): rewriteLeaves(), walkReply(), newLeafIndex(), splitJoin(), mustLeaves(), TestNearest(), TestRewriteLeaves(), TestSplitJoin() (+5 more)

### Community 169 - "Metrics"
Cohesion: 0.20
Nodes (8): Metrics, New(), TestNewNeedsItsDependencies(), gatherCounter(), statsOf(), add(), NewMetrics(), TestMetricsCounters()

### Community 170 - "parseDataSources"
Cohesion: 0.29
Nodes (5): TestParseDataSources(), parseDataSources(), Classify(), TestClassify(), Kind

### Community 171 - "run"
Cohesion: 0.50
Nodes (4): main(), run(), TestRunFailsWhenTheOutputPathIsAFile(), TestRunWritesFilesAndRemovesStaleOnes()

### Community 172 - "net/http.Request"
Cohesion: 0.09
Nodes (14): authRT, fakeBroker, loginRT, reply(), asBrokerauth(), newBroker(), silent(), authRT (+6 more)

### Community 174 - "Result"
Cohesion: 0.22
Nodes (10): Collector, Line, Options, Result, notSentResult(), reasonOf(), runAllCtx(), statusSamples() (+2 more)

### Community 175 - "4. Scrape Handlers & SEMP Access"
Cohesion: 0.18
Nodes (8): 4. Scrape Handlers & SEMP Access, queryEscape(), TestQueryEscape(), semp1Reply, testReply, ExecuteResult, MoreCookie, Reply

### Community 178 - "handler.go"
Cohesion: 0.29
Nodes (4): NewHandler(), EndpointView, Handler, TemplateData

### Community 179 - "newDraftEnv"
Cohesion: 0.40
Nodes (6): newDraftEnv(), TestSourceHints(), fqNames(), hintOf(), loadSources(), splitArgs()

### Community 180 - "show topic-endpoint"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show topic-endpoint

### Community 182 - "show web-manager"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show web-manager

### Community 185 - "show client"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show client

### Community 186 - "show disk"
Cohesion: 0.50
Nodes (3): Metrics (appliance), Request grammar (appliance), show disk

## Knowledge Gaps
- **6 isolated node(s):** `TOKEN`, `REALM`, `TOKEN`, `NO_COLOR`, `TOKEN` (+1 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 565 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **14 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `SEMP v1 show command catalog` connect `Catalog` to `CATALOG.md`?**
  _High betweenness centrality (0.186) - this node is a cross-community bridge._
- **What connects `TOKEN`, `REALM`, `TOKEN` to the rest of the system?**
  _6 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `dispatch_golden_test.go` be split into smaller, more focused modules?**
  _Cohesion score 0.10575420317309969 - nodes in this community are weakly interconnected._
- **Why does `6. Testing` connect `brokerauth/helper_test.go` to `transport_test.go`, `Platform`, `AGENTS.md`, `Catalog`, `catalogen_test.go`?**
  _High betweenness centrality (0.077) - this node is a cross-community bridge._
- **Should `testing.T` be split into smaller, more focused modules?**
  _Cohesion score 0.056338028169014086 - nodes in this community are weakly interconnected._
- **Why does `Load()` connect `Catalog` to `Platform`, `resolve_test.go`, `replyfixture_test.go`, `run`, `encode.go`, `stream_test.go`, `newDraftEnv`, `catalog.go`, `testBroker`?**
  _High betweenness centrality (0.077) - this node is a cross-community bridge._
- **Should `Metrics` be split into smaller, more focused modules?**
  _Cohesion score 0.1225296442687747 - nodes in this community are weakly interconnected._