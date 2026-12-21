package collect

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"solace_semp_exporter/internal/flatten"
	"solace_semp_exporter/internal/semp"
	"solace_semp_exporter/internal/showcmd"
)

func TestRunOneCommand(t *testing.T) {
	c, _, logs := testCollector(t)
	memory := syntheticReply(t, "memory")
	fb := newBroker(t, reply(memory))
	got := runAll(t, c, fb.client, []Line{line(t, "memory")}, Options{})
	r := got[0]
	if !r.OK() || r.Err != nil || r.Reason != "" || r.Index != 0 {
		t.Fatalf("result %+v", r)
	}
	if want := flattenCount(t, "memory", memory); want == 0 || len(r.Samples) != want {
		t.Errorf("%d samples, want %d", len(r.Samples), want)
	}
	if r.Duration <= 0 || r.Line.Label != "memory" {
		t.Errorf("duration %v, label %q", r.Duration, r.Line.Label)
	}
	if fb.requests() != 1 || fb.bodies[0] != "<rpc><show><memory/></show></rpc>" {
		t.Errorf("requests %q", fb.bodies)
	}
	noLeak(t, "log", logs.String())
}

func TestRunSeveralCommands(t *testing.T) {
	c, _, _ := testCollector(t)
	replies := map[string]string{
		"memory":      syntheticReply(t, "memory"),
		"version":     syntheticReply(t, "version"),
		"message-vpn": capturedReply(t, "semp1-vpn.txt", "message-vpn"),
	}
	fb := newBroker(t, byCommand(replies))
	lines := []Line{line(t, "memory"), line(t, "version"), line(t, "message-vpn")}
	for i, r := range runAll(t, c, fb.client, lines, Options{}) {
		command := lines[i].Request.Command()
		if !r.OK() || len(r.Samples) == 0 {
			t.Errorf("%s: %+v", command, r)
		}
		for _, s := range r.Samples {
			if !strings.HasPrefix(s.Metric.Path, command+"/") && s.Metric.Path != command {
				t.Errorf("%s: sample of %s", command, s.Metric.Path)
			}
		}
	}
	if fb.requests() != 3 {
		t.Errorf("%d requests", fb.requests())
	}
}

func TestPaging(t *testing.T) {
	c, _, _ := testCollector(t)
	client := line(t, "client:stats")
	page := syntheticReply(t, "client")
	var n atomic.Int64
	fb := newBroker(t, func(w http.ResponseWriter, _ string) {
		switch i := int(n.Add(1)); {
		case i < 3:
			_, _ = io.WriteString(w, withCookie(page, pageCookie(t, client.Request, i)))
		default:
			_, _ = io.WriteString(w, page)
		}
	})
	r := runAll(t, c, fb.client, []Line{client}, Options{})[0]
	if !r.OK() || fb.requests() != 3 {
		t.Fatalf("%+v after %d requests", r, fb.requests())
	}
	// The pages repeat the same series; each is delivered once.
	if want := flattenCount(t, "client", page); len(r.Samples) != want {
		t.Errorf("%d samples, want %d", len(r.Samples), want)
	}
}

