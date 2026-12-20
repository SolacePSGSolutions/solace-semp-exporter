package replyfixture

import "math"

// numberSpec is the lexical space of a numeric XSD type as far as the generator needs it: whether the value is
// written with a fractional part, and the inclusive range it must stay in. The upper bound of the 64-bit unsigned
// types is math.MaxInt64: generated values are small, so the narrower bound is never reached.
type numberSpec struct {
	decimal  bool
	min, max int64
}

// numberSpecFor returns the spec of a numeric XSD type name (with its xs: prefix, or a named reply type).
func numberSpecFor(xsd string) (numberSpec, bool) {
	switch xsd {
	case "xs:long", "xs:integer":
		return numberSpec{min: math.MinInt64, max: math.MaxInt64}, true
	case "xs:int":
		return numberSpec{min: math.MinInt32, max: math.MaxInt32}, true
	case "xs:unsignedLong", "xs:nonNegativeInteger":
		return numberSpec{min: 0, max: math.MaxInt64}, true
	case "xs:positiveInteger":
		return numberSpec{min: 1, max: math.MaxInt64}, true
	case "xs:unsignedInt":
		return numberSpec{min: 0, max: math.MaxUint32}, true
	case "xs:short":
		return numberSpec{min: math.MinInt16, max: math.MaxInt16}, true
	case "xs:unsignedShort":
		return numberSpec{min: 0, max: math.MaxUint16}, true
	case "xs:byte":
		return numberSpec{min: math.MinInt8, max: math.MaxInt8}, true
	case "xs:unsignedByte":
		return numberSpec{min: 0, max: math.MaxUint8}, true
	case "xs:double", "xs:float", "xs:decimal":
		return numberSpec{decimal: true, min: math.MinInt32, max: math.MaxInt32}, true
	case "mqtt-qos-type":
		return numberSpec{min: 0, max: 2}, true
	}
	return numberSpec{}, false
}

// enumValues returns the non-empty values of a named string enumeration of the reply schemas, or nil for any other
// type. TestEnumTablesMatchSchemas keeps it equal to the named simple types in sempv1/.
func enumValues(xsd string) []string {
	switch xsd {
	case "dto-priority-type":
		return []string{"INV", "P1", "P2", "P3", "P4", "DA"}
	case "virtual-router-index":
		return []string{"primary", "backup", "internal"}
	case "configured-hash-algorithm":
		return []string{"default", "sha512crypt", "bcrypt"}
	case "operational-hash-algorithm":
		return []string{"invalid", "value-not-configured", "md5", "sha512crypt", "bcrypt"}
	case "cli-access-level":
		return []string{"read-only", "read-write", "admin", "none"}
	case "global-access-level":
		return []string{"none", "read-only", "read-write", "admin"}
	case "vpn-access-level":
		return []string{"none", "read-only", "read-write"}
	case "routing-mode-type":
		return []string{"dynamic-message-routing", "multi-node-routing"}
	case "rest-mode":
		return []string{"gateway", "messaging"}
	case "oauth-role-type":
		return []string{"client", "resource-server"}
	case "oauth-groups-claim-string-format-type":
		return []string{"single", "space-delimited"}
	case "trace-demo-state-type":
		return []string{"active", "inactive", "inactive-restart-required", "ready"}
	case "trace-mode-type":
		return []string{"demo", "inactive-license-required", "licensed"}
	case "logging-message-format-type":
		return []string{"text", "json"}
	case "destination-type":
		return []string{"remote-router", "client", "queue", "topic-endpoint"}
	case "redundancy-type":
		return []string{"primary", "backup", "static", "auto", "none"}
	case "persistence-type":
		return []string{"persistent", "non-persistent"}
	case "yes-no-type":
		return []string{"yes", "Yes", "no", "No"}
	case "certificate-revocation-mode":
		return []string{"none", "ocsp", "crl", "ocsp-crl"}
	case "certificate-revocation-permission":
		return []string{"allow-unknown", "allow-valid", "allow-all"}
	}
	return nil
}
