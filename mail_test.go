package main

import (
	"bufio"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/subjut/kiusan/database"
	"github.com/subjut/kiusan/store"
)

// ---- the mail backend (in-process, against a stub relay) ----

// smtpStub is a minimal plaintext SMTP server that captures the DATA
// payload of every mail (the "insecure" relay mode's test double).
type smtpStub struct {
	addr string

	next chan string
}

func newSMTPStub(t *testing.T) *smtpStub {
	t.Helper()
	s := &smtpStub{next: make(chan string, 16)}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("stub listen: %v", err)
	}
	s.addr = ln.Addr().String()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return s
}

// serve walks one connection through the bare SMTP dialogue (no STARTTLS).
// It mirrors the real relays' auth gate: it advertises CRAM-MD5 (the one
// mechanism go-mail's auto-discover accepts over a plaintext connection —
// it refuses PLAIN/LOGIN there), completes the CRAM-MD5 handshake, and
// rejects delivery from an unauthenticated session with the same 553 the
// relays send — so a regression that drops the AUTH exchange fails every
// mail test. Every accepted DATA payload is handed to next.
func (s *smtpStub) serve(conn net.Conn) {

	defer func() { _ = conn.Close() }()
	_, _ = io.WriteString(conn, "220 stub\r\n")
	r := bufio.NewReader(conn)
	inData := false
	authenticated := false
	var payload []byte
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		if inData {
			if line == "." {
				inData = false
				p := string(payload)
				s.next <- p
				payload = nil
				_, _ = io.WriteString(conn, "250 ok\r\n")
			} else {
				payload = append(payload, line...)
				payload = append(payload, '\n')
			}
			continue
		}
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			_, _ = io.WriteString(conn, "250-stub\r\n250-AUTH CRAM-MD5\r\n250 8BITMIME\r\n")
		case strings.HasPrefix(upper, "AUTH CRAM-MD5"):
			// The challenge, the client's response (unverified — the stub
			// is a double), then the acceptance.
			_, _ = io.WriteString(conn, "334 "+base64.StdEncoding.EncodeToString([]byte("stub-challenge"))+"\r\n")
			if _, err := r.ReadString('\n'); err != nil {
				return
			}
			authenticated = true
			_, _ = io.WriteString(conn, "235 Authentication successful\r\n")
		case !authenticated && (strings.HasPrefix(upper, "MAIL") ||
			strings.HasPrefix(upper, "RCPT") || strings.HasPrefix(upper, "DATA")):
			_, _ = io.WriteString(conn, "553 5.7.1 Sender address rejected: not logged in\r\n")
		case strings.HasPrefix(upper, "MAIL"), strings.HasPrefix(upper, "RCPT"),
			strings.HasPrefix(upper, "RSET"):
			_, _ = io.WriteString(conn, "250 ok\r\n")
		case strings.HasPrefix(upper, "DATA"):
			inData = true
			payload = nil
			_, _ = io.WriteString(conn, "354 go\r\n")
		case strings.HasPrefix(upper, "QUIT"):
			_, _ = io.WriteString(conn, "221 bye\r\n")
			return
		default:
			_, _ = io.WriteString(conn, "250 ok\r\n")
		}
	}
}

// waitMail returns the next captured mail, failing the test while none
// arrives within 10 s.
func (s *smtpStub) waitMail(t *testing.T) string {
	t.Helper()
	select {
	case m := <-s.next:
		return m
	case <-time.After(10 * time.Second):
		t.Fatal("no mail within 10 s")
		return ""
	}
}

// assertNone fails the test while a mail is already in the queue (checked
// after a short grace, so an in-flight send settles first).
func (s *smtpStub) assertNone(t *testing.T) {
	t.Helper()
	time.Sleep(200 * time.Millisecond)
	select {
	case m := <-s.next:
		t.Fatalf("unexpected mail:\n%s", m)
	default:
	}
}

