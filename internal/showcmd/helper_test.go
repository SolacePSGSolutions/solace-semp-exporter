package showcmd

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

// Value types of the synthetic catalog.
var (
	one, sixteen, eight = 1, 16, 8
	nameType            = &catalog.ValueType{Name: "name_t", Base: textBase, MinLength: &one, MaxLength: &sixteen}
	vpnType             = &catalog.ValueType{Name: "vpn_t", Base: textBase, MinLength: &one, MaxLength: &eight}
	numType             = &catalog.ValueType{Name: "num_t", Base: "xs:unsignedInt", MinInclusive: "1", MaxInclusive: "1000"}
	modeType            = &catalog.ValueType{Name: "mode_t", Base: textBase, Enum: []string{"fast", "slow"}}
	wordType            = &catalog.ValueType{Name: "word_t", Base: textBase, Pattern: "^(?:[a-z*]+)$", XSDPattern: "[a-z*]+"}
	levelType           = &catalog.ValueType{Name: "level_t", Base: "xs:int", MinInclusive: "-5", MaxInclusive: "5"}
)

func kw(name string, min int, kids ...*catalog.GrammarNode) *catalog.GrammarNode {
	return &catalog.GrammarNode{Kind: catalog.Keyword, Name: name, Min: min, Max: 1, Children: kids}
}

func prm(name string, min int, t *catalog.ValueType) *catalog.GrammarNode {
	return &catalog.GrammarNode{Kind: catalog.Param, Name: name, Min: min, Max: 1, Type: t}
}

func seq(min int, kids ...*catalog.GrammarNode) *catalog.GrammarNode {
	return &catalog.GrammarNode{Kind: catalog.Sequence, Min: min, Max: 1, Children: kids}
}

func choice(min int, kids ...*catalog.GrammarNode) *catalog.GrammarNode {
	return &catalog.GrammarNode{Kind: catalog.Choice, Min: min, Max: 1, Children: kids}
}

// pol sets the policy of n and every element below it, as the generator's propagation would.
func pol(class catalog.PolicyClass, target, reason string, n *catalog.GrammarNode) *catalog.GrammarNode {
	walkGrammar(n, func(c *catalog.GrammarNode) {
		if c.Name != "" {
			c.Policy = catalog.Policy{Class: class, Target: target, Reason: reason}
		}
	})
	return n
}

// cursor marks n and every element below it as a paging element (policy.txt paging).
func cursor(target, reason string, n *catalog.GrammarNode) *catalog.GrammarNode {
	walkGrammar(n, func(c *catalog.GrammarNode) {
		if c.Name != "" {
			c.Policy = catalog.Policy{Class: catalog.Blocked, Target: target, Reason: reason, Paging: true}
		}
	})
	return n
}

func withDefault(n *catalog.GrammarNode) *catalog.GrammarNode {
	n.Default = "*"
	return n
}

func paging() *catalog.GrammarNode {
	return seq(0, cursor("*:count", "paging token", kw("count", 1)),
		cursor("*:num-elements", "paging token", prm("num-elements", 1, numType)))
}

func grammar(p catalog.Platform, vpn, item string, root *catalog.GrammarNode) *catalog.Grammar {
	return &catalog.Grammar{Platform: p, VPNSlot: vpn, ItemSlot: item, Root: root}
}

func command(name string, p catalog.Platform, policy catalog.Policy, gs ...*catalog.Grammar) *catalog.Command {
	if policy.Class == "" {
		policy.Class = catalog.Open
	}
	return &catalog.Command{Name: name, Platform: p, Policy: policy, Grammars: gs}
}

// wideAlternatives returns more equally good readings of wide(x=v) than an error lists: x is the parameter of 18
// introducing keywords.
func wideAlternatives() []*catalog.GrammarNode {
	var alts []*catalog.GrammarNode
	for i := 0; i <= maxAlternatives+1; i++ {
		alts = append(alts, seq(1, kw(fmt.Sprintf("w%02d", i), 1), prm("x", 1, nameType)))
	}
	return alts
}

