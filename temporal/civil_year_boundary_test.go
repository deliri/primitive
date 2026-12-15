package temporal

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// The oracle uses native wall-date/clock projection, never ZoneBounds. Every
// case constructs the closed embedded Location, not the host timezone files.
func TestCivilEmbeddedYearBoundaryPreimages(t *testing.T) {
	t.Parallel()
	for _, zone := range []LocationName{LocationUTC, "America/New_York", "America/Toronto", "Europe/London", "Australia/Sydney"} {
		for _, year := range []int{2027, 2028, 2032, 2040} {
			t.Run(fmt.Sprintf("%s/%d", zone, year), func(t *testing.T) {
				t.Parallel()
				location := civilPreimageLocation(t, zone)
				date := civilPreimageDate(t, fmt.Sprintf("%04d-12-31", year))
				start := time.Date(year, time.December, 30, 0, 0, 0, 0, time.UTC)
				end := time.Date(year+1, time.January, 2, 0, 0, 0, 0, time.UTC)
				first, err := NewInstant(start)
				if err != nil {
					t.Fatalf("window start error=%v, want nil", err)
				}
				last, err := NewInstant(end)
				if err != nil {
					t.Fatalf("window end error=%v, want nil", err)
				}
				window := IntervalBounds{Start: first, End: last}
				t.Run("minute preimage", func(t *testing.T) {
					t.Parallel()
					got, intervalErr := location.CivilMinuteIntervals(window, CivilMinuteRange{Date: date, OpenMinute: 0, DurationMinutes: 1440})
					if intervalErr != nil {
						t.Fatalf("CivilMinuteIntervals(%s,%d) error=%v, want nil", zone, year, intervalErr)
					}
					if len(got) != 1 {
						t.Fatalf("full ordinary day preimages=%v, want one", got)
					}
					civilPreimagePointOracle(t, location, window, date, 0, 1440, got)
				})
				t.Run("date enumeration", func(t *testing.T) {
					t.Parallel()
					got, datesErr := location.CivilDates(window)
					if datesErr != nil {
						t.Fatalf("CivilDates(%s,%d) error=%v, want nil", zone, year, datesErr)
					}
					var want []CivilDate
					for instant := start; instant.Before(end); instant = instant.Add(time.Hour) {
						local := instant.In(location.value)
						d, dateErr := civilDateFromNative(local)
						if dateErr != nil {
							t.Fatalf("native date=%v error=%v, want nil", local, dateErr)
						}
						if !slices.Contains(want, d) {
							want = append(want, d)
						}
					}
					slices.SortFunc(want, func(a, b CivilDate) int { return a.native().Compare(b.native()) })
					if !slices.Equal(got, want) {
						t.Fatalf("CivilDates=%v, want native projected dates=%v", got, want)
					}
				})
			})
		}
	}
}

func TestCivilZonePeriodEndOnlyRepairsNativeLeapSentinel(t *testing.T) {
	t.Parallel()
	leap := time.Date(2028, time.December, 31, 0, 0, 0, 0, time.UTC)
	next := time.Date(2029, time.January, 1, 0, 0, 0, 0, time.UTC)
	ordinary := time.Date(2027, time.December, 31, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		cursor time.Time
		bound  time.Time
		want   time.Time
		name   string
	}{
		{name: "exact leap sentinel", cursor: leap, bound: leap, want: next},
		{name: "one ns into leap sentinel", cursor: leap.Add(time.Nanosecond), bound: leap, want: next},
		{name: "last ns of leap year", cursor: next.Add(-time.Nanosecond), bound: leap, want: next},
		{name: "valid next year end unchanged", cursor: leap, bound: next, want: next},
		{name: "valid intra-day transition unchanged", cursor: leap, bound: leap.Add(time.Hour), want: leap.Add(time.Hour)},
		{name: "zero unbounded unchanged", cursor: leap, bound: time.Time{}, want: time.Time{}},
		{name: "earlier wrong day refuses in walker", cursor: leap, bound: leap.Add(-24 * time.Hour), want: leap.Add(-24 * time.Hour)},
		{name: "wrong ns boundary unchanged", cursor: leap.Add(time.Hour), bound: leap.Add(time.Nanosecond), want: leap.Add(time.Nanosecond)},
		{name: "before leap sentinel unchanged", cursor: leap.Add(-time.Nanosecond), bound: leap, want: leap},
		{name: "ordinary year bad bound unchanged", cursor: ordinary, bound: ordinary, want: ordinary},
		{name: "next year bad bound unchanged", cursor: next, bound: leap, want: leap},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := civilZonePeriodEnd(tc.cursor, tc.bound)
			if !got.Equal(tc.want) {
				t.Fatalf("civilZonePeriodEnd(%v,%v)=%v,want %v", tc.cursor, tc.bound, got, tc.want)
			}
		})
	}
}
