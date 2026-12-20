package promout

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/common/expfmt"

	"solace_semp_exporter/internal/collect"
)

// Defaults and header of the streamed reply.
const (
	// DefaultSafetyMargin is taken off the scrape timeout Prometheus announces, so the reply is complete before the
	// scrape is given up.
	DefaultSafetyMargin = 500 * time.Millisecond
	// ScrapeTimeoutHeader carries the scrape timeout of Prometheus, in seconds.
	ScrapeTimeoutHeader = "X-Prometheus-Scrape-Timeout-Seconds"

	maxTimeoutSeconds = 24 * 60 * 60 // a larger announced timeout is taken as this
)

// Errors of a command that did not report: the scrape deadline passed, or the run ended without it.
var (
	errDeadline = errors.New("not finished before the scrape deadline; raise the scrape timeout or narrow the request")
	errNoResult = errors.New("the scrape ended before the command reported")
)

// RunFunc runs the commands of one scrape and calls deliver once per finished command, as collect.Collector.Run
// does. It must return when ctx ends.
type RunFunc func(ctx context.Context, deliver func(collect.Result)) error

// Stream runs a scrape and writes it into w as it goes. lines are the commands run gives results for; the reply
// carries their families and status series. It returns an error only when the reply could not be written (the
// client is gone), after which nothing more is written.
func (o *Output) Stream(w http.ResponseWriter, r *http.Request, lines []collect.Line, run RunFunc) error {
	format := expfmt.NegotiateAccept(r.Header, expfmt.FmtText, expfmt.FmtOpenMetrics_1_0_0)
	w.Header().Set("Content-Type", string(format))
	enc := expfmt.NewEncoder(w, format)
	flush := http.NewResponseController(w).Flush

	ctx, cancel := o.deadlineContext(r)
	results := make(chan collect.Result, len(lines))
	var runErr error
	go func() {
		runErr = run(ctx, func(res collect.Result) { results <- res })
		close(results)
	}()
	defer func() {
		cancel()
		for range results { // the commands end quickly once the context is done
		}
	}()

	start := time.Now()
	st := newStreamState(o, lines)
	var writeErr error
loop:
	for st.pending > 0 {
		select {
		case res, ok := <-results:
			if !ok {
				break loop
			}
			if writeErr = st.finish(res, enc, flush); writeErr != nil {
				return o.writeFailed(writeErr)
			}
		case <-ctx.Done():
			break loop
		}
	}

	// Whatever has not reported is a timeout, or a scrape that ended early.
	for i, line := range lines {
		if st.results[i] != nil {
			continue
		}
		res := collect.Result{Index: i, Line: line, Reason: collect.ReasonTimeout, Err: errDeadline,
			Duration: time.Since(start)}
		if ctx.Err() == nil {
			res.Reason, res.Err = collect.ReasonUnclassified, errors.Join(errNoResult, runErr)
		}
		o.logger.Warn("command failed", "command", line.Label, "reason", res.Reason, "err", res.Err)
		st.results[i] = &res
	}
	if err := st.end(enc, flush); err != nil {
		return o.writeFailed(err)
	}
	return nil
}

func (o *Output) writeFailed(err error) error {
	o.logger.Warn("the reply could not be written; the client may have gone", "err", err)
	return fmt.Errorf("promout: writing the reply: %w", err)
}

// deadlineContext returns the context of the scrape: the request's, ended at the deadline the scrape timeout header
// gives, minus the safety margin.
func (o *Output) deadlineContext(r *http.Request) (context.Context, context.CancelFunc) {
	d, ok := scrapeDeadline(r.Header.Get(ScrapeTimeoutHeader), o.margin)
	if !ok {
		return context.WithCancel(r.Context())
	}
	return context.WithTimeout(r.Context(), d)
}

// scrapeDeadline parses the scrape timeout header (seconds) and takes margin off it; when that leaves nothing, the
// deadline is half the timeout. A missing, malformed or non-positive value gives no deadline.
func scrapeDeadline(header string, margin time.Duration) (time.Duration, bool) {
	secs, err := strconv.ParseFloat(header, 64)
	if err != nil || math.IsNaN(secs) || secs <= 0 {
		return 0, false
	}
	secs = min(secs, maxTimeoutSeconds)
	timeout := time.Duration(secs * float64(time.Second))
	if d := timeout - margin; d > 0 {
		return d, true
	}
	return max(timeout/2, time.Nanosecond), true
}

