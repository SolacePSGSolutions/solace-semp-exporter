# Graph Report - solace-semp-exporter  (2026-12-20)

## Corpus Check
- 254 files · ~320,562 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 24 file(s) not represented in the graph (top: (none) 8, .xsd 4, .bru 4)

## Summary
- 1906 nodes · 5441 edges · 149 communities (139 shown, 10 thin omitted)
- Extraction: 84% EXTRACTED · 16% INFERRED · 0% AMBIGUOUS · INFERRED: 855 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `99034c7f`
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
- generated_test.go
- encode.go
- spec
- Request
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
- GrammarNode
- healthcheck
- ulimits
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
- showcmd/request.go
- invalidf
- testEngine
- slots.go
- slots_test.go
- allow.go
- lineWriter
- main
- regression_test.go
- version_test.go
- AsyncFetcher
- Get-Log
- canonical
- allow_test.go
- sync.Mutex
- oAuthTokenCache

## God Nodes (most connected - your core abstractions)
1. `Semp` - 74 edges
2. `PrometheusMetric` - 67 edges
3. `GrammarNode` - 59 edges
4. `Platform` - 36 edges
5. `ReplyNode` - 36 edges
6. `semp1Escape()` - 33 edges
7. `with` - 33 edges
8. `fetchSemp1Pages()` - 29 edges
9. `metricBuilder` - 28 edges
10. `Command` - 26 edges

## Surprising Connections (you probably didn't know these)
- `Request grammar (software and appliance)` --references--> `index`  [INFERRED]
  docs/catalog/client.md → internal/showcmd/resolve.go
- `catalog.json` --references--> `Load()`  [INFERRED]
  docs/CATALOG.md → internal/catalog/catalog.go
- `Request grammar (software)` --references--> `entry`  [INFERRED]
  docs/catalog/message-vpn.md → internal/catalog/catalogen/overrides.go
- `How the catalog is derived` --references--> `index`  [INFERRED]
  docs/CATALOG.md → internal/showcmd/resolve.go
- `Metrics (software)` --references--> `owner`  [INFERRED]
  docs/catalog/message-vpn.md → internal/catalog/catalogen/metrics.go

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

## Communities (149 total, 10 thin omitted)

### Community 0 - "dispatch_golden_test.go"
Cohesion: 0.09
Nodes (16): firstNonEmpty(), TestFirstNonEmpty(), parseCertTextCN(), TestParseCertTextCN(), mapItems(), queryEscape(), equalUnordered(), TestMapItems() (+8 more)

### Community 1 - "golden_test.go"
Cohesion: 0.06
Nodes (59): 1. Technology Stack, 2. Project Structure, 3. Coding Standards & Conventions, 4. Scrape Handlers & SEMP Access, 5. Adding a Metric or Scrape Target, 7. Project-Specific Patterns & Invariants, 8. Example, graphify (+51 more)

### Community 2 - "go_pkg_testing"
Cohesion: 0.10
Nodes (34): alarmReply(), TestDiskAndAlarmFailurePaths(), TestGetAlarmSemp1ReportsPresence(), TestGetDiskSemp1EmitsPerMountMetrics(), TestGetDiskSemp1NoDisksEmitsNothing(), TestGetDiskSemp1UnparsablePercentFallsBackToZero(), metricValuesByFQName(), newSempReplyingWith() (+26 more)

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
Cohesion: 0.09
Nodes (40): applyJitter(), authenticate(), hasVaultEnv(), lookupTokenRenewability(), maybeStartTokenRenewal(), newHashicorpBackend(), nextRenewalRetryDelay(), parseTokenRenewability() (+32 more)

### Community 9 - "with"
Cohesion: 0.07
Nodes (30): with, build-args, cache-from, cache-to, context, exit-code, fetch-depth, file (+22 more)

### Community 10 - "doHandle"
Cohesion: 0.20
Nodes (11): newMockBroker(), TestConcurrentScrapesDoNotLeakCredentials(), scrapeUp(), TestDoHandleEndToEnd(), TestDoHandleExporterAuthProtectsEndpoint(), doHandle(), resolveRequestConfig(), TestResolveRequestConfig() (+3 more)

### Community 11 - "testing.T"
Cohesion: 0.08
Nodes (36): wantError(), TestLoadOverrides(), TestLoadOverridesErrors(), TestMatchPath(), TestOverrideLineErrors(), TestTokenize(), TestAcceptsValue(), TestBuildWildcardFailures() (+28 more)

