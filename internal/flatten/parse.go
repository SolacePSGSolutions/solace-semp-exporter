package flatten

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"solace_semp_exporter/internal/catalog"
)

// Limits and names of the reply envelope.
const (
	// maxElementDepth bounds the element nesting of a page, counted from rpc-reply (depth 1). The catalog's deepest
	// reply path is 3 envelope elements plus 10 below the command, plus one for an uptime part.
	maxElementDepth = 32
	maxDetailBytes  = 1024 // bytes kept of each execute-result attribute and error element text
	// commandIndex is the stack index of the command element, below rpc-reply, rpc and show: the frame of a data
	// element at stack index i is frames[i-commandIndex].
	commandIndex = 3

	resultOK        = "ok"
	elemReply       = "rpc-reply"
	elemRPC         = "rpc"
	elemShow        = "show"
	elemCookie      = "more-cookie"
	elemResult      = "execute-result"
	attrCode        = "code"
	attrReason      = "reason"
	attrReasonCode  = "reasonCode"
	detailSeparator = "; "
)

// kind is the role of an open element.
type kind uint8

const (
	kReply      kind = iota // rpc-reply
	kRPC                    // rpc
	kShow                   // show
	kData                   // the command element or an element below it that the catalog knows
	kUptimePart             // days, hours, mins, secs or total-secs of an uptime leaf
	kSkip                   // an unknown element or anything inside one
	kCookie                 // more-cookie
	kCookieBody             // an element inside more-cookie
	kResult                 // execute-result
	kDetail                 // parse-error, limit-error or permission-error
)

// frame is the state of one open data element, indexed by its depth below the command.
type frame struct {
	node  *node
	vals  []string    // label values, in the order of node.labels
	rank  []int       // rank of the source that gave each value; labelDef.none while there is none
	long  []longValue // per label: set when its current source's text was longer than maxTextBytes
	open  int         // labels whose best source has not given a value yet
	final bool        // every label value is known; set early when all best sources gave one, else at the end
	// drop is the over-long label value among the final ones, if any: every sample of the element is dropped.
	drop     longValue
	texts    []string // info text label values
	textRank []int
	textLong []longValue
	pending  []Sample // samples below this element waiting for its label values
	text     []byte   // leaf text, up to maxTextBytes
	over     bool     // the leaf text was longer than maxTextBytes
	nested   bool     // the leaf has child elements
	uptime   uptime
	// Legacy plans: the slots of the frame, how many text slots are still empty, whether the element has ended, the
	// definitions of the frame that have fired, those parked at it, the row's position in its parent and the
	// counters of its row children.
	lv    []lval
	lopen int
	ldone bool
	fired []bool
	lpend []*linst
	idx   int
	kids  []int
}

// longValue is a label value longer than maxTextBytes: the path of its source leaf and the start of the text.
type longValue struct {
	path, text string
}

func (l longValue) set() bool {
	return l.path != ""
}

// pageParser parses one page.
type pageParser struct {
	run        *Run
	plan       *Plan
	in         *pageReader
	dec        *xml.Decoder
	emit       func(Sample)
	stack      []kind
	frames     []frame
	part       int    // uptime part of the open kUptimePart element
	detail     []byte // text of the open error element
	detailName string // name of the open error element
	page       Page
	done       bool // rpc-reply was closed
	seen       struct{ rpc, show, command, cookie, result bool }
	err        error  // the first error raised while handing out samples
	lvals      []lval // legacy plans: scratch for the inputs of the definition being evaluated
	lhave      []bool
}

func newPageParser(r *Run, body io.Reader, emit func(Sample)) *pageParser {
	in := newPageReader(body, r.opts.MaxPageBytes)
	pp := &pageParser{run: r, plan: r.plan, in: in, dec: xml.NewDecoder(in), emit: emit,
		frames: make([]frame, r.plan.depth+1)}
	if r.plan.legacy != nil {
		pp.lvals, pp.lhave = make([]lval, r.plan.legacy.maxIns), make([]bool, r.plan.legacy.maxIns)
	}
	return pp
}

