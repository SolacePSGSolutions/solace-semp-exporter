package showcmd

import (
	"fmt"
	"math/big"
	"slices"
	"strings"
	"unicode/utf8"

	"solace_semp_exporter/internal/catalog"
)

const textBase = "xs:string"

// integerRange returns the value range of an XSD integer base type (nil for unbounded), and false for any other
// base.
func integerRange(base string) (lo, hi *big.Int, ok bool) {
	switch base {
	case "xs:byte":
		return big.NewInt(-1 << 7), big.NewInt(1<<7 - 1), true
	case "xs:short":
		return big.NewInt(-1 << 15), big.NewInt(1<<15 - 1), true
	case "xs:int":
		return big.NewInt(-1 << 31), big.NewInt(1<<31 - 1), true
	case "xs:long":
		return big.NewInt(-1 << 63), big.NewInt(1<<63 - 1), true
	case "xs:unsignedByte":
		return big.NewInt(0), big.NewInt(1<<8 - 1), true
	case "xs:unsignedShort":
		return big.NewInt(0), big.NewInt(1<<16 - 1), true
	case "xs:unsignedInt":
		return big.NewInt(0), big.NewInt(1<<32 - 1), true
	case "xs:unsignedLong":
		return big.NewInt(0), new(big.Int).SetUint64(1<<64 - 1), true
	case "xs:integer":
		return nil, nil, true
	case "xs:nonNegativeInteger":
		return big.NewInt(0), nil, true
	case "xs:positiveInteger":
		return big.NewInt(1), nil, true
	}
	return nil, nil, false
}

// checkValue checks a parameter value against its catalog type: text length, integer syntax and range, enumeration
// and the anchored pattern. * and ? are ordinary characters here: they act as wildcards on the broker where the type
// accepts them, and the type alone decides whether it does.
func checkValue(t *catalog.ValueType, v string) error {
	if t.Base == textBase {
		n := utf8.RuneCountInString(v)
		if (t.MinLength != nil && n < *t.MinLength) || (t.MaxLength != nil && n > *t.MaxLength) {
			return fmt.Errorf("its length %d is outside %s..%s", n, bound(t.MinLength), bound(t.MaxLength))
		}
	} else if err := checkInteger(t, v); err != nil {
		return err
	}
	if len(t.Enum) > 0 && !slices.Contains(t.Enum, v) {
		return fmt.Errorf("it is not one of %s", strings.Join(t.Enum, ", "))
	}
	if re := t.Regexp(); re != nil && !re.MatchString(v) {
		return fmt.Errorf("it does not match the pattern %s", t.XSDPattern)
	}
	return nil
}

func checkInteger(t *catalog.ValueType, v string) error {
	lo, hi, ok := integerRange(t.Base)
	if !ok {
		return fmt.Errorf("type %s has the base %s, which the show engine does not support; extend internal/showcmd",
			t.Name, t.Base)
	}
	digits := strings.TrimLeft(v, "+-")
	if len(v)-len(digits) > 1 || digits == "" || strings.Trim(digits, "0123456789") != "" {
		return fmt.Errorf("it is not an integer (%s)", t.Base)
	}
	n, _ := new(big.Int).SetString(v, 10)
	for i, facet := range []string{t.MinInclusive, t.MaxInclusive} {
		if facet == "" {
			continue
		}
		f, ok := new(big.Int).SetString(facet, 10)
		if !ok {
			return fmt.Errorf("type %s has the non-integer bound %q; extend internal/showcmd", t.Name, facet)
		}
		if i == 0 {
			lo = f
		} else {
			hi = f
		}
	}
	if (lo != nil && n.Cmp(lo) < 0) || (hi != nil && n.Cmp(hi) > 0) {
		return fmt.Errorf("it is outside %s..%s", bigText(lo), bigText(hi))
	}
	return nil
}

func bound(p *int) string {
	if p == nil {
		return ""
	}
	return fmt.Sprint(*p)
}

func bigText(n *big.Int) string {
	if n == nil {
		return ""
	}
	return n.String()
}
