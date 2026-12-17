package teltonika

import "sync"

// kind is how the bytes of an IO value become a Reading.
type kind uint8

const (
	kNum   kind = iota // unsigned or signed integer, times mul or divided by div
	kBool              // a flag: non-zero is true
	kEnum              // a code with labels
	kHex               // upper-case hexadecimal text
	kASCII             // ASCII text without trailing NUL bytes
	kFloat             // IEEE 754 float of 4 or 8 bytes
)

// enumEntry is one documented code of an enumeration.
type enumEntry struct {
	v     uint64
	label string
}

// conv is one row of a model's table: how the IO element with a given AVL ID
// is read. The generated tables hold them (see params_gen_*.go).
type conv struct {
	id     uint16
	size   uint16 // expected value size in bytes; 0 accepts any
	param  Param
	kind   kind
	signed bool
	div    float64 // value is raw / div when not zero
	mul    float64 // value is raw * mul when not zero
	unit   string
	enum   []enumEntry
}

// table indexes the conversions of one family by AVL ID.
type table map[uint16]*conv

var (
	poolOnce sync.Once
	pool     []conv

	tableOnce [len(familyMembers)]sync.Once
	tables    [len(familyMembers)]table
)

// loadPool concatenates the generated pool parts.
func loadPool() {
	n := 0
	for _, p := range poolParts {
		n += len(p)
	}
	pool = make([]conv, 0, n)
	for _, p := range poolParts {
		pool = append(pool, p...)
	}
}

// tableOf returns the conversion table of a model, built on first use.
// Unknown models use the generic table.
func tableOf(m Model) table {
	fam := genericFamily
	if int(m) < len(modelFamily) {
		fam = int(modelFamily[m])
	}
	tableOnce[fam].Do(func() {
		poolOnce.Do(loadPool)
		t := make(table, len(familyRows[fam]))
		for _, i := range familyRows[fam] {
			c := &pool[i]
			t[c.id] = c
		}
		tables[fam] = t
	})
	return tables[fam]
}
