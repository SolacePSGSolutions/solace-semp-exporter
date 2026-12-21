package showcmd

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"solace_semp_exporter/internal/catalog"
)

// Resolver limits and names.
const (
	maxSearchSteps    = 200000              // partial matches the resolver may build for one show value
	maxTies           = maxAlternatives + 1 // equal matches kept per consumed set: every listed tie, and one more
	pagingCount       = "count"
	pagingNumElements = "num-elements"
	isHWBrokerSetting = "isHWBroker"
)

// Engine resolves show values against one catalog and one allow list. It holds no mutable state; one Engine serves
// concurrent requests.
type Engine struct {
	cat         *catalog.Catalog
	allow       *AllowList
	searchLimit int // search steps per show value; maxSearchSteps
}

// NewEngine returns an engine over cat; allow may be nil (nothing gated is open).
func NewEngine(cat *catalog.Catalog, allow *AllowList) (*Engine, error) {
	if cat == nil {
		return nil, errors.New("show engine: no catalog; load it with catalog.Load")
	}
	return &Engine{cat: cat, allow: allow, searchLimit: maxSearchSteps}, nil
}

// ResolveString parses and resolves a show value.
func (e *Engine) ResolveString(s string, p catalog.Platform) (*Request, error) {
	v, err := Parse(s)
	if err != nil {
		return nil, err
	}
	return e.Resolve(v, p)
}

// Resolve checks a show value against the catalog grammar of the broker platform (catalog.Software or
// catalog.Appliance) and returns the request it denotes. It first checks the value as Parse does (Value.validate), so
// a Value built in code meets the same rules. The keywords must be written in schema order, every keyword of the
// request among them; the named parameters may come in any order. Resolve places every parameter in schema order and
// fills in values only: a parameter default from wildcards.txt, and a keyword that introduces a parameter (it is part
// of that parameter). It applies the policy and the allow list to every element of the request and checks every
// value against its type. Errors are *Error values of kind ErrInvalid or ErrForbidden; nothing is built for a refused
// value.
func (e *Engine) Resolve(v *Value, p catalog.Platform) (*Request, error) {
	if p != catalog.Software && p != catalog.Appliance {
		return nil, fmt.Errorf("show engine: platform %q: want software or appliance", p)
	}
	if err := v.validate(); err != nil {
		return nil, err
	}
	cmd, err := e.command(v.Command, p)
	if err != nil {
		return nil, err
	}
	g := cmd.Grammar(p)
	items, err := buildItems(cmd, g, v)
	if err != nil {
		return nil, err
	}
	ix := indexGrammar(g.Root, items)
	ix.limit = e.searchLimit
	if err := ix.checkNames(cmd, p); err != nil {
		return nil, err
	}
	readings, err := ix.resolve(len(items))
	if err != nil {
		return nil, err
	}
	if len(readings) > 1 {
		return nil, e.ambiguity(cmd, readings)
	}
	best := readings[0]
	elems := freeze(best.elems)
	if err := e.checkPolicy(cmd, elems); err != nil {
		return nil, err
	}
	if len(best.missing) > 0 {
		n := best.missing[0]
		return nil, invalidf(cmd.Name, n.Name, "", "parameter %s is required in show %s; give %s=<value>", n.Name,
			keywordPath(cmd.Name, elems), n.Name)
	}
	if err := checkValues(cmd.Name, elems); err != nil {
		return nil, err
	}
	return newRequest(cmd, g, p, elems), nil
}

// command looks a command up and checks its policy and platform.
func (e *Engine) command(name string, p catalog.Platform) (*catalog.Command, error) {
	cmd, ok := e.cat.Command(name)
	if !ok {
		for _, x := range e.cat.Excluded {
			if x.Name != name {
				continue
			}
			if x.Policy.Class == catalog.Blocked {
				return nil, forbiddenf(name, name, "%q is blocked: %s", name, x.Policy.Reason)
			}
			return nil, invalidf(name, name, "", "show %s has no reply schema; the exporter cannot scrape it", name)
		}
		var names []string
		for _, c := range e.cat.Commands {
			names = append(names, c.Name)
		}
		return nil, invalidf("", name, "", "unknown show command %q", name).withValid(similar(name, names), catalogDocs)
	}
	switch {
	case cmd.Policy.Class == catalog.Blocked:
		return nil, forbiddenf(name, name, "%q is blocked: %s", name, cmd.Policy.Reason)
	case cmd.Policy.Class == catalog.Gated && !e.allow.opens(name, cmd.Policy):
		return nil, gatedError(name, name, cmd.Policy)
	case cmd.Policy.Class != catalog.Open && cmd.Policy.Class != catalog.Gated:
		return nil, forbiddenf(name, name, "%q has the unknown policy class %q", name, cmd.Policy.Class)
	}
	if cmd.Grammar(p) == nil {
		return nil, platformError(name, name, "", p)
	}
	return cmd, nil
}

