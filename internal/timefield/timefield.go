// Package timefield parses and validates the values of a task's time fields:
// due and start hold a Moment, an ISO date or an RFC 3339 date-time with an
// offset, and recur holds a Rule, an RFC 5545 RRULE kept as text after a
// syntax check. Both keep the accepted text verbatim, so a value written back
// is the value read; compare them with Equal, never with ==.
package timefield

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ErrInvalid reports a value that is not a valid time field value; the
// wrapping error says what is wrong with it.
var ErrInvalid = errors.New("invalid time field value")

// maxValueBytes is the most bytes a value may hold: capcom's limit on one ext
// value (MaxExtValueBytes in its internal issue package, which Go forbids
// importing), so every accepted value can be stored.
const maxValueBytes = 1024

// dateLayout is the layout of a date-only Moment.
const dateLayout = "2006-01-02"

// localDateTimeLayout is an RFC 3339 date-time without its offset, parsed
// only to tell the caller that an offset is missing.
const localDateTimeLayout = "2006-01-02T15:04:05"

// localDateTimePattern is the strict RFC 3339 shape of a date-time without its
// offset: two digits for every field but the year and a '.' before any
// fractional seconds.
const localDateTimePattern = `\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?`

// dateTimeShape and localDateTimeShape hold a date-time to RFC 3339's shape,
// with and without its offset; time.Parse checks only the ranges of the
// fields, and with time.RFC3339 it also accepts a one-digit hour, a ',' before
// fractional seconds and an offset of 24 hours or 60 minutes (go.dev/issue/54580).
var (
	dateTimeShape      = regexp.MustCompile(`^` + localDateTimePattern + `(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$`)
	localDateTimeShape = regexp.MustCompile(`^` + localDateTimePattern + `$`)
)

// rulePrefix is the iCalendar property name a Rule must not carry.
const rulePrefix = "RRULE:"

// Rule part names with a check of their own.
const (
	partFrequency = "FREQ"
	partUntil     = "UNTIL"
	partCount     = "COUNT"
)

// ruleParts holds RFC 5545's RRULE part names.
var ruleParts = map[string]bool{
	partFrequency: true,
	partUntil:     true,
	partCount:     true,
	"INTERVAL":    true,
	"BYSECOND":    true,
	"BYMINUTE":    true,
	"BYHOUR":      true,
	"BYDAY":       true,
	"BYMONTHDAY":  true,
	"BYYEARDAY":   true,
	"BYWEEKNO":    true,
	"BYMONTH":     true,
	"BYSETPOS":    true,
	"WKST":        true,
}

// frequencies holds RFC 5545's FREQ values.
var frequencies = map[string]bool{
	"SECONDLY": true,
	"MINUTELY": true,
	"HOURLY":   true,
	"DAILY":    true,
	"WEEKLY":   true,
	"MONTHLY":  true,
	"YEARLY":   true,
}

// Moment is a due or start value: a date (2026-12-24) or a date-time with an
// offset (2026-12-24T10:00:00+01:00). It keeps the text it was parsed from.
// The zero Moment holds no value.
type Moment struct {
	// text is the accepted text, verbatim.
	text string

	// at is the instant text names; a date is its midnight in UTC.
	at time.Time

	// isDate reports whether text is a date without a time of day.
	isDate bool
}

// ParseMoment parses text as an ISO 8601 date (2006-01-02) or a strict RFC 3339
// date-time with an explicit offset (Z included, fractional seconds after a
// '.' allowed, an offset from -23:59 to +23:59). It refuses everything else, a
// date-time without an offset and text over capcom's 1 KiB ext value limit
// among them, with an error that wraps ErrInvalid.
func ParseMoment(text string) (Moment, error) {
	if err := checkLength(text); err != nil {
		return Moment{}, err
	}

	if date, err := time.Parse(dateLayout, text); err == nil {
		return Moment{text: text, at: date, isDate: true}, nil
	}

	if at, err := time.Parse(time.RFC3339, text); err == nil {
		if !dateTimeShape.MatchString(text) {
			return Moment{}, fmt.Errorf(
				"%w: %q: a date-time needs a two-digit hour, a '.' before fractional seconds and an offset of Z or ±hh:mm with hh 00-23 and mm 00-59",
				ErrInvalid,
				text,
			)
		}
		return Moment{text: text, at: at}, nil
	}

	if localDateTimeShape.MatchString(text) {
		if _, err := time.Parse(localDateTimeLayout, text); err == nil {
			return Moment{}, fmt.Errorf("%w: %q: a date-time needs an offset, such as Z or +01:00", ErrInvalid, text)
		}
	}
	return Moment{}, fmt.Errorf(
		"%w: %q is neither a date (2006-01-02) nor a date-time with an offset (2006-01-02T15:04:05+01:00)",
		ErrInvalid,
		text,
	)
}

