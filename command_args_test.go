package teltonika

import (
	"errors"
	"strings"
	"testing"
)

// argCase is one table row of a typed builder test.
type argCase struct {
	name    string
	model   Model
	call    func(CommandBuilder) (string, error)
	want    string
	wantErr error
}

// runArgCases runs the rows, checks the text and that it frames in both codecs.
func runArgCases(t *testing.T, tests []argCase) {
	t.Helper()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.call(NewCommandBuilder(tc.model))
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v (text %q)", err, tc.wantErr, got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("text = %q, want %q", got, tc.want)
			}
			p12, err := NewCommand(got)
			if err != nil {
				t.Fatal(err)
			}
			if g := roundTrip(t, p12); string(g.Payload) != tc.want {
				t.Errorf("codec 12 payload %q", g.Payload)
			}
			p14, err := NewCommandIMEI(testIMEI, got)
			if err != nil {
				t.Fatal(err)
			}
			if g := roundTrip(t, p14); string(g.Payload) != tc.want || g.IMEI != testIMEI {
				t.Errorf("codec 14 payload %q", g.Payload)
			}
		})
	}
}

func TestReadIOAndParams(t *testing.T) {
	runArgCases(t, []argCase{
		{"readio fmb", ModelFMB920, func(b CommandBuilder) (string, error) { return b.ReadIO(66) }, "readio 66", nil},
		{"readio fmc640", ModelFMC640, func(b CommandBuilder) (string, error) { return b.ReadIO(65535) }, "readio 65535", nil},
		{"getparam fmb one", ModelFMC920, func(b CommandBuilder) (string, error) { return b.GetParam(2004) }, "getparam 2004", nil},
		{"getparam fmb three", ModelFMC125, func(b CommandBuilder) (string, error) { return b.GetParam(2004, 2005, 2006) }, "getparam 2004;2005;2006", nil},
		{"getparam fmb four", ModelFMC125, func(b CommandBuilder) (string, error) { return b.GetParam(1, 2, 3, 4) }, "", ErrBadValue},
		{"getparam none", ModelFMB920, func(b CommandBuilder) (string, error) { return b.GetParam() }, "", ErrBadValue},
		{"getparam fmc640 one", ModelFMC640, func(b CommandBuilder) (string, error) { return b.GetParam(2004) }, "getparam 2004", nil},
		{"getparam fmc640 two", ModelFMC640, func(b CommandBuilder) (string, error) { return b.GetParam(2004, 2005) }, "", ErrBadValue},
		{"getparam generic uses fmb", ModelGeneric, func(b CommandBuilder) (string, error) { return b.GetParam(2004, 2005) }, "getparam 2004;2005", nil},
		{"setparam one", ModelFMB920, func(b CommandBuilder) (string, error) {
			return b.SetParam(ParamValue{2001, "internet.example.com"})
		}, "setparam 2001:internet.example.com", nil},
		{"setparam empty value", ModelFMB920, func(b CommandBuilder) (string, error) {
			return b.SetParam(ParamValue{2002, ""}, ParamValue{2003, ""})
		}, "setparam 2002:;2003:", nil},
		{"setparam fmb many pairs", ModelFMC130, func(b CommandBuilder) (string, error) {
			return b.SetParam(ParamValue{1, "a"}, ParamValue{2, "b"}, ParamValue{3, "c"}, ParamValue{4, "d"})
		}, "setparam 1:a;2:b;3:c;4:d", nil},
		{"setparam fmc640 three", ModelFMC640, func(b CommandBuilder) (string, error) {
			return b.SetParam(ParamValue{1, "a"}, ParamValue{2, "b"}, ParamValue{3, "c"})
		}, "setparam 1:a;2:b;3:c", nil},
		{"setparam fmc640 four", ModelFMC640, func(b CommandBuilder) (string, error) {
			return b.SetParam(ParamValue{1, "a"}, ParamValue{2, "b"}, ParamValue{3, "c"}, ParamValue{4, "d"})
		}, "", ErrBadValue},
		{"setparam none", ModelFMB920, func(b CommandBuilder) (string, error) { return b.SetParam() }, "", ErrBadValue},
		{"setparam semicolon", ModelFMB920, func(b CommandBuilder) (string, error) { return b.SetParam(ParamValue{1, "a;2:b"}) }, "", ErrBadValue},
		{"setparam colon", ModelFMB920, func(b CommandBuilder) (string, error) { return b.SetParam(ParamValue{1, "a:b"}) }, "", ErrBadValue},
		{"setparam beyond the sms limit", ModelFMB920, func(b CommandBuilder) (string, error) {
			return b.SetParam(ParamValue{1, strings.Repeat("x", 200)})
		}, "setparam 1:" + strings.Repeat("x", 200), nil},
	})
}

