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
		refusal error
		name    string
		zone    LocationName
		date    string
		want    string
		offset  UTCOffsetSeconds
		hour    uint8
		minute  uint8
	}{
		{name: "Vancouver December first", zone: "America/Vancouver", date: "2026-12-01", hour: 16, minute: 0, want: "2026-12-01T23:00:00Z", offset: -25200, refusal: nil},
		{name: "Vancouver December eighth", zone: "America/Vancouver", date: "2026-12-08", hour: 14, minute: 0, want: "2026-12-08T21:00:00Z", offset: -25200, refusal: nil},
		{name: "Vancouver January", zone: "America/Vancouver", date: "2027-01-15", hour: 14, minute: 0, want: "2027-01-15T21:00:00Z", offset: -25200, refusal: nil},
		{name: "Winnipeg 2026f", zone: "America/Winnipeg", date: "2026-11-28", hour: 14, minute: 0, want: "2026-11-28T19:00:00Z", offset: -18000, refusal: nil},
		{name: "Havana 2026f", zone: "America/Havana", date: "2026-11-28", hour: 14, minute: 0, want: "2026-11-28T18:00:00Z", offset: -14400, refusal: nil},
		{name: "Toronto gap", zone: "America/Toronto", date: "2026-03-08", hour: 2, minute: 30, want: "", offset: 0, refusal: ErrLocalTimeGap},
		{name: "Toronto fold", zone: "America/Toronto", date: "2026-11-01", hour: 1, minute: 30, want: "", offset: 0, refusal: ErrLocalTimeFold},
		{name: "Lord Howe half hour gap", zone: "Australia/Lord_Howe", date: "2026-10-04", hour: 2, minute: 15, want: "", offset: 0, refusal: ErrLocalTimeGap},
		{name: "Lord Howe half hour fold", zone: "Australia/Lord_Howe", date: "2026-04-05", hour: 1, minute: 45, want: "", offset: 0, refusal: ErrLocalTimeFold},
		{name: "Apia skipped date", zone: "Pacific/Apia", date: "2011-12-30", hour: 12, minute: 0, want: "", offset: 0, refusal: ErrLocalTimeGap},
		{name: "offset includes seconds", zone: "Europe/Amsterdam", date: "1900-01-01", hour: 12, minute: 0, want: "1900-01-01T11:40:28Z", offset: 1172, refusal: nil},
		{name: "UTC zero offset is valid", zone: LocationUTC, date: "2026-11-01", hour: 1, minute: 30, want: "2026-11-01T01:30:00Z", offset: 0, refusal: nil},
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
		mutate func(*LocalTimeRequest)
		name   string
	}{
		{name: "unknown location", mutate: func(r *LocalTimeRequest) { r.Location, _ = NewLocation("America/toronto") }},
		{name: "zero civil date", mutate: func(r *LocalTimeRequest) { r.Date = CivilDate{} }},
		{name: "hour 24", mutate: func(r *LocalTimeRequest) { r.Hour = 24 }},
		{name: "minute 60", mutate: func(r *LocalTimeRequest) { r.Minute = 60 }},
		{name: "second 60", mutate: func(r *LocalTimeRequest) { r.Second = 60 }},
		{name: "negative fractional second", mutate: func(r *LocalTimeRequest) { r.Nanosecond = -1 }},
		{name: "one billion nanoseconds", mutate: func(r *LocalTimeRequest) { r.Nanosecond = 1000000000 }},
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
