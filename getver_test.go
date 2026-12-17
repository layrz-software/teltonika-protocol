package teltonika

import (
	"errors"
	"reflect"
	"testing"
)

const wikiGetVerReply = "Ver:03.18.09_04 GPS:AXN_3.80_3333 Hw:FMB120 Mod:4 IMEI:352093081452251 Init:2018-11-22 7:13 Uptime:7517 MAC:001E42BA4F33 SPC:1(0) AXL:0 OBD:0 BL:1.10 BT:4"

func TestNewGetVerCommandRoundTrip(t *testing.T) {
	frame, err := NewGetVerCommand().Encode()
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	p, err := Decode(frame)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	g, ok := p.(*GPRSPacket)
	if !ok {
		t.Fatalf("got %T, want *GPRSPacket", p)
	}
	if g.CodecID != Codec12 || g.Type != TypeCommand || string(g.Payload) != "getver" {
		t.Errorf("unexpected packet %+v", g)
	}
}

func TestParseGetVer(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    DeviceInfo
		wantErr bool
	}{
		{
			name: "wiki example",
			in:   wikiGetVerReply,
			want: DeviceInfo{Firmware: "03.18.09_04", Hardware: "FMB120", IMEI: "352093081452251", Mod: "4", BL: "1.10"},
		},
		{
			name: "shuffled order and extra key",
			in:   "Mod:15 Foo:bar Hw:FMB920 Ver:03.27.07_04",
			want: DeviceInfo{Firmware: "03.27.07_04", Hardware: "FMB920", Mod: "15"},
		},
		{
			name: "missing keys",
			in:   "Hw:FMC130",
			want: DeviceInfo{Hardware: "FMC130"},
		},
		{
			name: "leading noise and padding",
			in:   "  junk Ver:1.0  Hw:FMB003 \r\n",
			want: DeviceInfo{Firmware: "1.0", Hardware: "FMB003"},
		},
		{
			name: "duplicate key keeps first",
			in:   "Hw:FMB920 Hw:FMB120",
			want: DeviceInfo{Hardware: "FMB920"},
		},
		{name: "empty value", in: "Ver: Hw:FMB920", want: DeviceInfo{Hardware: "FMB920"}},
		{name: "empty payload", in: "", wantErr: true},
		{name: "no pair", in: "hello world", wantErr: true},
		{name: "digit-led key is not a key", in: "7:13", wantErr: true},
		{name: "colon first", in: ":abc", wantErr: true},
		{name: "bad key char", in: "a-b:c", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseGetVer([]byte(tt.in))
			if tt.wantErr {
				if !errors.Is(err, ErrBadValue) {
					t.Fatalf("err = %v, want ErrBadValue", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseGetVer: %v", err)
			}
			raw := got.Raw
			got.Raw = nil
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
			if raw["Hw"] != tt.want.Hardware {
				t.Errorf("Raw[Hw] = %q", raw["Hw"])
			}
		})
	}
}

func TestParseGetVerRaw(t *testing.T) {
	got, err := ParseGetVer([]byte(wikiGetVerReply))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"Ver": "03.18.09_04", "GPS": "AXN_3.80_3333", "Hw": "FMB120", "Mod": "4",
		"IMEI": "352093081452251", "Init": "2018-11-22 7:13", "Uptime": "7517",
		"MAC": "001E42BA4F33", "SPC": "1(0)", "AXL": "0", "OBD": "0", "BL": "1.10", "BT": "4",
	}
	if !reflect.DeepEqual(got.Raw, want) {
		t.Errorf("Raw = %v, want %v", got.Raw, want)
	}
}

func TestGetVerResponseThroughCodec12(t *testing.T) {
	resp := &GPRSPacket{CodecID: Codec12, Quantity: 1, Type: TypeResponse, Payload: []byte(wikiGetVerReply)}
	frame, err := resp.Encode()
	if err != nil {
		t.Fatal(err)
	}
	p, err := Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	info, err := ParseGetVer(p.(*GPRSPacket).Payload)
	if err != nil || info.Hardware != "FMB120" {
		t.Fatalf("info = %+v, err = %v", info, err)
	}
}