func TestPagingFailures(t *testing.T) {
	client := line(t, "client:stats")
	page := syntheticReply(t, "client")
	endless := func(t *testing.T) func(http.ResponseWriter, string) {
		var n atomic.Int64
		return func(w http.ResponseWriter, _ string) {
			_, _ = io.WriteString(w, withCookie(page, pageCookie(t, client.Request, int(n.Add(1)))))
		}
	}
	tests := []struct {
		name     string
		serve    func(*testing.T) func(http.ResponseWriter, string)
		maxPages int
		reason   string
		want     string
		requests int
	}{
		{"cap reached", endless, 3, ReasonPageLimit, "more than 3 pages", 3},
		{"no cap, the broker never ends: only a repeated cookie stops it", func(t *testing.T) func(http.ResponseWriter, string) {
			return func(w http.ResponseWriter, _ string) {
				_, _ = io.WriteString(w, withCookie(page, pageCookie(t, client.Request, 1)))
			}
		}, 0, ReasonPageLimit, "repeated a more-cookie", 2},
		{"page 2 fails with HTTP 500: page 1 is not delivered", func(t *testing.T) func(http.ResponseWriter, string) {
			var n atomic.Int64
			return func(w http.ResponseWriter, _ string) {
				if n.Add(1) == 2 {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				_, _ = io.WriteString(w, withCookie(page, pageCookie(t, client.Request, 1)))
			}
		}, 0, ReasonHTTP, "page 2", 2},
		{"page 2 is not XML", func(t *testing.T) func(http.ResponseWriter, string) {
			var n atomic.Int64
			return func(w http.ResponseWriter, _ string) {
				if n.Add(1) == 2 {
					_, _ = io.WriteString(w, "<rpc-reply><rpc><show><client><name>x")
					return
				}
				_, _ = io.WriteString(w, withCookie(page, pageCookie(t, client.Request, 1)))
			}
		}, 0, ReasonParse, "page 2", 2},
		{"page 2 execute-result fails", func(t *testing.T) func(http.ResponseWriter, string) {
			var n atomic.Int64
			return func(w http.ResponseWriter, _ string) {
				if n.Add(1) == 2 {
					_, _ = io.WriteString(w, failedReply("client"))
					return
				}
				_, _ = io.WriteString(w, withCookie(page, pageCookie(t, client.Request, 1)))
			}
		}, 0, ReasonRejected, "page 2", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _, _ := testCollector(t)
			fb := newBroker(t, tt.serve(t))
			r := runAll(t, c, fb.client, []Line{client}, Options{MaxPages: tt.maxPages})[0]
			if r.Reason != tt.reason || r.Samples != nil || r.OK() {
				t.Fatalf("reason %q, %d samples, err %v", r.Reason, len(r.Samples), r.Err)
			}
			if !strings.Contains(r.Err.Error(), tt.want) {
				t.Errorf("error %q lacks %q", r.Err, tt.want)
			}
			if fb.requests() != tt.requests {
				t.Errorf("%d requests, want %d", fb.requests(), tt.requests)
			}
		})
	}
}

func TestSeriesCap(t *testing.T) {
	memory := syntheticReply(t, "memory")
	total := flattenCount(t, "memory", memory)
	tests := []struct {
		name      string
		maxSeries int
		reason    string
	}{
		{"off", 0, ""},
		{"exactly the series", total, ""},
		{"one over", total - 1, ReasonSeriesLimit},
		{"far over", 1, ReasonSeriesLimit},
	}
	for _, tt := range tests {
		c, _, _ := testCollector(t)
		fb := newBroker(t, reply(memory))
		r := runAll(t, c, fb.client, []Line{line(t, "memory")}, Options{MaxSeries: tt.maxSeries})[0]
		if r.Reason != tt.reason || (tt.reason != "" && r.Samples != nil) || (tt.reason == "" && len(r.Samples) != total) {
			t.Errorf("%s: reason %q, %d samples, %v", tt.name, r.Reason, len(r.Samples), r.Err)
		}
	}
}

func TestFailureReasons(t *testing.T) {
	memory := syntheticReply(t, "memory")
	tests := []struct {
		name   string
		serve  func(http.ResponseWriter, string)
		reason string
		want   string
	}{
		{"HTTP 500", status(500, "boom"), ReasonHTTP, "HTTP 500"},
		{"HTTP 401", status(401, ""), ReasonAuth, "HTTP 401"},
		{"HTTP 529", status(529, ""), ReasonNoSession, "HTTP 529"},
		{"malformed XML", reply("<rpc-reply><rpc><show><memory><phys"), ReasonParse, "memory"},
		{"not XML at all", reply("hello"), ReasonParse, "memory"},
		{"another command's reply", reply(syntheticReply(t, "version")), ReasonParse, "memory"},
		{"failed execute-result", reply(failedReply("memory")), ReasonRejected, "not allowed"},
		{"connection cut", func(w http.ResponseWriter, _ string) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
		}, ReasonUnreachable, "unreachable"},
		{"body cut short: a reply it could not read, as today's decode error", func(w http.ResponseWriter, _ string) {
			w.Header().Set("Content-Length", fmt.Sprint(len(memory)))
			_, _ = io.WriteString(w, memory[:len(memory)/2])
		}, ReasonParse, "reading the reply"},
		{"a reply that never arrives, past the client timeout", func(w http.ResponseWriter, _ string) {
			time.Sleep(300 * time.Millisecond)
		}, ReasonTimeout, "deadline"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _, logs := testCollector(t)
			fb := newBroker(t, tt.serve)
			if tt.reason == ReasonTimeout {
				fb.withTimeout(50 * time.Millisecond)
			}
			r := runAll(t, c, fb.client, []Line{line(t, "memory")}, Options{})[0]
			if r.Reason != tt.reason || r.Samples != nil || r.Err == nil || !strings.Contains(r.Err.Error(), tt.want) {
				t.Fatalf("reason %q, %d samples, err %v; want %s %q", r.Reason, len(r.Samples), r.Err, tt.reason, tt.want)
			}
			if !strings.Contains(logs.String(), "reason="+tt.reason) || !strings.Contains(logs.String(), "command=memory") {
				t.Errorf("log lacks the command and reason: %s", logs.String())
			}
			noLeak(t, "error", r.Err.Error())
			noLeak(t, "log", logs.String())
		})
	}
}

