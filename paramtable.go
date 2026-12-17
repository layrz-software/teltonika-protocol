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

	unconvOnce [len(familyMembers)]sync.Once
	unconv     [len(familyMembers)]map[uint16]struct{}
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

// familyOf returns the family of a model. Unknown models use the generic one.
func familyOf(m Model) int {
	if int(m) < len(modelFamily) {
		return int(modelFamily[m])
	}
	return genericFamily
}

// tableOf returns the conversion table of a model, built on first use.
// Unknown models use the generic table.
func tableOf(m Model) table {
	return familyTable(familyOf(m))
}

// familyTable returns the conversion table of a family, built on first use.
func familyTable(fam int) table {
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

// describes reports whether the pages of a family's models list the AVL ID at
// all, with a conversion or without one.
func describes(fam int, id uint16) bool {
	if _, ok := familyTable(fam)[id]; ok {
		return true
	}
	unconvOnce[fam].Do(func() {
		set := make(map[uint16]struct{}, len(familyUnconverted[fam]))
		for _, id := range familyUnconverted[fam] {
			set[id] = struct{}{}
		}
		unconv[fam] = set
	})
	_, ok := unconv[fam][id]
	return ok
}

// fits reports whether a value of the given size is what the row documents.
//
// A row with a size accepts exactly that size. A row without one (size 0) is a
// variable-length row of the wiki: it accepts any size its kind can read, so
// text and hex rows take every size (including none), numbers, flags and
// enumerations take 1 to 8 bytes (the wiki's "1-8" Manual CAN rows) and floats
// take 4 or 8. A size the kind cannot read does not fit, which lets lookup fall
// through to the next table instead of stopping at a row that would fail to
// read the value (a 34-byte ISO 6709 string on IO 387 is not "Manual CAN 17",
// and an empty value of a numeric row carries nothing to read).
func (c *conv) fits(size int) bool {
	if c.size != 0 {
		return size == int(c.size)
	}
	switch c.kind {
	case kNum, kBool, kEnum:
		return size >= 1 && size <= 8
	case kFloat:
		return size == 4 || size == 8
	}
	return true
}

// lookup finds the conversion that applies to an IO element of the given ID and
// value size for a model, and where it came from. It returns nil when nothing
// applies.
//
// Resolution is size first. For ModelAuto see lookupAuto. For any other model:
//
//  1. the model's family row, when it exists and the size matches
//     (MeaningModel);
//  2. otherwise the generic FMB row, when it exists and the size matches
//     (MeaningGenericFallback). This covers both an ID the model does not list
//     and an ID it lists at a different size;
//  3. otherwise nothing.
//
// The one case where the generic row is not tried is an ID the family
// describes without a usable conversion (familyUnconverted): the model
// documents it, but the table has no row to compare the size with, so a
// generic meaning could be a wrong one. ModelGeneric and models that share the
// generic table have no fallback.
func lookup(m Model, id uint16, size int) (*conv, MeaningSource) {
	if m == ModelAuto {
		return lookupAuto(id, size)
	}
	fam := familyOf(m)
	if c, ok := familyTable(fam)[id]; ok {
		if c.fits(size) {
			return c, MeaningModel
		}
	} else if describes(fam, id) {
		return nil, MeaningNone
	}
	if fam == genericFamily {
		return nil, MeaningNone
	}
	if c, ok := familyTable(genericFamily)[id]; ok && c.fits(size) {
		return c, MeaningGenericFallback
	}
	return nil, MeaningNone
}

// lookupAuto resolves an element for a device whose model is unknown: the
// truck family (the family of ModelFMC640) is tried first, then the generic
// FMB table, each only when its row matches the value size. Truck rows win
// because their IDs overlap the generic ones far more often than not on
// unregistered devices; trying the generic table first resolves far fewer
// elements correctly.
func lookupAuto(id uint16, size int) (*conv, MeaningSource) {
	if c, ok := familyTable(familyOf(autoPrimaryModel))[id]; ok && c.fits(size) {
		return c, MeaningAutoPrimary
	}
	if c, ok := familyTable(genericFamily)[id]; ok && c.fits(size) {
		return c, MeaningAutoSecondary
	}
	return nil, MeaningNone
}
