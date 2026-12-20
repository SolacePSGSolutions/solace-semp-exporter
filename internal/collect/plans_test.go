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
