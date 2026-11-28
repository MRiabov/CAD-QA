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
	ScopeConstantsSHA256      string `json:"scope_constants_sha256"`
	ImplementationScope       string `json:"implementation_scope"`
}

// runtimeUnitIdentity is the unit identity of one 02b execute CadQuery unit. The
// worker records it as the program's cache key, and it is the directory-cache
// key, so the recorded key and the lookup key are the same value.
func (e *environment) runtimeUnitIdentity(programSHA256, astExtractionResultSHA256 string) (iocontracts.Sha256, error) {
	environmentHash, err := shared.SHA256Canonical(e.manifest.ExecutionEnvironment)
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
		ScopeConstantsSHA256:      string(e.manifest.PolicyFiles.ScopeConstants.SHA256),
		ImplementationScope:       string(e.manifest.ImplementationScope),
	})
}

// astResultRow projects the AST columns a unit identity needs. ast_program also
// carries ast_json, which is large and never part of a cache key.
type astResultRow struct {
	ProgramSHA256             string                `parquet:"program_sha256"`
	ASTStatus                 iocontracts.ASTStatus `parquet:"ast_status"`
	ASTExtractionResultSHA256 *string               `parquet:"ast_extraction_result_sha256,optional"`
}
