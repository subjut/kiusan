package database

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// VoteType selects a vote's answer mode. It is stored as a plain string
// (the column holds the literal), so the schema stays portable across
// every backend.
const (
	VoteTypeYes        = "yes"
	VoteTypeYesNo      = "yes-no"
	VoteTypeYesMaybeNo = "yes-maybe-no"
	VoteTypeFreeText   = "freetext"
)

// Choice is one option in a vote. ID is a stable identifier minted when
// the option is created: answers are keyed by it, so reordering the
// options never shifts a stored answer, and deleting one drops exactly
// its answers. Editing an option — changing its text *or* swapping its
// image — counts as a new option (a fresh ID), which prunes the old
// option's answers. Text is the choice's label (optional while the
// row has an image); Image is the stored option image's random ID
// (empty for a text-only row).
type Choice struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Image string `json:"image,omitempty"`
}

// ChoiceList holds a vote's choices. It persists as a JSON document in a
// single TEXT column (via GormDataType/Value/Scan) like TimeSlice, so the
// schema stays portable across every backend.
type ChoiceList []Choice

// GormDataType tells GORM to use a plain text column.
func (ChoiceList) GormDataType() string { return "text" }

// Value implements driver.Valuer; GORM calls this before storing.
func (c ChoiceList) Value() (driver.Value, error) {
	if c == nil {
		return "[]", nil
	}
	b, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner; GORM calls this when reading.
func (c *ChoiceList) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*c = nil
		return nil
	case []byte:
		return json.Unmarshal(v, c)
	case string:
		return json.Unmarshal([]byte(v), c)
	default:
		return fmt.Errorf("database: cannot scan %T into ChoiceList", value)
	}
}

// StringSlice holds a list of plain strings. It persists as a JSON
// document in a single TEXT column (via GormDataType/Value/Scan) like
// TimeSlice, so the schema stays portable across every backend.
type StringSlice []string

// GormDataType tells GORM to use a plain text column.
func (StringSlice) GormDataType() string { return "text" }

// Value implements driver.Valuer; GORM calls this before storing.
func (s StringSlice) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	b, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner; GORM calls this when reading.
func (s *StringSlice) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*s = nil
		return nil
	case []byte:
		return json.Unmarshal(v, s)
	case string:
		return json.Unmarshal([]byte(v), s)
	default:
		return fmt.Errorf("database: cannot scan %T into StringSlice", value)
	}
}

// VoteImageKind selects one of the two stored sizes of an option image.
// Both are re-encoded JPEGs produced by the upload pipeline (the original
// bytes are discarded), so the column is a plain bytea — portable across
// every backend.
const (
	VoteImageKindThumb = "thumb" // ~256px max: the answers-table column header
	VoteImageKindFull  = "full"  // ~1024px max: the click-to-open lightbox
)

// VoteImage is one stored size of a vote option's image. The image is
// keyed by a random ID — the value stored in Choice.Image — and by its
// kind (thumb / full); PutVoteImage stores both sizes under one ID.
type VoteImage struct {
	ID      string `gorm:"primaryKey"`
	Kind    string `gorm:"primaryKey"`
	Data    []byte `gorm:"not null"`
	Created time.Time
}

// VoteAnswer is one respondent's answer to a vote. In mark mode, Marks
// maps choice ID to "y", "m", or "n" ("m" only in a yes-maybe-no vote).
// In free-text mode, Notes maps choice ID to the voter's text. Only one
// of the two maps is populated, determined by Vote.VoteType.
type VoteAnswer struct {
	ID        string
	Name      string
	Marks     map[string]string
	Notes     map[string]string
	UpdatedAt time.Time
}

// VoteAnswerList holds a vote's answers. It persists as a JSON document
// in a single TEXT column (via GormDataType/Value/Scan) like AnswerList,
// so the schema stays portable across every backend.
type VoteAnswerList []VoteAnswer

// GormDataType tells GORM to use a plain text column.
func (VoteAnswerList) GormDataType() string { return "text" }

