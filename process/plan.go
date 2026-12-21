package process

import (
	json "encoding/json/v2"
	"errors"

	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/temporal"
)

const ExecutionPlanSchemaVersion uint16 = 2

// Plan is the stream-free, exact execution capability carried across a
// trusted control boundary. The authority compiles it from closed policy;
// the runner supplies only its owned streams before execution.
type Plan struct {
	Command          core.AbsolutePath
	WorkingDirectory core.AbsolutePath
	Arguments        []Argument
	Environment      Environment
	OutputPolicy     OutputPolicy
	WaitDelay        temporal.Duration
	SchemaVersion    uint16
	Containment      Containment
}

func (p Plan) Validate() error {
	if p.SchemaVersion != ExecutionPlanSchemaVersion {
		return contractError("execution plan schema version is unsupported")
	}
	request := Request{
		Command: p.Command, WorkingDirectory: p.WorkingDirectory,
		Arguments: p.Arguments, Environment: p.Environment,
		OutputPolicy: p.OutputPolicy, WaitDelay: p.WaitDelay,
		Containment: p.Containment,
	}
	if err := validateRequestHead(request); err != nil {
		return err
	}
	if p.Environment.Mode != EnvironmentModeExact {
		return contractError("execution plan environment is not exact")
	}
	maximum := uint64(core.DefaultStrictJSONLimits().ArrayItemMaximum)
	if uint64(len(p.Arguments)) > maximum || uint64(len(p.Environment.Variables)) > maximum {
		return contractError("execution plan array exceeds JSON limit")
	}
	if err := p.OutputPolicy.Validate(); err != nil {
		return err
	}
	if err := p.WaitDelay.Validate(); err != nil {
		return errors.Join(core.ErrProcessContract, err)
	}
	return p.Containment.Validate()
}

// Bind supplies the runner-owned streams without changing any authority-owned
// execution fact.
func (p Plan) Bind(streams Streams) (Request, error) {
	if err := errors.Join(p.Validate(), streams.Validate()); err != nil {
		return Request{}, errors.Join(core.ErrProcessContract, err)
	}
	request := Request{
		Streams: streams, Command: p.Command, WorkingDirectory: p.WorkingDirectory,
		Arguments: append([]Argument(nil), p.Arguments...),
		Environment: Environment{
			Mode:      p.Environment.Mode,
			Variables: append([]EnvironmentVariable(nil), p.Environment.Variables...),
		},
		OutputPolicy: p.OutputPolicy, WaitDelay: p.WaitDelay, Containment: p.Containment,
	}
	return request, request.Validate()
}

type planWire struct {
	Command          core.AbsolutePath `json:"command"`
	WorkingDirectory core.AbsolutePath `json:"working_directory"`
	Isolation        string            `json:"isolation"`
	CancelSignal     string            `json:"cancel_signal"`
	Arguments        []string          `json:"arguments"`
	Environment      []string          `json:"environment"`
	OutputPolicy     OutputPolicy      `json:"output"`
	WaitDelay        temporal.Duration `json:"wait_delay"`
	MemoryMax        core.ByteLength   `json:"memory_max,omitzero"`
	SchemaVersion    uint16            `json:"schema_version"`
}

func (p Plan) MarshalJSON() ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, errors.Join(core.ErrJSONContract, err)
	}
	// Validate has admitted every argument and the exact environment, so the
	// projections below are read directly rather than re-admitted.
	arguments := make([]string, len(p.Arguments))
	for index := range p.Arguments {
		arguments[index] = p.Arguments[index].value
	}
	environment := p.Environment.project()
	encoded, err := core.MarshalCanonicalJSONDocument(planWire{
		SchemaVersion: p.SchemaVersion, Command: p.Command,
		WorkingDirectory: p.WorkingDirectory, Arguments: arguments,
		Environment: environment, OutputPolicy: p.OutputPolicy,
		WaitDelay: p.WaitDelay, Isolation: p.Containment.Isolation.String(),
		CancelSignal: p.Containment.CancelSignal.String(),
		MemoryMax:    p.Containment.MemoryMax,
	})
	if err != nil || len(encoded) > core.JSONDocumentMaximumBytes {
		return nil, errors.Join(core.ErrJSONContract, core.ErrProcessContract, err)
	}
	return encoded, nil
}

func (p *Plan) UnmarshalJSON(data []byte) error {
	if p == nil {
		return errors.Join(core.ErrJSONContract, core.ErrProcessContract)
	}
	wire, err := core.DecodeStrictJSONStructure[planWire](data, core.DefaultStrictJSONLimits())
	if err != nil {
		return errors.Join(core.ErrProcessContract, err)
	}
	arguments, argumentsErr := ParseArguments(wire.Arguments)
	environment, environmentErr := ParseExactEnvironment(wire.Environment)
	containment, containmentErr := parsePlanContainment(wire)
	if err := errors.Join(argumentsErr, environmentErr, containmentErr); err != nil {
		return errors.Join(core.ErrJSONContract, core.ErrProcessContract, err)
	}
	candidate := Plan{
		SchemaVersion: wire.SchemaVersion, Command: wire.Command,
		WorkingDirectory: wire.WorkingDirectory, Arguments: arguments,
		Environment: environment, OutputPolicy: wire.OutputPolicy,
		WaitDelay: wire.WaitDelay, Containment: containment,
	}
	// Omitted vectors and noncanonical spellings can make the published
	// representation larger than the admitted input. Use the same Go-backed
	// encoder as publication before committing the receiver.
	if _, err := candidate.MarshalJSON(); err != nil {
		return errors.Join(core.ErrJSONContract, err)
	}
	*p = candidate
	return nil
}

func parsePlanContainment(wire planWire) (Containment, error) {
	parsedIsolation := IsolationUnknown
	for candidate := IsolationDirect; candidate < isolationLimit; candidate++ {
		if candidate.String() == wire.Isolation {
			parsedIsolation = candidate
			break
		}
	}
	parsedSignal := CancelSignalUnknown
	for candidate := CancelSignalKill; candidate < cancelSignalLimit; candidate++ {
		if candidate.String() == wire.CancelSignal {
			parsedSignal = candidate
			break
		}
	}
	containment := Containment{Isolation: parsedIsolation, CancelSignal: parsedSignal, MemoryMax: wire.MemoryMax}
	return containment, containment.Validate()
}

var (
	_ core.ValidatedJSONMarshaler = Plan{}
	_ json.Unmarshaler            = (*Plan)(nil)
)