func TestUnreachableBrokerSkipsTheRest(t *testing.T) {
	c, _, logs := testCollector(t)
	fb := newBroker(t, func(w http.ResponseWriter, _ string) {
		conn, _, _ := w.(http.Hijacker).Hijack()
		_ = conn.Close()
	})
	lines := make([]Line, 6)
	for i := range lines {
		lines[i] = line(t, "memory")
	}
	got := runAll(t, c, fb.client, lines, Options{})
	for i, r := range got {
		if r.Reason != ReasonUnreachable || r.Samples != nil {
			t.Errorf("line %d: %+v", i, r)
		}
	}
	// Lines 4 to 6 start only when a slot is free, which is after an earlier one failed.
	if n := fb.requests(); n > MaxParallel {
		t.Errorf("%d requests, at most %d may be sent", n, MaxParallel)
	}
	for _, r := range got[MaxParallel:] {
		if !strings.Contains(r.Err.Error(), "not sent") {
			t.Errorf("line %d called the broker: %v", r.Index, r.Err)
		}
	}
	noLeak(t, "log", logs.String())
}

func TestBrokerLevelFailureStopsTheScrape(t *testing.T) {
	tests := []struct {
		name    string
		serve   func(release <-chan struct{}) func(http.ResponseWriter, string)
		timeout time.Duration
		wrap    func(http.RoundTripper) http.RoundTripper
		reason  string
		want    string
	}{
		{"HTTP 401", func(<-chan struct{}) func(http.ResponseWriter, string) { return status(401, "") }, 0, nil,
			ReasonAuth, "HTTP 401"},
		{"HTTP 529", func(<-chan struct{}) func(http.ResponseWriter, string) { return status(529, "") }, 0, nil,
			ReasonNoSession, "HTTP 529"},
		{"401 as brokerauth reports it", func(<-chan struct{}) func(http.ResponseWriter, string) { return status(401, "") },
			0, func(rt http.RoundTripper) http.RoundTripper { return loginRT{next: rt} }, ReasonAuth, "login refused"},
		{"529 as brokerauth reports it", func(<-chan struct{}) func(http.ResponseWriter, string) { return status(529, "") },
			0, func(rt http.RoundTripper) http.RoundTripper { return loginRT{next: rt} }, ReasonNoSession, "login refused"},
		{"HTTP 404", func(<-chan struct{}) func(http.ResponseWriter, string) { return status(404, "no such page") }, 0, nil,
			ReasonHTTP, "HTTP 404"},
		{"HTTP 503", func(<-chan struct{}) func(http.ResponseWriter, string) { return status(503, "") }, 0, nil,
			ReasonHTTP, "HTTP 503"},
		{"no answer: the broker accepts and stays silent", blackHole, 50 * time.Millisecond, nil, ReasonTimeout,
			"deadline"},
		{"connection cut before a response", func(<-chan struct{}) func(http.ResponseWriter, string) {
			return func(w http.ResponseWriter, _ string) {
				conn, _, _ := w.(http.Hijacker).Hijack()
				_ = conn.Close()
			}
		}, 0, nil, ReasonUnreachable, "unreachable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _, logs := testCollector(t)
			release := make(chan struct{})
			// One connection per broker, the default: the commands of the scrape queue for it.
			fb := newBrokerWith(t, semp.BrokerRegistryOptions{ParallelRequests: 1}, tt.serve(release))
			t.Cleanup(func() { close(release) }) // runs before the broker is closed
			fb.withClient(tt.timeout, tt.wrap)
			lines := make([]Line, 5)
			for i := range lines {
				lines[i] = line(t, "memory")
			}
			failed := 0
			for i, r := range runAll(t, c, fb.client, lines, Options{}) {
				if r.Reason != tt.reason || r.Samples != nil || r.Err == nil {
					t.Errorf("line %d: reason %q, err %v; want %s", i, r.Reason, r.Err, tt.reason)
					continue
				}
				var ns *semp.NotSentError
				if errors.As(r.Err, &ns) {
					if !strings.Contains(r.Err.Error(), "not sent") || ns.Cause == nil || !ns.Cause.BrokerLevel() {
						t.Errorf("line %d: %v", i, r.Err)
					}
					continue
				}
				failed++
				if !strings.Contains(r.Err.Error(), tt.want) {
					t.Errorf("line %d: error %q lacks %q", i, r.Err, tt.want)
				}
			}
			if failed != 1 || fb.requests() != 1 {
				t.Errorf("%d commands failed at the broker, %d requests; want exactly 1 and 1", failed, fb.requests())
			}
			log := logs.String()
			if strings.Count(log, `msg="command failed"`) != 1 || strings.Count(log, "commands not sent") != 1 ||
				!strings.Contains(log, "count=4 reason="+tt.reason) {
				t.Errorf("want one failure line and one not-sent line with count=4:\n%s", log)
			}
			noLeak(t, "log", log)
		})
	}

	// The same with several connections: the commands already on the wire finish, the rest are not sent.
	c, _, _ := testCollector(t)
	fb := newBroker(t, status(401, ""))
	lines := make([]Line, 8)
	for i := range lines {
		lines[i] = line(t, "memory")
	}
	for _, r := range runAll(t, c, fb.client, lines, Options{}) {
		if r.Reason != ReasonAuth {
			t.Errorf("line %d: %+v", r.Index, r)
		}
	}
	if n := fb.requests(); n < 1 || n > MaxParallel {
		t.Errorf("%d requests, want 1 to %d", n, MaxParallel)
	}
}

