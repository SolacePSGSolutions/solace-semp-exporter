package brokerauth

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestValidateRefuses(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	for _, tc := range []struct {
		name  string
		creds Credentials
		field string
		value string // must not appear in the error text
	}{
		{"nothing", Credentials{}, "credentials", ""},
		{"password without user", Credentials{Password: NewSecret(testPassword), SessionToken: NewSecret("t")},
			"user name", testPassword},
		{"two bearer tokens", Credentials{BearerToken: NewSecret(testBearer), BearerSource: fixedSource("x")},
			"bearer token", testBearer},
		{"ID token alone", Credentials{Username: testUser, IDToken: NewSecret(testIDToken)}, "ID token",
			testIDToken},
		{"issuer alone", Credentials{Username: testUser, Issuer: testIssuer}, "issuer", testIssuer},
		{"user with control char", Credentials{Username: "mon\nitor"}, "user name", "mon\nitor"},
		{"user with colon", Credentials{Username: "mon:itor"}, "user name", "mon:itor"},
		{"user not UTF-8", Credentials{Username: "mon\xffitor"}, "user name", "mon\xffitor"},
		{"user too long", Credentials{Username: long(maxUsernameBytes + 1)}, "user name", long(maxUsernameBytes + 1)},
		{"password too long", Credentials{Username: testUser, Password: NewSecret(long(maxPasswordBytes + 1))},
			"password", long(maxPasswordBytes + 1)},
		{"session token with semicolon", Credentials{SessionToken: NewSecret("Secret;Path=/")}, "session token",
			"Secret;Path=/"},
		{"session token with space", Credentials{SessionToken: NewSecret("Secret Token")}, "session token",
			"Secret Token"},
		{"session token with CRLF", Credentials{SessionToken: NewSecret("Secret\r\nX-Evil: 1")}, "session token",
			"Secret\r\nX-Evil: 1"},
		{"session token with quote", Credentials{SessionToken: NewSecret(`Secret"`)}, "session token", `Secret"`},
		{"session token not ASCII", Credentials{SessionToken: NewSecret("Secr\u00e9t")}, "session token",
			"Secr\u00e9t"},
		{"session token too long", Credentials{SessionToken: NewSecret(long(maxSessionTokenBytes + 1))},
			"session token", long(maxSessionTokenBytes + 1)},
		{"bearer with space", Credentials{BearerToken: NewSecret("Secret Token")}, "bearer token", "Secret Token"},
		{"bearer with CRLF", Credentials{BearerToken: NewSecret("Secret\r\nX: 1")}, "bearer token", "Secret\r\nX: 1"},
		{"bearer only padding", Credentials{BearerToken: NewSecret("==")}, "bearer token", ""},
		{"bearer padding inside", Credentials{BearerToken: NewSecret("Sec=ret")}, "bearer token", "Sec=ret"},
		{"bearer too long", Credentials{BearerToken: NewSecret(long(maxBearerTokenBytes + 1))}, "bearer token",
			long(maxBearerTokenBytes + 1)},
		{"ID token with slash", Credentials{BearerToken: NewSecret(testBearer), IDToken: NewSecret("Id/Secret")},
			"ID token", "Id/Secret"},
		{"ID token with comma", Credentials{BearerToken: NewSecret(testBearer), IDToken: NewSecret("Id,Secret")},
			"ID token", "Id,Secret"},
		{"issuer with control char", Credentials{BearerToken: NewSecret(testBearer), Issuer: "https://idp\x00"},
			"issuer", "https://idp\x00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newFakeBroker(t)
			s, _, _ := newTestStore(t, Options{})
			_, err := s.Wrap(b.srv.Client().Transport, Login{Broker: b.URL(), Credentials: tc.creds})
			var fe *FieldError
			if !errors.Is(err, ErrInvalid) || !errors.As(err, &fe) || fe.Field != tc.field {
				t.Fatalf("error = %v, want a FieldError for %q", err, tc.field)
			}
			if tc.value != "" && strings.Contains(err.Error(), tc.value) {
				t.Errorf("error %q holds the value", err)
			}
			if len(b.seen()) != 0 {
				t.Error("the broker was called")
			}
		})
	}
}

