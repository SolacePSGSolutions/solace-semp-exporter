package catalogen

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

func buildFixture(t *testing.T, edits map[string]string) *catalog.Catalog {
	t.Helper()
	cat, _, err := build(fixture(t, edits))
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func TestBuildSchemasAndExclusions(t *testing.T) {
	cat := buildFixture(t, nil)
	wantSchemas := []catalog.Schema{
		{Role: "request", Platform: catalog.Software, File: requestSoftware, Version: "broker/1.0.0"},
		{Role: "reply", Platform: catalog.Software, File: replySoftware, Version: "broker/1.0.0"},
		{Role: "request", Platform: catalog.Appliance, File: requestAppliance, Version: "app/1.0.0"},
		{Role: "reply", Platform: catalog.Appliance, File: replyAppliance, Version: "app/1.0.0"},
	}
	if !reflect.DeepEqual(cat.Schemas, wantSchemas) {
		t.Errorf("schemas = %+v, want %+v", cat.Schemas, wantSchemas)
	}
	wantExcluded := []catalog.Excluded{{Name: "debug", Platform: catalog.Both, Reason: noReplyReason,
		Policy: catalog.Policy{Class: catalog.Blocked, Reason: "debug commands are never run", Target: "debug"}}}
	if !reflect.DeepEqual(cat.Excluded, wantExcluded) {
		t.Errorf("excluded = %+v, want %+v", cat.Excluded, wantExcluded)
	}
}

// TestBuildPlatformMerge pins where each fixture command exists and which grammars and replies are stored once (both)
// or per platform: client's vpn_param type differs, queue has an appliance-only keyword and reply leaf, version is
// the same everywhere, hostname and hardware exist on one platform each; reply-only is not a request command.
func TestBuildPlatformMerge(t *testing.T) {
	cat := buildFixture(t, nil)
	tests := []struct {
		name              string
		platform          catalog.Platform
		grammars, replies []catalog.Platform
	}{
		{"client", catalog.Both, []catalog.Platform{catalog.Software, catalog.Appliance}, []catalog.Platform{catalog.Both}},
		{"hardware", catalog.Appliance, []catalog.Platform{catalog.Appliance}, []catalog.Platform{catalog.Appliance}},
		{"hostname", catalog.Software, []catalog.Platform{catalog.Software}, []catalog.Platform{catalog.Software}},
		{"queue", catalog.Both, []catalog.Platform{catalog.Software, catalog.Appliance},
			[]catalog.Platform{catalog.Software, catalog.Appliance}},
		{"version", catalog.Both, []catalog.Platform{catalog.Both}, []catalog.Platform{catalog.Both}},
	}
	var names []string
	for _, c := range cat.Commands {
		names = append(names, c.Name)
	}
	if want := []string{"client", "hardware", "hostname", "queue", "version"}; !slices.Equal(names, want) {
		t.Fatalf("commands = %v, want %v", names, want)
	}
	for _, tt := range tests {
		c, _ := cat.Command(tt.name)
		var g, r []catalog.Platform
		for _, x := range c.Grammars {
			g = append(g, x.Platform)
		}
		for _, x := range c.Replies {
			r = append(r, x.Platform)
		}
		if c.Platform != tt.platform || !slices.Equal(g, tt.grammars) || !slices.Equal(r, tt.replies) {
			t.Errorf("%s: platform %s, grammars %v, replies %v; want %s, %v, %v", tt.name, c.Platform, g, r,
				tt.platform, tt.grammars, tt.replies)
		}
	}
}

func TestBuildTypes(t *testing.T) {
	cat := buildFixture(t, nil)
	var names []string
	for _, ty := range cat.Types {
		names = append(names, ty.Name)
	}
	// mode_param is used only by the excluded debug command; vpn_param differs between the platforms.
	want := []string{"count_param", "name_param", "vpn_param@appliance", "vpn_param@software", "xs:string"}
	if !slices.Equal(names, want) {
		t.Fatalf("types = %v, want %v", names, want)
	}
	name := cat.Types[1]
	if name.Pattern != `^(?:[^?]+|\*)$` || name.XSDPattern != `[^?]+|\*` || *name.MinLength != 1 || *name.MaxLength != 32 {
		t.Errorf("name_param = %+v", name)
	}
	if !name.Regexp().MatchString("q1") || name.Regexp().MatchString("q?") {
		t.Errorf("name_param pattern %s does not behave", name.Pattern)
	}
	if sw := cat.Types[3]; *sw.MinLength != 8 || *sw.MaxLength != 8 {
		t.Errorf("vpn_param@software = %+v, want length 8", sw)
	}
	if count := cat.Types[0]; count.MinInclusive != "1" || count.MaxInclusive != "1000" || count.Base != "xs:unsignedInt" {
		t.Errorf("count_param = %+v", count)
	}
}

// grammarOutline renders a grammar as kind:name{min,max}[policy] lines for comparison.
func grammarOutline(g *catalog.GrammarNode) []string {
	var out []string
	var walk func(n *catalog.GrammarNode, d int)
	walk = func(n *catalog.GrammarNode, d int) {
		s := strings.Repeat(" ", d) + string(n.Kind) + ":" + n.Name + occursText(n)
		if n.Type != nil {
			s += "<" + n.Type.Name + ">"
		}
		if n.Policy.Class != catalog.Open && n.Policy.Class != "" {
			s += "[" + string(n.Policy.Class) + ":" + n.Policy.Target + "]"
		}
		out = append(out, s)
		for _, c := range n.Children {
			walk(c, d+1)
		}
	}
	walk(g, 0)
	return out
}

func TestBuildGrammarAndPolicy(t *testing.T) {
	cat := buildFixture(t, nil)
	client, _ := cat.Command("client")
	want := []string{
		"keyword:client",
		" sequence:",
		"  param:name<name_param>",
		"  sequence:?",
		"   param:vpn-name<vpn_param@software>",
		"  choice:?",
		"   keyword:stats",
		"    sequence:",
		"     keyword:detail?",
		"   keyword:subscriptions[gated:*:subscriptions]",
		"   keyword:clear-high-water-marks[blocked:*:clear-high-water-marks]",
		"  param:topic*<xs:string>",
		"  sequence:?",
		"   keyword:count[blocked:*:count]",
		"   param:num-elements<count_param>[blocked:*:num-elements]",
	}
	if got := grammarOutline(client.Grammar(catalog.Software).Root); !slices.Equal(got, want) {
		t.Errorf("client grammar:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	queue, _ := cat.Command("queue")
	got := grammarOutline(queue.Grammar(catalog.Appliance).Root)
	wantQueue := []string{"keyword:queue", " sequence:", "  param:name<name_param>",
		"  keyword:messages?[blocked:queue:messages]", "  keyword:rates?"}
	if !slices.Equal(got, wantQueue) {
		t.Errorf("queue grammar = %q, want %q", got, wantQueue)
	}
	if p := queue.Grammar(catalog.Appliance).Root.Children[0].Children[1].Policy; p.Reason != "blocked beats gated" {
		t.Errorf("queue messages policy = %+v, want the blocked entry", p)
	}
	if p := client.Grammar(catalog.Software).Root.Children[0].Children[2].Children[1].Policy; p.Reason != "lists subscriptions" {
		t.Errorf("unquoted reason = %q, want the joined fields", p.Reason)
	}
}

// metricRow is a metric flattened for comparison.
type metricRow struct {
	prom, otlp, unit string
	kind             catalog.MetricKind
	info             bool
	labels           string
}

func metricRows(ms []*catalog.Metric) map[string]metricRow {
	out := map[string]metricRow{}
	for _, m := range ms {
		out[m.Path] = metricRow{m.PromName, m.OTLPName, m.Unit, m.Kind, m.Info, strings.Join(m.Labels, ",")}
	}
	return out
}

func TestBuildMetrics(t *testing.T) {
	cat := buildFixture(t, nil)
	client := func(router string) map[string]metricRow {
		labels := "virtual_router,client_name,vpn_name"
		return map[string]metricRow{
			router + "/enabled":                       {"solace_client_enabled", "solace.client.enabled", "", catalog.Gauge, false, labels},
			router + "/stats/rx-msgs":                 {"solace_client_stats_rx_msgs_total", "solace.client.stats.rx_msgs", "{message}", catalog.Counter, false, labels},
			router + "/stats/rx-bytes":                {"solace_client_stats_rx_bytes", "solace.client.stats.rx", "By", catalog.Gauge, false, labels},
			router + "/stats/discard-rate-per-second": {"solace_client_stats_discard_rate_per_second", "solace.client.stats.discard_rate", "{message}/s", catalog.Gauge, false, labels},
		}
	}
	q, qs := "queue/queues/queue", "queue_name,vpn_name,owner"
	common := map[string]metricRow{
		q + "/info/oper-status":                {"solace_queue_info_oper_status", "solace.queue.info.oper_status", "", catalog.Gauge, false, qs},
		q + "/info/durable":                    {"solace_queue_info_durable", "solace.queue.info.durable", "", catalog.Gauge, false, qs},
		q + "/info/uptime":                     {"solace_queue_info_uptime_seconds", "solace.queue.info.uptime", "s", catalog.Gauge, false, qs},
		q + "/info/quota-in-mb":                {"solace_queue_info_quota_megabytes", "solace.queue.info.quota", "MBy", catalog.Gauge, false, qs},
		q + "/info/usage-in-bytes":             {"solace_queue_info_usage_bytes", "solace.queue.info.usage_bytes", "By", catalog.Gauge, false, qs},
		q + "/info/usage-mb":                   {"solace_queue_info_usage_megabytes", "solace.queue.info.usage_megabytes", "MBy", catalog.Gauge, false, qs},
		q + "/subscriptions/subscription/hits": {"solace_queue_subscription_hits", "solace.queue.subscription.hits", "", catalog.Gauge, false, qs + ",topic"},
		q + "/rates/ingress-rate-per-minute":   {"solace_queue_rates_ingress_rate_per_min", "solace.queue.rates.ingress_rate", "{message}/min", catalog.Gauge, false, qs},
		q + "/spooled":                         {"solace_queue_spooled", "solace.queue.spooled", "", catalog.Gauge, false, qs},
		q + "/flow/window":                     {"solace_queue_flow_window", "solace.queue.flow.window", "", catalog.Gauge, false, qs + ",flow_id,note"}, // note: the sibling before the flow,
		"version/description":                  {"solace_version_description_info", "solace.version.description.info", "", catalog.Gauge, true, "text,build"},
		"version/description/modules/module":   {"solace_version_description_module_info", "solace.version.description.module.info", "", catalog.Gauge, true, "module_name,rev"},
		"version/description/notes/note":       {"solace_version_description_note_info", "solace.version.description.note.info", "", catalog.Gauge, true, "msg"},
		"version/counts/uptime-seconds":        {"solace_version_counts_uptime_seconds", "solace.version.counts.uptime", "s", catalog.Gauge, false, ""},
		"version/counts/sample":                {"solace_version_counts_sample", "solace.version.counts.sample", "", catalog.Gauge, false, ""},
		"version/tags/tag":                     {"solace_version_tag_info", "solace.version.tag.info", "", catalog.Gauge, true, "tag"},
		"hostname":                             {"solace_hostname_info", "solace.hostname.info", "", catalog.Gauge, true, "hostname,status"},
		"hardware/fans/fan/speed-rpm":          {"solace_hardware_fan_speed", "solace.hardware.fan.speed", "{rpm}", catalog.Gauge, false, "fan_number"},
		q + "/info/spool-usage-percentage":     {"solace_queue_info_spool_usage_percent", "solace.queue.info.spool_usage", "%", catalog.Gauge, false, qs},
	}
	for _, router := range []string{"client/primary-virtual-router/client", "client/backup-virtual-router/client", "client/client"} {
		for k, v := range client(router) {
			common[k] = v
		}
	}
	only := map[catalog.Platform][]string{
		catalog.Software:  {"hardware/fans/fan/speed-rpm", q + "/info/spool-usage-percentage"},
		catalog.Appliance: {"hostname"},
	}
	for _, p := range []catalog.Platform{catalog.Software, catalog.Appliance} {
		want := map[string]metricRow{}
		for k, v := range common {
			if !slices.Contains(only[p], k) {
				want[k] = v
			}
		}
		got := metricRows(cat.Metrics(p))
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s %s:\n got  %+v\n want %+v", p, k, got[k], w)
			}
		}
		for k := range got {
			if _, ok := want[k]; !ok {
				t.Errorf("%s: unexpected metric %s %+v", p, k, got[k])
			}
		}
	}
}

// TestBuildUnitClash pins the rule for leaves that share an OTLP name once their unit words are cut: each keeps its
// unit words, unless names.txt names it.
func TestBuildUnitClash(t *testing.T) {
	cat := buildFixture(t, map[string]string{"overrides/names.txt": fixtureFile(t, "overrides/names.txt", "unit hardware",
		"name queue/queues/queue/info/usage-mb solace.queue.info.usage\nunit hardware")})
	got := metricRows(cat.Metrics(catalog.Appliance))
	if m := got["queue/queues/queue/info/usage-in-bytes"]; m.otlp != "solace.queue.info.usage_bytes" {
		t.Errorf("usage-in-bytes = %+v, want its unit words kept", m)
	}
	if m := got["queue/queues/queue/info/usage-mb"]; m.otlp != "solace.queue.info.usage" || m.prom != "solace_queue_info_usage_megabytes" {
		t.Errorf("usage-mb = %+v, want the names.txt name", m)
	}
	for _, unit := range []struct{ unit, words string }{{"By", "bytes"}, {"By/s", "bytes_per_second"}, {"{message}", ""}, {"", ""}} {
		if got := unitWords(unit.unit); got != unit.words {
			t.Errorf("unitWords(%q) = %q, want %q", unit.unit, got, unit.words)
		}
	}
}

func TestBuildInfoNameOverride(t *testing.T) {
	cat := buildFixture(t, map[string]string{"overrides/names.txt": fixtureFile(t, "overrides/names.txt", "unit hardware",
		"name hostname solace.host.info\nunit hardware")})
	got := metricRows(cat.Metrics(catalog.Software))["hostname"]
	if got.otlp != "solace.host.info" || got.prom != "solace_host_info" || !got.info {
		t.Errorf("hostname info = %+v, want the names.txt name", got)
	}
}

func TestBuildLabelsAndInfo(t *testing.T) {
	cat := buildFixture(t, nil)
	queue, _ := cat.Command("queue")
	row := queue.Reply(catalog.Software).Root.Child("queues").Child("queue")
	wantLabels := []catalog.Label{
		{Name: "queue_name", Role: catalog.KeyLabel, From: []string{"name"}},
		{Name: "vpn_name", Role: catalog.ScopeLabel, From: []string{"info/message-vpn"}},
		{Name: "owner", Role: catalog.AttrLabel, From: []string{"info/owner"}},
	}
	if !reflect.DeepEqual(row.Labels, wantLabels) {
		t.Errorf("queue row labels = %+v, want %+v", row.Labels, wantLabels)
	}
	if !row.Child("note").Row || row.Child("spooled").Row || !row.Child("flow").Row {
		t.Error("any-order choice: leaves must not be rows, complex alternatives must")
	}
	state := row.Child("info").Child("oper-status").Metric
	wantStates := []catalog.State{{Text: "Up", Value: 1}, {Text: "Down", Value: 0}, {Text: "Not Ready", Value: -1}}
	if !reflect.DeepEqual(state.States, wantStates) {
		t.Errorf("states = %+v, want %+v", state.States, wantStates)
	}
	if got := row.Child("info").Child("mode").Enum; !reflect.DeepEqual(got, []string{"exclusive"}) {
		t.Errorf("inline enumeration = %v, want [exclusive]", got)
	}
	if row.Child("info").Child("durable").Enum != nil || row.Child("info").Child("peer").Enum != nil {
		t.Error("a yes/no boolean and a union keep no enumeration")
	}
	if row.Child("info").Child("peer").XSDType != "ip-or-name" || row.Child("info").Child("mode").XSDType != "xs:string" {
		t.Error("text leaves keep their declared type")
	}

	client, _ := cat.Command("client")
	croot := client.Reply(catalog.Both).Root
	if l := croot.Child("client").Labels[0]; l.Role != catalog.ConstLabel || l.Value != "" || l.Name != "virtual_router" {
		t.Errorf("client/client const label = %+v", l)
	}
	if l := croot.Child("primary-virtual-router").Labels; len(l) != 1 || l[0].Value != "primary" {
		t.Errorf("primary-virtual-router labels = %+v", l)
	}

	host, _ := cat.Command("hostname")
	info := host.Reply(catalog.Software).Root.Info
	wantText := []catalog.Label{{Name: "hostname", Role: catalog.TextLabel, From: []string{"hostname"}},
		{Name: "status", Role: catalog.TextLabel, From: []string{"status"}}}
	if !reflect.DeepEqual(info.Text, wantText) {
		t.Errorf("hostname info text = %+v, want %+v (boot-time is volatile)", info.Text, wantText)
	}

	version, _ := cat.Command("version")
	tag := version.Reply(catalog.Both).Root.Child("tags").Child("tag").Info
	if len(tag.Text) != 1 || tag.Text[0].From[0] != selfPath {
		t.Errorf("repeated text leaf info = %+v, want its own text as the label", tag)
	}
	if version.Reply(catalog.Both).Root.Child("tags").Info != nil {
		t.Error("a branch without text of its own must not get an info metric")
	}
}

// TestBuildScopeAndKeyEntries covers a scope entry replacing the default vpn_name detection and several key entries
// on one row.
func TestBuildScopeAndKeyEntries(t *testing.T) {
	labels := fixtureFile(t, "overrides/labels.txt", "singleton **/rates\n",
		"singleton **/rates\nscope queue/queues/queue info/owner,info/message-vpn\n"+
			"key queue/queues/queue/subscriptions/subscription topic_again topic\n")
	cat := buildFixture(t, map[string]string{"overrides/labels.txt": labels})
	queue, _ := cat.Command("queue")
	qrow := queue.Reply(catalog.Software).Root.Child("queues").Child("queue")
	wantScope := catalog.Label{Name: vpnLabel, Role: catalog.ScopeLabel, From: []string{"info/owner", "info/message-vpn"}}
	if got := qrow.Labels[1]; !reflect.DeepEqual(got, wantScope) {
		t.Errorf("queue scope label = %+v, want %+v", got, wantScope)
	}
	sub := qrow.Child("subscriptions").Child("subscription")
	wantKeys := []catalog.Label{{Name: "topic", Role: catalog.KeyLabel, From: []string{"topic"}},
		{Name: "topic_again", Role: catalog.KeyLabel, From: []string{"topic"}}}
	if len(sub.Labels) < 2 || !reflect.DeepEqual(sub.Labels[:2], wantKeys) {
		t.Errorf("subscription labels = %+v, want the keys %+v first", sub.Labels, wantKeys)
	}
}

func TestGenerateDocs(t *testing.T) {
	files, err := Generate(fixture(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	want := []string{"docs/CATALOG.md", "docs/catalog/client.md", "docs/catalog/hardware.md", "docs/catalog/hostname.md",
		"docs/catalog/queue.md", "docs/catalog/version.md", CatalogFile}
	if !slices.Equal(names, want) {
		t.Fatalf("files = %v, want %v", names, want)
	}
	index := string(files[IndexDoc])
	for _, s := range []string{
		docHeader,
		"| request | software | `semp-rpc-soltr.xsd` | `broker/1.0.0` |",
		"5 commands: 4 on software brokers, 4 on appliances.",
		"| [`client`](catalog/client.md) | both | open | `stats`, `detail`, `subscriptions`, `clear-high-water-marks`, `count` | 4 |",
		"| [`queue`](catalog/queue.md) | both | open | `messages`, `rates` | 11 |",
		"| `debug` | both | blocked (`debug`: debug commands are never run) |",
		"| `-rate-per-minute` | `{message}/min` | `-per-minute` | 1 |",
		"| `-msgs` | `{message}` | `(nothing)` | 3 |",
	} {
		if !strings.Contains(index, s) {
			t.Errorf("index does not contain %q:\n%s", s, index)
		}
	}
	client := string(files["docs/catalog/client.md"])
	for _, s := range []string{
		docHeader,
		"- Platforms: software and appliance\n- Policy: open\n",
		"## Request grammar (software)",
		"    clear-high-water-marks  [blocked]\n",
		"  topic <xs:string>*\n",
		"| `name` | `name_param` | `xs:string` | length 1..32; pattern `` ^(?:[^?]+\\|\\*)$ `` | open |",
		"| `num-elements` | `count_param` | `xs:unsignedInt` | range 1..1000 | blocked (`*:num-elements`: paging token) |",
		"| `subscriptions` | gated (`*:subscriptions`: lists subscriptions) |",
		"Positional values `(<vpn>|<item>)`: VPN filter -> `vpn-name`, item -> `name`.\n",
		"  name <name_param>  [default *]\n",
		"## Metrics (software and appliance)",
		"| `solace_client_stats_rx_msgs_total` | `solace.client.stats.rx_msgs` | `{message}` | counter | `virtual_router`, `client_name`, `vpn_name` | `client/primary-virtual-router/client/stats/rx-msgs` |",
	} {
		if !strings.Contains(client, s) {
			t.Errorf("client doc does not contain %q:\n%s", s, client)
		}
	}
	if queue := string(files["docs/catalog/queue.md"]); !strings.Contains(queue,
		"Enumerated text leaves:\n\n| Element path | Values |\n|---|---|\n| `queue/queues/queue/info/mode` | `exclusive` |\n") {
		t.Errorf("queue doc lacks the enumerated leaf:\n%s", queue)
	}
	if strings.Contains(string(files["docs/catalog/client.md"]), "Enumerated text leaves") {
		t.Error("a reply without enumerations lists none")
	}
	if !strings.Contains(string(files["docs/catalog/version.md"]), "Positional values `(<vpn>|<item>)`: VPN filter -> none (give `*`), item -> none (give `*`).") {
		t.Errorf("version doc:\n%s", files["docs/catalog/version.md"])
	}
	if host := string(files["docs/catalog/hostname.md"]); !strings.Contains(host, "| `solace_hostname_info` | `solace.hostname.info` | `-` | info | `hostname`, `status` | `hostname` |") {
		t.Errorf("hostname doc:\n%s", host)
	}
}

func TestGenerateIsDeterministic(t *testing.T) {
	opts := fixture(t, nil)
	a, err := Generate(opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Generate(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Error("two runs over the same inputs differ")
	}
}

// TestBuildFailures covers every condition the generator refuses, each with the file:line or schema path in the error.
func TestBuildFailures(t *testing.T) {
	labels := func(extra string) string {
		return fixtureFile(t, "overrides/labels.txt", "singleton **/rates\n", "singleton **/rates\n"+extra)
	}
	tests := []struct {
		name  string
		edits map[string]string
		want  []string
	}{
		{"duplicate Prometheus name within a command",
			map[string]string{"overrides/names.txt": "name queue/queues/queue/subscriptions/subscription/hits solace.queue.info.durable\n" +
				"name hardware/fans/fan/speed-rpm solace.hardware.fan.speed\n"},
			[]string{"Prometheus name solace_queue_info_durable (software) is defined by queue/queues/queue/info/durable, queue/queues/queue/subscriptions/subscription/hits",
				"OTLP name solace.queue.info.durable (appliance) is defined by", "names.txt"}},
		{"duplicate Prometheus name across commands",
			map[string]string{"overrides/names.txt": "name version/counts/uptime-seconds solace.queue.info.uptime\n" +
				"name hardware/fans/fan/speed-rpm solace.hardware.fan.speed\n"},
			[]string{"Prometheus name solace_queue_info_uptime_seconds (software) is defined by queue/queues/queue/info/uptime, version/counts/uptime-seconds"}},
		{"unit clash with one unit",
			map[string]string{replySoftware: fixtureFile(t, replySoftware, `<xs:element name="usage-mb" type="xs:unsignedInt"/>`,
				`<xs:element name="usage-mb" type="xs:unsignedInt"/><xs:element name="usage-in-mb" type="xs:int"/>`)},
			[]string{"Prometheus name solace_queue_info_usage_megabytes (software) is defined by queue/queues/queue/info/usage-mb, queue/queues/queue/info/usage-in-mb"}},
		{"duplicate label on one metric",
			map[string]string{"overrides/labels.txt": fixtureFile(t, "overrides/labels.txt", "owner          info/owner", "queue_name info/owner")},
			[]string{"has the label queue_name twice"}},
		{"repeated row without a key",
			map[string]string{"overrides/labels.txt": fixtureFile(t, "overrides/labels.txt", "key       queue/queues/queue/subscriptions/subscription  topic  topic\n", "")},
			[]string{`reply row queue/queues/queue/subscriptions/subscription (software) has no key label: add "key queue/queues/queue/subscriptions/subscription <label> <leaf>"`,
				"its leaves: topic, hits"}},
		{"repeated text leaf beside rows without a sibling entry",
			map[string]string{"overrides/labels.txt": fixtureFile(t, "overrides/labels.txt", "sibling   queue/queues/queue/flow        note           note\n", "")},
			[]string{`reply element queue/queues/queue (software) repeats the text leaf note beside the rows rates, flow`,
				`add "sibling queue/queues/queue/<row> <label> note"`}},
		{"sibling leaf declared after the row",
			map[string]string{"overrides/labels.txt": labels("sibling queue/queues/queue/rates later note\n")},
			[]string{"labels.txt:8: sibling later: note is not a leaf declared before rates in queue/queues/queue (software)"}},
		{"sibling leaf missing",
			map[string]string{"overrides/labels.txt": labels("sibling queue/queues/queue/flow gone nosuch\n")},
			[]string{"sibling gone: nosuch is not a leaf declared before flow"}},
		{"sibling names a row",
			map[string]string{"overrides/labels.txt": labels("sibling queue/queues/queue/flow sub subscriptions\n")},
			[]string{"sibling sub: subscriptions is not a leaf declared before flow"}},
		{"repeated numeric leaf without singleton",
			map[string]string{"overrides/labels.txt": fixtureFile(t, "overrides/labels.txt", "singleton version/counts/sample\n", "")},
			[]string{`reply leaf version/counts/sample (software) repeats`, `add "singleton version/counts/sample"`}},
		{"key leaf missing",
			map[string]string{"overrides/labels.txt": labels("key queue/queues/queue/flow flow nosuch,other\n")},
			[]string{"labels.txt:8: key flow: none of nosuch,other is a leaf of queue/queues/queue/flow (software); its leaves: flow-id, window"}},
		{"attr leaf missing",
			map[string]string{"overrides/labels.txt": labels("attr queue/queues/queue/flow flow info\n")},
			[]string{"labels.txt:8: attr flow: none of info is a leaf of queue/queues/queue/flow"}},
		{"scope leaf missing",
			map[string]string{"overrides/labels.txt": labels("scope queue/queues/queue info/message-vpn,info/nosuch\n")},
			[]string{"labels.txt:8: scope: info/nosuch is not a leaf of queue/queues/queue (software); its leaves: name"}},
		{"dead key candidate",
			map[string]string{"overrides/labels.txt": labels("key queue/queues/queue/flow flow flow-id,nosuch\n")},
			[]string{`labels.txt:8: "key queue/queues/queue/flow flow flow-id,nosuch": candidate leaf nosuch exists in none of the rows`}},
		{"counter on a non-numeric leaf",
			map[string]string{"overrides/counters.txt": "queue/queues/queue/info/durable\nclient/**/rx-msgs\n"},
			[]string{"counters.txt:1: queue/queues/queue/info/durable is a boolean leaf; only numeric leaves can be counters"}},
		{"entries matching nothing",
			map[string]string{
				"overrides/counters.txt": "# header\nclient/**/rx-msgs\nnosuch/path\n",
				"overrides/policy.txt":   fixtureFile(t, "overrides/policy.txt", "blocked debug", "blocked nosuch-command \"x\"\nblocked debug"),
				"overrides/states.txt":   "queue/queues/queue/info/oper-status Up=1\nqueue/queues/queue/info/durable yes=1\n",
				"overrides/volatile.txt": "hostname/boot-time\n*/nosuch\n",
				"overrides/names.txt":    "name nosuch/x solace.x\nunit nosuch/y By\nname hardware/fans/fan/speed-rpm solace.hardware.fan.speed\n",
				"overrides/labels.txt":   labels("key a/b c d\nattr a/b c d\nconst a/b c=d\nsingleton a/b\nscope a/b x\n"),
			},
			[]string{`counters.txt:3: "nosuch/path" matches no schema path; fix the path or remove the entry`,
				`policy.txt:2: "blocked nosuch-command x" matches no schema path`,
				`states.txt:2: "queue/queues/queue/info/durable yes=1" matches no schema path`,
				`volatile.txt:2: "*/nosuch" matches`, `names.txt:1: "name nosuch/x solace.x"`, `names.txt:2: "unit nosuch/y By"`,
				`labels.txt:8: "key a/b c d"`, `labels.txt:9: "attr a/b c d"`, `labels.txt:10: "const a/b c=d"`, `labels.txt:11: "singleton a/b"`,
				`labels.txt:12: "scope a/b x"`}},
		{"malformed override line",
			map[string]string{"overrides/labels.txt": labels("bogus x\n")},
			[]string{`overrides: labels.txt:8: unknown directive "bogus"`}},
		{"missing request schema", map[string]string{requestAppliance: ""}, []string{"read schema:", requestAppliance}},
		{"missing reply schema", map[string]string{replySoftware: ""}, []string{"read schema:", replySoftware}},
		{"invalid request schema",
			map[string]string{requestSoftware: fixtureFile(t, requestSoftware, `default="broker/1.0.0"`, "")},
			[]string{requestSoftware + ":", "no semp-version attribute default"}},
		{"invalid reply schema",
			map[string]string{replyAppliance: fixtureFile(t, replyAppliance, `version="app/1.0.0"`, "")},
			[]string{replyAppliance + ":", "no version attribute"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Generate(fixture(t, tt.edits))
			wantError(t, err, tt.want...)
		})
	}
}

func TestBuildJoinsErrors(t *testing.T) {
	_, err := Generate(fixture(t, map[string]string{
		"overrides/labels.txt": fixtureFile(t, "overrides/labels.txt", "singleton version/counts/sample\n", ""),
	}))
	var joined interface{ Unwrap() []error }
	if !errors.As(err, &joined) || len(joined.Unwrap()) != 2 {
		t.Fatalf("error %v: want one wrapped error per platform", err)
	}
	wantError(t, joined.Unwrap()[0], "reply leaf version/counts/sample (software) repeats")
}

func TestBuildReportsUnusedOnlyWithoutOtherErrors(t *testing.T) {
	_, err := Generate(fixture(t, map[string]string{
		"overrides/counters.txt": "client/**/rx-msgs\nnosuch/path\n",
		"overrides/labels.txt":   fixtureFile(t, "overrides/labels.txt", "singleton version/counts/sample\n", ""),
	}))
	wantError(t, err, "version/counts/sample")
	if strings.Contains(err.Error(), "nosuch/path") {
		t.Errorf("an unused entry is reported next to a schema error: %v", err)
	}
}

func TestStronger(t *testing.T) {
	gated := policyEntry{class: catalog.Gated, target: "g", reason: "gated"}
	blocked := policyEntry{class: catalog.Blocked, target: "b", reason: "blocked"}
	paging := policyEntry{class: catalog.Blocked, paging: true, target: "p", reason: "cursor"}
	open := catalog.Policy{Class: catalog.Open}
	tests := []struct {
		name string
		cur  catalog.Policy
		p    policyEntry
		want string
	}{
		{"open then gated", open, gated, "g"},
		{"unset then blocked", catalog.Policy{}, blocked, "b"},
		{"gated then blocked", catalog.Policy{Class: catalog.Gated, Target: "g0"}, blocked, "b"},
		{"gated then gated keeps the first", catalog.Policy{Class: catalog.Gated, Target: "g0"}, gated, "g0"},
		{"blocked then gated", catalog.Policy{Class: catalog.Blocked, Target: "b0"}, gated, "b0"},
		{"blocked then blocked keeps the first", catalog.Policy{Class: catalog.Blocked, Target: "b0"}, blocked, "b0"},
		{"gated then paging", catalog.Policy{Class: catalog.Gated, Target: "g0"}, paging, "p"},
		{"paging then blocked: blocked wins", catalog.Policy{Class: catalog.Blocked, Paging: true, Target: "p0"}, blocked, "b"},
		{"blocked then paging", catalog.Policy{Class: catalog.Blocked, Target: "b0"}, paging, "b0"},
		{"paging then paging keeps the first", catalog.Policy{Class: catalog.Blocked, Paging: true, Target: "p0"}, paging, "p0"},
	}
	for _, tt := range tests {
		if got := stronger(tt.cur, tt.p); got.Target != tt.want || got.Paging != (got.Target[0] == 'p') {
			t.Errorf("%s: got %+v, want target %s", tt.name, got, tt.want)
		}
	}
}

func TestWriteFilesAndStale(t *testing.T) {
	root := t.TempDir()
	files := map[string][]byte{IndexDoc: []byte("index\n"), CommandDocDir + "/a.md": []byte("a\n"), CatalogFile: []byte("{}\n")}
	stale, err := Stale(root, files)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"docs/CATALOG.md is missing", "docs/catalog/a.md is missing", CatalogFile + " is missing"}; !slices.Equal(stale, want) {
		t.Errorf("stale = %q, want %q", stale, want)
	}
	extra := filepath.Join(root, "docs", "catalog", "gone.md")
	if err := os.MkdirAll(filepath.Dir(extra), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(extra, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if stale, _ := Stale(root, files); !slices.Contains(stale, "docs/catalog/gone.md is no longer generated") {
		t.Errorf("stale = %q, want the extra doc listed", stale)
	}
	if err := WriteFiles(root, files); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(extra); !os.IsNotExist(err) {
		t.Errorf("WriteFiles kept the stale doc: %v", err)
	}
	if stale, err := Stale(root, files); err != nil || len(stale) != 0 {
		t.Errorf("after WriteFiles: stale = %q, %v; want none", stale, err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "CATALOG.md"), []byte("edited\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if stale, _ := Stale(root, files); !slices.Equal(stale, []string{"docs/CATALOG.md is outdated"}) {
		t.Errorf("stale = %q, want the edited index", stale)
	}
}

func TestWriteFilesAndStaleErrors(t *testing.T) {
	files := map[string][]byte{IndexDoc: []byte("index\n")}

	notDir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, WriteFiles(notDir, files), "write docs/CATALOG.md")

	dirInTheWay := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dirInTheWay, "docs", "CATALOG.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	wantError(t, WriteFiles(dirInTheWay, files), "write docs/CATALOG.md")
	_, err := Stale(dirInTheWay, files)
	wantError(t, err, "read docs/CATALOG.md")

	busy := t.TempDir()
	if err := os.MkdirAll(filepath.Join(busy, "docs", "catalog", "x.md", "y"), 0o755); err != nil {
		t.Fatal(err)
	}
	wantError(t, WriteFiles(busy, files), "remove stale docs/catalog/x.md")

	badGlob := filepath.Join(t.TempDir(), "a[")
	wantError(t, WriteFiles(badGlob, nil), "list docs/catalog")
	_, err = Stale(badGlob, nil)
	wantError(t, err, "list docs/catalog")
}
