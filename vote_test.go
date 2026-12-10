package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/subjut/kiusan/database"
	"github.com/subjut/kiusan/store"
)

// postVoteForm submits a url-encoded body to /vote-form, like a browser does.
func postVoteForm(t *testing.T, app *fiber.App, form string) (*http.Response, error) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/vote-form", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return app.Test(req)
}

func TestVoteFormRender(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	// The email block (and the notify checkbox) renders only while the
	// relay is configured.
	withSMTPOn(t)
	app := newTestApp(t)

	r, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote-form", nil))
	if err != nil {
		t.Fatalf("GET /vote-form: %v", err)
	}
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /vote-form: status %d", r.StatusCode)
	}
	b, _ := io.ReadAll(r.Body)
	body := string(b)

	for _, want := range []string{
		`id="form"`,
		`name="title"`,
		`name="email"`,
		`name="description"`,
		`name="hide-users"`,
		`name="hide-totals"`,
		`name="single-choice"`,
		`name="must-answer"`,
		`name="votetype"`,
		`value="yes-no" checked`,
		`name="enddate"`,
		`id="choice-rows"`,
		`name="choice0"`,
		`id="add-choice"`,
		`id="choice-count"`,
		`src="/chooser.js"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET /vote-form: missing %q in body", want)
		}
	}
	if strings.Contains(body, `data-i18n="form.cancel"`) {
		t.Errorf("GET /vote-form: the create form must not carry a cancel link")
	}
}

func TestVoteFormCreate(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)

	form := url.Values{
		"title":       {"Team Dinner"},
		"email":       {"team@example.com"},
		"description": {"Pick a restaurant"},
		"choice0":     {"Pizza place"},
		"choice1":     {"Sushi bar"},
		"choice2":     {"Burger joint"},
		"votetype":    {"yes-no"},
		"enddate":     {futureEnd()},
	}.Encode()

	r, err := postVoteForm(t, app, form)
	if err != nil {
		t.Fatalf("POST /vote-form: %v", err)
	}
	if r.StatusCode != http.StatusSeeOther && r.StatusCode != http.StatusFound {
		t.Fatalf("POST /vote-form: status %d, want redirect", r.StatusCode)
	}
	loc := r.Header.Get("Location")
	if !strings.HasPrefix(loc, "/vote/") {
		t.Fatalf("POST /vote-form: redirect %q, want /vote/...", loc)
	}

	// Follow the redirect to the admin page (the vote page doesn't exist
	// yet, so just verify the redirect target is well-formed).
	key := strings.TrimPrefix(loc, "/vote/")
	if len(key) != 16 {
		t.Errorf("admin key %q: want 16 chars, got %d", key, len(key))
	}
}

func TestVoteFormValidation(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)

	cases := []struct {
		name string
		form string
	}{
		{"no choices", url.Values{
			"title": {"T"}, "email": {"e@e.com"}, "enddate": {futureEnd()},
		}.Encode()},
		{"title too long", url.Values{
			"title":   {strings.Repeat("a", 101)},
			"email":   {"e@e.com"},
			"choice0": {"A"},
			"enddate": {futureEnd()},
		}.Encode()},
		{"missing vote type", url.Values{
			"title": {"T"}, "email": {"e@e.com"},
			"choice0": {"A"}, "enddate": {futureEnd()},
		}.Encode()},
		{"invalid vote type", url.Values{
			"title": {"T"}, "email": {"e@e.com"},
			"choice0": {"A"}, "enddate": {futureEnd()}, "votetype": {"sometimes"},
		}.Encode()},
		{"single-choice with yes/maybe/no", url.Values{
			"title": {"T"}, "email": {"e@e.com"},
			"choice0": {"A"}, "enddate": {futureEnd()},
			"votetype": {"yes-maybe-no"}, "single-choice": {"true"},
		}.Encode()},
		{"single-choice with yes/no", url.Values{
			"title": {"T"}, "email": {"e@e.com"},
			"choice0": {"A"}, "enddate": {futureEnd()},
			"votetype": {"yes-no"}, "single-choice": {"true"},
		}.Encode()},
		{"must-answer with yes", url.Values{
			"title": {"T"}, "email": {"e@e.com"},
			"choice0": {"A"}, "enddate": {futureEnd()},
			"votetype": {"yes"}, "must-answer": {"true"},
		}.Encode()},
		{"single-choice with must-answer", url.Values{
			"title": {"T"}, "email": {"e@e.com"},
			"choice0": {"A"}, "enddate": {futureEnd()},
			"votetype": {"yes"}, "single-choice": {"true"}, "must-answer": {"true"},
		}.Encode()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, err := postVoteForm(t, app, tc.form)
			if err != nil {
				t.Fatalf("POST /vote-form: %v", err)
			}
			if r.StatusCode != http.StatusBadRequest {
				t.Fatalf("POST /vote-form (%s): status %d, want 400", tc.name, r.StatusCode)
			}
		})
	}
}

func TestVoteFormEdit(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	// The prefilled email input renders only while the relay is
	// configured.
	withSMTPOn(t)
	app := newTestApp(t)

	// Create a vote first.
	form := url.Values{
		"title":         {"Edit Test"},
		"email":         {"edit@example.com"},
		"description":   {"Testing edit"},
		"choice0":       {"Option A"},
		"choice1":       {"Option B"},
		"single-choice": {"true"},
		"votetype":      {"freetext"},
		"hide-users":    {"true"},
		"hide-totals":   {"true"},
		"enddate":       {futureEnd()},
	}.Encode()

	r, err := postVoteForm(t, app, form)
	if err != nil {
		t.Fatalf("POST /vote-form: %v", err)
	}
	loc := r.Header.Get("Location")
	adminKey := strings.TrimPrefix(loc, "/vote/")

	// Load the edit form.
	r2, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote-form/edit/"+adminKey, nil))
	if err != nil {
		t.Fatalf("GET /vote-form/edit/%s: %v", adminKey, err)
	}
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /vote-form/edit: status %d", r2.StatusCode)
	}
	b, _ := io.ReadAll(r2.Body)
	body := string(b)

	for _, want := range []string{
		`name="votekey" value="` + adminKey + `"`,
		`value="Edit Test"`,
		`value="edit@example.com"`,
		`value="Option A"`,
		`value="Option B"`,
		`name="single-choice" value="true" checked`,
		`value="freetext" checked`,
		`name="must-answer" value="true" disabled`,
		`name="hide-users" value="true" checked`,
		`name="hide-totals" value="true" checked`,
		`href="/vote/` + adminKey + `" data-i18n="form.cancel"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET /vote-form/edit: missing %q in body", want)
		}
	}
}

func TestVoteFormEditNotFound(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)

	r, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote-form/edit/nonexistentkey1234", nil))
	if err != nil {
		t.Fatalf("GET /vote-form/edit/unknown: %v", err)
	}
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /vote-form/edit/unknown: status %d, want 404", r.StatusCode)
	}
}

// createVote posts a vote form and returns both link keys (user, admin).
func createVote(t *testing.T, app *fiber.App, extra url.Values) (string, string) {
	t.Helper()
	form := url.Values{
		"title":    {"V"},
		"email":    {"v@e.com"},
		"choice0":  {"Option A"},
		"choice1":  {"Option B"},
		"votetype": {"yes-no"},
		"enddate":  {futureEnd()},
	}
	for k, v := range extra {
		form[k] = v
	}
	r, err := postVoteForm(t, app, form.Encode())
	if err != nil {
		t.Fatalf("POST /vote-form: %v", err)
	}
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST /vote-form: status %d", r.StatusCode)
	}
	adminKey := strings.TrimPrefix(r.Header.Get("Location"), "/vote/")
	v, err := db.GetVoteAdmin(adminKey)
	if err != nil {
		t.Fatalf("loading created vote: %v", err)
	}
	return v.Key, adminKey
}

