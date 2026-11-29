package temporal

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/deliri/primitive/v2026/core"
)

func TestResolveUniqueCivilTime(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		zone         LocationName
		date         string
		hour, minute uint8
		want         string
		offset       UTCOffsetSeconds
		refusal      error
	}{
		{"Vancouver December first", "America/Vancouver", "2026-12-01", 16, 0, "2026-12-01T23:00:00Z", -25200, nil},
		{"Vancouver December eighth", "America/Vancouver", "2026-12-08", 14, 0, "2026-12-08T21:00:00Z", -25200, nil},
		{"Vancouver January", "America/Vancouver", "2027-01-15", 14, 0, "2027-01-15T21:00:00Z", -25200, nil},
		{"Winnipeg 2026f", "America/Winnipeg", "2026-11-28", 14, 0, "2026-11-28T19:00:00Z", -18000, nil},
		{"Havana 2026f", "America/Havana", "2026-11-28", 14, 0, "2026-11-28T18:00:00Z", -14400, nil},
		{"Toronto gap", "America/Toronto", "2026-03-08", 2, 30, "", 0, ErrLocalTimeGap},
		{"Toronto fold", "America/Toronto", "2026-11-01", 1, 30, "", 0, ErrLocalTimeFold},
		{"Lord Howe half hour gap", "Australia/Lord_Howe", "2026-10-04", 2, 15, "", 0, ErrLocalTimeGap},
		{"Lord Howe half hour fold", "Australia/Lord_Howe", "2026-04-05", 1, 45, "", 0, ErrLocalTimeFold},
		{"Apia skipped date", "Pacific/Apia", "2011-12-30", 12, 0, "", 0, ErrLocalTimeGap},
		{"offset includes seconds", "Europe/Amsterdam", "1900-01-01", 12, 0, "1900-01-01T11:40:28Z", 1172, nil},
		{"UTC zero offset is valid", LocationUTC, "2026-11-01", 1, 30, "2026-11-01T01:30:00Z", 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := resolutionRequest(t, tc.zone, tc.date, tc.hour, tc.minute)
			got, err := req.ResolveUnique()
			if tc.refusal != nil {
				if got != (LocalTimeResolution{}) || err != tc.refusal || !errors.Is(err, core.ErrTemporalContract) {
					t.Fatalf("ResolveUnique() = (%+v, %v), want an empty result and %v", got, err, tc.refusal)
				}
				return
			}
			text, textErr := got.Instant.RFC3339()
			if err != nil || textErr != nil || text != tc.want || got.Offset != tc.offset {
				t.Fatalf("ResolveUnique() = (%s, %d, %v), want (%s, %d, nil)", text, got.Offset, errors.Join(err, textErr), tc.want, tc.offset)
			}
		})
	}
}

func TestResolveUniqueAdmissionAndLegacyInstant(t *testing.T) {
	t.Parallel()
	req := resolutionRequest(t, "America/Toronto", "2026-11-01", 1, 30)
	legacy, err := req.Instant()
	if err != nil {
		t.Fatal(err)
	}
	got, err := legacy.MarshalJSON()
	if err != nil || !bytes.Equal(got, []byte(`"1793511000000000000"`)) {
		t.Fatalf("legacy Toronto fold bytes = (%s, %v)", got, err)
	}
	if _, gapErr := resolutionRequest(t, "America/Toronto", "2026-03-08", 2, 30).Instant(); gapErr == nil || gapErr.Error() != "temporal contract violation\nlocal wall clock falls in a timezone gap" {
		t.Fatalf("legacy Toronto gap error = %v", gapErr)
	}

	for _, tc := range []struct {
		name   string
		mutate func(*LocalTimeRequest)
	}{
		{"unknown location", func(r *LocalTimeRequest) { r.Location, _ = NewLocation("America/toronto") }},
		{"zero civil date", func(r *LocalTimeRequest) { r.Date = CivilDate{} }},
		{"hour 24", func(r *LocalTimeRequest) { r.Hour = 24 }},
		{"minute 60", func(r *LocalTimeRequest) { r.Minute = 60 }},
		{"second 60", func(r *LocalTimeRequest) { r.Second = 60 }},
		{"negative fractional second", func(r *LocalTimeRequest) { r.Nanosecond = -1 }},
		{"one billion nanoseconds", func(r *LocalTimeRequest) { r.Nanosecond = 1000000000 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			bad := req
			tc.mutate(&bad)
			got, err := bad.ResolveUnique()
			if got != (LocalTimeResolution{}) || !errors.Is(err, core.ErrTemporalContract) || errors.Is(err, ErrLocalTimeGap) || errors.Is(err, ErrLocalTimeFold) {
				t.Fatalf("ResolveUnique() = (%+v, %v), want a coordinate refusal", got, err)
			}
		})
	}

	boundary := resolutionRequest(t, LocationUTC, "1677-09-21", 0, 12)
	boundary.Second, boundary.Nanosecond = 43, 145224192
	gotBoundary, err := boundary.ResolveUnique()
	nanos, nanoErr := gotBoundary.Instant.Nanoseconds()
	if err != nil || nanoErr != nil || nanos != -9223372036854775808 || gotBoundary.Offset != 0 {
		t.Fatalf("minimum Instant = (%d, %+v, %v)", nanos, gotBoundary, errors.Join(err, nanoErr))
	}
	boundary.Nanosecond--
	if got, err := boundary.ResolveUnique(); got != (LocalTimeResolution{}) || !errors.Is(err, core.ErrTemporalOverflow) {
		t.Fatalf("before minimum Instant = (%+v, %v), want overflow", got, err)
	}
}

