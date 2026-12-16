package teltonika

import (
	"errors"
	"math"
	"testing"
)

func TestGPSRoundTrip(t *testing.T) {
	// Longitude 0x209CCA80 = 547146368 from the wiki's coordinate example.
	in := mustHex(t, "209CCA80 F7B3ED6A FFF6 0168 0C 0023")
	g := decodeGPS(in)
	want := GPS{Longitude: 54.7146368, Latitude: -13.9203222, Altitude: -10, Angle: 360, Satellites: 12, Speed: 35}
	if g != want {
		t.Fatalf("decodeGPS = %+v, want %+v", g, want)
	}
	if g.Latitude >= 0 {
		t.Fatalf("latitude with the top bit set must be negative, got %v", g.Latitude)
	}
	out, err := appendGPS(nil, g)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != string(in) {
		t.Fatalf("appendGPS = % X, want % X", out, in)
	}
}

func TestGPSRoundTripExtremes(t *testing.T) {
	for _, hex := range []string{
		"7FFFFFFF 80000000 7FFF FFFF FF FFFF",
		"00000000 00000000 0000 0000 00 0000",
		"80000000 7FFFFFFF 8000 0001 01 0001",
	} {
		in := mustHex(t, hex)
		out, err := appendGPS(nil, decodeGPS(in))
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != string(in) {
			t.Errorf("round trip of %s gave % X", hex, out)
		}
	}
}

func TestAppendGPSErrors(t *testing.T) {
	for _, g := range []GPS{
		{Longitude: math.NaN()},
		{Latitude: math.Inf(1)},
		{Longitude: 300},
		{Latitude: -300},
	} {
		if _, err := appendGPS(nil, g); !errors.Is(err, ErrInvalidPacket) {
			t.Errorf("appendGPS(%+v) err = %v, want ErrInvalidPacket", g, err)
		}
	}
}
