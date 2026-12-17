package main

import (
	"fmt"
	"math"
	"strings"
)

// convSpec is one conversion of the generated tables: how the value of one
// AVL ID is read for a model family. It mirrors the unexported conv type of
// package teltonika.
type convSpec struct {
	ID     int
	Size   int
	Param  string // identifier of the Param constant
	Kind   string // identifier of the kind constant
	Signed bool
	Div    float64
	Mul    float64
	Unit   string
	Enum   []EnumEntry
}

// literal renders the conversion as a composite literal of package teltonika.
func (c convSpec) literal() string {
	var b strings.Builder
	fmt.Fprintf(&b, "{id: %d, ", c.ID)
	if c.Size != 0 {
		fmt.Fprintf(&b, "size: %d, ", c.Size)
	}
	fmt.Fprintf(&b, "param: %s, kind: %s", c.Param, c.Kind)
	if c.Signed {
		b.WriteString(", signed: true")
	}
	if c.Div != 0 {
		fmt.Fprintf(&b, ", div: %g", c.Div)
	}
	if c.Mul != 0 {
		fmt.Fprintf(&b, ", mul: %g", c.Mul)
	}
	if c.Unit != "" {
		fmt.Fprintf(&b, ", unit: %q", c.Unit)
	}
	if len(c.Enum) > 0 {
		b.WriteString(", enum: []enumEntry{")
		for i, e := range c.Enum {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "{%d, %q}", e.Value, e.Label)
		}
		b.WriteString("}")
	}
	b.WriteString("},")
	return b.String()
}

// splitMult turns a wiki multiplier into a divisor when it is 1/n for an
// integer n (0.001 gives div 1000), which avoids binary rounding noise, and a
// multiplier otherwise. A multiplier of 1 or none gives neither.
func splitMult(m *float64) (div, mul float64) {
	if m == nil || *m == 1 || *m <= 0 {
		return 0, 0
	}
	if *m < 1 {
		inv := 1 / *m
		if r := math.Round(inv); math.Abs(inv-r) < 1e-6*r {
			return r, 0
		}
	}
	return 0, *m
}

// rowKind picks the value form of a row from its wiki type, bounds,
// multiplier, enumeration and description.
func rowKind(r Row) string {
	if strings.Contains(r.Desc, "ISO6709") {
		// The wiki types IO 387 as HEX, but its value is the ASCII text
		// "±DDMMSS.SSSS±DDDMMSS.SSSS±AAA.AAA/" (devices send it so).
		return "kASCII"
	}
	switch strings.ToLower(r.Type) {
	case "hex", "binary":
		return "kHex"
	case "ascii", "string":
		return "kASCII"
	case "float":
		return "kFloat"
	}
	if strings.Contains(r.Desc, "ab.cd") {
		// The wiki gives a text version number ("Format: ab.cd") for these.
		return "kASCII"
	}
	switch {
	case r.Mult != nil && *r.Mult != 1:
		return "kNum"
	case len(r.Enum) > 0:
		return "kEnum"
	case r.MinNum != nil && r.MaxNum != nil && *r.MinNum == 0 && *r.MaxNum == 1:
		return "kBool"
	}
	return "kNum"
}

// convFor builds the conversion of a row, or false when its name has no key.
func convFor(r Row, ps paramSet) (convSpec, bool) {
	k := paramKey(r.Name)
	if k == "" {
		return convSpec{}, false
	}
	c := convSpec{ID: r.ID, Param: ps.Ident[k], Kind: rowKind(r), Unit: r.Units}
	if !r.Variable && r.Bytes > 0 {
		c.Size = r.Bytes
	}
	c.Signed = strings.EqualFold(r.Type, "signed")
	if c.Kind == "kNum" || c.Kind == "kEnum" {
		c.Div, c.Mul = splitMult(r.Mult)
	}
	if c.Kind == "kNum" || c.Kind == "kEnum" {
		c.Enum = r.Enum
	}
	return c, true
}
