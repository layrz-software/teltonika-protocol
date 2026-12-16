package teltonika

import (
	"errors"
	"testing"
)

// Anything Decode accepts must be encodable again, so a consumer can decode a
// frame, change it and send it back.

func TestDecodeRejectsTimestampBeyondInt64(t *testing.T) {
	record := func(ts string) string {
		// timestamp, priority, 15 bytes of GPS, event ID, total IO count and four group counts.
		return ts + " 00 " + "00 00 00 00 00 00 00 00 00 00 00 00 00 00 00" + " 00 00 00 00 00 00"
	}
	tests := []struct {
		name    string
		ts      string
		wantErr bool
	}{
		{"epoch", "00 00 00 00 00 00 00 00", false},
		{"largest int64", "7F FF FF FF FF FF FF FF", false},
		{"one past int64", "80 00 00 00 00 00 00 00", true},
		{"all ones", "FF FF FF FF FF FF FF FF", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := mustHex(t, "08 01 "+record(tt.ts)+" 01")
			frame, err := buildFrame(body)
			if err != nil {
				t.Fatal(err)
			}
			p, err := Decode(frame)
			if tt.wantErr {
				if !errors.Is(err, ErrBadValue) || !errors.Is(err, ErrBadData) {
					t.Fatalf("err = %v, want ErrBadValue", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.Encode(); err != nil {
				t.Fatalf("decoded packet does not encode: %v", err)
			}
		})
	}
}
