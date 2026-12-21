# Graph Report - solace-semp-exporter  (2026-12-21)

## Corpus Check
- 328 files · ~449,572 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 246 file(s) not represented in the graph (top: .golden 144, .xml 79, (none) 8)
- WARNING: 246 of 595 files seen (41%) have no supported extractor and are missing from this graph entirely. It may look complete while representing only part of the codebase.

## Summary
- 3198 nodes · 11217 edges · 207 communities (192 shown, 15 thin omitted)
- Extraction: 81% EXTRACTED · 19% INFERRED · 0% AMBIGUOUS · INFERRED: 2087 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `b7755fdc`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- dispatch_golden_test.go
- Semp
- drain
- Output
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
- xnode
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
- wantError
- match_test.go
- image
- bruno
- catalog/legacy.go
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
- Legacy targets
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
- docs.go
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
- flatten/legacy_test.go
- Legacy targets
- show queue-template
- show radius-profile
- show replay-log
- GrammarNode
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
- catalogen.go
- show version
- semp/golden_test.go
- Request
- invalidf
- testing.T
- slots.go
- pageReader
- net/http.Request
- config.struct.go
- BrokerClient
- testCollector
- version_test.go
- io.Reader
- catalogen/helper_test.go
- TestUptimeSeconds
- flatten/helper_test.go
- pageParser
- ok
- Configuration
- overrides.go
- probeTarget
- catalogen/metrics.go
- target
- plans_test.go
- Platform
- pageParser
- gen
- semp1fixture.go
- TestLegacyStatusOfFailuresAfterAReply
- owner
- Store
- .Reason
- sync.Mutex
- node
- flatten/golden_test.go
- Resolver
- AGENTS.md
- match_unit_test.go
- ldef
- Metrics
- catalogen_test.go
- run
- net/http.ResponseWriter
- readFailure
- Result
- catalogen/main_test.go
- time.Duration
- handler.go
- .placeGroup
- Legacy targets
- Error
- show web-manager
- testShowRequest
- Legacy targets
- show disk
- netTimeout
- failingBody
- BrokerClient
- ValueType
- .fixBugs
- AsyncFetcher
- newSchemaDoc
- TestInfoLabelsLeaveOutVolatileText
- newFakeBroker
- RejectedError
- newOAuthTokenServer
- catalogen/legacy_test.go
- TestEveryLeafTypeIsKnown
- scrapeTarget
- show standard-domain-certificate-authority
- net/http.RoundTripper
- .openLegacy
- replyError
- parseCertTextCN
- TestValidateLabelValues

## God Nodes (most connected - your core abstractions)
1. `ReplyNode` - 70 edges
2. `Platform` - 61 edges
3. `GrammarNode` - 60 edges
4. `newEnv()` - 54 edges
5. `newTestStore()` - 50 edges
6. `pageParser` - 45 edges
7. `syntheticReply()` - 45 edges
8. `Catalog` - 44 edges
9. `Command` - 41 edges
10. `wrap()` - 37 edges

## Surprising Connections (you probably didn't know these)
- `catalog.json` --references--> `Load()`  [INFERRED]
  docs/CATALOG.md → internal/catalog/catalog.go
- `Request grammar (software and appliance)` --references--> `index`  [INFERRED]
  docs/catalog/client.md → internal/showcmd/resolve.go
- `Commands` --references--> `node`  [INFERRED]
  docs/CATALOG.md → internal/flatten/compile.go
- `6. Testing` --references--> `Compile()`  [INFERRED]
  AGENTS.md → internal/flatten/flatten.go
- `6. Testing` --references--> `FuzzLegacyPage()`  [INFERRED]
  AGENTS.md → internal/flatten/legacy_test.go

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

## Communities (207 total, 15 thin omitted)

### Community 0 - "dispatch_golden_test.go"
Cohesion: 0.10
Nodes (12): LegacyMetric, mapItems(), equalUnordered(), TestMapItems(), TestMapItemsErrorListsValidItemsInStableOrder(), getSempV2FieldMapList(), getSempV2FieldsToSelect(), famInfo (+4 more)

### Community 1 - "Semp"
Cohesion: 0.16
Nodes (4): encodeMetricBool(), TestEncodeMetricBool(), encodeMetricMulti(), TestEncodeMetricMulti()

### Community 2 - "drain"
Cohesion: 0.10
Nodes (35): alarmReply(), TestDiskAndAlarmFailurePaths(), TestGetAlarmSemp1ReportsPresence(), TestGetDiskSemp1EmitsPerMountMetrics(), TestGetDiskSemp1NoDisksEmitsNothing(), TestGetDiskSemp1UnparsablePercentFallsBackToZero(), metricValuesByFQName(), newSempReplyingWith() (+27 more)