// withSMTPOn turns the relay's config on (no relay needed — the tests
// that use it only assert the rendering the config gates) and blanks
// the SMTP parts on cleanup — the package global cfg is shared by the
// suites.
func withSMTPOn(t *testing.T) {
	t.Helper()
	cfg.SMTPHost = "smtp.test"
	cfg.SMTPPort = 587
	cfg.SMTPFrom = "org@kiusan.test"
	cfg.SMTPSSL = "insecure"
	t.Cleanup(func() {
		cfg.SMTPHost = ""
		cfg.SMTPPort = 0
		cfg.SMTPUser = ""
		cfg.SMTPPassword = ""
		cfg.SMTPFrom = ""
		cfg.SMTPSSL = ""
	})
}

// withSMTP wires the runtime config to the stub relay (the "insecure"
// transport) with a user + password, so the sends run the authenticated
// path (the stub rejects unauthenticated delivery, like the real relays).
func withSMTP(t *testing.T, hostport, from string) {
	t.Helper()
	host, portStr, _ := strings.Cut(hostport, ":")
	port, _ := strconv.Atoi(portStr)
	withSMTPOn(t)
	cfg.SMTPHost = host
	cfg.SMTPPort = port
	cfg.SMTPUser = "org@kiusan.test"
	cfg.SMTPPassword = "stub-password"
}

// TestValidEmailAddr pins the address gate: an empty raw is fine (the
// field is optional), a syntactically valid address passes, a malformed
// one fails.
func TestValidEmailAddr(t *testing.T) {
	for _, valid := range []string{"", "  ", "a@b.example", "user+tag@sub.example.com", "first.last@example.com"} {
		if !validEmailAddr(valid) {
			t.Fatalf("validEmailAddr(%q): want true", valid)
		}
	}
	for _, invalid := range []string{"nope", "a@", "@example.com", "a b@example.com", "a@@b.example", "a@b.c d"} {
		if validEmailAddr(invalid) {
			t.Fatalf("validEmailAddr(%q): want false", invalid)
		}
	}
}

