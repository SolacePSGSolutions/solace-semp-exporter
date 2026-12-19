# Graph Report - solace-semp-exporter  (2026-12-20)

## Corpus Check
- 232 files · ~292,708 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 23 file(s) not represented in the graph (top: (none) 8, .xsd 4, .bru 4)

## Summary
- 1656 nodes · 4519 edges · 132 communities (124 shown, 8 thin omitted)
- Extraction: 86% EXTRACTED · 14% INFERRED · 0% AMBIGUOUS · INFERRED: 655 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `aad93fbd`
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
- resolver_test.go
- with
- doHandle
- testing.T
- updates
- exporter_proxy
- ReplyNode
- catalogen/main_test.go
- encode.go
- spec
- catalogen.go
- env
- Solace SEMP Exporter
- Contributor Covenant Code of Conduct
- github.com/prometheus/client_golang/prometheus.Desc
- Config
- services
- Submitting a Pull Request
- Exporter
- catalog.go
- prometheus_exporter
- solbroker
- catalogen_test.go
- docs.go
- image
- bruno
- handler.go
- Platform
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
- lineWriter
- healthcheck
- ulimits
- watch-nginx.sh
- prepare-broker.sh
- docker_solace-exporter-proxy/README.md
- metric_check.sh
- solace_semp_exporter
- generated_test.go
- show clock
- show interface
- show redundancy
- Get-Log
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
- show client
- show client-certificate-authority
- show client-username
- show compression
- show console
- show deferred-config
- show disk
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
- show topic-endpoint
- show topic-endpoint-template
- show transaction
- show username
- show version
- show web-manager

## God Nodes (most connected - your core abstractions)
1. `Semp` - 74 edges
2. `PrometheusMetric` - 67 edges
3. `ReplyNode` - 36 edges
4. `semp1Escape()` - 33 edges
5. `with` - 33 edges
6. `fetchSemp1Pages()` - 29 edges
7. `metricBuilder` - 28 edges
8. `Config` - 26 edges
9. `xnode` - 22 edges
10. `drain()` - 22 edges

## Surprising Connections (you probably didn't know these)
- `catalog.json` --references--> `Load()`  [INFERRED]
  docs/CATALOG.md → internal/catalog/catalog.go
- `How the catalog is derived` --references--> `PromName()`  [INFERRED]
  docs/CATALOG.md → internal/catalog/catalog.go
- `Metrics (appliance)` --references--> `owner`  [INFERRED]
  docs/catalog/message-vpn.md → internal/catalog/catalogen/metrics.go
- `Metrics (software)` --references--> `owner`  [INFERRED]
  docs/catalog/message-vpn.md → internal/catalog/catalogen/metrics.go
- `Request grammar (software)` --references--> `entry`  [INFERRED]
  docs/catalog/message-vpn.md → internal/catalog/catalogen/overrides.go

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
- 2-file cycle: `internal/catalog/catalogen/xsd.go -> internal/catalog/generated_test.go -> internal/catalog/catalogen/xsd.go`

## Communities (132 total, 8 thin omitted)

### Community 0 - "dispatch_golden_test.go"
Cohesion: 0.09
Nodes (14): parseCertTextCN(), TestParseCertTextCN(), mapItems(), queryEscape(), equalUnordered(), TestMapItems(), TestMapItemsErrorListsValidItemsInStableOrder(), TestQueryEscape() (+6 more)

### Community 1 - "golden_test.go"
Cohesion: 0.07
Nodes (50): 1. Technology Stack, 2. Project Structure, 3. Coding Standards & Conventions, 4. Scrape Handlers & SEMP Access, 5. Adding a Metric or Scrape Target, 6. Testing, 7. Project-Specific Patterns & Invariants, 8. Example (+42 more)