func gatedError(command, elem string, p catalog.Policy) *Error {
	return forbiddenf(command, elem, "%q is gated (%s); add %s to allow in the config file to enable it", elem,
		p.Reason, allowSuggestion(p.Target))
}

// platformError reports that command, or an element of it, exists only on the other platform.
func platformError(command, param, elem string, p catalog.Platform) *Error {
	other, setting := "appliances", isHWBrokerSetting+"=true"
	if p == catalog.Appliance {
		other, setting = "software brokers", isHWBrokerSetting+"=false"
	}
	what := "show " + command
	if elem != "" {
		what = fmt.Sprintf("%q in show %s", elem, command)
	}
	return invalidf(command, param, "", "%s exists only on %s; set %s if the broker is one", what, other, setting)
}

// itemKind says how a requested element was given.
type itemKind int

const (
	keywordItem itemKind = iota // :<keyword>
	valueItem                   // <name>=<value>, or a positional value placed in its slot
)

// item is one requested element. buildItems puts the keyword items first, in the order written.
type item struct {
	kind  itemKind
	name  string
	value string
	label string // as the user wrote it, for errors
}

// buildItems turns the keywords and parts into requested elements, placing the positional values in their slots.
func buildItems(cmd *catalog.Command, g *catalog.Grammar, v *Value) ([]item, error) {
	var items []item
	for _, k := range v.Keywords {
		items = append(items, item{kind: keywordItem, name: k, label: string(keywordSep) + k})
	}
	slotOf := map[string]string{}
	if len(v.Positional) == maxPositional {
		for i, slot := range []struct{ name, param string }{{"VPN filter", g.VPNSlot}, {"item", g.ItemSlot}} {
			val := v.Positional[i]
			if slot.param == "" {
				if val != "*" {
					return nil, invalidf(cmd.Name, slot.name, val, "show %s has no %s slot; give * there, not %q",
						cmd.Name, slot.name, val)
				}
				continue
			}
			slotOf[slot.param] = slot.name
			items = append(items, item{kind: valueItem, name: slot.param, value: val,
				label: fmt.Sprintf("the positional %s %q", slot.name, val)})
		}
	}
	for _, n := range v.Named {
		if slot, ok := slotOf[n.Name]; ok {
			return nil, invalidf(cmd.Name, n.Name, n.Value, "parameter %s is set twice: as the positional %s and "+
				"as %s=%s", n.Name, slot, n.Name, n.Value)
		}
		items = append(items, item{kind: valueItem, name: n.Name, value: n.Value, label: n.Name + "=" + n.Value})
	}
	return items, nil
}

// element is one element of a resolved request.
type element struct {
	node       *catalog.GrammarNode
	value      string               // Param: the value
	introduces *catalog.GrammarNode // Keyword: the parameter it introduces (keyword=value form)
	written    string               // the name the show value gave it under, when it took a requested item
	filled     bool                 // Keyword: filled in by the engine while it explains a refused value
	paging     bool                 // the engine's paging spot; node is the paging sequence
	depth      int                  // paging: depth of the paging sequence
	children   []*element           // Keyword: its content
}

// match is one way to produce part of a grammar from the requested items.
type match struct {
	mask    uint64 // requested items consumed
	cost    int    // elements the resolver filled in: defaults and missing parameters (keywords: see fillKeywords)
	missing []*catalog.GrammarNode
	elems   []*element
}

// worse orders matches: one without missing parameters beats one with, then the lower cost wins.
func (m match) worse(o match) bool {
	if (len(m.missing) > 0) != (len(o.missing) > 0) {
		return len(m.missing) > 0
	}
	return m.cost > o.cost
}

