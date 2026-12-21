package temporal

import (
	"errors"
	"time"
)

// CivilDayBounds returns the complete half-open preimage of date. It refuses
// a skipped date, a date with separated preimages, or endpoints outside the
// signed-nanosecond Instant profile. It never silently chooses a midnight fold.
// Only the embedded distribution can construct a Location, so its widest
// offset gives a complete search extent, even for historical dateline changes.
// https://go.dev/src/time/zoneinfo_read.go
func (l Location) CivilDayBounds(date CivilDate) (IntervalBounds, error) {
	if err := errors.Join(l.Validate(), date.Validate()); err != nil {
		return IntervalBounds{}, err
	}
	wallStart := date.native()
	wallEnd := wallStart.AddDate(0, 0, 1)
	earliest, latest := civilZoneSearchBounds(wallStart, wallEnd)
	var first, last time.Time
	separated := false
	found := false
	err := l.walkNativeCivilZonePeriods(earliest, latest, func(start, end time.Time, offset int) error {
		shift := -time.Duration(offset) * time.Second
		left, right := wallStart.Add(shift), wallEnd.Add(shift)
		if left.Before(start) {
			left = start
		}
		if right.After(end) {
			right = end
		}
		if !left.Before(right) {
			return nil
		}
		if !found {
			found = true
			first, last = left, right
			return nil
		}
		if left.After(last) {
			separated = true
			return nil
		}
		if right.After(last) {
			last = right
		}
		return nil
	})
	if err != nil {
		return IntervalBounds{}, err
	}
	if !found || separated {
		return IntervalBounds{}, contractError("civil date has no single complete interval")
	}
	start, startErr := NewInstant(first)
	end, endErr := NewInstant(last)
	if err := errors.Join(startErr, endErr); err != nil {
		return IntervalBounds{}, err
	}
	return IntervalBounds{Start: start, End: end}, nil
}

// civilOffsetMaximum is the widest offset RFC 9636 lets an interoperable zone
// use. TestEveryEmbeddedZoneStaysInsideTheCivilOffsetBound walks every embedded
// zone against it, so a distribution update cannot silently exceed it.
// Source: https://www.rfc-editor.org/rfc/rfc9636.html#section-3.2
const civilOffsetMaximum = 26 * time.Hour

// civilZoneSearchBounds encloses the fixed-offset preimage of a half-open wall interval.
func civilZoneSearchBounds(wallStart, wallEnd time.Time) (time.Time, time.Time) {
	return wallStart.Add(-civilOffsetMaximum), wallEnd.Add(civilOffsetMaximum)
}
