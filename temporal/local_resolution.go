package temporal

import (
	"math"
	"time"

	"github.com/deliri/primitive/v2026/core"
)

const (
	// ErrLocalTimeGap means the requested clock reading never occurred.
	ErrLocalTimeGap = core.ErrLocalTimeGap
	// ErrLocalTimeFold means the requested clock reading occurred more than once.
	ErrLocalTimeFold = core.ErrLocalTimeFold
)

// UTCOffsetSeconds is the signed local-minus-UTC offset in seconds.
type UTCOffsetSeconds int32

// LocalTimeResolution is the sole matching instant and its actual zone offset.
type LocalTimeResolution struct {
	Instant Instant
	Offset  UTCOffsetSeconds
}

// ResolveUnique resolves an exact civil clock reading in the embedded zone.
// A gap or fold is refused even when Go could normalize or select an instant.
func (r LocalTimeRequest) ResolveUnique() (LocalTimeResolution, error) {
	if err := r.validateCoordinates(); err != nil {
		return LocalTimeResolution{}, err
	}
	wall := time.Date(int(r.Date.year), time.Month(r.Date.month), int(r.Date.day), int(r.Hour), int(r.Minute), int(r.Second), int(r.Nanosecond), time.UTC)
	earliest, latest := civilZoneSearchBounds(wall, wall.Add(time.Nanosecond))
	var exact time.Time
	var exactOffset UTCOffsetSeconds
	found := false
	err := r.Location.walkNativeCivilZonePeriods(earliest, latest, func(start, end time.Time, offset int) error {
		if offset < math.MinInt32 || offset > math.MaxInt32 {
			return overflowError("local offset exceeds signed 32-bit seconds")
		}
		candidate := wall.Add(-time.Duration(offset) * time.Second)
		if candidate.Before(start) || !candidate.Before(end) {
			return nil
		}
		if found {
			return ErrLocalTimeFold
		}
		exact, exactOffset, found = candidate, UTCOffsetSeconds(offset), true
		return nil
	})
	if err != nil {
		return LocalTimeResolution{}, err
	}
	if !found {
		return LocalTimeResolution{}, ErrLocalTimeGap
	}
	instant, err := NewInstant(exact)
	if err != nil {
		return LocalTimeResolution{}, err
	}
	return LocalTimeResolution{Instant: instant, Offset: exactOffset}, nil
}
