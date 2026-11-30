package timematch

import (
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

func TestNewEventAlertsValidatesAtIngress(t *testing.T) {
	t.Parallel()
	minutes := func(n uint64) temporal.Duration {
		d, err := temporal.DurationFromMinutes(n)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	if alerts, err := NewEventAlerts(minutes(1440), minutes(60)); err != nil || len(alerts) != 2 {
		t.Fatalf("NewEventAlerts(1 day, 1 hour) = (%v, %v)", alerts, err)
	}
	if alerts, err := NewEventAlerts(); err != nil || alerts != nil {
		t.Fatalf("NewEventAlerts() = (%v, %v), want none", alerts, err)
	}
	half, err := temporal.DurationFromSeconds(30)
	if err != nil {
		t.Fatal(err)
	}
	for name, leads := range map[string][]temporal.Duration{
		"duplicate":       {minutes(60), minutes(60)},
		"six alerts":      {minutes(1), minutes(2), minutes(3), minutes(4), minutes(5), minutes(6)},
		"sub-minute":      {half},
		"past four weeks": {minutes(40321)},
	} {
		if alerts, err := NewEventAlerts(leads...); !errors.Is(err, core.ErrTimeMatchContract) || alerts != nil {
			t.Fatalf("%s = (%v, %v), want refusal", name, alerts, err)
		}
	}
}
