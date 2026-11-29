package run

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func writeInvalidation(t *testing.T, directory, name, body string) {
	t.Helper()
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatalf("create invalidations directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(directory, name), []byte(body), 0o644); err != nil {
		t.Fatalf("write invalidation %s: %v", name, err)
	}
}

func TestLoadInvalidationsReadsAKnownRule(t *testing.T) {
	directory := t.TempDir()
	writeInvalidation(t, directory, "probe.yaml", `
schema_version: 1
id: probe-curved-faces
pipeline_stage: 02b-execute-cadquery
change:
  atom: runtime_extractor
  from: "5"
  to: "6"
when:
  ast_methods_any: [cutBlind]
reason: the probe classifier changed
`)
	rules, err := loadInvalidations(directory)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(rules) != 1 {
		t.Fatalf("rules = %d, want 1", len(rules))
	}
	rule := rules[0]
	if rule.ID != "probe-curved-faces" || rule.PipelineStage != iocontracts.Stem02bExecuteCadQuery {
		t.Fatalf("rule = %+v", rule)
	}
	if rule.Change.Atom != "runtime_extractor" || rule.Change.From != "5" || rule.Change.To != "6" {
		t.Fatalf("change = %+v", rule.Change)
	}
}

func TestLoadInvalidationsRejectsMalformedRules(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"unknown field", `
schema_version: 1
id: x
pipeline_stage: 02b-execute-cadquery
change: {atom: runtime_extractor, from: "5", to: "6"}
when: {all: true}
reason: x
unknown: true
`},
		{"unknown atom", `
schema_version: 1
id: x
pipeline_stage: 02b-execute-cadquery
change: {atom: not_an_atom, from: "5", to: "6"}
when: {all: true}
reason: x
`},
		{"empty when", `
schema_version: 1
id: x
pipeline_stage: 02b-execute-cadquery
change: {atom: runtime_extractor, from: "5", to: "6"}
when: {}
reason: x
`},
		{"all with criteria", `
schema_version: 1
id: x
pipeline_stage: 02b-execute-cadquery
change: {atom: runtime_extractor, from: "5", to: "6"}
when: {all: true, ast_methods_any: [cutBlind]}
reason: x
`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			directory := t.TempDir()
			writeInvalidation(t, directory, "rule.yaml", testCase.body)
			if _, err := loadInvalidations(directory); err == nil {
				t.Fatal("malformed rule was accepted")
			}
		})
	}
}

func TestLoadInvalidationsMissingDirectoryIsNoRules(t *testing.T) {
	rules, err := loadInvalidations(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("missing directory: %v", err)
	}
	if len(rules) != 0 {
		t.Fatalf("rules = %d, want 0", len(rules))
	}
}

func TestInvalidationRuleMatchesAtomAndCriteria(t *testing.T) {
	environment := identityFixtureEnvironment(t)
	environment.manifest.ComponentVersions.RuntimeExtractor = "6"
	rule := invalidationRule{
		SchemaVersion: 1,
		ID:            "rule",
		PipelineStage: iocontracts.Stem02bExecuteCadQuery,
		Change:        invalidationChange{Atom: "runtime_extractor", From: "5", To: "6"},
		When: invalidationWhen{
			ASTMethodsAny: []string{"cutBlind"},
			AnyState:      &invalidationState{FaceCountGTE: int64Pointer(8)},
		},
		Reason: "test",
	}
	provenance := runtimeDevProvenance{
		ComponentVersions: iocontracts.ComponentVersions{RuntimeExtractor: "5"},
		ScopeConstants: runtimeScopeConstants{
			MaxAnchorClassSize:       8,
			ProbeGridMM:              0.1,
			ProbeSamplingToleranceMM: 0.1,
			ProbeOffsetLimitMM:       1,
			ProbeAttemptLimit:        32,
		},
	}
	record := invalidationProfile{
		ProgramSHA256: "program",
		Selection: runtimeSelection{
			Methods:    []string{"cutBlind", "circle"},
			StateCount: 2,
		},
		States: []iocontracts.RuntimeStateRow{{FaceCount: 10, IsValid: true}},
		Status: iocontracts.RuntimeStatusSuccess,
	}
	if !rule.matches(environment, provenance, record) {
		t.Fatal("matching rule did not match")
	}
	wrongAtom := rule
	wrongAtom.Change.From = "4"
	if wrongAtom.matches(environment, provenance, record) {
		t.Fatal("rule matched the wrong old atom")
	}
	wrongCriteria := rule
	wrongCriteria.When.ASTMethodsAny = []string{"box"}
	if wrongCriteria.matches(environment, provenance, record) {
		t.Fatal("rule matched a program without the method")
	}
	smallState := rule
	smallState.When.AnyState = &invalidationState{FaceCountGTE: int64Pointer(11)}
	if smallState.matches(environment, provenance, record) {
		t.Fatal("rule matched a state below the threshold")
	}
}