func combine(a, b match) match {
	m := match{mask: a.mask | b.mask, cost: a.cost + b.cost}
	m.missing = append(append(m.missing, a.missing...), b.missing...)
	m.elems = append(append(make([]*element, 0, len(a.elems)+len(b.elems)), a.elems...), b.elems...)
	return m
}

// searchMode relaxes the search. The engine resolves a show value with none of them set: keywords in the order
// written, none filled in. It sets them only to explain why a value has no reading.
type searchMode int

const (
	anyOrder     searchMode = 1 << iota // the keywords may be taken in any order
	fillKeywords                        // a keyword the grammar needs is filled in when not written, at a cost
)

type memoKey struct {
	n     *catalog.GrammarNode
	i     int // child index for a sequence suffix; -1 for the node itself
	avail uint64
}

// index is a grammar prepared for one show value: which items each node can consume, the paging spots, and the
// introducing keywords.
type index struct {
	root       *catalog.GrammarNode
	items      []item
	reach      map[*catalog.GrammarNode]uint64   // items the node's subtree can consume
	follow     map[*catalog.GrammarNode]uint64   // items the grammar can consume after the node's subtree
	suffix     map[*catalog.GrammarNode][]uint64 // [i]: items children i.. of the node can consume
	introduces map[*catalog.GrammarNode]*catalog.GrammarNode
	paging     map[*catalog.GrammarNode]int // paging sequence -> depth
	keywords   []string                     // keyword names in schema order
	params     []string                     // parameter and introducing keyword names in schema order
	kinds      map[string][]catalog.NodeKind
	mode       searchMode
	memo       map[memoKey][]match
	steps      int // search steps taken so far
	limit      int // search steps allowed
}

func indexGrammar(root *catalog.GrammarNode, items []item) *index {
	ix := &index{root: root, items: items, reach: map[*catalog.GrammarNode]uint64{},
		follow: map[*catalog.GrammarNode]uint64{}, suffix: map[*catalog.GrammarNode][]uint64{},
		introduces: map[*catalog.GrammarNode]*catalog.GrammarNode{}, paging: map[*catalog.GrammarNode]int{},
		kinds: map[string][]catalog.NodeKind{}, memo: map[memoKey][]match{}, limit: maxSearchSteps}
	seenKw, seenParam := map[string]bool{}, map[string]bool{}
	var walk func(n *catalog.GrammarNode, depth int) uint64
	walk = func(n *catalog.GrammarNode, depth int) uint64 {
		var mask uint64
		for i, it := range items {
			if it.name == n.Name && n != root {
				mask |= 1 << i
			}
		}
		if n != root && n.Name != "" {
			ix.kinds[n.Name] = append(ix.kinds[n.Name], n.Kind)
			blocked := n.Policy.Class == catalog.Blocked
			if n.Kind == catalog.Keyword && !seenKw[n.Name] && !blocked {
				seenKw[n.Name] = true
				ix.keywords = append(ix.keywords, n.Name)
			}
			if n.Kind == catalog.Param && !seenParam[n.Name] && !blocked {
				seenParam[n.Name] = true
				ix.params = append(ix.params, n.Name)
			}
		}
		if isPagingSequence(n) {
			ix.paging[n] = depth
		}
		for i, c := range n.Children {
			if p := introducedParam(n, i); p != nil {
				ix.introduces[c] = p
				if c.Policy.Class != catalog.Blocked && !seenParam[c.Name] {
					seenParam[c.Name] = true
					ix.params = append(ix.params, c.Name)
				}
			}
			mask |= walk(c, depth+1)
		}
		ix.reach[n] = mask
		return mask
	}
	walk(root, 0)
	ix.setFollow(root, 0)
	return ix
}

// setFollow records, for n and every node below it, the items the grammar can consume after the node's subtree
// (after, for n): the later children of every enclosing sequence or keyword. A choice's alternatives exclude each
// other, so an alternative's follow set is the choice's. The search uses it to drop partial matches that leave an item
// nothing later can consume.
func (ix *index) setFollow(n *catalog.GrammarNode, after uint64) {
	ix.follow[n] = after
	if n.Kind == catalog.Choice {
		for _, c := range n.Children {
			ix.setFollow(c, after)
		}
		return
	}
	suffix := make([]uint64, len(n.Children)+1)
	for i := len(n.Children) - 1; i >= 0; i-- {
		suffix[i] = suffix[i+1] | ix.reach[n.Children[i]]
	}
	ix.suffix[n] = suffix
	for i, c := range n.Children {
		ix.setFollow(c, after|suffix[i+1])
	}
}

