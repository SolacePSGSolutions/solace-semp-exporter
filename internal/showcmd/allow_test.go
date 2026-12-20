package showcmd

import (
	"errors"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

func TestNewAllowList(t *testing.T) {
	cat := testCatalog(t)
	a, err := NewAllowList(cat, []string{" log ", "subscriptions", "queue:held"})
	if err != nil {
		t.Fatal(err)
	}
	gated := func(target string) catalog.Policy { return catalog.Policy{Class: catalog.Gated, Target: target} }
	tests := []struct {
		command string
		p       catalog.Policy
		want    bool
	}{
		{"log", gated("log"), true},
		{"queue", gated("*:subscriptions"), true},
		{"client", gated("*:subscriptions"), true},
		{"queue", gated("queue:held"), true},
		{"queue", gated("*:messages"), false},
		{"other", gated("other"), false},
		{"queue", catalog.Policy{Class: catalog.Blocked, Target: "*:subscriptions"}, false},
		{"queue", catalog.Policy{Class: catalog.Open}, false},
	}
	for _, tt := range tests {
		if got := a.opens(tt.command, tt.p); got != tt.want {
			t.Errorf("opens(%s, %+v) = %v, want %v", tt.command, tt.p, got, tt.want)
		}
	}
	held, err := NewAllowList(cat, []string{"held"})
	if err != nil || !held.opens("queue", gated("queue:held")) {
		t.Errorf("held opens queue:held: %v", err)
	}
	var none *AllowList
	if none.opens("log", gated("log")) {
		t.Error("a nil allow list opens nothing")
	}
}

func TestNewAllowListErrors(t *testing.T) {
	cat := testCatalog(t)
	tests := []struct {
		entry string
		want  []string
	}{
		{"", []string{`allow entry "": an empty entry`}},
		{"queue:", []string{"want <command>, <element> or <command>:<element>"}},
		{":held", []string{"want <command>"}},
		{"queue:a:b", []string{"want <command>"}},
		{"nosuch:held", []string{`no show command "nosuch" in the catalog`}},
		{"queue", []string{"show queue is open; it needs no allow entry"}},
		{"debug", []string{"show debug is blocked: never run; the allow list cannot open it"}},
		{"secret", []string{"show secret is blocked: never sent; the allow list cannot open it"}},
		{"semp-api", []string{"show semp-api has no reply schema"}},
		{"oldest", []string{"oldest is gated only because it is sent with *:messages (lists messages); allow messages instead"}},
		{"queue:oldest", []string{"allow messages instead"}},
		{"count", []string{"count is blocked (paging token); the allow list cannot open it"}},
		{"stats", []string{"stats is open; it needs no allow entry"}},
		{"queue:stats", []string{"stats is open"}},
		{"client:held", []string{"held names no command or element in the catalog"}},
		{"nosuch", []string{"nosuch names no command or element in the catalog", "valid: held, locked, log, messages, subscriptions"}},
	}
	for _, tt := range tests {
		a, err := NewAllowList(cat, []string{tt.entry})
		if a != nil {
			t.Errorf("%q: got a list with the error", tt.entry)
		}
		wantErr(t, err, ErrInvalid, tt.want...)
		if e := (*Error)(nil); errors.As(err, &e) && e.Param != tt.entry {
			t.Errorf("%q: Param = %q", tt.entry, e.Param)
		}
	}
}
