package catalog

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestPromName(t *testing.T) {
	tests := []struct {
		otlp, unit string
		kind       MetricKind
		want       string
	}{
		{"solace.queue.spool_usage", "%", Gauge, "solace_queue_spool_usage_percent"},
		{"solace.client.stats.rx", "By", Counter, "solace_client_stats_rx_bytes_total"},
		{"solace.client.rx_msgs", "{message}", Counter, "solace_client_rx_msgs_total"},
		{"solace.client.rate", "{message}/s", Gauge, "solace_client_rate_per_second"},
		{"solace.client.rate", "By/s", Gauge, "solace_client_rate_bytes_per_second"},
		{"solace.client.rate", "{message}/min", Gauge, "solace_client_rate_per_min"},
		{"solace.client.rate", "1/s", Gauge, "solace_client_rate_per_second"},
		{"solace.x.used", "1", Gauge, "solace_x_used_ratio"},
		{"solace.x.ratio", "1", Gauge, "solace_x_ratio"},
		{"solace.x.used", "1", Counter, "solace_x_used_total"},
		{"solace.x.uptime_seconds", "s", Gauge, "solace_x_uptime_seconds"},
		{"solace.x.requests_total", "", Counter, "solace_x_requests_total"},
		{"solace.x-y", "", Gauge, "solace_x_y"},
		{"solace.x", "furlong", Gauge, "solace_x_furlong"},
		{"solace.x", "By/furlong", Gauge, "solace_x_bytes_per_furlong"},
		{"solace.x", "By/{x}", Gauge, "solace_x_bytes"},
		{"solace.x", "By/", Gauge, "solace_x_bytes"},
		{"seconds", "s", Gauge, "seconds"},
		// Upstream otlptranslator cases: unit words found as any token, every total token, collapsed separators.
		{"solace.x.bytes_sent", "By", Gauge, "solace_x_bytes_sent"},
		{"solace.x.total_rx", "", Counter, "solace_x_rx_total"},
		{"solace.x.total_total", "By", Counter, "solace_x_bytes_total"},
		{"solace.x__y", "", Gauge, "solace_x_y"},
		{"solace.x.ratio_used", "1", Gauge, "solace_x_used_ratio"},
		{"solace.x", "kBy", Gauge, "solace_x_kilobytes"},
		{"solace.x.per_second", "1/s", Gauge, "solace_x_per_second_per_second"},
		{"solace.x", "{a}", Gauge, "solace_x"},
		{"solace.x.seconds_total", "s", Counter, "solace_x_seconds_total"},
		{"solace.x", "m/m", Gauge, "solace_x_meters_per_minute"},
		{"solace.x.rate", "By/s", Counter, "solace_x_rate_bytes_per_second_total"},
		{"1x", "", Gauge, "_1x"},
		{"solace.x", "/s", Gauge, "solace_x_per_second"},
	}
	for _, tt := range tests {
		if got := PromName(tt.otlp, tt.unit, tt.kind); got != tt.want {
			t.Errorf("PromName(%q, %q, %s) = %q, want %q", tt.otlp, tt.unit, tt.kind, got, tt.want)
		}
	}
}

func TestUnitWords(t *testing.T) {
	words := map[string]string{"d": "days", "h": "hours", "min": "minutes", "s": "seconds", "ms": "milliseconds",
		"us": "microseconds", "ns": "nanoseconds", "By": "bytes", "KiBy": "kibibytes", "MiBy": "mebibytes",
		"GiBy": "gibibytes", "TiBy": "tebibytes", "KBy": "kilobytes", "MBy": "megabytes", "GBy": "gigabytes",
		"TBy": "terabytes", "%": "percent", "Hz": "hertz", "Cel": "celsius", "V": "volts", "A": "amperes", "W": "watts"}
	for unit, word := range words {
		if got := PromName("solace.x", unit, Gauge); got != "solace_x_"+word {
			t.Errorf("unit %s: %q, want suffix %s", unit, got, word)
		}
	}
	per := map[string]string{"s": "second", "m": "minute", "h": "hour", "d": "day", "w": "week", "mo": "month", "y": "year"}
	for unit, word := range per {
		if got := PromName("solace.x", "By/"+unit, Gauge); got != "solace_x_bytes_per_"+word {
			t.Errorf("per unit %s: %q, want suffix per_%s", unit, got, word)
		}
	}
}

