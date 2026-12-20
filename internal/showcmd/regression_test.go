package showcmd

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

// The legacy alias regression: every alias in testdata/aliases.ini, expanded with these filters and built with this
// page size, must send the request that today's getter sends in its golden file (aliases_golden.txt names it).
const (
	aliasFile       = "testdata/aliases.ini"
	aliasGoldenFile = "testdata/aliases_golden.txt"
	getterGoldenDir = "../semp/testdata/golden"
	aliasSection    = "[alias]"
	regressionVPN   = "vpn*"
	regressionItem  = "item*"
	regressionPage  = 7
	goldenOKSection = "## ok"
	goldenRequest   = "request[1]: POST /SEMP "
)

// aliasException is a getter whose golden request the engine does not reproduce byte for byte: rpc pins what the
// engine sends instead.
type aliasException struct {
	rpc, reason string
}

// Reasons for a difference from today's request. differsOnlyBy checks that an exception's rpc differs from the golden
// request in these ways and no other.
const (
	reasonPaging = "the engine adds count and num-elements wherever the resolved branch allows them; today's getter " +
		"asks for the whole reply in one page"
	reasonSpelling = "same XML, other spelling: today's command string writes an empty element as <x></x> or the end " +
		"tag as </show >; the token writer writes <x/> and </show>"
	reasonVPNAsName = "legacy quirk: the getter puts the VPN filter into the client name; the golden harness passes " +
		"item* as that filter, the alias keeps ${vpn} in name, so the engine sends <name>vpn*</name>"
	pagingElements = "<count/><num-elements>7</num-elements>"
	quirkGolden    = "<name>" + regressionItem + "</name>"
	quirkEngine    = "<name>" + regressionVPN + "</name>"
	showEndTyped   = "</show >"
	showEnd        = "</show>"
)

// aliasExceptions is keyed by golden file, so an alias and its ...V1 spelling share one entry. Keep it minimal.
var aliasExceptions = map[string]aliasException{
	"GetBridgeRemoteSemp1.golden": {reason: reasonPaging,
		rpc: "<rpc><show><bridge><bridge-name-pattern>item*</bridge-name-pattern><vpn-name-pattern>vpn*</vpn-name-pattern><count/><num-elements>7</num-elements></bridge></show></rpc>"},
	"GetClientConnectionStatsSemp1.golden": {reason: reasonPaging,
		rpc: "<rpc><show><client><name>item*</name><connections/><count/><num-elements>7</num-elements></client></show></rpc>"},
	"GetClientMessageSpoolEgressSemp1.golden": {reason: reasonPaging,
		rpc: "<rpc><show><client><name>item*</name><message-spool/><egress/><count/><num-elements>7</num-elements><connected/></client></show></rpc>"},
	"GetClientProfileSemp1.golden": {reason: reasonPaging,
		rpc: "<rpc><show><client-profile><name>*</name><vpn-name>vpn*</vpn-name><detail/><count/><num-elements>7</num-elements></client-profile></show></rpc>"},
	"GetClientSemp1.golden": {reason: reasonPaging,
		rpc: "<rpc><show><client><name>item*</name><vpn-name>vpn*</vpn-name><count/><num-elements>7</num-elements><connected/></client></show></rpc>"},
	"GetClientSlowSubscriberSemp1.golden": {reason: reasonPaging,
		rpc: "<rpc><show><client><name>item*</name><vpn-name>vpn*</vpn-name><count/><num-elements>7</num-elements><slow-subscriber/></client></show></rpc>"},
	"GetClusterLinksSemp1.golden": {reason: reasonPaging,
		rpc: "<rpc><show><cluster><cluster-name-pattern>vpn*</cluster-name-pattern><link-name-pattern>item*</link-name-pattern><count/><num-elements>7</num-elements></cluster></show></rpc>"},
	"GetConfigSyncRouterSemp1.golden": {reason: reasonPaging,
		rpc: "<rpc><show><config-sync><database/><router/><count/><num-elements>7</num-elements></config-sync></show></rpc>"},
	"GetConfigSyncSemp1.golden": {reason: reasonSpelling,
		rpc: "<rpc><show><config-sync/></show></rpc>"},
	"GetHealthSemp1.golden": {reason: reasonSpelling,
		rpc: "<rpc><show><system><health/></system></show></rpc>"},
	"GetRaidSemp1.golden": {reason: reasonSpelling,
		rpc: "<rpc><show><disk/></show></rpc>"},
	"GetRdpInfoSemp1.golden": {reason: reasonPaging + "; " + reasonSpelling,
		rpc: "<rpc><show><message-vpn><vpn-name>vpn*</vpn-name><rest/><rest-delivery-point/><rdp-name>item*</rdp-name><count/><num-elements>7</num-elements></message-vpn></show></rpc>"},
	"GetRdpStatsSemp1.golden": {reason: reasonSpelling,
		rpc: "<rpc><show><message-vpn><vpn-name>vpn*</vpn-name><rest/><rest-delivery-point/><rdp-name>item*</rdp-name><stats/><count/><num-elements>7</num-elements></message-vpn></show></rpc>"},
	"GetRestConsumerStatsSemp1.golden": {reason: reasonSpelling,
		rpc: "<rpc><show><message-vpn><vpn-name>vpn*</vpn-name><rest/><rest-consumer/><rest-consumer-name>item*</rest-consumer-name><stats/><count/><num-elements>7</num-elements></message-vpn></show></rpc>"},
	"GetSpoolSemp1.golden": {reason: reasonPaging + "; " + reasonSpelling,
		rpc: "<rpc><show><message-spool><detail/><count/><num-elements>7</num-elements></message-spool></show></rpc>"},
	"GetSpoolStatsSemp1.golden": {reason: reasonPaging,
		rpc: "<rpc><show><message-spool><stats/><count/><num-elements>7</num-elements></message-spool></show></rpc>"},
	"GetClientMessageSpoolStatsSemp1.golden": {reason: reasonVPNAsName,
		rpc: "<rpc><show><client><name>vpn*</name><message-spool-stats/><count/><num-elements>7</num-elements></client></show></rpc>"},
}