// TestMailFlow pins the mail backend end to end in-process: the
// confirmation of a created poll (both links), the respondent's
// add + edit notifications, the organizer's own admin-link answer
// staying silent, and the vote's mirror of the contract.
func TestMailFlow(t *testing.T) {
	withStore(t, store.BackendSQLite, "meetings.db")
	app := newTestApp(t)
	stub := newSMTPStub(t)
	withSMTP(t, stub.addr, "org@kiusan.test")
	p := newPollClient(t, app)

	contains := func(what, b, want string) {
		if !strings.Contains(b, want) {
			t.Fatalf("%s missing %q:\n%s", what, want, b)
		}
	}
	status := func(r *http.Response, code int) {
		if r.StatusCode != code {
			t.Fatalf("expected %d, got %d", code, r.StatusCode)
		}
	}

	// While the relay is configured, the form carries the email block.
	contains("meet-form", p.body(p.get("/meet-form", "")), `name="email"`)
	contains("meet-form", p.body(p.get("/meet-form", "")), `name="notify-email"`)
	contains("vote-form", p.body(p.get("/vote-form", "")), `name="notify-email"`)

	// Create: the confirmation goes out with both links.
	m, adminKey := p.createPoll("title=Mail+Poll&email=org@example.com&notify-email=true&description=d&timezone=UTC&slot0=2026-11-01T10:00")
	mail1 := stub.waitMail(t)
	contains("confirmation", mail1, "org@example.com")
	contains("confirmation", mail1, "/meet/"+m.Key)
	contains("confirmation", mail1, "/meet/"+adminKey)
	contains("confirmation subject", mail1, "Kiusan: Mail Poll")

	// A respondent's answer earns a notification.
	cookie := cookieName(m)
	carol := p.cookie(p.get("/meet/"+m.Key, ""), cookie)
	s1 := slotKey(time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC))
	status(p.post("/meet/"+m.Key+"/answer", "name=Carol&csrftoken="+csrfToken(carol)+"&a"+s1+"=g", cookie+"="+carol), http.StatusSeeOther)
	mail2 := stub.waitMail(t)
	contains("answer mail", mail2, "Carol")
	contains("answer mail", mail2, "added")
	contains("answer mail", mail2, "/meet/"+adminKey)

	// The organizer's own answer (the admin link) earns no notification.
	orgCookie := cookie
	organizer := p.cookie(p.get("/meet/"+adminKey, ""), orgCookie)
	status(p.post("/meet/"+adminKey+"/answer", "name=Org&csrftoken="+csrfToken(organizer)+"&a"+s1+"=g", orgCookie+"="+organizer), http.StatusSeeOther)
	stub.assertNone(t)

	// The respondent's edit earns an "updated" notification.
	status(p.post("/meet/"+m.Key+"/answer", "name=Carol&csrftoken="+csrfToken(carol)+"&a"+s1+"=", cookie+"="+carol), http.StatusSeeOther)
	mail3 := stub.waitMail(t)
	contains("edit mail", mail3, "Carol")
	contains("edit mail", mail3, "updated")

	// The vote mirrors the contract.
	rV := p.post("/vote-form", "title=Mail+Vote&email=org@example.com&notify-email=true&description=d&votetype=yes-no&choice0=Option+A&choice1=Option+B", "")
	if rV.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST /vote-form: expected 303, got %d", rV.StatusCode)
	}
	vote, err := db.GetVoteAdmin(strings.TrimPrefix(rV.Header.Get("Location"), "/vote/"))
	if err != nil {
		t.Fatalf("loading the created vote: %v", err)
	}
	mail4 := stub.waitMail(t)
	contains("vote confirmation", mail4, "/vote/"+vote.Key)
	contains("vote confirmation", mail4, "Kiusan: Mail Vote")

	vCookie := voteCookieName(vote)
	bob := p.cookie(p.get("/vote/"+vote.Key, ""), vCookie)
	status(p.post("/vote/"+vote.Key+"/answer", "name=Bob&csrftoken="+csrfToken(bob)+"&a"+vote.Choices[0].ID+"=y", vCookie+"="+bob), http.StatusSeeOther)
	mail5 := stub.waitMail(t)
	contains("vote answer mail", mail5, "Bob")
}

// TestMailHiddenWhileRelayOff pins that with the relay unconfigured the
// email block is off on both forms and the stored contact email stays off
// the pages — and comes back with the relay.
func TestMailHiddenWhileRelayOff(t *testing.T) {
	withStore(t, store.BackendSQLite, "meetings.db")
	app := newTestApp(t)
	p := newPollClient(t, app)

	// Relay off: no email block on either form, no contact line on the
	// page.
	for _, path := range []string{"/meet-form", "/vote-form"} {
		b := p.body(p.get(path, ""))
		if strings.Contains(b, `name="email"`) || strings.Contains(b, `name="notify-email"`) {
			t.Fatalf("%s renders the email fields with the relay off", path)
		}
	}
	m := &database.Meeting{
		Title:       "Contact Poll",
		Description: "d",
		Email:       "keep@example.com",
		Dates:       database.TimeSlice{time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)},
		Expires:     time.Now().AddDate(0, 3, 0),
	}
	if _, err := db.Create(m); err != nil {
		t.Fatalf("creating the poll: %v", err)
	}
	b := p.body(p.get("/meet/"+m.Key, ""))
	if strings.Contains(b, "keep@example.com") {
		t.Fatalf("the page shows the contact email with the relay off")
	}

	// Relay on: the block and the contact line come back.
	cfg.SMTPHost = "smtp.example"
	cfg.SMTPPort = 587
	cfg.SMTPFrom = "org@kiusan.test"
	cfg.SMTPSSL = "insecure"
	t.Cleanup(func() {
		cfg.SMTPHost = ""
		cfg.SMTPPort = 0
		cfg.SMTPFrom = ""
		cfg.SMTPSSL = ""
	})
	fb := p.body(p.get("/meet-form", ""))
	if !strings.Contains(fb, `name="email"`) || !strings.Contains(fb, `name="notify-email"`) {
		t.Fatalf("the relay's start must bring the email block back")
	}
	b = p.body(p.get("/meet/"+m.Key, ""))
	if !strings.Contains(b, "keep@example.com") {
		t.Fatalf("the page must show the contact email with the relay on")
	}
}

