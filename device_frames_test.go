package teltonika

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"sort"
	"testing"
	"time"
)

// The frames in testdata/anonymized_device_frames.hex come from real devices
// (Codec 8 Extended, from 4 to 51 IO elements per record). They keep the real
// structure; the position, the time, the cell identifiers and every value of 3
// bytes or more were replaced, see the header of that file.

// deviceEpoch is the time of the earliest record of every fixture.
var deviceEpoch = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

func deviceFrames(t *testing.T) map[string][]byte {
	t.Helper()
	m := loadHexFile(t, "testdata/anonymized_device_frames.hex")
	if len(m) != 8 {
		t.Fatalf("want 8 fixtures, got %d", len(m))
	}
	return m
}

func deviceFrame(t *testing.T, name string) []byte {
	t.Helper()
	b, ok := deviceFrames(t)[name]
	if !ok {
		t.Fatalf("unknown fixture %q", name)
	}
	return b
}

// deviceFrameNames returns the fixture names in a stable order.
func deviceFrameNames(t *testing.T) []string {
	t.Helper()
	var names []string
	for n := range deviceFrames(t) {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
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

// wantRecord is what Decode must return for one record of a fixture. The
// position is the same in all of them: latitude 10.1234567, longitude -20.7654321.
type wantRecord struct {
	offsetMS int64 // from deviceEpoch
	priority Priority
	event    uint16
	angle    uint16
	sats     uint8
	speed    uint16
	io       int
}

func TestDeviceFramesLayout(t *testing.T) {
	// Devices write the later record first; the 1 ms offset between the two
	// records of a frame is real and kept.
	want := map[string][]wantRecord{
		"device_codec8e_1": {{1, PriorityHigh, 236, 172, 12, 2, 23}, {0, PriorityHigh, 236, 172, 12, 2, 51}},
		"device_codec8e_2": {{0, PriorityLow, 0, 352, 19, 0, 47}},
		"device_codec8e_3": {{1, PriorityHigh, 236, 221, 14, 29, 25}, {0, PriorityHigh, 236, 221, 14, 29, 50}},
		"device_codec8e_4": {{1, PriorityHigh, 237, 215, 14, 13, 25}, {0, PriorityHigh, 237, 215, 14, 13, 50}},
		"device_codec8e_5": {{0, PriorityLow, 0, 318, 17, 0, 47}},
		"device_codec8e_6": {{0, PriorityLow, 0, 318, 18, 0, 31}},
		"device_codec8e_7": {{1, PriorityHigh, 236, 190, 15, 9, 4}, {0, PriorityHigh, 236, 190, 15, 9, 43}},
		"device_codec8e_8": {{1, PriorityHigh, 237, 228, 15, 34, 8}, {0, PriorityHigh, 237, 228, 15, 34, 44}},
	}
	for _, name := range deviceFrameNames(t) {
		t.Run(name, func(t *testing.T) {
			p, err := Decode(deviceFrame(t, name))
			if err != nil {
				t.Fatal(err)
			}
			a, ok := p.(*AVLPacket)
			if !ok || a.CodecID != Codec8Extended {
				t.Fatalf("got %T %v, want Codec 8 Extended", p, p.Codec())
			}
			if len(a.Records) != len(want[name]) {
				t.Fatalf("%d records, want %d", len(a.Records), len(want[name]))
			}
			for i, r := range a.Records {
				w := want[name][i]
				wantGPS := GPS{Longitude: -20.7654321, Latitude: 10.1234567, Altitude: 100, Angle: w.angle, Satellites: w.sats, Speed: w.speed}
				wantTime := deviceEpoch.Add(time.Duration(w.offsetMS) * time.Millisecond)
				if r.Priority != w.priority || r.EventID != w.event || r.GPS != wantGPS || !r.Timestamp.Equal(wantTime) || len(r.IO) != w.io {
					t.Errorf("record %d: priority %d, event %d, gps %+v, time %v, %d IO\nwant %+v", i, r.Priority, r.EventID, r.GPS, r.Timestamp, len(r.IO), w)
				}
			}
		})
	}
}

// TestDeviceFramesMatchPlatform checks readings that the platform reports as
// named fields for the same messages (Flespi JSON, supplied by the project owner).
// Only 1 and 2 byte values are checked: the larger ones were anonymized.
func TestDeviceFramesMatchPlatform(t *testing.T) {
	tests := []struct {
		frame  string
		record int
		io     uint16
		want   uint64
		field  string
	}{
		{"device_codec8e_1", 0, 108, 7101, "device.uptime.records.count"},
		{"device_codec8e_2", 0, 67, 4066, "battery.voltage 4.066 V"},
		{"device_codec8e_2", 0, 66, 12627, "external.powersource.voltage 12.627 V"},
		{"device_codec8e_2", 0, 21, 5, "gsm.signal.level 100 (5 bars)"},
		{"device_codec8e_5", 0, 67, 4057, "battery.voltage 4.057 V"},
		{"device_codec8e_5", 0, 66, 12605, "external.powersource.voltage 12.605 V"},
		{"device_codec8e_6", 0, 66, 27353, "external.powersource.voltage 27.353 V"},
		{"device_codec8e_6", 0, 21, 4, "gsm.signal.level 80 (4 bars)"},
		{"device_codec8e_6", 0, 239, 1, "engine.ignition.status true"},
		{"device_codec8e_7", 1, 66, 26598, "external.powersource.voltage 26.598 V"},
		{"device_codec8e_7", 1, 21, 5, "gsm.signal.level 100 (5 bars)"},
		{"device_codec8e_7", 1, 239, 1, "engine.ignition.status true"},
	}
	for _, tt := range tests {
		t.Run(tt.frame+"/"+tt.field, func(t *testing.T) {
			p, err := Decode(deviceFrame(t, tt.frame))
			if err != nil {
				t.Fatal(err)
			}
			if got := ioValue(t, p.(*AVLPacket).Records[tt.record], tt.io); got != tt.want {
				t.Fatalf("IO %d = %d, want %d (%s)", tt.io, got, tt.want, tt.field)
			}
		})
	}
}

// The platform reports position.speed 7 for the second record of
// device_codec8e_7, which is IO 24 (GNSS speed), not the speed of the GPS
// element (9). Decode exposes both and does not pick one.
func TestDeviceFramesGPSSpeedDiffersFromIO24(t *testing.T) {
	p, err := Decode(deviceFrame(t, "device_codec8e_7"))
	if err != nil {
		t.Fatal(err)
	}
	rec := p.(*AVLPacket).Records[1]
	if rec.GPS.Speed != 9 || ioValue(t, rec, 24) != 7 {
		t.Fatalf("GPS speed %d, IO 24 = %d; want 9 and 7", rec.GPS.Speed, ioValue(t, rec, 24))
	}
}

// A guard for the fixtures: they must not regain real values. Every value of
// 3 bytes or more, and IO 206 (the location area code), has to be the IO ID as a
// big-endian number.
func TestDeviceFramesAreAnonymized(t *testing.T) {
	for _, name := range deviceFrameNames(t) {
		p, err := Decode(deviceFrame(t, name))
		if err != nil {
			t.Fatal(err)
		}
		for i, r := range p.(*AVLPacket).Records {
			for _, e := range r.IO {
				if len(e.Value) < 3 && e.ID != 206 {
					continue
				}
				want := make([]byte, len(e.Value))
				binary.BigEndian.PutUint16(want[len(want)-2:], e.ID)
				if !bytes.Equal(e.Value, want) {
					t.Errorf("%s record %d: IO %d holds %X, want %X", name, i, e.ID, e.Value, want)
				}
			}
			if r.GPS.Latitude != 10.1234567 || r.GPS.Longitude != -20.7654321 || r.GPS.Altitude != 100 {
				t.Errorf("%s record %d: position %+v is not the synthetic one", name, i, r.GPS)
			}
		}
	}
}

func TestDeviceFramesRoundTripAndStream(t *testing.T) {
	names := deviceFrameNames(t)
	var stream []byte
	for _, name := range names {
		frame := deviceFrame(t, name)
		p, err := Decode(frame)
		if err != nil {
			t.Fatal(err)
		}
		out, err := p.Encode()
		if err != nil || !bytes.Equal(out, frame) {
			t.Fatalf("%s: re-encoded frame differs (err %v)\n got %X\nwant %X", name, err, out, frame)
		}
		stream = append(stream, frame...)
	}

	// All the frames back to back, as they arrive on one TCP connection.
	sc := bufio.NewScanner(bytes.NewReader(stream))
	sc.Buffer(make([]byte, 0, 512), DefaultMaxFrame)
	sc.Split(NewFramer(DefaultMaxFrame).SplitFunc())
	var got [][]byte
	for sc.Scan() {
		got = append(got, append([]byte(nil), sc.Bytes()...))
	}
	if err := sc.Err(); err != nil || len(got) != len(names) {
		t.Fatalf("framer returned %d frames, want %d (err %v)", len(got), len(names), err)
	}
	for i, name := range names {
		if !bytes.Equal(got[i], deviceFrame(t, name)) {
			t.Errorf("frame %d of the stream is not %s", i, name)
		}
	}
}
