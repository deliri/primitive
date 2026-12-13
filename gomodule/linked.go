package gomodule

import (
	"runtime/debug"

	"github.com/deliri/primitive/v2026/core"
)

// ObserveLinkedRequirement reads the running executable's compiler metadata.
// A replacement or ambiguous binding cannot attest a published dependency.
func ObserveLinkedRequirement(path Path) (Requirement, error) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return Requirement{}, core.ErrGoModuleContract
	}
	return linkedRequirement(info, path)
}

func linkedRequirement(info *debug.BuildInfo, path Path) (Requirement, error) {
	if info == nil || path.Validate() != nil {
		return Requirement{}, core.ErrGoModuleContract
	}
	var linked *debug.Module
	for _, dep := range info.Deps {
		if dep == nil {
			return Requirement{}, core.ErrGoModuleContract
		}
		if dep.Path != path.String() {
			continue
		}
		if linked != nil || dep.Replace != nil {
			return Requirement{}, core.ErrGoModuleContract
		}
		linked = dep
	}
	if linked == nil {
		return Requirement{}, core.ErrGoModuleContract
	}
	result := Requirement{Path: path, Version: linked.Version}
	if err := result.Validate(); err != nil {
		return Requirement{}, err
	}
	return result, nil
}
