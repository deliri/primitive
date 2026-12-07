package process

import (
	"errors"

	"github.com/deliri/primitive/v2026/core"
)

// ReplaceRequest names the command image the calling process becomes. The
// image keeps the caller's process identity, working directory, standard
// streams and controlling terminal; the request supplies its argv and its
// exact environment. The kernel inherits no environment on the caller's
// behalf, so hostfacts supplies the ambient one when the image should keep it.
type ReplaceRequest struct {
	Arguments   []Argument
	Environment Environment
	Command     core.AbsolutePath
}

// Validate rejects a request the native replacement could not carry exactly.
func (r ReplaceRequest) Validate() error {
	if err := r.Command.Validate(); err != nil {
		return errors.Join(core.ErrProcessContract, err)
	}
	if err := validateArguments(r.Arguments); err != nil {
		return err
	}
	if err := r.Environment.Validate(); err != nil {
		return err
	}
	if r.Environment.Mode != EnvironmentModeExact {
		return contractError("replacement requires an exact environment")
	}
	return nil
}

// ReplaceCurrent replaces the calling process image with the requested
// command. The new image is the same process: its identity, parent, process
// group, session, working directory and inherited descriptors are unchanged,
// so the parent observes the command's own exit status or termination signal
// and a terminal delivers its signals to the command directly.
//
// A successful replacement never returns. No deferred function runs, no
// caller stream is flushed, and descriptors Go opened are closed by the
// kernel; the caller finishes required cleanup first. Signals the caller
// catches return to their default action in the new image, and signals the
// caller ignores stay ignored.
//
// An invalid request returns ErrProcessContract and a native refusal returns
// ErrProcessStart with its cause; the calling process then continues
// unchanged. A host with no image replacement returns ErrProcessUnsupported
// for every valid request.
func ReplaceCurrent(request ReplaceRequest) error {
	if err := request.Validate(); err != nil {
		return err
	}
	image := make([]string, 0, len(request.Arguments)+1)
	image = append(image, request.Command.String())
	for _, argument := range request.Arguments {
		image = append(image, argument.value)
	}
	return replaceCurrent(request.Command, image, request.Environment.project())
}