func TestLegacyAliasRegression(t *testing.T) {
	entries := readAliasINI(t)
	golden := readAliasGolden(t)
	e, err := NewEngine(realCatalog(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	table, err := NewAliasTable(e, entries)
	if err != nil {
		for _, a := range entries {
			if _, err := NewAliasTable(e, []AliasEntry{a}); err != nil {
				t.Error(err)
			}
		}
		t.Fatalf("alias table: %v", err)
	}
	if len(golden) != len(entries) {
		t.Errorf("%s has %d aliases, %s %d", aliasFile, len(entries), aliasGoldenFile, len(golden))
	}
	used := map[string]bool{}
	for _, a := range entries {
		g, ok := golden[a.Name]
		if !ok {
			t.Errorf("alias %s has no line in %s", a.Name, aliasGoldenFile)
			continue
		}
		want := goldenRPC(t, g.file)
		ex, isException := aliasExceptions[g.file]
		used[g.file] = used[g.file] || isException
		filter := regressionVPN + "|" + regressionItem
		expect := want
		if isException {
			expect = ex.rpc
		}
		for _, p := range g.platforms {
			v, err := table.Expand(a.Name, filter)
			if err != nil {
				t.Errorf("%s: %v", a.Name, err)
				continue
			}
			req, err := e.Resolve(v, p)
			if err != nil {
				t.Errorf("%s on %s: %v", a.Name, p, err)
				continue
			}
			rpc, err := req.RPC(regressionPage)
			if err != nil {
				t.Errorf("%s on %s: %v", a.Name, p, err)
				continue
			}
			if string(rpc) != expect {
				t.Errorf("%s on %s (%s, canonical %s):\n got %s\nwant %s", a.Name, p, g.file, req.Canonical(), rpc, expect)
			}
			if isException && string(rpc) == want {
				t.Errorf("%s: the exception for %s is not needed: the engine sends the golden request", a.Name, g.file)
			}
			if isException && !differsOnlyBy(want, ex.rpc, ex.reason) {
				t.Errorf("%s: the exception for %s differs from the golden request in more than: %s", a.Name, g.file,
					ex.reason)
			}
		}
	}
	for file := range aliasExceptions {
		if !used[file] {
			t.Errorf("exception for %s matches no alias", file)
		}
	}
}

// emptyElement matches <x></x>, which the token writer spells <x/>.
var emptyElement = regexp.MustCompile(`<([a-z][a-z0-9-]*)></([a-z][a-z0-9-]*)>`)

// differsOnlyBy reports whether got equals the golden request once the differences the reason names are undone.
func differsOnlyBy(golden, got, reason string) bool {
	if strings.Contains(reason, reasonSpelling) {
		golden = strings.ReplaceAll(golden, showEndTyped, showEnd)
		golden = emptyElement.ReplaceAllStringFunc(golden, func(m string) string {
			p := emptyElement.FindStringSubmatch(m)
			if p[1] != p[2] {
				return m
			}
			return "<" + p[1] + "/>"
		})
	}
	if strings.Contains(reason, reasonVPNAsName) {
		golden = strings.Replace(golden, quirkGolden, quirkEngine, 1)
	}
	if strings.Contains(reason, reasonPaging) && !strings.Contains(golden, pagingElements) {
		got = strings.Replace(got, pagingElements, "", 1)
	}
	return got == golden
}

type aliasGolden struct {
	file      string
	platforms []catalog.Platform
}

func readAliasINI(t *testing.T) []AliasEntry {
	t.Helper()
	var entries []AliasEntry
	in := false
	for n, line := range readLines(t, aliasFile) {
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "["):
			in = line == aliasSection
		case in:
			name, value, ok := strings.Cut(line, "=")
			if !ok {
				t.Fatalf("%s:%d: no = in %q", aliasFile, n+1, line)
			}
			entries = append(entries, AliasEntry{Name: strings.TrimSpace(name), Value: strings.TrimSpace(value)})
		}
	}
	return entries
}

func readAliasGolden(t *testing.T) map[string]aliasGolden {
	t.Helper()
	platforms := map[string][]catalog.Platform{
		"software":  {catalog.Software},
		"appliance": {catalog.Appliance},
		"both":      {catalog.Software, catalog.Appliance},
	}
	out := map[string]aliasGolden{}
	for n, line := range readLines(t, aliasGoldenFile) {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 3 || platforms[f[2]] == nil {
			t.Fatalf("%s:%d: want <alias> <golden file> <software|appliance|both>, got %q", aliasGoldenFile, n+1, line)
		}
		out[f[0]] = aliasGolden{file: f[1], platforms: platforms[f[2]]}
	}
	return out
}

// goldenRPC returns the first request of the ok case of a getter golden file.
func goldenRPC(t *testing.T, file string) string {
	t.Helper()
	ok := false
	for _, line := range readLines(t, filepath.Join(getterGoldenDir, file)) {
		if strings.HasPrefix(line, "## ") {
			ok = line == goldenOKSection
			continue
		}
		if rpc, found := strings.CutPrefix(line, goldenRequest); ok && found {
			return rpc
		}
	}
	t.Fatalf("%s: no %q line under %q", file, goldenRequest, goldenOKSection)
	return ""
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var lines []string
	s := bufio.NewScanner(f)
	for s.Scan() {
		lines = append(lines, strings.TrimSpace(s.Text()))
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	return lines
}
