package timefield

import (
	"errors"
	"strings"
	"testing"
)

func TestParseMoment_Valid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		text       string
		wantIsDate bool
	}{
		{name: "date", text: "2026-12-24", wantIsDate: true},
		{name: "date-time in UTC", text: "2026-12-24T10:00:00Z"},
		{name: "date-time with a positive offset", text: "2026-12-24T10:00:00+05:30"},
		{name: "date-time with a negative offset", text: "2026-12-24T10:00:00-08:00"},
		{name: "date-time with fractional seconds", text: "2026-12-24T10:00:00.123456789Z"},
		{name: "date-time with the largest offset", text: "2026-12-24T10:00:00+23:59"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseMoment(tt.text)

			if err != nil {
				t.Fatalf("ParseMoment(%q) = %v", tt.text, err)
			}
			if got.IsDate() != tt.wantIsDate {
				t.Errorf("ParseMoment(%q).IsDate() = %v, want %v", tt.text, got.IsDate(), tt.wantIsDate)
			}
		})
	}
}

func TestParseMoment_Invalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
	}{
		{name: "empty", text: ""},
		{name: "date-time without an offset", text: "2026-12-24T10:00:00"},
		{name: "date-time without seconds", text: "2026-12-24T10:00Z"},
		{name: "space instead of T", text: "2026-12-24 10:00:00Z"},
		{name: "single-digit month", text: "2026-1-24"},
		{name: "month out of range", text: "2026-13-01"},
		{name: "day out of range", text: "2026-02-30"},
		{name: "date with trailing text", text: "2026-12-24x"},
		{name: "leading space", text: " 2026-12-24"},
		{name: "words", text: "tomorrow"},
		{name: "comma before fractional seconds", text: "2026-12-24T10:00:00,5Z"},
		{name: "comma before fractional seconds with an offset", text: "2026-12-24T10:00:00,123+01:00"},
		{name: "offset hour 24", text: "2026-12-24T10:00:00+24:00"},
		{name: "negative offset hour 24", text: "2026-12-24T10:00:00-24:00"},
		{name: "offset minute 60", text: "2026-12-24T10:00:00+23:60"},
		{name: "single-digit hour", text: "2026-12-24T1:00:00Z"},
		{name: "over 1 KiB", text: "2026-12-24" + strings.Repeat(" ", maxValueBytes)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := ParseMoment(tt.text)

			if !errors.Is(err, ErrInvalid) {
				t.Errorf("ParseMoment(%q) = %v, want ErrInvalid", tt.text, err)
			}
		})
	}
}

func TestParseMoment_NoOffset_SaysOffsetIsMissing(t *testing.T) {
	t.Parallel()

	_, err := ParseMoment("2026-12-24T10:00:00")

	if err == nil || !strings.Contains(err.Error(), "needs an offset") {
		t.Errorf("ParseMoment() = %v, want an error naming the missing offset", err)
	}
}

func TestParseMoment_NoOffsetOutsideStrictShape_NotToldOffsetIsMissing(t *testing.T) {
	t.Parallel()
	texts := []string{"2026-12-24T10:00:00,5", "2026-12-24T1:00:00"}
	for _, text := range texts {
		t.Run(text, func(t *testing.T) {
			t.Parallel()

			_, err := ParseMoment(text)

			if !errors.Is(err, ErrInvalid) || strings.Contains(err.Error(), "needs an offset") {
				t.Errorf("ParseMoment(%q) = %v, want ErrInvalid not naming the offset", text, err)
			}
		})
	}
}

func TestMoment_String_RoundTrips(t *testing.T) {
	t.Parallel()
	texts := []string{
		"2026-12-24",
		"2026-12-24T10:00:00Z",
		"2026-12-24T10:00:00+00:00",
		"2026-12-24T10:00:00.5+01:00",
		"2026-12-24T10:00:00.500+01:00",
		"2026-12-24T10:00:00-00:00",
	}
	for _, text := range texts {
		t.Run(text, func(t *testing.T) {
			t.Parallel()

			got, err := ParseMoment(text)

			if err != nil {
				t.Fatalf("ParseMoment(%q) = %v", text, err)
			}
			if got.String() != text {
				t.Errorf("ParseMoment(%q).String() = %q", text, got.String())
			}
		})
	}
}

