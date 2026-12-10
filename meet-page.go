package main

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/subjut/kiusan/database"
)

// ---- meeting page ----

// The answers table's column slot: the slot's absolute instant as the
// form row's field name, and its date label in the poll's zone (the
// closed admin view's footer-row toggle button's tooltip — a midnight
// slot is date-only, a timed one date + time).
type formSlot struct {
	Key   string
	Label string
}

// The table header's cells: a year row (each year cell spanning that
// year's date columns), a date row (day/month/weekday in as few lines as
// the narrowest date column allows — consistently, on every date — each
// cell spanning that date's time columns), and a time sub-row when any
// slot has a time.
type timeCell struct {
	Slot string // "" for a midnight slot in a timed poll (renders the dash)
	Text string
}

type headerYear struct {
	year  int
	Label string
	Slot  string // first slot of the year (the client formats the label)
	Span  int
}

type headerDate struct {
	dayKey string
	day    time.Time
	Label  string // day/month/weekday, newline-separated per line
	Title  string // tooltip: "Mon 30 Nov 2026"
	Slot   string // first slot of the date (the client formats the label)
	Lines  int    // label line count 1|2|3 (data-lines)
	Span   int
	Times  []timeCell
}

// One visible respondent's row: their name, the per-slot marks (the form
// row's hidden-input values), the mark glyphs for a static row's cells,
// and the mark buttons' pressed states.
type respCol struct {
	ID, Name string
	IsOwn    bool
	Marks    []string // per slot: "g" | "y" | "" (the form row's hidden-input values)
	Syms     []string // per slot: the mark glyph in a static row's cell
	Csls     []string // per slot: g | y | r | "" (static row cells: r renders red + ✗, "" neutral)
	Fcls     []string // per slot: st-g | st-y | st-r | "" (form cells: unmarked stays neutral)
	PressG   []string
	PressY   []string
	// PressR: the red "no" button's pressed state — set only while the
	// slot is explicitly marked "r" (an unmarked slot is neutral).
	PressR []string
	Last   bool // set on the last respondent row (the table's last content row when the totals are hidden)
}

// meetingPage is the meeting page's page data (the timezone, the table
// header and the answer columns on top of the shared answer page).
type meetingPage struct {
	answerPage
	Tz          string
	TzName      string
	Single      bool
	Slots       []formSlot
	Header      []headerDate
	HeaderYears []headerYear
	HasTime     bool
	Cols        []respCol
	FormCol     respCol
	// Totals: the summary rows (per-slot yes counts, and yes + maybe
	// counts), rendered as the table's last rows — nil when the totals
	// are hidden for this view (a single-signup poll, or the user page of
	// a poll with hidden respondents).
	Totals []totalsRow
	// HasFooter: whether the table's borderless footer row renders (the
	// closed admin view's toggle buttons, or the final columns' "Final!"
	// labels on both links) — the row above it carries the final frame's
	// bottom edge.
	HasFooter bool
	// IcsLink: the .ics download on this link (the viewer's own single-
	// slot choice, a closed poll's final slots), empty while the content
	// rules carry no slot — no download, then, in either view.
	IcsLink string
}

