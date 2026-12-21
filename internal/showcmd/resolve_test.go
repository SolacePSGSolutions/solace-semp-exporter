package showcmd

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

const testPageSize = 7

// resolveRPC resolves a show value on platform p and returns its canonical form and its RPC with page size 7.
func resolveRPC(t *testing.T, e *Engine, show string, p catalog.Platform) (string, string, error) {
	t.Helper()
	req, err := e.ResolveString(show, p)
	if err != nil {
		return "", "", err
	}
	rpc, err := req.RPC(testPageSize)
	if err != nil {
		t.Fatalf("%s: RPC: %v", show, err)
	}
	return req.Canonical(), string(rpc), nil
}

func TestResolve(t *testing.T) {
	e := testEngine(t)
	tests := []struct {
		name, show, canonical, rpc string
	}{
		{"bare command", "version", "version", "<rpc><show><version/></show></rpc>"},
		{"default filled in, paging injected", "queue:stats",
			"queue:stats(name=*)",
			"<rpc><show><queue><name>*</name><stats/><count/><num-elements>7</num-elements></queue></show></rpc>"},
		{"positional slots in schema order", "queue:stats(prod*|q1)",
			"queue:stats(name=q1|vpn-name=prod*)",
			"<rpc><show><queue><name>q1</name><vpn-name>prod*</vpn-name><stats/><count/><num-elements>7</num-elements></queue></show></rpc>"},
		{"named in any order", "queue:stats(vpn-name=prod*|name=q1)", "queue:stats(name=q1|vpn-name=prod*)", ""},
		{"keywords in schema order", "queue:stats:priorities", "queue:stats:priorities(name=*)",
			"<rpc><show><queue><name>*</name><stats/><priorities/><count/><num-elements>7</num-elements></queue></show></rpc>"},
		{"keyword-named parameter", "client:stats(c1|*|client-username=svc1)",
			"client:stats(name=*|client-username=svc1|vpn-name=c1)",
			"<rpc><show><client><name>*</name><client-username/><username>svc1</username><vpn-name>c1</vpn-name><stats/><count/><num-elements>7</num-elements></client></show></rpc>"},
		{"keyword plus parameter name", "client:client-username(name=x|username=svc1)", "client(name=x|client-username=svc1)", ""},
		{"introducing keyword with a default", "client:client-username(name=x)", "client(name=x|client-username=*)",
			"<rpc><show><client><name>x</name><client-username/><username>*</username><count/><num-elements>7</num-elements></client></show></rpc>"},
		{"introduced parameter by its own name", "client:stats(name=x|username=u)",
			"client:stats(name=x|client-username=u)", ""},
		{"required introducing keyword sent with its default", "rest:stats", "rest:stats(consumer=*)",
			"<rpc><show><rest><consumer/><consumer-name>*</consumer-name><stats/></rest></show></rpc>"},
		{"required introducing keyword given its parameter", "rest:stats(consumer-name=c)", "rest:stats(consumer=c)", ""},
		{"slot the command lacks given as *", "version(*|*)", "version", "<rpc><show><version/></show></rpc>"},
		{"nested keywords, paging inside", "nest:client:detail", "nest:client:detail",
			"<rpc><show><nest><client><detail/><count/><num-elements>7</num-elements></client></nest></show></rpc>"},
		{"backtracking into the second alternative", "nest:neighbor:detail", "nest:neighbor:detail", ""},
		{"choice inside choice", "client:stats:queues(name=c)", "client:stats:queues(name=c)", ""},
		{"no paging outside the branch", "nest:ssl", "nest:ssl", "<rpc><show><nest><ssl/></nest></show></rpc>"},
		{"deepest paging spot", "cache:topics(name=x)", "cache:topics(name=x)",
			"<rpc><show><cache><name>x</name><topics/><num-elements>7</num-elements></cache></show></rpc>"},
		{"outer paging spot", "cache:detail(name=x)", "cache:detail(name=x)",
			"<rpc><show><cache><name>x</name><detail/><count/><num-elements>7</num-elements></cache></show></rpc>"},
		{"two introduced parameters stay named", "typed:pair(first=a|second=b)", "typed:pair(first=a|second=b)", ""},
		{"optional parameter left out", "typed:opt", "typed:opt", "<rpc><show><typed><opt/></typed></show></rpc>"},
		{"escaped value in canonical form", `typed(word=a|key=x\|y)`, `typed(word=a|sort-by=x\|y)`, ""},
		{"the longer alternative", "pick:a:b:x", "pick:a:b:x", "<rpc><show><pick><a/><b/><x/></pick></show></rpc>"},
		{"same element twice in the grammar", "amb:same", "amb:same", "<rpc><show><amb><same/></amb></show></rpc>"},
		{"keyword path inside a choice alternative", "client:message-spool:egress(name=c)",
			"client:message-spool:egress(name=c)", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			canon, rpc, err := resolveRPC(t, e, tt.show, catalog.Software)
			if err != nil {
				t.Fatal(err)
			}
			if canon != tt.canonical {
				t.Errorf("canonical %q, want %q", canon, tt.canonical)
			}
			if tt.rpc != "" && rpc != tt.rpc {
				t.Errorf("rpc\n%s\nwant\n%s", rpc, tt.rpc)
			}
			// The canonical form resolves to the same request.
			canon2, rpc2, err := resolveRPC(t, e, canon, catalog.Software)
			if err != nil || canon2 != canon || rpc2 != rpc {
				t.Errorf("canonical %q resolves to %q / %q, %v", canon, canon2, rpc2, err)
			}
		})
	}
}

