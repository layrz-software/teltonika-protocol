package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestWorkedExampleIO132 pins the one documented fact about the bit numbering
// of the 8 byte Security State Flags (IO 132). The Car Sharing Solution and
// "Temperature tracking with BLE sensors" wiki pages decode
//
//	00 80 00 00 30 00 00 05  doors locked
//	00 80 00 00 00 00 00 05  doors unlocked
//
// as "count 28'th BIT from the back". The values differ in 0x30 of the fifth
// wire byte, which is wire bits 28 and 29 when bits are numbered from 0 at the
// least significant end of the big-endian value. Counting 1-based, the 28th bit
// would be index 27 (0x08 in that byte), which neither value has set, so the
// numbering is 0-based from the LSB, as in the real table of the wiki
// ("Security state Flags P2", byte 3 = 4th byte from the LSB: bit 28 "0x10 -
// car is closed", bit 29 "0x20 - car is closed by factory's remote control").
// On a real device IO 132 = 0x0000001000000001 has bit 0 set (CAN1 state).
func TestWorkedExampleIO132(t *testing.T) {
	locked := []byte{0x00, 0x80, 0x00, 0x00, 0x30, 0x00, 0x00, 0x05}
	unlocked := []byte{0x00, 0x80, 0x00, 0x00, 0x00, 0x00, 0x00, 0x05}
	set := func(v []byte, bit int) bool { return v[len(v)-1-bit/8]&(1<<(bit%8)) != 0 }
	var diff []int
	for bit := range 64 {
		if set(locked, bit) != set(unlocked, bit) {
			diff = append(diff, bit)
		}
	}
	if !reflect.DeepEqual(diff, []int{28, 29}) {
		t.Fatalf("differing bits = %v, want [28 29]", diff)
	}
	if !set(locked, 28) || set(unlocked, 28) {
		t.Error("bit 28 (0-based from the LSB) must be set when locked and clear when unlocked")
	}
	if set(locked, 27) || set(unlocked, 27) {
		t.Error("the 1-based reading (index 27) would not discriminate the two samples")
	}

	// The parsed table says the same: bits 28 and 29 of IO 132 mean "car is
	// closed", and they are the bits that differ between the samples.
	spec, _ := fixtureSpec(t)
	tbl := fixtureTable(t, spec, "Security state Flags P2")
	if !slices.Contains(tbl.IOs, 132) {
		t.Fatalf("table IOs = %v", tbl.IOs)
	}
	closed := map[int]FlagBit{}
	for _, b := range tbl.Bits {
		if strings.HasPrefix(b.Meaning, "car is closed") {
			closed[b.Bit] = b
		}
	}
	if len(closed) != 2 || closed[28].Mask != 0x10 || closed[29].Mask != 0x20 {
		t.Fatalf("car is closed bits = %+v", closed)
	}
	// Byte 0 is the least significant byte: wire byte index len-1-Byte.
	for bit, b := range closed {
		if got := locked[len(locked)-1-b.Byte] & byte(b.Mask); got != byte(b.Mask) { //nolint:gosec // mask is at most 0xFF
			t.Errorf("bit %d: locked byte %d has 0x%02X, mask 0x%02X not set", bit, b.Byte, got, b.Mask)
		}
		if got := unlocked[len(unlocked)-1-b.Byte] & byte(b.Mask); got != 0 { //nolint:gosec // mask is at most 0xFF
			t.Errorf("bit %d is set in the unlocked sample", bit)
		}
	}
}

func TestTitleFromHref(t *testing.T) {
	tests := map[string]string{
		"https://wiki.teltonika-gps.com/view/FMB120_CAN_adapters#Flags": "FMB120 CAN adapters",
		"/view/ECAN02": "ECAN02",
		"/index.php?title=CAN_Adapter_Flags&action=raw": "CAN Adapter Flags",
		"/view/Category:CAN_Trackers_%26_Adapters":      "",
		"#CAN_adapters_elements":                        "",
		"/view/A/B":                                     "",
		"https://example.com/x":                         "",
	}
	for in, want := range tests {
		if got := titleFromHref(in); got != want {
			t.Errorf("titleFromHref(%q) = %q, want %q", in, got, want)
		}
	}
}

