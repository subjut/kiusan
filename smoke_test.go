package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"golang.org/x/net/html"

	"github.com/subjut/kiusan/store"
)

// staticDir is the absolute path of the template dir, resolved once before
// any test chdirs into its temp dir.
var staticDir string

func TestMain(m *testing.M) {
	abs, err := filepath.Abs("static")
	if err != nil {
		fmt.Fprintln(os.Stderr, "resolving static dir:", err)
		os.Exit(1)
	}
	staticDir = abs
	os.Exit(m.Run())
}

// withStore opens a throwaway storage backend of the given kind under a
// fresh temp working directory and wires it into the package-level db, so
// the suites never touch the dev data files.
func withStore(t *testing.T, kind, dsn string) {
	t.Helper()

	t.Chdir(t.TempDir())
	st, err := store.Open(kind, dsn)
	if err != nil {
		t.Fatalf("opening %q store: %v", kind, err)
	}
	db = st
	// The app's runtime config is zero-valued in the tests (only main() runs
	// loadConfig); pin the finished-poll retention to the built-in default
	// so the rendered deletion dates match a production start.
	cfg.FinishedTTL = 6
	t.Cleanup(func() { _ = st.Close() })
}

func newTestApp(t *testing.T) *fiber.App {
	t.Helper()
	return newApp(staticDir)
}

// postForm submits a url-encoded body to /meet-form, like a browser does.
func postForm(t *testing.T, app *fiber.App, form string) (*http.Response, error) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/meet-form", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return app.Test(req)
}

// futureEnd returns a safely-future end date (now + 60 days) in the form
// the forms' enddate field takes. It re-derives on every call, so the
// suite never rots into the past (parseEndDate rejects past end dates),
// while the candidate slots stay fixed calendar dates — a slot may be in
// the past, an end date may not.
func futureEnd() string {
	return time.Now().AddDate(0, 0, 60).Format("2006-01-02")
}

// testEndDate is futureEnd plus the instant that end date maps to when
// stored — the end of the day in the poll's zone (see endOf) — so tests
// can assert the stored expiry without hardcoding a calendar date.
func testEndDate(loc *time.Location) (string, time.Time) {
	s := futureEnd()
	parsed, _ := time.Parse("2006-01-02", s)
	return s, endOf(parsed, loc)
}

// runSmokeSuite walks the request lifecycle in-process (no network): page
// rendering, static serving, the 404 fallthrough, and a full meeting
// create -> redirect -> read round trip.