// meetingHandler renders the poll page for a user or admin link: the same
// page, with the admin link adding the copyable links, the edit-poll
// button and the per-row edit/delete icons on every answer.
func meetingHandler(c fiber.Ctx) error {
	m, isAdmin, err := resolveMeeting(c.Params("+"))
	if err != nil {
		return sendInternal(c, err)
	}
	if m == nil {
		// A link that resolves to no poll — deleted, or never created —
		// gets the gone page, a 404 with its own message.
		return linkGone(c)
	}

	now := time.Now()
	ended := pollEnded(m, now)
	closed := m.Closed
	identity := ensureIdentityCookie(c, cookieName(m), m.Expires, m.Closed, now)
	own := findAnswer(m.Answers, identity)

	// The one form row in the answers table: the empty last row while the
	// viewer has no answer yet, or — opened with ?edit=<id> — that
	// respondent's row turned into the form in place. A user link may only
	// open its own row; an admin link any row, with someone else's row
	// posting through the capability admin edit endpoint (the own row
	// posts through the cookie identity like a respondent's).
	viewKey := m.Key
	if isAdmin {
		viewKey = m.AdminKey
	}
	editParam := strings.TrimSpace(c.Query("edit"))
	var other *database.Answer
	if editParam != "" {
		other = findAnswer(m.Answers, editParam)
	}
	var formTarget *database.Answer
	formID := ""
	formNew := false
	formAction := "/meet/" + viewKey + "/answer"
	formRespondentID := ""
	if !ended && !closed {
		switch {
		case own != nil && editParam == identity:
			formTarget = own
			formID = own.ID
		case isAdmin && other != nil && other.ID != identity:
			formTarget = other
			formID = other.ID
			formAction = "/meet/" + m.AdminKey + "/answer/edit"
			formRespondentID = other.ID
		case own == nil:
			formNew = true
		}
	}
	formName := ""
	if formTarget != nil {
		formName = formTarget.Name
	}

	// All slots are shown in the meeting's timezone (UTC when none was
	// set) so the display never depends on the server's timezone.
	loc, lerr := time.LoadLocation(m.TimeZone)
	if lerr != nil {
		loc = time.UTC
	}
	// tz is the raw IANA name for the client's Intl formatting (data-tz);
	// tzName is its display form (zoneLabel: underscores as spaces, UTC±N
	// for the fixed-offset tail).
	tz := m.TimeZone
	if tz == "" {
		tz = "UTC"
	}
	tzName := zoneLabel(tz)
	ends := m.Expires.In(loc).Format("2006-01-02")
	endsKey := slotKey(m.Expires)
	// The auto-deletion date (finished + retention) always shows on the
	// meta line; the closure moment, a datetime, only while the poll is
	// closed and stamped (legacy closed rows carry no stamp).
	deletes := m.DeletionDate(cfg.FinishedTTL)
	closedAt := ""
	var closedAtKey string
	if m.Closed && m.ClosedAt != nil {
		closedAt = m.ClosedAt.In(loc).Format("2 Jan 2006 15:04")
		closedAtKey = slotKey(*m.ClosedAt)
	}
	// The final marks' slot keys: the columns both links highlight (the
	// admin view adds the header's toggle buttons).
	finalKeys := make([]string, 0, len(m.FinalSlots))
	for _, d := range m.FinalSlots {
		finalKeys = append(finalKeys, slotKey(d))
	}

	// Display order: chronological. Storage order follows the form's chip
	// order, which can be out of order, and marks are keyed by the slot's
	// absolute instant, so sorting a display copy is safe.
	dates := make([]time.Time, len(m.Dates))
	copy(dates, m.Dates)
	sort.Slice(dates, func(i, j int) bool { return dates[i].Before(dates[j]) })

	// Table column slots, prefilled with the form target's marks.
	markSym := func(v string) (sym, cls string) {
		switch v {
		case "g":
			return "✓", "g"
		case "y":
			return "(✓)", "y"
		case "r":
			return "✗", "r"
		}
		return "", "" // unmarked: neutral, no glyph
	}
	slots := make([]formSlot, 0, len(dates))
	for _, d := range dates {
		dl := d.In(loc)
		label := dl.Format("2 Jan 2006")
		if dl.Hour() != 0 || dl.Minute() != 0 {
			label = dl.Format("2 Jan 2006 15:04")
		}
		slots = append(slots, formSlot{Key: slotKey(d), Label: label})
	}

	// Header rows: a year row (each year cell spanning that year's date
	// columns), a date row (day/month/weekday in as few lines as the
	// narrowest date column allows — consistently, on every date — each
	// cell spanning that date's time columns), and a time sub-row when any
	// slot has a time.
	headerYears := make([]headerYear, 0)
	header := make([]headerDate, 0)
	hasTime := false
	for _, d := range dates {
		t := d.In(loc)
		y := t.Year()
		if n := len(headerYears); n == 0 || headerYears[n-1].year != y {
			headerYears = append(headerYears, headerYear{year: y,
				Label: strconv.Itoa(int(y)), Slot: slotKey(d)})
		}
		headerYears[len(headerYears)-1].Span++
		dayKey := t.Format("2006-01-02")
		if n := len(header); n == 0 || header[n-1].dayKey != dayKey {
			header = append(header, headerDate{dayKey: dayKey, day: t,
				Title: t.Format("Mon 2 Jan 2006"), Slot: slotKey(d)})
		}
		g := &header[len(header)-1]
		g.Span++
		cell := timeCell{Text: "—"} // —: a date-only slot in a timed poll
		if t.Hour() != 0 || t.Minute() != 0 {
			cell = timeCell{Slot: slotKey(d), Text: t.Format("15:04")}
			hasTime = true
		}
		g.Times = append(g.Times, cell)
	}
	// The date label uses as few lines as fit the narrowest date column
	// (without stretching the 44px slot columns), applied to every date
	// so the header reads consistently: three lines when any date has one
	// slot column, two when the narrowest has two, one when every date
	// has three or more.
	minSpan := 0
	for i := range header {
		if minSpan == 0 || header[i].Span < minSpan {
			minSpan = header[i].Span
		}
	}
	for i := range header {
		t := header[i].day
		switch {
		case minSpan <= 1:
			header[i].Lines = 3
			header[i].Label = t.Format("2") + "\n" +
				t.Format("Jan") + "\n" + t.Format("Mon")
		case minSpan == 2:
			header[i].Lines = 2
			header[i].Label = t.Format("2 Jan") + "\n" + t.Format("Mon")
		default:
			header[i].Lines = 1
			header[i].Label = t.Format("2 Jan Mon")
		}
	}

	// The respondents visible on this page.
	var shown database.AnswerList
	switch {
	case isAdmin || !m.HideUsers:
		shown = m.Answers
	case own != nil:
		shown = database.AnswerList{*own}
	}
	cols := make([]respCol, 0, len(shown))
	for i := range shown {
		marks := make([]string, len(dates))
		syms := make([]string, len(dates))
		csls := make([]string, len(dates))
		fcls := make([]string, len(dates))
		pg := make([]string, len(dates))
		py := make([]string, len(dates))
		pr := make([]string, len(dates))
		for j, d := range dates {
			v := shown[i].Marks[slotKey(d)]
			marks[j] = v
			s, cl := markSym(v)
			syms[j] = s
			csls[j] = cl
			if cl != "" {
				fcls[j] = "st-" + cl // unmarked stays neutral (no class)
			}
			pg[j] = pressAttr(v == "g")
			py[j] = pressAttr(v == "y")
			pr[j] = pressAttr(v == "r")
		}
		cols = append(cols, respCol{ID: shown[i].ID, Name: shown[i].Name, IsOwn: shown[i].ID == identity,
			Marks: marks, Syms: syms, Csls: csls, Fcls: fcls, PressG: pg, PressY: py, PressR: pr})
	}
	if len(cols) > 0 {
		cols[len(cols)-1].Last = true
	}

	// The form row renders as the table's last row (next to the save/
	// cancel bar below the answers): the edited respondent's row is
	// skipped in the loop above and carried here, prefilled. The row is
	// found by id because cols' order follows the visible respondents.
	var formCol respCol
	if formID != "" {
		for _, col := range cols {
			if col.ID == formID {
				formCol = col
				break
			}
		}
	}

	// The totals rows: per-slot yes counts and yes + maybe counts, each
	// cell counting the respondents who marked that slot (over the stored
	// answers — the form row's in-flight state is not part of it). Hidden
	// on a single-signup poll — one slot per answer makes the counts
	// meaningless — and, with hidden respondents, on the user page; the
	// admin page keeps them.
	var totals []totalsRow
	if !m.SingleSignup && (isAdmin || !m.HideUsers) {
		yes := make([]int, len(dates))
		both := make([]int, len(dates))
		for _, a := range m.Answers {
			for i, d := range dates {
				switch a.Marks[slotKey(d)] {
				case "g":
					yes[i]++
					both[i]++
				case "y":
					both[i]++
				}
			}
		}
		// Both rows count availability (the combined row is the
		// affirmative one, too), so both take the yes styling.
		totals = []totalsRow{
			{NameKey: "totals.yes", Name: translator.MustLocalize(c, "totals.yes"),
				Cls: "tot-g", Mark: "g", Sym: "✓", Values: yes, Max: rowMax(yes)},
			{NameKey: "totals.yes_maybe", Name: translator.MustLocalize(c, "totals.yes_maybe"),
				Cls: "tot-g", Mark: "g", Sym: "✓", Sym2: "(✓)", Values: both, Max: rowMax(both)},
		}
		totals[len(totals)-1].Last = true
	}

	// The page's forms post through the same link the page is viewed on, so
	// the handlers' back-redirect lands on this page (the admin stays on the
	// admin page after answering, editing, or deleting an answer there).
	csrf := ""
	if identity != "" && !ended && !closed {
		csrf = csrfToken(identity)
	}
	submitKey := "meet.submitAnswer"
	if formID != "" {
		submitKey = "meet.saveChanges"
	}
	// The .ics download on this link: the viewer's own single-slot choice
	// (single-signup — their "yes" mark; explicit "no" marks are not a
	// meeting) or the poll's final slots (a closed regular poll), shown
	// while the answers table shows (closed polls, open and not-ended
	// ones).
	ownYes := false
	for _, v := range marksOf(own) {
		if v == "g" {
			ownYes = true
			break
		}
	}
	var icsLink string
	if (closed || !ended) && ((m.SingleSignup && ownYes) || len(m.FinalSlots) > 0) {
		icsLink = "/meet/" + viewKey + "/ics"
	}
	return renderPage(c, "meet", "pagetitle.meet", m.Title, &pageData{
		Meet: &meetingPage{
			answerPage: answerPage{
				c:           c,
				Title:       m.Title,
				Description: m.Description,
				Email:       m.Email,
				Ends:        ends,
				EndsKey:     endsKey,
				Deletes:     deletes.In(loc).Format("2006-01-02"),
				DeletesKey:  slotKey(deletes),
				ClosedAt:    closedAt,
				ClosedAtKey: closedAtKey,
				Ended:       ended,
				Closed:      closed,
				IsAdmin:     isAdmin,
				UserLink:    absURL(c, "/meet/"+m.Key),
				AdminLink:   absURL(c, "/meet/"+m.AdminKey),
				TotalsKey:   m.Key,
				EditLink:    "/meet-form/edit/" + m.AdminKey,
				// The lifecycle forms post through the admin link (a
				// capability URL) — they only render in the admin view.
				CloseAction:      "/meet/" + m.AdminKey + "/close",
				ReopenAction:     "/meet/" + m.AdminKey + "/reopen",
				DeletePollAction: "/meet/" + m.AdminKey + "/delete",
				FinalAction:      "/meet/" + m.AdminKey + "/final",
				Final:            finalKeys,
				HasFinal:         len(m.FinalSlots) > 0,
				ReopenWarnKey:    "meet.reopenWarn",
				SelfLink:         "/meet/" + viewKey,
				FormNew:          formNew,
				FormID:           formID,
				FormName:         formName,
				FormAction:       formAction,
				FormRespondentID: formRespondentID,
				DeleteAction:     "/meet/" + viewKey + "/answer/delete",
				// CSRF travels with the forms that post through the cookie
				// identity: the form row (unless it posts through the
				// capability admin edit endpoint) and, in the user view, the
				// delete form.
				AnswerCSRF: csrf != "" && formRespondentID == "" && (formNew || formID != ""),
				DelCSRF:    csrf != "" && !isAdmin,
				CSRFToken:  csrf,
				// Attribute-context strings, precomputed (see meetFormHandler).
				CopyTitle:         translator.MustLocalize(c, "meet.copyTitle"),
				TableAria:         translator.MustLocalize(c, "meet.tableAria"),
				NameAria:          translator.MustLocalize(c, "meet.nameAria"),
				EditAnswer:        translator.MustLocalize(c, "meet.editAnswer"),
				DeleteAnswer:      translator.MustLocalize(c, "meet.deleteAnswer"),
				NamePh:            translator.MustLocalize(c, "meet.namePh"),
				SubmitAnswerKey:   submitKey,
				SubmitAnswerLabel: translator.MustLocalize(c, submitKey),
			},
			Tz:          tz,
			TzName:      tzName,
			Single:      m.SingleSignup,
			Slots:       slots,
			Header:      header,
			HeaderYears: headerYears,
			HasTime:     hasTime,
			Cols:        cols,
			FormCol:     formCol,
			Totals:      totals,
			HasFooter:   (isAdmin && closed && !m.SingleSignup) || len(m.FinalSlots) > 0,
			IcsLink:     icsLink,
		},
	})
}

