package flatten

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"strconv"

	"solace_semp_exporter/internal/catalog"
)

// Status reasons of a refused page; phase 4 maps them to solace_scrape_collector_error{reason}.
const (
	ReasonParse       = "parse"        // not a well-formed rpc-reply/rpc/show/<command> reply, or over a size limit
	ReasonSeriesLimit = "series_limit" // the run produced more series than Options.MaxSeries
	ReasonRejected    = "rejected"     // the broker failed the command on an earlier page of the run
)

// Error is a page the flattener refused. Every sample of the run handed out before it must be discarded: a truncated
// list is never emitted. A Run that returned an error returns it again for every later page.
type Error struct {
	Command string
	reason  string
	Msg     string // what is wrong and what to do about it; reply text in it is quoted and cut
	Err     error  // the underlying cause, if any
}

func (e *Error) Error() string {
	s := "show " + e.Command + ": " + e.Msg
	if e.Err != nil {
		s += ": " + e.Err.Error()
	}
	return s
}

// Reason returns the status reason: ReasonParse, ReasonSeriesLimit or ReasonRejected.
func (e *Error) Reason() string {
	return e.reason
}

// Unwrap returns the underlying cause.
func (e *Error) Unwrap() error {
	return e.Err
}

// replyError carries an error whose message holds reply text (an *xml.SyntaxError names elements of the reply): its
// message is quoted and cut like every reply text in an error, and the error itself stays in the chain for errors.As.
type replyError struct {
	err error
}

func (e replyError) Error() string {
	return quote(e.err.Error())
}

func (e replyError) Unwrap() error {
	return e.err
}

// quote cuts a reply text to maxDetailBytes and quotes it with Go escapes, in ASCII: the one form reply text takes in
// an error message or a Skip.Path, so neither can run long or carry line breaks into a log.
func quote(s string) string {
	return strconv.QuoteToASCII(cut(s))
}

// Options are the limits of one run.
type Options struct {
	// MaxSeries caps the distinct series of the run across all its pages; 0 means no cap. Past it Page fails with
	// ReasonSeriesLimit.
	MaxSeries int
	// MaxPageBytes caps the size of one reply page, counted as the XML decoder reads it (after the U+FFFD
	// replacement); 0 means DefaultMaxPageBytes. A larger page fails with ReasonParse.
	MaxPageBytes int64
	// OnSkip, when set, is called for everything the stats count as skipped, for example to log the first skip per
	// metric or element: unknown elements point to newer firmware, duplicates to a missing key label, unknown states
	// and bad values to a missing states.txt entry or a firmware change, page conflicts to per-page subtotals.
	OnSkip func(Skip)
}

// SkipKind says why something was skipped.
type SkipKind string

// Skip kinds; each has its count in Stats.
const (
	SkipUnknownElement SkipKind = "unknown_element" // Stats.UnknownElements
	SkipDuplicate      SkipKind = "duplicate"       // Stats.DuplicateSeries
	SkipPageConflict   SkipKind = "page_conflict"   // Stats.PageConflicts
	SkipUnknownState   SkipKind = "unknown_state"   // Stats.UnknownStates
	SkipBadValue       SkipKind = "bad_value"       // Stats.BadValues
	SkipLongLabel      SkipKind = "long_label"      // Stats.LongLabels
)

// Skip is one skipped element, sample or value, as Options.OnSkip receives it. Its texts come from the reply: they
// are untrusted and cut to maxDetailBytes.
type Skip struct {
	Kind SkipKind
	// Path is the element path below show of the skipped element, of the metric's leaf or, for a long label, of the
	// label's source leaf. The name of an unknown element is quoted (see quote): rpc-reply/"name" for an unknown
	// child of rpc-reply.
	Path string
	// Text is the value text of an unknown state or a bad value (the parts of an uptime; empty for a leaf with child
	// elements), the start of a long label's value, or the value kept for a page conflict.
	Text string
	// Sample is the dropped sample of a duplicate, a page conflict or a long label. For a long label, the label
	// values of the row with the long value and of the rows around it are not filled in.
	Sample Sample
}