func TestResolveErrors(t *testing.T) {
	e := testEngine(t)
	tests := []struct {
		name, show string
		p          catalog.Platform
		kind       error
		want       []string
	}{
		{"unknown command", "queu", catalog.Software, ErrInvalid, []string{`unknown show command "queu"`, "valid: queue"}},
		{"unknown command, nothing similar", "zzzzzz", catalog.Software, ErrInvalid, []string{`unknown show command "zzzzzz"`}},
		{"excluded blocked command", "debug", catalog.Software, ErrForbidden, []string{`"debug" is blocked: never run`}},
		{"blocked command", "secret", catalog.Software, ErrForbidden, []string{`"secret" is blocked: never sent`}},
		{"excluded command", "semp-api", catalog.Software, ErrInvalid, []string{"show semp-api has no reply schema"}},
		{"gated command", "log:event", catalog.Software, ErrForbidden,
			[]string{`"log" is gated (returns log lines); add log to allow in the config file`}},
		{"appliance-only command", "hardware:details", catalog.Software, ErrInvalid,
			[]string{"show hardware exists only on appliances; set isHWBroker=true"}},
		{"keyword on the other platform", "system:health", catalog.Appliance, ErrInvalid,
			[]string{`"health" in show system exists only on software brokers; set isHWBroker=false`}},
		{"unknown keyword", "queue:stat", catalog.Software, ErrInvalid,
			[]string{`unknown keyword "stat" in show queue`, "valid: stats, priorities, detail, messages"}},
		{"unknown parameter", "queue(nam=x)", catalog.Software, ErrInvalid, []string{`unknown parameter "nam"`, "valid: name"}},
		{"keyword given a value", "queue(stats=x)", catalog.Software, ErrInvalid,
			[]string{"stats is a keyword of show queue and takes no value; write it as queue:stats"}},
		{"parameter given as keyword", "queue:name", catalog.Software, ErrInvalid,
			[]string{"name is a parameter of show queue; give it as name=<value>"}},
		{"missing VPN slot", "version(prod|*)", catalog.Software, ErrInvalid,
			[]string{`show version has no VPN filter slot; give * there, not "prod"`}},
		{"missing item slot", "version(*|x)", catalog.Software, ErrInvalid, []string{"has no item slot"}},
		{"slot and named", "queue:stats(*|q|name=q)", catalog.Software, ErrInvalid,
			[]string{"parameter name is set twice: as the positional item and as name=q"}},
		{"required without default", "client:stats", catalog.Software, ErrInvalid,
			[]string{"parameter name is required in show client:stats; give name=<value>"}},
		{"required inside a branch", "typed:needs", catalog.Software, ErrInvalid,
			[]string{"parameter required is required in show typed:needs; give required=<value>"}},
		{"required introduced parameter", "rest:queues", catalog.Software, ErrInvalid,
			[]string{"parameter rdp-name is required in show rest:queues; give rdp-name=<value>"}},
		{"conflicting keywords", "queue:stats:detail", catalog.Software, ErrInvalid,
			[]string{":detail cannot be combined with :stats in show queue"}},
		{"keywords out of order", "queue:priorities:stats", catalog.Software, ErrInvalid,
			[]string{"show queue: keyword stats comes before priorities; write the keywords in schema order: " +
				"queue:stats:priorities"}},
		{"later keywords out of order", "client:client-username:queues:stats(name=c)", catalog.Software, ErrInvalid,
			[]string{"keyword stats comes before queues; write the keywords in schema order: " +
				"client:client-username:stats:queues"}},
		{"introducing keyword out of order", "client:stats:client-username(name=c)", catalog.Software, ErrInvalid,
			[]string{"keyword client-username comes before stats; write the keywords in schema order: " +
				"client:client-username:stats"}},
		{"required keyword not written", "queue:priorities", catalog.Software, ErrInvalid,
			[]string{"show queue: priorities needs stats first: queue:stats:priorities; valid: stats"}},
		{"keyword of a nested choice", "client:queues(name=c)", catalog.Software, ErrInvalid,
			[]string{"queues needs stats first: client:stats:queues; valid: stats"}},
		{"the cheapest completion", "pick:x", catalog.Software, ErrInvalid,
			[]string{"x needs c first: pick:c:x; valid: c"}},
		{"command needs keywords", "pick", catalog.Software, ErrInvalid,
			[]string{"show pick: pick needs c:x after it: pick:c:x; valid: c"}},
		{"several keywords fit first", "amb:x", catalog.Software, ErrInvalid,
			[]string{"x needs one of the listed keywords first, as in amb:a:x; valid: a, b, messages, " +
				"clear-high-water-marks"}},
		{"mandatory choice left open", "amb:replay-state", catalog.Software, ErrInvalid,
			[]string{"replay-state needs one of the listed keywords after it, as in amb:replay-state:initializing; " +
				"valid: initializing, active"}},
		{"keyword of two branches", "nest:detail", catalog.Software, ErrInvalid,
			[]string{"detail needs one of the listed keywords first, as in nest:client:detail; valid: client, neighbor"}},
		{"blocked keyword", "queue:following(idx=1)", catalog.Software, ErrForbidden,
			[]string{`"following" is blocked: paging cursor`}},
		{"blocked paging token", "queue:count", catalog.Software, ErrForbidden, []string{`"count" is blocked: paging token`}},
		{"gated keyword", "queue:subscriptions", catalog.Software, ErrForbidden,
			[]string{`"subscriptions" is gated (lists subscriptions); add subscriptions to allow`}},
		{"parameter of an unwritten keyword", "queue(name=q|topic=t)", catalog.Software, ErrInvalid,
			[]string{"topic needs subscriptions first: queue:subscriptions; valid: subscriptions"}},
		{"gated parameter", "queue:subscriptions(topic=t)", catalog.Software, ErrForbidden,
			[]string{`"subscriptions" is gated`}},
		{"unwritten gated keyword", "queue:oldest", catalog.Software, ErrInvalid,
			[]string{"oldest needs messages first: queue:messages:oldest; valid: messages"}},
		{"gated keyword path", "queue:messages:oldest", catalog.Software, ErrForbidden,
			[]string{`"messages" is gated (lists messages); add messages to allow`}},
		{"scoped gated keyword", "queue:sorted:held", catalog.Software, ErrForbidden, []string{"add queue:held to allow"}},
		{"value too long", "queue(name=" + strings.Repeat("a", 17) + ")", catalog.Software, ErrInvalid,
			[]string{"value \"aaaaaaaaaaaaaaaaa\" of name does not fit type name_t: its length 17 is outside 1..16"}},
		{"positional value checked", "queue:stats(toolongvpn|*)", catalog.Software, ErrInvalid,
			[]string{"of vpn-name does not fit type vpn_t"}},
		{"integer", "typed(level=x)", catalog.Software, ErrInvalid, []string{"of level does not fit type level_t: it is not an integer"}},
		{"enumeration", "typed(mode=medium)", catalog.Software, ErrInvalid, []string{"it is not one of fast, slow"}},
		{"pattern", "typed(word=A)", catalog.Software, ErrInvalid, []string{"it does not match the pattern [a-z*]+"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := e.ResolveString(tt.show, tt.p)
			if req != nil {
				t.Error("a request was built for a refused value")
			}
			wantErr(t, err, tt.kind, tt.want...)
		})
	}
}

