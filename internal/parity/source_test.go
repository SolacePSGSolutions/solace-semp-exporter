package parity_test

// Index of today's getter sources: where each metric is emitted (file:line), with what value and label expressions,
// and what the code does to the value. The draft reads hints from it and reports a position for every item it
// cannot place.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"solace_semp_exporter/internal/semp"
)

// srcLine is one NewMetric call of a getter.
type srcLine struct {
	Getter string // the getter method the call sits in
	File   string // base name, e.g. getQueueStatsSemp1.go
	Line   int
	Key    string   // MetricDesc key
	Name   string   // MetricDesc name
	FQ     string   // full metric name
	Args   []string // the arguments after the description: value type, value, label values
	H      hint
}

// where renders file:line.
func (l srcLine) where() string { return fmt.Sprintf("%s:%d", l.File, l.Line) }

// sourceIndex holds the NewMetric calls of every getter file.
type sourceIndex struct {
	byGetter  map[string][]srcLine
	fileOf    map[string]string // getter -> source file (one file may hold several getters)
	fileLines map[string][]string
}

var (
	getterDeclRE = regexp.MustCompile(`^func \(semp \*Semp\) (Get\w+Semp1)\(`)
	metricRefRE  = regexp.MustCompile(`^MetricDesc\["(\w+)"\]\["(\w+)"\]$`)
	fqNameRE     = regexp.MustCompile(`fqName: "([^"]+)"`)
)

// fqNames maps "Key\x00name" of semp.MetricDesc to the full metric name.
func fqNames() map[string]string {
	out := map[string]string{}
	for key, descs := range semp.MetricDesc {
		for name, d := range descs {
			if m := fqNameRE.FindStringSubmatch(d.AsPrometheusDesc().String()); m != nil {
				out[key+"\x00"+name] = m[1]
			}
		}
	}
	return out
}

// loadSources indexes ../semp/get*Semp1.go.
func loadSources() (*sourceIndex, error) {
	files, err := filepath.Glob("../semp/get*Semp1.go")
	if err != nil {
		return nil, err
	}
	fq := fqNames()
	idx := &sourceIndex{byGetter: map[string][]srcLine{}, fileOf: map[string]string{}, fileLines: map[string][]string{}}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("reading getter source: %w", err)
		}
		base := filepath.Base(f)
		lines := strings.Split(string(raw), "\n")
		idx.fileLines[base] = lines
		getter := ""
		for i, line := range lines {
			if m := getterDeclRE.FindStringSubmatch(line); m != nil {
				getter = m[1]
				idx.fileOf[getter] = base
			}
			pos := strings.Index(line, "NewMetric(")
			if pos < 0 {
				continue
			}
			args := splitArgs(line[pos+len("NewMetric("):])
			if len(args) < 3 {
				continue
			}
			m := metricRefRE.FindStringSubmatch(strings.TrimSpace(args[0]))
			if m == nil {
				continue
			}
			l := srcLine{Getter: getter, File: base, Line: i + 1, Key: m[1], Name: m[2], FQ: fq[m[1]+"\x00"+m[2]], Args: args[1:]}
			l.H = hintOf(l.Args[1], lines[max(0, i-4):i])
			idx.byGetter[getter] = append(idx.byGetter[getter], l)
		}
	}
	return idx, nil
}

// splitArgs splits the text after "NewMetric(" at its top-level commas, up to the closing parenthesis.
func splitArgs(s string) []string {
	var args []string
	depth, start := 0, 0
	inStr := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr != 0 {
			if c == '\\' && inStr == '"' {
				i++
			} else if c == inStr {
				inStr = 0
			}
			continue
		}
		switch c {
		case '"', '`':
			inStr = c
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth == 0 {
				return append(args, strings.TrimSpace(s[start:i]))
			}
			depth--
		case ',':
			if depth == 0 {
				args = append(args, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	return nil // the call continues on another line
}

// hintOf reads what the value expression and the lines before it do to a leaf.
func hintOf(value string, before []string) hint {
	ctx := strings.Join(before, "\n")
	h := hint{
		Round:    strings.Contains(value, "math.Round("),
		Enum:     strings.Contains(value, "encodeMetricMulti("),
		Bool:     strings.Contains(value, "encodeMetricBool("),
		Contains: strings.Contains(value, "strings.Contains("),
		Count:    strings.Contains(value, "len("),
	}
	if _, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
		h.Const = true
	}
	h.Compute = strings.Contains(value, "/") || strings.Contains(value, " + ") || strings.Contains(value, " - ")
	if strings.Contains(ctx, "strconv.ParseFloat(") && strings.Contains(value, "value") {
		h.Parse = true
		h.TrimLast = strings.Contains(ctx, "[:len(")
	}
	return h
}

// forMetric returns the NewMetric calls of a getter that emit a metric, in file order.
func (s *sourceIndex) forMetric(getter, fq string) []srcLine {
	var out []srcLine
	for _, l := range s.byGetter[getter] {
		if l.FQ == fq {
			out = append(out, l)
		}
	}
	return out
}

// metricsOf returns the metric names a getter emits, sorted.
func (s *sourceIndex) metricsOf(getter string) []string {
	set := map[string]bool{}
	for _, l := range s.byGetter[getter] {
		if l.FQ != "" {
			set[l.FQ] = true
		}
	}
	out := sortedKeys(set)
	sort.Strings(out)
	return out
}

// hostVar reports whether a label expression is a local variable of the file that holds the text before the first
// ':' of a field (clientIP := strings.Split(client.ClientAddress, ":")[0]).
func (s *sourceIndex) hostVar(file, expr string) bool {
	for _, line := range s.fileLines[file] {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, expr+" :=") && strings.Contains(t, "strings.Split(") && strings.Contains(t, `":"`) {
			return true
		}
	}
	return false
}