// String returns the text the Moment was parsed from, verbatim; "" for the
// zero Moment.
func (m Moment) String() string {
	return m.text
}

// IsDate reports whether the Moment is a date without a time of day.
func (m Moment) IsDate() bool {
	return m.isDate
}

// Equal reports whether m and other name the same value: both dates of the
// same day, or both date-times of the same instant, whatever their offsets.
func (m Moment) Equal(other Moment) bool {
	return m.isDate == other.isDate && m.at.Equal(other.at)
}

// Rule is a recur value: an RFC 5545 RRULE value such as FREQ=WEEKLY;BYDAY=MO,
// kept as text. Only its syntax is checked; its meaning belongs to the
// recurrence work. The zero Rule holds no value.
type Rule struct {
	// text is the accepted text, verbatim.
	text string
}

// ParseRule checks text as an RRULE value: ;-separated NAME=VALUE parts with
// non-empty values, each name one of RFC 5545's RRULE parts (in upper case)
// at most once, FREQ present with a valid frequency, and not both UNTIL and
// COUNT. It refuses an RRULE: prefix and text over capcom's 1 KiB ext value
// limit. Values other than FREQ's are not checked. Every error wraps
// ErrInvalid.
func ParseRule(text string) (Rule, error) {
	if err := checkLength(text); err != nil {
		return Rule{}, err
	}
	if strings.HasPrefix(strings.ToUpper(text), rulePrefix) {
		return Rule{}, fmt.Errorf("%w: %q: give the rule without its %s prefix", ErrInvalid, text, rulePrefix)
	}

	parts, err := splitRule(text)
	if err != nil {
		return Rule{}, err
	}

	frequency, hasFrequency := parts[partFrequency]
	if !hasFrequency {
		return Rule{}, fmt.Errorf("%w: %q: a rule needs a %s part", ErrInvalid, text, partFrequency)
	}
	if !frequencies[frequency] {
		return Rule{}, fmt.Errorf("%w: %q: %s=%s is not a frequency", ErrInvalid, text, partFrequency, frequency)
	}
	_, hasUntil := parts[partUntil]
	_, hasCount := parts[partCount]
	if hasUntil && hasCount {
		return Rule{}, fmt.Errorf("%w: %q: a rule has %s or %s, not both", ErrInvalid, text, partUntil, partCount)
	}
	return Rule{text: text}, nil
}

// String returns the text the Rule was parsed from, verbatim; "" for the zero
// Rule.
func (r Rule) String() string {
	return r.text
}

// Equal reports whether r and other hold the same text.
func (r Rule) Equal(other Rule) bool {
	return r.text == other.text
}

// splitRule splits an RRULE value into its parts by name, refusing a part that
// is not NAME=VALUE, an empty value, an unknown name or a repeated one.
func splitRule(text string) (map[string]string, error) {
	parts := make(map[string]string)
	for _, part := range strings.Split(text, ";") {
		name, value, hasValue := strings.Cut(part, "=")
		if !hasValue || value == "" {
			return nil, fmt.Errorf("%w: %q: part %q is not NAME=VALUE", ErrInvalid, text, part)
		}
		if !ruleParts[name] {
			return nil, fmt.Errorf("%w: %q: %q is not an RRULE part", ErrInvalid, text, name)
		}
		if _, isRepeated := parts[name]; isRepeated {
			return nil, fmt.Errorf("%w: %q: part %s appears more than once", ErrInvalid, text, name)
		}
		parts[name] = value
	}
	return parts, nil
}

// checkLength refuses text over maxValueBytes bytes.
func checkLength(text string) error {
	if len(text) > maxValueBytes {
		return fmt.Errorf("%w: the value is %d bytes; at most %d are allowed", ErrInvalid, len(text), maxValueBytes)
	}
	return nil
}