// followWiki serves one page with links, for the -follow test.
func followWiki() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/view/FMB120_CAN_adapters"):
			say(w, `<html><body>
<a href="/view/FMB120_CAN_adapters#Flags">self</a>
<a href="/view/ECAN02_CAN_adapter">ECAN02</a>
<a href="/view/Missing_State_Flags">missing</a>
<a href="/view/FMB920_Teltonika_Data_Sending_Parameters_ID">params</a>
<a href="/view/Category:CAN_adapters">category</a>
<a href="/view/Random_page">random</a></body></html>`)
		case r.URL.Path == "/view/ECAN02_CAN_adapter":
			say(w, "<html><body>ecan</body></html>")
		case r.URL.Path == "/view/Extra_Flags":
			say(w, "<html><body>extra</body></html>")
		default:
			http.NotFound(w, r)
		}
	})
}

func TestFetchExtraTitlesAndFollow(t *testing.T) {
	srv := httptest.NewServer(followWiki())
	t.Cleanup(srv.Close)
	out := filepath.Join(t.TempDir(), "extra")
	if err := os.MkdirAll(out, 0o750); err != nil {
		t.Fatal(err)
	}
	pre := `{"source":"s","pages":[{"title":"Old","file":"Old.html","format":"html","source":"view"}]}`
	if err := os.WriteFile(filepath.Join(out, manifestName), []byte(pre), 0o600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	args := []string{"fetch-extra", "-api", srv.URL + "/api.php", "-out", out, "-delay", "0s", "-retries", "0", "-titles", "FMB120 CAN adapters, Extra Flags", "-follow"}
	if err := run(context.Background(), args, &buf); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	b, _ := os.ReadFile(filepath.Join(out, manifestName)) //nolint:gosec // test path
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, e := range m.Pages {
		files = append(files, e.File)
	}
	want := []string{"ECAN02_CAN_adapter.html", "Extra_Flags.html", "FMB120_CAN_adapters.html", "Old.html"}
	if !reflect.DeepEqual(files, want) {
		t.Errorf("manifest files = %v, want %v", files, want)
	}
	if !strings.Contains(buf.String(), "following 2 links") || !strings.Contains(buf.String(), "Missing State Flags: skipped (optional)") {
		t.Errorf("log:\n%s", buf.String())
	}
	buf.Reset()
	if err := run(context.Background(), []string{"fetch-extra", "-dry-run", "-follow", "-titles", "A,B"}, &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "/view/A\n") || !strings.Contains(buf.String(), "then every page linked") {
		t.Errorf("dry run:\n%s", buf.String())
	}
}

func TestFetchExtraFollowCap(t *testing.T) {
	var links strings.Builder
	for i := range maxFollow + 3 {
		links.WriteString(`<a href="/view/Flags_` + string(rune('A'+i%26)) + string(rune('a'+i/26)) + `">x</a>`)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/view/Root" {
			say(w, "<html><body>%s</body></html>", links.String())
			return
		}
		say(w, "<html><body>x</body></html>")
	}))
	t.Cleanup(srv.Close)
	c := testClient(srv, 0)
	var log bytes.Buffer
	now := time.Now
	if err := fetchExtraPages(context.Background(), c, []extraPage{{Title: "Root"}}, t.TempDir(), now, true, &log); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "fetching the first 25") {
		t.Errorf("log:\n%s", log.String())
	}
}

func TestHistoryRefusedMessage(t *testing.T) {
	api := newSearchServer(t, &searchWiki{denyRevs: true, denyHist: true})
	err := run(context.Background(), []string{"history", "-api", api, "-out", t.TempDir(), "-delay", "0s", "-retries", "0", "-pick", "largest"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "the wiki refuses page history to this client") {
		t.Errorf("err = %v", err)
	}
	// Explicit revisions are still downloaded.
	out := t.TempDir()
	var buf bytes.Buffer
	if err := run(context.Background(), []string{"history", "-api", api, "-out", out, "-delay", "0s", "-retries", "0", "-rev", "42", "-format", "wikitext"}, &buf); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	if _, err := os.Stat(filepath.Join(out, historyDirName, "FMB140_CAN_adapters_42.wikitext")); err != nil {
		t.Error(err)
	}
}