// Value implements driver.Valuer; GORM calls this before storing.
func (v VoteAnswerList) Value() (driver.Value, error) {
	if v == nil {
		return "[]", nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner; GORM calls this when reading.
func (v *VoteAnswerList) Scan(value any) error {
	switch val := value.(type) {
	case nil:
		*v = nil
		return nil
	case []byte:
		if len(val) == 0 {
			*v = nil
			return nil
		}
		return json.Unmarshal(val, v)
	case string:
		if val == "" {
			*v = nil
			return nil
		}
		return json.Unmarshal([]byte(val), v)
	default:
		return fmt.Errorf("database: cannot scan %T into VoteAnswerList", value)
	}
}

// Vote is a choice poll. It is stored under two random URL keys:
// Key (the user/respondent link, primary key) and AdminKey (the admin
// link). Both are created with the vote and never change, so editing the
// vote never invalidates a shared link.
type Vote struct {
	Key         string `gorm:"primaryKey"`
	AdminKey    string `gorm:"not null;uniqueIndex"`
	Title       string `gorm:"not null"`
	Description string `gorm:"not null"`
	Email       string `gorm:"not null"`
	// Notify switches on the answer notifications: while set, the
	// admin's Email gets a mail for every answer a respondent adds or
	// edits (the organizer's own admin-link answer is excluded).
	Notify    bool `gorm:"not null;default:false"`
	HideUsers bool `gorm:"not null;default:false"`
	// SingleChoice limits a voter to one "y" mark (mark mode) or one
	// non-empty note (free-text mode). It is only valid with the yes and
	// freetext types — a voter who may pick only one option can neither
	// mark no nor hedge with a maybe.
	SingleChoice bool `gorm:"not null;default:false"`
	// MustAnswer requires a non-neutral answer for every option before
	// the voter can submit. It is invalid with SingleChoice (one pick
	// cannot answer every option) and the yes type (the only mark is a
	// yes, which must-answer would force on every option).
	MustAnswer bool `gorm:"not null;default:false"`
	// HideTotals keeps the answers table' totals rows off the user page;
	// the admin page keeps them (like HideUsers).
	HideTotals bool `gorm:"not null;default:false"`
	// VoteType selects the answer mode: a yes-toggle, yes-no marks,
	// yes-maybe-no marks, or a free-text note per choice.
	VoteType string `gorm:"not null;default:'yes-no'"`
	// Closed stops a vote from accepting answers before its end date.
	Closed bool `gorm:"not null;default:false"`
	// ClosedAt stamps the moment the vote was closed; the close handler
	// sets it and the re-open handler clears it. Rows closed before this
	// column existed carry nil — FinishedAt then falls back to Expires.
	ClosedAt *time.Time `gorm:"default:null"`
	Choices  ChoiceList `gorm:"not null"`
	// FinalChoices are the stable option IDs the admin marked final on a
	// closed vote — the options the decision landed on, highlighted as
	// columns on both links. The re-open handler clears them; editing
	// prunes the ones whose options no longer exist.
	FinalChoices StringSlice    `gorm:"not null;default:'[]'"`
	Expires      time.Time      `gorm:"not null"`
	Answers      VoteAnswerList `gorm:"not null;default:'[]'"`
	// Generation advances with every store-level write; it is the
	// compare-and-set stamp of VoteStore.UpdateVote.
	Generation int `gorm:"not null;default:0"`
}

// FinishedAt is the moment the vote stopped accepting answers: its
// closure (a closed vote can expire later) or its end date, whichever
// comes first. A closed row without a closure stamp (legacy data) falls
// back to the end date, so its deletion is only ever later, never
// earlier.
func (v *Vote) FinishedAt() time.Time {
	if v.Closed && v.ClosedAt != nil && v.ClosedAt.Before(v.Expires) {
		return *v.ClosedAt
	}
	return v.Expires
}

// DeletionDate is when the vote's row is auto-purged by the maintenance
// job: the finished moment plus the retention in calendar months
// (AddDate, so a 31st never skips a month).
func (v *Vote) DeletionDate(months int) time.Time {
	return v.FinishedAt().AddDate(0, months, 0)
}