// introducedParam returns the parameter that the keyword n.Children[i] introduces: a keyword without content followed
// in its sequence by exactly one parameter, which is mandatory. It is given as <keyword>=<value>.
func introducedParam(n *catalog.GrammarNode, i int) *catalog.GrammarNode {
	ch := n.Children
	if n.Kind != catalog.Sequence || ch[i].Kind != catalog.Keyword || len(ch[i].Children) > 0 || i+1 >= len(ch) {
		return nil
	}
	p := ch[i+1]
	if p.Kind != catalog.Param || p.Min < 1 || (i+2 < len(ch) && ch[i+2].Kind == catalog.Param) {
		return nil
	}
	return p
}

// isPagingSequence reports whether n is a spot where the engine pages: an optional sequence holding num-elements,
// optionally count, and nothing else that is required.
func isPagingSequence(n *catalog.GrammarNode) bool {
	if n.Kind != catalog.Sequence || n.Min != 0 {
		return false
	}
	hasNum := false
	for _, c := range n.Children {
		switch {
		case c.Kind == catalog.Param && c.Name == pagingNumElements:
			hasNum = true
		case c.Kind == catalog.Keyword && c.Name == pagingCount:
		case c.Min != 0:
			return false
		}
	}
	return hasNum
}

// checkNames reports a requested name the grammar does not have, before any search.
func (ix *index) checkNames(cmd *catalog.Command, p catalog.Platform) error {
	for _, it := range ix.items {
		kinds := ix.kinds[it.name]
		hasKw, hasParam := false, false
		for _, k := range kinds {
			hasKw = hasKw || k == catalog.Keyword
			hasParam = hasParam || k == catalog.Param
		}
		_, introducer := ix.introducerNamed(it.name)
		switch {
		case it.kind == keywordItem && hasKw, it.kind == valueItem && (hasParam || introducer):
			continue
		case otherPlatformHas(cmd, p, it.name):
			return platformError(cmd.Name, it.name, it.name, p)
		case it.kind == keywordItem && hasParam:
			return invalidf(cmd.Name, it.name, "", "%s is a parameter of show %s; give it as %s=<value>", it.name,
				cmd.Name, it.name)
		case it.kind == valueItem && hasKw:
			return invalidf(cmd.Name, it.name, it.value, "%s is a keyword of show %s and takes no value; write it "+
				"as %s:%s", it.name, cmd.Name, cmd.Name, it.name)
		case it.kind == keywordItem:
			return invalidf(cmd.Name, it.name, "", "unknown keyword %q in show %s", it.name, cmd.Name).
				withValid(similarFirst(it.name, ix.keywords), commandDocs(cmd.Name))
		default:
			return invalidf(cmd.Name, it.name, it.value, "unknown parameter %q in show %s", it.name, cmd.Name).
				withValid(similarFirst(it.name, ix.params), commandDocs(cmd.Name))
		}
	}
	return nil
}

func (ix *index) introducerNamed(name string) (*catalog.GrammarNode, bool) {
	for k := range ix.introduces {
		if k.Name == name {
			return k, true
		}
	}
	return nil, false
}

func otherPlatformHas(cmd *catalog.Command, p catalog.Platform, name string) bool {
	other := catalog.Appliance
	if p == catalog.Appliance {
		other = catalog.Software
	}
	g := cmd.Grammar(other)
	if g == nil || g == cmd.Grammar(p) {
		return false
	}
	found := false
	walkGrammar(g.Root, func(n *catalog.GrammarNode) { found = found || (n != g.Root && n.Name == name) })
	return found
}

// resolve searches the grammar for the best complete readings of all n items, the keywords taken in the order written
// and none filled in: one per canonical form, so more than one is an ambiguity. Without a reading it explains why.
func (ix *index) resolve(n int) ([]match, error) {
	readings, err := ix.readings(0, n)
	if err != nil || len(readings) > 0 {
		return readings, err
	}
	return nil, ix.explain(n)
}