func TestMoment_Equal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		left  string
		right string
		want  bool
	}{
		{name: "one text parsed twice", left: "2026-12-24T10:00:00+05:30", right: "2026-12-24T10:00:00+05:30", want: true},
		{name: "one instant in two offsets", left: "2026-12-24T10:00:00Z", right: "2026-12-24T11:00:00+01:00", want: true},
		{name: "Z and +00:00", left: "2026-12-24T10:00:00Z", right: "2026-12-24T10:00:00+00:00", want: true},
		{name: "one date parsed twice", left: "2026-12-24", right: "2026-12-24", want: true},
		{name: "different instants", left: "2026-12-24T10:00:00Z", right: "2026-12-24T10:00:01Z", want: false},
		{name: "different dates", left: "2026-12-24", right: "2026-12-25", want: false},
		{name: "date and its midnight in UTC", left: "2026-12-24", right: "2026-12-24T00:00:00Z", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			left := mustParseMoment(t, tt.left)
			right := mustParseMoment(t, tt.right)

			got := left.Equal(right)

			if got != tt.want {
				t.Errorf("%q.Equal(%q) = %v, want %v", tt.left, tt.right, got, tt.want)
			}
		})
	}
}

func TestMoment_Equal_ZeroMoments(t *testing.T) {
	t.Parallel()

	got := Moment{}.Equal(Moment{})

	if !got {
		t.Error("Moment{}.Equal(Moment{}) = false, want true")
	}
}

func TestParseRule_Valid(t *testing.T) {
	t.Parallel()
	texts := []string{
		"FREQ=WEEKLY;BYDAY=MO",
		"FREQ=DAILY",
		"FREQ=YEARLY;BYMONTH=12;BYMONTHDAY=24",
		"FREQ=MONTHLY;INTERVAL=2;COUNT=10",
		"INTERVAL=3;FREQ=HOURLY;UNTIL=20271231T000000Z",
		"FREQ=SECONDLY;BYSECOND=0;BYMINUTE=0;BYHOUR=9;BYYEARDAY=1;BYWEEKNO=1;BYSETPOS=-1;WKST=SU",
	}
	for _, text := range texts {
		t.Run(text, func(t *testing.T) {
			t.Parallel()

			got, err := ParseRule(text)

			if err != nil {
				t.Fatalf("ParseRule(%q) = %v", text, err)
			}
			if got.String() != text {
				t.Errorf("ParseRule(%q).String() = %q", text, got.String())
			}
		})
	}
}

func TestParseRule_Invalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
	}{
		{name: "empty", text: ""},
		{name: "missing FREQ", text: "BYDAY=MO;INTERVAL=2"},
		{name: "unknown frequency", text: "FREQ=FORTNIGHTLY"},
		{name: "lower-case frequency", text: "FREQ=weekly"},
		{name: "duplicate part", text: "FREQ=WEEKLY;BYDAY=MO;BYDAY=TU"},
		{name: "unknown part", text: "FREQ=WEEKLY;EVERY=MO"},
		{name: "lower-case part name", text: "freq=WEEKLY"},
		{name: "UNTIL and COUNT", text: "FREQ=DAILY;UNTIL=20271231T000000Z;COUNT=3"},
		{name: "RRULE prefix", text: "RRULE:FREQ=WEEKLY"},
		{name: "part without a value", text: "FREQ=WEEKLY;BYDAY"},
		{name: "empty value", text: "FREQ=WEEKLY;BYDAY="},
		{name: "trailing semicolon", text: "FREQ=WEEKLY;"},
		{name: "over 1 KiB", text: "FREQ=WEEKLY;BYDAY=" + strings.Repeat("MO,", maxValueBytes/3)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := ParseRule(tt.text)

			if !errors.Is(err, ErrInvalid) {
				t.Errorf("ParseRule(%q) = %v, want ErrInvalid", tt.text, err)
			}
		})
	}
}

func TestRule_Equal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		left  string
		right string
		want  bool
	}{
		{name: "one text parsed twice", left: "FREQ=WEEKLY;BYDAY=MO", right: "FREQ=WEEKLY;BYDAY=MO", want: true},
		{name: "different texts", left: "FREQ=WEEKLY;BYDAY=MO", right: "FREQ=WEEKLY;BYDAY=TU", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			left := mustParseRule(t, tt.left)
			right := mustParseRule(t, tt.right)

			got := left.Equal(right)

			if got != tt.want {
				t.Errorf("%q.Equal(%q) = %v, want %v", tt.left, tt.right, got, tt.want)
			}
		})
	}
}

// mustParseMoment parses text as a Moment, failing the test when it is not one.
func mustParseMoment(t *testing.T, text string) Moment {
	t.Helper()
	moment, err := ParseMoment(text)
	if err != nil {
		t.Fatalf("ParseMoment(%q) = %v", text, err)
	}
	return moment
}

// mustParseRule parses text as a Rule, failing the test when it is not one.
func mustParseRule(t *testing.T, text string) Rule {
	t.Helper()
	rule, err := ParseRule(text)
	if err != nil {
		t.Fatalf("ParseRule(%q) = %v", text, err)
	}
	return rule
}