func TestResolveAllowList(t *testing.T) {
	e := testEngine(t, "subscriptions", "log", "queue:held", "messages")
	for _, show := range []string{"queue:subscriptions", "queue:subscriptions(topic=t)", "log:event", "queue:sorted:held",
		"queue:messages:oldest"} {
		if _, err := e.ResolveString(show, catalog.Software); err != nil {
			t.Errorf("%s: %v", show, err)
		}
	}
	if _, err := e.ResolveString("queue:following(idx=1)", catalog.Software); !errors.Is(err, ErrForbidden) {
		t.Errorf("blocked stays blocked with an allow list: %v", err)
	}
}

func TestResolveContract(t *testing.T) {
	e := testEngine(t)
	if _, err := e.ResolveString("version", catalog.Both); err == nil || errors.Is(err, ErrInvalid) {
		t.Errorf("platform both: %v, want a plain error", err)
	}
	if _, err := e.ResolveString("", catalog.Software); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty value: %v", err)
	}
	if _, err := NewEngine(nil, nil); err == nil {
		t.Error("NewEngine without a catalog")
	}
	req, err := e.ResolveString("queue:stats(*|q)", catalog.Appliance)
	if err != nil {
		t.Fatal(err)
	}
	if req.Command() != "queue" || req.Platform() != catalog.Appliance || !req.Paged() {
		t.Errorf("request %s %s paged %v", req.Command(), req.Platform(), req.Paged())
	}
	if req, _ := e.ResolveString("version", catalog.Software); req.Paged() {
		t.Error("version is not paged")
	}
}