### Community 2 - "go_pkg_testing"
Cohesion: 0.11
Nodes (36): alarmReply(), TestDiskAndAlarmFailurePaths(), TestGetAlarmSemp1ReportsPresence(), TestGetDiskSemp1EmitsPerMountMetrics(), TestGetDiskSemp1NoDisksEmitsNothing(), TestGetDiskSemp1UnparsablePercentFallsBackToZero(), metricValuesByFQName(), newSempReplyingWith() (+28 more)

### Community 3 - "config.struct.go"
Cohesion: 0.17
Nodes (22): clearSolaceEnv(), TestParseConfigBasicAuthFromEnv(), TestParseConfigEndpointsFromIni(), TestParseConfigMissingScrapeURIFails(), TestParseConfigOAuthFromEnv(), TestParseConfigPartialOAuthFails(), iniKeyValue(), ParseConfig() (+14 more)

### Community 4 - "dev.sh"
Cohesion: 0.16
Nodes (30): c(), check_stamp(), expand(), finish(), go_test(), has_linux_docker(), host_arch(), host_os() (+22 more)

### Community 5 - "dev.ps1"
Cohesion: 0.17
Nodes (18): ConvertTo-Number(), Invoke-GoTest(), Invoke-Logged(), Invoke-Trivy(), Build-Image(), Die(), Task-build(), Task-cov() (+10 more)

### Community 6 - "steps"
Cohesion: 0.06
Nodes (30): NO_COLOR, env, name, runs-on, steps, strategy, jobs, gates (+22 more)

### Community 7 - "semp1fixture.go"
Cohesion: 0.11
Nodes (10): TestSemp1FixturesAreUpToDate(), Generate(), identName(), replyFor(), TestGenerateFillsEveryFieldWithUniqueValuesAndRepeatsTheLastListElement(), xmlTag(), element, generator (+2 more)

### Community 8 - "resolver_test.go"
Cohesion: 0.07
Nodes (47): Backends, 🛠 Custom Endpoint Aliases (INI Config), 💡 Examples, Per-request backend override, 🔐 Secret Management, applyJitter(), authenticate(), hasVaultEnv() (+39 more)

### Community 9 - "with"
Cohesion: 0.07
Nodes (30): with, build-args, cache-from, cache-to, context, exit-code, fetch-depth, file (+22 more)

### Community 10 - "doHandle"
Cohesion: 0.10
Nodes (19): newMockBroker(), TestConcurrentScrapesDoNotLeakCredentials(), scrapeUp(), TestDoHandleEndToEnd(), TestDoHandleExporterAuthProtectsEndpoint(), doHandle(), firstNonEmpty(), resolveRequestConfig() (+11 more)

### Community 11 - "testing.T"
Cohesion: 0.08
Nodes (40): newOAuthConfig(), newOAuthTokenServer(), TestGetOAuthTokenIsCachedAcrossConcurrentRequests(), TestOAuthTokenCacheIsSharedAcrossClones(), TestSetAuthHeaderOAuthReFetchesToken(), TestEveryScrapeTargetIsCharacterized(), TestEncodeMetricBool(), TestEncodeMetricMulti() (+32 more)

### Community 12 - "updates"
Cohesion: 0.11
Nodes (18): update-types, prefix, patterns, update-types, actions-minor, docker-images, go-minor, dependency-name (+10 more)

### Community 13 - "exporter_proxy"
Cohesion: 0.12
Nodes (16): exporter_proxy, cpuMax, cpuMin, hostname, imageVersion, memoryMax, memoryMin, useCache (+8 more)

### Community 14 - "ReplyNode"
Cohesion: 0.06
Nodes (58): Metric, ReplyNode, constEntry, entry, labelEntry, metricBuilder, overrides, owner (+50 more)

### Community 15 - "catalogen/main_test.go"
Cohesion: 0.07
Nodes (49): LeafKind, replySchema, requestSchema, schemaDoc, xnode, parseReply(), parseRequest(), replyXSD() (+41 more)

### Community 16 - "encode.go"
Cohesion: 0.14
Nodes (35): Label, LabelRole, NodeKind, wireCatalog, wireCommand, wireCommandHeader, wireExcluded, wireGrammar (+27 more)

