package teltonika

import (
	"bytes"
	"reflect"
	"testing"
)

// FuzzDecode checks that Decode never panics and that whatever it accepts can
// be encoded again and decodes to the same packet.
func FuzzDecode(f *testing.F) {
	for _, frame := range vectors(f) {
		f.Add(frame)
	}
	f.Add([]byte{})
	f.Add([]byte{0, 0, 0, 0, 0, 0, 0, 2, 0x08, 0x00, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, frame []byte) {
		p, err := Decode(frame)
		if err != nil {
			return
		}
		out, err := p.Encode()
		if err != nil {
			t.Fatalf("decoded packet does not re-encode: %v", err)
		}
		again, err := Decode(out)
		if err != nil {
			t.Fatalf("re-encoded packet does not decode: %v\nframe %x\nout   %x", err, frame, out)
		}
		if !reflect.DeepEqual(p, again) {
			t.Fatalf("round trip changed the packet\n got %+v\nwant %+v", again, p)
		}
		// A frame that is already in canonical form must come back byte-identical.
		if canonical, err := again.Encode(); err != nil || !bytes.Equal(canonical, out) {
			t.Fatalf("encoding is not stable: %v\n got %x\nwant %x", err, canonical, out)
		}
	})
}
