package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	listPage1 = `{"batchcomplete":true,"continue":{"apcontinue":"FMB920_Z","continue":"-||"},"query":{"allpages":[
		{"pageid":1,"ns":0,"title":"FMB003 Teltonika Data Sending Parameters ID"},
		{"pageid":2,"ns":0,"title":"FMB120"},
		{"pageid":3,"ns":0,"title":"FMB120 Teltonika Data Sending Parameters ID"}]}}`
	listPage2 = `{"batchcomplete":true,"query":{"allpages":[
		{"pageid":4,"ns":0,"title":"FMB920 Teltonika Data Sending Parameters ID"},
		{"pageid":5,"ns":0,"title":"Teltonika Data Sending Parameters ID"},
		{"pageid":6,"ns":0,"title":"Teltonika Data Sending Protocols"}]}}`
)

// wikiPages maps a title (with spaces) to its canned revision and wikitext.
var wikiPages = map[string]struct {
	rev  int64
	text string
}{
	"FMB003 Teltonika Data Sending Parameters ID": {101, "{| class=\"wikitable\"\n|-\n| 1 || DIN1 || 1\n|}"},
	"FMB120 Teltonika Data Sending Parameters ID": {202, "== FMB120 ==\n| 16 || Total Odometer || 4"},
	"FMB920 Teltonika Data Sending Parameters ID": {303, "== FMB920 ==\n| 16 || Total Odometer || 4"},
}

// fakeWiki serves the canned wiki. A non-zero status makes that endpoint
// answer with it instead of its content.
type fakeWiki struct {
	mu         sync.Mutex
	rawStatus  int
	viewStatus int
	// viewMissing lists view titles (spaces) that answer 404.
	viewMissing map[string]bool
	infoStatus  int
	raw5xx      int    // the first N raw requests fail with 503
	rawBody     string // when set, raw answers with it instead of the page text
	agents      []string
	reqs        []string
}