// TestResolveSearchLimit checks that a show value with too many readings stops with an error instead of running on:
// every step budget below the one a value needs gives the limit error, and from there on the normal result.
func TestResolveSearchLimit(t *testing.T) {
	const maxBudget = 5000
	shows := []string{"client:stats:queues(name=c|client-username=u)", "queue:stats:detail", "amb:x",
		"cache:topics(name=x)", "nest:neighbor:detail", "typed:needs", "queue:priorities", "typed(needs=x|word=a)",
		"nest:detail", "queue:priorities:stats", "pick", "amb:oauth(claim=c)", "rest:stats"}
	for _, show := range shows {
		e := testEngine(t)
		want, wantErrText := e.ResolveString(show, catalog.Software)
		for limit := 0; ; limit++ {
			if limit > maxBudget {
				t.Fatalf("%s: needs more than %d steps", show, maxBudget)
			}
			e.searchLimit = limit
			got, err := e.ResolveString(show, catalog.Software)
			if err != nil && strings.Contains(err.Error(), "too many possible readings") {
				continue
			}
			if (err == nil) != (wantErrText == nil) || err != nil && err.Error() != wantErrText.Error() ||
				err == nil && got.Canonical() != want.Canonical() {
				t.Errorf("%s with %d steps: %v, %v; want %v", show, limit, got, err, wantErrText)
			}
			break
		}
	}
}