// readings searches in a mode for the best complete matches of all n items and keeps one per canonical form.
func (ix *index) readings(mode searchMode, n int) ([]match, error) {
	ix.mode, ix.memo = mode, map[memoKey][]match{}
	all := uint64(1)<<n - 1
	results, err := ix.seq(ix.root, 0, all)
	if err != nil {
		return nil, err
	}
	var best []match
	for _, m := range results {
		switch {
		case m.mask != all:
		case len(best) == 0 || best[0].worse(m):
			best = []match{m}
		case !m.worse(best[0]):
			best = append(best, m)
		}
	}
	var readings []match
	seen := map[string]bool{}
	for _, m := range best {
		if c, _ := canonical(ix.root.Name, m.elems); !seen[c] {
			seen[c] = true
			readings = append(readings, m)
		}
	}
	return readings, nil
}

// explain finds why the items have no reading: keywords out of schema order (a reading takes them in another order),
// a keyword the grammar needs that was not written (a reading fills it in), or an item that no reading combines with
// the ones before it. Every search counts against the same step budget.
func (ix *index) explain(n int) error {
	readings, err := ix.readings(anyOrder, n)
	if err != nil {
		return err
	}
	if len(readings) > 0 {
		return ix.orderError(readings[0])
	}
	if readings, err = ix.readings(anyOrder|fillKeywords, n); err != nil {
		return err
	}
	if len(readings) > 0 {
		return ix.needsError(readings)
	}
	return ix.conflict(ix.root.Name, n)
}

// orderError reports keywords written out of schema order: the reading takes the same keywords in schema order.
func (ix *index) orderError(m match) error {
	command := ix.root.Name
	var written, order []string
	for _, it := range ix.items {
		if it.kind == keywordItem {
			written = append(written, it.name)
		}
	}
	for _, e := range pathElements(m.elems) {
		order = append(order, e.node.Name)
	}
	i := 0
	for i < len(order)-1 && order[i] == written[i] {
		i++
	}
	return invalidf(command, order[i], "", "keyword %s comes before %s; write the keywords in schema order: %s",
		order[i], written[i], keywordPath(command, m.elems))
}

// needsError reports a keyword the grammar needs that was not written: the cheapest readings fill it in. It names the
// keyword or parameter that needs it, or else the last written keyword (or the command) it must follow, and lists the
// keywords valid at that point: the first one each cheapest reading fills in.
func (ix *index) needsError(readings []match) error {
	command := ix.root.Name
	var next []string
	for _, m := range readings {
		for _, e := range pathElements(m.elems) {
			if e.filled {
				if !slices.Contains(next, e.node.Name) {
					next = append(next, e.node.Name)
				}
				break
			}
		}
	}
	// The elements of the first reading that the show value gives or the engine filled in, in schema order.
	var given []*element
	walkElements(readings[0].elems, func(e *element) {
		if e.written != "" || e.filled {
			given = append(given, e)
		}
	})
	first := 0
	for first < len(given)-1 && !given[first].filled {
		first++
	}
	end := first
	var gap []string
	for end < len(given) && given[end].filled {
		gap = append(gap, given[end].node.Name)
		end++
	}
	what, sep := strings.Join(gap, string(keywordSep)), ": "
	if len(next) > 1 {
		what, sep = "one of the listed keywords", ", as in "
	}
	form := keywordPath(command, readings[0].elems)
	if end < len(given) {
		name := given[end].written
		return invalidf(command, name, "", "%s needs %s first%s%s", name, what, sep, form).
			withValid(next, commandDocs(command))
	}
	before := command
	for _, e := range given[:first] {
		if e.node.Kind == catalog.Keyword {
			before = e.written
		}
	}
	return invalidf(command, before, "", "%s needs %s after it%s%s", before, what, sep, form).
		withValid(next, commandDocs(command))
}

// ambiguity reports equally good readings of a show value, each in canonical form and marked with the class and
// name of the first element the policy or the allow list refuses.
func (e *Engine) ambiguity(cmd *catalog.Command, readings []match) error {
	var forms []string
	for _, m := range readings {
		form, _ := canonical(cmd.Name, m.elems)
		if el := e.denied(cmd, m.elems); el != nil {
			form += fmt.Sprintf(" [%s: %s]", el.node.Policy.Class, el.node.Name)
		}
		forms = append(forms, form)
	}
	err := invalidf(cmd.Name, "", "", "show value is ambiguous; name more keywords or parameters")
	if len(forms) > maxAlternatives {
		err.Reason += fmt.Sprintf(" (more than %d readings, the first ones follow; see %s)", maxAlternatives,
			commandDocs(cmd.Name))
		forms = forms[:maxAlternatives]
	}
	err.Valid = forms
	return err
}

