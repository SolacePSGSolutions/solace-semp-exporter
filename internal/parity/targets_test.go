package parity_test

// The table of today's 49 scrape targets: broker kind, the getter and the filters the exporter's adapters pass. It
// mirrors internal/exporter/scrapeTargets.go (package exporter keeps it unexported); TestTargetsMirrorScrapeTargets
// compares both and TestTargetsMatchAliases compares the names with the legacy alias table of internal/showcmd.

import (
	"fmt"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/semp"
	"solace_semp_exporter/internal/showcmd"
)

type metricChan = chan<- semp.PrometheusMetric

// brokerKind restricts a scrape target to a broker type, as in internal/exporter.
type brokerKind int

const (
	anyBroker brokerKind = iota
	softwareBrokerOnly
	hardwareBrokerOnly
)

func (k brokerKind) String() string {
	return [...]string{"anyBroker", "softwareBrokerOnly", "hardwareBrokerOnly"}[k]
}

// target is one scrape target (data source name) with its getter call.
type target struct {
	Name    string
	Kind    brokerKind
	Adapter string // the exporter adapter that passes the filters
	Call    func(s *semp.Semp, ch metricChan) (float64, error)
	getter  string
	source  string // the registration line expected in scrapeTargets.go
	form    string // the show form of the legacy alias, set by the draft
}

// Getter returns the getter's method name, e.g. GetVersionSemp1; it names the fixture and the source file.
func (tg target) Getter() string { return tg.getter }

// platform returns the platform of a target's block: software, appliance or "" for both.
func (tg target) platform() string {
	switch tg.Kind {
	case softwareBrokerOnly:
		return "software"
	case hardwareBrokerOnly:
		return "appliance"
	}
	return ""
}

// getterName extracts GetXxxSemp1 from a method expression.
func getterName(fn any) string {
	full := runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()
	name := full[strings.LastIndex(full, ".")+1:]
	return strings.TrimSuffix(name, "-fm")
}

func registered(name string, kind brokerKind, adapter string, get any, call func(*semp.Semp, metricChan) (float64, error)) target {
	g := getterName(get)
	return target{Name: name, Kind: kind, Adapter: adapter, Call: call, getter: g,
		source: fmt.Sprintf("(%q, %s, %s((*semp.Semp).%s))", name, kind, adapter, g)}
}

func noFilter(name string, k brokerKind, get func(*semp.Semp, metricChan) (float64, error)) target {
	return registered(name, k, "noFilter", get, get)
}

func byItem(name string, k brokerKind, get func(*semp.Semp, metricChan, string) (float64, error)) target {
	return registered(name, k, "byItem", get, func(s *semp.Semp, ch metricChan) (float64, error) {
		return get(s, ch, parityItemFilter)
	})
}

func byVpn(name string, k brokerKind, get func(*semp.Semp, metricChan, string) (float64, error)) target {
	return registered(name, k, "byVpn", get, func(s *semp.Semp, ch metricChan) (float64, error) {
		return get(s, ch, parityVpnFilter)
	})
}

func byVpnAndItem(name string, k brokerKind, get func(*semp.Semp, metricChan, string, string) (float64, error)) target {
	return registered(name, k, "byVpnAndItem", get, func(s *semp.Semp, ch metricChan) (float64, error) {
		return get(s, ch, parityVpnFilter, parityItemFilter)
	})
}

func byItemPaged(name string, k brokerKind, get func(*semp.Semp, metricChan, string, int64) (float64, error)) target {
	return registered(name, k, "byItemPaged", get, func(s *semp.Semp, ch metricChan) (float64, error) {
		return get(s, ch, parityItemFilter, parityPageSize)
	})
}

func byVpnPaged(name string, k brokerKind, get func(*semp.Semp, metricChan, string, int64) (float64, error)) target {
	return registered(name, k, "byVpnPaged", get, func(s *semp.Semp, ch metricChan) (float64, error) {
		return get(s, ch, parityVpnFilter, parityPageSize)
	})
}

func byVpnAndItemPaged(name string, k brokerKind, get func(*semp.Semp, metricChan, string, string, int64) (float64, error)) target {
	return registered(name, k, "byVpnAndItemPaged", get, func(s *semp.Semp, ch metricChan) (float64, error) {
		return get(s, ch, parityVpnFilter, parityItemFilter, parityPageSize)
	})
}

// special is a target with its own adapter function in scrapeTargets.go.
func special(name string, k brokerKind, adapter string, call func(*semp.Semp, metricChan) (float64, error)) target {
	return target{Name: name, Kind: k, Adapter: adapter, Call: call, getter: "GetClientMessageSpoolStatsSemp1",
		source: fmt.Sprintf("(%q, %s, %s)", name, k, adapter)}
}

