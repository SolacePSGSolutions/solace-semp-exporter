package flatten

import (
	"errors"
	"io"
	"math"
	"strings"
	"testing"
	"testing/iotest"
)

func TestParseNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"0", 0, true},
		{" 42\n", 42, true},
		{"-7", -7, true},
		{"+3.5", 3.5, true},
		{".5", 0.5, true},
		{"5.", 5, true},
		{"1e3", 1000, true},
		{"2.5E-1", 0.25, true},
		{"18446744073709551615", 18446744073709551615, true},
		{"INF", math.Inf(1), true},
		{"+INF", math.Inf(1), true},
		{"-INF", math.Inf(-1), true},
		{"", 0, false},
		{"-", 0, false},
		{".", 0, false},
		{"1e", 0, false},
		{"1e+", 0, false},
		{"0x10", 0, false},
		{"1_000", 0, false},
		{"Infinity", 0, false},
		{"inf", 0, false},
		{"1e400", 0, false},
		{"12 MB", 0, false},
		{"N/A", 0, false},
	}
	for _, tc := range tests {
		got, ok := parseNumber(tc.in)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("parseNumber(%q) = %v, %v; want %v, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
	if v, ok := parseNumber("NaN"); !ok || !math.IsNaN(v) {
		t.Errorf("parseNumber(NaN) = %v, %v", v, ok)
	}
}

func TestParseBool(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]float64{"true": 1, "false": 0, "1": 1, "0": 0, "yes": 1, "no": 0, "Yes": 1,
		"No": 0, "TRUE": 1, " false ": 0} {
		if got, ok := parseBool(in); !ok || got != want {
			t.Errorf("parseBool(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "2", "y", "on", "enabled"} {
		if _, ok := parseBool(in); ok {
			t.Errorf("parseBool(%q) accepted", in)
		}
	}
}

func TestUptimeSeconds(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("1", maxPartBytes+1)
	tests := []struct {
		name  string
		parts [][2]string // part name and text, in order
		bad   string      // a part marked invalid, as for child elements
		want  float64
		ok    bool
		text  string
	}{
		{"parts", [][2]string{{"days", "1"}, {"hours", "1"}, {"mins", "1"}, {"secs", "1"}}, "", 90061, true,
			"days=1 hours=1 mins=1 secs=1"},
		{"total-secs wins", [][2]string{{"days", "9"}, {"total-secs", "5"}}, "", 5, true, "days=9 total-secs=5"},
		{"bad total-secs", [][2]string{{"days", "0"}, {"hours", "0"}, {"mins", "0"}, {"secs", "0"}, {"total-secs", "x"}},
			"", 0, false, "days=0 hours=0 mins=0 secs=0 total-secs=x"},
		{"total-secs twice", [][2]string{{"total-secs", "5"}, {"total-secs", "6"}}, "", 0, false,
			"total-secs=6 (2 times)"},
		{"missing part", [][2]string{{"days", "1"}, {"hours", "1"}, {"mins", "1"}}, "", 0, false,
			"days=1 hours=1 mins=1"},
		{"bad part", [][2]string{{"days", "1"}, {"hours", "1"}, {"mins", "1"}, {"secs", "x"}}, "", 0, false,
			"days=1 hours=1 mins=1 secs=x"},
		{"part twice", [][2]string{{"days", "1"}, {"hours", "1"}, {"mins", "1"}, {"secs", "1"}, {"secs", "1"}}, "", 0,
			false, "days=1 hours=1 mins=1 secs=1 (2 times)"},
		{"part too long", [][2]string{{"total-secs", long}}, "", 0, false, "total-secs=(invalid)"},
		{"part with children", [][2]string{{"total-secs", "5"}}, "total-secs", 0, false, "total-secs=(invalid)"},
		{"nothing", nil, "", 0, false, ""},
	}
	for _, tc := range tests {
		var u uptime
		u.reset()
		for _, p := range tc.parts {
			i := uptimePart(p[0])
			u.start(i)
			for _, c := range []byte(p[1]) { // one byte at a time, as fragmented character data comes
				u.add(i, []byte{c})
			}
		}
		if tc.bad != "" {
			u.bad[uptimePart(tc.bad)] = true
		}
		got, ok := u.seconds()
		if ok != tc.ok || got != tc.want || u.text() != tc.text {
			t.Errorf("%s: seconds = %v, %v, text %q; want %v, %v, %q", tc.name, got, ok, u.text(), tc.want, tc.ok,
				tc.text)
		}
	}
	if uptimePart("weeks") != -1 {
		t.Error("uptimePart(weeks) is a part")
	}
}

func TestPageReader(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, in, want string
		replaced       int
	}{
		{"ASCII and whitespace", "a\tb\nc\rd", "a\tb\nc\rd", 0},
		{"valid multi-byte", "\u00e9\u20ac\U0001F600\ufffd", "\u00e9\u20ac\U0001F600\ufffd", 0},
		{"control characters", "a\x00b\x1fc\x7f", "a\ufffdb\ufffdc\x7f", 2},
		{"invalid bytes", "a\xffb\xc3", "a\ufffdb\ufffd", 2},
		{"surrogate", "\xed\xa0\x80", "\ufffd\ufffd\ufffd", 3},
		{"noncharacters", "\uFFFE\uFFFF", "\ufffd\ufffd", 2},
		{"truncated sequence before ASCII", "\xe2\x82x", "\ufffd\ufffdx", 2},
	}
	// The result must not depend on how the body splits its reads, also inside a multi-byte character.
	splits := map[string]func(io.Reader) io.Reader{
		"whole":    func(r io.Reader) io.Reader { return r },
		"one byte": iotest.OneByteReader,
		"half":     iotest.HalfReader,
		"data+EOF": iotest.DataErrReader,
	}
	for _, tc := range tests {
		for split, wrap := range splits {
			p := newPageReader(wrap(strings.NewReader(tc.in)), DefaultMaxPageBytes)
			got, err := io.ReadAll(p)
			if err != nil || string(got) != tc.want || p.replaced != tc.replaced {
				t.Errorf("%s (%s): read %q (%d replaced, err %v), want %q (%d)", tc.name, split, got, p.replaced, err,
					tc.want, tc.replaced)
			}
		}
	}

	// The size cap counts the bytes handed out: multi-byte characters in full, an invalid byte as its U+FFFD.
	for _, in := range []string{"abcd", "ab\u00e9", "a\xff"} {
		p := newPageReader(strings.NewReader(in), 3)
		if _, err := io.ReadAll(p); err != errPageTooLarge {
			t.Errorf("%q with cap 3: err = %v, want errPageTooLarge", in, err)
		}
	}

	// A failing body is told apart from the end of the input, in both read paths.
	reset := errors.New("connection reset")
	for _, in := range []string{"ab", "a\xc3"} {
		p := newPageReader(&failingReader{data: []byte(in), err: reset}, DefaultMaxPageBytes)
		_, err := io.ReadAll(p)
		var rf *readFailure
		if !errors.As(err, &rf) || !errors.Is(err, reset) || err.Error() != reset.Error() {
			t.Errorf("%q then a read error: err = %#v, want a readFailure of it", in, err)
		}
	}
	if _, err := newPageReader(strings.NewReader(""), 1).ReadByte(); err != io.EOF {
		t.Errorf("empty input: err = %v, want io.EOF itself", err)
	}

	// Read fills the whole buffer when the input has enough bytes.
	buf := make([]byte, 2)
	if n, err := newPageReader(strings.NewReader("abc"), DefaultMaxPageBytes).Read(buf); n != 2 || err != nil ||
		string(buf) != "ab" {
		t.Errorf("Read = %d, %v, %q", n, err, buf)
	}

	// Recording stops at the last end tag.
	p := newPageReader(strings.NewReader("<a>x</a>"), DefaultMaxPageBytes)
	p.startRecording()
	if _, err := io.ReadAll(p); err != nil {
		t.Fatal(err)
	}
	if got := p.stopRecording(); got != "<a>x" {
		t.Errorf("recorded %q", got)
	}
	p.startRecording()
	if got := p.stopRecording(); got != "" {
		t.Errorf("recorded %q, want nothing", got)
	}
}
