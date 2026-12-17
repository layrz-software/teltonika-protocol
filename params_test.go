package teltonika

import (
	"math"
	"reflect"
	"testing"
	"time"
)

// apply converts one IO element (value in hex) with the table of model m.
func apply(t *testing.T, m Model, id uint16, hexValue string) IOElement {
	t.Helper()
	r := Record{IO: []IOElement{{ID: id, Value: mustHex(t, hexValue)}}}
	r.ApplyModel(m)
	return r.IO[0]
}

func TestGoldenReadings(t *testing.T) {
	tests := []struct {
		name  string
		model Model
		id    uint16
		hex   string
		param Param
		want  Reading
	}{
		{"fmc640 digital output 4 off", ModelFMC640, 51, "00", ParamDigitalOutput4,
			Reading{Kind: ReadingBool, Raw: 0, Bool: false}},
		{"fmc640 digital output 4 on", ModelFMC640, 51, "01", ParamDigitalOutput4,
			Reading{Kind: ReadingBool, Raw: 1, Bool: true}},
		{"fmb920 control module voltage", ModelFMB920, 51, "2710", ParamControlModuleVoltage,
			Reading{Kind: ReadingNumber, Raw: 10000, Number: 10, Unit: "V"}},
		{"fmc640 odometer", ModelFMC640, 16, "024F4C61", ParamTotalMileageCounted,
			Reading{Kind: ReadingNumber, Raw: 38751329, Number: 38751329, Unit: "m"}},
		{"fmc640 ble temperature", ModelFMC640, 701, "001B", ParamBLETemperature1,
			Reading{Kind: ReadingNumber, Raw: 27, Number: 0.27, Unit: "°C"}},
		{"fmc640 ble temperature error code", ModelFMC640, 701, "0BB8", ParamBLETemperature1,
			Reading{Kind: ReadingNumber, Raw: 3000, Number: 30, Unit: "°C", Label: "sensor not found"}},
		{"fmc640 negative ble temperature", ModelFMC640, 701, "FFF6", ParamBLETemperature1,
			Reading{Kind: ReadingNumber, Raw: 0xFFF6, Number: -0.1, Unit: "°C"}},
		{"fmc640 software version", ModelFMC640, 109, "30303033", ParamSoftwareVersionSupported,
			Reading{Kind: ReadingText, Text: "0003"}},
		{"fmc640 tell tale", ModelFMC640, 10428, "0370770737003070", ParamTellTale0,
			Reading{Kind: ReadingText, Text: "0370770737003070"}},
		{"fmc640 data mode", ModelFMC640, 22, "02", ParamDataMode,
			Reading{Kind: ReadingEnum, Raw: 2, Number: 2, Label: "Roaming On Stop"}},
		{"fmc640 data mode unlisted", ModelFMC640, 22, "09", ParamDataMode,
			Reading{Kind: ReadingEnum, Raw: 9, Number: 9}},
		{"fmc640 gnss status", ModelFMC640, 71, "03", ParamGNSSStatus,
			Reading{Kind: ReadingEnum, Raw: 3, Number: 3, Label: "GNSS ON, with fix"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := apply(t, tt.model, tt.id, tt.hex)
			if e.Param != tt.param {
				t.Fatalf("Param = %v, want %v", e.Param, tt.param)
			}
			got, want := e.Reading, tt.want
			if math.Abs(got.Number-want.Number) > 1e-9 {
				t.Errorf("Number = %v, want %v", got.Number, want.Number)
			}
			got.Number, want.Number = 0, 0
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Reading = %+v, want %+v", got, want)
			}
		})
	}
}

func TestGenericIsTheFMBFamily(t *testing.T) {
	g := apply(t, ModelGeneric, 51, "2710")
	f := apply(t, ModelFMB920, 51, "2710")
	if !reflect.DeepEqual(g.Reading, f.Reading) || g.Param != f.Param || g.Param != ParamControlModuleVoltage {
		t.Errorf("generic %+v, FMB920 %+v", g, f)
	}
	if got := apply(t, Model(60000), 51, "2710"); !reflect.DeepEqual(got.Reading, g.Reading) || got.Param != g.Param {
		t.Errorf("an unknown model must use the generic table: %+v", got)
	}
}

func TestSizeMismatchAndUnknownIDStayRaw(t *testing.T) {
	for _, tt := range []struct {
		name string
		id   uint16
		hex  string
	}{
		{"wrong size", 51, "00"}, // FMB920 documents 2 bytes
		{"unknown id", 65000, "01"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := apply(t, ModelFMB920, tt.id, tt.hex)
			if e.Param != ParamUnknown || !reflect.DeepEqual(e.Reading, Reading{}) {
				t.Errorf("got %+v, want raw only", e)
			}
			if len(e.Value) == 0 || e.ID != tt.id {
				t.Errorf("ID and Value must survive: %+v", e)
			}
		})
	}
}

func TestApplyModelReplacesPreviousMeaning(t *testing.T) {
	r := Record{IO: []IOElement{{ID: 51, Value: []byte{0}}}}
	r.ApplyModel(ModelFMC640)
	if r.IO[0].Param != ParamDigitalOutput4 {
		t.Fatalf("FMC640: %v", r.IO[0].Param)
	}
	r.ApplyModel(ModelFMB920) // 51 is 2 bytes there: the old meaning must not stay
	if r.IO[0].Param != ParamUnknown {
		t.Errorf("FMB920: %v", r.IO[0].Param)
	}
}