func runSmokeSuite(t *testing.T) {

	// The poll's contact email only renders on the page while the mail

	// relay is configured (see TestMailHiddenWhileRelayOff for the

	// unconfigured side).

	withSMTPOn(t)

	app := newTestApp(t)

	body := func(r *http.Response) string {
		t.Helper()
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("reading body: %v", err)
		}
		return string(b)
	}

	get := func(path string) *http.Response {
		t.Helper()
		r, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		return r
	}

	// Pages render through the template engine (and carry the header's
	// locale dropdown on every page).
	r := get("/")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /: status %d", r.StatusCode)
	}
	home := body(r)
	if !strings.Contains(home, "kiusan") ||
		!strings.Contains(home, `id="locale"`) {
		t.Fatalf("GET /: body missing page content or the header locale dropdown")
	}
	// The footer carries the release version, compiled in from the VERSION
	// file (the single bump point) — assert it is on the page.
	if !strings.Contains(home, "v"+Version) {
		t.Fatalf("GET /: footer missing the release version %q", Version)
	}
	// The timezone select is rendered from data/timezones.txt (curated:
	// 1-2 zones per UTC offset per region, plus UTC). The assertion is
	// structural — the options must be inside the <select>, not loose text.
	// The header's locale <select> precedes the form's, so slice from the
	// timezone select to its own </select>.
	rf := get("/meet-form")
	if rf.StatusCode != http.StatusOK {
		t.Fatalf("GET /meet-form: status %d", rf.StatusCode)
	}
	fb := body(rf)
	if strings.Contains(fb, `data-i18n="form.cancel"`) {
		t.Fatalf("GET /meet-form: the create form must not carry a cancel link")
	}
	selStart := strings.Index(fb, `<select id="timezone" name="timezone">`)
	if selStart < 0 {
		t.Fatalf("GET /meet-form: timezone <select> not found in body")
	}
	relEnd := strings.Index(fb[selStart:], "</select>")
	if relEnd < 0 {
		t.Fatalf("GET /meet-form: timezone </select> not found in body")
	}
	selEnd := selStart + relEnd
	// html/template escapes the labels' + signs as &#43; (attribute and text
	// context); unescape so the assertions can match the literal option
	// values and labels.
	sel := html.UnescapeString(fb[selStart:selEnd])
	for _, want := range []string{
		`<option value="Europe/Berlin">Europe/Berlin (UTC+1)</option>`,
		`<option value="America/New_York">America/New York (UTC-5)</option>`,
		`<option value="UTC">UTC</option>`,
	} {
		if !strings.Contains(sel, want) {
			t.Fatalf("GET /meet-form: timezone select missing %s", want)
		}
	}
	var names []string
	for _, o := range strings.Split(sel, `<option value="`)[1:] {
		names = append(names, o[:strings.Index(o, `">`)])
	}
	if len(names) == 0 {
		t.Fatalf("GET /meet-form: no timezone options rendered")
	}
	// The options render in alphabetical order (the labels carry the
	// standard offset, the values stay the IANA names).
	for k := 1; k < len(names); k++ {
		if names[k-1] >= names[k] {
			t.Fatalf("GET /meet-form: timezone options not alphabetical: %q before %q", names[k-1], names[k])
		}
	}

	// The SVG favicon, css and the self-hosted font from the static dir.
	if r := get("/logo.svg"); r.StatusCode != http.StatusOK {
		t.Fatalf("GET /logo.svg: status %d", r.StatusCode)
	}
	if r := get("/style.css"); r.StatusCode != http.StatusOK {
		t.Fatalf("GET /style.css: status %d", r.StatusCode)
	}
	fr := get("/InterVariable.woff2")
	if fr.StatusCode != http.StatusOK {
		t.Fatalf("GET /InterVariable.woff2: status %d", fr.StatusCode)
	}
	if fb := body(fr); len(fb) < 4 || fb[:4] != "wOF2" {
		t.Fatalf("GET /InterVariable.woff2: not a valid woff2 (%d bytes)", len(fb))
	}

	// Unknown paths (and unknown meetings) fall through the statics to the 404 handler.
	for _, p := range []string{"/definitely-missing", "/meet/not-created-by-anyone"} {
		if r := get(p); r.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s: expected 404, got %d", p, r.StatusCode)
		}
	}

	// Create a meeting via the form and read it back through the redirect.
	r, err := postForm(t, app, "title=Smoke+Meeting&email=smoke%40example.com&description=upgrade+check&timezone=Europe/Berlin&slot0=2026-11-01T10:00&slot1=2026-11-01T14:00&slot2=2026-11-02T10:00&slot3=2026-11-02T14:00")
	if err != nil {
		t.Fatalf("POST /meet-form: %v", err)
	}
	if r.StatusCode != 303 {
		t.Fatalf("POST /meet-form: expected 303, got %d", r.StatusCode)
	}
	loc := r.Header.Get("Location")
	if !strings.HasPrefix(loc, "/meet/") || len(loc) <= len("/meet/") {
		t.Fatalf("POST /meet-form: unexpected Location %q", loc)
	}

	mr := get(loc)
	if mr.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d", loc, mr.StatusCode)
	}
	mb := body(mr)
	for _, want := range []string{
		"Smoke Meeting",
		"smoke@example.com",
		`class="tz-name" data-base="Europe/Berlin">Europe/Berlin</span>`,
		`class="th-year" colspan="4"`,
		`class="th-date" colspan="2"`,
		`title="Sun 1 Nov 2026"`, "1 Nov\nSun",
		`title="Mon 2 Nov 2026"`, "2 Nov\nMon",
		`class="th-time"`, "10:00", "14:00",
	} {
		if !strings.Contains(mb, want) {
			t.Fatalf("GET %s: expected %q in body, got:\n%s", loc, want, mb)
		}
	}

	// The time sub-row's cells must sit inside their own <tr>: a stray
	// </tr> would orphan them and the browser would reflow the header.
	if regexp.MustCompile(`</tr>\s*<th class="th-time"`).MatchString(mb) {
		t.Fatalf("GET %s: time header cells orphaned from their <tr>", loc)
	}
	// The answers table is rectangular: every row spans the same number
	// of columns.
	tableShape(t, parsePage(t, mb))
}

