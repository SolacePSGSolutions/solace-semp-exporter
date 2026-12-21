package collect

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/flatten"
)

// planKey is what flatten.Compile depends on: the command, the platform and, for legacy names, the targets.
type planKey struct {
	command  string
	platform catalog.Platform
	targets  string // the names of the legacy targets, joined; empty for new names
}

// PlanCache holds the compiled flatten plans. Plans are immutable and shared by every scrape. The cache is bounded
// by the catalog: a command that is not in it, a platform other than Software and Appliance or a legacy target that
// is not one of the command's is refused before the cache is touched, so request input can never add an entry (the
// entries are at most the commands times the platforms times the target sets the catalog's forms give). Safe for
// concurrent use.
type PlanCache struct {
	cat   *catalog.Catalog
	mu    sync.RWMutex
	plans map[planKey]*flatten.Plan
}

// NewPlanCache returns an empty cache over cat.
func NewPlanCache(cat *catalog.Catalog) *PlanCache {
	return &PlanCache{cat: cat, plans: map[planKey]*flatten.Plan{}}
}

// Plan returns the plan of command on platform with new names, compiling it on first use. A failed compilation is
// returned, not cached: it is systemic and repeats.
func (p *PlanCache) Plan(command string, platform catalog.Platform) (*flatten.Plan, error) {
	return p.plan(command, platform, nil)
}

// LegacyPlan returns the plan of command on platform that writes the legacy names of targets, which must be targets
// of the command in the catalog.
func (p *PlanCache) LegacyPlan(command string, platform catalog.Platform, targets []*catalog.LegacyTarget) (*flatten.Plan, error) {
	if len(targets) == 0 {
		return nil, fmt.Errorf("collect: no legacy targets for show %s", command)
	}
	return p.plan(command, platform, targets)
}

// LegacyTargets returns the legacy targets of line, as the package function does over the cache's catalog.
func (p *PlanCache) LegacyTargets(l Line) []*catalog.LegacyTarget {
	return LegacyTargets(p.cat, l)
}

func (p *PlanCache) plan(command string, platform catalog.Platform, targets []*catalog.LegacyTarget) (*flatten.Plan, error) {
	cmd, err := p.command(command, platform)
	if err != nil {
		return nil, err
	}
	key := planKey{command: command, platform: platform}
	var opts []flatten.Option
	if len(targets) > 0 {
		names := make([]string, len(targets))
		for i, t := range targets {
			if !slices.Contains(cmd.Legacy, t) {
				return nil, fmt.Errorf("collect: legacy target %s is not a target of show %s in the catalog", t.Name, command)
			}
			names[i] = t.Name
		}
		key.targets = strings.Join(names, ",")
		opts = append(opts, flatten.WithLegacy(targets))
	}
	p.mu.RLock()
	plan, ok := p.plans[key]
	p.mu.RUnlock()
	if ok {
		return plan, nil
	}
	plan, err = flatten.Compile(cmd, platform, opts...)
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
