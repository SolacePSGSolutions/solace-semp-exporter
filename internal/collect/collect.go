package collect

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"solace_semp_exporter/internal/flatten"
	"solace_semp_exporter/internal/semp"
)

// Collector runs scrapes. It holds no per-scrape state and is safe for concurrent use.
type Collector struct {
	logger  *slog.Logger
	plans   *PlanCache
	metrics *Metrics
}

// New returns a Collector. All three dependencies are required.
func New(logger *slog.Logger, plans *PlanCache, metrics *Metrics) (*Collector, error) {
	if logger == nil || plans == nil || metrics == nil {
		return nil, errors.New("collect: New needs a logger, a plan cache and the self-metrics")
	}
	return &Collector{logger: logger, plans: plans, metrics: metrics}, nil
}

// Run runs lines against the broker behind client, at most MaxParallel at a time, and calls deliver once per line as
// the command finishes (never concurrently). It returns when every line has been delivered. It returns an error,
// before anything is sent or delivered, only for invalid options. Run does not close client: its creator does, after
// Run has returned.
func (c *Collector) Run(ctx context.Context, client *semp.BrokerClient, lines []Line, opts Options,
	deliver func(Result)) error {
	if err := opts.validate(); err != nil {
		return err
	}
	var (
		latch   semp.Latch   // closed by the first broker-level failure of the scrape
		notSent atomic.Int64 // commands the latch stopped
		mu      sync.Mutex
		wg      sync.WaitGroup
		slots   = make(chan struct{}, MaxParallel)
	)
	send := func(r Result) {
		mu.Lock()
		defer mu.Unlock()
		defer func() {
			if p := recover(); p != nil {
				c.logger.Error("delivering a result failed; the other commands go on", "command", r.Line.Label,
					"panic", fmt.Sprint(p))
			}
		}()
		deliver(r)
	}
	for i, line := range lines {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			send(c.failed(i, line, ReasonTimeout, fmt.Errorf("not started: %w", ctx.Err()), 0))
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			r := c.runLine(ctx, client, i, line, opts, &latch)
			if errors.As(r.Err, new(*semp.NotSentError)) {
				notSent.Add(1)
			}
			send(r)
		}()
	}
	wg.Wait()
	if n := notSent.Load(); n > 0 {
		c.logger.Warn("commands not sent: an earlier command of the scrape failed at the broker; see its log line",
			"count", n, "reason", reasonOf(latch.Err()))
	}
	return nil
}

// runLine runs one command and never panics: a failure inside it fails that command only. A command that the latch
// stops is not logged; Run logs them once.
func (c *Collector) runLine(ctx context.Context, client *semp.BrokerClient, i int, line Line, opts Options,
	latch *semp.Latch) (res Result) {
	start := time.Now()
	defer func() {
		if p := recover(); p != nil {
			res = c.failed(i, line, ReasonUnclassified, fmt.Errorf("internal error: %v", p), time.Since(start))
		}
	}()
	if be := latch.Err(); be != nil {
		return notSentResult(i, line, &semp.NotSentError{Cause: be}, 0)
	}
	if err := ctx.Err(); err != nil {
		return c.failed(i, line, ReasonTimeout, fmt.Errorf("not started: %w", err), 0)
	}

	req := line.Request
	command := req.Command()
	var plan *flatten.Plan
	var err error
	if targets := c.plans.LegacyTargets(line); len(targets) > 0 {
		plan, err = c.plans.LegacyPlan(command, req.Platform(), targets)
	} else {
		plan, err = c.plans.Plan(command, req.Platform())
	}
	if err != nil {
		return c.failed(i, line, reasonOf(err), err, time.Since(start))
	}
	runOpts := flatten.Options{MaxSeries: opts.MaxSeries}
	if c.logger.Enabled(ctx, slog.LevelDebug) {
		runOpts.OnSkip = func(s flatten.Skip) {
			c.logger.Debug("skipped", "command", line.Label, "kind", string(s.Kind), "path", s.Path, "text", s.Text)
		}
	}
	run := plan.NewRun(runOpts)
	var samples []flatten.Sample
	err = client.Fetch(ctx, req, semp.PageOptions{PageSize: opts.PageSize, MaxPages: opts.MaxPages, Latch: latch},
		func(body io.Reader) (string, error) {
			page, err := run.Page(body, func(s flatten.Sample) { samples = append(samples, s) })
			if err != nil {
				return "", err
			}
			if !page.Result.OK() {
				return "", &RejectedError{Command: command, Result: page.Result}
			}
			return page.MoreCookie, nil
		})
	c.metrics.observe(command, run.Stats())
	switch {
	case errors.As(err, new(*semp.NotSentError)):
		return notSentResult(i, line, err, time.Since(start))
	case err != nil:
		return c.failed(i, line, reasonOf(err), err, time.Since(start))
	}
	return Result{Index: i, Line: line, Samples: samples, Duration: time.Since(start)}
}

// notSentResult is the result of a command that the latch stopped: the reason of the failure that closed it.
func notSentResult(i int, line Line, err error, d time.Duration) Result {
	return Result{Index: i, Line: line, Reason: reasonOf(err), Err: err, Duration: d}
}

// failed builds the result of a failed command, with no samples, and logs it.
func (c *Collector) failed(i int, line Line, reason string, err error, d time.Duration) Result {
	c.logger.Warn("command failed", "command", line.Label, "reason", reason, "err", err)
	return Result{Index: i, Line: line, Reason: reason, Err: err, Duration: d}
}

// RejectedError is a reply whose execute-result is not ok (reason rejected). Result holds the broker's code, reason
// and detail texts.
type RejectedError struct {
	Command string
	Result  flatten.Result
}

func (e *RejectedError) Error() string {
	s := fmt.Sprintf("show %s: the broker failed the command (code %q, reason %q", e.Command, e.Result.Code,
		e.Result.Reason)
	if e.Result.Detail != "" {
		s += fmt.Sprintf(", detail %q", e.Result.Detail)
	}
	return s + "); check the show value and the broker user's access"
}

// Reason returns ReasonRejected.
func (e *RejectedError) Reason() string { return ReasonRejected }

// reasonOf maps an error to one reason of Reasons: the reason of the first error in the chain that has one and
// whose reason is known, a timeout for a context deadline or cancel, ReasonUnclassified otherwise.
func reasonOf(err error) string {
	var r interface{ Reason() string }
	if errors.As(err, &r) && slices.Contains(Reasons, r.Reason()) {
		return r.Reason()
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return ReasonTimeout
	}
	return ReasonUnclassified
}
