package flatten

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// The parts of an uptime-type element, in the order of the reply schema: days, hours, mins, secs and the optional
// total-secs.
const (
	partDays = iota
	partHours
	partMins
	partSecs
	partTotal
	uptimeParts
)

// uptimePartNames returns the element names of the uptime parts, by index.
func uptimePartNames() [uptimeParts]string {
	return [uptimeParts]string{"days", "hours", "mins", "secs", "total-secs"}
}

// Seconds per uptime part.
const (
	secondsPerMinute = 60
	secondsPerHour   = 60 * secondsPerMinute
	secondsPerDay    = 24 * secondsPerHour
)

// maxPartBytes caps the text of one uptime part: an unsigned 64-bit number has 20 digits, the rest is room for
// whitespace. A longer part is invalid.
const maxPartBytes = 64

// uptime collects the parts of one uptime-type element while it is read.
type uptime struct {
	parts [uptimeParts][]byte
	seen  [uptimeParts]int
	bad   [uptimeParts]bool // the part was longer than maxPartBytes or had child elements
}

// reset forgets the parts; the buffers are kept for the next element.
func (u *uptime) reset() {
	for i := range u.parts {
		u.parts[i] = u.parts[i][:0]
	}
	u.seen = [uptimeParts]int{}
	u.bad = [uptimeParts]bool{}
}

// start begins part i: a repeated part replaces the text of the one before, and counts.
func (u *uptime) start(i int) {
	u.seen[i]++
	u.parts[i] = u.parts[i][:0]
}

// add appends text to part i, up to maxPartBytes.
func (u *uptime) add(i int, text []byte) {
	if u.bad[i] {
		return
	}
	if len(u.parts[i])+len(text) > maxPartBytes {
		u.bad[i] = true
		return
	}
	u.parts[i] = append(u.parts[i], text...)
}

// text renders the parts as "days=1 hours=2 ...", for a skip report; a part given more than once shows its last
// value and the count, an invalid part "(invalid)".
func (u *uptime) text() string {
	var out []string
	for i, name := range uptimePartNames() {
		if u.seen[i] == 0 {
			continue
		}
		v := name + "=" + string(u.parts[i])
		if u.bad[i] {
			v = name + "=(invalid)"
		}
		if u.seen[i] > 1 {
			v += fmt.Sprintf(" (%d times)", u.seen[i])
		}
		out = append(out, v)
	}
	return strings.Join(out, " ")
}

// uptimePart returns the index of an uptime-type child element, or -1 for an element the type does not have.
func uptimePart(name string) int {
	for i, n := range uptimePartNames() {
		if n == name {
			return i
		}
	}
	return -1
}

// seconds returns the value of the uptime: total-secs when the reply has it, otherwise days*86400 + hours*3600 +
// mins*60 + secs, which needs all four. ok is false for a missing, invalid or unparseable part or a part given twice.
func (u *uptime) seconds() (float64, bool) {
	part := func(i int) (float64, bool) {
		if u.seen[i] != 1 || u.bad[i] {
			return 0, false
		}
		return parseNumber(string(u.parts[i]))
	}
	if u.seen[partTotal] > 0 {
		return part(partTotal)
	}
	scale := [...]float64{partDays: secondsPerDay, partHours: secondsPerHour, partMins: secondsPerMinute, partSecs: 1}
	total := 0.0
	for i, s := range scale {
		v, ok := part(i)
		if !ok {
			return 0, false
		}
		total += v * s
	}
	return total, true
}

// parseNumber parses the text of a numeric leaf: an XSD decimal, integer, float or double literal (optional sign,
// digits with an optional fraction, optional exponent) or INF, -INF and NaN, surrounded by optional whitespace.
// Go-only forms that strconv would accept (hexadecimal, underscores, "Infinity") are refused, as is a value out of
// the float64 range.
func parseNumber(s string) (float64, bool) {
	t := strings.TrimSpace(s)
	switch t {
	case "INF", "+INF":
		return math.Inf(1), true
	case "-INF":
		return math.Inf(-1), true
	case "NaN":
		return math.NaN(), true
	}
	if !decimalLiteral(t) {
		return 0, false
	}
	v, err := strconv.ParseFloat(t, 64)
	return v, err == nil
}

// decimalLiteral reports whether t is [+-]digits[.digits][(e|E)[+-]digits] with at least one mantissa digit.
func decimalLiteral(t string) bool {
	i := 0
	sign := func() {
		if i < len(t) && (t[i] == '+' || t[i] == '-') {
			i++
		}
	}
	digits := func() int {
		start := i
		for i < len(t) && t[i] >= '0' && t[i] <= '9' {
			i++
		}
		return i - start
	}
	sign()
	mantissa := digits()
	if i < len(t) && t[i] == '.' {
		i++
		mantissa += digits()
	}
	if mantissa == 0 {
		return false
	}
	if i < len(t) && (t[i] == 'e' || t[i] == 'E') {
		i++
		sign()
		if digits() == 0 {
			return false
		}
	}
	return i == len(t)
}

// parseBool parses the text of a boolean leaf: true, false, 1, 0, yes and no, in any case (the reply schema's
// yes-no-type allows yes, Yes, no and No), surrounded by optional whitespace.
func parseBool(s string) (float64, bool) {
	t := strings.TrimSpace(s)
	switch {
	case t == "1", strings.EqualFold(t, "true"), strings.EqualFold(t, "yes"):
		return 1, true
	case t == "0", strings.EqualFold(t, "false"), strings.EqualFold(t, "no"):
		return 0, true
	}
	return 0, false
}
