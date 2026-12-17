package teltonika

import (
	"sync"
	"testing"
	"time"
)

func TestGenericFallback(t *testing.T) {
	tests := []struct {
		name   string
		model  Model
		id     uint16
		hex    string
		param  Param
		source MeaningSource
	}{
		{"fmc150 lacks 132, 8 bytes fall back", ModelFMC150, 132, "0000000000000001", ParamSecurityStateFlags, MeaningGenericFallback},
		{"fmc150 lacks 123, 4 bytes fall back", ModelFMC150, 123, "00000001", ParamControlStateFlags, MeaningGenericFallback},
		{"fmc150 lacks 123, wrong size stays unknown", ModelFMC150, 123, "01", ParamUnknown, MeaningNone},
		{"fmc150 lacks 517, 8 bytes fall back", ModelFMC150, 517, "0000000000000001", ParamSecurityStateFlagsP4, MeaningGenericFallback},
		{"fmc640 lacks 263, falls back", ModelFMC640, 263, "01", ParamBtStatus, MeaningGenericFallback},
		{"fmc640 lacks 449, falls back", ModelFMC640, 449, "00000001", ParamIgnitionOnCounter, MeaningGenericFallback},
		{"fmc640 own row for 51 is kept", ModelFMC640, 51, "01", ParamDigitalOutput4, MeaningModel},
		{"own row with wrong size falls back to the generic row of that size", ModelFMC640, 51, "2710", ParamControlModuleVoltage, MeaningGenericFallback},
		{"own row with wrong size and no generic size match stays unknown", ModelFMC640, 51, "01020304", ParamUnknown, MeaningNone},
		{"listed id at another size becomes the generic meaning", ModelFMC640, 69, "01", ParamGNSSStatus, MeaningGenericFallback},
		{"listed id at its own size keeps the model row", ModelFMC640, 69, "0001", ParamDriver1CumulativeDrivingTime, MeaningModel},
		{"generic table row", ModelGeneric, 51, "2710", ParamControlModuleVoltage, MeaningModel},
		{"generic with wrong size is unknown", ModelGeneric, 51, "01", ParamUnknown, MeaningNone},
		{"generic never falls back", ModelGeneric, 65000, "01", ParamUnknown, MeaningNone},
		{"family sharing the generic table never falls back", ModelFMB920, 65000, "01", ParamUnknown, MeaningNone},
		{"id nobody describes stays unknown", ModelFMC150, 65000, "01", ParamUnknown, MeaningNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := apply(t, tt.model, tt.id, tt.hex)
			if got.Param != tt.param || got.Source != tt.source {
				t.Errorf("Param %v Source %v, want %v %v", got.Param, got.Source, tt.param, tt.source)
			}
			if (tt.param == ParamUnknown) != (got.Reading.Kind == ReadingNone) {
				t.Errorf("Param %v with Reading kind %v", got.Param, got.Reading.Kind)
			}
		})
	}
}

func TestFallbackRereadsOverPreviousSource(t *testing.T) {
	r := Record{IO: []IOElement{{ID: 132, Value: mustHex(t, "0000000000000001")}}}
	r.ApplyModel(ModelFMC150)
	if r.IO[0].Source != MeaningGenericFallback {
		t.Fatalf("source = %v", r.IO[0].Source)
	}
	r.ApplyModel(ModelFMB920)
	if r.IO[0].Source != MeaningModel {
		t.Errorf("after the generic model: %v", r.IO[0].Source)
	}
	r.ApplyModel(ModelFMB920)
	r.IO[0].Value = []byte{1}
	r.ApplyModel(ModelFMC150)
	if r.IO[0].Source != MeaningNone || r.IO[0].Param != ParamUnknown {
		t.Errorf("stale meaning kept: %v %v", r.IO[0].Source, r.IO[0].Param)
	}
}

func TestFallbackSkipsIDsTheFamilyDescribesWithoutConversion(t *testing.T) {
	fam := familyOf(ModelFMC150)
	saved := familyUnconverted[fam]
	familyUnconverted[fam] = []uint16{132}
	unconvOnce[fam] = sync.Once{}
	unconv[fam] = nil
	defer func() {
		familyUnconverted[fam] = saved
		unconvOnce[fam] = sync.Once{}
		unconv[fam] = nil
	}()
	got := apply(t, ModelFMC150, 132, "0000000000000001")
	if got.Param != ParamUnknown || got.Source != MeaningNone {
		t.Errorf("a described ID must not fall back: %v %v", got.Param, got.Source)
	}
}

func TestDecodeFallbackSource(t *testing.T) {
	pkt := &AVLPacket{CodecID: Codec8Extended, Records: []Record{{Timestamp: time.UnixMilli(0).UTC(), IO: []IOElement{{ID: 132, Value: mustHex(t, "0000000000000001")}}}}}
	frame, err := pkt.Encode()
	if err != nil {
		t.Fatal(err)
	}
	p, err := Decode(frame, WithModel(ModelFMC150))
	if err != nil {
		t.Fatal(err)
	}
	if got := p.(*AVLPacket).Records[0].IO[0].Source; got != MeaningGenericFallback {
		t.Errorf("source = %v", got)
	}
}

func TestMeaningSourceString(t *testing.T) {
	for s, want := range map[MeaningSource]string{
		MeaningNone: "none", MeaningModel: "model", MeaningGenericFallback: "generic_fallback",
		MeaningAutoPrimary: "auto_primary", MeaningAutoSecondary: "auto_secondary",
	} {
		if got := s.String(); got != want {
			t.Errorf("%d = %q, want %q", s, got, want)
		}
	}
}
