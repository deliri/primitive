package process_test

import (
	"encoding/gob"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/process"
)

const (
	replacedImageMarker = "PRIMITIVE_REPLACED_IMAGE"
	replacedImageStatus = 41
)

// replacedImageReport is what the reporting image observes about itself.
type replacedImageReport struct {
	WorkingDirectory string
	Arguments        []string
	Environment      []string
	Identity         int
}

// Contract refusals precede the platform leaf, so the same rows hold on every
// host. The test continuing after each call is the proof the caller survived.
func TestReplaceCurrentContractRefusalLeavesCallerRunning(t *testing.T) {
	t.Parallel()

	command := absolutePath(t, os.Args[0])
	exact := process.Environment{Mode: process.EnvironmentModeExact}
	variable := environmentVariable(t, replacedImageMarker, "refused")
	cases := []struct {
		name    string
		request process.ReplaceRequest
	}{
		{name: "zero request", request: process.ReplaceRequest{}},
		{name: "unset command", request: process.ReplaceRequest{Environment: exact}},
		{name: "unset argument", request: process.ReplaceRequest{Command: command, Arguments: []process.Argument{{}}, Environment: exact}},
		{name: "unknown environment mode", request: process.ReplaceRequest{Command: command}},
		{name: "inherited environment", request: process.ReplaceRequest{Command: command, Environment: process.Environment{Mode: process.EnvironmentModeInherit}}},
		{name: "duplicate exact environment name", request: process.ReplaceRequest{Command: command, Environment: process.Environment{Mode: process.EnvironmentModeExact, Variables: []process.EnvironmentVariable{variable, variable}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			validation := tc.request.Validate()
			got := process.ReplaceCurrent(tc.request)
			if !errors.Is(validation, core.ErrProcessContract) || !errors.Is(got, core.ErrProcessContract) || errors.Is(got, core.ErrProcessStart) || errors.Is(got, core.ErrProcessUnsupported) {
				t.Fatalf("refusal = (validation %v, replacement %v), want %v before any native attempt", validation, got, core.ErrProcessContract)
			}
		})
	}
}

// The original image proves its own Go state is abandoned: its deferred output
// must never appear once the new image owns the process.
func helperReplaceCurrent(t *testing.T, mode string, forwarded []string) {
	t.Helper()
	defer func() {
		if _, err := fmt.Fprintln(os.Stdout, "deferred cleanup ran"); err != nil {
			t.Fatalf("deferred helper output = %v, want nil", err)
		}
	}()
	executable, err := os.Executable()
	if err != nil {
		os.Exit(94)
	}
	request := process.ReplaceRequest{
		Command:     absolutePath(t, executable),
		Arguments:   arguments(t, append([]string{"-test.run=^TestProcessHelper$", "--", "replaced-image"}, forwarded...)...),
		Environment: process.Environment{Mode: process.EnvironmentModeExact},
	}
	switch mode {
	case "empty":
	case "exact":
		request.Environment.Variables = []process.EnvironmentVariable{environmentVariable(t, replacedImageMarker, "exact=value")}
	case "caught-signal":
		// Receiving its own signal proves this image catches it before the
		// replacement, so a default death afterwards belongs to the new image.
		caught := make(chan os.Signal, 1)
		signal.Notify(caught, syscall.SIGTERM)
		self, findErr := os.FindProcess(os.Getpid())
		if findErr != nil || self.Signal(syscall.SIGTERM) != nil {
			os.Exit(94)
		}
		<-caught
		request.Arguments = arguments(t, "-test.run=^TestProcessHelper$", "--", "wait")
	default:
		os.Exit(93)
	}
	err = process.ReplaceCurrent(request)
	fmt.Fprintf(os.Stderr, "replacement returned: %v", err)
	os.Exit(96)
}

func helperReplacedImage(forwarded []string) {
	directory, err := os.Getwd()
	if err != nil {
		os.Exit(91)
	}
	report := replacedImageReport{WorkingDirectory: directory, Arguments: forwarded, Environment: os.Environ(), Identity: os.Getpid()}
	if err := gob.NewEncoder(os.Stdout).Encode(report); err != nil {
		os.Exit(95)
	}
	os.Exit(replacedImageStatus)
}

// helperRelayImage is the counterexample to a replacement: the same report
// produced by a child of the started process, relayed with its status.
func helperRelayImage(forwarded []string) {
	child := exec.Command(os.Args[0], append([]string{"-test.run=^TestProcessHelper$", "--", "replaced-image"}, forwarded...)...)
	child.Stdout = os.Stdout
	child.Stderr = os.Stderr
	var exit *exec.ExitError
	if err := child.Run(); !errors.As(err, &exit) {
		os.Exit(94)
	}
	os.Exit(exit.ExitCode())
}

func FuzzReplaceRequestRefusalKeepsCaller(f *testing.F) {
	f.Add("/bin/true", "argument", true, uint8(process.EnvironmentModeExact), false, "NAME", "value")
	f.Add("/bin/true", "", true, uint8(process.EnvironmentModeExact), true, "NAME", "a=b")
	f.Add("relative", "argument", true, uint8(process.EnvironmentModeInherit), false, "", "")
	f.Add("/bin/true", "nul\x00byte", true, uint8(process.EnvironmentModeExact), false, "", "")
	f.Add("/bin/true", "argument", false, uint8(process.EnvironmentModeExact), true, "NA=ME", "value")
	f.Add("/bin/true", "argument", true, uint8(process.EnvironmentModeInherit), true, "NAME", "value")
	f.Add("", "", true, uint8(process.EnvironmentModeUnknown), false, "", "")
	f.Add("/bin/true", "argument", true, uint8(255), true, "NAME", "nul\x00")
	f.Fuzz(func(t *testing.T, commandText, argumentText string, argumentSet bool, mode uint8, carriesVariable bool, nameText, valueText string) {
		command, commandErr := core.ParseAbsolutePath(commandText)
		request := process.ReplaceRequest{Command: command, Environment: process.Environment{Mode: process.EnvironmentMode(mode)}}
		admitted := commandErr == nil
		if argumentSet {
			argument, argumentErr := process.NewArgument(argumentText)
			request.Arguments = []process.Argument{argument}
			admitted = admitted && argumentErr == nil
		}
		variableAdmitted := true
		if carriesVariable {
			name, nameErr := process.NewEnvironmentName(nameText)
			value, valueErr := process.NewEnvironmentValue(valueText)
			request.Environment.Variables = []process.EnvironmentVariable{{Name: name, Value: value}}
			variableAdmitted = nameErr == nil && valueErr == nil
		}
		admitted = admitted && request.Environment.Mode == process.EnvironmentModeExact && variableAdmitted
		err := request.Validate()
		if admitted {
			if err != nil {
				t.Fatalf("admissible replacement request validation = %v, want nil", err)
			}
			return // Native subprocess proof owns a valid replacement.
		}
		if !errors.Is(err, core.ErrProcessContract) {
			t.Fatalf("inadmissible replacement request validation = %v, want %v", err, core.ErrProcessContract)
		}
		if got := process.ReplaceCurrent(request); !errors.Is(got, core.ErrProcessContract) || errors.Is(got, core.ErrProcessStart) {
			t.Fatalf("inadmissible replacement = %v, want %v with the caller still running", got, core.ErrProcessContract)
		}
	})
}