// Sample is one value of one series. Labels holds the label values in the order of Metric.Labels; the slice belongs
// to the receiver.
type Sample struct {
	// Metric is the catalog definition of a sample under a new name; nil for a legacy sample.
	Metric *catalog.Metric
	// Legacy is the definition of a sample under today's name; nil for a new name.
	Legacy *LegacyMetric
	Labels []string
	Value  float64
}

// LegacyMetric is what a legacy sample is written with: today's name, help and type, and its label names, which
// Sample.Labels follows. One definition is shared by all samples of a metric.
type LegacyMetric struct {
	Name    string
	Help    string
	Counter bool     // TYPE counter, otherwise gauge
	Labels  []string // the label names, in today's order
	Path    string   // the element path of the metric's value, for skip reports; the name for a constant
}

// path returns the element path of the sample's metric, for skip reports.
func (s Sample) path() string {
	if s.Legacy != nil {
		return s.Legacy.Path
	}
	return s.Metric.Path
}

// Result is the reply's execute-result, as the broker sent it.
type Result struct {
	Code       string // ok or fail
	Reason     string
	ReasonCode string
	// Detail holds the text of the reply's parse-error, limit-error and permission-error elements ("<element>:
	// <text>", joined with "; "), cut to maxDetailBytes in all. Code, Reason and ReasonCode are cut to the same size.
	Detail string
}

// OK reports whether the broker executed the command.
func (r Result) OK() bool {
	return r.Code == resultOK
}

// Page is what one reply page tells the caller besides its samples.
type Page struct {
	// MoreCookie is the content of the reply's more-cookie element (the <rpc> of the next page) as the broker sent
	// it, for showcmd's Pager.Next; empty on the last page.
	MoreCookie string
	Result     Result
}

// Stats are the counts of a run, over all its pages.
type Stats struct {
	Pages           int // pages parsed to the end
	Series          int // distinct series handed to emit
	UnknownElements int // elements the catalog does not know, each skipped with its subtree
	DuplicateSeries int // samples of a series emitted before on the same page (the first one wins)
	// PageRepeats counts samples of a series emitted on an earlier page with the same value, dropped without a
	// report: counts and limits outside the rows, which every page repeats.
	PageRepeats int
	// PageConflicts counts samples of a series emitted on an earlier page with another value; the first value is
	// kept. Per-page subtotals show up here.
	PageConflicts int
	UnknownStates int // texts of a state-mapped leaf that its mapping does not list
	// BadValues counts number, boolean and uptime values that do not parse, metric texts longer than maxTextBytes,
	// and leaves with child elements whose value is used.
	BadValues int
	// LongLabels counts samples dropped because a label value of their row is longer than maxTextBytes; it is never
	// cut, as two cut values could make two series one.
	LongLabels    int
	ReplacedChars int // invalid UTF-8 sequences and characters XML forbids, read as U+FFFD
}

// Plan is the flattening plan of one command on one platform, compiled from the catalog. It is immutable and safe for
// concurrent use; compile it once and start a Run per scrape.
type Plan struct {
	command  string
	platform catalog.Platform
	root     *node
	depth    int                        // depth of the deepest node below the command element
	metrics  map[*catalog.Metric]uint32 // the index of every metric of the tree, for the series keys
	siblings int                        // sibling sources of the tree
	legacy   *legacyPlan                // the legacy definitions the plan writes; nil for new names
}

// Option changes what Compile builds.
type Option func(*compileOptions)

type compileOptions struct {
	legacy  bool
	targets []*catalog.LegacyTarget
}

// WithLegacy makes the plan write today's metric names: it compiles the legacy definitions of targets, and only
// those, in place of the catalog's metrics. Every target must belong to the command and apply to the platform.
func WithLegacy(targets []*catalog.LegacyTarget) Option {
	return func(o *compileOptions) { o.legacy, o.targets = true, targets }
}