### Community 3 - "Output"
Cohesion: 0.07
Nodes (19): Result, mockCollector, newFamilySet(), TestFamilySet(), statusSamples(), upSample(), newStreamState(), constCollector (+11 more)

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
Cohesion: 0.18
Nodes (28): Generate(), fileName(), fits(), fitsNumber(), generateAll(), inBounds(), leaf(), loadCatalog() (+20 more)

### Community 8 - "resolver_test.go"
Cohesion: 0.09
Nodes (41): Backends, applyJitter(), authenticate(), hasVaultEnv(), lookupTokenRenewability(), maybeStartTokenRenewal(), newHashicorpBackend(), nextRenewalRetryDelay() (+33 more)

### Community 9 - "with"
Cohesion: 0.07
Nodes (30): with, build-args, cache-from, cache-to, context, exit-code, fetch-depth, file (+22 more)

### Community 10 - "AsyncFetcher"
Cohesion: 0.19
Nodes (14): TestParseDataSources(), doHandle(), doHandleAsync(), logDataSource(), main(), parseDataSources(), ExporterAuthConfig, ListenAndServeTLS() (+6 more)

### Community 11 - "brokerauth/helper_test.go"
Cohesion: 0.13
Nodes (8): closeTracker, fakeBroker, seenRequest, TestSecretRedaction(), assertNoSecret(), loginErrorOf(), newFakeBroker(), testSecrets()

### Community 12 - "updates"
Cohesion: 0.11
Nodes (18): update-types, prefix, patterns, update-types, actions-minor, docker-images, go-minor, dependency-name (+10 more)

### Community 13 - "exporter_proxy"
Cohesion: 0.12
Nodes (16): exporter_proxy, cpuMax, cpuMin, hostname, imageVersion, memoryMax, memoryMin, useCache (+8 more)

### Community 14 - "ReplyNode"
Cohesion: 0.25
Nodes (3): metricBuilder, walkCtx, matchPath()

### Community 15 - "xnode"
Cohesion: 0.23
Nodes (15): LeafKind, replySchema, requestSchema, schemaDoc, xnode, buildReply(), builtinKind(), childTags() (+7 more)

### Community 16 - "encode.go"
Cohesion: 0.08
Nodes (50): lineWriter, NodeKind, Schema, wireCatalog, wireCommand, wireCommandHeader, wireExcluded, wireGrammar (+42 more)

### Community 17 - "spec"
Cohesion: 0.13
Nodes (14): apiVersion, kind, metadata, name, name, port, protocol, targetPort (+6 more)

### Community 18 - "net/http.RoundTripper"
Cohesion: 0.16
Nodes (6): newBaseTransport(), normalizeBrokerURL(), TestNormalizeBrokerURL(), wrapWith(), Broker, ClientOptions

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
Cohesion: 0.39
Nodes (9): metricChan, scrapeFunc, byItem(), byItemPaged(), byVpn(), byVpnAndItem(), byVpnAndItemPaged(), byVpnPaged() (+1 more)

### Community 23 - "Catalog"
Cohesion: 0.08
Nodes (33): Catalog, Command, Grammar, TestLookups(), enumOfPath(), inCatalog(), emptyCatalog(), allowSuggestion() (+25 more)

### Community 24 - "services"
Cohesion: 0.15
Nodes (9): networks, solace_msg_net, services, external, oauth_check.sh script, TOKEN, REALM, prepare-keycloak.sh script (+1 more)

### Community 25 - "Submitting a Pull Request"
Cohesion: 0.17
Nodes (12): <a name="features"></a> **Do you have an ideas for a new feature or a change to an existing one?**, <a name="issue"></a> Did you find a issue?, <a name="questions"></a> Do you have questions about the source code?, <a name="submitting"></a> Did you write a patch that fixes a bug?, How to contribute, Step 1: Fork, Step 2: Branch, Step 3: Commit (+4 more)

### Community 26 - "draft_test.go"
Cohesion: 0.20
Nodes (19): allEqual(), enumNames(), isRowIndex(), labelNames(), labelSetKey(), newDraftEnv(), quoteField(), renderDraft() (+11 more)

### Community 27 - "catalog.go"
Cohesion: 0.09
Nodes (27): catalog.json, Commands, How the catalog is derived, Left out: no reply schema, SEMP v1 show command catalog, Unit inference, addUnitTokens(), cleanUnit() (+19 more)

### Community 28 - "prometheus_exporter"
Cohesion: 0.17
Nodes (12): context, dockerfile, oauth_checker, condition, build, depends_on, entrypoint, hostname (+4 more)

