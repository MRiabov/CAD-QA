package run

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func identityFixtureScope(t *testing.T) shared.ScopeConstants {
	t.Helper()
	root, ok := repositoryRoot()
	if !ok {
		t.Fatal("cannot locate the repository root")
	}
	scope, _, _, err := shared.LoadScopeConstants(filepath.Join(root, "generator", "config", "scope-constants.yaml"))
	if err != nil {
		t.Fatalf("load scope constants: %v", err)
	}
	return scope
}

func identityFixtureEnvironment(t *testing.T) *environment {
	t.Helper()
	return &environment{
		logger:         newLogger(LogLevelError, &bytes.Buffer{}),
		scopeConstants: identityFixtureScope(t),
		manifest: iocontracts.RunManifest{
			ImplementationScope: iocontracts.ScopeP0,
			ExecutionEnvironment: iocontracts.ExecutionEnvironment{
				OSArch:             "linux/amd64",
				TimeoutSeconds:     30,
				MemoryLimitBytes:   2 * 1024 * 1024 * 1024,
				WorkerPreload:      true,
				WorkerRequestLimit: 64,
			},
			ComponentVersions: iocontracts.ComponentVersions{
				Selection:        "2",
				ASTExtractor:     "3",
				RuntimeExtractor: "5",
				Canonicalization: iocontracts.CanonicalizationVersion,
				CadQuery:         "2.8.0",
				OCP:              "7.8.0",
				Python:           "3.12.0",
			},
			PolicyFiles: iocontracts.PolicyFiles{
				ScopeConstants: iocontracts.PolicyFileRef{Version: 4, SHA256: iocontracts.Sha256("a" + strings.Repeat("0", 63))},
			},
		},
	}
}

func runtimeUnitIdentityOf(t *testing.T, fixture *environment) iocontracts.Sha256 {
	t.Helper()
	value, err := fixture.runtimeUnitIdentity("program", "ast-result", runtimeCapturePlan{
		CapturedStates:    2,
		ProbedStates:      1,
		CadQuerySelector:  true,
		CadQueryWorkplane: true,
	})
	if err != nil {
		t.Fatalf("runtime unit identity: %v", err)
	}
	return value
}

// TestRuntimeUnitIdentityNamesOnlyTheRuntimeInputs pins the 02b cache key. A
// version owned by an upstream pipeline stage does not shape a CadQuery capture,
// so it must not rewrite the unit's key: keying the unit on the upstream identity
// re-executed every program after an unrelated version bump instead of restoring
// the captures.
func TestRuntimeUnitIdentityNamesOnlyTheRuntimeInputs(t *testing.T) {
	fixture := identityFixtureEnvironment(t)
	base := runtimeUnitIdentityOf(t, fixture)

	fixture.manifest.ComponentVersions.Selection = "3"
	if got := runtimeUnitIdentityOf(t, fixture); got != base {
		t.Fatal("the selection version changed the 02b unit identity")
	}

	cases := []struct {
		name   string
		change func(*environment)
	}{
		{"runtime extractor", func(e *environment) { e.manifest.ComponentVersions.RuntimeExtractor = "6" }},
		{"ast extractor", func(e *environment) { e.manifest.ComponentVersions.ASTExtractor = "4" }},
		{"cadquery version", func(e *environment) { e.manifest.ComponentVersions.CadQuery = "2.9.0" }},
		{"python version", func(e *environment) { e.manifest.ComponentVersions.Python = "3.13.0" }},
		{"memory limit", func(e *environment) { e.manifest.ExecutionEnvironment.MemoryLimitBytes = 1 << 30 }},
		{"worker request limit", func(e *environment) { e.manifest.ExecutionEnvironment.WorkerRequestLimit = 32 }},
		{"max anchor class size", func(e *environment) {
			setScopeConstant(e.scopeConstants, "max_anchor_class_size", 9)
		}},
		{"probe grid", func(e *environment) { setScopeConstant(e.scopeConstants, "probe_grid_mm", "0.2") }},
		{"probe sampling tolerance", func(e *environment) {
			setScopeConstant(e.scopeConstants, "probe_sampling_tolerance_mm", "0.2")
		}},
		{"probe offset limit", func(e *environment) { setScopeConstant(e.scopeConstants, "probe_offset_limit_mm", "2") }},
		{"probe attempt limit", func(e *environment) { setScopeConstant(e.scopeConstants, "probe_attempt_limit", 64) }},
		{"capture plan", func(e *environment) {}},
	}
	for _, testCase := range cases {
		fresh := identityFixtureEnvironment(t)
		before := runtimeUnitIdentityOf(t, fresh)
		testCase.change(fresh)
		if testCase.name == "capture plan" {
			other, err := fresh.runtimeUnitIdentity("program", "ast-result", runtimeCapturePlan{
				CapturedStates:    3,
				ProbedStates:      3,
				CadQuerySelector:  true,
				CadQueryWorkplane: true,
			})
			if err != nil {
				t.Fatalf("%s: %v", testCase.name, err)
			}
			if other == before {
				t.Fatalf("%s did not change the unit identity", testCase.name)
			}
			continue
		}
		if after := runtimeUnitIdentityOf(t, fresh); after == before {
			t.Fatalf("%s did not change the unit identity", testCase.name)
		}
	}

	// A constant 02b does not read, and the policy-file hash itself, are not
	// part of the unit identity: the file hash stays in the run manifest, but a
	// max_state_entities bump or a construction-constant bump cannot change a
	// CadQuery capture.
	for _, testCase := range []struct {
		name   string
		change func(*environment)
	}{
		{"whole scope file", func(e *environment) {
			e.manifest.PolicyFiles.ScopeConstants.SHA256 = iocontracts.Sha256("b" + strings.Repeat("0", 63))
		}},
		{"max state entities", func(e *environment) { setScopeConstant(e.scopeConstants, "max_state_entities", 501) }},
		{"construction candidates", func(e *environment) {
			setScopeConstant(e.scopeConstants, "max_construction_candidates", 201)
		}},
		{"implementation scope without a plan change", func(e *environment) {
			e.manifest.ImplementationScope = iocontracts.ScopeP1
		}},
	} {
		fresh := identityFixtureEnvironment(t)
		before := runtimeUnitIdentityOf(t, fresh)
		testCase.change(fresh)
		if after := runtimeUnitIdentityOf(t, fresh); after != before {
			t.Fatalf("%s changed the unit identity", testCase.name)
		}
	}

	astResult := func(fixture *environment) iocontracts.Sha256 {
		value, err := fixture.runtimeUnitIdentity("program", "other-ast-result", runtimeCapturePlan{
			CapturedStates:    2,
			ProbedStates:      1,
			CadQuerySelector:  true,
			CadQueryWorkplane: true,
		})
		if err != nil {
			t.Fatalf("other AST result: %v", err)
		}
		return value
	}
	if astResult(identityFixtureEnvironment(t)) == base {
		t.Fatal("the AST extraction result hash did not change the unit identity")
	}
}

