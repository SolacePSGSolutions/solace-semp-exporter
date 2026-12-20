package showcmd

import (
	"errors"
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
		{"keywords in any order", "queue:priorities:stats", "queue:stats:priorities(name=*)",
			"<rpc><show><queue><name>*</name><stats/><priorities/><count/><num-elements>7</num-elements></queue></show></rpc>"},
		{"a required keyword filled in", "queue:priorities", "queue:stats:priorities(name=*)", ""},
		{"keyword-named parameter", "client:stats(c1|*|client-username=svc1)",
			"client:stats(name=*|client-username=svc1|vpn-name=c1)",
			"<rpc><show><client><name>*</name><client-username/><username>svc1</username><vpn-name>c1</vpn-name><stats/><count/><num-elements>7</num-elements></client></show></rpc>"},
		{"keyword plus parameter name", "client:client-username(name=x|username=svc1)", "client(name=x|client-username=svc1)", ""},
		{"introducing keyword with a default", "client:client-username(name=x)", "client(name=x|client-username=*)",
			"<rpc><show><client><name>x</name><client-username/><username>*</username><count/><num-elements>7</num-elements></client></show></rpc>"},
		{"slot the command lacks given as *", "version(*|*)", "version", "<rpc><show><version/></show></rpc>"},
		{"nested keywords, paging inside", "nest:client:detail", "nest:client:detail",
			"<rpc><show><nest><client><detail/><count/><num-elements>7</num-elements></client></nest></show></rpc>"},
		{"backtracking into the second alternative", "nest:neighbor:detail", "nest:neighbor:detail", ""},
		{"choice inside choice", "client:queues(name=c)", "client:stats:queues(name=c)", ""},
		{"no paging outside the branch", "nest:ssl", "nest:ssl", "<rpc><show><nest><ssl/></nest></show></rpc>"},
		{"deepest paging spot", "cache:topics(name=x)", "cache:topics(name=x)",
			"<rpc><show><cache><name>x</name><topics/><num-elements>7</num-elements></cache></show></rpc>"},
		{"outer paging spot", "cache:detail(name=x)", "cache:detail(name=x)",
			"<rpc><show><cache><name>x</name><detail/><count/><num-elements>7</num-elements></cache></show></rpc>"},
		{"two introduced parameters stay named", "typed:pair(first=a|second=b)", "typed:pair(first=a|second=b)", ""},
		{"optional parameter left out", "typed:opt", "typed:opt", "<rpc><show><typed><opt/></typed></show></rpc>"},
		{"escaped value in canonical form", `typed(word=a|key=x\|y)`, `typed(word=a|sort-by=x\|y)`, ""},
		{"same element twice in the grammar", "amb:same", "amb:same", "<rpc><show><amb><same/></amb></show></rpc>"},
		{"filled-in choice alternative with the lowest cost", "client:egress(name=c)",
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
		{"conflicting keywords", "queue:stats:detail", catalog.Software, ErrInvalid,
			[]string{":detail cannot be combined with :stats in show queue"}},
		{"ambiguous", "amb:x", catalog.Software, ErrInvalid,
			[]string{"show value is ambiguous", "valid: amb:a:x, amb:b:x"}},
		{"mandatory choice left open", "amb:replay-state", catalog.Software, ErrInvalid,
			[]string{"ambiguous", "amb:replay-state:initializing, amb:replay-state:active"}},
		{"blocked keyword", "queue:following(idx=1)", catalog.Software, ErrForbidden,
			[]string{`"following" is blocked: paging cursor`}},
		{"blocked paging token", "queue:count", catalog.Software, ErrForbidden, []string{`"count" is blocked: paging token`}},
		{"gated keyword", "queue:subscriptions", catalog.Software, ErrForbidden,
			[]string{`"subscriptions" is gated (lists subscriptions); add subscriptions to allow`}},
		{"gated parameter fills in its gated keyword", "queue(topic=t)", catalog.Software, ErrForbidden,
			[]string{`"subscriptions" is gated`}},
		{"filled-in gated keyword", "queue:oldest", catalog.Software, ErrForbidden,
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
	for _, show := range []string{"queue:subscriptions", "queue(topic=t)", "log:event", "queue:sorted:held", "queue:oldest"} {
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
		"cache:topics(name=x)", "nest:neighbor:detail", "typed:needs", "queue:priorities", "typed(needs=x|word=a)"}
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
}