func resolutionRequest(t *testing.T, name LocationName, date string, hour, minute uint8) LocalTimeRequest {
	t.Helper()
	l, locErr := NewLocation(name)
	d, dateErr := ParseCivilDate(date)
	if err := errors.Join(locErr, dateErr); err != nil {
		t.Fatal(err)
	}
	return LocalTimeRequest{Location: l, Date: d, Hour: hour, Minute: minute}
}

func FuzzResolveUniqueCivilTime(f *testing.F) {
	names := []LocationName{"America/Toronto", "Australia/Lord_Howe", "Pacific/Apia", "America/Winnipeg", "America/Havana", LocationUTC}
	locations := make([]Location, len(names))
	for i, name := range names {
		var err error
		if locations[i], err = NewLocation(name); err != nil {
			f.Fatal(err)
		}
	}
	f.Add(uint8(0), uint16(26), uint8(11), uint8(1), uint8(1), uint8(30), uint8(0), int32(0))
	f.Add(uint8(0), uint16(26), uint8(3), uint8(8), uint8(2), uint8(30), uint8(0), int32(0))
	f.Add(uint8(1), uint16(26), uint8(4), uint8(5), uint8(1), uint8(45), uint8(0), int32(999999999))
	f.Add(uint8(2), uint16(11), uint8(12), uint8(30), uint8(12), uint8(0), uint8(0), int32(0))
	f.Add(uint8(4), uint16(26), uint8(11), uint8(28), uint8(14), uint8(0), uint8(0), int32(1))
	f.Add(uint8(3), uint16(26), uint8(2), uint8(30), uint8(24), uint8(60), uint8(60), int32(-1))

	f.Fuzz(func(t *testing.T, zone uint8, year uint16, month, day, hour, minute, second uint8, nano int32) {
		l := locations[int(zone)%len(locations)]
		fullYear := 2000 + int(year)%41
		d, _ := NewCivilDate(CivilDateRequest{Year: int32(fullYear), Month: Month(month), Day: day})
		r := LocalTimeRequest{Location: l, Date: d, Hour: hour, Minute: minute, Second: second, Nanosecond: nano}
		got, err := r.ResolveUnique()
		wall := time.Date(fullYear, time.Month(month), int(day), int(hour), int(minute), int(second), int(nano), time.UTC)
		if fullYear != wall.Year() || int(month) != int(wall.Month()) || int(day) != wall.Day() ||
			int(hour) != wall.Hour() || int(minute) != wall.Minute() || int(second) != wall.Second() || int(nano) != wall.Nanosecond() {
			if got != (LocalTimeResolution{}) || !errors.Is(err, core.ErrTemporalContract) || errors.Is(err, ErrLocalTimeGap) || errors.Is(err, ErrLocalTimeFold) {
				t.Fatalf("normalized coordinates admitted: (%+v, %v)", got, err)
			}
			return
		}

		// In these six named zones and years, every offset lasts many hours
		// and fits within a day of UTC. Enumerate offsets by native sampling
		// without depending on the production period walker or its bounds.
		seen := make(map[int]bool)
		matches := 0
		var want time.Time
		var wantOffset int
		for delta := -36 * time.Hour; delta <= 36*time.Hour; delta += time.Hour {
			_, offset := wall.Add(delta).In(l.value).Zone()
			if seen[offset] {
				continue
			}
			seen[offset] = true
			candidate := wall.Add(-time.Duration(offset) * time.Second).In(l.value)
			if candidate.Year() == wall.Year() && candidate.Month() == wall.Month() && candidate.Day() == wall.Day() &&
				candidate.Hour() == wall.Hour() && candidate.Minute() == wall.Minute() && candidate.Second() == wall.Second() && candidate.Nanosecond() == wall.Nanosecond() {
				matches++
				want, wantOffset = candidate, offset
			}
		}
		switch matches {
		case 0:
			if got != (LocalTimeResolution{}) || err != ErrLocalTimeGap {
				t.Fatalf("gap = (%+v, %v)", got, err)
			}
		case 1:
			resolved, instantErr := got.Instant.Time()
			if err != nil || instantErr != nil || !want.Equal(resolved) || got.Offset != UTCOffsetSeconds(wantOffset) {
				t.Fatalf("unique match = (%v, %d, %v), want (%v, %d)", resolved, got.Offset, errors.Join(err, instantErr), want, wantOffset)
			}
		default:
			if got != (LocalTimeResolution{}) || err != ErrLocalTimeFold {
				t.Fatalf("fold = (%+v, %v)", got, err)
			}
		}
	})
}