func TestBodyCutShortDoesNotStopTheScrape(t *testing.T) {
	memory := syntheticReply(t, "memory")
	c, _, logs := testCollector(t)
	fb := newBrokerWith(t, semp.BrokerRegistryOptions{ParallelRequests: 1}, func(w http.ResponseWriter, _ string) {
		w.Header().Set("Content-Length", fmt.Sprint(len(memory)))
		_, _ = io.WriteString(w, memory[:len(memory)/2])
	})
	lines := []Line{line(t, "memory"), line(t, "memory"), line(t, "memory")}
	for _, r := range runAll(t, c, fb.client, lines, Options{}) {
		if r.Reason != ReasonParse || errors.As(r.Err, new(*semp.NotSentError)) {
			t.Errorf("line %d: %+v", r.Index, r)
		}
	}
	if fb.requests() != len(lines) || strings.Contains(logs.String(), "commands not sent") {
		t.Errorf("%d requests, want %d; log:\n%s", fb.requests(), len(lines), logs.String())
	}
}

func TestADeliverThatPanicsLeavesTheOthers(t *testing.T) {
	c, _, logs := testCollector(t)
	fb := newBroker(t, reply(syntheticReply(t, "memory")))
	var got []int
	err := c.Run(context.Background(), fb.client, []Line{line(t, "memory"), line(t, "memory"), line(t, "memory")},
		Options{PageSize: testPageSize}, func(r Result) {
			if r.Index == 1 {
				panic("consumer bug")
			}
			got = append(got, r.Index)
		})
	if err != nil || len(got) != 2 {
		t.Errorf("%v, delivered %v", err, got)
	}
	if !strings.Contains(logs.String(), "delivering a result failed") || !strings.Contains(logs.String(), "consumer bug") {
		t.Errorf("log: %s", logs.String())
	}
}

func TestAtMostThreeInFlight(t *testing.T) {
	c, _, _ := testCollector(t)
	memory := syntheticReply(t, "memory")
	gate := make(chan struct{})
	var once sync.Once
	var in atomic.Int64
	fb := newBroker(t, func(w http.ResponseWriter, _ string) {
		if in.Add(1) == MaxParallel {
			once.Do(func() { close(gate) })
		}
		select {
		case <-gate:
		case <-time.After(2 * time.Second):
		}
		time.Sleep(10 * time.Millisecond)
		_, _ = io.WriteString(w, memory)
	})
	lines := make([]Line, 9)
	for i := range lines {
		lines[i] = line(t, "memory")
	}
	for _, r := range runAll(t, c, fb.client, lines, Options{}) {
		if !r.OK() {
			t.Fatalf("%+v", r)
		}
	}
	if got := fb.maxFlt.Load(); got != MaxParallel {
		t.Errorf("%d commands in flight at most, want exactly %d", got, MaxParallel)
	}
}