// conflict finds the first item that cannot be combined with the ones before it.
func (ix *index) conflict(command string, n int) error {
	for k := 1; k <= n; k++ {
		sub := indexGrammar(ix.root, ix.items[:k])
		sub.mode, sub.steps, sub.limit = ix.mode, ix.steps, ix.limit // one budget for the whole show value
		results, err := sub.seq(sub.root, 0, uint64(1)<<k-1)
		ix.steps = sub.steps
		if err != nil {
			return err
		}
		complete := false
		for _, m := range results {
			complete = complete || m.mask == uint64(1)<<k-1
		}
		if !complete {
			var before []string
			for _, it := range ix.items[:k-1] {
				before = append(before, it.label)
			}
			if len(before) == 0 {
				return invalidf(command, ix.items[k-1].name, ix.items[k-1].value, "%s cannot be used in show %s",
					ix.items[k-1].label, command)
			}
			return invalidf(command, ix.items[k-1].name, ix.items[k-1].value, "%s cannot be combined with %s in "+
				"show %s", ix.items[k-1].label, strings.Join(before, ", "), command)
		}
	}
	return invalidf(command, "", "", "no form of show %s takes these keywords and parameters together", command)
}

// step counts work and stops a search that grows too large.
func (ix *index) step(n int) error {
	ix.steps += n
	if ix.steps > ix.limit {
		command := ix.root.Name
		return invalidf(command, "", "", "the show value has too many possible readings (the search stopped after "+
			"%d steps); write the keywords of one form of the command in schema order, as listed in %s", ix.limit,
			commandDocs(command))
	}
	return nil
}

// seq returns the ways to produce the children of n from index i on (a sequence, or a keyword's content). It returns
// only matches whose unconsumed items the grammar can still consume after n: any other match can never complete.
func (ix *index) seq(n *catalog.GrammarNode, i int, avail uint64) ([]match, error) {
	if avail&^(ix.suffix[n][i]|ix.follow[n]) != 0 {
		return nil, nil
	}
	if i == len(n.Children) {
		return []match{{}}, nil
	}
	key := memoKey{n, i, avail}
	if r, ok := ix.memo[key]; ok {
		return r, nil
	}
	c := n.Children[i]
	var heads []match
	if depth, ok := ix.paging[c]; ok && ix.reach[c]&avail == 0 {
		heads = append(heads, match{elems: []*element{{node: c, paging: true, depth: depth}}})
	} else {
		opts, err := ix.options(c, avail)
		if err != nil {
			return nil, err
		}
		heads = append(heads, opts...)
	}
	var out []match
	for _, head := range heads {
		rest, err := ix.seq(n, i+1, avail&^head.mask)
		if err != nil {
			return nil, err
		}
		for _, r := range rest {
			out = append(out, combine(head, r))
		}
	}
	if p := ix.introduces[c]; p != nil {
		for j, it := range ix.items {
			bit := uint64(1) << j
			if avail&bit == 0 || it.kind != valueItem || it.name != c.Name {
				continue
			}
			pair := match{mask: bit, elems: []*element{{node: c, introduces: p}, {node: p, value: it.value, written: it.name}}}
			rest, err := ix.seq(n, i+2, avail&^bit)
			if err != nil {
				return nil, err
			}
			for _, r := range rest {
				out = append(out, combine(pair, r))
			}
		}
		// A required introducing keyword is part of its parameter's value: it is sent with the parameter given by
		// its own name, with its default, or reported missing.
		if c.Min >= 1 {
			values, err := ix.present(p, avail)
			if err != nil {
				return nil, err
			}
			for _, v := range values {
				pair := match{mask: v.mask, cost: v.cost, missing: v.missing,
					elems: append([]*element{{node: c, introduces: p}}, v.elems...)}
				rest, err := ix.seq(n, i+2, avail&^v.mask)
				if err != nil {
					return nil, err
				}
				for _, r := range rest {
					out = append(out, combine(pair, r))
				}
			}
		}
	}
	live := out[:0]
	for _, m := range out {
		if avail&^m.mask&^ix.follow[n] == 0 {
			live = append(live, m)
		}
	}
	out = prune(live)
	if err := ix.step(len(out)); err != nil {
		return nil, err
	}
	ix.memo[key] = out
	return out, nil
}