// TestResolveValidatesValue checks that a Value built in code meets the rules Parse enforces, before any lookup.
func TestResolveValidatesValue(t *testing.T) {
	e := testEngine(t)
	many := &Value{Command: "queue"}
	for i := 0; i <= maxElements; i++ {
		many.Keywords = append(many.Keywords, fmt.Sprintf("k%d", i))
	}
	stats := []string{"stats"}
	tests := []struct {
		name string
		v    *Value
		kind error
		want string
	}{
		{"nil", nil, ErrInvalid, "no show value"},
		{"one positional value", &Value{Command: "queue", Keywords: stats, Positional: []string{"prod"}}, ErrInvalid,
			"1 positional values; give none or two"},
		{"three positional values", &Value{Command: "queue", Positional: []string{"a", "b", "c"}}, ErrInvalid,
			"3 positional values"},
		{"empty positional value", &Value{Command: "queue", Positional: []string{"", "x"}}, ErrInvalid,
			"empty positional value"},
		{"newline in a named value", &Value{Command: "queue", Keywords: stats, Named: []Named{{"name", "a\nb"}}},
			ErrInvalid, "control or non-XML character U+000A"},
		{"escape in a positional value", &Value{Command: "queue", Positional: []string{"a\x1b", "*"}}, ErrInvalid,
			"U+001B"},
		{"overlong value", &Value{Command: "queue", Named: []Named{{"name", strings.Repeat("a", maxValueBytes+1)}}},
			ErrInvalid, "at most 4096"},
		{"empty command", &Value{}, ErrInvalid, "empty command name"},
		{"malformed command", &Value{Command: "queue<x>"}, ErrInvalid, `malformed command name "queue<x>"`},
		{"overlong command", &Value{Command: strings.Repeat("q", maxNameBytes+1)}, ErrInvalid,
			"command name of 129 bytes"},
		{"malformed keyword", &Value{Command: "queue", Keywords: []string{"st ats"}}, ErrInvalid,
			`malformed keyword name "st ats"`},
		{"keyword twice", &Value{Command: "queue", Keywords: []string{"stats", "stats"}}, ErrInvalid,
			`keyword "stats" is given twice`},
		{"no-wildcard", &Value{Command: "queue", Keywords: []string{"no-wildcard"}}, ErrForbidden, "out of support scope"},
		{"malformed parameter", &Value{Command: "queue", Named: []Named{{"na me", "x"}}}, ErrInvalid,
			`malformed parameter name "na me"`},
		{"empty named value", &Value{Command: "queue", Named: []Named{{"name", ""}}}, ErrInvalid,
			"parameter name has an empty value"},
		{"parameter twice", &Value{Command: "queue", Named: []Named{{"name", "a"}, {"name", "b"}}}, ErrInvalid,
			`parameter "name" is set twice`},
		{"keyword and parameter", &Value{Command: "queue", Keywords: stats, Named: []Named{{"stats", "x"}}}, ErrInvalid,
			`"stats" is given as a keyword and as stats=<value>`},
		{"too many elements", many, ErrInvalid, "33 keywords and parts; at most 32"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := e.Resolve(tt.v, catalog.Software)
			if req != nil {
				t.Error("a request was built for a refused value")
			}
			wantErr(t, err, tt.kind, tt.want)
		})
	}
}

// TestResolveAmbiguity checks that an ambiguity lists every tied reading and marks the ones the policy refuses. With
// the keywords written in schema order, a tie needs a parameter that more than one introducing keyword can carry.
func TestResolveAmbiguity(t *testing.T) {
	_, err := testEngine(t).ResolveString("amb:oauth(claim=c)", catalog.Software)
	wantErr(t, err, ErrInvalid, "show value is ambiguous", "valid: amb:oauth(client=c), amb:oauth(resource-server=c), "+
		"amb:oauth(locked=c) [gated: locked], amb:oauth(purge=c) [blocked: purge]")
	_, err = testEngine(t, "locked").ResolveString("amb:oauth(claim=c)", catalog.Software)
	wantErr(t, err, ErrInvalid, "amb:oauth(resource-server=c), amb:oauth(locked=c), amb:oauth(purge=c) [blocked")
	if _, err := testEngine(t).ResolveString("amb:oauth(client=c)", catalog.Software); err != nil {
		t.Errorf("naming the introducing keyword: %v", err)
	}
	_, err = testEngine(t).ResolveString("wide(x=v)", catalog.Software)
	wantErr(t, err, ErrInvalid, "(more than 16 readings, the first ones follow; see docs/catalog/wide.md)",
		"wide(w00=v)", "wide(w15=v)")
	var e *Error
	if errors.As(err, &e) && (len(e.Valid) != maxAlternatives || strings.Contains(err.Error(), "wide(w16=v)")) {
		t.Errorf("listed %d readings: %v", len(e.Valid), err)
	}
}

