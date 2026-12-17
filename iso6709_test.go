package teltonika

import (
	"testing"
	"time"
)

// iso6709 is the exact value registered FMC640 devices send on IO 387.
const iso6709 = "-412319.2000+1748126.9833+000.123/"

func TestISO6709Coordinates(t *testing.T) {
	if len(iso6709) != 34 {
		t.Fatalf("test value is %d bytes, want 34", len(iso6709))
	}
	for _, m := range []Model{ModelFMC640, ModelGeneric, ModelAuto, ModelFMB120} {
		t.Run(m.String(), func(t *testing.T) {
			r := Record{IO: []IOElement{{ID: 387, Value: []byte(iso6709)}}}
			r.ApplyModel(m)
			e := r.IO[0]
			if e.Param != ParamIso6709Coordinates {
				t.Fatalf("Param = %v, want %v", e.Param, ParamIso6709Coordinates)
			}
			if e.Reading.Kind != ReadingText || e.Reading.Text != iso6709 {
				t.Errorf("Reading = %+v, want text %q", e.Reading, iso6709)
			}
		})
	}
}

// TestISO6709KeepsManualCAN: the same ID with up to 8 bytes is still the
// truck's "Manual CAN 17".
func TestISO6709KeepsManualCAN(t *testing.T) {
	got := apply(t, ModelFMC640, 387, "0102")
	if got.Param != ParamManualCAN17 || got.Source != MeaningModel {
		t.Errorf("Param %v Source %v, want %v %v", got.Param, got.Source, ParamManualCAN17, MeaningModel)
	}
}

// TestEmptyValueIsUnknown: IO 388 sent with 0 bytes (NX group of Codec 8
// Extended) carries nothing to read. Numeric rows need 1 to 8 bytes and the
// "Module ID 17B" row exactly 17, so the element stays unknown for every model.
func TestEmptyValueIsUnknown(t *testing.T) {
	for _, m := range []Model{ModelFMC640, ModelGeneric, ModelAuto, ModelFMB120} {
		got := apply(t, m, 388, "")
		if got.Param != ParamUnknown || got.Reading.Kind != ReadingNone || got.Source != MeaningNone {
			t.Errorf("%v: Param %v Reading %v Source %v, want unknown", m, got.Param, got.Reading.Kind, got.Source)
		}
	}
}

func TestFits(t *testing.T) {
	tests := []struct {
		name string
		c    conv
		size int
		want bool
	}{
		{"fixed size matches", conv{size: 17, kind: kHex}, 17, true},
		{"fixed size differs", conv{size: 17, kind: kHex}, 16, false},
		{"variable number lower bound", conv{kind: kNum}, 1, true},
		{"variable number upper bound", conv{kind: kNum}, 8, true},
		{"variable number too long", conv{kind: kNum}, 34, false},
		{"variable number empty", conv{kind: kNum}, 0, false},
		{"variable bool too long", conv{kind: kBool}, 9, false},
		{"variable enum ok", conv{kind: kEnum}, 2, true},
		{"variable float 4", conv{kind: kFloat}, 4, true},
		{"variable float 8", conv{kind: kFloat}, 8, true},
		{"variable float 3", conv{kind: kFloat}, 3, false},
		{"variable hex any", conv{kind: kHex}, 40, true},
		{"variable ascii empty", conv{kind: kASCII}, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.c.fits(tt.size); got != tt.want {
				t.Errorf("fits(%d) = %v, want %v", tt.size, got, tt.want)
			}
		})
	}
}

// TestISO6709ThroughNX sends the 34-byte string and an empty value, both only
// representable in the variable-length group of Codec 8 Extended, through
// Encode and Decode: the NX group hands the model the same sizes as any other.
func TestISO6709ThroughNX(t *testing.T) {
	p := &AVLPacket{CodecID: Codec8Extended, Records: []Record{{
		Timestamp: time.UnixMilli(1_700_000_000_000).UTC(),
		IO: []IOElement{
			{ID: 387, Value: []byte(iso6709)},
			{ID: 388, Value: []byte{}},
		},
	}}}
	frame, err := p.Encode()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []Model{ModelFMC640, ModelGeneric, ModelAuto} {
		got, err := Decode(frame, WithModel(m))
		if err != nil {
			t.Fatalf("%v: %v", m, err)
		}
		io := got.(*AVLPacket).Records[0].IO
		if len(io) != 2 {
			t.Fatalf("%v: %d IO elements, want 2", m, len(io))
		}
		if io[0].Param != ParamIso6709Coordinates || io[0].Reading.Text != iso6709 {
			t.Errorf("%v: IO 387 = %v %+v", m, io[0].Param, io[0].Reading)
		}
		if io[1].Param != ParamUnknown {
			t.Errorf("%v: empty IO 388 = %v, want unknown", m, io[1].Param)
		}
	}
}