func TestContextEndsTheScrape(t *testing.T) {
	c, _, _ := testCollector(t)
	release := make(chan struct{})
	var in atomic.Int64
	fb := newBroker(t, func(w http.ResponseWriter, _ string) {
		in.Add(1)
		<-release
	})
	t.Cleanup(func() { close(release) }) // runs before the broker is closed
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for in.Load() < MaxParallel {
			time.Sleep(time.Millisecond)
		}
		cancel()
	}()
	lines := make([]Line, 5)
	for i := range lines {
		lines[i] = line(t, "memory")
	}
	got := runAllCtx(t, ctx, c, fb.client, lines, Options{})
	for i, r := range got {
		if r.Reason != ReasonTimeout || r.Samples != nil {
			t.Errorf("line %d: %+v", i, r)
		}
	}
	if fb.requests() != MaxParallel {
		t.Errorf("%d requests, want %d (the rest never started)", fb.requests(), MaxParallel)
	}
}

func TestContextAlreadyDone(t *testing.T) {
	c, _, _ := testCollector(t)
	fb := newBroker(t, reply(syntheticReply(t, "memory")))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, r := range runAllCtx(t, ctx, c, fb.client, []Line{line(t, "memory"), line(t, "memory")}, Options{}) {
		if r.Reason != ReasonTimeout || !strings.Contains(r.Err.Error(), "not started") {
			t.Errorf("%+v", r)
		}
	}
	if fb.requests() != 0 {
		t.Errorf("%d requests with a done context", fb.requests())
	}
}

func TestDeliveredOneAtATimeAsTheyFinish(t *testing.T) {
	c, _, _ := testCollector(t)
	memory, version := syntheticReply(t, "memory"), syntheticReply(t, "version")
	slow := make(chan struct{})
	fb := newBroker(t, func(w http.ResponseWriter, body string) {
		if strings.Contains(body, "<version/>") {
			<-slow
			_, _ = io.WriteString(w, version)
			return
		}
		_, _ = io.WriteString(w, memory)
	})
	var order []string
	var active atomic.Int64
	done := make(chan error, 1)
	go func() {
		done <- c.Run(context.Background(), fb.client, []Line{line(t, "version"), line(t, "memory")},
			Options{PageSize: testPageSize}, func(r Result) {
				if active.Add(1) != 1 {
					t.Error("deliver called concurrently")
				}
				order = append(order, r.Line.Label)
				if r.Line.Label == "memory" {
					close(slow) // version may finish only after memory was delivered
				}
				active.Add(-1)
			})
	}()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if strings.Join(order, ",") != "memory,version" {
		t.Errorf("delivery order %v", order)
	}
}

func TestOptionsAreValidated(t *testing.T) {
	c, _, _ := testCollector(t)
	fb := newBroker(t, reply(syntheticReply(t, "memory")))
	for _, tt := range []struct {
		opts Options
		want string
	}{
		{Options{}, "page size 0"},
		{Options{PageSize: 100, MaxPages: -1}, "maxPages -1"},
		{Options{PageSize: 100, MaxSeries: -5}, "maxSeries -5"},
	} {
		err := c.Run(context.Background(), fb.client, []Line{line(t, "memory")}, tt.opts, func(Result) {
			t.Error("delivered with invalid options")
		})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%+v: %v", tt.opts, err)
		}
	}
	if fb.requests() != 0 {
		t.Error("sent a request with invalid options")
	}
}

func TestNewNeedsItsDependencies(t *testing.T) {
	c, _, _ := testCollector(t)
	if _, err := New(nil, c.plans, c.metrics); err == nil {
		t.Error("no logger accepted")
	}
	if _, err := New(c.logger, nil, c.metrics); err == nil {
		t.Error("no plan cache accepted")
	}
	if _, err := New(c.logger, c.plans, nil); err == nil {
		t.Error("no metrics accepted")
	}
}

func TestACommandThatPanicsFailsAlone(t *testing.T) {
	c, _, logs := testCollector(t)
	fb := newBroker(t, reply(syntheticReply(t, "memory")))
	got := runAll(t, c, fb.client, []Line{{Label: "broken"}, line(t, "memory")}, Options{})
	if got[0].Reason != ReasonUnclassified || !strings.Contains(got[0].Err.Error(), "internal error") {
		t.Errorf("%+v", got[0])
	}
	if !got[1].OK() {
		t.Errorf("the other command failed: %+v", got[1])
	}
	if !strings.Contains(logs.String(), "command=broken") {
		t.Errorf("log: %s", logs.String())
	}
}