// Compile builds the plan of cmd on platform p (catalog.Software or catalog.Appliance). It fails when the command
// does not exist on p or when the catalog is inconsistent (a label source that is not a leaf of the reply tree or
// passes through a row, a sibling label below a row, or a metric whose label list differs from the labels of its node
// chain): both are systemic and no reply could be flattened. With WithLegacy the plan writes the legacy samples of
// the given targets instead; a legacy definition that does not resolve against the reply tree fails the same way.
func Compile(cmd *catalog.Command, p catalog.Platform, opts ...Option) (*Plan, error) {
	if cmd == nil {
		return nil, fmt.Errorf("flatten: no command given")
	}
	reply := cmd.Reply(p)
	if reply == nil {
		return nil, fmt.Errorf("flatten: show %s has no reply on platform %q; check the broker kind (isHWBroker)",
			cmd.Name, p)
	}
	var o compileOptions
	for _, opt := range opts {
		opt(&o)
	}
	c := &compiler{metrics: map[*catalog.Metric]uint32{}}
	if o.legacy {
		c.legacy, c.nodes = true, map[*catalog.ReplyNode]*node{}
		root, err := c.build(reply.Root, nil)
		if err == nil {
			err = c.compileLegacy(cmd, reply, p, root, o.targets)
		}
		if err != nil {
			return nil, fmt.Errorf("flatten: show %s (%s): legacy definitions inconsistent, regenerate the catalog and "+
				"check overrides/legacy.txt: %w", cmd.Name, p, err)
		}
		return &Plan{command: cmd.Name, platform: p, root: root, depth: c.depth, metrics: c.metrics,
			legacy: c.plan}, nil
	}
	root, err := c.compile(reply.Root)
	if err != nil {
		return nil, fmt.Errorf("flatten: show %s (%s): catalog inconsistent, regenerate it and check the overrides: %w",
			cmd.Name, p, err)
	}
	return &Plan{command: cmd.Name, platform: p, root: root, depth: c.depth, metrics: c.metrics,
		siblings: c.siblings}, nil
}

// Command returns the command the plan flattens.
func (pl *Plan) Command() string {
	return pl.command
}

// Platform returns the broker platform the plan was compiled for.
func (pl *Plan) Platform() catalog.Platform {
	return pl.platform
}

// NewRun starts a run: the state of one command across its pages.
func (pl *Plan) NewRun(opts Options) *Run {
	if opts.MaxPageBytes <= 0 {
		opts.MaxPageBytes = DefaultMaxPageBytes
	}
	return &Run{plan: pl, opts: opts, seen: map[seriesKey]seriesEntry{}, siblings: make([]sibling, pl.siblings)}
}

// New compiles the plan of cmd on platform p and starts a run.
func New(cmd *catalog.Command, p catalog.Platform, opts Options) (*Run, error) {
	pl, err := Compile(cmd, p)
	if err != nil {
		return nil, err
	}
	return pl.NewRun(opts), nil
}

// Run flattens the pages of one command. It holds the series seen so far, for duplicate detection and the series
// cap, the last text of every sibling source, and the stats. A Run is not safe for concurrent use.
type Run struct {
	plan     *Plan
	opts     Options
	seen     map[seriesKey]seriesEntry
	key      []byte    // scratch buffer of seriesKeyOf
	siblings []sibling // the last text of each sibling source, by slot; kept across pages
	page     int       // index of the page being parsed
	stats    Stats
	err      error
}

// seriesKeyBytes is the size of a series key: 128 bits of SHA-256, so a collision of two series is out of reach even
// for a broker that chooses the label values.
const seriesKeyBytes = 16

// seriesKey identifies a series by a hash of its metric and label values: its size is the same whatever the length of
// the values.
type seriesKey [seriesKeyBytes]byte

// seriesEntry is what a run keeps of an emitted series: enough to tell a repeat on a later page from a conflict.
type seriesEntry struct {
	value float64
	page  int
}

