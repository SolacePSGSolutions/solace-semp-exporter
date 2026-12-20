package showcmd

import (
	"errors"
	"fmt"
	"strings"
)

// The kinds of a refused show value. The HTTP layer maps them with errors.Is: ErrInvalid -> 400 Bad Request,
// ErrForbidden -> 403 Forbidden. Every *Error is exactly one of them.
var (
	ErrInvalid   = errors.New("invalid show request")
	ErrForbidden = errors.New("forbidden show request")
)

const (
	maxAlternatives = 16 // alternatives carried in Error.Valid; longer lists point to the catalog docs instead
	catalogDocs     = "docs/CATALOG.md"
)

// Error is a refused show value, alias line or allow entry. It never carries a credential: none pass through this
// package.
type Error struct {
	Kind    error    // ErrInvalid or ErrForbidden
	Command string   // the show command, when known
	Param   string   // the keyword, parameter, slot or alias concerned; empty when the whole value is at fault
	Value   string   // the offending value, when there is one
	Valid   []string // the valid alternatives, when there are few
	Reason  string   // what is wrong and what to do about it
	Err     error    // the underlying cause, if any
}

func (e *Error) Error() string {
	var b strings.Builder
	if e.Command != "" {
		b.WriteString("show " + e.Command + ": ")
	}
	b.WriteString(e.Reason)
	if len(e.Valid) > 0 {
		b.WriteString("; valid: " + strings.Join(e.Valid, ", "))
	}
	if e.Err != nil {
		b.WriteString(": " + e.Err.Error())
	}
	return b.String()
}

// Is reports whether target is the error's kind, so errors.Is(err, ErrInvalid) and errors.Is(err, ErrForbidden)
// classify it.
func (e *Error) Is(target error) bool {
	return target == e.Kind
}

// Unwrap returns the underlying cause.
func (e *Error) Unwrap() error {
	return e.Err
}

func invalidf(command, param, value, format string, args ...any) *Error {
	return &Error{Kind: ErrInvalid, Command: command, Param: param, Value: value, Reason: fmt.Sprintf(format, args...)}
}

func forbiddenf(command, param, format string, args ...any) *Error {
	return &Error{Kind: ErrForbidden, Command: command, Param: param, Reason: fmt.Sprintf(format, args...)}
}

// withValid attaches the alternatives: all of them when there are few, otherwise none and a pointer to the docs.
func (e *Error) withValid(valid []string, docs string) *Error {
	if len(valid) == 0 {
		return e
	}
	if len(valid) <= maxAlternatives {
		e.Valid = valid
		return e
	}
	e.Reason += fmt.Sprintf(" (%d alternatives, e.g. %s, ...; see %s)", len(valid), strings.Join(valid[:3], ", "), docs)
	return e
}

// commandDocs is the generated reference page of a command.
func commandDocs(command string) string {
	return "docs/catalog/" + command + ".md"
}
