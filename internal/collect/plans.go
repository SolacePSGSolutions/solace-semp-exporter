package collect

import (
	"fmt"
	"sync"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/flatten"
)

// planKey is what flatten.Compile depends on: the command and the platform.
type planKey struct {
	command  string
	platform catalog.Platform
}

// PlanCache holds the compiled flatten plans. Plans are immutable and shared by every scrape. The cache is bounded
// by the catalog: a command that is not in it, or a platform other than Software and Appliance, is refused before
// the cache is touched, so request input can never add an entry. Safe for concurrent use.
type PlanCache struct {
	cat   *catalog.Catalog
	mu    sync.RWMutex
	plans map[planKey]*flatten.Plan
}

// NewPlanCache returns an empty cache over cat.
func NewPlanCache(cat *catalog.Catalog) *PlanCache {
	return &PlanCache{cat: cat, plans: map[planKey]*flatten.Plan{}}
}

// Plan returns the plan of command on platform, compiling it on first use. A failed compilation is returned, not
// cached: it is systemic and repeats.
func (p *PlanCache) Plan(command string, platform catalog.Platform) (*flatten.Plan, error) {
	cmd, err := p.command(command, platform)
	if err != nil {
		return nil, err
	}
	key := planKey{command, platform}
	p.mu.RLock()
	plan, ok := p.plans[key]
	p.mu.RUnlock()
	if ok {
		return plan, nil
	}
	plan, err = flatten.Compile(cmd, platform)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if prev, ok := p.plans[key]; ok {
		return prev, nil // another scrape compiled it meanwhile
	}
	p.plans[key] = plan
	return plan, nil
}

// Len returns the number of plans held.
func (p *PlanCache) Len() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.plans)
}

func (p *PlanCache) command(command string, platform catalog.Platform) (*catalog.Command, error) {
	if platform != catalog.Software && platform != catalog.Appliance {
		return nil, fmt.Errorf("collect: platform %q: it must be %q or %q", platform, catalog.Software, catalog.Appliance)
	}
	cmd, ok := p.cat.Command(command)
	if !ok {
		return nil, fmt.Errorf("collect: show %s is not in the catalog", command)
	}
	if cmd.Reply(platform) == nil {
		return nil, fmt.Errorf("collect: show %s has no reply on platform %q; check the broker kind (isHWBroker)",
			command, platform)
	}
	return cmd, nil
}