// identityFromCookies extracts the minted vote identity cookie value.
func identityFromCookies(t *testing.T, r *http.Response, userKey string) string {
	t.Helper()
	for _, c := range r.Cookies() {
		if c.Name == "kiusan-"+userKey {
			return c.Value
		}
	}
	t.Fatalf("no identity cookie %q in response", "kiusan-"+userKey)
	return ""
}

// voteChoices loads a vote by its user key and returns its choices (ID +
// text).
func voteChoices(t *testing.T, userKey string) database.ChoiceList {
	t.Helper()
	v, err := db.GetVote(userKey)
	if err != nil {
		t.Fatalf("loading vote: %v", err)
	}
	return v.Choices
}

// submitAnswer posts one voter's answer to the vote and returns the
// response.
func submitAnswer(t *testing.T, app *fiber.App, userKey, identity string, form url.Values) *http.Response {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	r, err := app.Test(req)
	if err != nil {
		t.Fatalf("POST /vote/answer: %v", err)
	}
	return r
}

// answerVote loads the vote page (minting the identity cookie) and
// submits the voter's answer: the "a<ID>" marks or "n<ID>" notes under
// the exact form keys, plus the name and the CSRF token. It expects the
// 303.
func answerVote(t *testing.T, app *fiber.App, userKey, name string, answer map[string]string) {
	t.Helper()
	r, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	if err != nil {
		t.Fatalf("GET /vote: %v", err)
	}
	identity := identityFromCookies(t, r, userKey)
	form := url.Values{"name": {name}, "csrftoken": {csrfToken(identity)}}
	for k, v := range answer {
		form.Set(k, v)
	}
	if r2 := submitAnswer(t, app, userKey, identity, form); r2.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST /vote/answer: status %d", r2.StatusCode)
	}
}

// editVote posts a vote edit (the form with the votekey hidden field set):
// a minimal poll body and one choiceN row per entry, each entry optionally
// carrying the choiceID the edit form rendered. extra carries form fields
// that deviate from the stored vote (a type flip), and returns the saved
// vote.
func editVote(t *testing.T, app *fiber.App, adminKey string, rows []choiceRow, extra url.Values) *database.Vote {
	t.Helper()
	// The edit form pre-checks the mode fields from the stored vote — the
	// submission mirrors that.
	old, err := db.GetVoteAdmin(adminKey)
	if err != nil {
		t.Fatalf("loading vote for edit: %v", err)
	}
	form := url.Values{
		"title":   {"V"},
		"email":   {"v@e.com"},
		"enddate": {futureEnd()},
		"votekey": {adminKey},
	}
	form.Set("votetype", old.VoteType)
	if old.SingleChoice {
		form.Set("single-choice", "true")
	}
	if old.MustAnswer {
		form.Set("must-answer", "true")
	}
	if old.HideUsers {
		form.Set("hide-users", "true")
	}
	if old.HideTotals {
		form.Set("hide-totals", "true")
	}
	for k, v := range extra {
		form[k] = v
	}
	for i, r := range rows {
		form.Set("choice"+strconv.Itoa(i), r.text)
		if r.oldID != "" {
			form.Set("choiceID"+strconv.Itoa(i), r.oldID)
		}
		if r.image != "" {
			form.Set("choiceIMG"+strconv.Itoa(i), r.image)
		}
	}
	resp, err := postVoteForm(t, app, form.Encode())
	if err != nil {
		t.Fatalf("POST /vote-form (edit): %v", err)
	}
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST /vote-form (edit): status %d, want redirect", resp.StatusCode)
	}
	v, err := db.GetVoteAdmin(adminKey)
	if err != nil {
		t.Fatalf("loading edited vote: %v", err)
	}
	return v
}

