// Package brokerauth logs the exporter in to a broker's SEMP v1 interface and keeps that cheap for the broker. It
// wraps the http.RoundTripper of the SEMP transport: every request to the broker leaves with exactly one login, a
// Session cookie or an Authorization header, and a reply that fails the login comes back as an error that carries a
// status reason.
//
// # Login types
//
// A login comes from the scrape request in the dynamic flow (URL parameter or x-solace-broker-* header) or from the
// config in the static flow, never from both. Credentials holds what was supplied:
//
//	basic    Username, Password               the session cookie of the login, kept in the Store
//	session  SessionToken                     sent as Cookie: Session=<token>, without Authorization
//	bearer   BearerToken, IDToken, Issuer     Authorization: Bearer [~base64(issuer)~][<id-token>/]<access-token>
//	oauth2   BearerSource = *OAuth2Source     client credentials grant; kept until its refresh margin before expiry
//	         BearerSource = *TokenFile        a token file, read again when it changes
//
// The refresh margin of an OAuth2 token is the shorter of 5 minutes and half its lifetime (expiry minus fetch time):
// a 1 hour token is fetched again 5 minutes before it expires, a 300 second token after 150 seconds, so a short-lived
// token is reused for half its life instead of being fetched for every request. A token without an expiry is kept
// until the broker refuses it.
//
// Token sources (oauth2 and token files) come from the config only: a scrape request must never name a file or carry
// a client secret. When several logins are supplied they are tried in the order session token, bearer, user name and
// password; a 401 moves on to the next one, and the error of the last one lists every refusal.
//
// Every value is checked by Wrap before anything is sent: a session token against the RFC 6265 cookie-value grammar,
// a bearer or ID token against the RFC 6750 b64token grammar, each with a length cap; a user name or issuer must not
// hold control characters. A refusal is a *FieldError, errors.Is(err, ErrInvalid), which names the field, never the
// value; the request handler answers it with HTTP 400.
//
// # Session reuse
//
// A Basic login opens a SEMP session on the broker and returns a Session cookie (SolOS 10.26: Session and
// ProxySession; Session alone is accepted). One Store per process keeps that cookie per broker scope, user name
// and HMAC-SHA256 of the password under a random per-process key, so a wrong password never matches a warm session
// and the password is not part of the key. Both flows share it: a dynamic scrape builds a new RoundTripper with the
// scrape's credentials and finds the session the previous scrape left; a static broker keeps its RoundTripper.
//
// The broker scope is the base URL of the broker, path included: scheme and host in lower case, the default port
// filled in, the path cleaned and without a trailing slash. Brokers behind one gateway under different paths
// (https://gw/broker-a, https://gw/broker-b) therefore never share a cookie or a "broker sends no cookie" entry,
// while https://gw/broker-a and https://gw/broker-a/ are one. Login.Broker must not hold user info, a query or a
// fragment; Wrap refuses it with an error that never repeats the value.
//
//   - Hit: the request carries only Cookie: Session=<cookie>, no Authorization.
//   - Miss: the first request logs in alone; parallel requests with the same key wait for it and then use its cookie.
//     If that login is refused (401) or finds no free session (529), they fail with it instead of trying too.
//   - 401 with a cookie: the entry is dropped and the request is sent once more with credentials (the body comes
//     from GetBody); a second 401 is ReasonAuth.
//   - 529: ReasonNoSession, no retry within the scrape.
//   - Only a 2xx reply accepts a login and only a 2xx reply sets a cookie that is kept. A redirect or an error status
//     other than 401 and 529 passes through as the reply, stores nothing and counts as an error login, so it does
//     not mark the broker as one that sends no cookie.
//   - A broker that answers a login with a 2xx and no Session cookie (older than 10.26, or a proxy that drops
//     cookies) gets user name and password on every request, as before the rebuild, and no error. The store
//     remembers that, so such requests do not wait for each other; a cookie in a later reply is taken up.
//   - The store is bounded: at most Options.MaxSessions entries (the least recently used goes first) and none idle
//     longer than Options.IdleTimeout, which stays below the broker's SEMP idle timeout (15 minutes by default).
//   - SEMP v1 cannot end a session, so forgetting an entry only forgets the cookie; the session ends at the broker's
//     idle timeout. The broker's maximum session lifetime (30 days by default) ends a reused session too; the next
//     request then gets a 401 and logs in again.
//   - Login.DisableSessionReuse (config sessionReuse = false) turns this off for brokers or proxies where cookies do
//     not work: credentials on every request, no cookie stored or followed.
//
// A session token the user supplied is sent as given and never ended or forgotten from the broker side. On a 401 the
// next login is tried; with a user name and password, the session that login opens belongs to the exporter and is
// kept as above. If a reply re-issues the cookie, the store follows it, keyed by a digest of the token sent.
// A bearer token goes on every request; a 401 is not retried with the same token, but an OAuth2Source drops the
// refused token so the next scrape fetches a new one.
//
// # Contract with the transport
//
//   - Wrap takes the transport's base RoundTripper and returns one for one broker and login. This package never
//     builds an http.Transport or http.Client and never imports internal/semp. The http.Client of the transport
//     must not have a cookie jar: cookies are handled here.
//   - The request body is replayed with req.GetBody for a second send, so build requests with
//     http.NewRequestWithContext and a bytes.Reader. The caller's request is never changed: each send is a clone.
//   - A failed login is a returned error, the reply body closed, whose chain holds an *Error with Reason()
//     ReasonAuth or ReasonNoSession. Every other reply passes through as the response, and errors of the base
//     RoundTripper pass through unchanged. The request context bounds the wait for another request's login.
//   - A login that panics (a recover higher up keeps the process alive) ends its flight as failed, so requests
//     waiting for it retry at once instead of waiting until their context ends.
//   - Credentials and cookies are added only to requests whose scheme, host and port equal the broker's; the path of
//     the broker URL only separates the sessions. A redirect
//     the client follows to another origin, an http downgrade included, goes out without Authorization or Cookie.
//
// # Secrets
//
// Passwords, tokens and cookies are held as Secret, whose every text form is "[redacted]"; Credentials prints only
// what was supplied. No log line, error text or label holds one. Nothing is written to disk. The store exports
// solace_exporter_semp_sessions, solace_exporter_semp_logins_total{result} (ok, no_cookie,
// rejected, no_session, error; error is no reply or any status that is not 2xx, 401 or 529) and
// solace_exporter_semp_session_reuse_total as a prometheus.Collector.
package brokerauth
