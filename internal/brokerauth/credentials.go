package brokerauth

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Length caps of the login values, in bytes.
const (
	maxUsernameBytes     = 256
	maxPasswordBytes     = 1024
	maxSessionTokenBytes = 1024
	maxBearerTokenBytes  = 16 << 10 // a JWT with many claims stays well below
	maxIssuerBytes       = 1024
)

// redacted stands in for a secret in every text form.
const redacted = "[redacted]"

// Secret is a password, session token or bearer token. Every text form of it (fmt verbs, slog, encoding) is
// "[redacted]", or empty for the zero Secret, so it cannot reach a log line, a label or an error text by accident.
type Secret struct {
	value string
}

// NewSecret wraps a secret value.
func NewSecret(value string) Secret {
	return Secret{value: value}
}

// IsZero reports whether the secret is empty.
func (s Secret) IsZero() bool {
	return s.value == ""
}

// String returns "[redacted]", or "" for the zero Secret.
func (s Secret) String() string {
	if s.value == "" {
		return ""
	}
	return redacted
}

// GoString returns the same as String, for %#v.
func (s Secret) GoString() string {
	return s.String()
}

// Format writes the same as String for every fmt verb, so no verb prints the value.
func (s Secret) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, s.String())
}

// LogValue returns the same as String for slog.
func (s Secret) LogValue() slog.Value {
	return slog.StringValue(s.String())
}

// MarshalText returns the same as String for encoding/json and other text encoders.
func (s Secret) MarshalText() ([]byte, error) {
	return []byte(s.String()), nil
}

// TokenSource supplies a bearer token that may change over time: a TokenFile or an OAuth2Source. It is set in the
// config only; a scrape request never names a token source.
type TokenSource interface {
	// Token returns the current access token. Its error text holds no secret.
	Token(ctx context.Context) (Secret, error)
}

// Credentials is the login of one broker as supplied: any of a session token, a bearer token (with an optional ID
// token and issuer) and a user name and password. Several are tried in that order, the next one on a 401.
type Credentials struct {
	Username     string
	Password     Secret
	SessionToken Secret      // token of an existing SEMP session, sent as the Session cookie
	BearerToken  Secret      // OAuth access token
	BearerSource TokenSource // instead of BearerToken: a token file or an OAuth2 client (config only)
	IDToken      Secret      // optional OpenID Connect ID token: Bearer <id-token>/<access-token>
	Issuer       string      // optional token issuer: Bearer ~base64(issuer)~<token>
}

func (c Credentials) hasBearer() bool {
	return !c.BearerToken.IsZero() || c.BearerSource != nil
}

// String lists what was supplied, with every secret redacted.
func (c Credentials) String() string {
	var parts []string
	if c.Username != "" {
		parts = append(parts, "user name "+strconv.Quote(c.Username))
	}
	for _, s := range []struct {
		name  string
		given bool
	}{
		{"password", !c.Password.IsZero()},
		{"session token", !c.SessionToken.IsZero()},
		{"bearer token", !c.BearerToken.IsZero()},
		{"bearer token source", c.BearerSource != nil},
		{"ID token", !c.IDToken.IsZero()},
	} {
		if s.given {
			parts = append(parts, s.name+" "+redacted)
		}
	}
	if c.Issuer != "" {
		parts = append(parts, "issuer "+strconv.Quote(c.Issuer))
	}
	if len(parts) == 0 {
		return "no login"
	}
	return strings.Join(parts, ", ")
}

// GoString returns the same as String, for %#v.
func (c Credentials) GoString() string {
	return "brokerauth.Credentials{" + c.String() + "}"
}

// LogValue returns the same as String for slog.
func (c Credentials) LogValue() slog.Value {
	return slog.StringValue(c.String())
}

// validate checks every supplied value against the grammar of where it goes, before any broker call.
func (c Credentials) validate() error {
	switch {
	case c.Username == "" && c.SessionToken.IsZero() && !c.hasBearer():
		return invalid("credentials", "none given; supply a user name and password, a session token or a bearer token")
	case c.Username == "" && !c.Password.IsZero():
		return invalid("user name", "missing; a password was given without one")
	case !c.BearerToken.IsZero() && c.BearerSource != nil:
		return invalid("bearer token", "given twice; supply either a token or a token source")
	case !c.hasBearer() && !c.IDToken.IsZero():
		return invalid("ID token", "given without a bearer token")
	case !c.hasBearer() && c.Issuer != "":
		return invalid("issuer", "given without a bearer token")
	}
	if c.Username != "" {
		if p := textProblem(c.Username, maxUsernameBytes); p != "" {
			return invalid("user name", p)
		}
		if strings.Contains(c.Username, ":") {
			return invalid("user name", "holds a ':', which Basic authentication cannot carry")
		}
	}
	if len(c.Password.value) > maxPasswordBytes {
		return invalid("password", fmt.Sprintf("longer than %d bytes", maxPasswordBytes))
	}
	if !c.SessionToken.IsZero() && !validCookieValue(c.SessionToken.value) {
		return invalid("session token", cookieProblem())
	}
	if !c.BearerToken.IsZero() && !validBearerToken(c.BearerToken.value) {
		return invalid("bearer token", bearerProblem())
	}
	if !c.IDToken.IsZero() && (!validBearerToken(c.IDToken.value) || strings.Contains(c.IDToken.value, "/")) {
		return invalid("ID token", bearerProblem()+", without '/'")
	}
	if c.Issuer != "" {
		if p := textProblem(c.Issuer, maxIssuerBytes); p != "" {
			return invalid("issuer", p)
		}
	}
	return nil
}

// validCookieValue reports whether v is 1 to maxSessionTokenBytes RFC 6265 cookie-octets: printable ASCII without
// space, '"', ',', ';' and '\'.
func validCookieValue(v string) bool {
	if v == "" || len(v) > maxSessionTokenBytes {
		return false
	}
	for i := range len(v) {
		if b := v[i]; b < 0x21 || b > 0x7e || b == '"' || b == ',' || b == ';' || b == '\\' {
			return false
		}
	}
	return true
}

func cookieProblem() string {
	return fmt.Sprintf("must be 1 to %d characters of the RFC 6265 cookie-value set: printable ASCII without "+
		"space, '\"', ',', ';' and '\\'", maxSessionTokenBytes)
}

// validBearerToken reports whether v is an RFC 6750 b64token of at most maxBearerTokenBytes:
// 1*( ALPHA / DIGIT / "-" / "." / "_" / "~" / "+" / "/" ) *"=".
func validBearerToken(v string) bool {
	body := strings.TrimRight(v, "=")
	if body == "" || len(v) > maxBearerTokenBytes {
		return false
	}
	for i := range len(body) {
		switch b := body[i]; {
		case 'a' <= b && b <= 'z', 'A' <= b && b <= 'Z', '0' <= b && b <= '9':
		case b == '-', b == '.', b == '_', b == '~', b == '+', b == '/':
		default:
			return false
		}
	}
	return true
}

func bearerProblem() string {
	return fmt.Sprintf("must be 1 to %d characters of the RFC 6750 token set: letters, digits, '-', '.', '_', "+
		"'~', '+', '/' and trailing '='", maxBearerTokenBytes)
}

// textProblem describes what is wrong with a user name or issuer, or returns "".
func textProblem(v string, maxBytes int) string {
	switch {
	case len(v) > maxBytes:
		return fmt.Sprintf("longer than %d bytes", maxBytes)
	case !utf8.ValidString(v):
		return "not valid UTF-8"
	case strings.ContainsFunc(v, unicode.IsControl):
		return "holds a control character"
	}
	return ""
}