### Community 29 - "solbroker"
Cohesion: 0.17
Nodes (12): keycloak, condition, solbroker, depends_on, env_file, hostname, image, networks (+4 more)

### Community 30 - "wantError"
Cohesion: 0.25
Nodes (16): Generate(), TestBuildFailures(), TestBuildJoinsErrors(), TestBuildReportsUnusedOnlyWithoutOtherErrors(), TestGenerateDocs(), TestGenerateIsDeterministic(), fixture(), fixtureFile() (+8 more)

### Community 31 - "match_test.go"
Cohesion: 0.15
Nodes (21): intersectStrings(), intersectValues(), matchPattern(), matchSegments(), newLeafIndex(), parseStates(), scaled(), scanLeaves() (+13 more)

### Community 32 - "image"
Cohesion: 0.18
Nodes (11): permissions, if, needs, outputs, permissions, runs-on, image, ref (+3 more)

### Community 33 - "bruno"
Cohesion: 0.18
Nodes (11): command, depends_on, hostname, image, networks, secrets, volumes, working_dir (+3 more)

### Community 34 - "catalog/legacy.go"
Cohesion: 0.09
Nodes (33): LegacyCond, LegacyFilter, LegacyLabel, LegacyOp, LegacyRef, LegacyResolved, LegacySet, LegacySourceKind (+25 more)

### Community 35 - "transport_test.go"
Cohesion: 0.14
Nodes (54): fixedSource, Login, roundTripFunc, NewSecret(), TestCredentialsString(), TestValidateAccepts(), TestValidateRefuses(), basicHeader() (+46 more)

### Community 36 - "HashiCorp Vault setup sample"
Cohesion: 0.15
Nodes (13): Config examples, 🛠 Custom Endpoint Aliases (INI Config), Dynamic secrets, 💡 Examples, HashiCorp Vault setup sample, KV layout, Per-request backend override, 🔐 Secret Management (+5 more)

### Community 37 - "GrammarNode"
Cohesion: 0.30
Nodes (13): Excluded, Policy, PolicyClass, TestStronger(), matchSegments(), applyPolicy(), atLeast(), globMatch() (+5 more)

### Community 38 - "tag.yml"
Cohesion: 0.22
Nodes (8): concurrency, cancel-in-progress, group, name, on, push, permissions, tags

### Community 39 - "steps"
Cohesion: 0.39
Nodes (9): steps, steps, steps, steps, id, if, name, run (+1 more)

### Community 40 - "endpointOwnershipStatistics.go"
Cohesion: 0.54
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

### Community 50 - ".draftTarget"
Cohesion: 0.16
Nodes (17): target(), dedupe(), hwVariants(), newBroker(), runToday(), scenarioReplies(), sortedKeys(), splitReplies() (+9 more)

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
Cohesion: 0.10
Nodes (15): Metrics (software and appliance), Request grammar (software and appliance), show acl-profile, Metrics (software and appliance), Request grammar (software and appliance), show hostname, Metrics (software and appliance), Request grammar (software and appliance) (+7 more)

### Community 55 - "semp1Escape"
Cohesion: 0.19
Nodes (3): semp1Escape(), TestSemp1EscapeKeepsWellFormedFiltersUnchanged(), fetchSemp1Pages()

### Community 56 - "healthcheck"
Cohesion: 0.60
Nodes (5): retries, start_period, test, healthcheck, healthcheck

### Community 57 - "ulimits"
Cohesion: 0.40
Nodes (5): hard, soft, ulimits, memlock, nofile

### Community 58 - "flatten_test.go"
Cohesion: 0.10
Nodes (30): collector, Options, Run, Sample, seriesEntry, seriesKey, sibling, Skip (+22 more)

### Community 64 - "Config"
Cohesion: 0.18
Nodes (7): AuthType, Config, TestGetOAuthTokenNilCacheReturnsError(), TestIssuerPrefixedToken(), TestSetAuthHeaderBasic(), NewExporter(), NewSemp()

### Community 65 - "show clock"
Cohesion: 0.25
Nodes (7): ClockDetail, Legacy targets, Metrics (appliance), Metrics (software), Request grammar (appliance), Request grammar (software), show clock

### Community 66 - "show interface"
Cohesion: 0.22
Nodes (8): Interface, InterfaceHW, Legacy targets, Metrics (appliance), Metrics (software), Request grammar (appliance), Request grammar (software), show interface

### Community 67 - "show redundancy"
Cohesion: 0.25
Nodes (7): Legacy targets, Metrics (appliance), Metrics (software), Redundancy, Request grammar (appliance), Request grammar (software), show redundancy