func (f *fakeWiki) count(prefix string) int {
	n := 0
	for _, r := range f.reqs {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

func (f *fakeWiki) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.agents = append(f.agents, r.UserAgent())
	q := r.URL.Query()
	switch {
	case r.URL.Path == "/api.php" && q.Get("list") == "allpages" && q.Get("apcontinue") == "":
		f.reqs = append(f.reqs, "list")
		sayln(w, listPage1)
	case r.URL.Path == "/api.php" && q.Get("list") == "allpages":
		f.reqs = append(f.reqs, "list")
		sayln(w, listPage2)
	case r.URL.Path == "/api.php" && q.Get("prop") == "info":
		f.reqs = append(f.reqs, "info")
		if f.infoStatus != 0 {
			w.WriteHeader(f.infoStatus)
			return
		}
		p := wikiPages[q.Get("titles")]
		say(w, `{"query":{"pages":[{"title":%q,"lastrevid":%d}]}}`, q.Get("titles"), p.rev)
	case r.URL.Path == "/index.php" && q.Get("action") == "raw":
		f.reqs = append(f.reqs, "raw")
		if f.raw5xx > 0 {
			f.raw5xx--
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if f.rawStatus != 0 {
			w.WriteHeader(f.rawStatus)
			return
		}
		if f.rawBody != "" {
			sayln(w, f.rawBody)
			return
		}
		p, ok := wikiPages[strings.ReplaceAll(q.Get("title"), "_", " ")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		say(w, "%s", p.text)
	case strings.HasPrefix(r.URL.Path, "/view/"):
		f.reqs = append(f.reqs, "view")
		if f.viewStatus != 0 {
			w.WriteHeader(f.viewStatus)
			return
		}
		if f.viewMissing[strings.ReplaceAll(strings.TrimPrefix(r.URL.Path, "/view/"), "_", " ")] {
			http.NotFound(w, r)
			return
		}
		say(w, "<html><body>%s</body></html>", strings.TrimPrefix(r.URL.Path, "/view/"))
	default:
		http.NotFound(w, r)
	}
}

// testClient returns a client for srv that never really sleeps.
func testClient(srv *httptest.Server, retries int) *client {
	c := newClient(srv.URL+"/api.php", time.Second, retries)
	c.sleep = func(context.Context, time.Duration) error { return nil }
	return c
}

// runFetchAll runs fetchAll against fw and returns the manifest and output dir.
func runFetchAll(t *testing.T, fw *fakeWiki, retries int) (manifest, string, string, error) {
	t.Helper()
	return runFetchMode(t, fw, retries, modeAuto)
}

// runFetchMode is runFetchAll with an explicit -source mode.
func runFetchMode(t *testing.T, fw *fakeWiki, retries int, mode string) (manifest, string, string, error) {
	t.Helper()
	srv := httptest.NewServer(fw)
	defer srv.Close()
	out := filepath.Join(t.TempDir(), "wiki")
	now := time.Date(2026, 12, 17, 6, 0, 0, 0, time.UTC)
	var log bytes.Buffer
	err := fetchAll(context.Background(), testClient(srv, retries), out, mode, func() time.Time { return now }, &log)
	var m manifest
	if b, rerr := os.ReadFile(filepath.Join(out, manifestName)); rerr == nil { //nolint:gosec // test path
		if jerr := json.Unmarshal(b, &m); jerr != nil {
			t.Fatal(jerr)
		}
	}
	return m, out, log.String(), err
}

func TestFetchAllRaw(t *testing.T) {
	fw := &fakeWiki{raw5xx: 2}
	m, out, log, err := runFetchAll(t, fw, 3)
	if err != nil {
		t.Fatalf("fetchAll: %v\n%s", err, log)
	}
	if len(m.Pages) != 3 {
		t.Fatalf("manifest has %d pages, want 3", len(m.Pages))
	}
	now := time.Date(2026, 12, 17, 6, 0, 0, 0, time.UTC)
	for i, e := range m.Pages {
		want := wikiPages[e.Title]
		sum := sha256.Sum256([]byte(want.text))
		if e.RevisionID != want.rev || !e.FetchedAt.Equal(now) || e.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("page %d (%s): %+v", i, e.Title, e)
		}
		if e.Format != formatWikitext || e.Source != sourceRaw {
			t.Errorf("%s: format %q source %q", e.Title, e.Format, e.Source)
		}
		if wantFile := strings.ReplaceAll(e.Title, " ", "_") + ".wikitext"; e.File != wantFile {
			t.Errorf("file = %q, want %q", e.File, wantFile)
		}
		got, err := os.ReadFile(filepath.Join(out, e.File)) //nolint:gosec // test path
		if err != nil || string(got) != want.text {
			t.Errorf("%s: content = %q, err = %v", e.File, got, err)
		}
	}
	for _, ua := range fw.agents {
		if ua != userAgent {
			t.Fatalf("User-Agent = %q, want %q", ua, userAgent)
		}
	}
	// 3 pages, 2 retried 503s; the view page is never touched.
	if fw.count("raw") != 5 || fw.count("view") != 0 || fw.count("info") != 3 {
		t.Errorf("requests = %v", fw.reqs)
	}
	if !strings.Contains(log, "[3/3]") {
		t.Errorf("progress log missing: %q", log)
	}
}

func TestFetchAllRawDeniedFallsBackToView(t *testing.T) {
	fw := &fakeWiki{rawStatus: 403}
	m, out, log, err := runFetchAll(t, fw, 3)
	if err != nil {
		t.Fatalf("fetchAll: %v\n%s", err, log)
	}
	for _, e := range m.Pages {
		if e.Format != formatHTML || e.Source != sourceView || !strings.HasSuffix(e.File, ".html") {
			t.Errorf("%s: %+v", e.Title, e)
		}
		got, err := os.ReadFile(filepath.Join(out, e.File)) //nolint:gosec // test path
		if err != nil || !strings.Contains(string(got), strings.ReplaceAll(e.Title, " ", "_")) {
			t.Errorf("%s: %q, %v", e.File, got, err)
		}
		if e.RevisionID != wikiPages[e.Title].rev {
			t.Errorf("%s: rev %d", e.Title, e.RevisionID)
		}
	}
	// 403 is never retried, and the working source is remembered: raw is
	// tried only for the first page.
	if fw.count("raw") != 1 || fw.count("view") != 3 {
		t.Errorf("requests = %v", fw.reqs)
	}
	if !strings.Contains(log, "source view works") {
		t.Errorf("log lacks the source switch note: %q", log)
	}
}

func TestFetchAllInfoDeniedRecordsZero(t *testing.T) {
	fw := &fakeWiki{infoStatus: 403}
	m, _, log, err := runFetchAll(t, fw, 0)
	if err != nil {
		t.Fatalf("fetchAll: %v", err)
	}
	for _, e := range m.Pages {
		if e.RevisionID != 0 || e.SHA256 == "" {
			t.Errorf("%s: %+v", e.Title, e)
		}
	}
	if fw.count("info") != 1 {
		t.Errorf("info should be asked once after a refusal, requests = %v", fw.reqs)
	}
	if !strings.Contains(log, "revision_id 0") {
		t.Errorf("log lacks the revision warning: %q", log)
	}
}

func TestFetchAllEverythingDenied(t *testing.T) {
	fw := &fakeWiki{rawStatus: 403, viewStatus: 401}
	_, out, _, err := runFetchAll(t, fw, 3)
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{
		"every source failed", "index-raw", "view", "/index.php?action=raw&title=FMB003_Teltonika_Data_Sending_Parameters_ID",
		"/view/FMB003_Teltonika_Data_Sending_Parameters_ID", "HTTP 403", "HTTP 401",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q:\n%v", want, err)
		}
	}
	if _, serr := os.Stat(filepath.Join(out, manifestName)); !os.IsNotExist(serr) {
		t.Error("a failed fetch must not leave a manifest behind")
	}
}

func TestFetchAllGivesUp(t *testing.T) {
	fw := &fakeWiki{raw5xx: 100, viewStatus: 503}
	_, _, _, err := runFetchAll(t, fw, 1)
	if err == nil || !strings.Contains(err.Error(), "giving up after 2 attempts") {
		t.Fatalf("err = %v", err)
	}
}

func TestBackoffGrows(t *testing.T) {
	var waits []time.Duration
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		if hits <= 2 {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		sayln(w, `{}`)
	}))
	defer srv.Close()
	c := newClient(srv.URL, time.Second, 3)
	c.backoff = time.Second
	c.sleep = func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }
	var v map[string]any
	if err := c.getJSON(context.Background(), srv.URL, &v); err != nil {
		t.Fatal(err)
	}
	// Retry-After (7s) beats the 1s and 2s backoff.
	if len(waits) != 2 || waits[0] != 7*time.Second || waits[1] != 7*time.Second {
		t.Errorf("waits = %v", waits)
	}
}

func TestDelayBetweenRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { sayln(w, `{}`) }))
	defer srv.Close()
	var waits []time.Duration
	c := newClient(srv.URL, 250*time.Millisecond, 0)
	c.sleep = func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }
	var v map[string]any
	for range 3 {
		if err := c.getJSON(context.Background(), srv.URL, &v); err != nil {
			t.Fatal(err)
		}
	}
	if len(waits) != 2 || waits[0] != 250*time.Millisecond {
		t.Errorf("waits = %v, want two 250ms pauses", waits)
	}
}

func TestClientErrors(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{"not found", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) }, "HTTP 404"},
		{"bad json", func(w http.ResponseWriter, _ *http.Request) { sayln(w, "<html>") }, "decoding response"},
		{"api error", func(w http.ResponseWriter, _ *http.Request) {
			sayln(w, `{"error":{"code":"readapidenied","info":"nope"}}`)
		}, "readapidenied"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()
			_, err := listPages(context.Background(), testClient(srv, 0))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestEmptyBodyIsAFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer srv.Close()
	d, err := newDownloader(testClient(srv, 0), modeAuto, func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.fetch(context.Background(), "X Y")
	if err == nil || !strings.Contains(err.Error(), "empty content") {
		t.Fatalf("err = %v", err)
	}
}

func TestFetchAllNoPages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sayln(w, `{"query":{"allpages":[{"title":"Main Page"}]}}`)
	}))
	defer srv.Close()
	err := fetchAll(context.Background(), testClient(srv, 0), t.TempDir(), modeAuto, time.Now, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "no page ending in") {
		t.Fatalf("err = %v", err)
	}
}

func TestCancelledContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { sayln(w, `{}`) }))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var v map[string]any
	if err := newClient(srv.URL, 0, 0).getJSON(ctx, srv.URL, &v); err == nil {
		t.Fatal("want an error from a cancelled context")
	}
	c := newClient(srv.URL, time.Hour, 0)
	c.sent = 1
	if err := c.getJSON(ctx, srv.URL, &v); err == nil {
		t.Fatal("want sleep to abort on a cancelled context")
	}
}

