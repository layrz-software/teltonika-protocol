package teltonika

import (
	"errors"
	"strings"
	"testing"
)

func TestNewCommand(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		wantErr bool
	}{
		{"plain", "getinfo", false},
		{"with arguments", "setparam 2001:internet;2002:", false},
		{"empty", "", true},
		{"blank", "   ", true},
		{"newline", "getinfo\n", true},
		{"non ascii", "getinfo\u00e9", true},
		{"delete char", "get\x7finfo", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := NewCommand(tc.text)
			if tc.wantErr {
				if !errors.Is(err, ErrBadValue) {
					t.Fatalf("err = %v, want ErrBadValue", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.CodecID != Codec12 || p.Quantity != 1 || p.Type != TypeCommand || string(p.Payload) != tc.text {
				t.Errorf("unexpected packet %+v", p)
			}
		})
	}
}

func TestNewCommandIMEI(t *testing.T) {
	p, err := NewCommandIMEI(testIMEI, "getinfo")
	if err != nil {
		t.Fatal(err)
	}
	if p.CodecID != Codec14 || p.IMEI != testIMEI || p.Type != TypeCommand || p.Quantity != 1 {
		t.Errorf("unexpected packet %+v", p)
	}
	for _, imei := range []string{"", "123", "35209308145225X", testIMEI + "0"} {
		if _, err := NewCommandIMEI(imei, "getinfo"); !errors.Is(err, ErrBadIMEI) {
			t.Errorf("imei %q: err = %v, want ErrBadIMEI", imei, err)
		}
	}
	if _, err := NewCommandIMEI(testIMEI, ""); !errors.Is(err, ErrBadValue) {
		t.Errorf("empty text: err = %v", err)
	}
}

// roundTrip encodes p and decodes the frame back.
func roundTrip(t *testing.T, p *GPRSPacket) *GPRSPacket {
	t.Helper()
	frame, err := p.Encode()
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	d, err := Decode(frame)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	g, ok := d.(*GPRSPacket)
	if !ok {
		t.Fatalf("got %T", d)
	}
	return g
}

func TestCommandRoundTrip(t *testing.T) {
	const text = "setparam 2001:internet;2002:"
	t.Run("codec 12", func(t *testing.T) {
		p, err := NewCommand(text)
		if err != nil {
			t.Fatal(err)
		}
		g := roundTrip(t, p)
		if g.CodecID != Codec12 || g.Type != TypeCommand || string(g.Payload) != text {
			t.Errorf("unexpected %+v", g)
		}
	})
	t.Run("codec 14", func(t *testing.T) {
		p, err := NewCommandIMEI(testIMEI, text)
		if err != nil {
			t.Fatal(err)
		}
		g := roundTrip(t, p)
		if g.CodecID != Codec14 || g.IMEI != testIMEI || string(g.Payload) != text {
			t.Errorf("unexpected %+v", g)
		}
	})
}

func TestResponseText(t *testing.T) {
	tests := []struct {
		name    string
		p       *GPRSPacket
		want    string
		wantErr error
	}{
		{"codec 12 response", &GPRSPacket{CodecID: Codec12, Type: TypeResponse, Payload: []byte("DOUT1:1")}, "DOUT1:1", nil},
		{"codec 14 response", &GPRSPacket{CodecID: Codec14, Type: TypeResponse, IMEI: testIMEI, Payload: []byte("ok")}, "ok", nil},
		{"nack", &GPRSPacket{CodecID: Codec14, Type: TypeNAck, IMEI: testIMEI}, "", ErrCommandNAck},
		{"command is not a response", &GPRSPacket{CodecID: Codec12, Type: TypeCommand, Payload: []byte("getinfo")}, "", ErrInvalidPacket},
		{"nil", nil, "", ErrInvalidPacket},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResponseText(tc.p)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("text = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResponseTextDecodedFrame(t *testing.T) {
	frame, err := (&GPRSPacket{CodecID: Codec12, Quantity: 1, Type: TypeResponse, Payload: []byte("Ver:1 Hw:FMC640")}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	d, err := Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	text, err := ResponseText(d.(*GPRSPacket))
	if err != nil || text != "Ver:1 Hw:FMC640" {
		t.Errorf("text = %q, err = %v", text, err)
	}
}

func TestBuildCommand(t *testing.T) {
	tests := []struct {
		name    string
		model   Model
		cmd     Command
		want    string
		wantErr error
	}{
		{"simple fmb", ModelFMB920, CmdGetInfo, "getinfo", nil},
		{"simple fmc640", ModelFMC640, CmdKLineCheck, "klinecheck", nil},
		{"suffix keeps colon", ModelFMC920, CmdAutoCalibrateGet, "auto_calibrate:get", nil},
		{"optional args bare", ModelFMC125, CmdBBRead, "bbread", nil},
		{"getimeiccid fmc640 needs none", ModelFMC640, CmdGetIMEICCID, "getimeiccid", nil},
		{"generic knows everything", ModelGeneric, CmdODInfo, "odinfo", nil},
		{"unsupported", ModelFMC640, CmdGGPS, "", ErrUnsupportedCommand},
		{"unsupported on fmb920", ModelFMB920, CmdLVCANHorn, "", ErrUnsupportedCommand},
		{"needs args", ModelFMB920, CmdReadIO, "", ErrBadValue},
		{"getimeiccid fmb needs args", ModelFMB920, CmdGetIMEICCID, "", ErrBadValue},
		{"getimeiccid generic needs args", ModelGeneric, CmdGetIMEICCID, "", ErrBadValue},
		{"unknown", ModelGeneric, "frobnicate", "", ErrBadValue},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := BuildCommand(tc.model, tc.cmd)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.CodecID != Codec12 || string(p.Payload) != tc.want {
				t.Errorf("unexpected packet %+v", p)
			}
			p14, err := BuildCommandIMEI(testIMEI, tc.model, tc.cmd)
			if err != nil {
				t.Fatal(err)
			}
			if g := roundTrip(t, p14); g.CodecID != Codec14 || string(g.Payload) != tc.want {
				t.Errorf("codec 14 round trip: %+v", g)
			}
		})
	}
	if _, err := BuildCommandIMEI("bad", ModelGeneric, CmdGetInfo); !errors.Is(err, ErrBadIMEI) {
		t.Errorf("bad imei: %v", err)
	}
	if _, err := BuildCommandIMEI(testIMEI, ModelFMC640, CmdGGPS); !errors.Is(err, ErrUnsupportedCommand) {
		t.Errorf("unsupported codec 14: %v", err)
	}
}

func TestEveryBareCommandEncodes(t *testing.T) {
	for _, model := range []Model{ModelFMC640, ModelFMC125, ModelFMB920, ModelGeneric} {
		for _, cmd := range model.Commands() {
			info, _ := Info(cmd)
			p, err := BuildCommand(model, cmd)
			if info.RequiresArgs(model) {
				if !errors.Is(err, ErrBadValue) {
					t.Errorf("%s/%s: err = %v, want ErrBadValue", model, cmd, err)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s/%s: %v", model, cmd, err)
				continue
			}
			if _, err := p.Encode(); err != nil {
				t.Errorf("%s/%s: encode: %v", model, cmd, err)
			}
			if strings.ContainsAny(string(p.Payload), " ") {
				t.Errorf("%s/%s: bare command has a space", model, cmd)
			}
		}
	}
}

func TestGetVerCommandStillWorks(t *testing.T) {
	p := NewGetVerCommand()
	if string(p.Payload) != GetVerCommandText || p.CodecID != Codec12 {
		t.Errorf("unexpected %+v", p)
	}
	if text, err := CommandText(ModelGeneric, CmdGetVer); err != nil || text != GetVerCommandText {
		t.Errorf("CommandText = %q, %v", text, err)
	}
}