### Community 17 - "spec"
Cohesion: 0.13
Nodes (14): apiVersion, kind, metadata, name, name, port, protocol, targetPort (+6 more)

### Community 18 - "catalogen.go"
Cohesion: 0.16
Nodes (20): ValueType, Options, platformInput, assemble(), build(), commandNames(), dedup(), extraDocs() (+12 more)

### Community 19 - "env"
Cohesion: 0.14
Nodes (15): env, BUILD_TARGETS, DOCKERFILE, GH_TOKEN, LATEST, NO_COLOR, PLATFORMS, REF (+7 more)

### Community 20 - "Solace SEMP Exporter"
Cohesion: 0.08
Nodes (26): Binary, Build information, Building & Testing, Command-line flags, Configuration, Contributing, Docker, Endpoint alias sections (+18 more)

### Community 21 - "Contributor Covenant Code of Conduct"
Cohesion: 0.17
Nodes (12): 1. Correction, 2. Warning, 3. Temporary Ban, 4. Permanent Ban, Attribution, Contributor Covenant Code of Conduct, Enforcement, Enforcement Guidelines (+4 more)

### Community 23 - "Config"
Cohesion: 0.13
Nodes (12): doHandleAsync(), AsyncFetcher, AuthType, Config, NewAsyncFetcher(), readMetrics(), TestDeprecateAllAndDeleteDeprecated(), TestNewAsyncFetcher() (+4 more)

### Community 24 - "services"
Cohesion: 0.15
Nodes (9): networks, solace_msg_net, services, external, oauth_check.sh script, TOKEN, REALM, prepare-keycloak.sh script (+1 more)

### Community 25 - "Submitting a Pull Request"
Cohesion: 0.17
Nodes (12): <a name="features"></a> **Do you have an ideas for a new feature or a change to an existing one?**, <a name="issue"></a> Did you find a issue?, <a name="questions"></a> Do you have questions about the source code?, <a name="submitting"></a> Did you write a patch that fixes a bug?, How to contribute, Step 1: Fork, Step 2: Branch, Step 3: Commit (+4 more)

### Community 26 - "Exporter"
Cohesion: 0.22
Nodes (9): DataSource, Exporter, collectAll(), compareGolden(), newDispatchExporter(), runDispatch(), TestGoldenDispatch(), scrapeClientMessageSpoolStats() (+1 more)

### Community 27 - "catalog.go"
Cohesion: 0.14
Nodes (22): MetricKind, State, Commands, How the catalog is derived, Left out: no reply schema, SEMP v1 show command catalog, Unit inference, addUnitTokens() (+14 more)

### Community 28 - "prometheus_exporter"
Cohesion: 0.17
Nodes (12): context, dockerfile, oauth_checker, condition, build, depends_on, entrypoint, hostname (+4 more)

### Community 29 - "solbroker"
Cohesion: 0.17
Nodes (12): keycloak, condition, solbroker, depends_on, env_file, hostname, image, networks (+4 more)

### Community 30 - "catalogen_test.go"
Cohesion: 0.20
Nodes (21): metricRow, Generate(), buildFixture(), grammarOutline(), metricRows(), TestBuildFailures(), TestBuildGrammarAndPolicy(), TestBuildInfoNameOverride() (+13 more)

### Community 31 - "docs.go"
Cohesion: 0.19
Nodes (19): cell(), constraints(), dedupSorted(), distinctMetrics(), intText(), keywordSummary(), occursText(), platformText() (+11 more)

### Community 32 - "image"
Cohesion: 0.18
Nodes (11): permissions, if, needs, outputs, permissions, runs-on, image, ref (+3 more)

### Community 33 - "bruno"
Cohesion: 0.18
Nodes (11): command, depends_on, hostname, image, networks, secrets, volumes, working_dir (+3 more)

### Community 34 - "handler.go"
Cohesion: 0.33
Nodes (4): NewHandler(), EndpointView, Handler, TemplateData