func TestConvKinds(t *testing.T) {
	tests := []struct {
		name string
		c    conv
		v    string
		ok   bool
		want Reading
	}{
		{"ascii trims NUL", conv{kind: kASCII}, "41420000", true, Reading{Kind: ReadingText, Text: "AB"}},
		{"hex upper", conv{kind: kHex}, "0aff", true, Reading{Kind: ReadingText, Text: "0AFF"}},
		{"float32", conv{kind: kFloat, unit: "x"}, "3FC00000", true, Reading{Kind: ReadingNumber, Number: 1.5, Raw: 0x3FC00000, Unit: "x"}},
		{"float64", conv{kind: kFloat}, "3FF8000000000000", true, Reading{Kind: ReadingNumber, Number: 1.5, Raw: 0x3FF8000000000000}},
		{"float bad size", conv{kind: kFloat}, "3FC000", false, Reading{}},
		{"number longer than 8", conv{kind: kNum}, "000000000000000001", false, Reading{}},
		{"empty number", conv{kind: kNum}, "", false, Reading{}},
		{"multiplier", conv{kind: kNum, mul: 10}, "0002", true, Reading{Kind: ReadingNumber, Number: 20, Raw: 2}},
		{"signed 1 byte", conv{kind: kNum, signed: true}, "FF", true, Reading{Kind: ReadingNumber, Number: -1, Raw: 255}},
		{"enum label", conv{kind: kEnum, enum: []enumEntry{{1, "one"}}}, "01", true, Reading{Kind: ReadingEnum, Number: 1, Raw: 1, Label: "one"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := tt.c.read(mustHex(t, tt.v))
			if ok != tt.ok || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("read = %+v, %v; want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestParamNames(t *testing.T) {
	if ParamUnknown.String() != "unknown" || ParamTotalMileageCounted.String() != "total_mileage_counted" {
		t.Errorf("names: %q %q", ParamUnknown, ParamTotalMileageCounted)
	}
	if got := Param(65535).String(); got != "Param(65535)" {
		t.Errorf("out of range: %q", got)
	}
	// Every name round-trips and is unique.
	for i := range paramNames {
		p := Param(i)
		back, ok := ParseParam(p.String())
		if !ok || back != p {
			t.Fatalf("ParseParam(%q) = %v, %v; want %v", p.String(), back, ok, p)
		}
	}
	if p, ok := ParseParam("  BLE_Temperature_1 "); !ok || p != ParamBLETemperature1 {
		t.Errorf("ParseParam is case and space insensitive: %v %v", p, ok)
	}
	if _, ok := ParseParam("nope"); ok {
		t.Error("unknown name must not parse")
	}
}

func TestEveryFamilyTableLoads(t *testing.T) {
	for m := range modelFamily {
		if len(tableOf(Model(m))) == 0 {
			t.Errorf("model %v has an empty table", Model(m))
		}
	}
	if len(familyRows) != len(familyMembers) {
		t.Errorf("%d family index lists, %d family names", len(familyRows), len(familyMembers))
	}
}

func TestDecodeWithModel(t *testing.T) {
	// A Codec 8 frame with one record holding IO 51 = 00 (1 byte).
	pkt := &AVLPacket{CodecID: Codec8, Records: []Record{{Timestamp: time.UnixMilli(0).UTC(), IO: []IOElement{{ID: 51, Value: []byte{0}}}}}}
	frame, err := pkt.Encode()
	if err != nil {
		t.Fatal(err)
	}
	p, err := Decode(frame, WithModel(ModelFMC640), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.(*AVLPacket).Records[0].IO[0].Param; got != ParamDigitalOutput4 {
		t.Errorf("FMC640: %v", got)
	}
	p, err = Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.(*AVLPacket).Records[0].IO[0].Param; got != ParamUnknown {
		t.Errorf("generic table documents IO 51 as 2 bytes, got %v", got)
	}
	p.(*AVLPacket).ApplyModel(ModelFMC640)
	if got := p.(*AVLPacket).Records[0].IO[0].Param; got != ParamDigitalOutput4 {
		t.Errorf("after ApplyModel: %v", got)
	}
}

func TestDeviceInfoModel(t *testing.T) {
	info, err := ParseGetVer([]byte("Ver:03.27.07_04 GPS:AXN Hw:FMC640 Mod:15 IMEI:352093081452251"))
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := info.Model(); !ok || m != ModelFMC640 {
		t.Errorf("Model() = %v, %v", m, ok)
	}
	if m, ok := (DeviceInfo{Hardware: "ZZZ"}).Model(); ok || m != ModelGeneric {
		t.Errorf("unknown hardware: %v, %v", m, ok)
	}
}

func TestPrioritySecurity(t *testing.T) {
	if PrioritySecurity != 3 {
		t.Errorf("PrioritySecurity = %d, want 3", PrioritySecurity)
	}
}

func TestReadingKindString(t *testing.T) {
	for k, want := range map[ReadingKind]string{
		ReadingNone: "none", ReadingNumber: "number", ReadingBool: "bool", ReadingEnum: "enum", ReadingText: "text",
	} {
		if got := k.String(); got != want {
			t.Errorf("%d = %q, want %q", k, got, want)
		}
	}
}