// options returns the ways a child appears in its parent: absent when optional, or present consuming items.
func (ix *index) options(c *catalog.GrammarNode, avail uint64) ([]match, error) {
	optional := c.Min == 0
	if optional && ix.reach[c]&avail == 0 {
		return []match{{}}, nil
	}
	present, err := ix.present(c, avail)
	if err != nil {
		return nil, err
	}
	var out []match
	if optional {
		out = append(out, match{})
	}
	for _, m := range present {
		if !optional || m.mask != 0 {
			out = append(out, m)
		}
	}
	return out, nil
}

// present returns the ways node c can be produced when it is present. It needs no memo of its own: a node has one
// parent and position, so the memo of seq (or of the enclosing choice's seq) already covers it.
func (ix *index) present(c *catalog.GrammarNode, avail uint64) ([]match, error) {
	var out []match
	switch c.Kind {
	case catalog.Param:
		for j, it := range ix.items {
			if bit := uint64(1) << j; avail&bit != 0 && it.kind == valueItem && it.name == c.Name {
				out = append(out, match{mask: bit, elems: []*element{{node: c, value: it.value, written: it.name}}})
			}
		}
		if c.Default != "" {
			out = append(out, match{cost: 1, elems: []*element{{node: c, value: c.Default}}})
		} else {
			out = append(out, match{cost: 1, missing: []*catalog.GrammarNode{c}, elems: []*element{{node: c}}})
		}
	case catalog.Keyword:
		for j, it := range ix.items {
			bit := uint64(1) << j
			// The keyword items come first, in the order written: every earlier one must be placed already.
			if avail&bit == 0 || it.kind != keywordItem || it.name != c.Name ||
				ix.mode&anyOrder == 0 && avail&(bit-1) != 0 {
				continue
			}
			content, err := ix.seq(c, 0, avail&^bit)
			if err != nil {
				return nil, err
			}
			for _, m := range content {
				out = append(out, match{mask: m.mask | bit, cost: m.cost, missing: m.missing,
					elems: []*element{{node: c, introduces: ix.introduces[c], written: it.name, children: m.elems}}})
			}
		}
		if ix.mode&fillKeywords != 0 {
			content, err := ix.seq(c, 0, avail)
			if err != nil {
				return nil, err
			}
			for _, m := range content {
				out = append(out, match{mask: m.mask, cost: m.cost + 1, missing: m.missing,
					elems: []*element{{node: c, introduces: ix.introduces[c], filled: true, children: m.elems}}})
			}
		}
	case catalog.Sequence:
		r, err := ix.seq(c, 0, avail)
		if err != nil {
			return nil, err
		}
		out = r
	case catalog.Choice:
		for _, alt := range c.Children {
			r, err := ix.options(alt, avail)
			if err != nil {
				return nil, err
			}
			out = append(out, r...)
		}
	}
	out = prune(out)
	if err := ix.step(len(out)); err != nil {
		return nil, err
	}
	return out, nil
}

// prune keeps, per set of consumed items, only the best matches (at most maxTies of them): the rest of a match
// depends only on the items it leaves, so a worse match with the same set can never win.
func prune(ms []match) []match {
	var order []uint64
	best := map[uint64][]match{}
	for _, m := range ms {
		cur, ok := best[m.mask]
		switch {
		case !ok:
			order = append(order, m.mask)
			best[m.mask] = []match{m}
		case cur[0].worse(m):
			best[m.mask] = []match{m}
		case !m.worse(cur[0]) && len(cur) < maxTies:
			best[m.mask] = append(cur, m)
		}
	}
	out := make([]match, 0, len(order))
	for _, mask := range order {
		out = append(out, best[mask]...)
	}
	return out
}

// freeze copies the chosen elements into a request tree of its own, keeping only the deepest paging spot (the first
// one at that depth): it belongs to the most specific part of the request, such as the topics branch of
// cache-cluster.
func freeze(elems []*element) []*element {
	deepest := -1
	var walk func(es []*element)
	walk = func(es []*element) {
		for _, e := range es {
			if e.paging && e.depth > deepest {
				deepest = e.depth
			}
			walk(e.children)
		}
	}
	walk(elems)
	kept := false
	var copyAll func(es []*element) []*element
	copyAll = func(es []*element) []*element {
		var out []*element
		for _, e := range es {
			if e.paging {
				if kept || e.depth != deepest {
					continue
				}
				kept = true
			}
			c := *e
			c.children = copyAll(e.children)
			out = append(out, &c)
		}
		return out
	}
	return copyAll(elems)
}

