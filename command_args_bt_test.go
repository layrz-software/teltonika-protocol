package teltonika

import "testing"

func TestBluetoothAndKeys(t *testing.T) {
	runArgCases(t, []argCase{
		{"btgetlist 0", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BTGetList(0) }, "btgetlist 0", nil},
		{"btgetlist 3", ModelFMC125, func(b CommandBuilder) (string, error) { return b.BTGetList(3) }, "btgetlist 3", nil},
		{"btgetlist 4", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BTGetList(4) }, "", ErrBadValue},
		{"btvisible", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BTVisible(255) }, "btvisible 255", nil},
		{"btvisible zero", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BTVisible(0) }, "", ErrBadValue},
		{"btrelease bare", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BTRelease(0) }, "btrelease", nil},
		{"btrelease seconds", ModelGeneric, func(b CommandBuilder) (string, error) { return b.BTRelease(30) }, "btrelease 30", nil},
		{"btunpair all", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BTUnpair(BTUnpairAll) }, "btunpair all", nil},
		{"btunpair mac", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BTUnpair("00:1E:42:BA:4F:33") }, "btunpair 00:1E:42:BA:4F:33", nil},
		{"btunpair mac plain", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BTUnpair("001e42ba4f33") }, "btunpair 001e42ba4f33", nil},
		{"btunpair junk", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BTUnpair("everyone") }, "", ErrBadValue},
		{"btunpair short mac", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BTUnpair("00:1E:42") }, "", ErrBadValue},
		{"btunpair non hex", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BTUnpair("00:1E:42:BA:4F:ZZ") }, "", ErrBadValue},
		{"btunpair empty", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BTUnpair("") }, "", ErrBadValue},
		{"btgetlist unsupported", ModelFMC640, func(b CommandBuilder) (string, error) { return b.BTGetList(1) }, "", ErrUnsupportedCommand},
		{"setkey replace", ModelFMB920, func(b CommandBuilder) (string, error) { return b.SetKey("old1", "new1") }, "setkey old1 new1", nil},
		{"setkey add leaves a space", ModelFMB920, func(b CommandBuilder) (string, error) { return b.SetKey("", "new1") }, "setkey  new1", nil},
		{"setkey empty new", ModelFMB920, func(b CommandBuilder) (string, error) { return b.SetKey("old", "") }, "", ErrBadValue},
		{"setkey spaced key", ModelFMB920, func(b CommandBuilder) (string, error) { return b.SetKey("a b", "c") }, "", ErrBadValue},
		{"delkey", ModelFMC130, func(b CommandBuilder) (string, error) { return b.DelKey("old1") }, "delkey old1", nil},
		{"delkey empty", ModelFMB920, func(b CommandBuilder) (string, error) { return b.DelKey("") }, "", ErrBadValue},
		{"bbread bare", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BBRead(0) }, "bbread", nil},
		{"bbread count", ModelFMB920, func(b CommandBuilder) (string, error) { return b.BBRead(100) }, "bbread 100", nil},
		{"bbinfo bare", ModelGeneric, func(b CommandBuilder) (string, error) { return b.BBInfo(0) }, "bbinfo", nil},
		{"bbinfo count", ModelFMC920, func(b CommandBuilder) (string, error) { return b.BBInfo(5) }, "bbinfo 5", nil},
	})
}

func TestIsMAC(t *testing.T) {
	for s, want := range map[string]bool{
		"001E42BA4F33": true, "00:1E:42:BA:4F:33": true, "00:1E:42:BA:4F": false,
		"001E42BA4F3": false, "00:1E:42:BA:4F:3": false, "": false, "00-1E-42-BA-4F-33": false,
	} {
		if got := isMAC(s); got != want {
			t.Errorf("isMAC(%q) = %v, want %v", s, got, want)
		}
	}
}