func TestFileName(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"FMB920 Teltonika Data Sending Parameters ID", "FMB920_Teltonika_Data_Sending_Parameters_ID.wikitext", false},
		{"../evil", "", true},
		{"a/b", "", true},
		{"a\\b", "", true},
		{"..", "", true},
		{"", "", true},
	}
	for _, tt := range tests {
		got, err := fileName(tt.in, "wikitext")
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("fileName(%q) = %q, %v", tt.in, got, err)
		}
	}
}

func TestIsParameterPage(t *testing.T) {
	for title, want := range map[string]bool{
		"FMB920 Teltonika Data Sending Parameters ID": true,
		"FMB920_Teltonika_Data_Sending_Parameters_ID": true,
		"Teltonika Data Sending Parameters ID":        false,
		"Teltonika Data Sending Protocols":            false,
		"FMB920":                                      false,
	} {
		if got := isParameterPage(title); got != want {
			t.Errorf("isParameterPage(%q) = %v", title, got)
		}
	}
}

func TestRunDryRun(t *testing.T) {
	var out bytes.Buffer
	if err := run(context.Background(), []string{"fetch", "-dry-run"}, &out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{
		"https://wiki.teltonika-gps.com/api.php?action=query",
		"list=allpages",
		"https://wiki.teltonika-gps.com/index.php?action=raw&title=%3CTITLE%3E",
		"https://wiki.teltonika-gps.com/view/%3CTITLE%3E",
		"prop=info",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("dry run output lacks %q:\n%s", want, s)
		}
	}
}

func TestRunErrors(t *testing.T) {
	if err := run(context.Background(), nil, &bytes.Buffer{}); err == nil {
		t.Error("want usage error")
	}
	if err := run(context.Background(), []string{"fetch", "-nope"}, &bytes.Buffer{}); err == nil {
		t.Error("want flag error")
	}
}

func TestRunFetchEndToEnd(t *testing.T) {
	srv := httptest.NewServer(&fakeWiki{})
	defer srv.Close()
	out := filepath.Join(t.TempDir(), "w")
	args := []string{"fetch", "-api", srv.URL + "/api.php", "-out", out, "-delay", "0s", "-retries", "0"}
	if err := run(context.Background(), args, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, manifestName)); err != nil {
		t.Error(err)
	}
}

func TestFetchSourceView(t *testing.T) {
	fw := &fakeWiki{}
	m, _, _, err := runFetchMode(t, fw, 0, modeView)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range m.Pages {
		if e.Source != sourceView || e.Format != formatHTML || e.Template != "" {
			t.Errorf("%s: %+v", e.Title, e)
		}
	}
	if fw.count("raw") != 0 || fw.count("view") != 3 {
		t.Errorf("-source view must not touch raw: %v", fw.reqs)
	}
}

func TestFetchSourceRawDoesNotFallBack(t *testing.T) {
	fw := &fakeWiki{rawStatus: 403}
	_, _, _, err := runFetchMode(t, fw, 0, modeRaw)
	if err == nil || fw.count("view") != 0 {
		t.Fatalf("err = %v, requests = %v", err, fw.reqs)
	}
}

func TestFetchUnknownSource(t *testing.T) {
	if _, err := newDownloader(newClient("x", 0, 0), "nope", nil); err == nil {
		t.Error("want an error for an unknown source")
	}
	if err := run(context.Background(), []string{"fetch", "-dry-run", "-source", "nope"}, &bytes.Buffer{}); err == nil {
		t.Error("want an error for an unknown source in dry-run")
	}
}

func TestDryRunSourceView(t *testing.T) {
	var out bytes.Buffer
	if err := run(context.Background(), []string{"fetch", "-dry-run", "-source", "view"}, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "action=raw") || !strings.Contains(out.String(), "/view/") {
		t.Errorf("dry run for view:\n%s", out.String())
	}
}

func TestFetchRecordsTemplate(t *testing.T) {
	fw := &fakeWiki{rawBody: "{{Template:ATX Data Sending Parameters ID|model=ATM774}}"}
	m, _, _, err := runFetchAll(t, fw, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range m.Pages {
		if e.Template != "ATX Data Sending Parameters ID" || e.TemplateArgs["model"] != "ATM774" {
			t.Errorf("%s: %+v", e.Title, e)
		}
	}
}
