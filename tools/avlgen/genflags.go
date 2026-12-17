package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// flagDef is one field of one flag table, ready to render.
type flagDef struct {
	Key      string
	Table    int
	Bit      int
	Width    int
	Meaning  string
	Values   []EnumEntry
	Notes    string
	Adapters []string
}

// flagBinding says that an IO element with the given AVL ID whose row has the
// given property name is read with the given flag table.
type flagBinding struct {
	ID       int
	ParamKey string
	Table    int
}

// flagSet is the whole output of genflags, ready to be rendered.
type flagSet struct {
	// Keys are the snake_case names in value order; value i+1 belongs to Keys[i].
	Keys  []string
	Ident map[string]string
	// Names is the wiki wording of the first field that gave each key.
	Names map[string]string
	// Tables are the flag tables in rendering order; Defs[i] are the fields of
	// Tables[i] sorted by bit.
	Tables   []FlagTable
	Defs     [][]flagDef
	Bindings []flagBinding
	// Report lines.
	Collisions []string
	Splits     []string
	Duplicates []string
	Anomalies  []string
}

// loadFlagSpec reads the flags.json written by writeFlagSpec.
func loadFlagSpec(dir string) (FlagSpec, error) {
	var s FlagSpec
	b, err := os.ReadFile(filepath.Join(dir, flagsFile)) //nolint:gosec // the directory is a flag of this local developer tool
	if err != nil {
		return s, fmt.Errorf("reading %s: %w", flagsFile, err)
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return s, fmt.Errorf("decoding %s: %w", flagsFile, err)
	}
	sortFlagSpec(&s)
	return s, nil
}

// generation returns the protocol generation token of a table title: "p2" for
// "Control State Flags P2".
func generation(table string) string {
	f := strings.Fields(strings.ToLower(table))
	if len(f) == 0 {
		return "t"
	}
	return f[len(f)-1]
}

// normalizeValues converts the value labels of a multi-bit field to values
// relative to the field. The wiki prints some of them in place, with the bits
// of the field left where they are in the byte (the high nibble of IO 132 is
// "128" for the field value 8); those are shifted down. Entries that fit
// neither reading are kept as written and reported.
func normalizeValues(b FlagBit) (vals []EnumEntry, anomalies []string) {
	maxv := uint64(1)<<uint(b.Width) - 1
	shift := uint(b.Bit % 8)
	mask := uint64(b.Mask) //nolint:gosec // Mask is a byte mask, never negative
	for _, e := range b.Values {
		v := e.Value
		if v > maxv {
			if v&^mask == 0 && v>>shift <= maxv {
				v >>= shift
			} else {
				anomalies = append(anomalies, fmt.Sprintf("bit %d %q: value %d does not fit %d bits", b.Bit, b.Meaning, e.Value, b.Width))
			}
		}
		vals = append(vals, EnumEntry{Value: v, Label: e.Label})
	}
	sort.SliceStable(vals, func(i, j int) bool { return vals[i].Value < vals[j].Value })
	return vals, anomalies
}

// buildFlags derives the Flag enum, the field definitions and the bindings
// from the bit tables and the parameter rows.
//
// A Flag is named after the meaning of the bit (see flagName); a name that two
// tables share is one Flag, so FlagIgnitionOn is the ignition bit of IO 132 and
// of IO 517. The exception is a multi-bit field: the same field encodes its
// values differently from one protocol generation to the next (the CAN1 states
// of IO 132 and IO 517 do not mean the same for the same value), so a
// multi-bit field that shares its name with a field of another table gets the generation of
// its table as a suffix ("can_1_connection_state_p4"). A name used twice in one
// table gets "_bit_<n>". Both are reported.
func buildFlags(fs FlagSpec, rows []Row) (flagSet, error) {
	sortFlagSpec(&fs)
	set := flagSet{Names: map[string]string{}, Tables: fs.Tables}
	owner := map[string]int{} // key -> first table that uses it
	wide := map[string]bool{} // key -> the owner's field has several bits
	for ti, t := range fs.Tables {
		defs := make([]flagDef, 0, len(t.Bits))
		inTable := map[string]bool{}
		for _, b := range t.Bits {
			key := paramKey(flagName(b.Meaning))
			if key == "" {
				return set, fmt.Errorf("table %q bit %d: meaning %q gives no name", t.Name, b.Bit, b.Meaning)
			}
			if o, used := owner[key]; used && o != ti && (b.Width > 1 || wide[key]) {
				nk := key + "_" + generation(t.Name)
				set.Splits = append(set.Splits, fmt.Sprintf("%q: multi-bit field %q of %q (bit %d) is also used by table %q, renamed %q", key, b.Meaning, t.Name, b.Bit, fs.Tables[o].Name, nk))
				key = nk
			}
			if inTable[key] {
				nk := fmt.Sprintf("%s_bit_%d", key, b.Bit)
				set.Duplicates = append(set.Duplicates, fmt.Sprintf("%q is used twice in %q: bit %d (%q) renamed %q", key, t.Name, b.Bit, b.Meaning, nk))
				key = nk
			}
			inTable[key] = true
			if _, ok := owner[key]; !ok {
				owner[key] = ti
				wide[key] = b.Width > 1
				set.Keys = append(set.Keys, key)
				set.Names[key] = b.Meaning
			}
			vals, an := normalizeValues(b)
			for _, a := range an {
				set.Anomalies = append(set.Anomalies, t.Name+": "+a)
			}
			defs = append(defs, flagDef{Key: key, Table: ti, Bit: b.Bit, Width: b.Width, Meaning: b.Meaning, Values: vals, Notes: b.Notes, Adapters: b.Adapters})
		}
		set.Defs = append(set.Defs, defs)
	}
	sort.Strings(set.Keys)
	set.Ident, set.Collisions = resolveIdents(set.Keys, flagIdent)
	if err := bindFlags(&set, rows); err != nil {
		return set, err
	}
	return set, nil
}

// bindFlags finds, for each IO of each table, the parameter rows that name the
// state flags ("Security State Flags", "Control State Flags P4", ...) and are
// large enough to hold every bit of the table. Rows of the same AVL ID with
// another meaning on other models ("Timing Advance" on ID 38) do not match, so
// the table only applies where the model documents the state flags.
func bindFlags(set *flagSet, rows []Row) error {
	seen := map[flagBinding]bool{}
	for ti, t := range set.Tables {
		top := 0
		for _, d := range set.Defs[ti] {
			top = max(top, d.Bit+d.Width)
		}
		found := false
		for _, io := range t.IOs {
			for _, r := range rows {
				if r.ID != io || !strings.Contains(strings.ToLower(r.Name), "flags") {
					continue
				}
				if r.Bytes*8 < top {
					set.Anomalies = append(set.Anomalies, fmt.Sprintf("%s: row %q of IO %d has %d bytes, the table needs %d bits; not bound", t.Name, r.Name, io, r.Bytes, top))
					continue
				}
				b := flagBinding{ID: io, ParamKey: paramKey(r.Name), Table: ti}
				found = true
				if !seen[b] {
					seen[b] = true
					set.Bindings = append(set.Bindings, b)
				}
			}
		}
		if !found {
			return fmt.Errorf("table %q (IO %v): no parameter row names it as state flags", t.Name, t.IOs)
		}
	}
	index := map[string]int{}
	for _, r := range buildParams(rows).Keys {
		index[r] = len(index)
	}
	sort.Slice(set.Bindings, func(i, j int) bool {
		a, b := set.Bindings[i], set.Bindings[j]
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return index[a.ParamKey] < index[b.ParamKey]
	})
	return nil
}