// targets is the table of today's 49 scrape targets (QueueStatsV2 is dropped by the rebuild).
var targets = []target{
	noFilter("Version", anyBroker, (*semp.Semp).GetVersionSemp1),
	noFilter("Health", softwareBrokerOnly, (*semp.Semp).GetHealthSemp1),
	byItem("StorageElement", softwareBrokerOnly, (*semp.Semp).GetStorageElementSemp1),
	noFilter("Disk", hardwareBrokerOnly, (*semp.Semp).GetDiskSemp1),
	noFilter("Raid", hardwareBrokerOnly, (*semp.Semp).GetRaidSemp1),
	noFilter("Memory", anyBroker, (*semp.Semp).GetMemorySemp1),
	byItem("Interface", anyBroker, (*semp.Semp).GetInterfaceSemp1),
	byItem("InterfaceHW", hardwareBrokerOnly, (*semp.Semp).GetInterfaceHWSemp1),
	noFilter("GlobalStats", anyBroker, (*semp.Semp).GetGlobalStatsSemp1),
	noFilter("GlobalSystemInfo", anyBroker, (*semp.Semp).GetGlobalSystemInfoSemp1),
	noFilter("Spool", anyBroker, (*semp.Semp).GetSpoolSemp1),
	noFilter("SpoolStats", anyBroker, (*semp.Semp).GetSpoolStatsSemp1),
	noFilter("Redundancy", anyBroker, (*semp.Semp).GetRedundancySemp1),
	noFilter("Alarm", hardwareBrokerOnly, (*semp.Semp).GetAlarmSemp1),
	noFilter("Environment", hardwareBrokerOnly, (*semp.Semp).GetEnvironmentSemp1),
	noFilter("Hardware", hardwareBrokerOnly, (*semp.Semp).GetHardwareSemp1),
	noFilter("ClockDetail", hardwareBrokerOnly, (*semp.Semp).GetClockDetailSemp1),
	noFilter("ReplicationStats", anyBroker, (*semp.Semp).GetReplicationStatsSemp1),
	noFilter("ConfigSyncRouter", anyBroker, (*semp.Semp).GetConfigSyncRouterSemp1),
	noFilter("ConfigSync", anyBroker, (*semp.Semp).GetConfigSyncSemp1),
	byVpnPaged("Vpn", anyBroker, (*semp.Semp).GetVpnSemp1),
	byVpn("VpnReplication", anyBroker, (*semp.Semp).GetVpnReplicationSemp1),
	byVpnPaged("ConfigSyncVpn", anyBroker, (*semp.Semp).GetConfigSyncVpnSemp1),
	byVpnAndItemPaged("Bridge", anyBroker, (*semp.Semp).GetBridgeSemp1),
	byVpnAndItem("BridgeRemote", anyBroker, (*semp.Semp).GetBridgeRemoteSemp1),
	byVpnAndItemPaged("BridgeDetail", anyBroker, (*semp.Semp).GetBridgeDetailSemp1),
	byVpnAndItemPaged("BridgeClientCert", anyBroker, (*semp.Semp).GetBridgeClientCertSemp1),
	byVpnPaged("VpnSpool", anyBroker, (*semp.Semp).GetVpnSpoolSemp1),
	byVpnAndItem("Client", anyBroker, (*semp.Semp).GetClientSemp1),
	byVpn("ClientProfile", anyBroker, (*semp.Semp).GetClientProfileSemp1),
	byVpnAndItem("ClientSlowSubscriber", anyBroker, (*semp.Semp).GetClientSlowSubscriberSemp1),
	byItemPaged("ClientStats", anyBroker, (*semp.Semp).GetClientStatsSemp1),
	byItem("ClientConnections", anyBroker, (*semp.Semp).GetClientConnectionStatsSemp1),
	special("ClientMessageSpoolStats", anyBroker, "scrapeClientMessageSpoolStats", func(s *semp.Semp, ch metricChan) (float64, error) {
		return s.GetClientMessageSpoolStatsSemp1(ch, parityVpnFilter, parityPageSize)
	}),
	byItem("ClientMessageSpoolEgress", anyBroker, (*semp.Semp).GetClientMessageSpoolEgressSemp1),
	byVpnAndItem("ClusterLinks", anyBroker, (*semp.Semp).GetClusterLinksSemp1),
	byVpnPaged("VpnStats", anyBroker, (*semp.Semp).GetVpnStatsSemp1),
	byVpnAndItemPaged("BridgeStats", anyBroker, (*semp.Semp).GetBridgeStatsSemp1),
	byVpnAndItemPaged("QueueRates", anyBroker, (*semp.Semp).GetQueueRatesSemp1),
	byVpnAndItemPaged("QueueStats", anyBroker, (*semp.Semp).GetQueueStatsSemp1),
	byVpnAndItemPaged("QueueDetails", anyBroker, (*semp.Semp).GetQueueDetailsSemp1),
	byVpnAndItemPaged("TopicEndpointRates", anyBroker, (*semp.Semp).GetTopicEndpointRatesSemp1),
	byVpnAndItemPaged("TopicEndpointStats", anyBroker, (*semp.Semp).GetTopicEndpointStatsSemp1),
	byVpnAndItemPaged("TopicEndpointDetails", anyBroker, (*semp.Semp).GetTopicEndpointDetailsSemp1),
	byVpnAndItemPaged("RestConsumerStats", anyBroker, (*semp.Semp).GetRestConsumerStatsSemp1),
	byVpnAndItemPaged("RdpStats", anyBroker, (*semp.Semp).GetRdpStatsSemp1),
	byVpnAndItem("RdpInfo", anyBroker, (*semp.Semp).GetRdpInfoSemp1),
	byVpnAndItemPaged("MqttSession", anyBroker, (*semp.Semp).GetMqttSessionSemp1),
	noFilter("StatsClientDetail", anyBroker, (*semp.Semp).GetStatsClientDetailSemp1),
}