// checkPolicy applies the policy and the allow list to every element the request would contain, including those the
// resolver filled in (introducing keywords, defaults). A node's class is final: the catalog already raised it to that
// of the elements it is sent with.
func (e *Engine) checkPolicy(cmd *catalog.Command, elems []*element) error {
	el := e.denied(cmd, elems)
	if el == nil {
		return nil
	}
	p := el.node.Policy
	switch p.Class {
	case catalog.Blocked:
		return forbiddenf(cmd.Name, el.node.Name, "%q is blocked: %s", el.node.Name, p.Reason)
	case catalog.Gated:
		return gatedError(cmd.Name, el.node.Name, p)
	}
	return forbiddenf(cmd.Name, el.node.Name, "%q has the unknown policy class %q", el.node.Name, p.Class)
}

// denied returns the first element of a request that the policy and the allow list refuse, or nil. The engine's own
// paging spots are exempt; every class other than open, and gated unless the allow list opens it, is refused.
func (e *Engine) denied(cmd *catalog.Command, elems []*element) *element {
	var bad *element
	walkElements(elems, func(el *element) {
		if bad != nil || el.paging {
			return
		}
		p := el.node.Policy
		if p.Class != catalog.Open && (p.Class != catalog.Gated || !e.allow.opens(cmd.Name, p)) {
			bad = el
		}
	})
	return bad
}

// checkValues checks every parameter value against its type.
func checkValues(command string, elems []*element) error {
	var err error
	walkElements(elems, func(el *element) {
		if err != nil || el.paging || el.node.Kind != catalog.Param {
			return
		}
		if cause := checkValue(el.node.Type, el.value); cause != nil {
			err = &Error{Kind: ErrInvalid, Command: command, Param: el.node.Name, Value: el.value,
				Reason: fmt.Sprintf("value %q of %s does not fit type %s", el.value, el.node.Name, el.node.Type.Name),
				Err:    cause}
		}
	})
	return err
}

// keywordPath renders a command and the keywords of a reading in schema order: those the show value names, and those
// the engine filled in while explaining a refused value. An introducing keyword given as <keyword>=<value>, or sent
// with its parameter's default, belongs to the parameter and is left out.
func keywordPath(command string, elems []*element) string {
	var b strings.Builder
	b.WriteString(command)
	for _, e := range pathElements(elems) {
		b.WriteByte(keywordSep)
		b.WriteString(e.node.Name)
	}
	return b.String()
}

// pathElements returns the keywords of a reading that the show value names or the engine filled in, in schema order.
func pathElements(elems []*element) []*element {
	var out []*element
	walkElements(elems, func(e *element) {
		if e.node.Kind == catalog.Keyword && (e.written != "" || e.filled) {
			out = append(out, e)
		}
	})
	return out
}

func walkElements(es []*element, fn func(*element)) {
	for _, e := range es {
		fn(e)
		walkElements(e.children, fn)
	}
}

// similarFirst orders the names that resemble name first; the others follow in their order.
func similarFirst(name string, names []string) []string {
	near := similar(name, names)
	if len(near) == 0 {
		return names
	}
	out := append([]string(nil), near...)
	for _, n := range names {
		if !slices.Contains(near, n) {
			out = append(out, n)
		}
	}
	return out
}

// similar returns the names within edit distance 2 of name or sharing a prefix of at least 3 bytes with it, sorted.
// A name longer than maxNameBytes gets no suggestions, and the distance is computed only for names whose length is
// within reach, so the cost stays small whatever the input.
func similar(name string, names []string) []string {
	const maxDistance, minPrefix = 2, 3
	if len(name) > maxNameBytes {
		return nil
	}
	var out []string
	for _, n := range names {
		prefix := 0
		for prefix < len(n) && prefix < len(name) && n[prefix] == name[prefix] {
			prefix++
		}
		near := prefix >= minPrefix
		if !near && len(n) >= len(name)-maxDistance && len(n) <= len(name)+maxDistance {
			near = editDistance(name, n) <= maxDistance
		}
		if near {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// editDistance is the Levenshtein distance of two ASCII names.
func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}
