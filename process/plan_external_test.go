package process_test

import (
	"bytes"
	"errors"
	"math"
	"testing"

	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/process"
)

func TestExecutionPlanJSONAndBindingLayerTriad(t *testing.T) {
	t.Parallel()

	t.Run("positive canonical plan round trips and binds only runner streams", func(t *testing.T) {
		t.Parallel()
		request := processRequest(t, "silent", process.Streams{
			Stdin: bytes.NewReader(nil), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
		})
		plan := planFromRequest(request)
		encoded, encodeErr := plan.MarshalJSON()
		if encodeErr != nil || len(encoded) == 0 {
			t.Fatalf("Plan.MarshalJSON() = (%d bytes, %v), want nonzero and nil", len(encoded), encodeErr)
		}
		var decoded process.Plan
		if err := decoded.UnmarshalJSON(encoded); err != nil {
			t.Fatalf("Plan.UnmarshalJSON() error = %v, want nil", err)
		}
		second, secondErr := decoded.MarshalJSON()
		if secondErr != nil || !bytes.Equal(second, encoded) {
			t.Fatalf("Plan canonical closure = (%q, %v), want (%q, nil)", second, secondErr, encoded)
		}
		bound, bindErr := decoded.Bind(request.Streams)
		if bindErr != nil || bound.Command != request.Command || bound.WorkingDirectory != request.WorkingDirectory || len(bound.Arguments) != len(request.Arguments) {
			t.Fatalf("Plan.Bind() = (%+v, %v), want exact authority facts and nil", bound, bindErr)
		}
	})

	t.Run("negative inherited environment cannot cross the execution capability boundary", func(t *testing.T) {
		t.Parallel()
		request := processRequest(t, "silent", process.Streams{
			Stdin: bytes.NewReader(nil), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
		})
		plan := planFromRequest(request)
		plan.Environment = process.Environment{Mode: process.EnvironmentModeInherit}
		if gotErr := plan.Validate(); !errors.Is(gotErr, core.ErrProcessContract) {
			t.Fatalf("Plan.Validate(inherited environment) error = %v, want errors.Is(..., %v)", gotErr, core.ErrProcessContract)
		}
	})

	t.Run("neutral empty exact environment and silent arguments remain explicit", func(t *testing.T) {
		t.Parallel()
		request := processRequest(t, "silent", process.Streams{
			Stdin: bytes.NewReader(nil), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
		})
		plan := planFromRequest(request)
		plan.Environment = process.Environment{Mode: process.EnvironmentModeExact, Variables: []process.EnvironmentVariable{}}
		encoded, gotErr := plan.MarshalJSON()
		if gotErr != nil || !bytes.Contains(encoded, []byte(`"environment":[]`)) {
			t.Fatalf("Plan.MarshalJSON(empty exact environment) = (%q, %v), want explicit empty environment and nil", encoded, gotErr)
		}
	})
}

func planFromRequest(request process.Request) process.Plan {
	containment := request.Containment
	if containment == (process.Containment{}) {
		containment = process.Containment{Isolation: process.IsolationDirect, CancelSignal: process.CancelSignalKill}
	}
	environment := request.Environment
	if environment.Mode == process.EnvironmentModeInherit {
		environment = process.Environment{Mode: process.EnvironmentModeExact, Variables: []process.EnvironmentVariable{}}
	}
	return process.Plan{
		SchemaVersion: process.ExecutionPlanSchemaVersion,
		Command:       request.Command, WorkingDirectory: request.WorkingDirectory,
		Arguments: request.Arguments, Environment: environment,
		OutputPolicy: request.OutputPolicy, WaitDelay: request.WaitDelay,
		Containment: containment,
	}
}

// A plan crosses to a runner as JSON. A memory limit that disappears on the way
// lets the child run without the bound its authority signed.
func TestExecutionPlanJSONKeepsMemoryLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		want uint64
	}{
		{name: "neutral/no limit stays absent", want: 0},
		{name: "boundary/smallest limit survives", want: 1},
		{name: "positive/ordinary limit survives", want: 64 << 20},
		{name: "boundary/largest signed extent survives", want: math.MaxInt64},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			limit, err := core.NewByteLength(tc.want)
			if err != nil {
				t.Fatal(err)
			}
			request := processRequest(t, "silent", process.Streams{Stdin: bytes.NewReader(nil), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}})
			plan := planFromRequest(request)
			plan.Containment.MemoryMax = limit
			encoded, err := plan.MarshalJSON()
			if err != nil {
				t.Fatalf("Plan.MarshalJSON() error = %v, want nil", err)
			}
			if gotMember := bytes.Contains(encoded, []byte(`"memory_max"`)); gotMember != (tc.want != 0) {
				t.Fatalf("Plan.MarshalJSON() = %s, memory_max present = %t, want %t", encoded, gotMember, tc.want != 0)
			}
			var decoded process.Plan
			if err := decoded.UnmarshalJSON(encoded); err != nil {
				t.Fatalf("Plan.UnmarshalJSON() error = %v, want nil", err)
			}
			bound, err := decoded.Bind(request.Streams)
			if err != nil {
				t.Fatalf("Plan.Bind() error = %v, want nil", err)
			}
			if got := bound.Containment; got != plan.Containment {
				t.Fatalf("Plan JSON round trip containment = %+v, want %+v", got, plan.Containment)
			}
		})
	}
}

func TestExecutionPlanJSONRefusesMalformedMemoryLimit(t *testing.T) {
	t.Parallel()
	limit, err := core.NewByteLength(4096)
	if err != nil {
		t.Fatal(err)
	}
	plan := planFromRequest(processRequest(t, "silent", process.Streams{Stdin: bytes.NewReader(nil), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}))
	plan.Containment.MemoryMax = limit
	encoded, err := plan.MarshalJSON()
	if err != nil || !bytes.Contains(encoded, []byte(`"memory_max":4096`)) {
		t.Fatalf("Plan.MarshalJSON() = (%s, %v), want a 4096 limit and nil", encoded, err)
	}
	for _, hostile := range []string{`-1`, `4096.5`, `"4096"`, `04096`, `9223372036854775808`, `18446744073709551616`} {
		t.Run("negative/"+hostile, func(t *testing.T) {
			t.Parallel()
			got := plan
			document := bytes.Replace(encoded, []byte(`"memory_max":4096`), []byte(`"memory_max":`+hostile), 1)
			if gotErr := got.UnmarshalJSON(document); !errors.Is(gotErr, core.ErrProcessContract) {
				t.Fatalf("Plan.UnmarshalJSON(memory_max %s) error = %v, want errors.Is %v", hostile, gotErr, core.ErrProcessContract)
			}
			if got.Containment != plan.Containment {
				t.Fatalf("Plan.UnmarshalJSON(memory_max %s) changed the receiver to %+v", hostile, got.Containment)
			}
		})
	}
}
