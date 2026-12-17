package teltonika

import (
	"bufio"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

// vectors loads testdata/wiki_vectors.hex: name -> frame bytes.
func vectors(t testing.TB) map[string][]byte {
	t.Helper()
	return loadHexFile(t, "testdata/wiki_vectors.hex")
}

// loadHexFile parses a file of "<name> <hex>" lines; '#' starts a comment.
func loadHexFile(t testing.TB, path string) map[string][]byte {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // test helper; callers pass fixed testdata paths
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	out := map[string][]byte{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 4096), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, h, ok := strings.Cut(line, " ")
		if !ok {
			t.Fatalf("bad vector line %q", line)
		}
		b, err := hex.DecodeString(strings.TrimSpace(h))
		if err != nil {
			t.Fatalf("vector %s: %v", name, err)
		}
		out[name] = b
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// vector returns one named wiki vector.
func vector(t testing.TB, name string) []byte {
	t.Helper()
	b, ok := vectors(t)[name]
	if !ok {
		t.Fatalf("unknown vector %q", name)
	}
	return b
}

// mustHex decodes a hex string or fails the test.
func mustHex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// stripMeaning clears Param and Reading of every IO element, leaving the wire
// data, so a decoded packet can be compared with one built by hand.
func stripMeaning(p *AVLPacket) {
	for i := range p.Records {
		for j := range p.Records[i].IO {
			p.Records[i].IO[j].Param = ParamUnknown
			p.Records[i].IO[j].Reading = Reading{}
			p.Records[i].IO[j].Source = MeaningNone
		}
	}
}
