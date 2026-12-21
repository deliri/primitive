package timematch

import (
	"errors"
	"testing"

	"github.com/deliri/primitive/v2027/core"
)

// A provider coordinate becomes one URL path segment. "." and ".." survive
// percent-encoding and name another resource: removing event ".." would send
// a DELETE for the calendar itself.
func TestProviderCoordinatesRefuseDotSegments(t *testing.T) {
	t.Parallel()
	calendar := calendarID(t, "primary")
	for _, row := range []struct {
		name, value string
		wantErr     error
	}{
		{name: "hostile/parent segment", value: "..", wantErr: core.ErrTimeMatchContract},
		{name: "hostile/current segment", value: ".", wantErr: core.ErrTimeMatchContract},
		{name: "neutral/three dots are an ordinary name", value: "..."},
		{name: "neutral/dots inside a name", value: "a..b"},
		{name: "neutral/leading dot", value: ".hidden"},
		{name: "neutral/escaped slash keeps dots inside one segment", value: "../x"},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			_, calendarErr := ParseCalendarID(row.value)
			_, eventErr := ParseProviderEventID(row.value)
			refErr := EventRef{ID: EventID{value: "abcdef0123456789"}, Calendar: calendar, Resource: row.value, Provider: ProviderMicrosoft}.Validate()
			for owner, gotErr := range map[string]error{"ParseCalendarID": calendarErr, "ParseProviderEventID": eventErr, "EventRef.Validate": refErr} {
				if !errors.Is(gotErr, row.wantErr) {
					t.Errorf("%s(%q) error = %v, want %v", owner, row.value, gotErr, row.wantErr)
				}
			}
		})
	}
}
