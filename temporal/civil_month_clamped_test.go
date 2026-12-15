package temporal

import (
	"errors"
	"math"
	"testing"

	"github.com/deliri/primitive/v2026/core"
)

func clampedDate(t testing.TB, y int32, m Month, d uint8) CivilDate {
	t.Helper()
	value, err := NewCivilDate(CivilDateRequest{Year: y, Month: m, Day: d})
	if err != nil {
		t.Fatalf("NewCivilDate(%d,%v,%d) error = %v, want nil", y, m, d, err)
	}
	return value
}

func TestCivilDateClampedMonthLayerTriad(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		year      int32
		delta     int32
		wantYear  int32
		month     Month
		day       uint8
		wantMonth Month
		wantDay   uint8
	}{
		{name: "ordinary date stays anchored", year: 2026, month: November, day: 2, delta: 1, wantYear: 2026, wantMonth: December, wantDay: 2},
		{name: "January31 clamps to nonleap February", year: 2026, month: January, day: 31, delta: 1, wantYear: 2026, wantMonth: February, wantDay: 28},
		{name: "January30 clamps to nonleap February", year: 2026, month: January, day: 30, delta: 1, wantYear: 2026, wantMonth: February, wantDay: 28},
		{name: "January29 clamps to nonleap February", year: 2026, month: January, day: 29, delta: 1, wantYear: 2026, wantMonth: February, wantDay: 28},
		{name: "January28 stays at exact February limit", year: 2026, month: January, day: 28, delta: 1, wantYear: 2026, wantMonth: February, wantDay: 28},
		{name: "January27 stays below February limit", year: 2026, month: January, day: 27, delta: 1, wantYear: 2026, wantMonth: February, wantDay: 27},
		{name: "leap February retains29", year: 2024, month: January, day: 29, delta: 1, wantYear: 2024, wantMonth: February, wantDay: 29},
		{name: "leap February clamps30", year: 2024, month: January, day: 30, delta: 1, wantYear: 2024, wantMonth: February, wantDay: 29},
		{name: "leap February clamps31", year: 2024, month: January, day: 31, delta: 1, wantYear: 2024, wantMonth: February, wantDay: 29},
		{name: "Gregorian century is not leap", year: 2100, month: January, day: 31, delta: 1, wantYear: 2100, wantMonth: February, wantDay: 28},
		{name: "Gregorian400 century is leap", year: 2000, month: January, day: 31, delta: 1, wantYear: 2000, wantMonth: February, wantDay: 29},
		{name: "year zero is Gregorian leap", year: 0, month: January, day: 31, delta: 1, wantYear: 0, wantMonth: February, wantDay: 29},
		{name: "March31 moves backward into February", year: 2026, month: March, day: 31, delta: -1, wantYear: 2026, wantMonth: February, wantDay: 28},
		{name: "March31 moves backward into leap February", year: 2024, month: March, day: 31, delta: -1, wantYear: 2024, wantMonth: February, wantDay: 29},
		{name: "thirty day target clamps31", year: 2026, month: March, day: 31, delta: 1, wantYear: 2026, wantMonth: April, wantDay: 30},
		{name: "longer month keeps original30", year: 2026, month: April, day: 30, delta: 1, wantYear: 2026, wantMonth: May, wantDay: 30},
		{name: "direct two month shift retains original31", year: 2026, month: January, day: 31, delta: 2, wantYear: 2026, wantMonth: March, wantDay: 31},
		{name: "eighteen month horizon crosses year", year: 2026, month: August, day: 31, delta: 18, wantYear: 2028, wantMonth: February, wantDay: 29},
		{name: "negative eighteen month horizon", year: 2028, month: August, day: 31, delta: -18, wantYear: 2027, wantMonth: February, wantDay: 28},
		{name: "year transition forward", year: 2026, month: December, day: 31, delta: 1, wantYear: 2027, wantMonth: January, wantDay: 31},
		{name: "year transition backward", year: 2026, month: January, day: 31, delta: -1, wantYear: 2025, wantMonth: December, wantDay: 31},
		{name: "leap anniversary clamps", year: 2024, month: February, day: 29, delta: 12, wantYear: 2025, wantMonth: February, wantDay: 28},
		{name: "negative leap anniversary clamps", year: 2024, month: February, day: 29, delta: -12, wantYear: 2023, wantMonth: February, wantDay: 28},
		{name: "zero months is neutral", year: 2024, month: February, day: 29, delta: 0, wantYear: 2024, wantMonth: February, wantDay: 29},
		{name: "minimum profile zero shift", year: 0, month: January, day: 1, delta: 0, wantYear: 0, wantMonth: January, wantDay: 1},
		{name: "maximum profile zero shift", year: 9999, month: December, day: 31, delta: 0, wantYear: 9999, wantMonth: December, wantDay: 31},
		{name: "exact minimum month", year: 1, month: January, day: 31, delta: -12, wantYear: 0, wantMonth: January, wantDay: 31},
		{name: "exact maximum month", year: 9998, month: December, day: 31, delta: 12, wantYear: 9999, wantMonth: December, wantDay: 31},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			date := clampedDate(t, tc.year, tc.month, tc.day)
			before := date
			got, err := date.AddMonthsClamped(tc.delta)
			want := clampedDate(t, tc.wantYear, tc.wantMonth, tc.wantDay)
			if err != nil || got != want || date != before {
				t.Fatalf("AddMonthsClamped(%d) = (%v,%v), receiver = %v, want (%v,nil) and receiver %v", tc.delta, got, err, date, want, before)
			}
		})
	}
	for _, tc := range []struct {
		wantErr error
		name    string
		date    CivilDate
		delta   int32
	}{
		{name: "unset receiver refuses", date: CivilDate{}, delta: 0, wantErr: core.ErrTemporalContract},
		{name: "one month below minimum", date: clampedDate(t, 0, January, 1), delta: -1, wantErr: core.ErrTemporalOverflow},
		{name: "one month above maximum", date: clampedDate(t, 9999, December, 31), delta: 1, wantErr: core.ErrTemporalOverflow},
		{name: "int32 minimum months", date: clampedDate(t, 2026, November, 2), delta: math.MinInt32, wantErr: core.ErrTemporalOverflow},
		{name: "int32 maximum months", date: clampedDate(t, 2026, November, 2), delta: math.MaxInt32, wantErr: core.ErrTemporalOverflow},
		{name: "full negative profile plus one", date: clampedDate(t, 9999, December, 31), delta: -120000, wantErr: core.ErrTemporalOverflow},
		{name: "full positive profile plus one", date: clampedDate(t, 0, January, 1), delta: 120000, wantErr: core.ErrTemporalOverflow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := tc.date.AddMonthsClamped(tc.delta)
			if !errors.Is(err, tc.wantErr) || got != (CivilDate{}) {
				t.Fatalf("AddMonthsClamped(%d) = (%v,%v), want zero date and %v", tc.delta, got, err, tc.wantErr)
			}
		})
	}
}