func TestPlanFailureIsUnclassified(t *testing.T) {
	c, _, _ := testCollector(t)
	c.plans = NewPlanCache(emptyCatalog())
	fb := newBroker(t, reply(syntheticReply(t, "memory")))
	r := runAll(t, c, fb.client, []Line{line(t, "memory")}, Options{})[0]
	if r.Reason != ReasonUnclassified || !strings.Contains(r.Err.Error(), "not in the catalog") || fb.requests() != 0 {
		t.Errorf("%+v, %d requests", r, fb.requests())
	}
}

func TestReasonOf(t *testing.T) {
	flat := func(reason string) error { return &reasoned{reason} }
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"every known reason is kept", flat(ReasonSeriesLimit), ReasonSeriesLimit},
		{"wrapped like Fetch wraps it", fmt.Errorf("page 2: %w", flat(ReasonHTTP)), ReasonHTTP},
		{"a reason the contract does not list is not trusted", flat("exploded"), ReasonUnclassified},
		{"an untrusted reason, but a deadline in the chain", fmt.Errorf("%w: %w", flat("exploded"), context.DeadlineExceeded), ReasonTimeout},
		{"deadline", fmt.Errorf("reading: %w", context.DeadlineExceeded), ReasonTimeout},
		{"cancel", context.Canceled, ReasonTimeout},
		{"no reason at all", errors.New("who knows"), ReasonUnclassified},
		{"a reason wins over a deadline", fmt.Errorf("%w: %w", flat(ReasonParse), context.DeadlineExceeded), ReasonParse},
	}
	for _, tt := range tests {
		if got := reasonOf(tt.err); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
	for _, r := range Reasons {
		if reasonOf(flat(r)) != r {
			t.Errorf("reason %q is not kept", r)
		}
	}
}

func TestRejectedErrorText(t *testing.T) {
	e := &RejectedError{Command: "queue", Result: flatten.Result{Code: "fail", Reason: "no", Detail: "parse-error: bad"}}
	for _, want := range []string{"show queue", `"fail"`, `detail "parse-error: bad"`, "access"} {
		if !strings.Contains(e.Error(), want) {
			t.Errorf("%q lacks %q", e, want)
		}
	}
	if e.Reason() != ReasonRejected {
		t.Error("reason")
	}
	e.Result.Detail = ""
	if strings.Contains(e.Error(), "detail") {
		t.Errorf("%q", e)
	}
}

func TestReasonsMatchTheContract(t *testing.T) {
	want := "unreachable timeout auth no_session http rejected parse page_limit series_limit"
	if got := strings.Join(Reasons, " "); got != want {
		t.Errorf("%s", got)
	}
	if showcmd.ReasonPageLimit != ReasonPageLimit {
		t.Error("page_limit")
	}
	if NamesNew.String() != "new" || NamesLegacy.String() != "legacy" {
		t.Error("NameSet strings")
	}
}

type reasoned struct{ reason string }

func (r *reasoned) Error() string  { return "failed: " + r.reason }
func (r *reasoned) Reason() string { return r.reason }

func TestRunLegacyLineWritesLegacySamples(t *testing.T) {
	c, _, _ := testCollector(t)
	memory := syntheticReply(t, "memory")
	fb := newBroker(t, reply(memory))
	l := legacyLine(t, "memory", "Memory")
	got := runAll(t, c, fb.client, []Line{l, legacyLine(t, "queue", ""), line(t, "memory")}, Options{})
	r := got[0]
	if !r.OK() || len(r.Samples) == 0 {
		t.Fatalf("result %+v", r)
	}
	for _, s := range r.Samples {
		if s.Legacy == nil || s.Metric != nil || !strings.HasPrefix(s.Legacy.Name, "solace_system_") {
			t.Fatalf("a sample under a new name on a legacy line: %+v", s)
		}
	}
	// A line with new names gives the catalog's samples; a legacy line that no target fits (queue) gets a new-names
	// plan, so the cache holds: memory legacy, memory new, queue new.
	if s := got[2].Samples; len(s) == 0 || s[0].Metric == nil || s[0].Legacy != nil {
		t.Errorf("new names: %+v", s)
	}
	if n := c.plans.Len(); n != 3 {
		t.Errorf("%d plans, want 3", n)
	}
}
