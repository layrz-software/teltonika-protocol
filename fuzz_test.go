package teltonika

import (
	"bytes"
	"encoding/hex"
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

// FuzzDecodeUDP checks that DecodeUDP never panics and that whatever it accepts
// encodes back to the same datagram (the UDP framing has a single form, so the
// bytes must match unless the AVL array itself has a non canonical form).
func FuzzDecodeUDP(f *testing.F) {
	wiki, _ := hex.DecodeString(wikiUDPCodec8)
	f.Add(wiki)
	f.Add(EncodeUDPChannelAck(1))
	f.Add(EncodeUDPAck(1, 2, 3))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, datagram []byte) {
		p, err := DecodeUDP(datagram)
		if err != nil {
			return
		}
		out, err := EncodeUDP(p)
		if err != nil {
			t.Fatalf("decoded datagram does not re-encode: %v", err)
		}
		again, err := DecodeUDP(out)
		if err != nil {
			t.Fatalf("re-encoded datagram does not decode: %v", err)
		}
		if !reflect.DeepEqual(p, again) {
			t.Fatalf("round trip differs:\n%+v\n%+v", p, again)
		}
	})
}

// FuzzDecodePositionSMS checks that DecodePositionSMS never panics and that
// what it accepts encodes to a canonical form that decodes to the same message.
func FuzzDecodePositionSMS(f *testing.F) {
	good, _ := hex.DecodeString(positionSMSVector)
	f.Add(good)
	f.Add([]byte{4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, tpud []byte) {
		s, err := DecodePositionSMS(tpud)
		if err != nil {
			return
		}
		out, err := EncodePositionSMS(s)
		if err != nil {
			t.Fatalf("decoded message does not re-encode: %v", err)
		}
		again, err := DecodePositionSMS(out)
		if err != nil || !reflect.DeepEqual(s, again) {
			t.Fatalf("round trip differs: %v\n%+v\n%+v", err, s, again)
		}
	})
}

// FuzzDecodeAVLSMS checks that DecodeAVLSMS never panics and that what it
// accepts re-encodes and decodes to the same message.
func FuzzDecodeAVLSMS(f *testing.F) {
	for _, frame := range vectors(f) {
		if body, err := splitFrame(frame); err == nil && Codec(body[0]).IsAVL() {
			f.Add(append(body[:len(body):len(body)], 0, 1, 0x40, 0x3a, 0x0f, 0x57, 0xcc, 0x47))
		}
	}
	f.Fuzz(func(t *testing.T, tpud []byte) {
		s, err := DecodeAVLSMS(tpud)
		if err != nil {
			return
		}
		out, err := EncodeAVLSMS(s)
		if err != nil {
			t.Fatalf("decoded message does not re-encode: %v", err)
		}
		again, err := DecodeAVLSMS(out)
		if err != nil || !reflect.DeepEqual(s, again) {
			t.Fatalf("round trip differs: %v", err)
		}
	})
}
