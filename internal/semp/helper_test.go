package semp

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/showcmd"
)

func equalUnordered(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	aMap := make(map[string]int)
	bMap := make(map[string]int)

	for _, v := range a {
		aMap[v]++
	}
	for _, v := range b {
		bMap[v]++
	}

	for k, v := range aMap {
		if bMap[k] != v {
			return false
		}
	}

	return true
}

func TestMapItems(t *testing.T) {
	t.Parallel()

	translateMap := map[string]string{
		"metric1": "field1",
		"metric2": "field2",
	}

	tests := []struct {
		name    string
		items   []string
		want    []string
		wantErr string
	}{
		{
			name:    "Valid items - translate keys",
			items:   []string{"metric1", "metric2"},
			want:    []string{"field1", "field2"},
			wantErr: "",
		},
		{
			name:    "Valid items - raw fields",
			items:   []string{"field1"},
			want:    []string{"field1"},
			wantErr: "",
		},
		{
			name:    "Mixed valid keys and fields",
			items:   []string{"metric1", "field2"},
			want:    []string{"field1", "field2"},
			wantErr: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result, err := mapItems(tt.items, translateMap)

			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("expected an error but got nil")
				}
				if err.Error() != tt.wantErr {
					t.Errorf("unexpected error: got %v, want %v", err.Error(), tt.wantErr)
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if !equalUnordered(tt.want, result) {
					t.Errorf("unexpected result: got %v, want %v", result, tt.want)
				}
			}
		})
	}
}

func TestQueryEscape(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "Empty string",
			input: "",
			want:  "",
		},
		{
			name:  "Already encoded string",
			input: "field%201",
			want:  "field%201",
		},
		{
			name:  "String with spaces",
			input: "field 1",
			want:  "field+1",
		},
		{
			name:  "String with special characters",
			input: "field@#&",
			want:  url.QueryEscape("field@#&"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := queryEscape(tt.input)
			if result != tt.want {
				t.Errorf("unwant result: got %v, want %v", result, tt.want)
			}
		})
	}
}

func TestMapItemsErrorListsValidItemsInStableOrder(t *testing.T) {
	t.Parallel()
	translateMap := map[string]string{"metric_b": "fieldB", "metric_a": "fieldA", "metric_c": "fieldC"}
	want := `item "nope" is not valid. Please choose from: fieldA,fieldB,fieldC,metric_a,metric_b,metric_c`

	for i := 0; i < 20; i++ { // map iteration order differs between runs
		_, err := mapItems([]string{"nope"}, translateMap)
		if err == nil || err.Error() != want {
			t.Fatalf("err = %v, want %q", err, want)
		}
	}
}

// --- broker transport test helpers ---

// testShowRequest resolves client:stats against the real catalog and returns it with its first RPC.
func testShowRequest(t *testing.T) (*showcmd.Request, string) {
	t.Helper()
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	e, err := showcmd.NewEngine(cat, nil)
	if err != nil {
		t.Fatal(err)
	}
	req, err := e.ResolveString("client:stats", catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	rpc, err := req.RPC(testPageSize)
	if err != nil {
		t.Fatal(err)
	}
	return req, string(rpc)
}

const testPageSize = 100

// testCookie is the more-cookie of page n: the first RPC with a cursor that differs per n.
func testCookie(firstRPC string, n int) string {
	cursor := fmt.Sprintf("<following-client/><fc-vr-index>primary</fc-vr-index><fc-client-name>c%d</fc-client-name>"+
		"<fc-vpn-id>1</fc-vpn-id>", n)
	return strings.Replace(firstRPC, "<count/>", cursor+"<count/>", 1)
}

// pageReply is a reply page that carries cookie ("" for the last page).
func pageReply(cookie string) string {
	if cookie == "" {
		return "<rpc-reply><execute-result code=\"ok\"/></rpc-reply>"
	}
	return "<rpc-reply><more-cookie>" + cookie + "</more-cookie><execute-result code=\"ok\"/></rpc-reply>"
}

// cookieOfReply returns the text of more-cookie in a reply page, or "".
func cookieOfReply(reply string) string {
	const open, closing = "<more-cookie>", "</more-cookie>"
	i := strings.Index(reply, open)
	if i < 0 {
		return ""
	}
	return reply[i+len(open) : strings.Index(reply, closing)]
}

// readPage is a PageHandler that reads the whole body and returns its more-cookie.
func readPage(body io.Reader) (string, error) {
	b, err := io.ReadAll(body)
	if err != nil {
		return "", err
	}
	return cookieOfReply(string(b)), nil
}

// closeCounter wraps a RoundTripper and counts the reply bodies it opened and the ones that were closed.
type closeCounter struct {
	next           http.RoundTripper
	header         string // an Authorization value to add, as brokerauth would
	opened, closed atomic.Int64
}

func (c *closeCounter) RoundTrip(req *http.Request) (*http.Response, error) {
	if c.header != "" {
		req.Header.Set("Authorization", c.header)
	}
	resp, err := c.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	c.opened.Add(1)
	resp.Body = &countedBody{ReadCloser: resp.Body, c: c}
	return resp, nil
}

type countedBody struct {
	io.ReadCloser
	c    *closeCounter
	once sync.Once
}

func (b *countedBody) Close() error {
	b.once.Do(func() { b.c.closed.Add(1) })
	return b.ReadCloser.Close()
}

// failingRT is a RoundTripper that always fails with err.
type failingRT struct{ err error }

func (f failingRT) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }

// reasonErr is an error with a Reason(), like the ones brokerauth returns.
type reasonErr struct{ reason string }

func (e *reasonErr) Error() string  { return "login refused" }
func (e *reasonErr) Reason() string { return e.reason }

// testBroker starts a fake broker and returns a client for it whose bodies are counted.
func testBroker(t *testing.T, opts BrokerRegistryOptions, h http.HandlerFunc) (*BrokerClient, *closeCounter) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	reg := NewBrokerRegistry(opts)
	t.Cleanup(reg.Close)
	cc := &closeCounter{}
	cl := mustClient(t, reg, srv.URL, ClientOptions{Wrap: func(b *Broker) (http.RoundTripper, error) {
		cc.next = b.Base()
		return cc, nil
	}})
	return cl, cc
}

// mustClient returns a client of reg for rawURL and closes it when the test ends.
func mustClient(t *testing.T, reg *BrokerRegistry, rawURL string, opts ClientOptions) *BrokerClient {
	t.Helper()
	cl, err := reg.Client(rawURL, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cl.Close)
	return cl
}

// wrapWith is a ClientOptions.Wrap that puts rt over nothing: rt answers every request itself.
func wrapWith(rt http.RoundTripper) func(*Broker) (http.RoundTripper, error) {
	return func(*Broker) (http.RoundTripper, error) { return rt, nil }
}

// brokerError returns err as a *BrokerError and fails the test when it is not one.
func brokerError(t *testing.T, err error) *BrokerError {
	t.Helper()
	var be *BrokerError
	if !errors.As(err, &be) {
		t.Fatalf("error %v is not a *BrokerError", err)
	}
	return be
}

// wantReason fails unless err carries the given reason, and its text holds every want and no leaked secret.
func wantReason(t *testing.T, err error, reason string, want ...string) {
	t.Helper()
	var r interface{ Reason() string }
	if err == nil || !errors.As(err, &r) || r.Reason() != reason {
		t.Fatalf("error %v: want reason %q", err, reason)
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q lacks %q", err, w)
		}
	}
	for _, leak := range []string{testSecret, "Authorization", "Basic "} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("error %q leaks %q", err, leak)
		}
	}
}

const testSecret = "s3cretPassw0rd"
