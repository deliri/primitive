package hostfacts

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestPublicOperationsAreExactIntentEntryPoints(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("filepath.Glob() error = %v, want nil", err)
	}
	set := token.NewFileSet()
	var got []string
	for _, filePath := range files {
		if len(filePath) >= len("_test.go") &&
			filePath[len(filePath)-len("_test.go"):] == "_test.go" {
			continue
		}
		file, parseErr := parser.ParseFile(set, filePath, nil, parser.SkipObjectResolution)
		if parseErr != nil {
			t.Fatalf("parser.ParseFile(%q) error = %v, want nil", filePath, parseErr)
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Recv != nil || !ast.IsExported(function.Name.Name) {
				continue
			}
			got = append(got, function.Name.Name)
		}
	}
	slices.Sort(got)
	want := []string{
		"AmbientEnvironment",
		"ApplyGoMemoryLimit",
		"AssessDisk",
		"AssessGoMemory",
		"ClassifyGoOOMBanner",
		"CurrentGoStackFrames",
		"CurrentPlatform",
		"Executable",
		"LookupAmbientEnvironment",
		"NewPercent",
		"ObserveCollectedGoHeap",
		"ObserveDiskActivity",
		"ObserveDiskRotation",
		"ObserveEffectiveUser",
		"ObserveEffectiveWorkloadMemoryLimit",
		"ObserveGoAllocationTotal",
		"ObserveGoBuildMetadata",
		"ObserveGoCPUConcurrency",
		"ObserveHostname",
		"ObserveKernel",
		"ObserveLogicalCPUCount",
		"ObservePhysicalMemory",
		"ObserveResourceUsage",
		"ObserveSystemdScope",
		"ObserveTerminalGeometry",
		"ObserveTimeZone",
		"ObserveWorkloadMemoryHeadroom",
		"ObserveWorkloadMemoryScopeParent",
		"ReclaimIdleWorkloadMemoryCache",
		"RemoveAmbientEnvironment",
		"ResolveGoProgramCounter",
		"ResolveWorkingPath",
		"SetAmbientEnvironment",
		"TemporaryDirectory",
		"UserCacheDirectory",
		"UserConfigDirectory",
		"UserHomeDirectory",
		"WorkingDirectory",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("exported Hostfacts operations = %q, want exactly %q", got, want)
	}
}

type hostfactsIngress[T any] struct{ Value T }
type hostfactsObservation[T any] struct{ Value T }
type hostfactsKernelFlow[T any] struct{ Value T }
type hostfactsPersistence[T any] struct{ Value T }
type hostfactsCapability[T any] struct{ Value T }
type hostfactsError[T any] struct{ Value T }