### Community 35 - "Platform"
Cohesion: 0.18
Nodes (14): Catalog, Command, Excluded, Grammar, Platform, Reply, Schema, catalog.json (+6 more)

### Community 36 - "HashiCorp Vault setup sample"
Cohesion: 0.22
Nodes (9): Config examples, Dynamic secrets, HashiCorp Vault setup sample, KV layout, Static secret caching, Token options, Token renewal, Vault env vars (+1 more)

### Community 37 - "GrammarNode"
Cohesion: 0.32
Nodes (12): GrammarNode, Policy, PolicyClass, matchSegments(), applyPolicy(), atLeast(), globMatch(), policyRank() (+4 more)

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

### Community 50 - "main"
Cohesion: 0.20
Nodes (12): TestParseDataSources(), logDataSource(), main(), parseDataSources(), ExporterAuthConfig, ListenAndServeTLS(), basicAuth(), newTestHandler() (+4 more)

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

### Community 56 - "healthcheck"
Cohesion: 0.60
Nodes (5): retries, start_period, test, healthcheck, healthcheck

### Community 57 - "ulimits"
Cohesion: 0.40
Nodes (5): hard, soft, ulimits, memlock, nofile

### Community 64 - "generated_test.go"
Cohesion: 0.57
Nodes (6): load(), replyPaths(), TestCatalogCoversCapturedReplies(), TestCatalogPins(), TestCatalogPolicyPropagation(), walk()

### Community 65 - "show clock"
Cohesion: 0.33
Nodes (5): Metrics (appliance), Metrics (software), Request grammar (appliance), Request grammar (software), show clock

### Community 66 - "show interface"
Cohesion: 0.33
Nodes (5): Metrics (appliance), Metrics (software), Request grammar (appliance), Request grammar (software), show interface

### Community 67 - "show redundancy"
Cohesion: 0.33
Nodes (5): Metrics (appliance), Metrics (software), Request grammar (appliance), Request grammar (software), show redundancy

### Community 68 - "Get-Log"
Cohesion: 0.40
Nodes (6): Add-LogText(), Get-Log(), Get-Now(), Set-LogText(), Start-TaskLog(), Write-Finish()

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

### Community 82 - "show client"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show client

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

### Community 88 - "show disk"
Cohesion: 0.50
Nodes (3): Metrics (appliance), Request grammar (appliance), show disk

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

### Community 126 - "show topic-endpoint"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show topic-endpoint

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

### Community 131 - "show web-manager"
Cohesion: 0.50
Nodes (3): Metrics (software and appliance), Request grammar (software and appliance), show web-manager

## Knowledge Gaps
- **6 isolated node(s):** `solace_semp_exporter`, `NO_COLOR`, `TOKEN`, `TOKEN`, `REALM` (+1 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 461 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **8 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `SEMP v1 show command catalog` connect `catalog.go` to `Platform`, `CATALOG.md`?**
  _High betweenness centrality (0.217) - this node is a cross-community bridge._
- **What connects `solace_semp_exporter`, `NO_COLOR`, `TOKEN` to the rest of the system?**
  _6 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `dispatch_golden_test.go` be split into smaller, more focused modules?**
  _Cohesion score 0.0919988013185496 - nodes in this community are weakly interconnected._
- **Why does `6. Testing` connect `golden_test.go` to `generated_test.go`, `catalogen.go`?**
  _High betweenness centrality (0.128) - this node is a cross-community bridge._
- **Should `golden_test.go` be split into smaller, more focused modules?**
  _Cohesion score 0.06551777674274181 - nodes in this community are weakly interconnected._
- **Why does `Load()` connect `Platform` to `generated_test.go`, `catalog.go`?**
  _High betweenness centrality (0.128) - this node is a cross-community bridge._
- **Should `go_pkg_testing` be split into smaller, more focused modules?**
  _Cohesion score 0.11470985155195682 - nodes in this community are weakly interconnected._