### Community 68 - "resolve.go"
Cohesion: 0.23
Nodes (11): checkValues(), combine(), keywordPath(), pathElements(), prune(), walkElements(), element, index (+3 more)

### Community 69 - "Legacy targets"
Cohesion: 0.18
Nodes (10): Bridge, BridgeClientCert, BridgeDetail, BridgeRemote, BridgeStats, Legacy targets, Metrics (appliance), Metrics (software) (+2 more)

### Community 70 - "show client-profile"
Cohesion: 0.29
Nodes (6): ClientProfile, Legacy targets, Metrics (appliance), Metrics (software), Request grammar (software and appliance), show client-profile

### Community 71 - "show cluster"
Cohesion: 0.29
Nodes (6): ClusterLinks, Legacy targets, Metrics (appliance), Metrics (software), Request grammar (software and appliance), show cluster

### Community 72 - "show config-sync"
Cohesion: 0.22
Nodes (8): ConfigSync, ConfigSyncRouter, ConfigSyncVpn, Legacy targets, Metrics (appliance), Metrics (software), Request grammar (software and appliance), show config-sync

### Community 73 - "show cspf"
Cohesion: 0.40
Nodes (4): Metrics (appliance), Metrics (software), Request grammar (software and appliance), show cspf

### Community 74 - "show log"
Cohesion: 0.40
Nodes (4): Metrics (software and appliance), Request grammar (appliance), Request grammar (software), show log

### Community 75 - "show message-spool"
Cohesion: 0.22
Nodes (8): Legacy targets, Metrics (appliance), Metrics (software), Request grammar (software and appliance), show message-spool, Spool, SpoolStats, VpnSpool

### Community 76 - "show system"
Cohesion: 0.25
Nodes (7): GlobalSystemInfo, Health, Legacy targets, Metrics (software and appliance), Request grammar (appliance), Request grammar (software), show system

### Community 77 - "show alarm"
Cohesion: 0.33
Nodes (5): Alarm, Legacy targets, Metrics (appliance), Request grammar (appliance), show alarm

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
Cohesion: 0.19
Nodes (39): byCommand(), decodeAll(), metricNames(), newEnv(), newGate(), newLine(), parseBody(), seriesLines() (+31 more)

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
Nodes (9): DataSource, Exporter, collectAll(), compareGolden(), newDispatchExporter(), runDispatch(), TestGoldenDispatch(), scrapeClientMessageSpoolStats() (+1 more)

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
Cohesion: 0.33
Nodes (5): Environment, Legacy targets, Metrics (software and appliance), Request grammar (software and appliance), show environment

### Community 93 - "show hardware"
Cohesion: 0.33
Nodes (5): Hardware, Legacy targets, Metrics (appliance), Request grammar (appliance), show hardware

### Community 94 - "docs.go"
Cohesion: 0.17
Nodes (24): cell(), constraints(), dedupSorted(), distinctMetrics(), intText(), keywordSummary(), legacyValueText(), occursText() (+16 more)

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
Cohesion: 0.33
Nodes (5): Legacy targets, Memory, Metrics (software and appliance), Request grammar (software and appliance), show memory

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

### Community 106 - "flatten/legacy_test.go"
Cohesion: 0.28
Nodes (22): LegacyMetric, LegacyValue, legacyDuplicate(), fixtureCommandOf(), FuzzLegacyPage(), legacyLines(), legacyPlanOf(), lwPath() (+14 more)

### Community 107 - "Legacy targets"
Cohesion: 0.25
Nodes (7): Legacy targets, Metrics (software and appliance), QueueDetails, QueueRates, QueueStats, Request grammar (software and appliance), show queue

### Community 108 - "show queue-template"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show queue-template

### Community 109 - "show radius-profile"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show radius-profile

### Community 110 - "show replay-log"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show replay-log

### Community 111 - "GrammarNode"
Cohesion: 0.22
Nodes (22): GrammarNode, TestPropagatePolicy(), choice(), cursor(), grammar(), kw(), paging(), pol() (+14 more)

### Community 112 - "show replication"
Cohesion: 0.33
Nodes (5): Legacy targets, Metrics (software and appliance), ReplicationStats, Request grammar (software and appliance), show replication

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
Cohesion: 0.29
Nodes (6): GlobalStats, Legacy targets, Metrics (software and appliance), Request grammar (software and appliance), show stats, StatsClientDetail

### Community 123 - "show storage-element"
Cohesion: 0.33
Nodes (5): Legacy targets, Metrics (software), Request grammar (software), show storage-element, StorageElement