// runFormPostSuite pins the form contract: which submissions create a
// meeting (303) and which the handler rejects (400), including the
// month/day layout trap.
func runFormPostSuite(t *testing.T) {
	app := newTestApp(t)

	tests := []struct {
		name       string
		form       string
		wantStatus int
		// when set, must appear in the response body
		wantBody string
	}{
		{"no title", "email=a%40b.c&description=d&slot0=2026-11-01", 400, "Title is required"},
		{"single date", "title=A&email=a%40b.c&description=d&slot0=2026-11-01", 303, ""},
		{"two dates", "title=A&email=a%40b.c&description=d&slot0=2026-11-01&slot1=2026-11-02", 303, ""},
		{"no dates", "title=A&email=a%40b.c&description=d", 400, "At least one date is required"},
		{"swapped month/day", "title=A&email=a%40b.c&description=d&slot0=01-11-2026", 400, "Invalid date"},
		{"two dates with two times", "title=A&email=a%40b.c&description=d&slot0=2026-11-01T10:00&slot1=2026-11-01T14:00&slot2=2026-11-02T10:00&slot3=2026-11-02T14:00", 303, ""},
		{"per-date times", "title=A&email=a%40b.c&description=d&slot0=2026-11-01T10:00&slot1=2026-11-02T14:00", 303, ""},
		{"bad time", "title=A&email=a%40b.c&description=d&slot0=2026-11-01T99:99", 400, "Invalid time"},
		{"bad timezone", "title=A&email=a%40b.c&description=d&slot0=2026-11-01&timezone=Not/AZone", 400, "Invalid timezone"},
		{"impossible day", "title=A&email=a%40b.c&description=d&slot0=2026-02-30", 400, "Invalid date"},
		{"malformed encoding", "title=A&email=a%40b.c&description=d&slot0=%E0%41", 400, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := postForm(t, app, tt.form)
			if err != nil {
				t.Fatalf("POST /meet-form: %v", err)
			}
			if r.StatusCode != tt.wantStatus {
				t.Fatalf("expected %d, got %d", tt.wantStatus, r.StatusCode)
			}
			if tt.wantBody != "" {
				b, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(b), tt.wantBody) {
					t.Fatalf("expected %q in body, got %q", tt.wantBody, string(b))
				}
			}
		})
	}
}

// TestHeaderLabelConsistency pins the date header's label format: every
// date renders with as many lines as the narrowest date column allows,
// so a poll mixing single-slot and multi-slot dates stays readable.
func TestHeaderLabelConsistency(t *testing.T) {
	withStore(t, store.BackendSQLite, "meetings.db")
	app := newTestApp(t)

	r, err := postForm(t, app, "title=Mixed&email=m%40example.com&description=d&timezone=Europe/Berlin&slot0=2026-11-01T10:00&slot1=2026-11-02T10:00&slot2=2026-11-02T14:00")
	if err != nil {
		t.Fatalf("POST /meet-form: %v", err)
	}
	if r.StatusCode != 303 {
		t.Fatalf("POST /meet-form: expected 303, got %d", r.StatusCode)
	}
	mr, err := app.Test(httptest.NewRequest(http.MethodGet, r.Header.Get("Location"), nil))
	if err != nil {
		t.Fatalf("GET meeting: %v", err)
	}
	b, _ := io.ReadAll(mr.Body)
	mb := string(b)
	// The single-slot 1 Nov (span 1) forces the three-line format on the
	// two-slot 2 Nov as well.
	for _, want := range []string{
		`class="th-date" colspan="1"`, `class="th-date" colspan="2"`,
		"1\nNov\nSun", "2\nNov\nMon",
	} {
		if !strings.Contains(mb, want) {
			t.Fatalf("GET meeting: expected %q in body, got:\n%s", want, mb)
		}
	}
	// The client-locale contract: the raw poll zone on the container and
	// each header cell carrying the UTC instant of its group's first slot
	// (Berlin is CET, UTC+1, in November), the label's line count, the
	// expiry instant, and the dropdown base name.
	for _, want := range []string{
		`data-tz="Europe/Berlin"`,
		`class="th-year" colspan="3" data-slot="2026-11-01T09:00Z`,
		`class="th-date" colspan="1" data-slot="2026-11-01T09:00Z" data-lines="3"`,
		`class="th-date" colspan="2" data-slot="2026-11-02T09:00Z" data-lines="3"`,
		`class="th-time" data-slot="2026-11-02T13:00Z"`,
		`class="tz-name" data-base="Europe/Berlin">Europe/Berlin</span>`,
		`class="f-date" data-slot=`, `data-style="medium"`,
	} {
		if !strings.Contains(mb, want) {
			t.Fatalf("GET meeting: expected %q in body, got:\n%s", want, mb)
		}
	}
}