func TestFlush(t *testing.T) {
	ok := FlushArgs{IMEI: testIMEI, APN: "internet", Login: "u", Password: "p", IP: "1.2.3.4", Port: 5027, Mode: FlushUDP}
	with := func(f func(*FlushArgs)) FlushArgs { a := ok; f(&a); return a }
	call := func(a FlushArgs) func(CommandBuilder) (string, error) {
		return func(b CommandBuilder) (string, error) { return b.Flush(a) }
	}
	runArgCases(t, []argCase{
		{"fmb udp", ModelFMB920, call(ok), "flush 352093081452251,internet,u,p,1.2.3.4,5027,1", nil},
		{"fmc640 tcp empty login", ModelFMC640, call(with(func(a *FlushArgs) { a.Login, a.Password, a.Mode = "", "", FlushTCP })),
			"flush 352093081452251,internet,,,1.2.3.4,5027,0", nil},
		{"bad imei", ModelFMB920, call(with(func(a *FlushArgs) { a.IMEI = "1" })), "", ErrBadIMEI},
		{"no apn", ModelFMB920, call(with(func(a *FlushArgs) { a.APN = "" })), "", ErrBadValue},
		{"no ip", ModelFMB920, call(with(func(a *FlushArgs) { a.IP = "" })), "", ErrBadValue},
		{"no port", ModelFMB920, call(with(func(a *FlushArgs) { a.Port = 0 })), "", ErrBadValue},
		{"bad mode", ModelFMB920, call(with(func(a *FlushArgs) { a.Mode = 2 })), "", ErrBadValue},
		{"comma in apn", ModelFMB920, call(with(func(a *FlushArgs) { a.APN = "a,b" })), "", ErrBadValue},
		{"comma in login", ModelFMB920, call(with(func(a *FlushArgs) { a.Login = "a,b" })), "", ErrBadValue},
		{"space in password", ModelFMB920, call(with(func(a *FlushArgs) { a.Password = "a b" })), "", ErrBadValue},
		{"comma in ip", ModelFMB920, call(with(func(a *FlushArgs) { a.IP = "1,2" })), "", ErrBadValue},
	})
}

func TestOdoSet(t *testing.T) {
	odo := func(m uint64) func(CommandBuilder) (string, error) {
		return func(b CommandBuilder) (string, error) { return b.OdoSet(m) }
	}
	runArgCases(t, []argCase{
		{"fmc640 meters", ModelFMC640, odo(123456), "odoset:123456", nil},
		{"fmc640 zero", ModelFMC640, odo(0), "odoset:0", nil},
		{"fmb kilometers", ModelFMB920, odo(123000), "odoset:123", nil},
		{"fmc125 kilometers", ModelFMC125, odo(5000), "odoset:5", nil},
		{"generic kilometers", ModelGeneric, odo(1000), "odoset:1", nil},
		{"fmb rejects precision loss", ModelFMB920, odo(123456), "", ErrBadValue},
		{"generic rejects precision loss", ModelGeneric, odo(1), "", ErrBadValue},
	})
}

func TestGetIMEICCID(t *testing.T) {
	g := func(n string) func(CommandBuilder) (string, error) {
		return func(b CommandBuilder) (string, error) { return b.GetIMEICCID(n) }
	}
	runArgCases(t, []argCase{
		{"fmb number", ModelFMB920, g("37069012345"), "getimeiccid 37069012345", nil},
		{"generic number", ModelGeneric, g("37069012345"), "getimeiccid 37069012345", nil},
		{"fmb missing", ModelFMB920, g(""), "", ErrBadValue},
		{"fmb plus sign", ModelFMB920, g("+37069012345"), "", ErrBadValue},
		{"fmb letters", ModelFMC125, g("37069abc345"), "", ErrBadValue},
		{"fmb too short", ModelFMB920, g("12345"), "", ErrBadValue},
		{"fmb too long", ModelFMB920, g("1234567890123456"), "", ErrBadValue},
		{"fmc640 no argument", ModelFMC640, g(""), "getimeiccid", nil},
		{"fmc640 rejects argument", ModelFMC640, g("37069012345"), "", ErrBadValue},
	})
}

func TestOnDemandTracking(t *testing.T) {
	o := func(m OnDemandMode) func(CommandBuilder) (string, error) {
		return func(b CommandBuilder) (string, error) { return b.OnDemandTracking(m) }
	}
	runArgCases(t, []argCase{
		{"stop", ModelFMB920, o(OnDemandStop), "on_demand_tracking0", nil},
		{"start", ModelFMC640, o(OnDemandStart), "on_demand_tracking1", nil},
		{"once", ModelGeneric, o(OnDemandOnce), "on_demand_tracking2", nil},
		{"invalid", ModelFMB920, o(3), "", ErrBadValue},
	})
}

func TestUnsupportedBuilders(t *testing.T) {
	b640 := NewCommandBuilder(ModelFMC640)
	b920 := NewCommandBuilder(ModelFMB920)
	b125 := NewCommandBuilder(ModelFMC125)
	checks := map[string]func() (string, error){
		"fmc640 setigndigout":       func() (string, error) { return b640.SetIgnDigOut([3]DigOutState{'0', '0', '0'}) },
		"fmc640 cleardigoutprio":    func() (string, error) { return b640.ClearDigOutPrio([3]bool{}) },
		"fmc640 btgetlist":          func() (string, error) { return b640.BTGetList(1) },
		"fmc640 setkey":             func() (string, error) { return b640.SetKey("", "k") },
		"fmc640 bbread":             func() (string, error) { return b640.BBRead(0) },
		"fmc640 obd get":            func() (string, error) { return b640.OBDOEMDataSourceGet(1) },
		"fmb920 lvcansetprog":       func() (string, error) { return b920.LVCANSetProg("123") },
		"fmb920 lvcanclear":         func() (string, error) { return b920.LVCANClear(0) },
		"fmc125 lvcansetting":       func() (string, error) { return b125.LVCANSettingGet(1) },
		"fmc125 lvcanclear bad arg": func() (string, error) { return b125.LVCANClear(9) },
	}
	for name, f := range checks {
		t.Run(name, func(t *testing.T) {
			_, err := f()
			want := ErrUnsupportedCommand
			if name == "fmc125 lvcanclear bad arg" {
				want = ErrBadValue // supported, so the argument check runs
			}
			if !errors.Is(err, want) {
				t.Errorf("err = %v, want %v", err, want)
			}
		})
	}
	if NewCommandBuilder(ModelFMC640).Model() != ModelFMC640 {
		t.Error("Model accessor")
	}
}