// TestMailEditKeepsStoredEmail pins that while the relay is off (the form
// carries no email field) a poll edit keeps the stored email and notify
// flag — the absent field must not wipe them.
func TestMailEditKeepsStoredEmail(t *testing.T) {
	withStore(t, store.BackendSQLite, "meetings.db")
	app := newTestApp(t)
	stub := newSMTPStub(t)
	withSMTP(t, stub.addr, "org@kiusan.test")
	p := newPollClient(t, app)

	m, adminKey := p.createPoll("title=Keep+Poll&email=keep@example.com&notify-email=true&description=d&timezone=UTC&slot0=2026-11-01T12:00")
	stub.waitMail(t) // drain the confirmation

	// The relay goes off: the edit form loses the email block, and a save
	// (without the fields) keeps the stored values.
	host, portStr, _ := strings.Cut(stub.addr, ":")
	cfg.SMTPHost = ""
	_ = m
	edForm := p.body(p.get("/meet-form/edit/"+adminKey, ""))
	if strings.Contains(edForm, `name="email"`) || strings.Contains(edForm, `name="notify-email"`) {
		t.Fatalf("the edit form still renders the email fields with the relay off")
	}
	r := p.post("/meet-form", "meetingkey="+adminKey+"&title=Keep+Poll+V2&description=d&timezone=UTC&slot0=2026-11-01T12:00", "")
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit save: expected 303, got %d", r.StatusCode)
	}
	saved, err := db.GetAdmin(adminKey)
	if err != nil {
		t.Fatalf("loading the edited poll: %v", err)
	}
	if saved.Email != "keep@example.com" || !saved.Notify {
		t.Fatalf("stored email/notify not kept: %q %v", saved.Email, saved.Notify)
	}

	// The relay comes back and a new address triggers a fresh confirmation.
	cfg.SMTPHost = host
	cfg.SMTPPort, _ = strconv.Atoi(portStr)
	r = p.post("/meet-form", "meetingkey="+adminKey+"&title=Keep+Poll+V3&email=new@example.com&description=d&timezone=UTC&slot0=2026-11-01T12:00", "")
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit save (new email): expected 303, got %d", r.StatusCode)
	}
	mail := stub.waitMail(t)
	if !strings.Contains(mail, "new@example.com") {
		t.Fatalf("confirmation for the changed address missing:\n%s", mail)
	}
	// An unchanged address sends no further confirmation.
	r = p.post("/meet-form", "meetingkey="+adminKey+"&title=Keep+Poll+V4&email=new@example.com&description=d&timezone=UTC&slot0=2026-11-01T12:00", "")
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit save (same email): expected 303, got %d", r.StatusCode)
	}
	stub.assertNone(t)
}

// TestMailFormValidation pins the form's address gate: a malformed
// address 400s with a message (independent of the UI gate, a hand-built
// submission), an empty one is accepted — and sends no confirmation.
func TestMailFormValidation(t *testing.T) {
	withStore(t, store.BackendSQLite, "meetings.db")
	app := newTestApp(t)
	stub := newSMTPStub(t)
	withSMTP(t, stub.addr, "org@kiusan.test")
	p := newPollClient(t, app)

	r := p.post("/meet-form", "title=Bad&email=nope&description=d&timezone=UTC&slot0=2026-11-01T10:00", "")
	if r.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed email: expected 400, got %d", r.StatusCode)
	}
	b := p.body(r)
	if !strings.Contains(b, "Email address is malformed") {
		t.Fatalf("malformed email: body missing the message: %q", b)
	}

	r = p.post("/vote-form", "title=NoMail&description=d&votetype=yes-no&choice0=Option+A", "")
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("empty email: expected 303, got %d", r.StatusCode)
	}
	stub.assertNone(t)
}
