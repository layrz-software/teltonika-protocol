package main

import (
	"fmt"
	"strings"
)

// flagConstsPerFile is the number of Flag constants of one generated file.
const flagConstsPerFile = 300

// renderFlagConsts renders the Flag constants from index first on, at most
// flagConstsPerFile of them.
func renderFlagConsts(fs flagSet, first int) string {
	var b strings.Builder
	b.WriteString("const (\n")
	if first == 0 {
		b.WriteString("\t// FlagUnknown marks a value that is not a documented flag field.\n\tFlagUnknown Flag = 0\n")
	}
	for i := first; i < min(first+flagConstsPerFile, len(fs.Keys)); i++ {
		k := fs.Keys[i]
		fmt.Fprintf(&b, "\t// %s is the state-flag field %q.\n\t%s Flag = %d\n", fs.Ident[k], fs.Names[k], fs.Ident[k], i+1)
	}
	b.WriteString(")\n")
	return b.String()
}

// renderFlagNames renders the name table.
func renderFlagNames(fs flagSet) string {
	var b strings.Builder
	b.WriteString("// flagNames holds the stable snake_case name of every Flag, indexed by value.\nvar flagNames = [...]string{\n\t\"unknown\",\n")
	for _, k := range fs.Keys {
		fmt.Fprintf(&b, "\t%q,\n", k)
	}
	b.WriteString("}\n")
	return b.String()
}

// renderFlagTables renders the table headers, the field definitions and the
// bindings.
func renderFlagTables(fs flagSet, paramIdents map[string]string) string {
	var b strings.Builder
	b.WriteString("// flagTables lists the flag tables; each owns the run of flagDefs from lo to hi.\nvar flagTables = [...]flagTable{\n")
	lo := 0
	for i, t := range fs.Tables {
		hi := lo + len(fs.Defs[i])
		ios := make([]string, len(t.IOs))
		for j, io := range t.IOs {
			ios[j] = fmt.Sprint(io)
		}
		fmt.Fprintf(&b, "\t{ios: []uint16{%s}, name: %q, source: %q, lo: %d, hi: %d},\n", strings.Join(ios, ", "), t.Name, t.Source, lo, hi)
		lo = hi
	}
	b.WriteString("}\n\n")
	b.WriteString("// flagDefs holds the documented fields of every table, table after table, each sorted by bit.\nvar flagDefs = [...]flagDef{\n")
	for _, defs := range fs.Defs {
		for _, d := range defs {
			b.WriteString("\t" + defLiteral(fs, d) + ",\n")
		}
	}
	b.WriteString("}\n\n")
	b.WriteString("// flagBindings says which flag table reads the IO elements of an AVL ID whose row has a given\n// parameter, sorted by AVL ID and Param.\nvar flagBindings = [...]flagBinding{\n")
	for _, bd := range fs.Bindings {
		fmt.Fprintf(&b, "\t{id: %d, param: %s, table: %d},\n", bd.ID, paramIdents[bd.ParamKey], bd.Table)
	}
	b.WriteString("}\n")
	return b.String()
}

// defLiteral renders one flagDef.
func defLiteral(fs flagSet, d flagDef) string {
	var b strings.Builder
	fmt.Fprintf(&b, "{flag: %s, table: %d, bit: %d, width: %d, meaning: %q", fs.Ident[d.Key], d.Table, d.Bit, d.Width, d.Meaning)
	if d.Notes != "" {
		fmt.Fprintf(&b, ", notes: %q", d.Notes)
	}
	if len(d.Adapters) > 0 {
		q := make([]string, len(d.Adapters))
		for i, a := range d.Adapters {
			q[i] = fmt.Sprintf("%q", a)
		}
		fmt.Fprintf(&b, ", adapters: []string{%s}", strings.Join(q, ", "))
	}
	if len(d.Values) > 0 {
		v := make([]string, len(d.Values))
		for i, e := range d.Values {
			v[i] = fmt.Sprintf("{%d, %q}", e.Value, e.Label)
		}
		fmt.Fprintf(&b, ", values: []flagLabel{%s}", strings.Join(v, ", "))
	}
	b.WriteString("}")
	return b.String()
}
