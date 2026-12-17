package teltonika

import (
	"testing"
	"time"
)

func TestModelAuto(t *testing.T) {
	tests := []struct {
		name   string
		id     uint16
		hex    string
		param  Param
		source MeaningSource
	}{
		{"truck data mode wins over the generic row", 22, "01", ParamDataMode, MeaningAutoPrimary},
		{"truck digital output 4", 51, "01", ParamDigitalOutput4, MeaningAutoPrimary},
		{"truck digital output 3", 50, "01", ParamDigitalOutput3, MeaningAutoPrimary},
		{"truck number of records", 108, "0001", ParamNumberOfRecords, MeaningAutoPrimary},
		{"truck variable size row", 380, "01", ParamManualCAN10, MeaningAutoPrimary},
		{"truck row with another size falls to generic", 69, "01", ParamGNSSStatus, MeaningAutoSecondary},
		{"truck row at its own size", 69, "0001", ParamDriver1CumulativeDrivingTime, MeaningAutoPrimary},
		{"truck gnss status", 71, "01", ParamGNSSStatus, MeaningAutoPrimary},
		{"both tables have 25 at 2 bytes: truck first", 25, "0100", ParamEngineTemperature, MeaningAutoPrimary},
		{"generic row when the truck table has none", 263, "01", ParamBtStatus, MeaningAutoSecondary},
		{"size nobody documents stays unknown", 22, "0102030405", ParamUnknown, MeaningNone},
		{"id nobody describes stays unknown", 65000, "01", ParamUnknown, MeaningNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := apply(t, ModelAuto, tt.id, tt.hex)
			if got.Param != tt.param || got.Source != tt.source {
				t.Errorf("Param %v Source %v, want %v %v", got.Param, got.Source, tt.param, tt.source)
			}
			if (tt.param == ParamUnknown) != (got.Reading.Kind == ReadingNone) {
				t.Errorf("Param %v with Reading kind %v", got.Param, got.Reading.Kind)
			}
		})
	}
}

func TestModelAutoDoesNotChangeGeneric(t *testing.T) {
	if got := apply(t, ModelGeneric, 22, "01"); got.Param == ParamDataMode || got.Source != MeaningModel {
		t.Errorf("generic IO 22: %v %v", got.Param, got.Source)
	}
	if got := apply(t, ModelGeneric, 69, "01"); got.Param != ParamGNSSStatus || got.Source != MeaningModel {
		t.Errorf("generic IO 69: %v %v", got.Param, got.Source)
	}
}

func TestModelAutoIsReserved(t *testing.T) {
	if int(ModelAuto) < len(modelCodes) || int(ModelAuto) < len(modelFamily) {
		t.Fatalf("ModelAuto %d collides with the generated range (%d models)", ModelAuto, len(modelCodes))
	}
	if ModelGeneric != 0 {
		t.Errorf("ModelGeneric = %d, want the zero value", ModelGeneric)
	}
}

func TestModelAutoThroughDecode(t *testing.T) {
	p := &AVLPacket{CodecID: Codec8Extended, Records: []Record{{Timestamp: time.UnixMilli(0).UTC(), IO: []IOElement{{ID: 69, Value: []byte{1}}}}}}
	frame, err := p.Encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(frame, WithModel(ModelAuto))
	if err != nil {
		t.Fatal(err)
	}
	e := got.(*AVLPacket).Records[0].IO[0]
	if e.Param != ParamGNSSStatus || e.Source != MeaningAutoSecondary {
		t.Errorf("decoded %v %v", e.Param, e.Source)
	}
	got.(*AVLPacket).ApplyModel(ModelFMC640)
	if e := got.(*AVLPacket).Records[0].IO[0]; e.Source != MeaningGenericFallback {
		t.Errorf("reapplied with FMC640: %v", e.Source)
	}
}
