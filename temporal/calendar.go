package temporal

import (
	"time"

	"github.com/deliri/primitive/v2026/core"
)

// Month is the closed Gregorian month domain, matching Go January=1.
type Month uint8

const (
	MonthUnknown Month = iota
	January
	February
	March
	April
	May
	June
	July
	August
	September
	October
	November
	December
)

// Weekday is the closed ISO weekday domain, Monday=1 through Sunday=7.
type Weekday uint8

const (
	WeekdayUnknown Weekday = iota
	Monday
	Tuesday
	Wednesday
	Thursday
	Friday
	Saturday
	Sunday
)

// Validate refuses unknown and future Gregorian months.
func (m Month) Validate() error {
	if m < January || m > December {
		return contractError("calendar month is invalid")
	}
	return nil
}

// IsValid reports membership in the Gregorian month domain.
func (m Month) IsValid() bool { return m.Validate() == nil }

// OffWireEnum marks months as compiler-owned calendar coordinates.
func (Month) OffWireEnum() {}

// String projects Go's native month diagnostic.
func (m Month) String() string {
	if !m.IsValid() {
		return core.UnknownEnumDiagnostic
	}
	return time.Month(m).String()
}

// Validate refuses unknown and future ISO weekdays.
func (d Weekday) Validate() error {
	if d < Monday || d > Sunday {
		return contractError("calendar weekday is invalid")
	}
	return nil
}

// IsValid reports membership in the ISO weekday domain.
func (d Weekday) IsValid() bool { return d.Validate() == nil }

// OffWireEnum marks weekdays as compiler-owned calendar coordinates.
func (Weekday) OffWireEnum() {}

// String projects Go's native weekday diagnostic.
func (d Weekday) String() string {
	if !d.IsValid() {
		return core.UnknownEnumDiagnostic
	}
	return time.Weekday(int(d) % 7).String()
}

var (
	_ core.OffWireEnum = MonthUnknown
	_ core.OffWireEnum = WeekdayUnknown
)

// UTCDateTime names exact Gregorian coordinates. Unlike time.Date, admission
// refuses normalized dates or clocks. Zero is invalid; only Instant's native
// signed-nanosecond representability constrains the accepted calendar extent.
type UTCDateTime struct {
	Year       int32
	Nanosecond int32
	Month      Month
	Day        uint8
	Hour       uint8
	Minute     uint8
	Second     uint8
}

// CalendarUTC is a mechanical observation of one admitted instant, without
// retaining calendar state. Weekday is ISO Monday=1 through Sunday=7.
type CalendarUTC struct {
	DateTime UTCDateTime
	ISOYear  int32
	ISOWeek  uint8
	Weekday  Weekday
}

// CalendarDelta carries Go AddDate's normalization semantics explicitly.
// These are calendar units, not elapsed durations. Zero preserves the instant.
type CalendarDelta struct {
	Years  int32
	Months int32
	Days   int32
}

func (d UTCDateTime) Instant() (Instant, error) {
	if !d.validClock() {
		return Instant{}, contractError("UTC calendar clock is invalid")
	}
	value := time.Date(int(d.Year), time.Month(d.Month), int(d.Day), int(d.Hour), int(d.Minute), int(d.Second), int(d.Nanosecond), time.UTC)
	if value.Year() != int(d.Year) || value.Month() != time.Month(d.Month) || value.Day() != int(d.Day) {
		return Instant{}, contractError("UTC calendar date is invalid")
	}
	return NewInstant(value)
}

func (d UTCDateTime) Validate() error {
	_, err := d.Instant()
	return err
}

func (d UTCDateTime) validClock() bool {
	return d.Hour < 24 && d.Minute < 60 && d.Second < 60 && d.Nanosecond >= 0 && d.Nanosecond < 1_000_000_000
}

type clockCoordinates struct {
	nanosecond           int32
	hour, minute, second uint8
}

func clockFromNative(value time.Time) (clockCoordinates, error) {
	h, m, s := value.Clock()
	ns := value.Nanosecond()
	if h < 0 || h >= 24 || m < 0 || m >= 60 || s < 0 || s >= 60 || ns < 0 || ns >= 1_000_000_000 {
		return clockCoordinates{}, contractError("native clock coordinates are invalid")
	}
	return clockCoordinates{hour: uint8(h), minute: uint8(m), second: uint8(s), nanosecond: int32(ns)}, nil
}

func (i Instant) CalendarUTC() (CalendarUTC, error) {
	value, err := i.Time()
	if err != nil {
		return CalendarUTC{}, err
	}
	date, err := civilDateFromNative(value)
	if err != nil {
		return CalendarUTC{}, err
	}
	clock, err := clockFromNative(value)
	if err != nil {
		return CalendarUTC{}, err
	}
	year, week := value.ISOWeek()
	weekday := (int(value.Weekday())+6)%7 + 1
	if year < 0 || year > 9999 || week < 1 || week > 53 || weekday < 1 || weekday > 7 {
		return CalendarUTC{}, contractError("ISO week coordinates are invalid")
	}
	return CalendarUTC{DateTime: UTCDateTime{Year: date.year, Month: date.month, Day: date.day, Hour: clock.hour, Minute: clock.minute, Second: clock.second, Nanosecond: clock.nanosecond}, ISOYear: int32(year), ISOWeek: uint8(week), Weekday: Weekday(weekday)}, nil
}

func (i Instant) AddCalendar(delta CalendarDelta) (Instant, error) {
	value, err := i.Time()
	if err != nil {
		return Instant{}, err
	}
	return NewInstant(value.AddDate(int(delta.Years), int(delta.Months), int(delta.Days)))
}