### Community 12 - "updates"
Cohesion: 0.11
Nodes (18): update-types, prefix, patterns, update-types, actions-minor, docker-images, go-minor, dependency-name (+10 more)

### Community 13 - "exporter_proxy"
Cohesion: 0.12
Nodes (16): exporter_proxy, cpuMax, cpuMin, hostname, imageVersion, memoryMax, memoryMin, useCache (+8 more)

### Community 14 - "ReplyNode"
Cohesion: 0.06
Nodes (56): ReplyNode, constEntry, entry, labelEntry, metricBuilder, overrides, owner, pathEntry (+48 more)

### Community 15 - "generated_test.go"
Cohesion: 0.05
Nodes (70): 6. Testing, LeafKind, Options, platformInput, replySchema, requestSchema, schemaDoc, xnode (+62 more)

### Community 16 - "encode.go"
Cohesion: 0.12
Nodes (38): Label, LabelRole, NodeKind, wireCatalog, wireCommand, wireCommandHeader, wireExcluded, wireGrammar (+30 more)

### Community 17 - "spec"
Cohesion: 0.13
Nodes (14): apiVersion, kind, metadata, name, name, port, protocol, targetPort (+6 more)

### Community 18 - "Request"
Cohesion: 0.13
Nodes (7): checkCookieShape(), keywordText(), scopeElements(), cookieNode, PageLimitError, Pager, Request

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
Cohesion: 0.17
Nodes (9): doHandleAsync(), AuthType, Config, TestGetOAuthTokenNilCacheReturnsError(), TestIssuerPrefixedToken(), TestSetAuthHeaderBasic(), NewExporter(), TestGetVersionSemp1UnreachableBrokerIsUnrecoverable() (+1 more)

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
Cohesion: 0.10
Nodes (30): Metric, MetricKind, PolicyClass, Schema, State, catalog.json, Commands, How the catalog is derived (+22 more)

### Community 28 - "prometheus_exporter"
Cohesion: 0.17
Nodes (12): context, dockerfile, oauth_checker, condition, build, depends_on, entrypoint, hostname (+4 more)

### Community 29 - "solbroker"
Cohesion: 0.17
Nodes (12): keycloak, condition, solbroker, depends_on, env_file, hostname, image, networks (+4 more)

### Community 30 - "catalogen_test.go"
Cohesion: 0.22
Nodes (19): metricRow, buildFixture(), grammarOutline(), metricRows(), TestBuildFailures(), TestBuildGrammarAndPolicy(), TestBuildInfoNameOverride(), TestBuildJoinsErrors() (+11 more)

### Community 31 - "docs.go"
Cohesion: 0.16
Nodes (23): Catalog, Excluded, cell(), constraints(), dedupSorted(), distinctMetrics(), intText(), keywordSummary() (+15 more)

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
Nodes (16): Command, Grammar, Platform, Reply, TestLookups(), commandDocs(), forbiddenf(), command() (+8 more)

### Community 36 - "HashiCorp Vault setup sample"
Cohesion: 0.14
Nodes (14): Backends, Config examples, 🛠 Custom Endpoint Aliases (INI Config), Dynamic secrets, 💡 Examples, HashiCorp Vault setup sample, KV layout, Per-request backend override (+6 more)

### Community 37 - "GrammarNode"
Cohesion: 0.36
Nodes (10): Policy, TestStronger(), matchSegments(), applyPolicy(), atLeast(), globMatch(), policyRank(), propagatePolicy() (+2 more)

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
Cohesion: 0.22
Nodes (6): Metrics (software and appliance), Request grammar (software and appliance), show acl-profile, Metrics (software and appliance), Request grammar (software and appliance), show standard-domain-certificate-authority

### Community 55 - "GrammarNode"
Cohesion: 0.35
Nodes (16): GrammarNode, TestPropagatePolicy(), walkGrammar(), choice(), cursor(), grammar(), kw(), paging() (+8 more)

### Community 56 - "healthcheck"
Cohesion: 0.60
Nodes (5): retries, start_period, test, healthcheck, healthcheck

### Community 57 - "ulimits"
Cohesion: 0.40
Nodes (5): hard, soft, ulimits, memlock, nofile

### Community 64 - "ValueType"
Cohesion: 0.21
Nodes (9): ValueType, bigText(), bound(), checkInteger(), checkValue(), integerRange(), TestCatalogTypesAreSupported(), TestCheckValue() (+1 more)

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
Cohesion: 0.13
Nodes (24): checkValues(), combine(), editDistance(), freeze(), indexGrammar(), introducedParam(), isPagingSequence(), keywordPath() (+16 more)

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