func TestValidUnit(t *testing.T) {
	tests := []struct {
		unit string
		want bool
	}{
		{"", true},
		{"{message}", true},
		{"{bind.request}", true},
		{"{}", false},
		{"{a b}", false},
		{"1", true},
		{"By", true},
		{"furlong", false},
		{"By/s", true},
		{"By/min", true},
		{"{message}/m", true},
		{"By/furlong", false},
		{"x/s", false},
		{"By/{x}", true},
		{"By/MBy", true},
		{"kBy", true},
		{"m/m", true},
	}
	for _, tt := range tests {
		if got := ValidUnit(tt.unit); got != tt.want {
			t.Errorf("ValidUnit(%q) = %v, want %v", tt.unit, got, tt.want)
		}
	}
}

// sample is a small catalog in the exact catalog.json layout.
const sample = `{"format":1,
"schemas":[
{"role":"request","platform":"software","file":"a.xsd","version":"v1"}
],
"types":[
{"name":"t","base":"xs:string","minLength":1,"maxLength":4,"pattern":"^(?:a+)$","xsdPattern":"a+"}
],
"excluded":[
{"name":"debug","platform":"both","reason":"no reply schema","policy":{"class":"blocked","reason":"never","target":"debug"}}
],
"commands":[
{"name":"queue","platform":"both","grammars":[
{"platform":"both","itemSlot":"name","nodes":[
{"d":0,"kind":"keyword","name":"queue"},
{"d":1,"kind":"sequence"},
{"d":2,"kind":"param","name":"name","type":"t","default":"a"},
{"d":2,"kind":"keyword","name":"messages","min":0,"max":-1,"policy":{"class":"gated","reason":"lists","target":"*:messages"}},
{"d":2,"kind":"keyword","name":"count","min":0,"policy":{"class":"blocked","reason":"paging","target":"*:count","paging":true}}
]}
],"replies":[
{"platform":"software","nodes":[
{"d":0,"name":"queue"},
{"d":1,"name":"queue","row":true,"labels":[{"name":"queue_name","role":"key","from":["name"]},{"name":"r","role":"const","value":""}]},
{"d":2,"name":"name","leaf":"string","xsd":"xs:string"},
{"d":2,"name":"spooled-msgs","leaf":"number","xsd":"xs:long","metric":{"otlp":"solace.queue.spooled_msgs","prom":"solace_queue_spooled_msgs_total","unit":"{message}","kind":"counter","labels":["queue_name","r"]}},
{"d":2,"name":"status","leaf":"string","xsd":"xs:string","enum":["Up","Down"],"metric":{"otlp":"solace.queue.status","prom":"solace_queue_status","kind":"gauge","labels":["queue_name","r"],"states":[{"text":"Up","value":1}]}}
]},
{"platform":"appliance","nodes":[
{"d":0,"name":"queue","info":{"otlp":"solace.queue.info","prom":"solace_queue_info","kind":"gauge","labels":["v"],"text":[{"name":"v","role":"text","from":["v"]}]}},
{"d":1,"name":"v","leaf":"string","xsd":"xs:string"}
]}
]}
]}
`

func TestParseEncodeRoundTrip(t *testing.T) {
	c, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Encode(c)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != sample {
		t.Errorf("Encode(Parse(sample)) differs:\n%s", got)
	}
}

func TestParseKeepsEnum(t *testing.T) {
	c, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	q, _ := c.Command("queue")
	status := q.Reply(Software).Root.Child("queue").Child("status")
	if !slices.Equal(status.Enum, []string{"Up", "Down"}) {
		t.Errorf("status enum = %v, want [Up Down]", status.Enum)
	}
	if q.Reply(Software).Root.Child("queue").Child("name").Enum != nil {
		t.Error("a leaf without enumeration has none")
	}
}

