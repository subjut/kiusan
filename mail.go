package main

import (
	"context"
	"crypto/tls"
	"log"
	"strings"
	"time"

	mail "github.com/wneessen/go-mail"

	"github.com/gofiber/fiber/v3"
)

// mail.go — the mail backend (the external SMTP relay).
//
// A mail is only sent while the relay is configured (KIUSAN_SMTP_HOST +
// KIUSAN_SMTP_FROM, see config.go). Sends are async (a goroutine, bounded
// by mailTimeout) and failures are logged, never surfaced: a dead relay
// must not block a request or fail a poll submission.

// mailTimeout bounds the dial, the SMTP handshake, and the transfer of
// one mail.
const mailTimeout = 10 * time.Second

// mailTarget is one outgoing mail: the recipient plus the localized
// subject and body (the handlers build both, in the submitter's locale).
// A zero target (to == "") is not sent.
type mailTarget struct {
	to      string
	subject string
	body    string
}

// mailClient builds the SMTP client from the runtime config; a nil client
// (with an error) means the feature is off or the config is bad.
func mailClient() (*mail.Client, error) {
	if !cfg.smtpConfigured() {
		return nil, nil
	}
	opts := []mail.Option{
		mail.WithPort(cfg.SMTPPort),
		mail.WithTimeout(mailTimeout),
	}
	switch cfg.SMTPSSL {
	case "implicit":
		// Direct TLS (the classic port 465): the ServerName pins the
		// certificate check to the configured host.
		opts = append(opts,
			mail.WithSSL(),
			mail.WithTLSConfig(&tls.Config{ServerName: cfg.SMTPHost}))
	case "insecure":
		// Plaintext (the local test relay), no encryption upgrade.
		opts = append(opts, mail.WithTLSPolicy(mail.NoTLS))
	default: // starttls (the default)
		opts = append(opts,
			mail.WithTLSPolicy(mail.TLSMandatory),
			mail.WithTLSConfig(&tls.Config{ServerName: cfg.SMTPHost}))
	}
	if cfg.SMTPUser != "" {
		opts = append(opts,
			mail.WithUsername(cfg.SMTPUser),
			mail.WithPassword(cfg.SMTPPassword),
			// go-mail v0.8.x: WithUsername/WithPassword alone are stored
			// but *never used* — without an explicitly selected mechanism
			// the client's auth type stays at its NoAuth default and no
			// AUTH command is sent at all, so the relay rejects the send
			// as "not logged in". AutoDiscover picks the strongest
			// mechanism the relay advertises that is safe for the
			// connection's encryption state (SCRAM over plaintext,
			// PLAIN/LOGIN over TLS) — Proton's relay answers it with PLAIN.
			mail.WithSMTPAuth(mail.SMTPAuthAutoDiscover),
		)
	}
	return mail.NewClient(cfg.SMTPHost, opts...)
}

// sendMail delivers one mail asynchronously; a zero target or an
// unconfigured relay is a no-op, and failures are logged only.
func sendMail(t mailTarget) {
	if t.to == "" || !cfg.smtpConfigured() {
		return
	}
	client, err := mailClient()
	if err != nil {
		log.Printf("mail: bad SMTP config: %v", err)
		return
	}
	// Capture the sender here, in the caller's goroutine: the async send
	// must not read the config global (it is immutable in production, but
	// the test suites mutate it while a send is in flight — a data race).
	from := cfg.SMTPFrom
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
		defer cancel()
		m := mail.NewMsg()

		// The sender (configured) and recipient (gated by
		// validEmailAddr at the form) are both already valid addresses,
		// so the parse errors are expected not to occur.
		_ = m.From(from)

		_ = m.To(t.to)
		m.Subject(t.subject)
		m.SetBodyString(mail.TypeTextPlain, t.body)
		if err := client.DialAndSendWithContext(ctx, m); err != nil {
			log.Printf("mail: sending to %s: %v", t.to, err)
		}
	}()
}

// fillText substitutes the single-brace placeholders of a localized mail
// template (the catalogs never carry {{...}}).
func fillText(tpl string, r map[string]string) string {
	out := tpl
	for k, v := range r {
		out = strings.ReplaceAll(out, "{"+k+"}", v)
	}
	return out
}

// confirmMail is the admin's "you created the poll" confirmation,
// carrying both links (the absURL origin). A zero target while the relay
// is off or the poll carries no email.
func confirmMail(c fiber.Ctx, kindKey, title, userLink, adminLink, to string) mailTarget {
	if !cfg.smtpConfigured() || to == "" {
		return mailTarget{}
	}
	return mailTarget{
		to: to,
		subject: fillText(translator.MustLocalize(c, "email.confirmSubject"), map[string]string{
			"title": title,
		}),
		body: fillText(translator.MustLocalize(c, "email.confirmBody"), map[string]string{
			"kind":  translator.MustLocalize(c, kindKey),
			"title": title,
			"user":  userLink,
			"admin": adminLink,
		}),
	}
}

// notifyAnswerMail is the "a respondent answered" notification — the
// admin's opt-in (the entity's Notify flag). A zero target while the
// relay is off, the flag is unset, or the poll carries no email.
func notifyAnswerMail(c fiber.Ctx, email string, notify bool, title, adminLink, name string, updated bool) mailTarget {
	if !cfg.smtpConfigured() || !notify || email == "" {
		return mailTarget{}
	}
	actionKey := "email.notifyAdded"
	if updated {
		actionKey = "email.notifyUpdated"
	}
	action := translator.MustLocalize(c, actionKey)
	return mailTarget{
		to: email,
		subject: fillText(translator.MustLocalize(c, "email.notifySubject"), map[string]string{
			"title":  title,
			"action": action,
		}),
		body: fillText(translator.MustLocalize(c, "email.notifyBody"), map[string]string{
			"name":   name,
			"action": action,
			"title":  title,
			"admin":  adminLink,
		}),
	}
}

// validEmailAddr reports whether raw is a syntactically valid address
// (RFC 5322, the same parser the send path uses); an empty raw is fine —
// the field is optional.
func validEmailAddr(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	return mail.NewMsg().From(raw) == nil
}