// Independent Gregorian coordinate oracle: no time.Date/AddDate, no production
// helper, and no loop stepping normalized month ends.
func clampedMonthOracle(date CivilDateRequest, months int32) (CivilDateRequest, bool) {
	target := int64(date.Year)*12 + int64(date.Month) - 1 + int64(months)
	if target < 0 || target >= 120000 {
		return CivilDateRequest{}, false
	}
	year, month := int32(target/12), Month(target%12+1)
	days := [...]uint8{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	limit := days[month]
	if month == February && year%4 == 0 && (year%100 != 0 || year%400 == 0) {
		limit++
	}
	return CivilDateRequest{Year: year, Month: month, Day: min(date.Day, limit)}, true
}

func TestCivilDateClampedMonthGregorianCycleOracle(t *testing.T) {
	t.Parallel()
	var count uint64
	for year := int32(2000); year < 2400; year++ {
		for month := January; month <= December; month++ {
			for day := uint8(1); day <= 31; day++ {
				input := CivilDateRequest{Year: year, Month: month, Day: day}
				date, err := NewCivilDate(input)
				if err != nil {
					continue // Impossible Gregorian dates are not the operation's domain.
				}
				for _, delta := range []int32{-18, -1, 0, 1, 18} {
					want, inProfile := clampedMonthOracle(input, delta)
					got, gotErr := date.AddMonthsClamped(delta)
					coordinates, coordinateErr := got.Coordinates()
					if !inProfile || gotErr != nil || coordinateErr != nil || coordinates != want {
						t.Fatalf("AddMonthsClamped(%v,%d) = (%v,%v,%v), want %v", input, delta, coordinates, gotErr, coordinateErr, want)
					}
					count++
				}
			}
		}
	}
	if count != 730485 {
		t.Fatalf("Gregorian cycle coordinate comparisons = %d, want 730485", count)
	}
}

func FuzzCivilDateClampedMonthSemanticOracle(f *testing.F) {
	for _, delta := range []int32{math.MinInt32, -120000, -18, -1, 0, 1, 18, 120000, math.MaxInt32} {
		seed := clampedDate(f, 2024, February, 29)
		coordinates, err := seed.Coordinates()
		if err != nil {
			f.Fatalf("seed.Coordinates() error = %v, want nil", err)
		}
		f.Add(coordinates.Year, uint8(coordinates.Month), coordinates.Day, delta)
	}
	f.Fuzz(func(t *testing.T, year int32, month, day uint8, delta int32) {
		request := CivilDateRequest{Year: year, Month: Month(month), Day: day}
		date, err := NewCivilDate(request)
		if err != nil {
			if !errors.Is(err, core.ErrTemporalContract) || date != (CivilDate{}) {
				t.Fatalf("NewCivilDate(%v) = (%v,%v), want zero and temporal contract", request, date, err)
			}
			return
		}
		want, inProfile := clampedMonthOracle(request, delta)
		got, gotErr := date.AddMonthsClamped(delta)
		if !inProfile {
			if !errors.Is(gotErr, core.ErrTemporalOverflow) || got != (CivilDate{}) {
				t.Fatalf("AddMonthsClamped(%v,%d) = (%v,%v), want zero and overflow", request, delta, got, gotErr)
			}
			return
		}
		coordinates, coordinateErr := got.Coordinates()
		if gotErr != nil || coordinateErr != nil || coordinates != want {
			t.Fatalf("AddMonthsClamped(%v,%d) = (%v,%v,%v), want %v", request, delta, coordinates, gotErr, coordinateErr, want)
		}
	})
}
