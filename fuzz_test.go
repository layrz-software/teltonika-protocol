package teltonika

import (
	"bytes"
	"reflect"
	"testing"
)

// FuzzDecode checks that Decode never panics, that whatever it accepts can be
// encoded again, and that the encoded (canonical) form is stable: it decodes
// and encodes back to the same bytes. A frame outside the canonical form, such
// as one whose Quantity fields differ, may come back different the first time.
func FuzzDecode(f *testing.F) {
	for _, frame := range vectors(f) {
		f.Add(frame)
	}
	for _, frame := range loadHexFile(f, "testdata/anonymized_device_frames.hex") {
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
		// Encode writes the canonical form: it counts Quantity twice, treats 0 as 1
		// and groups IO values by size. A frame outside that form may therefore
		// come back different, but the canonical form itself must be stable.
		again, err := Decode(out)
		if err != nil {
			t.Fatalf("re-encoded packet does not decode: %v\nframe %x\nout   %x", err, frame, out)
		}
		canonical, err := again.Encode()
		if err != nil || !bytes.Equal(canonical, out) {
			t.Fatalf("encoding is not stable: %v\n got %x\nwant %x", err, canonical, out)
		}
		third, err := Decode(canonical)
		if err != nil || !reflect.DeepEqual(again, third) {
			t.Fatalf("canonical form does not round trip: %v\n got %+v\nwant %+v", err, third, again)
		}
	})
}

// FuzzFramer checks that Framer.Split never panics, never claims more bytes than
// it was given and only returns tokens that start like a data frame.
func FuzzFramer(f *testing.F) {
	for _, frame := range vectors(f) {
		f.Add(frame, false)
		f.Add(frame[:len(frame)/2], true)
	}
	f.Add([]byte{0, 0, 0}, true)
	f.Fuzz(func(t *testing.T, data []byte, atEOF bool) {
		fr := NewFramer(DefaultMaxFrame)
		adv, tok, err := fr.Split(data, atEOF)
		if err != nil {
			if adv != 0 || tok != nil {
				t.Fatalf("error with progress: %d, %v, %v", adv, tok, err)
			}
			return
		}
		if adv < 0 || adv > len(data) {
			t.Fatalf("advance %d out of range for %d bytes", adv, len(data))
		}
		if tok == nil {
			return
		}
		if !bytes.Equal(tok, data[:adv]) || len(tok) < headerLen+minBodyLen+crcLen || !bytes.Equal(tok[:preambleLen], make([]byte, preambleLen)) {
			t.Fatalf("bad token % X for % X", tok, data)
		}
	})
}
