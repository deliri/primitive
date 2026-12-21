package temporal

import (
	"errors"
	"testing"
	"time"

	"github.com/deliri/primitive/v2027/core"
)

type nativePeriod struct {
	start, end time.Time
	offset     time.Duration
}

// exhaustiveDay intersects one civil day with every period a zone ever had.
// ok is false for a skipped day and for a day in separated pieces.
func exhaustiveDay(periods []nativePeriod, day time.Time) (first, last time.Time, ok bool) {
	for _, period := range periods {
		left, right := day.Add(-period.offset), day.AddDate(0, 0, 1).Add(-period.offset)
		if left.Before(period.start) {
			left = period.start
		}
		if right.After(period.end) {
			right = period.end
		}
		if !left.Before(right) {
			continue
		}
		if ok && left.After(last) {
			return first, last, false
		}
		if !ok {
			first, ok = left, true
		}
		if last.Before(right) {
			last = right
		}
	}
	return first, last, ok
}

func embeddedLocation(tb testing.TB, name LocationName) Location {
	tb.Helper()
	location, err := NewLocation(name)
	if err != nil {
		tb.Fatalf("NewLocation(%s) error = %v, want nil", name, err)
	}
	return location
}

// The civil search is complete only while no embedded zone was ever further
// from UTC than its bound. A tzdata update that breaks this must fail here.
func TestEveryEmbeddedZoneStaysInsideTheCivilOffsetBound(t *testing.T) {
	t.Parallel()
	first := time.Date(1700, time.January, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(2500, time.January, 1, 0, 0, 0, 0, time.UTC)
	zones := 0
	var widest time.Duration
	for _, member := range zoneArchive.File {
		if member.FileInfo().IsDir() {
			continue
		}
		zones++
		location := embeddedLocation(t, LocationName(member.Name))
		err := location.walkNativeCivilZonePeriods(first, last, func(start, _ time.Time, offset int) error {
			distance := (time.Duration(offset) * time.Second).Abs()
			widest = max(widest, distance)
			if distance > civilOffsetMaximum {
				t.Errorf("%s from %s is %s from UTC, want at most %s", member.Name, start.UTC(), distance, civilOffsetMaximum)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("%s periods error = %v, want nil", member.Name, err)
		}
	}
	// A walk that saw no zones or no offsets would prove nothing.
	if zones < 400 || widest < 15*time.Hour {
		t.Fatalf("walked %d zones with widest offset %s, want the whole distribution including its local-mean-time extremes", zones, widest)
	}
}

// Every day beside a clock change must have the bounds an exhaustive search
// finds. These zones skip, repeat and stretch whole days.
func TestCivilDayBoundsMatchesTheExhaustiveSearch(t *testing.T) {
	t.Parallel()
	for _, name := range []LocationName{LocationUTC, "America/Toronto", "Pacific/Apia", "Pacific/Kwajalein", "Asia/Manila", "America/Juneau", "Australia/Lord_Howe", "Africa/Monrovia", "Pacific/Kiritimati", "Africa/Casablanca"} {
		t.Run(string(name), func(t *testing.T) {
			t.Parallel()
			location := embeddedLocation(t, name)
			var periods []nativePeriod
			err := location.walkNativeCivilZonePeriods(time.Date(1700, time.January, 1, 0, 0, 0, 0, time.UTC), time.Date(2200, time.January, 1, 0, 0, 0, 0, time.UTC), func(start, end time.Time, offset int) error {
				periods = append(periods, nativePeriod{start: start, end: end, offset: time.Duration(offset) * time.Second})
				return nil
			})
			if err != nil {
				t.Fatalf("periods error = %v, want nil", err)
			}
			var days []time.Time
			// Go ends an annual zone rule early on a leap year's last day.
			for day := time.Date(2028, time.January, 1, 0, 0, 0, 0, time.UTC); day.Year() < 2033; day = day.AddDate(0, 0, 1) {
				days = append(days, day)
			}
			for _, period := range periods {
				for offset := -2; offset <= 2; offset++ {
					year, month, number := period.start.In(location.value).AddDate(0, 0, offset).Date()
					if year >= 1800 && year <= 2100 {
						days = append(days, time.Date(year, month, number, 0, 0, 0, 0, time.UTC))
					}
				}
			}
			for _, day := range days {
				date := civilPreimageDate(t, day.Format(time.DateOnly))
				first, last, ok := exhaustiveDay(periods, day)
				got, err := location.CivilDayBounds(date)
				if !ok {
					if !errors.Is(err, core.ErrTemporalContract) || got != (IntervalBounds{}) {
						t.Errorf("%s bounds = %v/%v, want refusal", day.Format(time.DateOnly), got, err)
					}
					continue
				}
				start, startErr := got.Start.Time()
				end, endErr := got.End.Time()
				if err := errors.Join(err, startErr, endErr); err != nil || !start.Equal(first) || !end.Equal(last) {
					t.Errorf("%s bounds = %s..%s/%v, want %s..%s", day.Format(time.DateOnly), start, end, err, first.UTC(), last.UTC())
				}
			}
		})
	}
}

func BenchmarkCivilDayBounds(b *testing.B) {
	for _, name := range []LocationName{LocationUTC, "America/Toronto"} {
		b.Run(string(name), func(b *testing.B) {
			location := embeddedLocation(b, name)
			date := civilPreimageDate(b, "2026-11-01")
			b.ReportAllocs()
			for b.Loop() {
				if _, err := location.CivilDayBounds(date); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkResolveUnique(b *testing.B) {
	request := LocalTimeRequest{Location: embeddedLocation(b, "America/Toronto"), Date: civilPreimageDate(b, "2026-07-14"), Hour: 9, Minute: 30}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := request.ResolveUnique(); err != nil {
			b.Fatal(err)
		}
	}
}
