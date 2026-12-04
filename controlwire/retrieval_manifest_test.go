package controlwire

import (
	"errors"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/exchange"
)

func TestRetrievalManifestRouteKeepsTheSignedFamily(t *testing.T) {
	t.Parallel()
	offering := core.Offering{Token: "peachfuzz"}
	base, err := NewRouteContract(offering, RouteFamilyRetrievals)
	if err != nil {
		t.Fatal(err)
	}
	wantCapability, err := base.ProtocolCapability(Revision2026V1)
	if err != nil {
		t.Fatal(err)
	}
	for raw := range 256 {
		door := RetrievalManifestDoor(raw)
		route, err := NewRetrievalManifestRoute(offering, door)
		switch door {
		case RetrievalManifestReconcile:
			checkManifestRoute(t, route, err, wantCapability, "/v2026/control/peachfuzz/retrievals/manifest")
		case RetrievalManifestEntries:
			checkManifestRoute(t, route, err, wantCapability, "/v2026/control/peachfuzz/retrievals/manifest/entries")
		default:
			if !errors.Is(err, core.ErrControlWireRoute) || route != (RouteContract{}) {
				t.Fatalf("door %d = (%+v, %v), want a route refusal", raw, route, err)
			}
		}
	}
	foreign := RouteContract{offering: offering, family: RouteFamilyUpdateChecks, manifest: RetrievalManifestEntries}
	if _, err := foreign.Path(); !errors.Is(err, core.ErrControlWireRoute) {
		t.Fatalf("manifest door accepted for a foreign signed family: %v", err)
	}
}

func checkManifestRoute(t *testing.T, route RouteContract, err error, wantCapability ProtocolCapability, wantPath string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	path, pathErr := route.Path()
	method, methodErr := route.Method()
	capability, capabilityErr := route.ProtocolCapability(Revision2026V1)
	if err := errors.Join(pathErr, methodErr, capabilityErr); err != nil {
		t.Fatal(err)
	}
	if path != wantPath || method != exchange.MethodPost || capability != wantCapability {
		t.Fatalf("manifest route = (%q, %v, %+v), want (%q, POST, %+v)", path, method, capability, wantPath, wantCapability)
	}
}