### Community 132 - "showcmd/request.go"
Cohesion: 0.26
Nodes (6): writeCookie(), TestTokenWriter(), validXMLName(), writeElements(), writePaging(), tokenWriter

### Community 133 - "invalidf"
Cohesion: 0.14
Nodes (21): NewAliasTable(), parseAlias(), splitPlaceholders(), invalidf(), Classify(), checkName(), checkText(), isXMLChar() (+13 more)

### Community 134 - "testEngine"
Cohesion: 0.13
Nodes (23): TestAliasExpandErrors(), TestAliasTable(), TestNewAliasTableErrors(), TestFollowUp(), TestFollowUpRefused(), TestPager(), realCatalog(), testEngine() (+15 more)

### Community 135 - "slots.go"
Cohesion: 0.42
Nodes (9): grammarParam, acceptsValue(), applyWildcards(), checkWildcard(), grammarParams(), paramPath(), positionalSlots(), requiredKeywords() (+1 more)

### Community 136 - "slots_test.go"
Cohesion: 0.54
Nodes (7): gChoice(), gKeyword(), gParam(), gSeq(), TestBuildSlotsAndWildcards(), TestGrammarParams(), TestPositionalSlots()

### Community 137 - "allow.go"
Cohesion: 0.23
Nodes (8): allowSuggestion(), eachNode(), elementDiagnosis(), gatedTarget(), targetElement(), walkGrammar(), AllowList, Error

### Community 139 - "main"
Cohesion: 0.33
Nodes (5): TestParseDataSources(), logDataSource(), main(), parseDataSources(), ListenAndServeTLS()

### Community 140 - "regression_test.go"
Cohesion: 0.38
Nodes (8): differsOnlyBy(), goldenRPC(), readAliasGolden(), readAliasINI(), readLines(), TestLegacyAliasRegression(), aliasException, aliasGolden

### Community 141 - "version_test.go"
Cohesion: 0.36
Nodes (8): NewCollector(), TestCollectorEmitsExactlyOneSeries(), TestCollectorExposesBuildInfo(), TestCollectorIsRegisterable(), TestFallbacksWhenNotInjected(), TestStringCarriesAllThreeStamps(), TestStringFallbacksWhenNotInjected(), withBuildInfo()

### Community 142 - "AsyncFetcher"
Cohesion: 0.36
Nodes (5): AsyncFetcher, NewAsyncFetcher(), readMetrics(), TestDeprecateAllAndDeleteDeprecated(), TestNewAsyncFetcher()

### Community 143 - "Get-Log"
Cohesion: 0.40
Nodes (6): Add-LogText(), Get-Log(), Get-Now(), Set-LogText(), Start-TaskLog(), Write-Finish()

### Community 144 - "canonical"
Cohesion: 0.50
Nodes (3): escapeValue(), writeParts(), canonical()

### Community 145 - "allow_test.go"
Cohesion: 0.67
Nodes (3): NewAllowList(), TestNewAllowList(), TestNewAllowListErrors()

### Community 148 - "sync.Mutex"
Cohesion: 0.40
Nodes (4): dispatchBroker, newDispatchBroker(), fakeBroker, mockBroker

## Knowledge Gaps
- **6 isolated node(s):** `TOKEN`, `REALM`, `TOKEN`, `NO_COLOR`, `TOKEN` (+1 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 476 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **10 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `SEMP v1 show command catalog` connect `catalog.go` to `CATALOG.md`?**
  _High betweenness centrality (0.234) - this node is a cross-community bridge._
- **What connects `TOKEN`, `REALM`, `TOKEN` to the rest of the system?**
  _6 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `dispatch_golden_test.go` be split into smaller, more focused modules?**
  _Cohesion score 0.08984411903637222 - nodes in this community are weakly interconnected._
- **Why does `How the catalog is derived` connect `catalog.go` to `resolve.go`?**
  _High betweenness centrality (0.132) - this node is a cross-community bridge._
- **Should `golden_test.go` be split into smaller, more focused modules?**
  _Cohesion score 0.058353002884867555 - nodes in this community are weakly interconnected._
- **Why does `6. Testing` connect `generated_test.go` to `golden_test.go`?**
  _High betweenness centrality (0.107) - this node is a cross-community bridge._
- **Should `go_pkg_testing` be split into smaller, more focused modules?**
  _Cohesion score 0.10420168067226891 - nodes in this community are weakly interconnected._