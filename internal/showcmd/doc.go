// Package showcmd is the request side of the SEMP v1 show engine: everything between a user-supplied show value and
// the RPC bytes sent to the broker. It is the central validation gate for user input: every value is checked against
// its schema type from the catalog, and the RPC is written with encoding/xml tokens, never by string interpolation.
// A refused value fails before anything is built, so no HTTP call can carry it.
//
// # Show values
//
//	show=<command>[:<keyword>...][(<part>|<part>...)]
//
// The command and its keywords are schema element names joined by ':', the keywords in schema order (the order the
// grammar sends them) and every keyword of the request written out. The parts go inside the parentheses, separated
// by '|':
//
//   - Positional parts: none or exactly two, VPN filter then item, as in today's m.<Name>=<vpn>|<item>. They go into
//     the command's VPN and item slots, computed by the catalog generator (see docs/catalog/<command>.md). A slot the
//     command does not have must be given as exactly *.
//   - Named parts, <name>=<value>, after the positional ones in any order: a schema parameter name, or a keyword that
//     introduces exactly one parameter (client-username=svc1 sends <client-username/><username>svc1</username>).
//     Such a keyword is part of its parameter's value, not a keyword of the path: it is sent with its parameter
//     whether that is given as <keyword>=<value>, by its own name or by its default. A parameter set twice, or given
//     both positionally and by name, is an error.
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
// with backtracking over sequences, choices and optional parts. The keywords are taken in the order written, and the
// engine fills in no keyword:
//
//   - A keyword out of schema order is an error that names it and shows the order: queue:priorities:stats gives
//     "keyword stats comes before priorities; write the keywords in schema order: queue:stats:priorities".
//   - A keyword the grammar needs that was not written is an error that names it and lists the keywords valid at
//     that point: queue:priorities gives "priorities needs stats first: queue:stats:priorities; valid: stats", and
//     queue:replay-state lists the states that must follow it.
//
// The named parameters are placed in schema order. The engine fills in values only: a parameter's default from
// overrides/wildcards.txt (*), and a required keyword that introduces a parameter; a required parameter without a
// default is an error naming it, an omitted optional one is left out. Of several readings the one with the fewest
// filled-in values wins; a tie is an ambiguity error listing every tied reading (up to 16), each marked when the
// policy refuses it. Ties are rare under these rules: a parameter name that two introducing keywords share is one,
// as in message-vpn:oauth(vpn-name=v|profile=p|required-claim-name-pattern=x), which client=x and
// resource-server=x both fit. The policy (blocked, or gated unless the AllowList opens it) applies to every element of
// the request, filled-in ones included; only the engine's own paging elements are exempt. Every value is then checked
// against its type: length, integer range, enumeration and anchored pattern. The search drops partial readings that
// leave an item nothing later in the grammar can take, which keeps it far below its step budget; only to explain a
// refused value does it search again, with the keywords in any order and then with keywords filled in. Resolve checks
// a hand-built Value with the same rules as Parse first.
//
// A Request gives the RPC (Request.RPC, with count and num-elements injected where the branch allows them), its
// canonical form (Request.Canonical, used as the collector label) and more-cookie follow-ups (Request.FollowUp,
// Pager). A more-cookie may differ from the request only by paging elements (policy.txt paging: count,
// num-elements and the cursors), each checked against its type; any other change, and any blocked or gated element,
// is refused. A Pager follows the cookies with no page cap by default (SEMP v1 has no page limit; NewPager(0)) or
// up to a given maxPages, and in both modes stops with a *PageLimitError (reason page_limit) when the broker repeats
// a more-cookie the command already followed. AliasTable expands today's m.<Name>=<vpn>|<item> lines into show
// values; Classify sorts a request's query parameters into show= lines, m. lines or neither.
//
// Errors are *Error values whose kind is ErrInvalid (HTTP 400) or ErrForbidden (HTTP 403); test with errors.Is.
package showcmd