func setScopeConstant(scope shared.ScopeConstants, name string, value any) {
	entry := scope.Constants[name]
	entry.Value = value
	scope.Constants[name] = entry
}

// TestRuntimeScopeDigestNamesOnlyTheFiveConstants pins the digest to the five
// constants 02b reads. max_state_entities is a graph-construction constant and
// must not enter the 02b identity.
func TestRuntimeScopeDigestNamesOnlyTheFiveConstants(t *testing.T) {
	base := cadqueryScopeConstants{
		maxStateEntities:         500,
		maxAnchorClassSize:       8,
		probeGridMM:              0.1,
		probeSamplingToleranceMM: 0.1,
		probeOffsetLimitMM:       1,
		probeAttemptLimit:        32,
	}
	digestOf := func(scope cadqueryScopeConstants) iocontracts.Sha256 {
		t.Helper()
		value, err := runtimeScopeDigest(scope)
		if err != nil {
			t.Fatalf("runtime scope digest: %v", err)
		}
		return value
	}
	baseDigest := digestOf(base)

	changedState := base
	changedState.maxStateEntities = 501
	if digestOf(changedState) != baseDigest {
		t.Fatal("max_state_entities entered the 02b runtime digest")
	}

	for _, change := range []struct {
		name   string
		mutate func(*cadqueryScopeConstants)
	}{
		{"max_anchor_class_size", func(scope *cadqueryScopeConstants) { scope.maxAnchorClassSize = 9 }},
		{"probe_grid_mm", func(scope *cadqueryScopeConstants) { scope.probeGridMM = 0.2 }},
		{"probe_sampling_tolerance_mm", func(scope *cadqueryScopeConstants) { scope.probeSamplingToleranceMM = 0.2 }},
		{"probe_offset_limit_mm", func(scope *cadqueryScopeConstants) { scope.probeOffsetLimitMM = 2 }},
		{"probe_attempt_limit", func(scope *cadqueryScopeConstants) { scope.probeAttemptLimit = 64 }},
	} {
		changed := base
		change.mutate(&changed)
		if digestOf(changed) == baseDigest {
			t.Fatalf("%s is not part of the runtime digest", change.name)
		}
	}
}

// TestCapturePlanChangesOnlyWhereTheScopedStatesChange pins the capture plan a
// P0 -> P1 change produces: a single-state program captures the same probes at
// either scope, and a multi-state program gains the intermediate state probes.
func TestCapturePlanChangesOnlyWhereTheScopedStatesChange(t *testing.T) {
	document := iocontracts.ASTDocument{
		Operations: []iocontracts.ASTOperationRow{{OperationID: "op:000001", IsStateProducing: true}},
		Workplanes: []iocontracts.ASTWorkplaneRow{{CadQueryWorkplaneID: "wp:000001"}},
		Selectors:  []iocontracts.ASTSelectorRow{{}},
	}
	p0 := capturePlan(document, iocontracts.ScopeP0)
	p1 := capturePlan(document, iocontracts.ScopeP1)
	if p0 != p1 {
		t.Fatalf("a single-state plan changed with the scope: %+v and %+v", p0, p1)
	}

	document.Operations = append(document.Operations,
		iocontracts.ASTOperationRow{OperationID: "op:000002", IsStateProducing: true},
		iocontracts.ASTOperationRow{OperationID: "op:000003", IsStateProducing: true},
	)
	document.Profiles = []iocontracts.ASTProfileRow{{CadQueryProfileID: "profile:000001"}}
	p0 = capturePlan(document, iocontracts.ScopeP0)
	p1 = capturePlan(document, iocontracts.ScopeP1)
	if p0.CapturedStates != 3 || p0.ProbedStates != 1 {
		t.Fatalf("P0 plan = %+v, want 3 captured and 1 probed state", p0)
	}
	if p1.CapturedStates != 3 || p1.ProbedStates != 3 {
		t.Fatalf("P1 plan = %+v, want 3 captured and 3 probed states", p1)
	}
	if p0.CadQuerySelector != true || p0.CadQueryWorkplane != true || p0.CadQueryProfile != true {
		t.Fatalf("plan does not name the AST capture families: %+v", p0)
	}
}
