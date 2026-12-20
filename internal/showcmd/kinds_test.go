package showcmd

import (
	"net/url"
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		query string
		want  Kind
		err   string
	}{
		{"", KindNone, ""},
		{"scrapeURI=https://broker:943&username=u&password=p&isHWBroker=true", KindNone, ""},
		{"show=version&show=queue:stats&scrapeURI=x", KindShow, ""},
		{"show=", KindShow, ""},
		{"m.QueueStats=*|*&m.VpnStats=*|*&username=u", KindAlias, ""},
		{"m.=x", KindAlias, ""},
		{"show=version&m.Version=*|*", KindNone, `a request uses show= lines or m. lines, not both (show= and "m.Version")`},
		{"show=version&m.%0AVersion%1B=*|*", KindNone, `(show= and "m.\nVersion\x1b")`},
		{"show=version&m." + strings.Repeat("V", 1<<20) + "=*|*", KindNone, `"m.` + strings.Repeat("V", maxQuoted-2) + `"... (1048578 bytes)`},
		{"Show=version&M.Version=x", KindNone, ""},
	}
	for _, tt := range tests {
		q, err := url.ParseQuery(tt.query)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Classify(q)
		if tt.err != "" {
			wantErr(t, err, ErrInvalid, tt.err)
		} else if err != nil {
			t.Errorf("%q: %v", tt.query, err)
		}
		if got != tt.want {
			t.Errorf("%q: kind %v, want %v", tt.query, got, tt.want)
		}
	}
	for k, want := range map[Kind]string{KindNone: "none", KindShow: "show", KindAlias: "alias"} {
		if k.String() != want {
			t.Errorf("Kind(%d).String() = %q, want %q", k, k.String(), want)
		}
	}
}