// meetIcsHandler serves the poll's .ics download on either link: the
// viewer's own single-slot choice (single-signup — at most one mark) or,
// for a regular poll, its final slots. No downloadable slot, no file:
// a 404. A plain 404, like the other capability-adjacent read and the
// answer/lifecycle endpoints.
// marksOf is the answer's mark values (empty while the answer is nil),
// for the calls that only care about the values, not the slot keys.
func marksOf(a *database.Answer) []string {
	if a == nil {
		return nil
	}
	values := make([]string, 0, len(a.Marks))
	for _, v := range a.Marks {
		values = append(values, v)
	}
	return values
}

func meetIcsHandler(c fiber.Ctx) error {
	m, _, err := resolveMeeting(c.Params("+"))
	if err != nil {
		return sendInternal(c, err)
	}
	if m == nil {
		return notFoundHandler(c)
	}
	var slots []time.Time
	if m.SingleSignup {
		// The viewer's own stored answer: the slot the meeting landed on
		// for them. The identity cookie is read, not minted — a download
		// creates no identity.
		identity := c.Cookies(cookieName(m))
		if identity == "" {
			return notFoundHandler(c)
		}
		a := findAnswer(m.Answers, identity)
		if a == nil {
			return notFoundHandler(c)
		}
		for k, v := range a.Marks {
			// Only the "yes" (g) mark is a signed-up slot — an explicit
			// "no" (r) is a rejection, not a meeting to download.
			if v != "g" {
				continue
			}
			// slotKey is the mark key's format (the slot's absolute UTC
			// instant, minutes).
			s, perr := time.Parse("2006-01-02T15:04Z07:00", k)
			if perr != nil {
				continue
			}
			slots = append(slots, s)
		}
	} else {
		slots = m.FinalSlots
	}
	if len(slots) == 0 {
		return notFoundHandler(c)
	}
	body := buildMeetingICS(m, slots, time.Now())
	c.Set("Content-Type", "text/calendar; charset=utf-8")
	c.Set("Content-Disposition", "attachment; filename=\""+icsFilename(m.Title)+"\"")
	return c.SendString(body)
}