func (pp *pageParser) errorf(cause error, format string, args ...any) *Error {
	return &Error{Command: pp.plan.command, reason: ReasonParse, Msg: fmt.Sprintf(format, args...), Err: cause}
}

// parse reads tokens until rpc-reply ends; it never reads past it.
func (pp *pageParser) parse() (Page, error) {
	for !pp.done {
		tok, err := pp.dec.Token()
		if err != nil {
			return pp.page, pp.readError(err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			err = pp.start(t)
		case xml.EndElement:
			pp.end()
		case xml.CharData:
			pp.chars(t)
		}
		if err == nil {
			err = pp.err
		}
		if err != nil {
			return pp.page, err
		}
	}
	switch {
	case !pp.seen.result:
		return pp.page, pp.errorf(nil, "the reply has no execute-result; is the URL a SEMP v1 endpoint?")
	case pp.page.Result.OK() && !pp.seen.command:
		return pp.page, pp.errorf(nil, "the reply is ok but has no rpc/show/%s", pp.plan.command)
	}
	return pp.page, nil
}

// readError classifies an error of the decoder: a failed read of the body is returned wrapped, for the caller to
// classify; everything else is about the reply's content and is a parse *Error.
func (pp *pageParser) readError(err error) error {
	var rf *readFailure
	switch {
	case errors.As(err, &rf):
		return fmt.Errorf("show %s: read the reply: %w", pp.plan.command, rf.err)
	case errors.Is(err, errPageTooLarge):
		return pp.errorf(nil, "the reply page is larger than %d bytes; lower the page size or raise maxPageBytes",
			pp.in.max)
	case errors.Is(err, errCookieTooLarge):
		return pp.cookieTooLarge()
	case errors.Is(err, io.EOF) && len(pp.stack) == 0:
		return pp.errorf(nil, "the reply holds no XML element")
	}
	return pp.errorf(replyError{err}, "malformed XML")
}

func (pp *pageParser) cookieTooLarge() *Error {
	return pp.errorf(nil, "the more-cookie is larger than %d bytes", maxCookieBytes)
}

// start handles a start element.
func (pp *pageParser) start(t xml.StartElement) error {
	if len(pp.stack) >= maxElementDepth {
		return pp.errorf(nil, "elements nested deeper than %d", maxElementDepth)
	}
	name := t.Name.Local
	if len(pp.stack) == 0 {
		if name != elemReply {
			return pp.errorf(nil, "the root element is %s, want <%s>", quote(name), elemReply)
		}
		pp.push(kReply)
		return nil
	}
	switch pp.stack[len(pp.stack)-1] {
	case kReply:
		return pp.envelope(t)
	case kRPC:
		if name != elemShow || pp.seen.show {
			return pp.errorf(nil, "<%s> holds %s, want one <%s>", elemRPC, quote(name), elemShow)
		}
		pp.seen.show = true
		pp.push(kShow)
	case kShow:
		if name != pp.plan.command {
			return pp.errorf(nil, "the reply is for show %s, not show %s", quote(name), pp.plan.command)
		}
		if pp.seen.command {
			return pp.errorf(nil, "a second <%s>", pp.plan.command)
		}
		pp.seen.command = true
		pp.open(pp.plan.root)
	case kData:
		pp.child(name)
	case kCookie, kCookieBody:
		pp.push(kCookieBody)
	case kSkip:
		pp.push(kSkip)
	case kUptimePart:
		// A part with child elements is invalid, and so is its uptime; the children go with it.
		pp.frames[len(pp.stack)-2-commandIndex].uptime.bad[pp.part] = true
		pp.push(kSkip)
	case kResult:
		pp.unknown(elemReply+"/"+elemResult, name)
	case kDetail:
		pp.unknown(elemReply+"/"+pp.detailName, name)
	}
	return nil
}

// envelope handles a child of rpc-reply.
func (pp *pageParser) envelope(t xml.StartElement) error {
	name := t.Name.Local
	switch name {
	case elemRPC:
		if pp.seen.rpc {
			return pp.errorf(nil, "a second <%s>", elemRPC)
		}
		pp.seen.rpc = true
		pp.push(kRPC)
	case elemCookie:
		if pp.seen.cookie {
			return pp.errorf(nil, "a second <%s>", elemCookie)
		}
		pp.seen.cookie = true
		pp.in.startRecording()
		pp.push(kCookie)
	case elemResult:
		if pp.seen.result {
			return pp.errorf(nil, "a second <%s>", elemResult)
		}
		pp.seen.result = true
		pp.result(t.Attr)
		pp.push(kResult)
	case "parse-error", "limit-error", "permission-error":
		pp.detailName = name
		pp.detail = pp.detail[:0]
		pp.push(kDetail)
	default:
		pp.unknown(elemReply, name)
	}
	return nil
}

func (pp *pageParser) result(attrs []xml.Attr) {
	for _, a := range attrs {
		switch a.Name.Local {
		case attrCode:
			pp.page.Result.Code = cut(a.Value)
		case attrReason:
			pp.page.Result.Reason = cut(a.Value)
		case attrReasonCode:
			pp.page.Result.ReasonCode = cut(a.Value)
		}
	}
}

// cut shortens a reply text to maxDetailBytes, on a rune boundary.
func cut(s string) string {
	if len(s) <= maxDetailBytes {
		return s
	}
	return strings.ToValidUTF8(s[:maxDetailBytes], "")
}

// child handles an element below an open data element.
func (pp *pageParser) child(name string) {
	f := pp.top()
	n := f.node
	switch n.leaf {
	case "":
	case catalog.Uptime:
		i := uptimePart(name)
		if i < 0 {
			pp.unknown(n.path, name)
			return
		}
		f.uptime.start(i)
		pp.part = i
		pp.push(kUptimePart)
		return
	default:
		// A leaf with child elements has no value: it is a bad value when it ends, and the children go with it.
		f.nested = true
		pp.push(kSkip)
		return
	}
	c := n.children[name]
	if c == nil {
		pp.unknown(n.path, name)
		return
	}
	pp.open(c)
}

func (pp *pageParser) push(k kind) {
	pp.stack = append(pp.stack, k)
}

// unknown skips an element the catalog does not know, with its subtree; parent is the path of its parent.
func (pp *pageParser) unknown(parent, name string) {
	pp.run.stats.UnknownElements++
	pp.run.skip(Skip{Kind: SkipUnknownElement, Path: parent + "/" + quote(name)})
	pp.push(kSkip)
}

// chars handles character data.
func (pp *pageParser) chars(t xml.CharData) {
	if len(pp.stack) == 0 {
		return // text before rpc-reply; reading stops at its end
	}
	switch pp.stack[len(pp.stack)-1] {
	case kData:
		f := pp.top()
		if !f.node.keepText || !textLeaf(f.node) || f.over {
			return
		}
		if len(f.text)+len(t) > maxTextBytes {
			f.text = append(f.text, t[:maxTextBytes-len(f.text)]...)
			f.over = true
			return
		}
		f.text = append(f.text, t...)
	case kUptimePart:
		pp.frames[len(pp.stack)-2-commandIndex].uptime.add(pp.part, t) // the uptime leaf holding the part
	case kDetail:
		if len(pp.detail) < maxDetailBytes {
			pp.detail = append(pp.detail, t...)
		}
	}
}

func (pp *pageParser) top() *frame {
	return &pp.frames[len(pp.stack)-1-commandIndex]
}

// end handles an end element; encoding/xml has checked that it matches the open element.
func (pp *pageParser) end() {
	k := pp.stack[len(pp.stack)-1]
	switch k {
	case kReply:
		pp.done = true
	case kData:
		pp.close(pp.top())
	case kCookie:
		pp.page.MoreCookie = pp.in.stopRecording()
		if len(pp.page.MoreCookie) > maxCookieBytes && pp.err == nil {
			pp.err = pp.cookieTooLarge()
		}
	case kDetail:
		entry := pp.detailName + ": " + string(pp.detail)
		if pp.page.Result.Detail != "" {
			entry = detailSeparator + entry
		}
		pp.page.Result.Detail = cut(pp.page.Result.Detail + entry)
	}
	pp.stack = pp.stack[:len(pp.stack)-1]
}

// open starts the frame of data element n and sets its const and sibling labels.
func (pp *pageParser) open(n *node) {
	pp.push(kData)
	f := &pp.frames[n.depth]
	f.node = n
	f.text = f.text[:0]
	f.over, f.nested = false, false
	f.vals = resize(f.vals, len(n.labels))
	f.rank = resize(f.rank, len(n.labels))
	f.long = resize(f.long, len(n.labels))
	f.open = 0
	for i, l := range n.labels {
		switch l.role {
		case catalog.ConstLabel:
			f.vals[i] = l.value
		case catalog.SiblingLabel:
			sib := pp.run.siblings[l.siblingSlot]
			f.vals[i], f.long[i] = sib.text, sib.long
		default:
			f.vals[i], f.rank[i] = "", l.none
			f.open++
		}
	}
	f.final, f.drop = false, longValue{}
	if f.open == 0 {
		f.settle()
	}
	f.texts = resize(f.texts, len(n.textNone))
	f.textRank = resize(f.textRank, len(n.textNone))
	f.textLong = resize(f.textLong, len(n.textNone))
	copy(f.textRank, n.textNone)
	f.pending = f.pending[:0]
	f.uptime.reset()
	pp.openLegacy(f, n)
}

// settle marks the frame's label values final and finds an over-long one among them.
func (f *frame) settle() {
	f.final = true
	for _, l := range f.long {
		if l.set() {
			f.drop = l
			return
		}
	}
}

// resize returns s with length n and zero values.
func resize[T any](s []T, n int) []T {
	if cap(s) < n {
		return make([]T, n)
	}
	s = s[:n]
	clear(s)
	return s
}

// close ends the frame of a data element: its leaf value, the end of its label resolution and its info series.
func (pp *pageParser) close(f *frame) {
	n := f.node
	if n.leaf != "" {
		pp.leafValue(f)
	}
	pp.finalize(f)
	if n.leg.isOwner {
		pp.closeLegacy(f)
	}
	if n.info != nil {
		s := newSample(n.info, 1)
		for _, l := range f.textLong {
			if l.set() {
				pp.dropLong(s, l)
				return
			}
		}
		copy(s.Labels[n.base+len(n.labels):], f.texts)
		pp.place(s, n.depth)
	}
}

// leafValue feeds the text of a leaf to the labels and siblings that use it and emits its metric. A text longer than
// maxTextBytes is a bad value for the metric and an over-long value for the labels; a leaf with child elements is a
// bad value, and absent for the labels.
func (pp *pageParser) leafValue(f *frame) {
	n := f.node
	if n.leg.slot >= 0 {
		pp.legacyLeaf(f)
		return
	}
	if !n.keepText {
		return
	}
	if f.nested {
		if n.siblingSlot >= 0 {
			pp.run.siblings[n.siblingSlot] = sibling{}
		}
		pp.badValue(n, "")
		return
	}
	text, label, long := string(f.text), string(f.text), longValue{}
	if f.over {
		label, long = "", longValue{path: n.path, text: cut(text)}
	}
	if n.siblingSlot >= 0 {
		pp.run.siblings[n.siblingSlot] = sibling{text: label, long: long}
	}
	for _, t := range n.targets {
		pp.setTarget(t, label, long)
	}
	if n.metric == nil {
		return
	}
	if f.over {
		pp.badValue(n, text)
		return
	}
	if v, ok := pp.value(f, text); ok {
		pp.place(newSample(n.metric, v), n.depth)
	}
}

// value converts a metric leaf's text; a bad value or unknown state is counted and gives ok false.
func (pp *pageParser) value(f *frame, text string) (v float64, ok bool) {
	switch f.node.leaf {
	case catalog.Number:
		v, ok = parseNumber(text)
	case catalog.Boolean:
		v, ok = parseBool(text)
	case catalog.Uptime:
		if v, ok = f.uptime.seconds(); !ok {
			text = f.uptime.text()
		}
	default: // a text leaf with states; compile refuses any other
		v, ok = f.node.states[text]
		if !ok {
			pp.run.stats.UnknownStates++
			pp.run.skip(Skip{Kind: SkipUnknownState, Path: f.node.path, Text: text})
		}
		return v, ok
	}
	if !ok {
		pp.badValue(f.node, text)
	}
	return v, ok
}

func (pp *pageParser) badValue(n *node, text string) {
	pp.run.stats.BadValues++
	pp.run.skip(Skip{Kind: SkipBadValue, Path: n.path, Text: text})
}

// setTarget offers a source's text to one label slot: the first candidate with a value wins, so an empty text never
// takes a slot. long marks a text longer than maxTextBytes, which takes the slot like any value.
func (pp *pageParser) setTarget(t target, text string, long longValue) {
	if text == "" && !long.set() {
		return
	}
	f := &pp.frames[t.depth]
	if t.text {
		if t.rank < f.textRank[t.slot] {
			f.texts[t.slot], f.textRank[t.slot], f.textLong[t.slot] = text, t.rank, long
		}
		return
	}
	if t.rank >= f.rank[t.slot] {
		return
	}
	f.vals[t.slot], f.rank[t.slot], f.long[t.slot] = text, t.rank, long
	if t.rank == 0 {
		f.open--
		if f.open == 0 {
			pp.finalize(f)
		}
	}
}

// finalize marks a frame's label values as final and moves its waiting samples on, or drops them when a value is
// over-long.
func (pp *pageParser) finalize(f *frame) {
	if f.final {
		return
	}
	f.settle()
	pending := f.pending
	for i, s := range pending {
		if f.drop.set() {
			pp.dropLong(s, f.drop)
		} else {
			copy(s.Labels[f.node.base:], f.vals)
			pp.place(s, f.node.depth-1)
		}
		pending[i] = Sample{}
	}
	f.pending = pending[:0]
}

func newSample(m *catalog.Metric, v float64) Sample {
	return Sample{Metric: m, Labels: make([]string, len(m.Labels)), Value: v}
}

// place fills in the label values of the frames from depth outward; the sample waits at the first frame whose values
// are not final yet, is dropped at a frame with an over-long value, and is handed out when none is left.
func (pp *pageParser) place(s Sample, depth int) {
	for d := depth; d >= 0; d-- {
		f := &pp.frames[d]
		if len(f.node.labels) == 0 {
			continue
		}
		if !f.final {
			f.pending = append(f.pending, s)
			return
		}
		if f.drop.set() {
			pp.dropLong(s, f.drop)
			return
		}
		copy(s.Labels[f.node.base:], f.vals)
	}
	if pp.err == nil {
		pp.err = pp.run.finish(s, pp.emit)
	}
}

// dropLong drops a sample whose row has a label value longer than maxTextBytes.
func (pp *pageParser) dropLong(s Sample, l longValue) {
	pp.run.stats.LongLabels++
	pp.run.skip(Skip{Kind: SkipLongLabel, Path: l.path, Text: l.text, Sample: s})
}
