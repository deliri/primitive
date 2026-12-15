package core

import (
	"errors"
	"testing"
)

func TestMCPServerErrorIdentityParents(t *testing.T) {
	t.Parallel()
	rows := []struct {
		err, target error
		want        bool
	}{
		{ErrMCPServerContract, ErrPrimitiveContract, true},
		{ErrPrimitiveContract, ErrMCPServerContract, false},
		{ErrJSONContract, ErrMCPServerContract, false},
		{ErrMCPServerContract, ErrJSONContract, false},
	}
	for _, row := range rows {
		if got := errors.Is(row.err, row.target); got != row.want {
			t.Fatalf("errors.Is(%v, %v) = %t, want %t", row.err, row.target, got, row.want)
		}
	}
}
