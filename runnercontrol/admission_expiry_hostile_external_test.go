package runnercontrol_test

import (
	"errors"
	"testing"

	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/runnercontrol"
	"github.com/deliri/primitive/v2027/temporal"
)

// A run cannot be admitted under a grant that had already expired. Each grant
// expires alone here, so one live grant cannot vouch for another.
func TestAdmittedRunRefusesEveryExpiredGrant(t *testing.T) {
	t.Parallel()
	_, base := admissionFixture(t)
	const admitted = 50
	for _, grant := range []struct {
		expire func(*runnercontrol.AdmittedRun, temporal.Instant) error
		name   string
	}{
		{name: "repository", expire: func(r *runnercontrol.AdmittedRun, at temporal.Instant) error {
			r.Repository.ExpiresAt = at
			repository, repositoryErr := runnercontrol.NewRepositoryGrant(r.Repository)
			r.Repository, r.Source.RepositoryGrant = repository, repository.Identity
			source, sourceErr := runnercontrol.NewSourceGrant(r.Source)
			r.Source = source
			return errors.Join(repositoryErr, sourceErr)
		}},
		{name: "delivery", expire: func(r *runnercontrol.AdmittedRun, at temporal.Instant) (err error) {
			r.Delivery.ExpiresAt = at
			r.Delivery, err = runnercontrol.NewOriginDeliveryGrant(r.Delivery)
			return err
		}},
		{name: "source", expire: func(r *runnercontrol.AdmittedRun, at temporal.Instant) (err error) {
			r.Source.ExpiresAt = at
			r.Source, err = runnercontrol.NewSourceGrant(r.Source)
			return err
		}},
	} {
		for _, tc := range []struct {
			wantErr error
			name    string
			expires int64
		}{
			{name: "one nanosecond left", expires: admitted + 1},
			{name: "expiring at admission", expires: admitted, wantErr: core.ErrPrimitiveContract},
			{name: "expired a nanosecond before", expires: admitted - 1, wantErr: core.ErrPrimitiveContract},
		} {
			t.Run(grant.name+" "+tc.name, func(t *testing.T) {
				t.Parallel()
				run := base
				run.AdmittedAt = temporal.InstantFromNanoseconds(admitted)
				if err := grant.expire(&run, temporal.InstantFromNanoseconds(tc.expires)); err != nil {
					t.Fatalf("grant fixture error = %v, want nil", err)
				}
				if err := run.Validate(); !errors.Is(err, tc.wantErr) {
					t.Fatalf("Validate() error = %v, want %v", err, tc.wantErr)
				}
			})
		}
	}
}
