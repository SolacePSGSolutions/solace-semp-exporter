package showcmd

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

func TestAliasTable(t *testing.T) {
	e := testEngine(t)
	table, err := NewAliasTable(e, []AliasEntry{
		{"QueueStats", "queue:stats(${vpn}|${item})"},
		{"QueueNamed", "queue:stats(name=${item}|vpn-name=${vpn})"},
		{"ClientStats", "client:stats(name=${item})"},
		{"Version", "version"},
		{"Prefixed", "queue:detail(name=dmq-${item}-${vpn})"},
		{"Health", "system:health"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(table.Names(), ","); got != "ClientStats,Health,Prefixed,QueueNamed,QueueStats,Version" {
		t.Errorf("names = %s", got)
	}
	tests := []struct {
		name, filter string
		want         Value
	}{
		{"QueueStats", "prod*|q1", Value{Command: "queue", Keywords: []string{"stats"}, Positional: []string{"prod*", "q1"}}},
		{"QueueStats", "a|b|metric-filter", Value{Command: "queue", Keywords: []string{"stats"}, Positional: []string{"a", "b"}}},
		{"QueueNamed", "v|q", Value{Command: "queue", Keywords: []string{"stats"}, Named: []Named{{"name", "q"}, {"vpn-name", "v"}}}},
		{"ClientStats", "ignored|c*", Value{Command: "client", Keywords: []string{"stats"}, Named: []Named{{"name", "c*"}}}},
		{"ClientStats", "|c*", Value{Command: "client", Keywords: []string{"stats"}, Named: []Named{{"name", "c*"}}}},
		{"Version", "*|*", Value{Command: "version", Keywords: []string{}}},
		{"Prefixed", "${item}|x", Value{Command: "queue", Keywords: []string{"detail"}, Named: []Named{{"name", "dmq-x-${item}"}}}},
		{"QueueStats", "a=b|x\\|y", Value{Command: "queue", Keywords: []string{"stats"}, Positional: []string{"a=b", `x\`}}},
	}
	for _, tt := range tests {
		got, err := table.Expand(tt.name, tt.filter)
		if err != nil {
			t.Errorf("%s=%s: %v", tt.name, tt.filter, err)
			continue
		}
		if !reflect.DeepEqual(*got, tt.want) {
			t.Errorf("%s=%s: %+v, want %+v", tt.name, tt.filter, *got, tt.want)
		}
	}
	// A substituted | stays inside its value: it cannot add a part.
	v, err := table.Expand("QueueNamed", "v|q")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Resolve(v, catalog.Software); err != nil {
		t.Error(err)
	}
	// Health resolves on software brokers only; on an appliance the request is refused, the table is not.
	h, _ := table.Expand("Health", "*|*")
	if _, err := e.Resolve(h, catalog.Appliance); !errors.Is(err, ErrInvalid) {
		t.Errorf("Health on an appliance: %v", err)
	}
}

func TestAliasExpandErrors(t *testing.T) {
	e := testEngine(t)
	table, err := NewAliasTable(e, []AliasEntry{{"QueueStats", "queue:stats(${vpn}|${item})"},
		{"QueueDetail", "queue:detail(name=${item})"}})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, filter string
		want         []string
	}{
		{"Queuestats", "*|*", []string{`unknown alias "Queuestats"`, "valid: QueueDetail, QueueStats"}},
		{"Nothing", "*|*", []string{`unknown alias "Nothing"; define it in the alias table`}},
		{"QueueStats", "*", []string{`alias "QueueStats": the filter "*" has 1 part(s); give <vpn filter>|<item filter>`}},
		{"QueueStats", "a\nb", []string{`the filter "a\nb" has 1 part(s)`}},
		{"QueueStats", strings.Repeat("x", 100), []string{`the filter "` + strings.Repeat("x", maxQuoted) + `"... (100 bytes)`}},
		{strings.Repeat("Q", 1<<20), "*|*", []string{"alias name of 1048576 bytes", "at most 128"}},
		{"Queue\nStats", "*|*", []string{`malformed alias name "Queue\nStats"`}},
		{"Queue\x1b[0m", "*|*", []string{`malformed alias name "Queue\x1b[0m"`}},
		{"QueueStats", "|*", []string{"a substituted value is empty"}},
		{"QueueDetail", "*|a\x00", []string{"control or non-XML character"}},
	}
	for _, tt := range tests {
		v, err := table.Expand(tt.name, tt.filter)
		if v != nil {
			t.Errorf("%s=%q: got a value with the error", tt.name, tt.filter)
		}
		wantErr(t, err, ErrInvalid, tt.want...)
		if err != nil && strings.ContainsAny(err.Error(), "\n\x1b") {
			t.Errorf("%q: the error carries a raw control character: %q", tt.name, err)
		}
	}
	// The expansion does not share the template's keyword slice.
	v, err := table.Expand("QueueStats", "*|*")
	if err != nil {
		t.Fatal(err)
	}
	v.Keywords[0] = "detail"
	if again, _ := table.Expand("QueueStats", "*|*"); again.Keywords[0] != "stats" {
		t.Errorf("changing an expansion changed the template: %v", again.Keywords)
	}
}

func TestNewAliasTableErrors(t *testing.T) {
	e := testEngine(t)
	tests := []struct {
		entries []AliasEntry
		kind    error
		want    []string
	}{
		{[]AliasEntry{{"Bad Name", "version"}}, ErrInvalid, []string{`alias Bad Name = version: malformed alias name "Bad Name"`}},
		{[]AliasEntry{{"", "version"}}, ErrInvalid, []string{"empty alias name"}},
		{[]AliasEntry{{"V", "version"}, {"V", "version"}}, ErrInvalid, []string{"alias V is defined twice"}},
		{[]AliasEntry{{"V", "version("}}, ErrInvalid, []string{"does not end with )"}},
		{[]AliasEntry{{"Q", "queue:stats(name=${name})"}}, ErrInvalid, []string{"unknown placeholder ${name}; use ${vpn} or ${item}"}},
		{[]AliasEntry{{"Q", "queue:stats(name=${item)"}}, ErrInvalid, []string{"unterminated placeholder"}},
		{[]AliasEntry{{"Q", "queue:stats(${x}|${item})"}}, ErrInvalid, []string{"unknown placeholder ${x}"}},
		{[]AliasEntry{{"Q", "queue:${vpn}"}}, ErrInvalid, []string{"placeholders such as ${vpn} go in values only"}},
		{[]AliasEntry{{"Q", "queue:stat(${vpn}|${item})"}}, ErrInvalid, []string{"software:", `unknown keyword "stat"`, "appliance:"}},
		{[]AliasEntry{{"Q", "nosuch"}}, ErrInvalid, []string{`unknown show command "nosuch"`}},
		{[]AliasEntry{{"Q", "typed(level=${item})"}}, ErrInvalid, []string{"it is not an integer"}},
		{[]AliasEntry{{"L", "log:event"}}, ErrForbidden, []string{"alias L = log:event:", `"log" is gated`}},
		{[]AliasEntry{{"S", "queue:subscriptions(${vpn}|${item})"}}, ErrForbidden, []string{"add subscriptions to allow"}},
		{[]AliasEntry{{"H", "hardware:details"}, {"X", "hardware(x|*)"}}, ErrInvalid, []string{"show hardware has no VPN filter slot"}},
	}
	for _, tt := range tests {
		table, err := NewAliasTable(e, tt.entries)
		if table != nil {
			t.Errorf("%+v: got a table with the error", tt.entries)
		}
		if !errors.Is(err, tt.kind) {
			t.Errorf("%+v: error %v, want kind %v", tt.entries, err, tt.kind)
		}
		for _, w := range tt.want {
			if err == nil || !strings.Contains(err.Error(), w) {
				t.Errorf("%+v: error %v, want %q", tt.entries, err, w)
			}
		}
	}
	// An allow entry opens a gated alias.
	if _, err := NewAliasTable(testEngine(t, "log"), []AliasEntry{{"L", "log:event"}}); err != nil {
		t.Error(err)
	}
}