func TestLookups(t *testing.T) {
	c, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Command("nope"); ok {
		t.Error("Command(nope) found")
	}
	q, ok := c.Command("queue")
	if !ok || q.Platform != Both || q.Policy.Class != Open {
		t.Fatalf("queue = %+v, %v", q, ok)
	}
	if q.Grammar(Software) != q.Grammars[0] || q.Grammar(Appliance) != q.Grammars[0] {
		t.Error("a both grammar serves both platforms")
	}
	if q.Reply(Software).Platform != Software || q.Reply(Appliance).Platform != Appliance {
		t.Error("per-platform replies")
	}
	none := &Command{}
	if none.Grammar(Software) != nil || none.Reply(Appliance) != nil {
		t.Error("a missing platform gives nil")
	}
	messages := q.Grammar(Software).Root.Children[0].Children[1]
	if messages.Min != 0 || messages.Max != Unbounded || messages.Policy.Class != Gated || messages.Policy.Target != "*:messages" {
		t.Errorf("messages = %+v", messages)
	}
	if count := q.Grammar(Software).Root.Children[0].Children[2]; !count.Policy.Paging || count.Policy.Class != Blocked ||
		messages.Policy.Paging {
		t.Errorf("count = %+v, messages = %+v", count.Policy, messages.Policy)
	}
	if g := q.Grammar(Software); g.ItemSlot != "name" || g.VPNSlot != "" || g.Root.Children[0].Children[0].Default != "a" {
		t.Errorf("slots %q/%q, default %q", g.VPNSlot, g.ItemSlot, g.Root.Children[0].Children[0].Default)
	}
	typ := q.Grammar(Software).Root.Children[0].Children[0].Type
	if typ != c.Types[0] || !typ.Regexp().MatchString("aa") || typ.Regexp().MatchString("b") || *typ.MaxLength != 4 {
		t.Errorf("type = %+v", typ)
	}
	if (&ValueType{}).Regexp() != nil {
		t.Error("a type without a pattern has no regexp")
	}
	sw := c.Metrics(Software)
	if len(sw) != 2 || sw[0].Path != "queue/queue/spooled-msgs" || sw[0].Kind != Counter || sw[1].States[0].Text != "Up" {
		t.Errorf("software metrics = %+v", sw)
	}
	ap := c.Metrics(Appliance)
	if len(ap) != 1 || !ap[0].Info || ap[0].Path != "queue" || ap[0].Text[0].From[0] != "v" {
		t.Errorf("appliance metrics = %+v", ap)
	}
	row := q.Reply(Software).Root.Child("queue")
	if row.Path() != "queue/queue" || row.Child("nope") != nil || row.Labels[1].Value != "" || row.Labels[1].Role != ConstLabel {
		t.Errorf("row = %+v", row)
	}
	if c.Excluded[0].Policy.Class != Blocked || c.Schemas[0].Version != "v1" {
		t.Errorf("excluded %+v, schemas %+v", c.Excluded, c.Schemas)
	}
	if !Both.Includes(Software) || !Software.Includes(Software) || Software.Includes(Appliance) {
		t.Error("Platform.Includes")
	}
}