// testCatalog builds a small catalog that exercises every construct the resolver handles.
func testCatalog(t *testing.T) *catalog.Catalog {
	t.Helper()
	gated := func(target, reason string) catalog.Policy {
		return catalog.Policy{Class: catalog.Gated, Target: target, Reason: reason}
	}
	cmds := []*catalog.Command{
		command("amb", catalog.Both, catalog.Policy{}, grammar(catalog.Both, "", "", kw("amb", 1, seq(1,
			choice(0, seq(1, kw("a", 1), kw("x", 1)), seq(1, kw("b", 1), kw("x", 1)),
				pol(catalog.Gated, "*:messages", "lists messages", seq(1, kw("messages", 1), kw("x", 1))),
				pol(catalog.Blocked, "*:clear-high-water-marks", "mutating flag",
					seq(1, kw("clear-high-water-marks", 1), kw("x", 1)))),
			seq(0, kw("replay-state", 1), choice(1, kw("initializing", 1), kw("active", 1))),
			seq(0, kw("same", 1)), seq(0, kw("same", 1)),
			seq(0, kw("oauth", 1), choice(0,
				seq(1, kw("client", 1), prm("claim", 1, nameType)),
				seq(1, kw("resource-server", 1), prm("claim", 1, nameType)),
				pol(catalog.Gated, "*:locked", "lists locked claims", seq(1, kw("locked", 1), prm("claim", 1, nameType))),
				pol(catalog.Blocked, "*:purge", "mutating flag", seq(1, kw("purge", 1), prm("claim", 1, nameType))))))))),
		command("cache", catalog.Both, catalog.Policy{}, grammar(catalog.Both, "", "name", kw("cache", 1, seq(1,
			prm("name", 1, nameType),
			choice(0, kw("detail", 1),
				seq(1, kw("topics", 1), seq(0, cursor("*:num-elements", "paging token",
					prm("num-elements", 1, numType))))),
			paging())))),
		command("client", catalog.Both, catalog.Policy{}, grammar(catalog.Both, "vpn-name", "name", kw("client", 1, seq(1,
			prm("name", 1, nameType),
			seq(0, kw("client-username", 1), withDefault(prm("username", 1, nameType))),
			seq(0, prm("vpn-name", 1, vpnType)),
			choice(0,
				seq(1, kw("stats", 1), choice(0, kw("congestion", 1), kw("queues", 1))),
				seq(1, kw("message-spool", 1), seq(0, kw("egress", 1)))),
			kw("connected", 0),
			paging())))),
		command("hardware", catalog.Appliance, catalog.Policy{}, grammar(catalog.Appliance, "", "",
			kw("hardware", 1, seq(1, kw("details", 0))))),
		command("log", catalog.Both, gated("log", "returns log lines"), grammar(catalog.Both, "", "",
			kw("log", 1, seq(1, choice(0, kw("event", 1), kw("command", 1)))))),
		command("nest", catalog.Both, catalog.Policy{}, grammar(catalog.Both, "", "", kw("nest", 1, seq(1, choice(0,
			kw("client", 1, seq(1, kw("detail", 0), paging())),
			kw("neighbor", 1, seq(1, kw("detail", 0))),
			kw("ssl", 1)))))),
		command("pick", catalog.Both, catalog.Policy{}, grammar(catalog.Both, "", "", kw("pick", 1, seq(1,
			choice(1, seq(1, kw("a", 1), kw("b", 1), kw("x", 1)), seq(1, kw("c", 1), kw("x", 1))))))),
		command("queue", catalog.Both, catalog.Policy{}, grammar(catalog.Both, "vpn-name", "name", kw("queue", 1, seq(1,
			withDefault(prm("name", 1, nameType)),
			seq(0, prm("vpn-name", 1, vpnType)),
			choice(0,
				seq(1, kw("stats", 1), kw("priorities", 0)),
				kw("detail", 1),
				pol(catalog.Gated, "*:messages", "lists messages", seq(1, kw("messages", 1),
					choice(0, kw("oldest", 1), kw("newest", 1)))),
				seq(1, pol(catalog.Gated, "*:subscriptions", "lists subscriptions", kw("subscriptions", 1)),
					seq(0, pol(catalog.Gated, "*:subscriptions", "lists subscriptions", prm("topic", 1, nameType)))),
				seq(1, kw("sorted", 1), pol(catalog.Gated, "queue:held", "lists held messages", kw("held", 0)))),
			pol(catalog.Blocked, "*:no-wildcard", "out of support scope", kw("no-wildcard", 0)),
			cursor("*:following*", "paging cursor", seq(0, kw("following", 1), prm("idx", 1, numType))),
			pol(catalog.Blocked, "*:clear-high-water-marks", "mutating flag", kw("clear-high-water-marks", 0)),
			paging())))),
		command("rest", catalog.Both, catalog.Policy{}, grammar(catalog.Both, "", "", kw("rest", 1, seq(1, choice(0,
			seq(1, kw("consumer", 1), withDefault(prm("consumer-name", 1, nameType)), kw("stats", 1)),
			seq(1, kw("rdp", 1), prm("rdp-name", 1, nameType), kw("queues", 1))))))),
		command("secret", catalog.Both, catalog.Policy{Class: catalog.Blocked, Target: "secret", Reason: "never sent"},
			grammar(catalog.Both, "", "", kw("secret", 1))),
		command("system", catalog.Both, catalog.Policy{},
			grammar(catalog.Software, "", "", kw("system", 1, seq(1, choice(0, kw("health", 1), kw("detail", 1))))),
			grammar(catalog.Appliance, "", "", kw("system", 1, seq(1, choice(0, kw("detail", 1)))))),
		command("typed", catalog.Both, catalog.Policy{}, grammar(catalog.Both, "", "", kw("typed", 1, seq(1,
			seq(0, prm("level", 1, levelType)),
			seq(0, prm("mode", 1, modeType)),
			seq(0, prm("word", 1, wordType)),
			seq(0, kw("sort-by", 1), prm("key", 1, nameType)),
			seq(0, kw("pair", 1), prm("first", 1, nameType), prm("second", 1, nameType)),
			seq(0, kw("opt", 1), prm("maybe", 0, nameType)),
			seq(0, kw("needs", 1), prm("required", 1, nameType), kw("tail", 0)))))),
		command("version", catalog.Both, catalog.Policy{}, grammar(catalog.Both, "", "", kw("version", 1))),
		command("wide", catalog.Both, catalog.Policy{}, grammar(catalog.Both, "", "", kw("wide", 1, seq(1,
			choice(0, wideAlternatives()...))))),
	}
	c := &catalog.Catalog{Format: catalog.FormatVersion,
		Types:    []*catalog.ValueType{levelType, modeType, nameType, numType, vpnType, wordType},
		Commands: cmds,
		Excluded: []catalog.Excluded{
			{Name: "debug", Platform: catalog.Both, Reason: "no reply schema",
				Policy: catalog.Policy{Class: catalog.Blocked, Target: "debug", Reason: "never run"}},
			{Name: "semp-api", Platform: catalog.Both, Reason: "no reply schema", Policy: catalog.Policy{Class: catalog.Open}},
		}}
	data, err := catalog.Encode(c)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := catalog.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func testEngine(t *testing.T, allow ...string) *Engine {
	t.Helper()
	cat := testCatalog(t)
	a, err := NewAllowList(cat, allow)
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewEngine(cat, a)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func realCatalog(t *testing.T) *catalog.Catalog {
	t.Helper()
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

// wantErr fails unless err is an *Error of the given kind whose text contains every want.
func wantErr(t *testing.T, err error, kind error, want ...string) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("error %v (%T), want an *Error", err, err)
	}
	if !errors.Is(err, kind) {
		t.Errorf("error %q has kind %v, want %v", err, e.Kind, kind)
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q does not contain %q", err, w)
		}
	}
}

// cookieAt is a more-cookie for queue:stats with the cursor idx; different idx give different follow-ups.
func cookieAt(idx int) string {
	return fmt.Sprintf(`<rpc semp-version="soltr/10_26"><show><queue><name>*</name><stats/><following/>`+
		`<idx>%d</idx><count/><num-elements>7</num-elements></queue></show></rpc>`, idx)
}
