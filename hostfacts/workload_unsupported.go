//go:build !linux

package hostfacts

import (
	"context"

	"github.com/deliri/primitive/v2027/contextstate"
)

func observeEffectiveWorkloadMemoryLimit(ctx context.Context) (WorkloadMemoryLimit, error) {
	if err := contextstate.Validate(ctx); err != nil {
		return WorkloadMemoryLimit{}, err
	}
	return unsupportedWorkloadMemoryLimit()
}
