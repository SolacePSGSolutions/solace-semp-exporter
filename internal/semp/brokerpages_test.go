package semp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"solace_semp_exporter/internal/showcmd"
)

func TestFetchPaging(t *testing.T) {
	req, first := testShowRequest(t)
	tests := []struct {
		name     string
		maxPages int
		cookies  []int // cursor of the cookie each reply carries; the reply after the last one has none
		requests int   // requests the broker must see
		reason   string
		want     string
	}{
		{"one page", 0, nil, 1, "", ""},
		{"three pages", 0, []int{1, 2}, 3, "", ""},
		{"no cap, 50 pages", 0, seqTo(49), 50, "", ""},
		{"cap not reached", 3, []int{1, 2}, 3, "", ""},
		{"cap reached", 3, []int{1, 2, 3}, 3, showcmd.ReasonPageLimit, "more than 3 pages"},
		{"same cookie again", 0, []int{1, 1, 1}, 2, showcmd.ReasonPageLimit, "repeated a more-cookie"},
		{"A-B-A cycle", 0, []int{1, 2, 1, 2}, 3, showcmd.ReasonPageLimit, "repeated a more-cookie"},
	}
	for _, tt := range tests {
		var n atomic.Int64
		cl, cc := testBroker(t, BrokerRegistryOptions{}, func(w http.ResponseWriter, r *http.Request) {
			i := int(n.Add(1)) - 1
			cookie := ""
			if i < len(tt.cookies) {
				cookie = testCookie(first, tt.cookies[i])
			}
			_, _ = io.WriteString(w, pageReply(cookie))
		})
		pages := 0
		err := cl.Fetch(context.Background(), req, PageOptions{PageSize: testPageSize, MaxPages: tt.maxPages},
			func(body io.Reader) (string, error) {
				pages++
				return readPage(body)
			})
		if tt.reason == "" {
			if err != nil || pages != tt.requests {
				t.Errorf("%s: %d pages, %v", tt.name, pages, err)
			}
		} else {
			var limit *showcmd.PageLimitError
			if !errors.As(err, &limit) || limit.Reason() != tt.reason || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("%s: %v; want %s %q", tt.name, err, tt.reason, tt.want)
			}
		}
		if int(n.Load()) != tt.requests {
			t.Errorf("%s: broker saw %d requests, want %d", tt.name, n.Load(), tt.requests)
		}
		if cc.opened.Load() != cc.closed.Load() || int(cc.opened.Load()) != tt.requests {
			t.Errorf("%s: %d bodies opened, %d closed", tt.name, cc.opened.Load(), cc.closed.Load())
		}
	}
}

func seqTo(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

func TestFetchSendsTheCookieAsNextRequest(t *testing.T) {
	req, first := testShowRequest(t)
	var bodies []string
	cl, _ := testBroker(t, BrokerRegistryOptions{}, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		cookie := ""
		if len(bodies) == 1 {
			cookie = testCookie(first, 7)
		}
		_, _ = io.WriteString(w, pageReply(cookie))
	})
	if err := cl.Fetch(context.Background(), req, PageOptions{PageSize: testPageSize}, readPage); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 2 || bodies[0] != first || !strings.Contains(bodies[1], "<fc-client-name>c7</fc-client-name>") {
		t.Errorf("requests: %q", bodies)
	}
}

