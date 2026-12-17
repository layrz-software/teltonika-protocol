package main

import (
	"reflect"
	"testing"
)

func TestExtractEnum(t *testing.T) {
	tests := []struct {
		name      string
		desc      string
		wantEnum  []EnumEntry
		wantProse string
		wantDups  int
	}{
		{
			name:     "dashes of every kind",
			desc:     "0 – Home On Stop\n1 - Home On Moving\n2 — Roaming\n3 − Unknown\n4: Other\n5 = Last",
			wantEnum: []EnumEntry{{0, "Home On Stop"}, {1, "Home On Moving"}, {2, "Roaming"}, {3, "Unknown"}, {4, "Other"}, {5, "Last"}},
		},
		{
			name:     "hex with decimal alias",
			desc:     "0x100 (256) – front left door is opened\n0x200 (512) – front right door is opened",
			wantEnum: []EnumEntry{{256, "front left door is opened"}, {512, "front right door is opened"}},
		},
		{
			name:     "decimal with hex alias and hex only",
			desc:     "2 (0x02) – two\n0x0A – ten",
			wantEnum: []EnumEntry{{2, "two"}, {10, "ten"}},
		},
		{
			name:      "prose is kept",
			desc:      "State of the input.\n0 – low\n1 – high.\nSee the manual.",
			wantEnum:  []EnumEntry{{0, "low"}, {1, "high"}},
			wantProse: "State of the input.\nSee the manual.",
		},
		{
			name:     "trailing list punctuation trimmed",
			desc:     "0 – 2G;\n2 – 3G,\n9 – NB-IOT.",
			wantEnum: []EnumEntry{{0, "2G"}, {2, "3G"}, {9, "NB-IOT"}},
		},
		{
			name:     "several pairs on one line",
			desc:     "0 – inactive, 1 - detected",
			wantEnum: []EnumEntry{{0, "inactive"}, {1, "detected"}},
		},
		{
			name:      "duplicate value keeps the first",
			desc:      "1 – 1 click\n1 - 1 click again",
			wantEnum:  []EnumEntry{{1, "1 click"}},
			wantProse: "",
			wantDups:  1,
		},
		{
			name:      "plain prose has no enum",
			desc:      "Total odometer value",
			wantProse: "Total odometer value",
		},
		{
			name:      "value too large stays prose",
			desc:      "99999999999999999999999 – huge",
			wantProse: "99999999999999999999999 – huge",
		},
		{name: "empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enum, prose, dups := extractEnum(tt.desc)
			if !reflect.DeepEqual(enum, tt.wantEnum) {
				t.Errorf("enum = %v, want %v", enum, tt.wantEnum)
			}
			if prose != tt.wantProse {
				t.Errorf("prose = %q, want %q", prose, tt.wantProse)
			}
			if len(dups) != tt.wantDups {
				t.Errorf("dups = %v, want %d", dups, tt.wantDups)
			}
		})
	}
}

func TestParseEnumValue(t *testing.T) {
	tests := []struct {
		in   string
		want uint64
		ok   bool
	}{
		{"12", 12, true},
		{"0x10", 16, true},
		{"0XfF", 255, true},
		{"0xzz", 0, false},
		{"-1", 0, false},
	}
	for _, tt := range tests {
		got, ok := parseEnumValue(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("parseEnumValue(%q) = %d, %v; want %d, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}