### Community 124 - "show syslog"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show syslog

### Community 125 - "show telemetry"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show telemetry

### Community 126 - "testBroker"
Cohesion: 0.24
Nodes (17): NewBrokerRegistry(), TestConnectionLimit(), TestPostAcceptsEvery2xxAsAReply(), TestPostErrors(), TestPostRequestAsSent(), TestPostTimeouts(), TestPostTransportErrors(), TestRegistryClientWrap() (+9 more)

### Community 127 - "show topic-endpoint-template"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show topic-endpoint-template

### Community 128 - "show transaction"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show transaction

### Community 129 - "catalogen.go"
Cohesion: 0.20
Nodes (19): Options, platformInput, assemble(), build(), commandNames(), dedup(), extraDocs(), grammarKey() (+11 more)

### Community 130 - "show version"
Cohesion: 0.33
Nodes (5): Legacy targets, Metrics (software and appliance), Request grammar (software and appliance), show version, Version

### Community 131 - "semp/golden_test.go"
Cohesion: 0.22
Nodes (15): compareGolden(), renderMetrics(), runScenario(), runScenarioOn(), semp2QueueReply(), TestGoldenMetricDescriptions(), TestGoldenSemp1Getters(), TestGoldenSemp1Scenarios() (+7 more)

### Community 132 - "Request"
Cohesion: 0.10
Nodes (14): pageCookie(), resolve(), checkCookieShape(), keywordText(), scopeElements(), writeCookie(), TestTokenWriter(), validXMLName() (+6 more)

### Community 133 - "invalidf"
Cohesion: 0.14
Nodes (23): parseAlias(), splitPlaceholders(), invalidf(), checkName(), checkText(), escapeValue(), isXMLChar(), Parse() (+15 more)

### Community 134 - "testing.T"
Cohesion: 0.04
Nodes (81): newMockBroker(), TestConcurrentScrapesDoNotLeakCredentials(), scrapeUp(), TestDoHandleEndToEnd(), TestDoHandleExporterAuthProtectsEndpoint(), TestResolveRequestConfig(), newTestResolver(), TestErrorTexts() (+73 more)

### Community 135 - "slots.go"
Cohesion: 0.22
Nodes (17): grammarParam, acceptsValue(), applyWildcards(), checkWildcard(), grammarParams(), paramPath(), positionalSlots(), requiredKeywords() (+9 more)

### Community 136 - "pageReader"
Cohesion: 0.31
Nodes (3): pageReader, readErr(), xmlChar()

### Community 137 - "net/http.Request"
Cohesion: 0.06
Nodes (30): basicMethod, bearerMethod, bodySource, Credentials, failingSource, invalidator, method, OAuth2Source (+22 more)

### Community 138 - "config.struct.go"
Cohesion: 0.17
Nodes (22): clearSolaceEnv(), TestParseConfigBasicAuthFromEnv(), TestParseConfigEndpointsFromIni(), TestParseConfigMissingScrapeURIFails(), TestParseConfigOAuthFromEnv(), TestParseConfigPartialOAuthFails(), iniKeyValue(), ParseConfig() (+14 more)

### Community 139 - "BrokerClient"
Cohesion: 0.15
Nodes (12): TestLegacyErrorFallbacks(), legacyError(), TestLatchStopsTheRequestsOfTheScrape(), isTimeout(), newBrokerError(), redirectTarget(), requestFailed(), statusError() (+4 more)

### Community 140 - "testCollector"
Cohesion: 0.16
Nodes (30): TestACommandThatPanicsFailsAlone(), TestADeliverThatPanicsLeavesTheOthers(), TestAtMostThreeInFlight(), TestBodyCutShortDoesNotStopTheScrape(), TestBrokerLevelFailureStopsTheScrape(), TestContextAlreadyDone(), TestContextEndsTheScrape(), TestDeliveredOneAtATimeAsTheyFinish() (+22 more)

### Community 141 - "version_test.go"
Cohesion: 0.24
Nodes (10): TestStoreForgetsOnlyTheRefusedCookie(), TestStoreKeys(), NewCollector(), TestCollectorEmitsExactlyOneSeries(), TestCollectorExposesBuildInfo(), TestCollectorIsRegisterable(), TestFallbacksWhenNotInjected(), TestStringCarriesAllThreeStamps() (+2 more)

### Community 142 - "io.Reader"
Cohesion: 0.60
Nodes (3): newPageParser(), newPageReader(), TestPageReader()

### Community 143 - "catalogen/helper_test.go"
Cohesion: 0.43
Nodes (7): replyXSD(), lookupAny(), TestBuildReplyBranches(), TestBuildReplyEnums(), TestBuildReplyErrors(), TestBuildReplyKinds(), TestBuildReplyStructureErrors()

