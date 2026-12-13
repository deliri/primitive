package gomodule

import (
	"errors"
	"runtime/debug"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"golang.org/x/mod/module"
)

func TestObserveLinkedRequirement(t *testing.T) {
	path, err := ParsePath("golang.org/x/mod")
	if err != nil {
		t.Fatal(err)
	}
	result, err := ObserveLinkedRequirement(path)
	info, ok := debug.ReadBuildInfo()
	if !ok || err != nil {
		t.Fatalf("native observation = %+v, %v, info available %t", result, err, ok)
	}
	for _, dep := range info.Deps {
		if dep.Path == path.String() && dep.Replace == nil && result.Path == path && dep.Version == result.Version && dep.Version != "" {
			return
		}
	}
	t.Fatalf("no matching native binding for %+v", result)
}

func TestLinkedRequirementRefusesUnprovenBindings(t *testing.T) {
	path, err := ParsePath("example.org/lib")
	if err != nil {
		t.Fatal(err)
	}
	dep := &debug.Module{Path: path.String(), Version: "v1.2.3"}
	other := &debug.Module{Path: "example.org/other", Replace: &debug.Module{Path: "./local"}}
	replacement := *dep
	replacement.Replace = other
	for _, tc := range []struct {
		name string
		info *debug.BuildInfo
		path Path
	}{
		{"missing build", nil, path},
		{"invalid path", &debug.BuildInfo{Deps: []*debug.Module{dep}}, Path{}},
		{"empty", &debug.BuildInfo{}, path},
		{"other", &debug.BuildInfo{Deps: []*debug.Module{other}}, path},
		{"missing slot", &debug.BuildInfo{Deps: []*debug.Module{nil}}, path},
		{"trailing gap", &debug.BuildInfo{Deps: []*debug.Module{dep, nil}}, path},
		{"duplicate", &debug.BuildInfo{Deps: []*debug.Module{dep, dep}}, path},
		{"replacement", &debug.BuildInfo{Deps: []*debug.Module{&replacement}}, path},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := linkedRequirement(tc.info, tc.path)
			if got != (Requirement{}) || !errors.Is(err, core.ErrGoModuleContract) {
				t.Fatalf("linked = %+v, %v, want empty and module refusal", got, err)
			}
		})
	}
}

func FuzzLinkedRequirement(f *testing.F) {
	for _, v := range []string{"v1.2.3", "v1.2", "v2.0.0", "v1.2.3-rc.1", "v1.2.3+build", "", "garbage"} {
		f.Add(v)
	}
	f.Fuzz(func(t *testing.T, v string) {
		path, err := ParsePath("example.org/lib")
		if err != nil {
			t.Fatal(err)
		}
		info := &debug.BuildInfo{Deps: []*debug.Module{{Path: "example.org/other", Replace: &debug.Module{Path: "./other"}}, {Path: path.String(), Version: v}}}
		got, err := linkedRequirement(info, path)
		if module.Check(path.String(), v) != nil || module.CanonicalVersion(v) != v {
			if got != (Requirement{}) || !errors.Is(err, core.ErrGoModuleContract) {
				t.Fatalf("version %q = %+v, %v, want refusal", v, got, err)
			}
		} else if err != nil || got.Path != path || got.Version != v {
			t.Fatalf("version %q = %+v, %v, want exact dependency", v, got, err)
		}
	})
}
