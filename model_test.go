package teltonika

import "testing"

func TestParseModel(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want Model
		ok   bool
	}{
		{"upper case code", "FMB920", ModelFMB920, true},
		{"lower case code", "fmb920", ModelFMB920, true},
		{"mixed case with spaces", "  Fmc640 ", ModelFMC640, true},
		{"generic upper", "GENERIC", ModelGeneric, true},
		{"generic lower", "generic", ModelGeneric, true},
		{"model with letters and digits", "fm36m1", ModelFM36M1, true},
		{"auto upper", "AUTO", ModelAuto, true},
		{"auto lower with spaces", " auto ", ModelAuto, true},
		{"unknown model", "RUTX12", ModelGeneric, false},
		{"empty", "", ModelGeneric, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseModel(tt.in)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("ParseModel(%q) = %v, %v; want %v, %v", tt.in, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestModelString(t *testing.T) {
	tests := []struct {
		name string
		m    Model
		want string
	}{
		{"zero value is generic", Model(0), "GENERIC"},
		{"generic constant", ModelGeneric, "GENERIC"},
		{"auto", ModelAuto, "AUTO"},
		{"known model", ModelFMC640, "FMC640"},
		{"out of range value", Model(60000), "Model(60000)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.String(); got != tt.want {
				t.Fatalf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestModelRoundTrip checks that every model survives String then ParseModel.
func TestModelRoundTrip(t *testing.T) {
	if len(modelCodes) != len(modelsByCode) {
		t.Fatalf("%d codes but %d parse entries", len(modelCodes), len(modelsByCode))
	}
	for i := range modelCodes {
		m := Model(i)
		got, ok := ParseModel(m.String())
		if !ok || got != m {
			t.Fatalf("ParseModel(%q) = %v, %v; want %v", m.String(), got, ok, m)
		}
	}
}
