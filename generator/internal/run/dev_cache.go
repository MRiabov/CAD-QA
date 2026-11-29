package run

import (
	"path/filepath"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// CacheMode selects which cache identity a run uses. The empty value is exact,
// so a caller that has not opted into the dev cache keeps the exact behavior.
type CacheMode string

const (
	// CacheModeExact uses the exact unit identity and never reads a dev entry.
	CacheModeExact CacheMode = "exact"
	// CacheModeDev uses the dev key and falls back to the exact and legacy
	// identities before it executes a unit.
	CacheModeDev CacheMode = "dev"
)

const (
	runtimeDevKeySchemaVersion        = "cadqa-02b-dev-v1"
	runtimeDevProvenanceSchemaVersion = "cadqa-02b-dev-provenance-v1"
)

// runtimeDevKeyDocument is the 02b dev key: the program content, its AST
// result, and the structural schema versions. It does not name the extractor
// versions, the scope-constants values, the execution limits, the execution
// environment, or implementation_scope; a declared invalidation rule decides
// which units those atoms force to recompute.
type runtimeDevKeyDocument struct {
	SchemaVersion             string `json:"schema_version"`
	ProgramSHA256             string `json:"program_sha256"`
	ASTExtractionResultSHA256 string `json:"ast_extraction_result_sha256"`
	RuntimeSchema             string `json:"runtime_schema"`
	Canonicalization          string `json:"canonicalization"`
}

// runtimeDevKey hashes the 02b dev key for one program.
func (e *environment) runtimeDevKey(programSHA256, astExtractionResultSHA256 string) (iocontracts.Sha256, error) {
	return runtimeDevKeyFor(
		programSHA256,
		astExtractionResultSHA256,
		iocontracts.RuntimeSchemaVersion,
		e.manifest.ComponentVersions.Canonicalization,
	)
}

// runtimeDevKeyFor is the pure composition, so a test can exercise a structural
// version change.
func runtimeDevKeyFor(programSHA256, astExtractionResultSHA256, runtimeSchema, canonicalization string) (iocontracts.Sha256, error) {
	return shared.SHA256Canonical(runtimeDevKeyDocument{
		SchemaVersion:             runtimeDevKeySchemaVersion,
		ProgramSHA256:             programSHA256,
		ASTExtractionResultSHA256: astExtractionResultSHA256,
		RuntimeSchema:             runtimeSchema,
		Canonicalization:          canonicalization,
	})
}

// legacyRuntimeUnitIdentityDocument is the pre-O3b 02b unit identity. It is the
// bounded bridge that lets a dev run reuse an entry written before the exact
// identity was narrowed; it is not part of the current identity.
type legacyRuntimeUnitIdentityDocument struct {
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

// legacyRuntimeUnitIdentity composes the pre-O3b 02b cache key. A dev lookup
// tries it after the current exact key, so the O3b cache is reused without a
// cold pass.
func (e *environment) legacyRuntimeUnitIdentity(programSHA256, astExtractionResultSHA256 string) (iocontracts.Sha256, error) {
	environmentHash, err := shared.SHA256Canonical(e.manifest.ExecutionEnvironment)
	if err != nil {
		return "", err
	}
	versions := e.manifest.ComponentVersions
	return shared.SHA256Canonical(legacyRuntimeUnitIdentityDocument{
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

// runtimeDevProvenance is the control document beside a dev entry. It records
// the atoms the entry was produced under, so a later declared rule can decide
// whether the entry still applies.
type runtimeDevProvenance struct {
	SchemaVersion             string                           `json:"schema_version"`
	RunID                     string                           `json:"run_id"`
	ProgramSHA256             string                           `json:"program_sha256"`
	ASTExtractionResultSHA256 string                           `json:"ast_extraction_result_sha256"`
	RuntimeStatus             iocontracts.RuntimeStatus        `json:"runtime_status"`
	ComponentVersions         iocontracts.ComponentVersions    `json:"component_versions"`
	ExecutionEnvironment      iocontracts.ExecutionEnvironment `json:"execution_environment"`
	ImplementationScope       iocontracts.ImplementationScope  `json:"implementation_scope"`
	ScopeConstants            runtimeScopeConstants            `json:"scope_constants"`
	CapturePlan               runtimeCapturePlan               `json:"capture_plan"`
	Selection                 runtimeSelection                 `json:"selection"`
	PromotedFrom              string                           `json:"promoted_from,omitempty"`
	FromExactKey              string                           `json:"from_exact_key,omitempty"`
}

// runtimeDevLookup is the result of a dev cache lookup.
type runtimeDevLookup struct {
	Hit          bool
	From         string
	FromExactKey iocontracts.Sha256
}

// restoreRuntimeDev restores one unit through the dev cache. The lookup order
// is the dev key, the current exact key, and the pre-O3b legacy exact key. A
// hit at the exact or legacy step is promoted into the dev namespace; a
// promotion failure is a warning and does not fail the run.
func (e *environment) restoreRuntimeDev(
	programSHA256, astExtractionResultSHA256 string,
	devKey, exactKey iocontracts.Sha256,
	target string,
) (runtimeDevLookup, error) {
	pipelineStage := iocontracts.Stem02bExecuteCadQuery
	if hit, err := e.cache.RestoreDevDirectory(pipelineStage, devKey, target); err != nil {
		return runtimeDevLookup{}, err
	} else if hit {
		return runtimeDevLookup{Hit: true, From: "dev"}, nil
	}
	if hit, err := e.cache.RestoreDirectory(pipelineStage, exactKey, target); err != nil {
		return runtimeDevLookup{}, err
	} else if hit {
		e.promoteRuntimeDev(programSHA256, astExtractionResultSHA256, devKey, exactKey, "exact")
		return runtimeDevLookup{Hit: true, From: "exact", FromExactKey: exactKey}, nil
	}
	legacyKey, err := e.legacyRuntimeUnitIdentity(programSHA256, astExtractionResultSHA256)
	if err != nil {
		return runtimeDevLookup{}, err
	}
	if legacyKey != exactKey {
		if hit, err := e.cache.RestoreDirectory(pipelineStage, legacyKey, target); err != nil {
			return runtimeDevLookup{}, err
		} else if hit {
			e.promoteRuntimeDev(programSHA256, astExtractionResultSHA256, devKey, legacyKey, "legacy")
			return runtimeDevLookup{Hit: true, From: "legacy", FromExactKey: legacyKey}, nil
		}
	}
	return runtimeDevLookup{}, nil
}

// promoteRuntimeDev links a restored exact or legacy entry into the dev
// namespace. The exact entry is not rewritten. A failure is logged and leaves
// the restored run part in place.
func (e *environment) promoteRuntimeDev(
	programSHA256, astExtractionResultSHA256 string,
	devKey, fromKey iocontracts.Sha256,
	promotedFrom string,
) {
	pipelineStage := iocontracts.Stem02bExecuteCadQuery
	cachedEntry := e.cache.EntryDirectory(pipelineStage, fromKey)
	if err := e.cache.StoreDevDirectory(pipelineStage, devKey, cachedEntry, false); err != nil {
		e.logger.Warn("dev cache promote failed", "unit", programSHA256, "from", promotedFrom, "error", err)
		return
	}
	e.logger.Debug("dev cache promoted", "unit", programSHA256, "from", promotedFrom)
}

// writeRuntimeDevProvenance writes the provenance document for a dev entry. A
// write failure is a warning: the entry is still a valid cache entry.
func (e *environment) writeRuntimeDevProvenance(
	devKey iocontracts.Sha256,
	programSHA256, astExtractionResultSHA256 string,
	status iocontracts.RuntimeStatus,
	scope cadqueryScopeConstants,
	plan runtimeCapturePlan,
	selection runtimeSelection,
	promotedFrom string,
	fromKey iocontracts.Sha256,
) {
	if e.cache.Disabled || e.cache.Root == "" {
		return
	}
	provenance := runtimeDevProvenance{
		SchemaVersion:             runtimeDevProvenanceSchemaVersion,
		RunID:                     e.manifest.RunID,
		ProgramSHA256:             programSHA256,
		ASTExtractionResultSHA256: astExtractionResultSHA256,
		RuntimeStatus:             status,
		ComponentVersions:         e.manifest.ComponentVersions,
		ExecutionEnvironment:      e.manifest.ExecutionEnvironment,
		ImplementationScope:       e.manifest.ImplementationScope,
		ScopeConstants: runtimeScopeConstants{
			MaxAnchorClassSize:       scope.maxAnchorClassSize,
			ProbeGridMM:              scope.probeGridMM,
			ProbeSamplingToleranceMM: scope.probeSamplingToleranceMM,
			ProbeOffsetLimitMM:       scope.probeOffsetLimitMM,
			ProbeAttemptLimit:        scope.probeAttemptLimit,
		},
		CapturePlan:  plan,
		Selection:    selection,
		PromotedFrom: promotedFrom,
		FromExactKey: string(fromKey),
	}
	if err := shared.WriteJSONAtomic(e.cache.DevProvenancePath(iocontracts.Stem02bExecuteCadQuery, devKey), provenance); err != nil {
		e.logger.Warn("dev cache provenance write failed", "unit", programSHA256, "error", err)
	}
}

// restoreRuntimeDevFailure restores the rejection row of a dev tombstone. A
// missing row is a warning, matching the older-cache behavior: the tombstone
// still reports the failure.
func (e *environment) restoreRuntimeDevFailure(
	program iocontracts.NormalizedProgram,
	devKey iocontracts.Sha256,
	lookup runtimeDevLookup,
) error {
	pipelineStage := iocontracts.Stem02bExecuteCadQuery
	target := shared.PipelineStageFailuresDirectory(e.runDir, pipelineStage)
	targetPath := filepath.Join(target, program.ProgramSHA256+".parquet")
	if lookup.From == "dev" {
		hit, err := e.cache.RestoreDevFailure(pipelineStage, devKey, targetPath)
		if err != nil {
			return err
		}
		if !hit {
			e.logger.Warn("dev cache failure has no rejection row", "unit", program.ProgramSHA256)
		}
		return nil
	}
	hit, err := e.cache.RestoreFile(pipelineStage, runtimeFailureCacheIdentity(lookup.FromExactKey), targetPath)
	if err != nil {
		return err
	}
	if !hit {
		e.logger.Warn("promoted cache failure has no rejection row", "unit", program.ProgramSHA256)
		return nil
	}
	if err := e.cache.StoreDevFailure(pipelineStage, devKey, targetPath); err != nil {
		e.logger.Warn("dev cache failure store failed", "unit", program.ProgramSHA256, "error", err)
	}
	return nil
}
