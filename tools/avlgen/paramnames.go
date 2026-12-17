package main

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// acronyms are the name tokens written in capitals in a Go identifier.
var acronyms = map[string]bool{
	"adc": true, "apn": true, "ble": true, "can": true, "crc": true, "din": true,
	"dout": true, "dtc": true, "ecu": true, "fms": true, "gnss": true, "gps": true,
	"gsm": true, "iccid": true, "id": true, "imei": true, "imsi": true, "io": true,
	"lls": true, "lvcan": true, "nfc": true, "obd": true, "pto": true, "rfid": true,
	"rpm": true, "sim": true, "soc": true, "tpms": true, "uart": true, "url": true,
	"usb": true, "vin": true,
}

// nameTokens splits a wiki property name into lower-case ASCII letter and digit
// tokens (a letter next to a digit starts a new token): punctuation, "#" and non-ASCII symbols separate tokens and are dropped.
func nameTokens(name string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = cur[:0]
		}
	}
	for _, r := range strings.ToLower(name) {
		if r > unicode.MaxASCII || (!unicode.IsLetter(r) && !unicode.IsDigit(r)) {
			flush()
			continue
		}
		// A letter next to a digit starts a new token: "Driver1" is "driver 1".
		if n := len(cur); n > 0 && unicode.IsDigit(cur[n-1]) != unicode.IsDigit(r) {
			flush()
		}
		cur = append(cur, r)
	}
	flush()
	return out
}

// paramKey is the stable snake_case name of a property: the tokens of its wiki
// name joined with underscores. Two names that differ only in case, spacing or
// punctuation share a key and therefore a Param.
func paramKey(name string) string { return strings.Join(nameTokens(name), "_") }

// paramIdent builds the Go identifier of a key, for example "total_odometer"
// gives "ParamTotalOdometer" and "ble_temperature_1" gives "ParamBLETemperature1".
func paramIdent(key string) string {
	var b strings.Builder
	b.WriteString("Param")
	for _, t := range strings.Split(key, "_") {
		if acronyms[t] {
			b.WriteString(strings.ToUpper(t))
			continue
		}
		b.WriteString(strings.ToUpper(t[:1]) + t[1:])
	}
	return b.String()
}

// paramSet is the generated Param enum: one constant per distinct key.
type paramSet struct {
	// Keys are the snake_case names in value order; value i+1 belongs to Keys[i].
	Keys []string
	// Ident maps a key to its constant name.
	Ident map[string]string
	// Names is the original wiki spelling that gave each key (first seen, in
	// row order).
	Names map[string]string
	// Collisions lists identifiers that two keys produced, with the resolution.
	Collisions []string
}

// buildParams collects the distinct keys of the rows, sorts them and assigns
// identifiers. When two different keys give the same identifier (for example
// "a_b" and "ab" when both tokens are acronyms), the key that sorts later gets
// the suffix "X2", "X3", ... so the result is deterministic.
func buildParams(rows []Row) paramSet {
	ps := paramSet{Ident: map[string]string{}, Names: map[string]string{}}
	for _, r := range rows {
		k := paramKey(r.Name)
		if k == "" {
			continue
		}
		if _, ok := ps.Names[k]; !ok {
			ps.Names[k] = strings.Join(strings.Fields(r.Name), " ")
			ps.Keys = append(ps.Keys, k)
		}
	}
	sort.Strings(ps.Keys)
	ps.Ident, ps.Collisions = resolveIdents(ps.Keys, paramIdent)
	return ps
}

// resolveIdents assigns a Go identifier to each key, in order. When two
// different keys give the same identifier, the later one gets the suffix "X2",
// "X3", ... and the clash is returned as a report line, so the result is
// deterministic for sorted keys.
func resolveIdents(keys []string, ident func(string) string) (map[string]string, []string) {
	out := make(map[string]string, len(keys))
	var collisions []string
	used := map[string]string{}
	for _, k := range keys {
		id := ident(k)
		if other, dup := used[id]; dup {
			n := 2
			for {
				cand := fmt.Sprintf("%sX%d", id, n)
				if _, taken := used[cand]; !taken {
					collisions = append(collisions, fmt.Sprintf("%s: %q and %q; %q became %s", id, other, k, k, cand))
					id = cand
					break
				}
				n++
			}
		}
		used[id] = k
		out[k] = id
	}
	return out, collisions
}
