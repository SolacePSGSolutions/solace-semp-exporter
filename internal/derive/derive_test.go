package derive

import (
	"math"
	"strings"
	"testing"
	"time"
)

// certText is an openssl-text dump: the issuer's CN comes before the subject's, and the labels are space-padded.
const certText = `Certificate:
    Data:
        Issuer: C=US, O=Issuer
            CN=Issuer CA
        Validity
            Not Before: Jan  2 03:04:05 2026 GMT
            Not After : Sep  9 13:17:19 2026 GMT
        Subject: C=US
            CN=bridge.example.com
        Subject Public Key Info:
`

func TestValueFunctions(t *testing.T) {
	notAfter := float64(time.Date(2026, 9, 9, 13, 17, 19, 0, time.UTC).Unix())
	notBefore := float64(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).Unix())
	tests := []struct {
		name    string
		fn      string
		in      []string
		want    float64
		wantErr string
	}{
		{"cert expiry, space-padded day", "cert_expiry", []string{certText}, notAfter, ""},
		{"cert not before", "cert_not_before", []string{certText}, notBefore, ""},
		{"cert not before needs a readable not after", "cert_not_before", []string{"Not Before: Jan  2 03:04:05 2026 GMT"}, 0, "not found"},
		{"cert configured", "cert_configured", []string{certText}, 1, ""},
		{"cert configured without dates", "cert_configured", []string{"nothing here"}, 0, ""},
		{"cert configured with a bad date", "cert_configured", []string{"Not After : yesterday"}, 0, ""},
		{"bool true", "parse_bool", []string{"true"}, 1, ""},
		{"bool T, spaces", "parse_bool", []string{" T "}, 1, ""},
		{"bool 1", "parse_bool", []string{"1"}, 1, ""},
		{"bool False", "parse_bool", []string{"False"}, 0, ""},
		{"bool 0", "parse_bool", []string{"0"}, 0, ""},
		{"bool f", "parse_bool", []string{"f"}, 0, ""},
		{"bool empty", "parse_bool", []string{""}, 0, ""},
		{"bool tRUE", "parse_bool", []string{"tRUE"}, 0, "not a boolean"},
		{"bool yes", "parse_bool", []string{"yes"}, 0, "not a boolean"},
		{"cert without the label", "cert_expiry", []string{"nothing here"}, 0, "not found"},
		{"cert with a bad date", "cert_expiry", []string{"Not After : yesterday"}, 0, "failed to parse validity"},
		{"version", "version_number", []string{"soltr_10.2.1.14"}, 10002001014, ""},
		{"version of three parts", "version_number", []string{"soltr_9.10.1"}, 9010001, ""},
		{"version of text reads 0", "version_number", []string{"soltr_x.y"}, 0, ""},
		{"version of nothing reads 0", "version_number", []string{""}, 0, ""},
		{"primary, local active", "local_active", []string{"Primary", "Local Active", "Shutdown"}, 1, ""},
		{"primary, backup is active", "local_active", []string{"Primary", "Mate Active", "Local Active"}, 0, ""},
		{"backup, local active", "local_active", []string{"Backup", "Shutdown", "Local Active"}, 1, ""},
		{"backup, primary is active", "local_active", []string{"Backup", "Local Active", "Mate Active"}, 0, ""},
		{"monitor", "local_active", []string{"Monitor", "Local Active", "Local Active"}, 0, ""},
		{"sum", "sum", []string{"1", "2.5", "3"}, 6.5, ""},
		{"sum with an absent leaf", "sum", []string{"4", ""}, 4, ""},
		{"sum of text", "sum", []string{"4", "x"}, 0, "not a finite number"},
		{"sum of infinity", "sum", []string{"Inf"}, 0, "not a finite number"},
		{"percent", "percent", []string{"25", "200"}, 12.5, ""},
		{"percent without a quota", "percent", []string{"25", "0"}, -1, ""},
		{"percent of a negative quota", "percent", []string{"25", "-5"}, -1, ""},
		{"percent of text", "percent", []string{"a", "2"}, 0, "not a finite number"},
		{"percent by text", "percent", []string{"1", "b"}, 0, "not a finite number"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, ok := LookupValue(tt.fn)
			if !ok || !v.Accepts(len(tt.in)) {
				t.Fatalf("%s does not take %d inputs", tt.fn, len(tt.in))
			}
			got, err := v.Fn(tt.in)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("%v %v, want %v", got, err, tt.want)
			}
		})
	}
}

func TestLabelFunctions(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"subject, not issuer", certText, "bridge.example.com"},
		{"no subject", "Issuer: CN=x\n", ""},
		{"empty", "", ""},
	}
	l, ok := LookupLabel("cert_common_name")
	if !ok {
		t.Fatal("no cert_common_name")
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := l.Fn([]string{tt.in}); err != nil || got != tt.want {
				t.Errorf("%q %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestLookupAndArity(t *testing.T) {
	for _, name := range ValueNames() {
		v, ok := LookupValue(name)
		if !ok || v.Fn == nil || v.Min < 1 {
			t.Errorf("value %s: %+v %v", name, v, ok)
		}
		if v.Accepts(v.Min - 1) {
			t.Errorf("%s accepts %d inputs", name, v.Min-1)
		}
		if !v.Accepts(v.Min) || (v.Max > 0 && v.Accepts(v.Max+1)) || (v.Max < 0 && !v.Accepts(v.Min+5)) {
			t.Errorf("%s arity %d..%d", name, v.Min, v.Max)
		}
	}
	for _, name := range LabelNames() {
		l, ok := LookupLabel(name)
		if !ok || !l.Accepts(1) || l.Accepts(0) || l.Accepts(2) {
			t.Errorf("label %s: %+v %v", name, l, ok)
		}
	}
	if _, ok := LookupValue("nope"); ok {
		t.Error("unknown value function found")
	}
	if _, ok := LookupLabel("nope"); ok {
		t.Error("unknown label function found")
	}
}