func TestTargetsMirrorScrapeTargets(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../exporter/scrapeTargets.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	registrations := 0
	for _, line := range strings.Split(src, "\n") {
		trim := strings.TrimSpace(line)
		if (strings.HasPrefix(trim, "target(\"") || strings.HasPrefix(trim, "targetWithoutV1Alias(\"")) &&
			!strings.Contains(trim, "\"QueueStatsV2\"") {
			registrations++
		}
	}
	if registrations != len(targets) {
		t.Errorf("scrapeTargets.go registers %d targets, the table has %d", registrations, len(targets))
	}
	seen := map[string]bool{}
	for _, tg := range targets {
		if seen[tg.Name] {
			t.Errorf("target %s is in the table twice", tg.Name)
		}
		seen[tg.Name] = true
		if !strings.Contains(src, tg.source) {
			t.Errorf("target %s: scrapeTargets.go has no registration %s", tg.Name, tg.source)
		}
		if _, err := os.Stat(sempTestdata + "/semp1/" + tg.Getter() + ".xml"); err != nil {
			t.Errorf("target %s: no synthetic reply for %s: %v", tg.Name, tg.Getter(), err)
		}
	}
}

func TestTargetsMatchAliases(t *testing.T) {
	t.Parallel()
	aliases, err := loadAliases("../showcmd/testdata/aliases.ini")
	if err != nil {
		t.Fatal(err)
	}
	inTable := map[string]bool{}
	for _, tg := range targets {
		inTable[tg.Name] = true
		if _, ok := aliases[tg.Name]; !ok {
			t.Errorf("target %s is in the table but not in aliases.ini", tg.Name)
		}
	}
	for name := range aliases {
		base := strings.TrimSuffix(name, "V1")
		if _, hasBase := aliases[base]; name != base && hasBase {
			continue // the ...V1 spelling of another alias
		}
		if !inTable[name] {
			t.Errorf("alias %s of aliases.ini is missing from the table of targets", name)
		}
	}
}

// TestTargetsMatchCatalogLegacyTargets checks that every target of the table is a legacy target of the catalog
// (overrides/legacy.txt) with the form and the platform that its alias and broker kind give, and that the form is
// the one the show engine resolves the alias to.
func TestTargetsMatchCatalogLegacyTargets(t *testing.T) {
	t.Parallel()
	aliases, err := loadAliases("../showcmd/testdata/aliases.ini")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	engine, err := showcmd.NewEngine(cat, nil)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*catalog.LegacyTarget{}
	for _, cmd := range cat.Commands {
		for _, lt := range cmd.Legacy {
			byName[lt.Name] = lt
		}
	}
	if len(byName) != len(targets) {
		t.Errorf("the catalog has %d legacy targets, the table %d", len(byName), len(targets))
	}
	for _, tg := range targets {
		lt, ok := byName[tg.Name]
		if !ok {
			t.Errorf("target %s has no legacy target in the catalog", tg.Name)
			continue
		}
		if form := showForm(aliases[tg.Name]); lt.Form != form {
			t.Errorf("target %s: form %q in the catalog, %q in aliases.ini", tg.Name, lt.Form, form)
		}
		if want := catalog.Platform(tg.platform()); want != lt.Platform && !(want == "" && lt.Platform == catalog.Both) {
			t.Errorf("target %s: platform %q in the catalog, %q for its broker kind", tg.Name, lt.Platform, tg.platform())
		}
		p := catalog.Software
		if lt.Platform == catalog.Appliance {
			p = catalog.Appliance
		}
		req, err := engine.ResolveString(strings.NewReplacer("${vpn}", "v*", "${item}", "i*").Replace(aliases[tg.Name]), p)
		if err != nil {
			t.Errorf("target %s: %v", tg.Name, err)
			continue
		}
		if req.Form() != lt.Form {
			t.Errorf("target %s: the alias resolves to form %q, the catalog has %q", tg.Name, req.Form(), lt.Form)
		}
	}
}

// loadAliases reads the [alias] section of aliases.ini: name -> show value.
func loadAliases(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading the alias table: %w", err)
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		name, value, ok := strings.Cut(line, "=")
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") || !ok {
			continue
		}
		out[strings.TrimSpace(name)] = strings.TrimSpace(value)
	}
	return out, nil
}

// showForm returns the command and keywords of a show value: "queue:stats(name=${item})" -> "queue:stats".
func showForm(value string) string {
	form, _, _ := strings.Cut(value, "(")
	return form
}