// streamState is the writer's state of one reply.
type streamState struct {
	o         *Output
	lines     []collect.Line
	results   []*collect.Result // by line index; nil while running
	pending   int
	producing map[string]int // family -> running lines that can produce it
	lineNames [][]string
	held      *familySet          // families of finished commands that a running command can still produce
	written   map[string]struct{} // families already written
}

func newStreamState(o *Output, lines []collect.Line) *streamState {
	st := &streamState{o: o, lines: lines, results: make([]*collect.Result, len(lines)), pending: len(lines),
		producing: map[string]int{}, lineNames: make([][]string, len(lines)), held: newFamilySet(),
		written: map[string]struct{}{}}
	for i, l := range lines {
		st.lineNames[i] = slices.Compact(slices.Sorted(slices.Values(o.families(l))))
		for _, n := range st.lineNames[i] {
			st.producing[n]++
		}
	}
	return st
}

// finish takes the result of a command: its families are held or written, and written ones are flushed.
func (st *streamState) finish(res collect.Result, enc expfmt.Encoder, flush func() error) error {
	if st.results[res.Index] != nil {
		return nil // one result per line; a second one is ignored
	}
	st.results[res.Index] = &res
	st.pending--
	for _, n := range st.lineNames[res.Index] {
		st.producing[n]--
	}
	if res.OK() {
		n, err := st.o.addResult(st.held, res, st.written)
		switch {
		case err != nil:
			failed := st.o.failResult(res, err)
			st.results[res.Index] = &failed
		case n > 0:
			command := res.Line.Request.Command()
			st.o.metrics.CrossCommandDuplicate(command, n)
			st.o.logger.Debug("series dropped: another command produced them first", "command", res.Line.Label,
				"series", n)
		}
	}
	return st.release(enc, flush, false)
}

// release writes the held families that no running command can produce, or all of them with all set, and flushes.
func (st *streamState) release(enc expfmt.Encoder, flush func() error, all bool) error {
	var out []*family
	for _, name := range st.held.names() {
		if all || st.producing[name] <= 0 {
			out = append(out, st.held.take(name))
		}
	}
	return st.write(enc, flush, out)
}

// end writes everything held and then the status series, and closes the encoder.
func (st *streamState) end(enc expfmt.Encoder, flush func() error) error {
	if err := st.release(enc, flush, true); err != nil {
		return err
	}
	results := make([]collect.Result, len(st.results))
	for i, r := range st.results {
		results[i] = *r
	}
	status := newFamilySet()
	st.o.addStatus(status, results)
	if err := st.write(enc, flush, status.all()); err != nil {
		return err
	}
	if c, ok := enc.(io.Closer); ok {
		if err := c.Close(); err != nil {
			return err
		}
	}
	_ = flush() // a writer that cannot flush has sent everything on return
	return nil
}

// write encodes families and flushes them to the client.
func (st *streamState) write(enc expfmt.Encoder, flush func() error, fams []*family) error {
	if len(fams) == 0 {
		return nil
	}
	reg := prometheus.NewRegistry()
	if err := reg.Register(&familyCollector{o: st.o, fams: fams}); err != nil {
		return fmt.Errorf("registering the families: %w", err)
	}
	mfs, err := reg.Gather()
	if err != nil {
		// Gather returns every family it could build; the ones it could not are named in the error.
		st.o.logger.Warn("families left out of the reply", "err", err)
	}
	units := make(map[string]string, len(fams))
	for _, f := range fams {
		units[f.name] = f.unit
		st.written[f.name] = struct{}{}
	}
	for _, mf := range mfs {
		if u := units[mf.GetName()]; u != "" {
			mf.Unit = &u
		}
		if err := enc.Encode(mf); err != nil {
			return err
		}
	}
	_ = flush() // httptest recorders and some wrappers cannot flush; the data is written all the same
	return nil
}
