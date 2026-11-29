package database

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// TimeSlice holds the candidate dates of a meeting. It persists as a JSON
// document in a single TEXT column (via GormDataType/Value/Scan), so the
// schema stays portable across every backend.
type TimeSlice []time.Time

// GormDataType tells GORM to use a plain text column.
func (TimeSlice) GormDataType() string { return "text" }

// Value implements driver.Valuer; GORM calls this before storing.
func (t TimeSlice) Value() (driver.Value, error) {
	if t == nil {
		return "[]", nil
	}
	b, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner; GORM calls this when reading.
func (t *TimeSlice) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*t = nil
		return nil
	case []byte:
		return json.Unmarshal(v, t)
	case string:
		return json.Unmarshal([]byte(v), t)
	default:
		return fmt.Errorf("database: cannot scan %T into TimeSlice", value)
	}
}

// Answer is one respondent's answer to a poll: an opaque identity token
// (ID, the identity cookie value), a display name, and the marked slots.
// Marks is keyed by the slot's absolute instant and holds "g" (available)
// or "y" (maybe); a missing key means "no" (red X).
type Answer struct {
	ID        string
	Name      string
	Marks     map[string]string
	UpdatedAt time.Time
}

// AnswerList holds a poll's answers. It persists as a JSON document in a
// single TEXT column (via GormDataType/Value/Scan) like TimeSlice, so the
// schema stays portable across every backend.
type AnswerList []Answer

// GormDataType tells GORM to use a plain text column.
func (AnswerList) GormDataType() string { return "text" }

// Value implements driver.Valuer; GORM calls this before storing.
func (a AnswerList) Value() (driver.Value, error) {
	if a == nil {
		return "[]", nil
	}
	b, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner; GORM calls this when reading.
func (a *AnswerList) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*a = nil
		return nil
	case []byte:
		if len(v) == 0 {
			*a = nil
			return nil
		}
		return json.Unmarshal(v, a)
	case string:
		if v == "" {
			*a = nil
			return nil
		}
		return json.Unmarshal([]byte(v), a)
	default:
		return fmt.Errorf("database: cannot scan %T into AnswerList", value)
	}
}

// Meeting is a meeting poll. It is stored under two random URL keys:
// Key (the user/respondent link, primary key on the relational backends)
// and AdminKey (the admin link). Both are created with the poll and never
// change, so editing the poll never invalidates a shared link.
type Meeting struct {
	Key string `gorm:"primaryKey"`
	// AdminKey is the admin link, unique across the table; every poll
	// has one, assigned by the store at creation and never changed.
	AdminKey    string `gorm:"not null;uniqueIndex"`
	Title       string `gorm:"not null"`
	Description string `gorm:"not null"`
	Email       string `gorm:"not null"`
	// Notify switches on the answer notifications: while set, the
	// admin's Email gets a mail for every answer a respondent adds or
	// edits (the organizer's own admin-link answer is excluded).
	Notify       bool `gorm:"not null;default:false"`
	HideUsers    bool `gorm:"not null;default:false"`
	SingleSignup bool `gorm:"not null;default:false"`
	// Closed stops a poll from accepting answers before its end date:
	// the admin closes a running poll and re-opens it at will. It is
	// independent of Expires — a closed poll can expire, an expired one
	// can be closed, and re-opening only clears the flag.
	Closed bool `gorm:"not null;default:false"`
	// ClosedAt stamps the moment the poll was closed; the close handler
	// sets it and the re-open handler clears it. Rows closed before this
	// column existed carry nil — FinishedAt then falls back to Expires.
	ClosedAt *time.Time `gorm:"default:null"`
	Dates    TimeSlice  `gorm:"not null"`
	// FinalSlots are the slots the admin marked final on a closed poll —
	// the slots the meeting landed on, highlighted as columns on both
	// links. The re-open handler clears them; editing prunes the ones
	// whose slots no longer exist (and a single-signup flip wipes them).
	FinalSlots TimeSlice `gorm:"not null;default:'[]'"`
	// TimeZone is the IANA zone (e.g. "Europe/Berlin") the meeting's
	// dates and times are authored in; slots are absolute instants,
	// rendered in this zone. Empty renders as UTC (the fallback a
	// no-JS form submit reaches; the form's JS always sends a zone).
	TimeZone string `gorm:"not null;default:''"`
	// Expires is when the poll stops accepting answers (end of the
	// chosen day in TimeZone); the form's enddate is optional and
	// defaults to three months, so it is always set.
	Expires time.Time `gorm:"not null"`
	// Answers are the submitted answers (identity, name, marks per slot).
	Answers AnswerList `gorm:"not null;default:'[]'"`
	// Generation advances with every store-level write; it is the
	// compare-and-set stamp of MeetingStore.Update.
	Generation int `gorm:"not null;default:0"`
}

// FinishedAt is the moment the poll stopped accepting answers: its
// closure (a closed poll can expire later) or its end date, whichever
// comes first. A closed row without a closure stamp (legacy data) falls
// back to the end date, so its deletion is only ever later, never
// earlier.
func (m *Meeting) FinishedAt() time.Time {
	if m.Closed && m.ClosedAt != nil && m.ClosedAt.Before(m.Expires) {
		return *m.ClosedAt
	}
	return m.Expires
}

// DeletionDate is when the poll's row is auto-purged by the maintenance
// job: the finished moment plus the retention in calendar months
// (AddDate, so a 31st never skips a month).
func (m *Meeting) DeletionDate(months int) time.Time {
	return m.FinishedAt().AddDate(0, months, 0)
}
