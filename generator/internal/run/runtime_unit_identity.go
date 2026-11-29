package run

import (
	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// runtimeUnitIdentityDocument is the 02b execute CadQuery unit identity: the
// cache key in runtime.md#cadquery-program-runtime-extraction-result-identity,
// with the scope record that run-contract.md#6-pipeline-stage-identity adds.
// It names the program, its AST result, the versions and limits that shape the
// capture, and nothing about where the unit runs. Keying the unit on its owning
// pipeline stage's identity instead made an unrelated version bump rewrite the
// key for every program, so a restored capture was never reused.
//
// The scope record and the implementation scope enter as a digest of the five
// constants 02b reads and the capture plan their program selects, not as the
// whole policy-file hash and the global scope: a max_state_entities or
// construction-constant bump cannot change a CadQuery capture, and a P0 -> P1
// scope change only re-executes the programs whose capture plan changed
// (scope-constants.md#1-what-this-record-is).
type runtimeUnitIdentityDocument struct {
	ProgramSHA256             string `json:"program_sha256"`
	ASTExtractionResultSHA256 string `json:"ast_extraction_result_sha256"`
	ASTExtractor              string `json:"ast_extractor"`
	ASTSchema                 string `json:"ast_schema"`
	RuntimeExtractor          string `json:"runtime_extractor"`
	RuntimeSchema             string `json:"runtime_schema"`
	Canonicalization          string `json:"canonicalization"`
	Python                    string `json:"python"`
	CadQuery                  string `json:"cadquery"`
	OCP                       string `json:"ocp"`
	TimeoutSeconds            int64  `json:"timeout_seconds"`
	MemoryLimitBytes          int64  `json:"memory_limit_bytes"`
	ExecutionEnvironment      string `json:"execution_environment"`
	ScopeConstantsDigest      string `json:"scope_constants_digest"`
	CapturePlanDigest         string `json:"capture_plan_digest"`
}

// runtimeScopeConstants are the five scope-record constants 02b reads. The unit
// identity names their digest, not the file hash: max_state_entities and the
// construction limits are read by other pipeline stages and cannot change a
// CadQuery capture.
type runtimeScopeConstants struct {
	MaxAnchorClassSize       int     `json:"max_anchor_class_size"`
	ProbeGridMM              float64 `json:"probe_grid_mm"`
	ProbeSamplingToleranceMM float64 `json:"probe_sampling_tolerance_mm"`
	ProbeOffsetLimitMM       float64 `json:"probe_offset_limit_mm"`
	ProbeAttemptLimit        int     `json:"probe_attempt_limit"`
}

// runtimeScopeDigest hashes the five constants 02b reads. A changed value
// changes the digest; a changed max_state_entities or construction limit does
// not.
func runtimeScopeDigest(scope cadqueryScopeConstants) (iocontracts.Sha256, error) {
	return shared.SHA256Canonical(runtimeScopeConstants{
		MaxAnchorClassSize:       scope.maxAnchorClassSize,
		ProbeGridMM:              scope.probeGridMM,
		ProbeSamplingToleranceMM: scope.probeSamplingToleranceMM,
		ProbeOffsetLimitMM:       scope.probeOffsetLimitMM,
		ProbeAttemptLimit:        scope.probeAttemptLimit,
	})
}

// runtimeCapturePlan is the part of the capture the program's AST and the
// implementation scope select. Replacing the global implementation scope with
// this plan lets a P0 -> P1 change reuse every program whose captured state set
// is unchanged: P0 probes the final state only, while P1 and P2 probe every
// state, so only a program with more than one solid state sees a new plan.
type runtimeCapturePlan struct {
	CapturedStates    int  `json:"captured_states"`
	ProbedStates      int  `json:"probed_states"`
	CadQuerySelector  bool `json:"cadquery_selector"`
	CadQueryWorkplane bool `json:"cadquery_workplane"`
	CadQueryProfile   bool `json:"cadquery_profile"`
}

// runtimeCapturePlanDigest hashes the capture plan the program's AST and the
// run's scope select.
func runtimeCapturePlanDigest(plan runtimeCapturePlan) (iocontracts.Sha256, error) {
	return shared.SHA256Canonical(plan)
}

// capturePlan reads the capture families an AST document declares and the
// states the scope makes bindable. The state count is the solid state producing
// operations, which is what a successful execution captures; a P0 scope probes
// the final state only, and P1 and P2 probe every state.
func capturePlan(document iocontracts.ASTDocument, scope iocontracts.ImplementationScope) runtimeCapturePlan {
	capturedStates := 0
	for _, operation := range document.Operations {
		if operation.IsStateProducing {
			capturedStates++
		}
	}
	probedStates := capturedStates
	if scope == iocontracts.ScopeP0 && capturedStates > 0 {
		probedStates = 1
	}
	return runtimeCapturePlan{
		CapturedStates:    capturedStates,
		ProbedStates:      probedStates,
		CadQuerySelector:  len(document.Selectors) > 0,
		CadQueryWorkplane: len(document.Workplanes) > 0,
		CadQueryProfile:   len(document.Profiles) > 0,
	}
}

// runtimeUnitIdentity is the unit identity of one 02b execute CadQuery unit. The
// worker records it as the program's cache key, and it is the directory-cache
// key, so the recorded key and the lookup key are the same value.
func (e *environment) runtimeUnitIdentity(programSHA256, astExtractionResultSHA256 string, plan runtimeCapturePlan) (iocontracts.Sha256, error) {
	environmentHash, err := shared.SHA256Canonical(e.manifest.ExecutionEnvironment)
	if err != nil {
		return "", err
	}
	scope, err := e.cadqueryScopeConstants()
	if err != nil {
		return "", err
	}
	scopeDigest, err := runtimeScopeDigest(scope)
	if err != nil {
		return "", err
	}
	planDigest, err := runtimeCapturePlanDigest(plan)
	if err != nil {
		return "", err
	}
	versions := e.manifest.ComponentVersions
	return shared.SHA256Canonical(runtimeUnitIdentityDocument{
		ProgramSHA256:             programSHA256,
		ASTExtractionResultSHA256: astExtractionResultSHA256,
		ASTExtractor:              versions.ASTExtractor,
		ASTSchema:                 iocontracts.ASTSchemaVersion,
		RuntimeExtractor:          versions.RuntimeExtractor,
		RuntimeSchema:             iocontracts.RuntimeSchemaVersion,
		Canonicalization:          versions.Canonicalization,
		Python:                    versions.Python,
		CadQuery:                  versions.CadQuery,
		OCP:                       versions.OCP,
		TimeoutSeconds:            int64(e.manifest.ExecutionEnvironment.TimeoutSeconds),
		MemoryLimitBytes:          e.manifest.ExecutionEnvironment.MemoryLimitBytes,
		ExecutionEnvironment:      string(environmentHash),
		ScopeConstantsDigest:      string(scopeDigest),
		CapturePlanDigest:         string(planDigest),
	})
}