### Community 144 - "TestUptimeSeconds"
Cohesion: 0.24
Nodes (7): uptime, decimalLiteral(), parseNumber(), TestParseNumber(), TestUptimeSeconds(), uptimePart(), uptimePartNames()

### Community 145 - "flatten/helper_test.go"
Cohesion: 0.15
Nodes (19): 6. Testing, Label, LabelRole, failingReader, labelDef, TestCompileWholeCatalog(), TestNewAndCompileErrors(), FuzzPage() (+11 more)

### Community 146 - "pageParser"
Cohesion: 0.19
Nodes (6): frame, longValue, cut(), newSample(), parseBool(), TestParseBool()

### Community 147 - "ok"
Cohesion: 0.21
Nodes (19): accept(), aliasLine(), gatherCrossDup(), legacySample(), ok(), TestInvalidLegacyLabelNameLeavesTheFamilyOutNotTheReply(), TestLegacyCountersAreWrittenAsTodaysClientGolangWritesThem(), TestLegacyNamesAndLegacyStatus() (+11 more)

### Community 148 - "Configuration"
Cohesion: 0.29
Nodes (7): Command-line flags, Configuration, Endpoint alias sections, OAuth 2.0 client credentials (broker auth), Protecting the exporter's own endpoints, Serving over TLS, The `[solace]` section

### Community 149 - "overrides.go"
Cohesion: 0.06
Nodes (59): constEntry, entry, labelEntry, legacyCond, legacyDefs, legacyEnum, legacyFilter, legacyMetric (+51 more)

### Community 150 - "probeTarget"
Cohesion: 0.21
Nodes (12): descLabelNames(), toSeries(), allIndices(), enumTexts(), groupIndices(), newProbeResult(), probeTarget(), sameShape() (+4 more)

### Community 151 - "catalogen/metrics.go"
Cohesion: 0.11
Nodes (27): recorded, unitSuffix, endsInInfo(), heuristicKey(), inferUnit(), isMetricKind(), isPlural(), labelSafe() (+19 more)

### Community 152 - "target"
Cohesion: 0.37
Nodes (13): byItem(), byItemPaged(), byVpn(), byVpnAndItem(), byVpnAndItemPaged(), byVpnPaged(), getterName(), noFilter() (+5 more)

### Community 153 - "plans_test.go"
Cohesion: 0.19
Nodes (18): Load(), capturedReply(), loadCatalog(), loadShared(), NewPlanCache(), legacyLine(), targetNames(), TestLegacyPlanCacheIsBoundedByTheCatalog() (+10 more)

### Community 154 - "Platform"
Cohesion: 0.20
Nodes (11): Platform, wireGrammarHeader, PlanCache, planKey, legacyPlan, Option, Plan, Compile() (+3 more)

### Community 155 - "pageParser"
Cohesion: 0.25
Nodes (4): kind, Page, pageParser, quote()

### Community 156 - "gen"
Cohesion: 0.25
Nodes (9): ReplyNode, collectMetrics(), booleanForms(), generateReply(), numberText(), ownLabel(), plainText(), TestNumberTextBounds() (+1 more)

### Community 157 - "semp1fixture.go"
Cohesion: 0.11
Nodes (10): TestSemp1FixturesAreUpToDate(), Generate(), identName(), replyFor(), TestGenerateFillsEveryFieldWithUniqueValuesAndRepeatsTheLastListElement(), xmlTag(), element, generator (+2 more)

### Community 158 - "TestLegacyStatusOfFailuresAfterAReply"
Cohesion: 0.18
Nodes (12): NameSet, TestPagingFailures(), failedReply(), labelledLine(), pageCookie(), resolve(), withCookie(), TestLegacyStatusOfBrokerLevelFailures() (+4 more)

### Community 159 - "owner"
Cohesion: 0.15
Nodes (14): owner, Legacy targets, Metrics (appliance), Metrics (software), MqttSession, RdpInfo, RdpStats, Request grammar (appliance) (+6 more)

### Community 160 - "Store"
Cohesion: 0.09
Nodes (11): entry, flight, loginResult, Options, Store, oAuthTokenCache, NewStore(), TestNewStoreRefusesNegativeBounds() (+3 more)

### Community 161 - ".Reason"
Cohesion: 0.13
Nodes (5): reasoned, Error, NotSentError, reasoner, reasonErr

### Community 162 - "sync.Mutex"
Cohesion: 0.07
Nodes (25): fakeClock, lockedBuffer, OAuth2Config, tokenEndpoint, TokenFile, syncBuffer, dispatchBroker, NewOAuth2Source() (+17 more)

