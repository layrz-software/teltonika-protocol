package teltonika

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

// The frames in testdata/anonymized_device_frames.hex come from a real device
// (Codec 8 Extended, 23 to 51 IO elements per record, with the variable-size
// group). They keep the real structure; the position, the time and every value
// of 3 bytes or more were replaced, see the header of that file.

func deviceFrames(t *testing.T) (first, second []byte) {
	t.Helper()
	m := loadHexFile(t, "testdata/anonymized_device_frames.hex")
	first, second = m["device_codec8e_1"], m["device_codec8e_2"]
	if first == nil || second == nil || len(m) != 2 {
		t.Fatalf("want exactly device_codec8e_1 and device_codec8e_2, got %d entries", len(m))
	}
	return first, second
}

func ioValue(t *testing.T, rec Record, id uint16) uint64 {
	t.Helper()
	for _, e := range rec.IO {
		if e.ID == id {
			v, ok := e.Uint64()
			if !ok {
				t.Fatalf("IO %d has %d bytes, not a number", id, len(e.Value))
			}
			return v
		}
	}
	t.Fatalf("IO %d not found", id)
	return 0
}

func TestDeviceFramesDecode(t *testing.T) {
	first, second := deviceFrames(t)
	epoch := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	wantGPS := func(angle uint16, sats uint8, speed uint16) GPS {
		return GPS{Longitude: -20.7654321, Latitude: 10.1234567, Altitude: 100, Angle: angle, Satellites: sats, Speed: speed}
	}

	t.Run("two records", func(t *testing.T) {
		p, err := Decode(first)
		if err != nil {
			t.Fatal(err)
		}
		a := p.(*AVLPacket)
		if a.CodecID != Codec8Extended || len(a.Records) != 2 {
			t.Fatalf("codec %v with %d records", a.CodecID, len(a.Records))
		}
		// The device sends the later record first; the offset between them is kept.
		wantIO := []int{23, 51}
		wantTime := []time.Time{epoch.Add(time.Millisecond), epoch}
		for i, r := range a.Records {
			if r.Priority != PriorityHigh || r.EventID != 236 || r.GPS != wantGPS(172, 12, 2) {
				t.Errorf("record %d: priority %d, event %d, gps %+v", i, r.Priority, r.EventID, r.GPS)
			}
			if !r.Timestamp.Equal(wantTime[i]) || len(r.IO) != wantIO[i] {
				t.Errorf("record %d: time %v, %d IO; want %v, %d", i, r.Timestamp, len(r.IO), wantTime[i], wantIO[i])
			}
		}
		if got := ioValue(t, a.Records[0], 108); got != 7101 {
			t.Errorf("IO 108 = %d, want 7101", got)
		}
		// A 1-byte reading from the first fixed group.
		if got := ioValue(t, a.Records[1], 22); got != 1 {
			t.Errorf("IO 22 = %d, want 1", got)
		}
	})

	t.Run("one record", func(t *testing.T) {
		p, err := Decode(second)
		if err != nil {
			t.Fatal(err)
		}
		a := p.(*AVLPacket)
		if a.CodecID != Codec8Extended || len(a.Records) != 1 {
			t.Fatalf("codec %v with %d records", a.CodecID, len(a.Records))
		}
		r := a.Records[0]
		if r.Priority != PriorityLow || r.EventID != 0 || r.GPS != wantGPS(352, 19, 0) || !r.Timestamp.Equal(epoch) || len(r.IO) != 47 {
			t.Fatalf("record %+v", r)
		}
		// Readings that Flespi reports as battery.voltage (V*1000),
		// external.powersource.voltage (V*1000) and gsm.signal.level (bars).
		for id, want := range map[uint16]uint64{67: 4066, 66: 12627, 21: 5} {
			if got := ioValue(t, r, id); got != want {
				t.Errorf("IO %d = %d, want %d", id, got, want)
			}
		}
	})
}

// A guard for the fixtures: they must not regain real values. Every value of
// 3 bytes or more has to be the IO ID as a big-endian number.
func TestDeviceFramesAreAnonymized(t *testing.T) {
	first, second := deviceFrames(t)
	for name, frame := range map[string][]byte{"first": first, "second": second} {
		p, err := Decode(frame)
		if err != nil {
			t.Fatal(err)
		}
		for i, r := range p.(*AVLPacket).Records {
			for _, e := range r.IO {
				if len(e.Value) < 3 {
					continue
				}
				want := make([]byte, len(e.Value))
				binary.BigEndian.PutUint16(want[len(want)-2:], e.ID)
				if !bytes.Equal(e.Value, want) {
					t.Errorf("%s record %d: IO %d holds %X, want %X", name, i, e.ID, e.Value, want)
				}
			}
		}
	}
}

func TestDeviceFramesRoundTripAndStream(t *testing.T) {
	first, second := deviceFrames(t)
	for name, frame := range map[string][]byte{"first": first, "second": second} {
		p, err := Decode(frame)
		if err != nil {
			t.Fatal(err)
		}
		out, err := p.Encode()
		if err != nil || !bytes.Equal(out, frame) {
			t.Fatalf("%s: re-encoded frame differs (err %v)\n got %X\nwant %X", name, err, out, frame)
		}
	}

	// Both frames back to back, as they arrive on one TCP connection.
	sc := bufio.NewScanner(bytes.NewReader(append(append([]byte{}, first...), second...)))
	sc.Buffer(make([]byte, 0, 512), DefaultMaxFrame)
	sc.Split(NewFramer(DefaultMaxFrame).SplitFunc())
	var got [][]byte
	for sc.Scan() {
		got = append(got, append([]byte(nil), sc.Bytes()...))
	}
	if err := sc.Err(); err != nil || len(got) != 2 || !bytes.Equal(got[0], first) || !bytes.Equal(got[1], second) {
		t.Fatalf("framer returned %d frames (err %v)", len(got), err)
	}
}
