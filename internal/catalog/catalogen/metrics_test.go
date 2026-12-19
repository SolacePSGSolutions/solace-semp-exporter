package catalogen

import (
	"reflect"
	"slices"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

func TestInferUnit(t *testing.T) {
	tests := []struct {
		name, unit, rest string
	}{
		{"current-ingress-byte-rate-per-second", "By/s", "current-ingress-byte-rate"},
		{"total-bytes-per-second", "By/s", "total"},
		{"average-ingress-rate-per-minute", "{message}/min", "average-ingress-rate"},
		{"egress-byte-rate-per-minute", "By/min", "egress-byte-rate"},
		{"egress-bytes-per-minute", "", "egress-bytes-per-minute"},
		{"spooled-msgs", "{message}", "spooled-msgs"},
		{"total-messages", "{message}", "total-messages"},
		{"current-spool-usage-in-mb", "MBy", "current-spool-usage"},
		{"max-message-size-in-kb", "KiBy", "max-message-size"},
		{"quota-in-KB", "KiBy", "quota"},
		{"spool-usage-mb", "MBy", "spool-usage"},
		{"rx-bytes", "By", "rx"},
		{"usage-percentage", "%", "usage"},
		{"utilization-percent", "%", "utilization"},
		{"timeout-in-seconds", "s", "timeout"},
		{"uptime-secs", "", "uptime-secs"},
		{"interval-sec", "s", "interval"},
		{"retry-s", "s", "retry"},
		{"latency-ms", "ms", "latency"},
		{"latency-us", "us", "latency"},
		{"latency-ns", "ns", "latency"},
		{"idle-minutes", "min", "idle"},
		{"age-hours", "h", "age"},
		{"age-days", "d", "age"},
		{"load-avg-1-min", "", "load-avg-1-min"},
		{"bytes", "", "bytes"},
		{"-msgs", "", "-msgs"},
		{"window", "", "window"},
	}
	for _, tt := range tests {
		unit, rest := inferUnit(tt.name)
		if unit != tt.unit || rest != tt.rest {
			t.Errorf("inferUnit(%q) = %q, %q; want %q, %q", tt.name, unit, rest, tt.unit, tt.rest)
		}
	}
	for _, u := range unitSuffixes() {
		if !catalog.ValidUnit(u.unit) {
			t.Errorf("unit %q of %s cannot be rendered", u.unit, u.suffix)
		}
	}
}

func TestIsPlural(t *testing.T) {
	tests := []struct {
		container, row string
		want           bool
	}{
		{"queues", "queue", true},
		{"addresses", "address", true},
		{"entries", "entry", true},
		{"remote-message-vpn-list", "remote-message-vpn", true},
		{"info", "queue", false},
		{"key", "ky", false},
	}
	for _, tt := range tests {
		if got := isPlural(tt.container, tt.row); got != tt.want {
			t.Errorf("isPlural(%q, %q) = %v, want %v", tt.container, tt.row, got, tt.want)
		}
	}
}

// row builds a reply row whose children are text leaves, except names prefixed with '#' (numbers), '+' (repeated text
// leaves) and '/' (a container holding a message-vpn leaf).
func row(name string, kids ...string) *catalog.ReplyNode {
	n := &catalog.ReplyNode{Name: name, Row: true}
	for _, k := range kids {
		c := &catalog.ReplyNode{Name: k, Leaf: catalog.Text, Parent: n}
		switch k[0] {
		case '#':
			c.Name, c.Leaf = k[1:], catalog.Number
		case '+':
			c.Name, c.Row = k[1:], true
		case '/':
			c.Name, c.Leaf = k[1:], ""
			c.Children = []*catalog.ReplyNode{{Name: "message-vpn", Leaf: catalog.Text, Parent: c}}
		}
		n.Children = append(n.Children, c)
	}
	return n
}

func TestHeuristicKey(t *testing.T) {
	tests := []struct {
		row           *catalog.ReplyNode
		source, label string
	}{
		{row("queue", "#count", "name", "queue-name"), "name", "queue_name"},
		{row("queue", "queue-name", "queue"), "queue-name", "queue_name"},
		{row("topic", "topic", "x-name"), "topic", "topic_name"},
		{row("remote-node", "node-name", "remote-name"), "node-name", "remote_node_name"},
		{row("ldap-server", "#index", "#id"), "index", "ldap_server_index"},
		{row("flow", "#number"), "number", "flow_number"},
		{row("egress-flow-stat", "#stat-id", "#flow-index"), "stat-id", "egress_flow_stat_id"},
		{row("entry", "owner-name", "vpn-name", "#n"), "", ""}, // a lone other -name leaf is left to labels.txt
		{row("topic-info", "topic", "topic-type"), "topic", "topic"},
		{row("power-module", "power-module-number", "status"), "power-module-number", "power_module_number"},
		{row("link", "link-id", "index"), "index", "link_index"},
		{row("entry", "a-name", "b-name"), "", ""},
		{row("entry", "vpn-name"), "", ""},
		{row("entry", "+name"), "", ""},
		{row("entry", "#size"), "", ""},
	}
	for _, tt := range tests {
		source, label := heuristicKey(tt.row)
		if source != tt.source || label != tt.label {
			t.Errorf("heuristicKey(%s %v) = %q, %q; want %q, %q", tt.row.Name, leafNames(tt.row), source, label, tt.source, tt.label)
		}
	}
}

func TestScopeSources(t *testing.T) {
	tests := []struct {
		row  *catalog.ReplyNode
		want []string
	}{
		{row("q", "message-vpn", "vpn-name"), []string{"vpn-name", "message-vpn"}},
		{row("q", "/info", "msg-vpn-name"), []string{"msg-vpn-name", "info/message-vpn"}},
		{row("q", "+message-vpn", "#vpn-name"), nil},
		{row("q", "name"), nil},
	}
	for _, tt := range tests {
		if got := scopeSources(tt.row); !slices.Equal(got, tt.want) {
			t.Errorf("scopeSources(%v) = %q, want %q", leafNames(tt.row), got, tt.want)
		}
	}
}

func TestLookup(t *testing.T) {
	r := row("q", "name", "/info")
	leaf := r.Child("name")
	tests := []struct {
		node *catalog.ReplyNode
		rel  string
		want *catalog.ReplyNode
	}{
		{r, "name", leaf},
		{r, "info/message-vpn", r.Child("info").Child("message-vpn")},
		{r, "info", nil},
		{r, "nope/x", nil},
		{r, selfPath, nil},
		{leaf, selfPath, leaf},
	}
	for _, tt := range tests {
		if got := lookup(tt.node, tt.rel); got != tt.want {
			t.Errorf("lookup(%s, %q) = %v, want %v", tt.node.Name, tt.rel, got, tt.want)
		}
	}
	if got := leafNames(&catalog.ReplyNode{}); !slices.Equal(got, []string{"(none)"}) {
		t.Errorf("leafNames of an empty node = %q", got)
	}
}

func TestMergeable(t *testing.T) {
	m := func(otlp string, labels ...string) *catalog.Metric {
		return &catalog.Metric{OTLPName: otlp, Kind: catalog.Gauge, Labels: labels}
	}
	tests := []struct {
		name string
		g    []recorded
		want bool
	}{
		{"distinct consts", []recorded{{m: m("a", "l"), consts: "r=1"}, {m: m("a", "l"), consts: "r=2"}}, true},
		{"same consts", []recorded{{m: m("a", "l"), consts: "r=1"}, {m: m("a", "l"), consts: "r=1"}}, false},
		{"no consts", []recorded{{m: m("a", "l"), consts: ""}, {m: m("a", "l"), consts: ""}}, false},
		{"labels differ", []recorded{{m: m("a", "l"), consts: "r=1"}, {m: m("a", "k"), consts: "r=2"}}, false},
		{"names differ", []recorded{{m: m("a", "l"), consts: "r=1"}, {m: m("b", "l"), consts: "r=2"}}, false},
		{"kinds differ", []recorded{{m: m("a"), consts: "r=1"}, {m: &catalog.Metric{OTLPName: "a", Kind: catalog.Counter}, consts: "r=2"}}, false},
		{"units differ", []recorded{{m: m("a"), consts: "r=1"}, {m: &catalog.Metric{OTLPName: "a", Kind: catalog.Gauge, Unit: "s"}, consts: "r=2"}}, false},
		{"info differs", []recorded{{m: m("a"), consts: "r=1"}, {m: &catalog.Metric{OTLPName: "a", Kind: catalog.Gauge, Info: true}, consts: "r=2"}}, false},
	}
	for _, tt := range tests {
		if got := mergeable(tt.g); got != tt.want {
			t.Errorf("%s: mergeable = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestLabelSafeAndOTLPName(t *testing.T) {
	if got := labelSafe("info/message-vpn.x"); got != "info_message_vpn_x" {
		t.Errorf("labelSafe = %q", got)
	}
	if got := otlpName([]string{"queue", "spool-usage"}); got != "solace.queue.spool_usage" {
		t.Errorf("otlpName = %q", got)
	}
}

// TestRowNamedByItsVPN covers a row whose heuristic key is its VPN leaf: vpn_name alone identifies it.
func TestRowNamedByItsVPN(t *testing.T) {
	rs, err := parseReply(t, replyXSD("", `<xs:element name="vpns"><xs:complexType><xs:sequence>
<xs:element name="message-vpn" maxOccurs="unbounded"><xs:complexType><xs:sequence>
<xs:element name="message-vpn" type="xs:string"/><xs:element name="up" type="xs:boolean"/>
</xs:sequence></xs:complexType></xs:element>
</xs:sequence></xs:complexType></xs:element>`))
	if err != nil {
		t.Fatal(err)
	}
	root := rs.commands["vpns"]
	b := newMetricBuilder(&overrides{used: map[string]bool{}}, catalog.Software)
	if err := b.command(root, rs.branch, rs.choice[root]); err != nil {
		t.Fatal(err)
	}
	row := root.Child("message-vpn")
	want := []catalog.Label{{Name: vpnLabel, Role: catalog.ScopeLabel, From: []string{"message-vpn"}}}
	if !reflect.DeepEqual(row.Labels, want) {
		t.Errorf("labels = %+v, want %+v", row.Labels, want)
	}
	if m := row.Child("up").Metric; m.OTLPName != "solace.vpns.message_vpn.up" || !slices.Equal(m.Labels, []string{vpnLabel}) {
		t.Errorf("metric = %+v", m)
	}
}

func TestEndsInInfo(t *testing.T) {
	tests := map[string]bool{"solace.kerberos.info": true, "solace.x.topic_info": true, "solace.x.information": false,
		"solace.x": false, "": false}
	for name, want := range tests {
		if got := endsInInfo(name); got != want {
			t.Errorf("endsInInfo(%q) = %v, want %v", name, got, want)
		}
	}
}