### Community 163 - "node"
Cohesion: 0.17
Nodes (11): Metric, Reply, State, compiler, inputKind, ldInput, legacyNode, node (+3 more)

### Community 164 - "flatten/golden_test.go"
Cohesion: 0.38
Nodes (10): goldenResult, goldenRun, goldenSource, checkSynthetic(), compareGolden(), flattenGolden(), goldenRuns(), goldenSources() (+2 more)

### Community 165 - "Resolver"
Cohesion: 0.24
Nodes (6): 7. Project-Specific Patterns & Invariants, firstNonEmpty(), resolveRequestConfig(), TestFirstNonEmpty(), TestCloneIsolatesCredentials(), Resolver

### Community 166 - "AGENTS.md"
Cohesion: 0.08
Nodes (18): 1. Technology Stack, 2. Project Structure, 3. Coding Standards & Conventions, 4. Scrape Handlers & SEMP Access, 5. Adding a Metric or Scrape Target, 8. Example, graphify, Related Projects (+10 more)

### Community 167 - "match_unit_test.go"
Cohesion: 0.21
Nodes (11): rewriteLeaves(), walkReply(), enumKey(), levenshtein(), nearest(), mustLeaves(), TestEnumNamesAreUniqueAndStable(), TestNearest() (+3 more)

### Community 168 - "ldef"
Cohesion: 0.26
Nodes (6): ldCond, ldef, ldLabel, linst, lval, condHolds()

### Community 169 - "Metrics"
Cohesion: 0.20
Nodes (7): Metrics, New(), TestNewNeedsItsDependencies(), add(), TestNewNeedsItsDependencies(), New(), Options

### Community 170 - "catalogen_test.go"
Cohesion: 0.30
Nodes (13): metricRow, buildFixture(), grammarOutline(), metricRows(), TestBuildGrammarAndPolicy(), TestBuildInfoNameOverride(), TestBuildLabelsAndInfo(), TestBuildMetrics() (+5 more)

### Community 171 - "run"
Cohesion: 0.50
Nodes (4): main(), run(), TestRunFailsWhenTheOutputPathIsAFile(), TestRunWritesFilesAndRemovesStaleOnes()

### Community 172 - "net/http.ResponseWriter"
Cohesion: 0.11
Nodes (12): fakeBroker, blackHole(), byCommand(), newBroker(), newBrokerWith(), status(), silent(), status() (+4 more)

### Community 174 - "Result"
Cohesion: 0.15
Nodes (10): Collector, Line, Options, notSentResult(), reasonOf(), runAllCtx(), craftedRun(), env (+2 more)

### Community 175 - "catalogen/main_test.go"
Cohesion: 0.23
Nodes (9): TestTranslatePattern(), TestTranslatePatternErrors(), translateEscape(), translateOne(), translatePattern(), main(), run(), TestRun() (+1 more)

### Community 177 - "time.Duration"
Cohesion: 0.30
Nodes (4): scrapeDeadline(), TestScrapeDeadline(), countingBackend, stubBackend

### Community 178 - "handler.go"
Cohesion: 0.33
Nodes (4): NewHandler(), EndpointView, Handler, TemplateData

### Community 179 - ".placeGroup"
Cohesion: 0.27
Nodes (8): argText(), TestSourceHints(), fqNames(), hintOf(), loadSources(), splitArgs(), hint, srcLine

### Community 180 - "Legacy targets"
Cohesion: 0.25
Nodes (7): Legacy targets, Metrics (software and appliance), Request grammar (software and appliance), show topic-endpoint, TopicEndpointDetails, TopicEndpointRates, TopicEndpointStats

### Community 181 - "Error"
Cohesion: 0.17
Nodes (4): Error, FieldError, invalid(), statusCoder

### Community 182 - "show web-manager"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show web-manager

### Community 184 - "testShowRequest"
Cohesion: 0.24
Nodes (11): seqTo(), TestFetchErrors(), TestFetchPaging(), TestFetchSendsTheCookieAsNextRequest(), TestFetchTimeouts(), cookieOfReply(), pageReply(), readPage() (+3 more)

### Community 185 - "Legacy targets"
Cohesion: 0.18
Nodes (10): Client, ClientConnections, ClientMessageSpoolEgress, ClientMessageSpoolStats, ClientSlowSubscriber, ClientStats, Legacy targets, Metrics (software and appliance) (+2 more)

### Community 186 - "show disk"
Cohesion: 0.29
Nodes (6): Disk, Legacy targets, Metrics (appliance), Raid, Request grammar (appliance), show disk

