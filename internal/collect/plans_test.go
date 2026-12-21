package collect

import (
	"strings"
	"sync"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

func TestPlanCache(t *testing.T) {
	cat := loadCatalog(t)
	p := NewPlanCache(cat)
	a, err := p.Plan("queue", catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := p.Plan("queue", catalog.Software); a != b {
		t.Error("a second lookup compiled a second plan")
	}
	if other, _ := p.Plan("queue", catalog.Appliance); other == a || other.Platform() != catalog.Appliance {
		t.Error("platforms share a plan")
	}
	if p.Len() != 2 {
		t.Errorf("%d plans", p.Len())
	}
}

func TestPlanCacheIsBoundedByTheCatalog(t *testing.T) {
	cat := loadCatalog(t)
	p := NewPlanCache(cat)
	tests := []struct {
		name     string
		command  string
		platform catalog.Platform
		want     string
	}{
		{"unknown command", "no-such-command", catalog.Software, "not in the catalog"},
		{"request input as a command", "queue:stats(prod|*)", catalog.Software, "not in the catalog"},
		{"unknown platform", "queue", "mainframe", "platform"},
		{"Both is not a broker platform", "queue", catalog.Both, "platform"},
	}
	for _, tt := range tests {
		if _, err := p.Plan(tt.command, tt.platform); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
	// A command that exists on one platform only is refused on the other.
	for _, cmd := range cat.Commands {
		if cmd.Reply(catalog.Software) != nil && cmd.Reply(catalog.Appliance) == nil {
			if _, err := p.Plan(cmd.Name, catalog.Appliance); err == nil || !strings.Contains(err.Error(), "isHWBroker") {
				t.Errorf("%s on the appliance: %v", cmd.Name, err)
			}
			break
		}
	}
	if p.Len() != 0 {
		t.Errorf("%d plans cached for refused lookups", p.Len())
	}
}

func TestPlanCacheDoesNotCacheACompileFailure(t *testing.T) {
	cat, err := catalog.Load() // its own copy: the test breaks it
	if err != nil {
		t.Fatal(err)
	}
	cmd, _ := cat.Command("memory")
	m := cmd.Reply(catalog.Software).Metrics()[0]
	m.Labels = []string{"not_a_label_of_the_tree"} // the catalog is now inconsistent
	data, err := catalog.Encode(cat)
	if err != nil {
		t.Fatal(err)
	}
	broken, err := catalog.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	p := NewPlanCache(broken)
	for range 2 {
		if _, err := p.Plan("memory", catalog.Software); err == nil || !strings.Contains(err.Error(), "inconsistent") {
			t.Fatalf("%v", err)
		}
	}
	if p.Len() != 0 {
		t.Error("a failed compilation was cached")
	}
}

func TestPlanCacheConcurrentUse(t *testing.T) {
	p := NewPlanCache(loadCatalog(t))
	var wg sync.WaitGroup
	plans := make([]any, 16)
	for i := range plans {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pl, err := p.Plan("client", catalog.Software)
			if err != nil {
				t.Error(err)
			}
			plans[i] = pl
		}()
	}
	wg.Wait()
	for _, pl := range plans {
		if pl != plans[0] {
			t.Fatal("concurrent lookups returned different plans")
		}
	}
	if p.Len() != 1 {
		t.Errorf("%d plans", p.Len())
	}
}

// legacyLine is a line with legacy names for an m.<alias> request (alias set) or a show= request (alias empty).
func legacyLine(t testing.TB, show, alias string) Line {
	t.Helper()
	l := line(t, show)
	l.Names, l.Alias = NamesLegacy, alias
	return l
}

func targetNames(ts []*catalog.LegacyTarget) []string {
	var out []string
	for _, tg := range ts {
		out = append(out, tg.Name)
	}
	return out
}

func TestLegacyTargetsOfALine(t *testing.T) {
	cat := loadCatalog(t)
	tests := []struct {
		name string
		line Line
		want string
	}{
		{"m. line runs exactly its target", legacyLine(t, "bridge", "Bridge"), "Bridge"},
		{"m. line with the V1 spelling", legacyLine(t, "bridge", "BridgeRemoteV1"), "BridgeRemote"},
		{"show= line runs every target of the form", legacyLine(t, "bridge", ""), "Bridge,BridgeRemote"},
		{"show= line of a shared form, spool", legacyLine(t, "message-spool:detail", ""), "Spool,VpnSpool"},
		{"m. line of an alias that is no target of the form", legacyLine(t, "bridge", "Queue"), ""},
		{"m. line of another form", legacyLine(t, "memory", "Bridge"), ""},
		{"form without a target", legacyLine(t, "queue", ""), ""},
		{"new names", func() Line { l := legacyLine(t, "memory", ""); l.Names = NamesNew; return l }(), ""},
		{"memory", legacyLine(t, "memory", ""), "Memory"},
	}
	for _, tt := range tests {
		got := strings.Join(targetNames(LegacyTargets(cat, tt.line)), ",")
		if got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
	// The cache answers the same.
	if got := NewPlanCache(cat).LegacyTargets(legacyLine(t, "memory", "")); len(got) != 1 {
		t.Errorf("PlanCache.LegacyTargets: %v", got)
	}
}

func TestLegacyPlansAreKeyedByCommandPlatformAndTargets(t *testing.T) {
	cat := loadCatalog(t)
	p := NewPlanCache(cat)
	bridge, _ := cat.Command("bridge")
	one := bridge.LegacyTargetsFor("Bridge", "bridge", catalog.Software)
	both := bridge.LegacyTargetsFor("", "bridge", catalog.Software)
	if len(one) != 1 || len(both) != 2 {
		t.Fatalf("%d and %d targets", len(one), len(both))
	}
	newPlan, err := p.Plan("bridge", catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.LegacyPlan("bridge", catalog.Software, one)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := p.LegacyPlan("bridge", catalog.Software, both)
	if a == b || a == newPlan || b == newPlan {
		t.Error("new names, one target and two targets share a plan")
	}
	if again, _ := p.LegacyPlan("bridge", catalog.Software, one); again != a {
		t.Error("a second lookup of the same targets compiled a second plan")
	}
	if other, err := p.LegacyPlan("bridge", catalog.Appliance, bridge.LegacyTargetsFor("", "bridge", catalog.Appliance)); err != nil || other == a {
		t.Errorf("platforms share a plan: %v", err)
	}
	if p.Len() != 4 {
		t.Errorf("%d plans, want 4", p.Len())
	}
}

func TestLegacyPlanCacheIsBoundedByTheCatalog(t *testing.T) {
	cat := loadCatalog(t)
	p := NewPlanCache(cat)
	mem, _ := cat.Command("memory")
	bridge, _ := cat.Command("bridge")
	copied := *mem.Legacy[0] // equal to the catalog's target, but not the catalog's
	tests := []struct {
		name    string
		command string
		targets []*catalog.LegacyTarget
		want    string
	}{
		{"no targets", "memory", nil, "no legacy targets"},
		{"target of another command", "memory", bridge.Legacy[:1], "is not a target of show memory"},
		{"target that is not the catalog's", "memory", []*catalog.LegacyTarget{&copied}, "is not a target of show memory"},
		{"unknown command", "nosuch", mem.Legacy, "not in the catalog"},
	}
	for _, tt := range tests {
		if _, err := p.LegacyPlan(tt.command, catalog.Software, tt.targets); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
	if _, err := p.LegacyPlan("memory", "mainframe", mem.Legacy); err == nil {
		t.Error("an unknown platform was accepted")
	}
	if p.Len() != 0 {
		t.Errorf("%d plans cached for refused lookups", p.Len())
	}
}