// sibling is the last text of a sibling source; long is set instead when the text was longer than maxTextBytes.
type sibling struct {
	text string
	long longValue
}

// labelSeparator ends each label value in a series key; 0xff never occurs in valid UTF-8.
const labelSeparator = 0xff

// skip reports a skip to Options.OnSkip.
func (r *Run) skip(s Skip) {
	if r.opts.OnSkip != nil {
		s.Text = cut(s.Text)
		r.opts.OnSkip(s)
	}
}

// Stats returns the counts so far.
func (r *Run) Stats() Stats {
	return r.stats
}

// Page parses one complete rpc-reply in a single pass and hands every sample to emit. Samples are handed out as soon
// as their labels are known, so emit is called while the page is being read. body and emit must not be nil.
//
// A failed execute-result is reported in Page.Result, not as an error, and every later Page of the run fails with
// ReasonRejected: the caller must discard the samples of the run (reason rejected), as after an error. An error is
// either an *Error (ReasonParse, ReasonSeriesLimit, ReasonRejected) or, when reading body failed, that read error
// wrapped with %w, for the caller to classify with errors.Is (context.DeadlineExceeded is a timeout). On an error
// the returned Page is empty.
func (r *Run) Page(body io.Reader, emit func(Sample)) (Page, error) {
	if r.err != nil {
		return Page{}, r.err
	}
	pp := newPageParser(r, body, emit)
	page, err := pp.parse()
	r.stats.ReplacedChars += pp.in.replaced
	r.page++
	if err != nil {
		r.err = err
		return Page{}, err
	}
	r.stats.Pages++
	if !page.Result.OK() {
		r.err = &Error{Command: r.plan.command, reason: ReasonRejected,
			Msg: fmt.Sprintf("the broker failed the command on page %d (code %s, reason %s); discard the run's "+
				"samples and start a new run", r.page, quote(page.Result.Code), quote(page.Result.Reason))}
	}
	return page, nil
}

// finish hands a sample with all labels resolved to emit, unless its series was emitted before. It returns an error
// when the sample would exceed the series cap.
func (r *Run) finish(s Sample, emit func(Sample)) error {
	key := r.seriesKeyOf(s)
	if prev, ok := r.seen[key]; ok {
		switch {
		case prev.page == r.page:
			r.stats.DuplicateSeries++
			r.skip(Skip{Kind: SkipDuplicate, Path: s.path(), Sample: s})
		case sameValue(prev.value, s.Value):
			r.stats.PageRepeats++
		default:
			r.stats.PageConflicts++
			r.skip(Skip{Kind: SkipPageConflict, Path: s.path(), Text: formatValue(prev.value), Sample: s})
		}
		return nil
	}
	if r.opts.MaxSeries > 0 && r.stats.Series >= r.opts.MaxSeries {
		return &Error{Command: r.plan.command, reason: ReasonSeriesLimit,
			Msg: fmt.Sprintf("more than %d series (maxSeries); narrow the show value or raise maxSeries", r.opts.MaxSeries)}
	}
	r.seen[key] = seriesEntry{value: s.Value, page: r.page}
	r.stats.Series++
	emit(s)
	return nil
}

// seriesKeyOf hashes the index of the sample's metric and its label values, each ended by labelSeparator.
func (r *Run) seriesKeyOf(s Sample) seriesKey {
	index := r.plan.metrics[s.Metric]
	if s.Legacy != nil {
		index = r.plan.legacy.names[s.Legacy.Name]
	}
	b := binary.BigEndian.AppendUint32(r.key[:0], index)
	for _, v := range s.Labels {
		b = append(b, v...)
		b = append(b, labelSeparator)
	}
	r.key = b
	sum := sha256.Sum256(b)
	return seriesKey(sum[:seriesKeyBytes])
}

// sameValue reports whether two samples of a series carry the same value; NaN repeats NaN.
func sameValue(a, b float64) bool {
	return a == b || (math.IsNaN(a) && math.IsNaN(b))
}

func formatValue(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}