### Community 189 - "BrokerClient"
Cohesion: 0.20
Nodes (5): BrokerClient, checkGetBody, PageHandler, PageOptions, replyBody

### Community 190 - "ValueType"
Cohesion: 0.25
Nodes (8): ValueType, bigText(), bound(), checkInteger(), checkValue(), integerRange(), TestCheckValue(), TestCheckValueBases()

### Community 191 - ".fixBugs"
Cohesion: 0.22
Nodes (8): canonicalPath(), catalogHas(), pick(), squash(), fixLabelOrder(), labelMatches(), leafName(), TestFixLabelOrder()

### Community 192 - "AsyncFetcher"
Cohesion: 0.43
Nodes (5): AsyncFetcher, NewAsyncFetcher(), readMetrics(), TestDeprecateAllAndDeleteDeprecated(), TestNewAsyncFetcher()

### Community 193 - "newSchemaDoc"
Cohesion: 0.32
Nodes (7): parseReply(), TestRowNamedByItsVPN(), loadSchema(), newSchemaDoc(), TestNewSchemaDocErrors(), TestOccurs(), TestSchemaDocLookups()

### Community 194 - "TestInfoLabelsLeaveOutVolatileText"
Cohesion: 0.29
Nodes (7): TestMatchPath(), matchPath(), matchSegments(), TestInfoLabelsLeaveOutVolatileText(), TestMatchPath(), volatilePatterns(), walkReply()

### Community 195 - "newFakeBroker"
Cohesion: 0.48
Nodes (7): newFakeBroker(), TestFetchSemp1DecodesReplyWithEmbeddedEnvelope(), TestFetchSemp1FailedResultIsTyped(), TestFetchSemp1PagesFollowsMoreCookie(), TestFetchSemp1PagesStopsOnFailingPageAndKeepsEarlierPages(), TestFetchSemp1ReturnContract(), testReplyXML()

### Community 196 - "RejectedError"
Cohesion: 0.33
Nodes (3): RejectedError, Result, TestRejectedErrorText()

### Community 197 - "newOAuthTokenServer"
Cohesion: 0.47
Nodes (5): newOAuthConfig(), newOAuthTokenServer(), TestGetOAuthTokenIsCachedAcrossConcurrentRequests(), TestOAuthTokenCacheIsSharedAcrossClones(), TestSetAuthHeaderOAuthReFetchesToken()

### Community 198 - "catalogen/legacy_test.go"
Cohesion: 0.53
Nodes (5): buildLegacy(), TestLegacyErrors(), TestLegacyFixtureBuild(), TestLegacyHelpEscapes(), TestLegacyValueAndSourceForms()

### Community 199 - "TestEveryLeafTypeIsKnown"
Cohesion: 0.53
Nodes (5): enumValues(), numberSpecFor(), TestEnumValuesUnknownType(), TestEveryLeafTypeIsKnown(), numberSpec

### Community 200 - "scrapeTarget"
Cohesion: 0.60
Nodes (5): brokerKind, scrapeTarget, targetRegistration, buildScrapeTargets(), targetWithoutV1Alias()

### Community 201 - "show standard-domain-certificate-authority"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show standard-domain-certificate-authority

## Knowledge Gaps
- **6 isolated node(s):** `TOKEN`, `REALM`, `TOKEN`, `NO_COLOR`, `TOKEN` (+1 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 621 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **15 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `SEMP v1 show command catalog` connect `catalog.go` to `CATALOG.md`?**
  _High betweenness centrality (0.231) - this node is a cross-community bridge._
- **What connects `TOKEN`, `REALM`, `TOKEN` to the rest of the system?**
  _6 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `dispatch_golden_test.go` be split into smaller, more focused modules?**
  _Cohesion score 0.098650686885981 - nodes in this community are weakly interconnected._
- **Why does `Load()` connect `plans_test.go` to `dispatch_golden_test.go`, `testing.T`, `replyfixture_test.go`, `run`, `encode.go`, `flatten/helper_test.go`, `Catalog`, `testShowRequest`, `draft_test.go`, `catalog.go`?**
  _High betweenness centrality (0.091) - this node is a cross-community bridge._
- **Should `drain` be split into smaller, more focused modules?**
  _Cohesion score 0.1 - nodes in this community are weakly interconnected._
- **Why does `catalog.json` connect `catalog.go` to `plans_test.go`?**
  _High betweenness centrality (0.091) - this node is a cross-community bridge._
- **Should `Output` be split into smaller, more focused modules?**
  _Cohesion score 0.06557377049180328 - nodes in this community are weakly interconnected._