func TestVotePageRender(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, adminKey := createVote(t, app, nil)

	// Admin view: links section, the yes/no mode label, the choice header,
	// the two-button mark stack, the legend.
	r, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+adminKey, nil))
	if err != nil {
		t.Fatalf("GET /vote/admin: %v", err)
	}
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /vote/admin: status %d", r.StatusCode)
	}
	b, _ := io.ReadAll(r.Body)
	body := string(b)
	for _, want := range []string{
		`class="th-choice">`,
		"Option A",
		"Option B",
		`vote.modeYesNo`,
		`class="legend"`,
		`class="links"`,
		`class="copybox"`,
		`class="mark mark-g"`,
		`class="mark mark-r"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET /vote/admin: missing %q", want)
		}
	}
	if strings.Contains(body, `class="mark mark-y"`) {
		t.Errorf("GET /vote/admin: a yes/no vote must not render the maybe button")
	}
	if got := strings.Count(body, `class="mark mark-g"`); got < 1 {
		t.Errorf("GET /vote/admin: expected mark-g buttons in the form row")
	}
	if got := strings.Count(body, `class="mark mark-r"`); got < 1 {
		t.Errorf("GET /vote/admin: expected mark-r buttons in the form row")
	}

	// User view: no links section, form row with the name input.
	r2, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	if err != nil {
		t.Fatalf("GET /vote/user: %v", err)
	}
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /vote/user: status %d", r2.StatusCode)
	}
	b2, _ := io.ReadAll(r2.Body)
	body2 := string(b2)
	if strings.Contains(body2, `class="links"`) {
		t.Errorf("GET /vote/user: the links section must not render")
	}
	if !strings.Contains(body2, `name="name"`) {
		t.Errorf("GET /vote/user: missing the name input")
	}

	// The meta line carries the end date and the auto-deletion date
	// (the open vote's end + the pinned retention, the vote carries no
	// closure stamp).
	v, err := db.GetVoteAdmin(adminKey)
	if err != nil {
		t.Fatalf("loading the created vote: %v", err)
	}
	for _, want := range []string{
		`data-i18n="meet.endsLabel"`,
		`data-i18n="meet.deletesLabel"`,
		`data-slot="` + slotKey(v.DeletionDate(cfg.FinishedTTL)) + `"`,
	} {
		if !strings.Contains(body2, want) {
			t.Errorf("GET /vote/user: meta line missing %q", want)
		}
	}

	// Unknown key: the gone page.
	r3, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/nonexistentkey1234", nil))
	if err != nil {
		t.Fatalf("GET /vote/unknown: %v", err)
	}
	if r3.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /vote/unknown: status %d, want 404", r3.StatusCode)
	}
}

func TestVoteAnswerRoundTrip(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, _ := createVote(t, app, nil)
	choices := voteChoices(t, userKey)

	// First page load mints the identity cookie.
	r, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	if err != nil {
		t.Fatalf("GET /vote: %v", err)
	}
	identity := identityFromCookies(t, r, userKey)

	form := url.Values{
		"name":              {"Ada"},
		"a" + choices[0].ID: {"y"},
		"csrftoken":         {csrfToken(identity)},
	}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	r2, err := app.Test(req)
	if err != nil {
		t.Fatalf("POST /vote/answer: %v", err)
	}
	if r2.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST /vote/answer: status %d, want redirect", r2.StatusCode)
	}

	v, err := db.GetVote(userKey)
	if err != nil {
		t.Fatalf("loading vote: %v", err)
	}
	if len(v.Answers) != 1 || v.Answers[0].Name != "Ada" {
		t.Fatalf("answers after submit: %+v", v.Answers)
	}
	if v.Answers[0].Marks[choices[0].ID] != "y" {
		t.Errorf("mark for %q: %q, want y", choices[0].Text, v.Answers[0].Marks[choices[0].ID])
	}
	if _, ok := v.Answers[0].Marks[choices[1].ID]; ok {
		t.Errorf("mark for %q: present, want absent (neutral)", choices[1].Text)
	}

	// The submitted row renders the glyph; the unmarked cell stays neutral.
	r3, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	if err != nil {
		t.Fatalf("GET /vote after answer: %v", err)
	}
	b3, _ := io.ReadAll(r3.Body)
	body3 := string(b3)
	if !strings.Contains(body3, "Ada") {
		t.Errorf("GET /vote after answer: missing the voter name")
	}
	if !strings.Contains(body3, `st-g`) {
		t.Errorf("GET /vote after answer: missing the green yes cell")
	}

	// No CSRF: rejected.
	reqBad := httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(url.Values{
		"name": {"Mallory"}, "a" + choices[0].ID: {"y"},
	}.Encode()))
	reqBad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqBad.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	r4, err := app.Test(reqBad)
	if err != nil {
		t.Fatalf("POST /vote/answer (no csrf): %v", err)
	}
	if r4.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /vote/answer (no csrf): status %d, want 401", r4.StatusCode)
	}
}

func TestVoteSingleChoice(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	// A single-choice vote is a yes vote: one yes-toggle per option, at
	// most one of them on.
	userKey, _ := createVote(t, app, url.Values{"votetype": {"yes"}, "single-choice": {"true"}})
	choices := voteChoices(t, userKey)

	r, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	if err != nil {
		t.Fatalf("GET /vote: %v", err)
	}
	body, _ := io.ReadAll(r.Body)
	s := string(body)
	// Only yes-toggles render — no no-button, no maybe button.
	if strings.Contains(s, `class="mark mark-r"`) {
		t.Errorf("single-choice vote: the no button must not render")
	}
	if strings.Contains(s, `class="mark mark-y"`) {
		t.Errorf("single-choice vote: the maybe button must not render")
	}
	// The yes legend offers nothing but a yes.
	if !strings.Contains(s, `vote.legendYes`) {
		t.Errorf("single-choice vote: missing the yes legend")
	}
	// Every form cell starts neutral.
	if !strings.Contains(s, `data-choice="`+choices[0].ID+`" data-status=""`) {
		t.Errorf("single-choice vote: form cells must start neutral")
	}

	identity := identityFromCookies(t, r, userKey)

	// Two yes: rejected server-side.
	formTwo := url.Values{
		"name": {"Two"}, "a" + choices[0].ID: {"y"}, "a" + choices[1].ID: {"y"}, "csrftoken": {csrfToken(identity)},
	}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(formTwo))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	if r2, _ := app.Test(req); r2.StatusCode != http.StatusBadRequest {
		t.Fatalf("two yes: status %d, want 400", r2.StatusCode)
	}

	// One yes, one empty: the empty one stays neutral (no stored no).
	formOne := url.Values{
		"name": {"Ada"}, "a" + choices[0].ID: {"y"}, "csrftoken": {csrfToken(identity)},
	}.Encode()
	req = httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(formOne))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	if r2, err := app.Test(req); err != nil || r2.StatusCode != http.StatusSeeOther {
		t.Fatalf("one yes: %v status %d", err, r2.StatusCode)
	}
	v, _ := db.GetVote(userKey)
	if v.Answers[0].Marks[choices[0].ID] != "y" {
		t.Errorf("yes mark: %v, want y", v.Answers[0].Marks)
	}
	if _, ok := v.Answers[0].Marks[choices[1].ID]; ok {
		t.Errorf("unvoted option: mark present, want neutral: %v", v.Answers[0].Marks)
	}

	// The submitted row shows the green yes and a neutral cell — no red no.
	r3, _ := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	b3, _ := io.ReadAll(r3.Body)
	s3 := string(b3)
	if !strings.Contains(s3, `st-g`) {
		t.Errorf("single-choice row: missing the green yes cell")
	}
	if strings.Contains(s3, `st-r`) {
		t.Errorf("single-choice row: the unvoted option must stay neutral, not red")
	}
}

func TestVoteFreeText(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, _ := createVote(t, app, url.Values{"votetype": {"freetext"}})
	choices := voteChoices(t, userKey)

	r, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	if err != nil {
		t.Fatalf("GET /vote: %v", err)
	}
	body, _ := io.ReadAll(r.Body)
	s := string(body)
	if !strings.Contains(s, `vote.modeFreeText`) {
		t.Errorf("free-text vote: missing the mode label")
	}
	if strings.Contains(s, `class="legend"`) {
		t.Errorf("free-text vote: the mark legend must not render")
	}
	if !strings.Contains(s, `name="n`+choices[0].ID+`" maxlength="150"`) {
		t.Errorf("free-text vote: missing the per-option text inputs")
	}

	identity := identityFromCookies(t, r, userKey)

	// One filled note (free-text without single-choice allows several).
	form := url.Values{
		"name": {"Ada"}, "n" + choices[0].ID: {"works for me"}, "csrftoken": {csrfToken(identity)},
	}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	if r2, err := app.Test(req); err != nil || r2.StatusCode != http.StatusSeeOther {
		t.Fatalf("free-text answer: %v status %d", err, r2.StatusCode)
	}
	v, _ := db.GetVote(userKey)
	if v.Answers[0].Notes[choices[0].ID] != "works for me" {
		t.Errorf("note for %q: %q", choices[0].Text, v.Answers[0].Notes[choices[0].ID])
	}

	// The note renders in the submitted row.
	r3, _ := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	b3, _ := io.ReadAll(r3.Body)
	if !strings.Contains(string(b3), "works for me") {
		t.Errorf("free-text row: missing the stored note")
	}

	// A note over 150 chars: rejected.
	long := make([]rune, 151)
	for i := range long {
		long[i] = 'a'
	}
	formLong := url.Values{
		"name": {"Ada"}, "n" + choices[0].ID: {string(long)}, "csrftoken": {csrfToken(identity)},
	}.Encode()
	req = httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(formLong))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	if r4, _ := app.Test(req); r4.StatusCode != http.StatusBadRequest {
		t.Fatalf("long note: status %d, want 400", r4.StatusCode)
	}
}

func TestVoteSingleChoiceFreeText(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, _ := createVote(t, app, url.Values{"votetype": {"freetext"}, "single-choice": {"true"}})
	choices := voteChoices(t, userKey)

	r, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	if err != nil {
		t.Fatalf("GET /vote: %v", err)
	}
	identity := identityFromCookies(t, r, userKey)

	// Two filled notes: rejected.
	formTwo := url.Values{
		"name": {"Two"}, "n" + choices[0].ID: {"a"}, "n" + choices[1].ID: {"b"}, "csrftoken": {csrfToken(identity)},
	}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(formTwo))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	if r2, _ := app.Test(req); r2.StatusCode != http.StatusBadRequest {
		t.Fatalf("two notes: status %d, want 400", r2.StatusCode)
	}

	// One note: stored; the unvoted option stays an empty cell (free-text
	// has no stored "no" to render).
	formOne := url.Values{
		"name": {"Ada"}, "n" + choices[0].ID: {"a"}, "csrftoken": {csrfToken(identity)},
	}.Encode()
	req = httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(formOne))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	if r2, err := app.Test(req); err != nil || r2.StatusCode != http.StatusSeeOther {
		t.Fatalf("one note: %v status %d", err, r2.StatusCode)
	}
	r3, _ := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	b3, _ := io.ReadAll(r3.Body)
	s3 := string(b3)
	if !strings.Contains(s3, "a") {
		t.Errorf("single-choice free-text row: missing the stored note")
	}
	if strings.Contains(s3, `st-r`) {
		t.Errorf("single-choice free-text row: the unvoted option must not render as no")
	}
}

func TestVoteEditOptionTextChanged(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, adminKey := createVote(t, app, nil)
	choices := voteChoices(t, userKey)

	// Yes to the first option, no to the second.
	answerVote(t, app, userKey, "Ada", map[string]string{
		"a" + choices[0].ID: "y",
		"a" + choices[1].ID: "n",
	})

	// Edit: change the first option's text (the row keeps the ID the form
	// rendered), leave the second untouched.
	edited := editVote(t, app, adminKey, []choiceRow{
		{text: "Option A2", oldID: choices[0].ID},
		{text: "Option B", oldID: choices[1].ID},
	}, nil)
	if edited.Choices[0].ID == choices[0].ID {
		t.Errorf("edited option kept its old ID")
	}
	if edited.Choices[1].ID != choices[1].ID {
		t.Errorf("unchanged option lost its ID")
	}
	if len(edited.Answers) != 1 {
		t.Fatalf("answers after edit: %+v", edited.Answers)
	}
	marks := edited.Answers[0].Marks
	if marks[edited.Choices[1].ID] != "n" {
		t.Errorf("unchanged option's answer lost: %v", marks)
	}
	if _, ok := marks[choices[0].ID]; ok {
		t.Errorf("edited option's answer survived: %v", marks)
	}
	if len(marks) != 1 {
		t.Errorf("unexpected marks after edit: %v", marks)
	}
}

// Enabling single-choice on a vote that already collects answers
// invalidates every multi-yes answer: the edit wipes all respondents
// (answers and their stored identities) so everyone starts from a fresh
// vote, and re-saving with the option already on keeps the new answers.
func TestVoteEditSingleChoiceWipesAnswers(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, adminKey := createVote(t, app, nil)
	choices := voteChoices(t, userKey)

	// Two voters, each yes to several options — valid in a plain yes/no vote.
	answerVote(t, app, userKey, "Ada", map[string]string{
		"a" + choices[0].ID: "y",
		"a" + choices[1].ID: "y",
	})
	answerVote(t, app, userKey, "Bob", map[string]string{
		"a" + choices[0].ID: "y",
	})
	before, err := db.GetVote(userKey)
	if err != nil {
		t.Fatalf("loading vote: %v", err)
	}
	if len(before.Answers) != 2 {
		t.Fatalf("answers before edit: %+v", before.Answers)
	}

	// Edit: enable single-choice (the form moves the type to yes along with it).
	edited := editVote(t, app, adminKey, []choiceRow{
		{text: "Option A", oldID: choices[0].ID},
		{text: "Option B", oldID: choices[1].ID},
	}, url.Values{
		"single-choice": {"true"},
		"votetype":      {"yes"},
	})
	if !edited.SingleChoice {
		t.Fatalf("single-choice not stored")
	}
	if len(edited.Answers) != 0 {
		t.Fatalf("wiping answers must remove every respondent (incl. stored identities): %+v", edited.Answers)
	}
	if edited.Key != userKey || edited.AdminKey != adminKey {
		t.Fatalf("wiping answers must keep both links: %q / %q", edited.Key, edited.AdminKey)
	}

	// Answering a wiped vote starts fresh: one single yes.
	answerVote(t, app, userKey, "Ada", map[string]string{
		"a" + choices[0].ID: "y",
	})

	// Re-saving with single-choice already on keeps the single answer.
	kept := editVote(t, app, adminKey, []choiceRow{
		{text: "Option A", oldID: choices[0].ID},
		{text: "Option B", oldID: choices[1].ID},
	}, nil)
	if len(kept.Answers) != 1 {
		t.Fatalf("re-save with single-choice already on must keep answers: %+v", kept.Answers)
	}
}

func TestVoteEditDeleteOptionKeepsAnswers(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, adminKey := createVote(t, app, url.Values{"votetype": {"yes-maybe-no"}})
	choices := voteChoices(t, userKey)

	// Yes to the first option, maybe to the second.
	answerVote(t, app, userKey, "Ada", map[string]string{
		"a" + choices[0].ID: "y",
		"a" + choices[1].ID: "m",
	})

	// Edit: delete the first option. Under index keying, deleting a row
	// shifted the remaining options' marks onto the deleted option's.
	edited := editVote(t, app, adminKey, []choiceRow{
		{text: "Option B", oldID: choices[1].ID},
	}, nil)
	if len(edited.Choices) != 1 || edited.Choices[0].ID != choices[1].ID {
		t.Fatalf("choices after delete: %+v", edited.Choices)
	}
	if len(edited.Answers) != 1 {
		t.Fatalf("answers after delete: %+v", edited.Answers)
	}
	marks := edited.Answers[0].Marks
	if marks[choices[1].ID] != "m" {
		t.Errorf("remaining option's answer: %v, want m under %q", marks, choices[1].ID)
	}
	if len(marks) != 1 {
		t.Errorf("marks after delete: %v, want only the remaining option's", marks)
	}
}

func TestVoteEditReorderOptions(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, adminKey := createVote(t, app, url.Values{"votetype": {"yes-maybe-no"}})
	choices := voteChoices(t, userKey)

	answerVote(t, app, userKey, "Ada", map[string]string{
		"a" + choices[0].ID: "y",
		"a" + choices[1].ID: "m",
	})

	// Edit: swap the options' order (the rows carry their IDs).
	edited := editVote(t, app, adminKey, []choiceRow{
		{text: "Option B", oldID: choices[1].ID},
		{text: "Option A", oldID: choices[0].ID},
	}, nil)
	if edited.Choices[0].ID != choices[1].ID || edited.Choices[1].ID != choices[0].ID {
		t.Fatalf("reorder did not carry the IDs: %+v", edited.Choices)
	}
	marks := edited.Answers[0].Marks
	if marks[choices[0].ID] != "y" {
		t.Errorf("answer for %q after reorder: %v", choices[0].Text, marks)
	}
	if marks[choices[1].ID] != "m" {
		t.Errorf("answer for %q after reorder: %v", choices[1].Text, marks)
	}
}

func TestVoteEditFreeTextOption(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, adminKey := createVote(t, app, url.Values{"votetype": {"freetext"}})
	choices := voteChoices(t, userKey)

	// Fill both notes.
	answerVote(t, app, userKey, "Ada", map[string]string{
		"n" + choices[0].ID: "works",
		"n" + choices[1].ID: "only on Fridays",
	})

	// Edit: change the first option's text.
	edited := editVote(t, app, adminKey, []choiceRow{
		{text: "Option A2", oldID: choices[0].ID},
		{text: "Option B", oldID: choices[1].ID},
	}, nil)
	if len(edited.Answers) != 1 {
		t.Fatalf("answers after edit: %+v", edited.Answers)
	}
	notes := edited.Answers[0].Notes
	if notes[edited.Choices[1].ID] != "only on Fridays" {
		t.Errorf("unchanged option's note lost: %v", notes)
	}
	if _, ok := notes[choices[0].ID]; ok {
		t.Errorf("edited option's note survived: %v", notes)
	}
	if len(notes) != 1 {
		t.Errorf("unexpected notes after edit: %v", notes)
	}
}

func TestVoteYesNoMulti(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, _ := createVote(t, app, url.Values{"votetype": {"yes-no"}, "choice2": {"Option C"}})
	choices := voteChoices(t, userKey)

	r, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	if err != nil {
		t.Fatalf("GET /vote: %v", err)
	}
	body, _ := io.ReadAll(r.Body)
	s := string(body)
	if strings.Contains(s, `class="mark mark-y"`) {
		t.Errorf("yes/no vote: the maybe button must not render")
	}
	if !strings.Contains(s, `vote.modeYesNo`) {
		t.Errorf("yes/no vote: missing the mode label")
	}
	if !strings.Contains(s, `vote.legendYesNo`) {
		t.Errorf("yes/no vote: missing the yes/no legend")
	}
	// A plain (multi-choice) yes/no vote leaves an untouched cell neutral
	// — there is no stored no to default to.
	if !strings.Contains(s, `data-choice="`+choices[0].ID+`" data-status=""`) {
		t.Errorf("yes/no vote: form cells must start neutral")
	}

	identity := identityFromCookies(t, r, userKey)

	// A maybe mark: rejected on a yes/no vote.
	formM := url.Values{
		"name": {"Ada"}, "a" + choices[0].ID: {"m"}, "csrftoken": {csrfToken(identity)},
	}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(formM))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	if r2, _ := app.Test(req); r2.StatusCode != http.StatusBadRequest {
		t.Fatalf("maybe mark: status %d, want 400", r2.StatusCode)
	}

	// One yes, one no, one untouched: the untouched option stores no mark.
	form := url.Values{
		"name": {"Ada"}, "a" + choices[0].ID: {"y"}, "a" + choices[1].ID: {"n"}, "csrftoken": {csrfToken(identity)},
	}.Encode()
	req = httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	if r2, err := app.Test(req); err != nil || r2.StatusCode != http.StatusSeeOther {
		t.Fatalf("answer: %v status %d", err, r2.StatusCode)
	}
	v, _ := db.GetVote(userKey)
	if v.Answers[0].Marks[choices[0].ID] != "y" {
		t.Errorf("yes mark: %v", v.Answers[0].Marks)
	}
	if v.Answers[0].Marks[choices[1].ID] != "n" {
		t.Errorf("no mark: %v", v.Answers[0].Marks)
	}
	if _, ok := v.Answers[0].Marks[choices[2].ID]; ok {
		t.Errorf("untouched option: mark present, want neutral: %v", v.Answers[0].Marks)
	}
}

func TestVoteYesMaybeNo(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, _ := createVote(t, app, url.Values{"votetype": {"yes-maybe-no"}})
	choices := voteChoices(t, userKey)

	r, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	if err != nil {
		t.Fatalf("GET /vote: %v", err)
	}
	body, _ := io.ReadAll(r.Body)
	s := string(body)
	if !strings.Contains(s, `class="mark mark-y"`) {
		t.Errorf("yes/maybe/no vote: the maybe button must render")
	}
	if !strings.Contains(s, `vote.modeYesMaybeNo`) {
		t.Errorf("yes/maybe/no vote: missing the mode label")
	}
	if !strings.Contains(s, `vote.legendYesMaybeNo`) {
		t.Errorf("yes/maybe/no vote: missing the legend")
	}

	// A maybe mark is accepted.
	answerVote(t, app, userKey, "Ada", map[string]string{"a" + choices[0].ID: "m"})
	v, _ := db.GetVote(userKey)
	if v.Answers[0].Marks[choices[0].ID] != "m" {
		t.Errorf("maybe mark: %v", v.Answers[0].Marks)
	}
}

// TestVoteTotals covers the answers table' totals rows: one row per
// counted mark of the vote's type (yes always, yes + maybe / maybe / no
// where the type has those marks), each row's highest cells highlighted,
// the rows always the table's last ones, and the hiding rules — a
// free-text vote has no marks to count, and the hide-totals option and
// hidden respondents keep the rows on the admin page only.
func TestVoteTotals(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)

	// ---- yes/no vote: the yes row and the no row ----
	userKey, _ := createVote(t, app, nil)
	choices := voteChoices(t, userKey)
	answerVote(t, app, userKey, "Ada", map[string]string{
		"a" + choices[0].ID: "y",
		"a" + choices[1].ID: "n",
	})
	answerVote(t, app, userKey, "Ben", map[string]string{
		"a" + choices[0].ID: "y",
		"a" + choices[1].ID: "y",
	})
	r, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	if err != nil {
		t.Fatalf("GET /vote: %v", err)
	}
	b, _ := io.ReadAll(r.Body)
	s := string(b)
	for _, want := range []string{"totals.yes", "totals.no", `data-i18n="totals.total"`, `class="totals-sym"`} {
		if !strings.Contains(s, want) {
			t.Fatalf("yes/no vote: missing %q", want)
		}
	}
	for _, what := range []string{"totals.yes_maybe", "totals.maybe"} {
		if strings.Contains(s, what) {
			t.Fatalf("yes/no vote: the %q row must not render", what)
		}
	}
	// Structural: two totals rows (yes, no) as the table's last rows,
	// per choice — yes [2, 1] (only option A at the max), no [0, 1]
	// (only option B).
	vp := parsePage(t, s)
	tableShape(t, vp)
	vtrows := totalsRows(vp)
	if len(vtrows) != 2 {
		t.Fatalf("yes/no vote: %d totals rows, want 2 (yes, no)", len(vtrows))
	}
	vrows := tbodyRows(answersTable(t, vp))
	if !hasClass(vrows[len(vrows)-2], "totals-row") || !hasClass(vrows[len(vrows)-1], "totals-row") {
		t.Fatalf("the totals rows must be the table's last rows")
	}
	// The totals block is collapsible and starts collapsed: the table's
	// totals-collapsed class + the gap row's "Total" + chevron toggle
	// (aria-expanded=false initially).
	if btn, collapsed := totalsToggle(vp); btn == nil || !collapsed {
		t.Fatalf("totals toggle: the block must render collapsed by default (btn=%v collapsed=%v)", btn, collapsed)
	}
	if !strings.Contains(s, `class="totals-toggle" aria-expanded="false"`) {
		t.Fatal("the totals toggle button must render with aria-expanded=false")
	}
	cYes, cNo := rowTds(vtrows[0]), rowTds(vtrows[1])
	if got := nodeText(cYes[1]) + " " + nodeText(cYes[2]); got != "2 1" {
		t.Fatalf("yes totals row: %q, want [2 1]", got)
	}
	if got := nodeText(cNo[1]) + " " + nodeText(cNo[2]); got != "0 1" {
		t.Fatalf("no totals row: %q, want [0 1]", got)
	}
	if hotCells(vtrows[0]) != 1 || !hasClass(cYes[1], "totals-hot") {
		t.Fatalf("yes totals: only option A (the max, 2) may be highlighted, got %d", hotCells(vtrows[0]))
	}
	if hotCells(vtrows[1]) != 1 || !hasClass(cNo[2], "totals-hot") {
		t.Fatalf("no totals: only option B (the max, 1) may be highlighted, got %d", hotCells(vtrows[1]))
	}

	// ---- yes/maybe/no vote: three rows (yes, maybe, no) ----
	ymKey, _ := createVote(t, app, url.Values{"votetype": {"yes-maybe-no"}})
	ym := voteChoices(t, ymKey)
	answerVote(t, app, ymKey, "Ada", map[string]string{
		"a" + ym[0].ID: "y",
		"a" + ym[1].ID: "m",
	})
	r2, _ := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+ymKey, nil))
	b2, _ := io.ReadAll(r2.Body)
	s2 := string(b2)
	for _, want := range []string{"totals.yes", "totals.maybe", "totals.no"} {
		if !strings.Contains(s2, want) {
			t.Fatalf("yes/maybe/no vote: missing the %q row", want)
		}
	}
	if strings.Contains(s2, "totals.yes_maybe") {
		t.Fatalf("yes/maybe/no vote: the combined yes + maybe row must not render")
	}
	// per choice — A: yes, B: maybe — yes [1, 0], maybe [0, 1], no
	// [0, 0]: the all-zero no row stays plain, the other two carry one
	// highlight each.
	ylp := parsePage(t, s2)
	tableShape(t, ylp)
	ytrows := totalsRows(ylp)
	if len(ytrows) != 3 {
		t.Fatalf("yes/maybe/no vote: %d totals rows, want 3 (yes, maybe, no)", len(ytrows))
	}
	if got := hotCells(ytrows[0]) + hotCells(ytrows[1]) + hotCells(ytrows[2]); got != 2 {
		t.Fatalf("yes/maybe/no totals: %d highlighted cells, want 2", got)
	}
	if hotCells(ytrows[2]) != 0 {
		t.Fatalf("the all-zero no row must stay plain, got %d highlighted cells", hotCells(ytrows[2]))
	}

	// ---- yes vote: the single yes row ----
	yesKey, _ := createVote(t, app, url.Values{"votetype": {"yes"}})
	yc := voteChoices(t, yesKey)
	answerVote(t, app, yesKey, "Ada", map[string]string{"a" + yc[0].ID: "y"})
	r3, _ := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+yesKey, nil))
	b3, _ := io.ReadAll(r3.Body)
	s3 := string(b3)
	if got := len(totalsRows(parsePage(t, s3))); got != 1 {
		t.Fatalf("yes vote: %d totals rows, want 1", got)
	}
	for _, what := range []string{"totals.no", "totals.maybe"} {
		if strings.Contains(s3, what) {
			t.Fatalf("yes vote: the %q row must not render", what)
		}
	}

	// ---- free-text vote: no marks to count, no totals rows ----
	ftKey, _ := createVote(t, app, url.Values{"votetype": {"freetext"}})
	r4, _ := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+ftKey, nil))
	b4, _ := io.ReadAll(r4.Body)
	ftPage := parsePage(t, string(b4))
	if got := len(totalsRows(ftPage)); got != 0 {
		t.Fatalf("free-text vote: the totals rows must not render, got %d", got)
	}
	if btn, _ := totalsToggle(ftPage); btn != nil {
		t.Fatal("free-text vote: the totals toggle must not render without totals")
	}

	// ---- hidden respondents: admin page only ----
	cuKey, cuAdm := createVote(t, app, url.Values{"hide-users": {"true"}})
	cu := voteChoices(t, cuKey)
	answerVote(t, app, cuKey, "Ada", map[string]string{"a" + cu[0].ID: "y"})
	r5, _ := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+cuKey, nil))
	if b5, _ := io.ReadAll(r5.Body); len(totalsRows(parsePage(t, string(b5)))) != 0 {
		t.Fatalf("hidden respondents: the user page must not show the totals rows")
	}
	r6, _ := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+cuAdm, nil))
	if b6, _ := io.ReadAll(r6.Body); len(totalsRows(parsePage(t, string(b6)))) == 0 {
		t.Fatalf("hidden respondents: the admin page must keep the totals rows")
	}

	// ---- the hide-totals option: stored, user page only, edit keeps it ----
	htKey, htAdm := createVote(t, app, url.Values{"hide-totals": {"true"}})
	ht := voteChoices(t, htKey)
	answerVote(t, app, htKey, "Ada", map[string]string{"a" + ht[0].ID: "y"})
	v, err := db.GetVoteAdmin(htAdm)
	if err != nil {
		t.Fatalf("loading vote: %v", err)
	}
	if !v.HideTotals {
		t.Fatalf("hide-totals not stored: %+v", v)
	}
	r7, _ := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+htKey, nil))
	if b7, _ := io.ReadAll(r7.Body); len(totalsRows(parsePage(t, string(b7)))) != 0 {
		t.Fatalf("hide-totals: the user page must not show the totals rows")
	}
	r8, _ := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+htAdm, nil))
	if b8, _ := io.ReadAll(r8.Body); len(totalsRows(parsePage(t, string(b8)))) == 0 {
		t.Fatalf("hide-totals: the admin page must keep the totals rows")
	}
	edited := editVote(t, app, htAdm, []choiceRow{
		{text: "Option A", oldID: ht[0].ID},
		{text: "Option B", oldID: ht[1].ID},
	}, nil)
	if !edited.HideTotals {
		t.Fatalf("editing must keep the hide-totals option: %+v", edited)
	}
	// Unchecking the option on edit must persist the change: the update
	// has to carry the hide-totals column (the form field submits an empty
	// value for the unchecked box).
	unhid := editVote(t, app, htAdm, []choiceRow{
		{text: "Option A", oldID: ht[0].ID},
		{text: "Option B", oldID: ht[1].ID},
	}, url.Values{"hide-totals": {""}})
	if unhid.HideTotals {
		t.Fatalf("unchecking hide-totals on edit must persist false: %+v", unhid)
	}
	if r9, _ := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+htKey, nil)); r9 != nil {
		if b9, _ := io.ReadAll(r9.Body); len(totalsRows(parsePage(t, string(b9)))) == 0 {
			t.Fatalf("unhidden vote: the user page must show the totals rows again")
		}
	}
}

func TestVoteYesMulti(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, _ := createVote(t, app, url.Values{"votetype": {"yes"}})
	choices := voteChoices(t, userKey)

	r, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	if err != nil {
		t.Fatalf("GET /vote: %v", err)
	}
	body, _ := io.ReadAll(r.Body)
	s := string(body)
	if !strings.Contains(s, `vote.modeYes`) {
		t.Errorf("yes vote: missing the mode label")
	}
	if !strings.Contains(s, `vote.legendYes`) {
		t.Errorf("yes vote: missing the legend")
	}
	if strings.Contains(s, `class="mark mark-r"`) {
		t.Errorf("yes vote: the no button must not render")
	}
	if strings.Contains(s, `class="mark mark-y"`) {
		t.Errorf("yes vote: the maybe button must not render")
	}

	identity := identityFromCookies(t, r, userKey)

	// A no mark: rejected on a yes vote.
	formN := url.Values{
		"name": {"Ada"}, "a" + choices[0].ID: {"n"}, "csrftoken": {csrfToken(identity)},
	}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(formN))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	if r2, _ := app.Test(req); r2.StatusCode != http.StatusBadRequest {
		t.Fatalf("no mark: status %d, want 400", r2.StatusCode)
	}

	// A multi-choice yes vote allows several yes marks.
	form := url.Values{
		"name": {"Ada"}, "a" + choices[0].ID: {"y"}, "a" + choices[1].ID: {"y"}, "csrftoken": {csrfToken(identity)},
	}.Encode()
	req = httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	if r2, err := app.Test(req); err != nil || r2.StatusCode != http.StatusSeeOther {
		t.Fatalf("two yes: %v status %d", err, r2.StatusCode)
	}
	v, _ := db.GetVote(userKey)
	if v.Answers[0].Marks[choices[0].ID] != "y" || v.Answers[0].Marks[choices[1].ID] != "y" {
		t.Errorf("yes marks: %v, want y on both", v.Answers[0].Marks)
	}
}

func TestVoteMustAnswer(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)

	// Mark mode: an incomplete answer is rejected, a complete one lands.
	userKey, _ := createVote(t, app, url.Values{"votetype": {"yes-no"}, "must-answer": {"true"}})
	choices := voteChoices(t, userKey)
	r, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+userKey, nil))
	if err != nil {
		t.Fatalf("GET /vote: %v", err)
	}
	b, _ := io.ReadAll(r.Body)
	if !strings.Contains(string(b), `data-must="true"`) {
		t.Errorf("must-answer vote: the form must carry data-must")
	}
	if !strings.Contains(string(b), `vote.mustAnswerHint`) {
		t.Errorf("must-answer vote: missing the completeness hint")
	}
	identity := identityFromCookies(t, r, userKey)

	// One option left neutral: rejected.
	formPart := url.Values{
		"name": {"Ada"}, "a" + choices[0].ID: {"y"}, "csrftoken": {csrfToken(identity)},
	}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(formPart))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	if r2, _ := app.Test(req); r2.StatusCode != http.StatusBadRequest {
		t.Fatalf("incomplete answer: status %d, want 400", r2.StatusCode)
	}

	// Both options answered: accepted.
	formFull := url.Values{
		"name": {"Ada"}, "a" + choices[0].ID: {"y"}, "a" + choices[1].ID: {"n"}, "csrftoken": {csrfToken(identity)},
	}.Encode()
	req = httptest.NewRequest(http.MethodPost, "/vote/"+userKey+"/answer", strings.NewReader(formFull))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+userKey+"="+identity)
	if r2, _ := app.Test(req); r2.StatusCode != http.StatusSeeOther {
		t.Fatalf("complete answer: status %d, want 303", r2.StatusCode)
	}

	// Free-text mode: every option needs a note.
	u2, _ := createVote(t, app, url.Values{"votetype": {"freetext"}, "must-answer": {"true"}})
	c2 := voteChoices(t, u2)
	r4, err := app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+u2, nil))
	if err != nil {
		t.Fatalf("GET /vote: %v", err)
	}
	id2 := identityFromCookies(t, r4, u2)
	formNotes := url.Values{
		"name": {"Ada"}, "n" + c2[0].ID: {"yes"}, "csrftoken": {csrfToken(id2)},
	}.Encode()
	req = httptest.NewRequest(http.MethodPost, "/vote/"+u2+"/answer", strings.NewReader(formNotes))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "kiusan-"+u2+"="+id2)
	if r2, _ := app.Test(req); r2.StatusCode != http.StatusBadRequest {
		t.Fatalf("incomplete notes: status %d, want 400", r2.StatusCode)
	}
}

func TestVoteEditVoteTypeFlip(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, adminKey := createVote(t, app, url.Values{"votetype": {"yes-maybe-no"}})
	choices := voteChoices(t, userKey)
	answerVote(t, app, userKey, "Ada", map[string]string{
		"a" + choices[0].ID: "y",
		"a" + choices[1].ID: "m",
	})

	rows := []choiceRow{
		{text: "Option A", oldID: choices[0].ID},
		{text: "Option B", oldID: choices[1].ID},
	}

	// yes/maybe/no → yes/no: the maybe mark is pruned (a yes/no vote has
	// no maybe to show).
	edited := editVote(t, app, adminKey, rows, url.Values{"votetype": {"yes-no"}})
	if edited.VoteType != database.VoteTypeYesNo {
		t.Fatalf("vote type after edit: %q", edited.VoteType)
	}
	if len(edited.Answers) != 1 {
		t.Fatalf("answers after edit: %+v", edited.Answers)
	}
	marks := edited.Answers[0].Marks
	if marks[choices[0].ID] != "y" {
		t.Errorf("yes mark lost: %v", marks)
	}
	if _, ok := marks[choices[1].ID]; ok {
		t.Errorf("maybe mark survived the flip to yes/no: %v", marks)
	}

	// yes/no → freetext: the marks drop wholesale (notes mode only).
	edited = editVote(t, app, adminKey, rows, url.Values{"votetype": {"freetext"}})
	if edited.VoteType != database.VoteTypeFreeText {
		t.Fatalf("vote type after edit: %q", edited.VoteType)
	}
	if edited.Answers[0].Marks != nil {
		t.Errorf("marks survived the flip to freetext: %v", edited.Answers[0].Marks)
	}
}

// A closed vote's final marks: the option column the decision landed on,
// highlighted on both links, toggled through the admin's capability
// endpoint, and cleared by re-opening.
func TestVoteFinalChoices(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	userKey, adminKey := createVote(t, app, nil)
	choices := voteChoices(t, userKey)

	post := func(path, form string) *http.Response {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r, err := app.Test(req)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return r
	}
	get := func(path string) string {
		t.Helper()
		r, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	status := func(r *http.Response, want int) {
		t.Helper()
		if r.StatusCode != want {
			t.Fatalf("status %d, want %d", r.StatusCode, want)
		}
	}

	// A running vote refuses final marks (and so does a user key).
	status(post("/vote/"+userKey+"/final", "choice="+choices[0].ID), http.StatusNotFound)
	status(post("/vote/"+adminKey+"/final", "choice="+choices[0].ID), http.StatusBadRequest)

	// Close the vote, then mark the first option final.
	status(post("/vote/"+adminKey+"/close", ""), http.StatusSeeOther)
	status(post("/vote/"+adminKey+"/final", "choice="+choices[0].ID), http.StatusSeeOther)
	v, _ := db.GetVote(userKey)
	if len(v.FinalChoices) != 1 || v.FinalChoices[0] != choices[0].ID {
		t.Fatalf("final choice not stored: %+v", v.FinalChoices)
	}

	// The admin page: the footer row (the "Choose final option(s):" label
	// in the name column, one pressed and one unpressed toggle button),
	// the highlighted header, and the two-step re-open warning (a final
	// is set).
	bAdm := get("/vote/" + adminKey)
	for _, want := range []string{
		`data-i18n="vote.finalChoose"`,
		`class="th-choice final final-top"`,
		`class="final-btn" form="final-form" name="choice" value="` + choices[0].ID + `" aria-pressed="true"`,
		`class="final-btn" form="final-form" name="choice" value="` + choices[1].ID + `" aria-pressed="false"`,
		`class="final-footer-row"`,
		`id="final-form"`,
		`class="btn-secondary reopen-poll-btn"`,
		`class="reopen-warning"`,
	} {
		if !strings.Contains(bAdm, want) {
			t.Fatalf("admin final view missing %q", want)
		}
	}
	// The user link: the highlight (header + the "Final!" label in the
	// footer row) without the toggle buttons or the warning.
	bUser := get("/vote/" + userKey)
	if !strings.Contains(bUser, `class="th-choice final final-top"`) {
		t.Fatalf("user view missing the final highlight")
	}
	if !strings.Contains(bUser, `class="final-footer-row"`) || !strings.Contains(bUser, `class="final-mark-text"`) {
		t.Fatalf("user view missing the Final! label")
	}
	for _, absent := range []string{`final-btn`, `final-form`, `reopen-warning`} {
		if strings.Contains(bUser, absent) {
			t.Fatalf("user view must not carry %q", absent)
		}
	}

	// Toggling the option again clears it.
	status(post("/vote/"+adminKey+"/final", "choice="+choices[0].ID), http.StatusSeeOther)
	v, _ = db.GetVote(userKey)
	if len(v.FinalChoices) != 0 {
		t.Fatalf("toggling must clear the final choice: %+v", v.FinalChoices)
	}

	// Set it again and re-open: the final marks go with the closure.
	status(post("/vote/"+adminKey+"/final", "choice="+choices[0].ID), http.StatusSeeOther)
	status(post("/vote/"+adminKey+"/reopen", ""), http.StatusSeeOther)
	v, _ = db.GetVote(userKey)
	if v.Closed || len(v.FinalChoices) != 0 {
		t.Fatalf("re-open must clear the final marks: closed=%v finals=%+v", v.Closed, v.FinalChoices)
	}
}

// uploadOneImage uploads one test image through the real route and
// returns its stored ID (12 random letters) and the source dimensions.
func uploadOneImage(t *testing.T, app *fiber.App, w, h int) string {
	t.Helper()
	r := postUpload(t, app, []uploadPart{{"pic.png", testPNG(w, h)}})
	if r.StatusCode != http.StatusOK {
		t.Fatalf("POST /vote-img: status %d", r.StatusCode)
	}
	res := uploadResults(t, r)
	if len(res) != 1 || res[0].Err != "" || res[0].ID == "" {
		t.Fatalf("upload must yield one stored image: %+v", res)
	}
	return res[0].ID
}

// createVoteWithImages posts the form the way the page submits it — an
// image-only option (the image rides in choiceIMG, the label stays
// empty) ahead of a plain text option — and returns the created vote's
// keys.
func createVoteWithImages(t *testing.T, app *fiber.App, imgID string) (string, string) {
	t.Helper()
	form := url.Values{
		"title":    {"Picture Poll"},
		"email":    {"pic@example.com"},
		"votetype": {"yes-no"},
		"enddate":  {futureEnd()},
	}
	form.Set("choiceIMG0", imgID)
	form.Set("choice1", "Text option")
	r, err := postVoteForm(t, app, form.Encode())
	if err != nil {
		t.Fatalf("POST /vote-form: %v", err)
	}
	if r.StatusCode != http.StatusSeeOther {
		b, _ := io.ReadAll(r.Body)
		t.Fatalf("POST /vote-form: status %d (%s), want redirect", r.StatusCode, b)
	}
	adminKey := strings.TrimPrefix(r.Header.Get("Location"), "/vote/")
	v, err := db.GetVoteAdmin(adminKey)
	if err != nil {
		t.Fatalf("loading created vote: %v", err)
	}
	return v.Key, adminKey
}

// TestVoteFormCreateWithImage pins the label-optional rule: an option
// with only an image is a valid row, the image ID is stored on the
// choice, and a text-only option still sits next to it.
func TestVoteFormCreateWithImage(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	imgID := uploadOneImage(t, app, 12, 8)

	userKey, _ := createVoteWithImages(t, app, imgID)
	v, err := db.GetVote(userKey)
	if err != nil {
		t.Fatalf("loading vote: %v", err)
	}
	if len(v.Choices) != 2 {
		t.Fatalf("want 2 choices, got %d: %+v", len(v.Choices), v.Choices)
	}
	if v.Choices[0].Image != imgID || v.Choices[0].Text != "" {
		t.Fatalf("image-only choice: text=%q image=%q, want (%q, \"\")", v.Choices[0].Text, v.Choices[0].Image, imgID)
	}
	if v.Choices[1].Text != "Text option" || v.Choices[1].Image != "" {
		t.Fatalf("text choice: %+v, want (Text option, \"\")", v.Choices[1])
	}
	for i := range v.Choices {
		if len(v.Choices[i].ID) != 12 {
			t.Fatalf("choice %d ID %q must be minted (12 chars)", i, v.Choices[i].ID)
		}
	}
}

// TestVoteFormImageOwnership pins the tamper guard: an image a
// *different* vote already names cannot be borrowed (a hand-built form
// submits it), while this vote's own image stays attachable on edit.
func TestVoteFormImageOwnership(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	imgID := uploadOneImage(t, app, 8, 8)
	userKey, _ := createVoteWithImages(t, app, imgID)
	v, _ := db.GetVote(userKey)

	// A new vote borrowing the image: rejected.
	form := url.Values{
		"title":    {"Borrower"},
		"email":    {"b@example.com"},
		"votetype": {"yes-no"},
		"enddate":  {futureEnd()},
	}
	form.Set("choiceIMG0", imgID)
	r, err := postVoteForm(t, app, form.Encode())
	if err != nil {
		t.Fatalf("POST /vote-form: %v", err)
	}
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("borrowed image: status %d, want 400", r.StatusCode)
	}

	// The owner re-submitting its own image: accepted (the edit path with
	// an unchanged (text, image) pair keeps the ID).
	saved := editVote(t, app, v.AdminKey, []choiceRow{
		{text: "", image: imgID, oldID: v.Choices[0].ID},
		{text: "Text option", oldID: v.Choices[1].ID},
	}, nil)
	if saved.Choices[0].ID != v.Choices[0].ID || saved.Choices[0].Image != imgID {
		t.Fatalf("the owner's unchanged image row must keep its ID: %+v", saved.Choices[0])
	}
}

// TestVoteEditImage pins the (label, image) identity: swapping the image
// mints a fresh option ID (the old option's answers are pruned) and the
// detached image leaves the store; clearing an image from a labeled
// option is the same swap.
func TestVoteEditImage(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	img1 := uploadOneImage(t, app, 8, 8)
	userKey, adminKey := createVoteWithImages(t, app, img1)
	v, _ := db.GetVote(userKey)
	imgChoice := v.Choices[0].ID
	textChoice := v.Choices[1].ID

	// A respondent marks the image option — the answer must survive the
	// swap as an entry and lose the old option's mark.
	answerVote(t, app, userKey, "Ada", map[string]string{"a" + imgChoice: "y"})

	img2 := uploadOneImage(t, app, 6, 6)
	saved := editVote(t, app, adminKey, []choiceRow{
		{text: "", image: img2, oldID: imgChoice},
		{text: "Text option", oldID: textChoice},
	}, nil)
	if len(saved.Choices) != 2 {
		t.Fatalf("want 2 choices after the swap, got %d: %+v", len(saved.Choices), saved.Choices)
	}
	if saved.Choices[0].ID == imgChoice {
		t.Fatalf("a swapped image must get a fresh option ID: %+v", saved.Choices[0])
	}
	if saved.Choices[0].Image != img2 {
		t.Fatalf("swapped choice must carry the new image: %+v", saved.Choices[0])
	}
	if saved.Choices[1].ID != textChoice {
		t.Fatalf("the unchanged text choice must keep its ID: %+v", saved.Choices[1])
	}
	if len(saved.Answers) != 1 || saved.Answers[0].Name != "Ada" {
		t.Fatalf("the respondent's entry must survive the edit: %+v", saved.Answers)
	}
	if _, ok := saved.Answers[0].Marks[imgChoice]; ok {
		t.Fatalf("the old option's mark must be pruned: %+v", saved.Answers[0].Marks)
	}
	if _, err := db.GetVoteImage(img1, database.VoteImageKindFull); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the detached image must leave the store: %v", err)
	}

	// Label the option, then clear its image: the pair changes again, so
	// the ID moves once more and the second image is purged too.
	saved = editVote(t, app, adminKey, []choiceRow{
		{text: "Pic label", image: img2, oldID: saved.Choices[0].ID},
		{text: "Text option", oldID: textChoice},
	}, nil)
	labeledID := saved.Choices[0].ID
	saved = editVote(t, app, adminKey, []choiceRow{
		{text: "Pic label", oldID: labeledID},
		{text: "Text option", oldID: textChoice},
	}, nil)
	if saved.Choices[0].ID == labeledID {
		t.Fatalf("clearing the image must mint a fresh option ID: %+v", saved.Choices[0])
	}
	if saved.Choices[0].Image != "" {
		t.Fatalf("the cleared choice must carry no image: %+v", saved.Choices[0])
	}
	if _, err := db.GetVoteImage(img2, database.VoteImageKindThumb); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the second detached image must leave the store: %v", err)
	}
}

// TestVotePageRenderWithImage pins the image option's column header on
// the answer page: a labeled image option carries its label above the
// thumbnail, a label-less one falls back to the localized alt text, both
// carry the thumb + full URLs at 64px, and the lightbox the thumbnail
// opens is on the page — with the table staying rectangular.
func TestVotePageRenderWithImage(t *testing.T) {
	withStore(t, "sqlite", ":memory:")
	app := newTestApp(t)
	imgID := uploadOneImage(t, app, 8, 8)
	imgID2 := uploadOneImage(t, app, 6, 6)

	// A labeled image option, a label-less one, and a text-only one.
	form := url.Values{
		"title":    {"Picture Poll"},
		"email":    {"pic@example.com"},
		"votetype": {"yes-no"},
		"enddate":  {futureEnd()},
	}
	form.Set("choice0", "Pic")
	form.Set("choiceIMG0", imgID)
	form.Set("choiceIMG1", imgID2)
	form.Set("choice2", "Text option")
	r, err := postVoteForm(t, app, form.Encode())
	if err != nil {
		t.Fatalf("POST /vote-form: %v", err)
	}
	if r.StatusCode != http.StatusSeeOther {
		b, _ := io.ReadAll(r.Body)
		t.Fatalf("POST /vote-form: status %d (%s), want redirect", r.StatusCode, b)
	}
	adminKey := strings.TrimPrefix(r.Header.Get("Location"), "/vote/")
	v, err := db.GetVoteAdmin(adminKey)
	if err != nil {
		t.Fatalf("loading vote: %v", err)
	}

	r, err = app.Test(httptest.NewRequest(http.MethodGet, "/vote/"+v.Key, nil))
	if err != nil {
		t.Fatalf("GET /vote: %v", err)
	}
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /vote: status %d", r.StatusCode)
	}
	b, _ := io.ReadAll(r.Body)
	body := string(b)

	for _, want := range []string{
		`class="th-choice th-img"`,
		`class="choice-head"`,
		`class="choice-head-text">Pic</span>`,
		`class="choice-thumb" data-src="/vote-img/` + imgID + `"`,
		`<img src="/vote-img/` + imgID + `/thumb"`,
		`class="choice-thumb" data-src="/vote-img/` + imgID2 + `"`,
		`width="64" height="64"`,
		`id="lightbox"`,
		`class="lightbox-img"`,
		`class="lightbox-close"`,
		`src="/vote.js"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("GET /vote: missing %q in body", want)
		}
	}
	// The labeled thumbnail carries its label as alt, the label-less one
	// falls back to the localized alt text (the English catalog's "Option").
	if !strings.Contains(body, `alt="Pic"`) {
		t.Fatalf("GET /vote: the labeled thumbnail must carry its label as alt")
	}
	if !strings.Contains(body, `alt="Option"`) {
		t.Fatalf("GET /vote: the label-less thumbnail must carry the fallback alt")
	}
	// The image headers must not break the table's rectangular shape.
	tableShape(t, parsePage(t, body))
}
