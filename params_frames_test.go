package teltonika

import (
	"math"
	"testing"
)

// findIO returns the first element with the given ID in any record.
func findIO(t *testing.T, p *AVLPacket, id uint16) IOElement {
	t.Helper()
	for _, r := range p.Records {
		for _, e := range r.IO {
			if e.ID == id {
				return e
			}
		}
	}
	t.Fatalf("IO %d not found", id)
	return IOElement{}
}

func TestWikiVectorsGenericMeaning(t *testing.T) {
	p := decodeAVLPacket(t, vector(t, "codec8_ex1"))
	ext := findIO(t, p, 66)
	if ext.Param != ParamExternalVoltage || ext.Reading.Unit != "V" || math.Abs(ext.Reading.Number-24.079) > 1e-9 {
		t.Errorf("IO 66 = %v %+v", ext.Param, ext.Reading)
	}
	din := findIO(t, p, 1)
	if din.Param != ParamDigitalInput1 || din.Reading.Kind != ReadingBool || !din.Reading.Bool {
		t.Errorf("IO 1 = %v %+v", din.Param, din.Reading)
	}
}

func TestEveryFixtureDecodesWithEveryFamily(t *testing.T) {
	models := []Model{ModelGeneric, ModelFMC640, ModelFMB920, ModelFMC650, ModelFTC920}
	for _, name := range deviceFrameNames(t) {
		frame := deviceFrame(t, name)
		for _, m := range models {
			p, err := Decode(frame, WithModel(m))
			if err != nil {
				t.Fatalf("%s %v: %v", name, m, err)
			}
			known := 0
			for _, r := range p.(*AVLPacket).Records {
				for _, e := range r.IO {
					if (e.Param == ParamUnknown) != (e.Reading.Kind == ReadingNone) {
						t.Fatalf("%s %v IO %d: Param %v with reading %v", name, m, e.ID, e.Param, e.Reading.Kind)
					}
					if e.Param != ParamUnknown {
						known++
					}
				}
			}
			if known == 0 {
				t.Errorf("%s %v: no IO element was recognised", name, m)
			}
		}
	}
}

func TestDeviceFramesTruckFamily(t *testing.T) {
	p, err := Decode(deviceFrame(t, "device_codec8e_8"), WithModel(ModelFMC640))
	if err != nil {
		t.Fatal(err)
	}
	pkt := p.(*AVLPacket)
	for _, tt := range []struct {
		id    uint16
		param Param
		kind  ReadingKind
	}{
		{51, ParamDigitalOutput4, ReadingBool},
		{22, ParamDataMode, ReadingEnum},
		{10428, ParamTellTale0, ReadingText},
		{109, ParamSoftwareVersionSupported, ReadingText},
		{110, ParamDiagnosticsSupported, ReadingEnum},
	} {
		e := findIO(t, pkt, tt.id)
		if e.Param != tt.param || e.Reading.Kind != tt.kind {
			t.Errorf("IO %d = %v/%v, want %v/%v", tt.id, e.Param, e.Reading.Kind, tt.param, tt.kind)
		}
	}
	// The raw bytes are never touched.
	if e := findIO(t, pkt, 109); len(e.Value) != 4 {
		t.Errorf("IO 109 value = %X", e.Value)
	}
}
