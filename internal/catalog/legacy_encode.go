package catalog

import (
	"fmt"
	"slices"
)

func toWireLegacyHeader(t *LegacyTarget) wireLegacyHeader {
	h := wireLegacyHeader{Name: t.Name, Form: t.Form}
	if t.Platform != Both {
		h.Platform = t.Platform
	}
	for _, s := range t.Sets {
		ws := wireLegacySet{Name: s.Name}
		for _, l := range s.Labels {
			ws.Labels = append(ws.Labels, wireLegacyLabel(l))
		}
		h.Sets = append(h.Sets, ws)
	}
	for _, f := range t.Filters {
		wf := wireLegacyFilter{Name: f.Name}
		for _, c := range f.Conds {
			wf.Conds = append(wf.Conds, wireLegacyCond(c))
		}
		h.Filters = append(h.Filters, wf)
	}
	return h
}

func toWireLegacyMetric(m *LegacyMetric) wireLegacyMetric {
	v := m.Value
	w := wireLegacyMetric{Name: m.Name, Kind: m.Kind, Help: m.Help, Set: m.Set, Filter: m.Filter, Scale: m.Scale,
		Div: m.Div, Round: m.Round, BadZero: m.BadZero,
		Value: wireLegacyValue{Kind: v.Kind, Paths: v.Paths, Enum: v.Enum, EnumName: v.EnumName, Text: v.Text,
			Func: v.Func}}
	if v.Kind == ValueConst {
		c := v.Const
		w.Value.Const = &c
	}
	if m.Only != Both {
		w.Only = m.Only
	}
	return w
}

// parseLegacyTarget reads one legacy target of cmd and checks it against the command's reply trees: every metric must
// resolve on each platform the target and the metric apply to, under the label rule of Reply.Resolve.
func parseLegacyTarget(cmd *Command, w wireLegacyTarget) (*LegacyTarget, error) {
	t := &LegacyTarget{Name: w.Name, Form: w.Form, Platform: w.Platform}
	if t.Platform == "" {
		t.Platform = Both
	}
	if !validPlatform(t.Platform) {
		return nil, fmt.Errorf("unknown platform %q", t.Platform)
	}
	if t.Command() != cmd.Name {
		return nil, fmt.Errorf("form %q is not a form of command %s", t.Form, cmd.Name)
	}
	if !cmd.Platform.Includes(Software) && !cmd.Platform.Includes(Appliance) {
		return nil, fmt.Errorf("command %s has no platform", cmd.Name)
	}
	for _, ws := range w.Sets {
		if t.Set(ws.Name) != nil {
			return nil, fmt.Errorf("label set %s is defined twice", ws.Name)
		}
		set := &LegacySet{Name: ws.Name}
		for _, wl := range ws.Labels {
			if !validSourceKind(wl.Kind) {
				return nil, fmt.Errorf("label set %s: label %s has unknown source kind %q", ws.Name, wl.Name, wl.Kind)
			}
			if wl.Kind == SourceJoin && len(wl.Seps) != len(wl.Paths)-1 {
				return nil, fmt.Errorf("label set %s: join label %s has %d paths and %d separators", ws.Name, wl.Name,
					len(wl.Paths), len(wl.Seps))
			}
			set.Labels = append(set.Labels, LegacyLabel(wl))
		}
		t.Sets = append(t.Sets, set)
	}
	for _, wf := range w.Filters {
		if t.FilterByName(wf.Name) != nil {
			return nil, fmt.Errorf("filter %s is defined twice", wf.Name)
		}
		f := &LegacyFilter{Name: wf.Name}
		for _, wc := range wf.Conds {
			if !validOp(wc.Op) {
				return nil, fmt.Errorf("filter %s: unknown operator %q", wf.Name, wc.Op)
			}
			f.Conds = append(f.Conds, LegacyCond(wc))
		}
		t.Filters = append(t.Filters, f)
	}
	for _, wm := range w.Metrics {
		m, err := fromWireLegacyMetric(t, wm)
		if err != nil {
			return nil, fmt.Errorf("metric %s: %w", wm.Name, err)
		}
		t.Metrics = append(t.Metrics, m)
	}
	for _, p := range []Platform{Software, Appliance} {
		reply := cmd.Reply(p)
		if reply == nil || !t.Platform.Includes(p) {
			continue
		}
		for _, m := range t.Metrics {
			if !m.Only.Includes(p) {
				continue
			}
			if _, err := reply.Resolve(t, m); err != nil {
				return nil, fmt.Errorf("metric %s on %s: %w", m.Name, p, err)
			}
		}
	}
	return t, nil
}

func fromWireLegacyMetric(t *LegacyTarget, w wireLegacyMetric) (*LegacyMetric, error) {
	if w.Kind != Gauge && w.Kind != Counter {
		return nil, fmt.Errorf("unknown kind %q", w.Kind)
	}
	if w.Only != "" && w.Only != Software && w.Only != Appliance {
		return nil, fmt.Errorf("unknown only platform %q", w.Only)
	}
	v := w.Value
	if !slices.Contains([]LegacyValueKind{ValuePath, ValueEnum, ValueContains, ValueNumber, ValueTrimLast, ValueDerive,
		ValueConst, ValueCount, ValueAny}, v.Kind) {
		return nil, fmt.Errorf("unknown value kind %q", v.Kind)
	}
	switch {
	case v.Kind == ValueConst && (len(v.Paths) > 0 || v.Const == nil):
		return nil, fmt.Errorf("a const value takes a constant and no path")
	case v.Kind != ValueConst && (len(v.Paths) == 0 || v.Const != nil):
		return nil, fmt.Errorf("a %s value takes a path and no constant", v.Kind)
	}
	if v.Kind != ValueDerive && len(v.Paths) > 1 {
		return nil, fmt.Errorf("a %s value takes one path, has %d", v.Kind, len(v.Paths))
	}
	m := &LegacyMetric{Name: w.Name, Kind: w.Kind, Help: w.Help, Set: w.Set, Filter: w.Filter, Scale: w.Scale, Div: w.Div,
		Round: w.Round, BadZero: w.BadZero, Only: w.Only,
		Value: LegacyValue{Kind: v.Kind, Paths: v.Paths, Enum: v.Enum, EnumName: v.EnumName, Text: v.Text, Func: v.Func}}
	if m.Only == "" {
		m.Only = Both
	}
	if v.Const != nil {
		m.Value.Const = *v.Const
	}
	if m.Set != "" && t.Set(m.Set) == nil {
		return nil, fmt.Errorf("label set %q is not defined in the target", m.Set)
	}
	if m.Filter != "" && t.FilterByName(m.Filter) == nil {
		return nil, fmt.Errorf("filter %q is not defined in the target", m.Filter)
	}
	return m, nil
}

func validSourceKind(k LegacySourceKind) bool {
	return slices.Contains([]LegacySourceKind{SourcePath, SourceConst, SourceHost, SourceIndex, SourceJoin, SourceDerive}, k)
}

func validOp(o LegacyOp) bool {
	return slices.Contains([]LegacyOp{OpEqual, OpContain, OpDiffer, OpPresent, OpAbsent}, o)
}
