package main

import (
	"regexp"
	"strings"
)

// flagAcronyms are the name tokens written in capitals in a Flag identifier:
// the ones of Param plus the abbreviations of the state-flag tables.
var flagAcronyms = map[string]bool{
	"abs": true, "epc": true, "eps": true, "esp": true, "fap": true, "mil": true,
	"cng": true,
}

// flagNameOverrides maps the exact wiki wording of a bit to the name the
// library gives its Flag. They cover the cells that are a sentence rather than
// a name, the fields that carry their value legend in the text, and the
// bits that two tables word differently (so they share one Flag).
var flagNameOverrides = map[string]string{
	"CAN1": "CAN1 connection state",
	"CAN2": "CAN2 connection state",
	"CAN3": "CAN3 connection state",

	"Low nibble":  "remote control state",
	"High nibble": "CAN module sleep mode",

	"vehicle working mode, 1- business mode, 0 - private mode": "working mode business",
	"work mode (0 – private, 1 – company)":                     "working mode business",

	"bit appears when any operate button in car was put. This bit is reset if the button is released": "operate button pressed",
	"immobilizer, bit appears during introduction of a programmed sequence of keys in the car":        "immobilizer key sequence",

	"factory installed alarm system is actuated (is in panic mode)": "factory alarm active",
	"factory installed alarm is active":                             "factory alarm active",
	"factory installed alarm system is emulated by module":          "emulated alarm active",
}

// parenRE matches a parenthesised remark of a meaning.
var parenRE = regexp.MustCompile(`\s*\([^)]*\)`)

// flagWordsDropped are filler words removed from a meaning so that "car is
// closed" and "car closed" name the same Flag.
var flagWordsDropped = map[string]bool{"is": true, "are": true, "the": true, "was": true}

// flagWordsReplaced maps variant spellings to one.
var flagWordsReplaced = map[string]string{"actuated": "active", "foglights": "fog lights"}

// flagName turns the wiki meaning of a bit into the words its Flag is named
// after. An override wins; otherwise the text loses its parenthesised remarks,
// is cut at the first sentence or clause break, drops apostrophes, filler words
// and a leading "bit appears when", unifies a few spellings and drops a
// trailing "turned on". The wording of the wiki is kept whole in the field
// definition, only the name is shortened.
func flagName(meaning string) string {
	if o, ok := flagNameOverrides[meaning]; ok {
		return o
	}
	s := parenRE.ReplaceAllString(meaning, "")
	for _, d := range []string{". ", "; ", ", "} {
		if i := strings.Index(s, d); i >= 0 {
			s = s[:i]
		}
	}
	s = strings.NewReplacer("'", "", "’", "", "‘", "").Replace(strings.ToLower(s))
	s = strings.TrimPrefix(s, "bit appears when ")
	var words []string
	for _, w := range strings.Fields(s) {
		if flagWordsDropped[w] {
			continue
		}
		if r, ok := flagWordsReplaced[w]; ok {
			w = r
		}
		words = append(words, w)
	}
	if n := len(words); n > 2 && words[n-2] == "turned" && words[n-1] == "on" {
		words = words[:n-2]
	}
	return strings.Join(words, " ")
}

// flagIdent builds the Go identifier of a key: "car_closed" gives
// "FlagCarClosed" and "can_1_connection_state" gives "FlagCAN1ConnectionState".
func flagIdent(key string) string {
	var b strings.Builder
	b.WriteString("Flag")
	for _, t := range strings.Split(key, "_") {
		if acronyms[t] || flagAcronyms[t] {
			b.WriteString(strings.ToUpper(t))
			continue
		}
		b.WriteString(strings.ToUpper(t[:1]) + t[1:])
	}
	return b.String()
}
