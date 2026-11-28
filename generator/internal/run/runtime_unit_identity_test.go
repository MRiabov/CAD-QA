package run

import (
	"bytes"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func identityFixtureEnvironment() *environment {
	return &environment{
		logger: newLogger(LogLevelError, &bytes.Buffer{}),
		manifest: iocontracts.RunManifest{
			ImplementationScope: "p0",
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
	value, err := fixture.runtimeUnitIdentity("program", "ast-result")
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
	fixture := identityFixtureEnvironment()
	base := runtimeUnitIdentityOf(t, fixture)

	fixture.manifest.ComponentVersions.Selection = "3"
	if got := runtimeUnitIdentityOf(t, fixture); got != base {
		t.Fatal("the selection version changed the 02b unit identity")
	}

	cases := []struct {
		name   string
		change func(*environment)
	}{
		{"program", func(e *environment) {
			if _, err := e.runtimeUnitIdentity("other-program", "ast-result"); err != nil {
				t.Fatalf("program: %v", err)
			}
		}},
		{"runtime extractor", func(e *environment) { e.manifest.ComponentVersions.RuntimeExtractor = "6" }},
		{"ast extractor", func(e *environment) { e.manifest.ComponentVersions.ASTExtractor = "4" }},
		{"cadquery version", func(e *environment) { e.manifest.ComponentVersions.CadQuery = "2.9.0" }},
		{"python version", func(e *environment) { e.manifest.ComponentVersions.Python = "3.13.0" }},
		{"memory limit", func(e *environment) { e.manifest.ExecutionEnvironment.MemoryLimitBytes = 1 << 30 }},
		{"worker request limit", func(e *environment) { e.manifest.ExecutionEnvironment.WorkerRequestLimit = 32 }},
		{"scope record", func(e *environment) {
			e.manifest.PolicyFiles.ScopeConstants.SHA256 = iocontracts.Sha256("b" + strings.Repeat("0", 63))
		}},
	}
	for _, testCase := range cases {
		fresh := identityFixtureEnvironment()
		before := runtimeUnitIdentityOf(t, fresh)
		testCase.change(fresh)
		if testCase.name == "program" {
			other, err := fresh.runtimeUnitIdentity("other-program", "ast-result")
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

	astResult := func(fixture *environment) iocontracts.Sha256 {
		value, err := fixture.runtimeUnitIdentity("program", "other-ast-result")
		if err != nil {
			t.Fatalf("other AST result: %v", err)
		}
		return value
	}
	if astResult(identityFixtureEnvironment()) == base {
		t.Fatal("the AST extraction result hash did not change the unit identity")
	}
}