func TestValidateAccepts(t *testing.T) {
	for _, c := range []Credentials{
		{Username: testUser},
		{Username: "ad\u00efmin", Password: NewSecret("any \x00 bytes: ;,\"")},
		{SessionToken: NewSecret("!#$%&'()*+-./09:<=>?@AZ[]^_`az{|}~")},
		{SessionToken: NewSecret(strings.Repeat("a", maxSessionTokenBytes))},
		{BearerToken: NewSecret("abcXYZ019-._~+/==")},
		{BearerToken: NewSecret(strings.Repeat("a", maxBearerTokenBytes))},
		{BearerSource: fixedSource(testBearer), IDToken: NewSecret("eyJh.eyJz.sig"), Issuer: "https://idp/\u00e9"},
	} {
		if err := c.validate(); err != nil {
			t.Errorf("%v: %v", c, err)
		}
	}
}

func TestSecretRedaction(t *testing.T) {
	s := NewSecret(testPassword)
	c := Credentials{Username: testUser, Password: s, SessionToken: NewSecret(testSessionToken),
		BearerToken: NewSecret(testBearer), IDToken: NewSecret(testIDToken), Issuer: testIssuer}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%T %v", "%10.3s"} {
		assertNoSecret(t, "fmt "+verb+" of a Secret", fmt.Sprintf(verb, s))
		assertNoSecret(t, "fmt "+verb+" of Credentials", fmt.Sprintf(verb, c))
		assertNoSecret(t, "fmt "+verb+" of a Login", fmt.Sprintf(verb, Login{Broker: "https://b", Credentials: c}))
	}
	var buf bytes.Buffer
	for _, h := range []slog.Handler{slog.NewTextHandler(&buf, nil), slog.NewJSONHandler(&buf, nil)} {
		slog.New(h).Info("login", "credentials", c, "password", s, "login", Login{Credentials: c})
	}
	assertNoSecret(t, "slog output", buf.String())
	data, err := json.Marshal(Login{Credentials: c})
	if err != nil {
		t.Fatal(err)
	}
	assertNoSecret(t, "JSON", string(data))
	if s.String() != redacted || s.GoString() != redacted || (Secret{}).String() != "" || !(Secret{}).IsZero() {
		t.Errorf("String %q, GoString %q, zero %q", s.String(), s.GoString(), Secret{}.String())
	}
}

func TestCredentialsString(t *testing.T) {
	for _, tc := range []struct {
		creds Credentials
		want  string
	}{
		{Credentials{}, "no login"},
		{Credentials{Username: testUser, Password: NewSecret(testPassword)},
			`user name "monitor", password [redacted]`},
		{Credentials{SessionToken: NewSecret("x"), BearerSource: fixedSource("y"), IDToken: NewSecret("z"),
			Issuer: "iss"}, `session token [redacted], bearer token source [redacted], ID token [redacted], issuer "iss"`},
		{Credentials{BearerToken: NewSecret("y")}, "bearer token [redacted]"},
	} {
		if got := tc.creds.String(); got != tc.want {
			t.Errorf("String() = %q, want %q", got, tc.want)
		}
		if got := tc.creds.GoString(); got != "brokerauth.Credentials{"+tc.want+"}" {
			t.Errorf("GoString() = %q", got)
		}
		if got := tc.creds.LogValue().String(); got != tc.want {
			t.Errorf("LogValue() = %q", got)
		}
	}
}

func TestErrorTexts(t *testing.T) {
	cause := errors.New("cause")
	e := &Error{Broker: "https://b:943", Status: 401, Msg: "failed", Err: cause, reason: ReasonAuth}
	if e.Error() != "broker https://b:943: failed: cause" || e.Reason() != ReasonAuth || !errors.Is(e, cause) ||
		e.StatusCode() != 401 {
		t.Errorf("Error %q, reason %q, status %d", e.Error(), e.Reason(), e.StatusCode())
	}
	fe := &FieldError{Field: "bearer token file", Problem: "cannot be used", Err: cause}
	if fe.Error() != "broker login: bearer token file: cannot be used: cause" || !errors.Is(fe, cause) ||
		!errors.Is(fe, ErrInvalid) {
		t.Errorf("FieldError %q", fe.Error())
	}
	if errors.Is(fe, errors.New("other")) {
		t.Error("FieldError matches any error")
	}
}
