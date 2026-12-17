package teltonika

import "slices"

// flagTableOf returns the flag table that reads an IO element with the given
// AVL ID whose resolved Param is p, if any.
//
// The table is chosen by AVL ID and Param together, never by AVL ID alone:
// most of these IDs mean something else on other models (ID 38 is "Timing
// Advance" on the generic table, ID 123 is "Tachograph Performance" on the
// truck family). Param is what the row of the model's table named the element,
// and the row has already been matched against the value size, so the table
// applies exactly where a model documents the property as state flags with the
// size the flags need. It works the same for ModelGeneric, a known model,
// ModelAuto and the generic fallback.
func flagTableOf(id uint16, p Param) (uint8, bool) {
	i, ok := slices.BinarySearchFunc(flagBindings[:], [2]int{int(id), int(p)}, func(b flagBinding, k [2]int) int {
		if d := int(b.id) - k[0]; d != 0 {
			return d
		}
		return int(b.param) - k[1]
	})
	if !ok {
		return 0, false
	}
	return flagBindings[i].table, true
}

// decodeFlags reads every documented field of the table from raw. The field
// list of a table is precomputed, so the only allocation is the result.
func decodeFlags(table uint8, raw uint64) []FlagValue {
	t := &flagTables[table]
	defs := flagDefs[t.lo:t.hi]
	out := make([]FlagValue, len(defs))
	for i := range defs {
		d := &defs[i]
		v := raw >> d.bit & (uint64(1)<<d.width - 1)
		out[i] = FlagValue{Flag: d.flag, Value: v, Label: d.labelOf(v)}
	}
	return out
}

// flagsOf returns the flag fields of an IO element, or nil when the element is
// not a state-flag IO or its value cannot be read as an integer.
func flagsOf(id uint16, p Param, value []byte) []FlagValue {
	t, ok := flagTableOf(id, p)
	if !ok {
		return nil
	}
	raw, ok := IOElement{Value: value}.Uint64()
	if !ok {
		return nil
	}
	return decodeFlags(t, raw)
}
