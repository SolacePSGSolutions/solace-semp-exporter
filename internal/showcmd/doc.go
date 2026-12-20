// Package showcmd is the request side of the SEMP v1 show engine: everything between a user-supplied show value and
// the RPC bytes sent to the broker. It is the central validation gate for user input: every value is checked against
// its schema type from the catalog, and the RPC is written with encoding/xml tokens, never by string interpolation.
// A refused value fails before anything is built, so no HTTP call can carry it.
//
// # Show values
//
//	show=<command>[:<keyword>...][(<part>|<part>...)]
//
// The command and its keywords are schema element names joined by ':' (any order; the canonical form uses schema
// order). The parts go inside the parentheses, separated by '|':
//
//   - Positional parts: none or exactly two, VPN filter then item, as in today's m.<Name>=<vpn>|<item>. They go into
//     the command's VPN and item slots, computed by the catalog generator (see docs/catalog/<command>.md). A slot the
//     command does not have must be given as exactly *.
//   - Named parts, <name>=<value>, after the positional ones in any order: a schema parameter name, or a keyword that
//     introduces exactly one parameter (client-username=svc1 sends <client-username/><username>svc1</username>).
//     A parameter set twice, or given both positionally and by name, is an error.
//
// An empty part, empty parentheses or an empty value are errors. no-wildcard is refused: it is out of support scope,
// so * and ? in a filter always act as wildcards where the parameter's type allows them.
//
// # Escapes
//
// Inside the parentheses, a backslash escapes the next character, and only these three:
//
//	\|  a literal | (otherwise the part separator)
//	\\  a literal \
//	\=  a literal = (an unescaped = makes a part named; write \= in a positional value)
//
// A part is named when it holds an unescaped '='; the name is the text before the first one and the value everything
// after it, so further '=' in a named value need no escape. Any other character after '\', or a trailing '\', is an
// error. '(' and ')' inside the parts need no escape: the parts run from the first '(' to the final ')'.
//
// # Resolution
//
// Engine.Resolve matches the keywords and named parameters against the command's grammar for the broker's platform,
// with backtracking over sequences, choices and optional parts, and places every element in schema order. Where the
// grammar requires an element that was not given it fills it in: a keyword that a given element needs, or a
// parameter's default from overrides/wildcards.txt (*); a required parameter without a default is an error naming
// it, an omitted optional one is left out. Of several readings the one with the fewest filled-in elements wins; a
// tie is an ambiguity error listing the readings. The policy (blocked, or gated unless the AllowList opens it)
// applies to every element of the request, filled-in ones included; only the engine's own paging elements are
// exempt. Every value is then checked against its type: length, integer range, enumeration and anchored pattern.
//
// A Request gives the RPC (Request.RPC, with count and num-elements injected where the branch allows them), its
// canonical form (Request.Canonical, used as the collector label) and more-cookie follow-ups (Request.FollowUp,
// Pager). AliasTable expands today's m.<Name>=<vpn>|<item> lines into show values; Classify sorts a request's query
// parameters into show= lines, m. lines or neither.
//
// Errors are *Error values whose kind is ErrInvalid (HTTP 400) or ErrForbidden (HTTP 403); test with errors.Is.
package showcmd
