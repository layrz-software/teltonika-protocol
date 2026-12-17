package teltonika

import (
	"reflect"
	"strings"
	"testing"
)

// fmc640GetVerReply is a real FMC640 answer to "getver". It carries both "Hw:"
// (the model) and "HW:" (the hardware revision). Note the trailing space.
const fmc640GetVerReply = "Ver:01.02.28.Rev.06 IMEI:860264055536891 ID:33 BL:16.0A Modem:EG91EXGAR08A03M1G Hw:FMC640 HW:13 SPC:1(0) "

func TestParseGetVerFMC640(t *testing.T) {
	// The same reply with HW before Hw must give the same result: keys are
	// case-sensitive, so neither can shadow the other.
	swapped := "Ver:01.02.28.Rev.06 IMEI:860264055536891 ID:33 BL:16.0A Modem:EG91EXGAR08A03M1G HW:13 Hw:FMC640 SPC:1(0) "
	lower := strings.Replace(fmc640GetVerReply, "HW:13", "hw:13", 1)
	tests := []struct {
		name string
		in   string
		want DeviceInfo
	}{
		{
			name: "real reply, Hw before HW",
			in:   fmc640GetVerReply,
			want: DeviceInfo{
				Firmware: "01.02.28.Rev.06", Hardware: "FMC640", HardwareRevision: "13",
				IMEI: "860264055536891", Modem: "EG91EXGAR08A03M1G", ID: "33", BL: "16.0A",
			},
		},
		{
			name: "HW before Hw",
			in:   swapped,
			want: DeviceInfo{
				Firmware: "01.02.28.Rev.06", Hardware: "FMC640", HardwareRevision: "13",
				IMEI: "860264055536891", Modem: "EG91EXGAR08A03M1G", ID: "33", BL: "16.0A",
			},
		},
		{
			name: "lower case hw is a third key",
			in:   lower,
			want: DeviceInfo{
				Firmware: "01.02.28.Rev.06", Hardware: "FMC640",
				IMEI: "860264055536891", Modem: "EG91EXGAR08A03M1G", ID: "33", BL: "16.0A",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseGetVer([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			raw := got.Raw
			got.Raw = nil
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
			if raw["Hw"] != "FMC640" || raw["SPC"] != "1(0)" {
				t.Errorf("Raw keys lost: %v", raw)
			}
			if m, ok := got.Model(); !ok || m != ModelFMC640 {
				t.Errorf("Model() = %v, %v, want ModelFMC640", m, ok)
			}
		})
	}
}

func TestParseGetVerRawKeepsBothHardwareKeys(t *testing.T) {
	got, err := ParseGetVer([]byte(fmc640GetVerReply))
	if err != nil {
		t.Fatal(err)
	}
	if got.Raw["Hw"] != "FMC640" || got.Raw["HW"] != "13" {
		t.Errorf("Raw = %v", got.Raw)
	}
}

func TestDeviceInfoModelNeedsHw(t *testing.T) {
	// Only the revision key: the model is unknown, not "13".
	got, err := ParseGetVer([]byte("Ver:1 HW:13"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Hardware != "" || got.HardwareRevision != "13" {
		t.Fatalf("got %+v", got)
	}
	if m, ok := got.Model(); ok || m != ModelGeneric {
		t.Errorf("Model() = %v, %v, want ModelGeneric, false", m, ok)
	}
}