// The smoke and form-post suites run on GORM-backed sqlite (the default,
// cgo-free), covering the storage end to end.

func TestSmokeSqlite(t *testing.T) {
	withStore(t, store.BackendSQLite, "meetings.db")
	runSmokeSuite(t)
}

func TestFormPostSqlite(t *testing.T) {
	withStore(t, store.BackendSQLite, "meetings.db")
	runFormPostSuite(t)
}

// TestThemeCookieContract pins the no-flash theme contract: the
// kiusan-theme cookie is rendered as a class on <html> (dark ->
// theme-dark, light -> theme-light, absent/invalid -> no class, the CSS
// media query then follows the system setting), and the header carries
// the theme toggle on every page.
func TestThemeCookieContract(t *testing.T) {
	withStore(t, store.BackendSQLite, "meetings.db")
	app := newTestApp(t)

	get := func(cookie string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		r, err := app.Test(req)
		if err != nil {
			t.Fatalf("GET /: %v", err)
		}
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}

	if fb := get(""); strings.Contains(fb, `<html lang="en" class=`) {
		t.Fatalf("GET / without a theme cookie: expected no class on <html>, got:\n%s", fb)
	}
	for cookie, want := range map[string]string{
		"kiusan-theme=dark":   `<html lang="en" class="theme-dark">`,
		"kiusan-theme=light":  `<html lang="en" class="theme-light">`,
		"kiusan-theme=broken": `<html lang="en">`,
	} {
		fb := get(cookie)
		if !strings.Contains(fb, want) {
			t.Fatalf("GET / with %s: expected %q in body, got:\n%s", cookie, want, fb)
		}
	}
	if fb := get("kiusan-theme=dark"); !strings.Contains(fb, `id="theme-toggle"`) {
		t.Fatalf("GET /: theme toggle button missing from the header")
	}
}

// TestRandomKey checks the key contract: exact length, URL-safe charset,
// and no collisions across samples.
func TestRandomKey(t *testing.T) {
	const samples = 200
	seen := make(map[string]struct{}, samples)
	for i := 0; i < samples; i++ {
		key, err := store.RandomKey(16)
		if err != nil {
			t.Fatalf("store.RandomKey(16): %v", err)
		}
		if len(key) != 16 {
			t.Fatalf("key length %d, want 16: %q", len(key), key)
		}
		for j, c := range key {
			if !strings.ContainsRune(store.URLSafeLetters, c) {
				t.Fatalf("byte %d of %q (%q) not in URLSafeLetters", j, key, c)
			}
		}
		if _, dup := seen[key]; dup {
			t.Fatalf("duplicate key generated: %q", key)
		}
		seen[key] = struct{}{}
	}
	for _, n := range []int{1, 5, 64, 256} {
		key, err := store.RandomKey(n)
		if err != nil {
			t.Fatalf("store.RandomKey(%d): %v", n, err)
		}
		if l := len(key); l != n {
			t.Fatalf("store.RandomKey(%d) returned length %d", n, l)
		}
	}
}
