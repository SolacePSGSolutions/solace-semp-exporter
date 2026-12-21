// Package derive holds the functions behind the derive(...) entries of overrides/legacy.txt: today's computed
// values and labels that need more than a leaf's text, ported from the getters of internal/semp with their exact
// semantics (a certificate's validity dates and common name, the numeric broker version, the local-active state of a
// redundancy pair, sums and percentages, a Go bool read as strconv.ParseBool does).
//
// A function reads leaf texts, the reply's text as written, and returns one number or one label value. A leaf that
// the reply does not have is passed as "" (the flattener passes "" for an absent leaf, and emits the metric unless
// every input was absent). A function that cannot compute a value returns an error, which the flattener counts as
// a bad value and drops the sample for (or emits 0 with the bad=0 option).
//
// The package keeps no state: Value and Label look a name up in a switch, so a caller never shares a registry.
// It does not import catalog or flatten.
package derive

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ValueFunc computes a metric value from leaf texts.
type ValueFunc func(in []string) (float64, error)

// LabelFunc computes a label value from leaf texts.
type LabelFunc func(in []string) (string, error)

// Value describes a derive function for metric values: how many leaf texts it takes and the function itself.
type Value struct {
	Min, Max int // the accepted number of inputs; Max < 0 for no upper limit
	Fn       ValueFunc
}

// Label describes a derive function for label values.
type Label struct {
	Min, Max int
	Fn       LabelFunc
}

// Accepts reports whether n inputs fit the function.
func (v Value) Accepts(n int) bool { return n >= v.Min && (v.Max < 0 || n <= v.Max) }

// Accepts reports whether n inputs fit the function.
func (l Label) Accepts(n int) bool { return n >= l.Min && (l.Max < 0 || n <= l.Max) }

// LookupValue returns the value function called name.
func LookupValue(name string) (Value, bool) {
	switch name {
	case "cert_expiry":
		return Value{1, 1, certTime("Not After")}, true
	case "cert_not_before":
		return Value{1, 1, certNotBefore}, true
	case "cert_configured":
		return Value{1, 1, certConfigured}, true
	case "parse_bool":
		return Value{1, 1, parseBool}, true
	case "version_number":
		return Value{1, 1, versionNumber}, true
	case "local_active":
		return Value{3, 3, localActive}, true
	case "sum":
		return Value{1, -1, sum}, true
	case "percent":
		return Value{2, 2, percent}, true
	}
	return Value{}, false
}

// LookupLabel returns the label function called name.
func LookupLabel(name string) (Label, bool) {
	if name == "cert_common_name" {
		return Label{1, 1, certCommonName}, true
	}
	return Label{}, false
}

// ValueNames lists the value functions, for error messages.
func ValueNames() []string {
	return []string{"cert_configured", "cert_expiry", "cert_not_before", "local_active", "parse_bool", "percent", "sum",
		"version_number"}
}

// LabelNames lists the label functions, for error messages.
func LabelNames() []string {
	return []string{"cert_common_name"}
}

// certTextValidityLayout is the openssl-text validity layout, e.g. "Sep  9 13:17:49 2026 GMT" (the day is
// space-padded).
const certTextValidityLayout = "Jan _2 15:04:05 2006 MST"

// certSubjectCN is anchored to the Subject block so that the issuer's CN, which is listed first, is not matched.
var certSubjectCN = regexp.MustCompile(`(?s)\n\s*Subject:.*?\n\s*CN=(.+?)\s*\n`)

// certTime returns the Unix time of a validity line of an openssl-text certificate dump (getBridgeClientCertSemp1.go
// parseCertTextTime). openssl space-pads the labels ("Not After :" vs "Not Before:"), so the line is split at the
// first ":" and the label compared without its spaces.
func certTime(label string) ValueFunc {
	return func(in []string) (float64, error) {
		for _, line := range strings.Split(in[0], "\n") {
			key, value, found := strings.Cut(line, ":")
			if !found || strings.Join(strings.Fields(key), " ") != label {
				continue
			}
			value = strings.TrimSpace(value)
			t, err := time.Parse(certTextValidityLayout, value)
			if err != nil {
				return 0, fmt.Errorf("failed to parse validity %q: %w", value, err)
			}
			return float64(t.Unix()), nil
		}
		return 0, fmt.Errorf("validity label %q not found in the certificate text", label)
	}
}