// searchSteps resolves a show value on platform p without a step limit and returns the search steps it took and the
// resolver's error.
func searchSteps(t *testing.T, e *Engine, show string, p catalog.Platform) (int, error) {
	t.Helper()
	v, err := Parse(show)
	if err != nil {
		t.Fatal(err)
	}
	cmd, err := e.command(v.Command, p)
	if err != nil {
		t.Fatal(err)
	}
	g := cmd.Grammar(p)
	items, err := buildItems(cmd, g, v)
	if err != nil {
		t.Fatal(err)
	}
	ix := indexGrammar(g.Root, items)
	ix.limit = 1 << 40
	_, err = ix.resolve(len(items))
	return ix.steps, err
}

// TestResolveSearchBudget checks show values with many optional keywords and parameters that used to exhaust the
// search budget while keywords could come in any order and be filled in. Each resolves in a small part of the budget
// when written in schema order, and the same keywords out of order are explained within it as well.
func TestResolveSearchBudget(t *testing.T) {
	const maxSteps = maxSearchSteps / 100
	e, err := NewEngine(realCatalog(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct{ ordered, scrambled string }{
		{"client:message-spool:egress-ingress:ingress:detail:primary:backup:static:slow-subscriber:connected(" +
			"name=a|vpn-name=v|client-username=u|authorization-group=g)",
			"client:slow-subscriber:message-spool:primary:egress-ingress:ingress:detail:backup:static:connected(" +
				"name=a|vpn-name=v|client-username=u|authorization-group=g)"},
		{"client:client-username:authorization-group:connections:wide:detail:primary:backup:static:slow-subscriber:" +
			"disconnected(username=u|vpn-name=v|name=a|group-name=g)",
			"client:slow-subscriber:disconnected:wide:backup:static:detail:primary:connections:authorization-group:" +
				"client-username(username=u|vpn-name=v|name=a|group-name=g)"},
		{"client:client-username:authorization-group:stats:congestion:detail:primary:backup:static:slow-subscriber:" +
			"connected(name=a|username=u|group-name=g|vpn-name=v)",
			"client:stats:authorization-group:primary:client-username:backup:congestion:static:slow-subscriber:" +
				"connected:detail(name=a|username=u|group-name=g|vpn-name=v)"},
		{"client:client-username:authorization-group:transacted-session:detail:primary:backup:static:" +
			"slow-subscriber:connected(name=a|session-name=s|group-name=g|username=u|vpn-name=v)",
			"client:client-username:transacted-session:primary:static:backup:connected:authorization-group:detail:" +
				"slow-subscriber(name=a|session-name=s|group-name=g|username=u|vpn-name=v)"},
	}
	for _, tt := range tests {
		if _, err := e.ResolveString(tt.ordered, catalog.Software); err != nil {
			t.Errorf("%s: %v", tt.ordered, err)
		}
		if steps, err := searchSteps(t, e, tt.ordered, catalog.Software); err != nil || steps > maxSteps {
			t.Errorf("%s: %d search steps, %v; want at most %d", tt.ordered, steps, err, maxSteps)
		}
		ordered, _, _ := strings.Cut(tt.ordered, "(")
		steps, err := searchSteps(t, e, tt.scrambled, catalog.Software)
		wantErr(t, err, ErrInvalid, "write the keywords in schema order: "+ordered)
		if steps > maxSteps {
			t.Errorf("%s: %d search steps, want at most %d", tt.scrambled, steps, maxSteps)
		}
	}
}

// openReading returns the items of the largest reading of n that uses open elements only (each choice takes its
// largest open alternative, every optional open part is given, paging spots are left to the engine), and false when
// n cannot be produced from open elements.
func openReading(n *catalog.GrammarNode, root bool) ([]item, bool) {
	switch n.Kind {
	case catalog.Param:
		return []item{{kind: valueItem, name: n.Name, value: "v"}}, n.Policy.Class == catalog.Open
	case catalog.Keyword:
		var out []item
		if !root {
			out = append(out, item{kind: keywordItem, name: n.Name})
		}
		content, ok := openSequence(n.Children)
		return append(out, content...), ok && n.Policy.Class == catalog.Open
	case catalog.Sequence:
		if isPagingSequence(n) {
			return nil, true
		}
		return openSequence(n.Children)
	}
	var best []item
	found := false
	for _, alt := range n.Children {
		if its, ok := openReading(alt, false); ok && (!found || len(its) > len(best)) {
			best, found = its, true
		}
	}
	return best, found
}

func openSequence(children []*catalog.GrammarNode) ([]item, bool) {
	var out []item
	for _, c := range children {
		its, ok := openReading(c, false)
		switch {
		case ok:
			out = append(out, its...)
		case c.Min >= 1:
			return nil, false
		}
	}
	return out, true
}

// TestLargestOpenReadings checks, for every grammar of the real catalog, that its largest open reading (each name
// once, at most maxElements of them) stays well under the search budget.
func TestLargestOpenReadings(t *testing.T) {
	const maxSteps = maxSearchSteps / 100
	cat := realCatalog(t)
	worst, worstName := 0, ""
	for _, cmd := range cat.Commands {
		for _, g := range cmd.Grammars {
			its, ok := openReading(g.Root, true)
			if !ok {
				continue
			}
			var items []item
			seen := map[string]bool{}
			for _, it := range its {
				if !seen[it.name] && len(items) < maxElements {
					seen[it.name] = true
					items = append(items, it)
				}
			}
			ix := indexGrammar(g.Root, items)
			_, err := ix.resolve(len(items))
			if err != nil && strings.Contains(err.Error(), "too many possible readings") {
				t.Errorf("%s (%s), %d items: %v", cmd.Name, g.Platform, len(items), err)
			}
			if ix.steps > worst {
				worst, worstName = ix.steps, fmt.Sprintf("%s (%s, %d items)", cmd.Name, g.Platform, len(items))
			}
		}
	}
	if worst > maxSteps {
		t.Errorf("largest open reading of %s takes %d search steps, want at most %d", worstName, worst, maxSteps)
	}
}

// TestConflict checks the messages for items that fit no reading: an item that fits nothing alone, and the fallback
// when every prefix fits.
func TestConflict(t *testing.T) {
	root := kw("version", 1, seq(1, kw("detail", 0)))
	ix := indexGrammar(root, []item{{kind: keywordItem, name: "nosuch", label: ":nosuch"}})
	wantErr(t, ix.conflict("version", 1), ErrInvalid, ":nosuch cannot be used in show version")
	ix = indexGrammar(root, []item{{kind: keywordItem, name: "detail", label: ":detail"}})
	wantErr(t, ix.conflict("version", 1), ErrInvalid, "no form of show version takes these keywords and parameters together")
}

// TestResolveUnknownPolicyClass checks that a policy class the engine does not know refuses the request.
func TestResolveUnknownPolicyClass(t *testing.T) {
	cat := testCatalog(t)
	version, _ := cat.Command("version")
	version.Policy.Class = "weird"
	nest, _ := cat.Command("nest")
	walkGrammar(nest.Grammars[0].Root, func(n *catalog.GrammarNode) {
		if n.Name == "ssl" {
			n.Policy.Class = "weird"
		}
	})
	e, err := NewEngine(cat, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.ResolveString("version", catalog.Software)
	wantErr(t, err, ErrForbidden, `"version" has the unknown policy class "weird"`)
	_, err = e.ResolveString("nest:ssl", catalog.Software)
	wantErr(t, err, ErrForbidden, `"ssl" has the unknown policy class "weird"`)
}

// TestResolveRealCatalog checks messages that need the size of the real catalog.
func TestResolveRealCatalog(t *testing.T) {
	e, err := NewEngine(realCatalog(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.ResolveString("client:zzzz", catalog.Software)
	wantErr(t, err, ErrInvalid, `unknown keyword "zzzz" in show client`, "alternatives, e.g.", "see docs/catalog/client.md")
	_, err = e.ResolveString("hardware:details", catalog.Software)
	wantErr(t, err, ErrInvalid, "show hardware exists only on appliances; set isHWBroker=true")
	_, err = e.ResolveString("log:event", catalog.Software)
	wantErr(t, err, ErrForbidden, `"log" is gated`)
	// A tie under the schema-order rule: two introducing keywords carry a parameter of the same name.
	_, err = e.ResolveString("message-vpn:oauth(vpn-name=v|profile=p|required-claim-name-pattern=x)", catalog.Software)
	wantErr(t, err, ErrInvalid, "show value is ambiguous", "message-vpn:oauth(vpn-name=v|profile=p|client=x)",
		"message-vpn:oauth(vpn-name=v|profile=p|resource-server=x)")
	_, err = e.ResolveString("queue:replay-state", catalog.Software)
	wantErr(t, err, ErrInvalid, "replay-state needs one of the listed keywords after it, as in "+
		"queue:replay-state:initializing; valid: initializing, active, pending-complete, failed, all")
	_, err = e.ResolveString("queue:priorities", catalog.Software)
	wantErr(t, err, ErrInvalid, "priorities needs stats first: queue:stats:priorities; valid: stats")
	req, err := e.ResolveString("queue:stat(prod|*)", catalog.Software)
	if req != nil {
		t.Error("a request was built for a refused value")
	}
	wantErr(t, err, ErrInvalid, `unknown keyword "stat" in show queue`, "stats")
}

func TestSimilar(t *testing.T) {
	names := []string{"queue", "queue-template", "client", "stats", "detail"}
	if got := strings.Join(similar("queu", names), ","); got != "queue,queue-template" {
		t.Errorf("similar(queu) = %s", got)
	}
	if got := strings.Join(similarFirst("stat", names), ","); got != "stats,queue,queue-template,client,detail" {
		t.Errorf("similarFirst(stat) = %s", got)
	}
	if got := strings.Join(similarFirst("zzz", names), ","); got != strings.Join(names, ",") {
		t.Errorf("similarFirst(zzz) = %s", got)
	}
	if editDistance("kitten", "sitting") != 3 || editDistance("", "ab") != 2 {
		t.Error("editDistance")
	}
	// A name out of reach by length is not measured, and a long input gets no suggestions at all.
	if got := similar("ab", []string{"abcde", "xbcde", "xb"}); strings.Join(got, ",") != "xb" {
		t.Errorf("similar(ab) = %v", got)
	}
	if got := similar(strings.Repeat("queue", maxNameBytes), []string{"queue"}); got != nil {
		t.Errorf("similar(long) = %v", got)
	}
}

func TestRequestForm(t *testing.T) {
	e := testEngine(t)
	tests := []struct{ show, form string }{
		{"version", "version"},
		{"queue:stats", "queue:stats"},
		{"queue:stats(prod*|q1)", "queue:stats"},
		{"queue:stats:priorities(name=q1)", "queue:stats:priorities"},
		{"client:stats(name=x|username=u)", "client:stats"},
		{"client:client-username(name=x|username=svc1)", "client"},
		{"nest:client:detail", "nest:client:detail"},
	}
	for _, tt := range tests {
		req, err := e.ResolveString(tt.show, catalog.Software)
		if err != nil {
			t.Fatalf("%s: %v", tt.show, err)
		}
		if got := req.Form(); got != tt.form {
			t.Errorf("%s: form %q, want %q", tt.show, got, tt.form)
		}
		if !strings.HasPrefix(req.Canonical(), req.Form()) {
			t.Errorf("%s: canonical %q does not start with the form %q", tt.show, req.Canonical(), req.Form())
		}
	}
}