func TestDevRecomputeDecisionReadsTheProvenanceAndStates(t *testing.T) {
	environment := devCacheFixture(t)
	environment.manifest.ComponentVersions.RuntimeExtractor = "5"
	devKey := iocontracts.Sha256("dev-key")
	partDir := t.TempDir()
	writeDevCacheTestPart(t, partDir, iocontracts.RuntimeStatusSuccess)
	if err := shared.WriteParquetPart(filepath.Join(partDir, "runtime_states.parquet"), []iocontracts.RuntimeStateRow{{
		ProgramID:     "cadqaprog:test",
		ProgramSHA256: "program",
		StateID:       "state:1",
		FaceCount:     10,
		EdgeCount:     20,
		VertexCount:   12,
		IsValid:       true,
	}}, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem02bExecuteCadQuery,
		UnitKey:                "unit",
		ArtifactIdentitySHA256: "identity",
		SchemaVersion:          "cadqa-runtime-v3",
		GeneratorVersion:       "test",
		Complete:               true,
	}); err != nil {
		t.Fatalf("write states: %v", err)
	}
	if err := environment.cache.StoreDevDirectory(iocontracts.Stem02bExecuteCadQuery, devKey, partDir, true); err != nil {
		t.Fatalf("store dev entry: %v", err)
	}
	environment.writeRuntimeDevProvenance(devKey, "program", "ast-result", iocontracts.RuntimeStatusSuccess, mustScope(t, environment), runtimeCapturePlan{CapturedStates: 1, ProbedStates: 1}, runtimeSelection{Methods: []string{"cutBlind"}, StateCount: 1}, "", "")
	environment.manifest.ComponentVersions.RuntimeExtractor = "6"
	environment.invalidationRules = []invalidationRule{{
		SchemaVersion: 1,
		ID:            "probe",
		PipelineStage: iocontracts.Stem02bExecuteCadQuery,
		Change:        invalidationChange{Atom: "runtime_extractor", From: "5", To: "6"},
		When:          invalidationWhen{ASTMethodsAny: []string{"cutBlind"}},
		Reason:        "test",
	}}
	recompute, ruleID, atom, undeclared, err := environment.devRecomputeDecision("program", runtimeSelection{Methods: []string{"cutBlind"}, StateCount: 1}, devKey)
	if err != nil {
		t.Fatalf("decision: %v", err)
	}
	if !recompute || ruleID != "probe" || atom != "runtime_extractor" {
		t.Fatalf("decision = %v %q %q, want a recompute by probe", recompute, ruleID, atom)
	}
	if len(undeclared) != 0 {
		t.Fatalf("undeclared = %v, want none when a rule matches", undeclared)
	}
}

func TestDevRecomputeDecisionReportsUndeclaredChange(t *testing.T) {
	environment := devCacheFixture(t)
	environment.manifest.ComponentVersions.RuntimeExtractor = "5"
	devKey := iocontracts.Sha256("dev-key")
	partDir := t.TempDir()
	writeDevCacheTestPart(t, partDir, iocontracts.RuntimeStatusSuccess)
	if err := environment.cache.StoreDevDirectory(iocontracts.Stem02bExecuteCadQuery, devKey, partDir, true); err != nil {
		t.Fatalf("store dev entry: %v", err)
	}
	environment.writeRuntimeDevProvenance(devKey, "program", "ast-result", iocontracts.RuntimeStatusSuccess, mustScope(t, environment), runtimeCapturePlan{CapturedStates: 1, ProbedStates: 1}, runtimeSelection{Methods: []string{"box"}, StateCount: 1}, "", "")
	environment.manifest.ComponentVersions.RuntimeExtractor = "6"
	environment.invalidationRules = nil
	recompute, _, _, undeclared, err := environment.devRecomputeDecision("program", runtimeSelection{Methods: []string{"box"}, StateCount: 1}, devKey)
	if err != nil {
		t.Fatalf("decision: %v", err)
	}
	if recompute {
		t.Fatal("an undeclared change recomputed")
	}
	found := false
	for _, atom := range undeclared {
		if atom == "runtime_extractor" {
			found = true
		}
	}
	if !found {
		t.Fatalf("undeclared = %v, want runtime_extractor", undeclared)
	}
}

func mustScope(t *testing.T, environment *environment) cadqueryScopeConstants {
	t.Helper()
	scope, err := environment.cadqueryScopeConstants()
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	return scope
}

func int64Pointer(value int64) *int64 { return &value }