// certNotBefore is the "Not Before" time of a certificate dump that also has a readable "Not After" time: the getter
// emits the not-before gauge only for a certificate whose "Not After" parsed (getBridgeClientCertSemp1.go).
func certNotBefore(in []string) (float64, error) {
	if _, err := certTime("Not After")(in); err != nil {
		return 0, err
	}
	return certTime("Not Before")(in)
}

// certConfigured is 1 when the certificate dump has a readable "Not After" time, else 0: the getter reports a
// certificate it cannot read as not configured (getBridgeClientCertSemp1.go). It never fails.
func certConfigured(in []string) (float64, error) {
	if _, err := certTime("Not After")(in); err != nil {
		return 0, nil
	}
	return 1, nil
}

// parseBool reads a leaf the way encoding/xml fills a Go bool: the text without surrounding spaces through
// strconv.ParseBool (1 t T TRUE true True are 1; 0 f F FALSE false False are 0), and an empty text is false. Any
// other text is an error: today's getter fails as a whole on it (getRaidSemp1.go reload-required).
func parseBool(in []string) (float64, error) {
	text := strings.TrimSpace(in[0])
	if text == "" {
		return 0, nil
	}
	b, err := strconv.ParseBool(text)
	if err != nil {
		return 0, fmt.Errorf("%q is not a boolean: %w", in[0], err)
	}
	if b {
		return 1, nil
	}
	return 0, nil
}

// certCommonName returns the CN of the certificate's Subject block, or "" when there is none
// (getBridgeClientCertSemp1.go parseCertTextCN).
func certCommonName(in []string) (string, error) {
	m := certSubjectCN.FindStringSubmatch(in[0])
	if len(m) < 2 {
		return "", nil
	}
	return strings.TrimSpace(m[1]), nil
}

// versionNumber computes the number WWWXXXYYYZZZ of a broker version such as soltr_10.2.1.14: the "soltr_" prefix
// is dropped and every dot-separated part is written with %03v (getVersionSemp1.go). Text that does not give a
// number reads 0, as the getter ignores the parse error.
func versionNumber(in []string) (float64, error) {
	var b bytes.Buffer
	for _, s := range strings.Split(strings.TrimPrefix(in[0], "soltr_"), ".") {
		fmt.Fprintf(&b, "%03v", s)
	}
	v, _ := strconv.ParseFloat(b.String(), 64)
	return v, nil
}

// localActive is 1 when the role is Primary and the primary virtual router's activity is "Local Active", or the
// role is Backup and the backup virtual router's activity is "Local Active" (getRedundancySemp1.go). The inputs are
// the active-standby-role, the primary activity and the backup activity.
func localActive(in []string) (float64, error) {
	role := in[0]
	if role == "Primary" && in[1] == "Local Active" || role == "Backup" && in[2] == "Local Active" {
		return 1, nil
	}
	return 0, nil
}

// sum adds numbers; a text that is empty (an absent leaf) counts as 0, as a missing number reads 0 in the getters'
// structs (Spool egress flows count).
func sum(in []string) (float64, error) {
	total := 0.0
	for _, s := range in {
		if strings.TrimSpace(s) == "" {
			continue
		}
		v, err := parseNumber(s)
		if err != nil {
			return 0, err
		}
		total += v
	}
	return total, nil
}

// percent is in[0] / in[1] * 100, or -1 when in[1] is not positive: a message VPN can have no spool quota
// (getVpnSpoolSemp1.go; the getter rounds with math.Round, the metric's round option).
func percent(in []string) (float64, error) {
	cur, err := parseNumber(in[0])
	if err != nil {
		return 0, err
	}
	limit, err := parseNumber(in[1])
	if err != nil {
		return 0, err
	}
	if limit <= 0 {
		return -1, nil
	}
	return cur / limit * 100, nil
}

// parseNumber reads a number the way strconv does, with surrounding spaces allowed and an empty text reading 0;
// NaN and infinities are refused.
func parseNumber(s string) (float64, error) {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0, nil
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%q is not a finite number", s)
	}
	return v, nil
}
