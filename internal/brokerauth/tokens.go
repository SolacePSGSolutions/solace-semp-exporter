package brokerauth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

// oauth2MaxRefreshMargin is the longest time before its expiry that an OAuth2 access token is fetched again; a token
// that lives less than twice as long is fetched again halfway through its life (oauth2RefreshFraction), so a token
// of 5 minutes or less is not fetched for every request.
const (
	oauth2MaxRefreshMargin = 5 * time.Minute
	oauth2RefreshFraction  = 2 // the margin is at most lifetime / oauth2RefreshFraction
)

// maxTokenFileBytes caps a token file: one bearer token and surrounding white space.
const maxTokenFileBytes = maxBearerTokenBytes + 256

// maxErrorCodeBytes caps the token endpoint's error code quoted in an error.
const maxErrorCodeBytes = 64

// TokenFile is a bearer token read from a file. The file is read again when it changes (another file, modification
// time or size), so a token renewed on disk is picked up without a restart. It is safe for concurrent use.
type TokenFile struct {
	path string

	mu    sync.Mutex
	info  os.FileInfo // of the file the token was read from
	token string
}

// NewTokenFile reads the token in path. The file holds one RFC 6750 bearer token; surrounding white space is
// ignored. A file that cannot be read or holds no valid token is a *FieldError.
func NewTokenFile(path string) (*TokenFile, error) {
	f := &TokenFile{path: path}
	if _, err := f.Token(context.Background()); err != nil {
		return nil, &FieldError{Field: "bearer token file", Problem: "cannot be used", Err: err}
	}
	return f, nil
}

// Token returns the token in the file, reading it again if the file changed.
func (f *TokenFile) Token(context.Context) (Secret, error) {
	info, err := os.Stat(f.path)
	if err != nil {
		return Secret{}, fmt.Errorf("bearer token file: %w", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.info != nil && os.SameFile(f.info, info) && info.ModTime().Equal(f.info.ModTime()) &&
		info.Size() == f.info.Size() {
		return Secret{f.token}, nil
	}
	file, err := os.Open(f.path)
	if err != nil {
		return Secret{}, fmt.Errorf("bearer token file: %w", err)
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxTokenFileBytes+1))
	if err != nil {
		return Secret{}, fmt.Errorf("bearer token file %s: %w", f.path, err)
	}
	token := strings.TrimSpace(string(data))
	if len(data) > maxTokenFileBytes || !validBearerToken(token) {
		return Secret{}, fmt.Errorf("bearer token file %s: %s", f.path, bearerProblem())
	}
	f.info, f.token = info, token
	return Secret{token}, nil
}

// OAuth2Config is an OAuth2 client credentials grant; it comes from the config only, since the client secret lives
// there.
type OAuth2Config struct {
	ClientID     string
	ClientSecret Secret
	TokenURL     string
	Scopes       []string
	Client       *http.Client     // for the token endpoint; nil: http.DefaultClient
	Now          func() time.Time // clock; nil: time.Now
}

// OAuth2Source fetches an access token with the client credentials grant and keeps it until shortly before it
// expires (a token without an expiry until the broker refuses it). One source serves every scrape of a broker; it
// is safe for concurrent use, and one fetch serves the requests waiting for it.
type OAuth2Source struct {
	cfg    clientcredentials.Config
	client *http.Client
	now    func() time.Time

	mu        sync.Mutex
	token     string
	refreshAt time.Time // when to fetch again; zero: never, a token without an expiry
}

// NewOAuth2Source checks cfg and returns a source; it fetches nothing yet. A refused value is a *FieldError.
func NewOAuth2Source(cfg OAuth2Config) (*OAuth2Source, error) {
	if cfg.ClientID == "" {
		return nil, invalid("oauth2 client id", "missing")
	}
	if p := textProblem(cfg.ClientID, maxUsernameBytes); p != "" {
		return nil, invalid("oauth2 client id", p)
	}
	if u, err := url.Parse(cfg.TokenURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("oauth2 token URL", "must be an http or https URL with a host")
	}
	o := &OAuth2Source{
		cfg: clientcredentials.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret.value,
			TokenURL:     cfg.TokenURL,
			Scopes:       cfg.Scopes,
		},
		client: cfg.Client,
		now:    cfg.Now,
	}
	if o.now == nil {
		o.now = time.Now
	}
	return o, nil
}

// Token returns the cached access token, or fetches a new one when there is none or it expires within
// its refresh margin: the shorter of oauth2MaxRefreshMargin and half the token's lifetime.
func (o *OAuth2Source) Token(ctx context.Context) (Secret, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.token != "" && (o.refreshAt.IsZero() || o.now().Before(o.refreshAt)) {
		return Secret{o.token}, nil
	}
	if o.client != nil {
		ctx = context.WithValue(ctx, oauth2.HTTPClient, o.client)
	}
	tok, err := o.cfg.Token(ctx)
	if err != nil {
		return Secret{}, oauth2Error(err)
	}
	if !validBearerToken(tok.AccessToken) {
		return Secret{}, errors.New("oauth2 token endpoint returned an access token that is not an RFC 6750 " +
			"bearer token")
	}
	o.token, o.refreshAt = tok.AccessToken, time.Time{}
	if !tok.Expiry.IsZero() { // the library sets it on the real clock; keep it on the injected one
		lifetime := time.Until(tok.Expiry)
		margin := max(min(oauth2MaxRefreshMargin, lifetime/oauth2RefreshFraction), 0)
		o.refreshAt = o.now().Add(lifetime - margin)
	}
	return Secret{o.token}, nil
}

// invalidate drops token if it is still the cached one, so the next request fetches a new one.
func (o *OAuth2Source) invalidate(token string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.token == token {
		o.token = ""
	}
}

// oauth2Error describes a failed token request without the reply body, which may echo request values.
func oauth2Error(err error) error {
	var re *oauth2.RetrieveError
	if !errors.As(err, &re) {
		return fmt.Errorf("oauth2 token request failed: %w", err)
	}
	status := 0
	if re.Response != nil {
		status = re.Response.StatusCode
	}
	msg := fmt.Sprintf("oauth2 token endpoint answered HTTP %d", status)
	if code := re.ErrorCode; code != "" {
		if len(code) > maxErrorCodeBytes {
			code = code[:maxErrorCodeBytes]
		}
		msg += " with error " + strconv.Quote(code)
	}
	return errors.New(msg + "; check the client id, client secret and scopes")
}