func TestFetchErrors(t *testing.T) {
	req, first := testShowRequest(t)
	okReply := func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, pageReply("")) }
	cl, _ := testBroker(t, BrokerRegistryOptions{}, okReply)
	if err := cl.Fetch(context.Background(), req, PageOptions{PageSize: testPageSize, MaxPages: -1}, readPage); err == nil {
		t.Error("a negative page cap was accepted")
	}
	if err := cl.Fetch(context.Background(), req, PageOptions{PageSize: -5}, readPage); err == nil {
		t.Error("a negative page size was accepted")
	}

	// A refused more-cookie ends paging with its own error.
	refusing, _ := testBroker(t, BrokerRegistryOptions{}, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, pageReply("<rpc><show><other/></show></rpc>"))
	})
	if err := refusing.Fetch(context.Background(), req, PageOptions{PageSize: testPageSize}, readPage); err == nil ||
		!strings.Contains(err.Error(), "refused more-cookie") {
		t.Errorf("refused cookie: %v", err)
	}

	// HTTP failures on the second page keep their reason; the first page was handled.
	var n atomic.Int64
	failing, _ := testBroker(t, BrokerRegistryOptions{}, func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 2 {
			w.WriteHeader(529)
			return
		}
		_, _ = io.WriteString(w, pageReply(testCookie(first, 1)))
	})
	pages := 0
	err := failing.Fetch(context.Background(), req, PageOptions{PageSize: testPageSize}, func(b io.Reader) (string, error) {
		pages++
		return readPage(b)
	})
	wantReason(t, err, ReasonNoSession, "page 2")
	if pages != 1 {
		t.Errorf("%d pages handled before the failure, want 1", pages)
	}

	// Handler errors pass through with their reason and cause.
	cause := &reasonErr{"parse"}
	for _, tt := range []struct {
		name   string
		err    error
		reason string
	}{
		{"handler reason kept", fmt.Errorf("flatten: %w", cause), "parse"},
		{"handler deadline", fmt.Errorf("read: %w", context.DeadlineExceeded), ReasonTimeout},
		{"handler cancel", context.Canceled, ReasonTimeout},
	} {
		err := cl.Fetch(context.Background(), req, PageOptions{PageSize: testPageSize}, func(io.Reader) (string, error) { return "", tt.err })
		wantReason(t, err, tt.reason)
		if tt.reason == "parse" && !errors.Is(err, cause) {
			t.Errorf("%s: cause lost: %v", tt.name, err)
		}
	}
	plain := errors.New("plain handler failure")
	if err := cl.Fetch(context.Background(), req, PageOptions{PageSize: testPageSize}, func(io.Reader) (string, error) { return "", plain }); !errors.Is(err, plain) {
		t.Errorf("handler error replaced: %v", err)
	}
}

func TestFetchTimeouts(t *testing.T) {
	req, _ := testShowRequest(t)
	release := make(chan struct{})
	cl, cc := testBroker(t, BrokerRegistryOptions{RequestTimeout: 100 * time.Millisecond}, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Mode") == "stall" {
			w.(http.Flusher).Flush()
			_, _ = io.WriteString(w, "<rpc-reply>")
			w.(http.Flusher).Flush()
			<-release
			return
		}
		_, _ = io.WriteString(w, pageReply(""))
	})
	t.Cleanup(func() { close(release) }) // runs before the server closes, which waits for its handlers

	// A handler slower than the per-request timeout: the next read of the body reports the timeout.
	err := cl.Fetch(context.Background(), req, PageOptions{PageSize: testPageSize}, func(body io.Reader) (string, error) {
		time.Sleep(150 * time.Millisecond)
		return readPage(body)
	})
	wantReason(t, err, ReasonTimeout, "reading the reply")

	// The scrape context cancelled while the body is being read.
	cl.client.Transport = &headerRT{next: cl.client.Transport, key: "X-Mode", value: "stall"}
	ctx, cancel := context.WithCancel(context.Background())
	err = cl.Fetch(ctx, req, PageOptions{PageSize: testPageSize}, func(body io.Reader) (string, error) {
		buf := make([]byte, 5)
		if _, err := io.ReadFull(body, buf); err != nil {
			t.Errorf("first read: %v", err)
		}
		cancel()
		return readPage(body)
	})
	wantReason(t, err, ReasonTimeout)
	if cc.opened.Load() != cc.closed.Load() {
		t.Errorf("%d bodies opened, %d closed", cc.opened.Load(), cc.closed.Load())
	}
}
