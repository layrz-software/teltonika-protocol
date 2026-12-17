package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// flagsFile is the committed bit layout of the CAN adapter state-flag IOs.
const flagsFile = "flags.json"

// FlagBit is one documented bit, or one multi-bit field, of a state-flag IO.
//
// The numbering is the wiki's: Byte 0 is the least significant byte of the
// big-endian value, and Bit is the global bit index (Byte*8 + bit inside the
// byte, 0 = least significant bit of the whole value). The worked example of
// the wiki ("count the 28th bit from the back" for the doors of IO 132, which
// is byte 3, mask 0x10) fixes that bit 28 is counted from the least
// significant end, starting at 0.
type FlagBit struct {
	// Byte is the byte index, counted from the least significant byte.
	Byte int `json:"byte"`
	// Bit is the global index of the lowest bit of the field.
	Bit int `json:"bit"`
	// Width is the number of bits of the field: 1, or more for a multi-bit
	// field whose cell enumerates its values.
	Width int `json:"width"`
	// Mask is the mask of the field inside its byte.
	Mask int `json:"mask"`
	// Meaning is what the bit signals when set; for a multi-bit field, the
	// words its value labels share.
	Meaning string `json:"meaning"`
	// Values are the labelled values of a multi-bit field (relative to the
	// field, as the wiki prints them) or the two states of a bit whose meaning
	// spells out both ("1 - business mode, 0 - private mode").
	Values []EnumEntry `json:"values,omitempty"`
	// Notes holds firmware remarks such as "from 03.25.15.Rev.142".
	Notes string `json:"notes,omitempty"`
	// Adapters lists the adapters that report the bit (LVCAN, ALLCAN,
	// CAN-CONTROL).
	Adapters []string `json:"adapters,omitempty"`
}

// FlagTable is the bit layout of one flag table of one page.
type FlagTable struct {
	// IOs are the AVL IDs the table applies to: the IDs of the protocol
	// generation the table title names, such as 47 and 132 for "Security State
	// Flags P2" (47 on the FMB630 family, 132 elsewhere).
	IOs []int `json:"ios"`
	// Name is the title of the table (or its heading) the IOs come from.
	Name string `json:"table"`
	// Source is the title of the wiki page the table was read from.
	Source string `json:"source"`
	// Bits lists the documented fields, sorted by bit.
	Bits []FlagBit `json:"bits"`
}

// FlagSpec is the content of flags.json.
type FlagSpec struct {
	// Tables are sorted by source, first IO and name.
	Tables []FlagTable `json:"tables"`
}

// sortFlagSpec puts tables and bits in their canonical order.
func sortFlagSpec(s *FlagSpec) {
	for i := range s.Tables {
		bits := s.Tables[i].Bits
		sort.SliceStable(bits, func(a, b int) bool {
			return bits[a].Bit < bits[b].Bit
		})
	}
	sort.SliceStable(s.Tables, func(i, j int) bool {
		a, b := s.Tables[i], s.Tables[j]
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		if a.IOs[0] != b.IOs[0] {
			return a.IOs[0] < b.IOs[0]
		}
		return a.Name < b.Name
	})
}

// writeFlagSpec writes dir/flags.json deterministically: one table header and
// one bit per line, so that diffs stay readable.
func writeFlagSpec(dir string, s FlagSpec) error {
	sortFlagSpec(&s)
	var buf bytes.Buffer
	buf.WriteString("{\"tables\": [\n")
	for i, t := range s.Tables {
		head, err := json.Marshal(struct {
			IOs    []int  `json:"ios"`
			Name   string `json:"table"`
			Source string `json:"source"`
		}{t.IOs, t.Name, t.Source})
		if err != nil {
			return fmt.Errorf("encoding table %q: %w", t.Name, err)
		}
		buf.Write(head[:len(head)-1])
		buf.WriteString(",\"bits\":[\n")
		for j, b := range t.Bits {
			e, err := json.Marshal(b)
			if err != nil {
				return fmt.Errorf("encoding bit %d.%d of %q: %w", b.Byte, b.Bit, t.Name, err)
			}
			buf.Write(e)
			buf.WriteString(sep(j, len(t.Bits)))
		}
		buf.WriteString("]}" + sep(i, len(s.Tables)))
	}
	buf.WriteString("]}\n")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, flagsFile), buf.Bytes(), 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", flagsFile, err)
	}
	return nil
}