func TestParseErrors(t *testing.T) {
	cmd := func(platform, grammar, reply string) string {
		return `{"format":1,"types":[{"name":"t","base":"xs:string"}],"commands":[{"name":"c","platform":"` + platform +
			`","grammars":[` + grammar + `],"replies":[` + reply + `]}]}`
	}
	okGrammar := `{"platform":"both","nodes":[{"d":0,"kind":"keyword","name":"c"}]}`
	okReply := `{"platform":"both","nodes":[{"d":0,"name":"c"}]}`
	tests := []struct {
		name, data, want string
	}{
		{"not JSON", "{", "parse catalog: unexpected end of JSON input; regenerate it"},
		{"wrong format", `{"format":2}`, "parse catalog: format 2, want 1"},
		{"bad pattern", `{"format":1,"types":[{"name":"t","pattern":"("}]}`, `parse catalog: type t: pattern "("`},
		{"bad command platform", cmd("mainframe", okGrammar, okReply), `command c: unknown platform "mainframe"`},
		{"bad grammar platform", cmd("both", `{"platform":"x","nodes":[]}`, okReply), `command c: grammar: unknown platform "x"`},
		{"bad reply platform", cmd("both", okGrammar, `{"platform":"x","nodes":[]}`), `command c: reply: unknown platform "x"`},
		{"unknown type", cmd("both", `{"platform":"both","nodes":[{"d":0,"kind":"keyword","name":"c"},{"d":1,"kind":"param","name":"p","type":"nope"}]}`, okReply),
			`both grammar: node 1: element p refers to unknown type "nope"`},
		{"empty grammar", cmd("both", `{"platform":"both","nodes":[]}`, okReply), "both grammar: empty tree"},
		{"root not at depth 0", cmd("both", okGrammar, `{"platform":"both","nodes":[{"d":1,"name":"c"}]}`),
			"both reply: node 0 has depth 1 after depth -1"},
		{"second root", cmd("both", okGrammar, `{"platform":"both","nodes":[{"d":0,"name":"c"},{"d":0,"name":"d"}]}`),
			"node 1 has depth 0 after depth 0"},
		{"depth jump", cmd("both", okGrammar, `{"platform":"both","nodes":[{"d":0,"name":"c"},{"d":2,"name":"d"}]}`),
			"node 1 has depth 2 after depth 0"},
		{"unknown command policy", strings.Replace(cmd("both", okGrammar, okReply), `"platform":"both","grammars"`,
			`"platform":"both","policy":{"class":"maybe"},"grammars"`, 1), `command c: unknown policy class "maybe"`},
		{"command policy without class", strings.Replace(cmd("both", okGrammar, okReply), `"platform":"both","grammars"`,
			`"platform":"both","policy":{"target":"c"},"grammars"`, 1), `policy without a class (target "c")`},
		{"unknown excluded policy", `{"format":1,"excluded":[{"name":"x","platform":"both","policy":{"class":"open-ish"}}]}`,
			`excluded command x: unknown policy class "open-ish"`},
		{"unknown node kind", cmd("both", `{"platform":"both","nodes":[{"d":0,"kind":"keyword","name":"c"},{"d":1,"kind":"group","name":"g"}]}`, okReply),
			`element g has unknown kind "group"`},
		{"unknown element policy", cmd("both", `{"platform":"both","nodes":[{"d":0,"kind":"keyword","name":"c"},{"d":1,"kind":"keyword","name":"k","policy":{"class":"x"}}]}`, okReply),
			`element k: unknown policy class "x"`},
		{"paging on a gated element", cmd("both", `{"platform":"both","nodes":[{"d":0,"kind":"keyword","name":"c"},{"d":1,"kind":"keyword","name":"k","policy":{"class":"gated","target":"*:k","paging":true}}]}`, okReply),
			`element k: policy class "gated" marked paging (target "*:k"); only blocked can be`},
		{"default on a keyword", cmd("both", `{"platform":"both","nodes":[{"d":0,"kind":"keyword","name":"c"},{"d":1,"kind":"keyword","name":"k","default":"*"}]}`, okReply),
			`element k has a default but is a keyword, not a param`},
		{"slot without a parameter", cmd("both", `{"platform":"both","vpnSlot":"vpn-name","nodes":[{"d":0,"kind":"keyword","name":"c"},{"d":1,"kind":"keyword","name":"vpn-name"}]}`, okReply),
			`both grammar: positional slot "vpn-name" names no parameter of the grammar`},
		{"unknown leaf kind", cmd("both", okGrammar, `{"platform":"both","nodes":[{"d":0,"name":"c"},{"d":1,"name":"l","leaf":"blob"}]}`),
			`element l has unknown leaf kind "blob"`},
		{"unknown label role", cmd("both", okGrammar, `{"platform":"both","nodes":[{"d":0,"name":"c","labels":[{"name":"x","role":"guess"}]}]}`),
			`element c: label x has unknown role "guess"`},
		{"unknown metric kind", cmd("both", okGrammar, `{"platform":"both","nodes":[{"d":0,"name":"c","leaf":"number","metric":{"otlp":"solace.c","prom":"solace_c","kind":"summary"}}]}`),
			`element c: metric solace.c has unknown kind "summary"`},
		{"unknown text label role", cmd("both", okGrammar, `{"platform":"both","nodes":[{"d":0,"name":"c","info":{"otlp":"solace.c","prom":"solace_c","kind":"gauge","text":[{"name":"t","role":"x"}]}}]}`),
			`element c: info: metric solace.c: label t has unknown role "x"`},
	}
	for _, tt := range tests {
		_, err := Parse([]byte(tt.data))
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: Parse error = %v, want %q", tt.name, err, tt.want)
		}
	}
}

func TestEncodeError(t *testing.T) {
	c := &Catalog{Format: FormatVersion, Commands: []*Command{{Name: "c", Platform: Both,
		Grammars: []*Grammar{{Platform: Both, Root: &GrammarNode{Kind: Keyword, Name: "c", Min: 1, Max: 1}}},
		Replies: []*Reply{{Platform: Both, Root: &ReplyNode{Name: "c", Leaf: Text,
			Metric: &Metric{OTLPName: "solace.c", States: []State{{Text: "x", Value: math.NaN()}}}}}}}}}
	if _, err := Encode(c); err == nil || !strings.Contains(err.Error(), "encode catalog:") {
		t.Errorf("Encode error = %v, want the NaN state rejected", err)
	}
}