type hostfactsStructInventory struct {
	DiskActivityRequest       hostfactsIngress[DiskActivityRequest]
	DiskActivity              hostfactsObservation[DiskActivity]
	DiskActivityCounters      hostfactsKernelFlow[diskActivityCounters]
	ResourceUsageRequest      hostfactsIngress[ResourceUsageRequest]
	SystemdScopeRequest       hostfactsIngress[SystemdScopeRequest]
	ResourceUsage             hostfactsObservation[ResourceUsage]
	ScopeCPU                  hostfactsObservation[ScopeCPU]
	ScopeCgroup               hostfactsKernelFlow[scopeCgroup]
	ScopeSample               hostfactsKernelFlow[scopeSample]
	CPUStatFold               hostfactsKernelFlow[cpuStatFold]
	ResourceCPUCounters       hostfactsKernelFlow[resourceCPUCounters]
	LinuxCPUSample            hostfactsKernelFlow[linuxCPUSample]
	LinuxMemorySample         hostfactsKernelFlow[linuxMemorySample]
	GoBuildVCS                hostfactsObservation[GoBuildVCS]
	GoBuildMetadata           hostfactsObservation[GoBuildMetadata]
	GoMemoryLimitRequest      hostfactsIngress[GoMemoryLimitRequest]
	GoMemoryLimitResult       hostfactsObservation[GoMemoryLimitResult]
	GoStackFrame              hostfactsObservation[GoStackFrame]
	TimeZoneRequest           hostfactsIngress[TimeZoneRequest]
	OOMWire                   hostfactsPersistence[goOOMBannerWire]
	TerminalGeometryRequest   hostfactsIngress[TerminalGeometryRequest]
	TerminalWindow            hostfactsKernelFlow[terminalWindow]
	LineScan                  hostfactsKernelFlow[boundedLineScan]
	GoOOMBannerRequest        hostfactsIngress[GoOOMBannerRequest]
	Failure                   hostfactsError[Failure]
	Hostname                  hostfactsObservation[Hostname]
	UserName                  hostfactsObservation[UserName]
	KernelText                hostfactsObservation[KernelText]
	KernelObservation         hostfactsObservation[KernelObservation]
	Root                      hostfactsCapability[platformRoot]
	DiskRotationRequest       hostfactsIngress[DiskRotationRequest]
	LevelRequest              hostfactsKernelFlow[cgroupLevelRequest]
	LimitFold                 hostfactsKernelFlow[cgroupLimitFold]
	Mount                     hostfactsKernelFlow[cgroupMount]
	Membership                hostfactsKernelFlow[cgroupMembership]
	DiskAssessmentRequest     hostfactsIngress[DiskAssessmentRequest]
	VirtualFileRequest        hostfactsKernelFlow[virtualFileRequest]
	MountSelection            hostfactsKernelFlow[cgroupMountSelection]
	WorkloadMemoryLimit       hostfactsObservation[WorkloadMemoryLimit]
	WorkloadMemoryHeadroom    hostfactsObservation[WorkloadMemoryHeadroom]
	ScopeParentFiles          hostfactsKernelFlow[workloadMemoryScopeParentFiles]
	ScopeParentSelection      hostfactsKernelFlow[workloadMemoryScopeParentSelection]
	OOMScan                   hostfactsKernelFlow[oomScanner]
	GoMemoryAssessment        hostfactsObservation[GoMemoryAssessment]
	DiskAssessment            hostfactsObservation[DiskAssessment]
	GoMemorySnapshot          hostfactsObservation[GoMemorySnapshot]
	GoOOMBannerEvidence       hostfactsPersistence[GoOOMBannerEvidence]
	DiskCapacity              hostfactsObservation[DiskCapacity]
	LevelLimit                hostfactsKernelFlow[cgroupLevelLimit]
	PhysicalMemory            hostfactsObservation[PhysicalMemory]
	LogicalCPUCount           hostfactsObservation[LogicalCPUCount]
	GoCPUConcurrency          hostfactsObservation[GoCPUConcurrency]
	DiskPressurePolicy        hostfactsIngress[DiskPressurePolicy]
	TerminalGeometry          hostfactsObservation[TerminalGeometry]
	Percent                   hostfactsIngress[Percent]
	GoMemoryAssessmentRequest hostfactsIngress[GoMemoryAssessmentRequest]
	GoMemoryPressurePolicy    hostfactsIngress[GoMemoryPressurePolicy]
}

func TestProductionStructDataFlowInventory(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("source inventory = %v, want nil", err)
	}
	var got []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s = %v, want nil", name, err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			spec, ok := node.(*ast.TypeSpec)
			if !ok {
				return true
			}
			if _, ok := spec.Type.(*ast.StructType); ok {
				got = append(got, spec.Name.Name)
			}
			return false
		})
	}
	slices.Sort(got)
	got = slices.Compact(got) // platformRoot has one platform-specific definition per build.
	inventory := reflect.TypeFor[hostfactsStructInventory]()
	var want []string
	for entry := range inventory.Fields() {
		value := entry.Type.Field(0).Type
		if value.Kind() != reflect.Struct || value.Name() == "" {
			t.Fatalf("inventory %s = %v, want named production struct", entry.Name, value)
		}
		want = append(want, value.Name())
	}
	// Only Darwin builds declare this kernel flow, so no shared type can name it.
	want = append(want, "resourceMachCPUBuffer")
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("production structs = %q, want exactly typed inventory %q", got, want)
	}
}
