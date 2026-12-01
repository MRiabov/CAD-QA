// Package iocontracts holds the typed declarations that cross a pipeline stage
// boundary. A pipeline stage package may import this package; it never imports
// another pipeline stage package to obtain a declaration.
//
// The declarations mirror docs/dataset/implementation/pipeline/streamlined/models/.
// A field name here is the name the generator pipeline stage docs and the release contract
// use; renaming one is a schema change.
package iocontracts

// IsValid reports whether the generator pipeline stage is one of the failure-record stages.
func (s PipelineStage) IsValid() bool {
	switch s {
	case PipelineStage01dNormalizePrograms,
		PipelineStage02aExtractCadqueryAst,
		PipelineStage02bExecuteCadquery,
		PipelineStage02cBuildCadGraph,
		PipelineStage03bConstructTaskDefinitions,
		PipelineStage05ValidateAndExportRelease:
		return true
	default:
		return false
	}
}

// IsValid reports whether the disposition is one of the closed set.
func (d FailureDisposition) IsValid() bool {
	switch d {
	case FailureDispositionByDesign,
		FailureDispositionCorpusDefect,
		FailureDispositionExtractorGap:
		return true
	default:
		return false
	}
}

// Sha256 is a 64-character lowercase hexadecimal digest.
type Sha256 string

// PipelineStage is a pipeline stage name in the snake case the failure record
// and review ledgers use. It is distinct from PipelineStageStem, which is the dash-form
// run-directory and completion-marker spelling.
type PipelineStage string

const (
	PipelineStage01dNormalizePrograms        PipelineStage = "01d_normalize_programs"
	PipelineStage02aExtractCadqueryAst       PipelineStage = "02a_extract_cadquery_ast"
	PipelineStage02bExecuteCadquery          PipelineStage = "02b_execute_cadquery"
	PipelineStage02cBuildCadGraph            PipelineStage = "02c_build_cad_graph"
	PipelineStage03bConstructTaskDefinitions PipelineStage = "03b_construct_task_definitions"
	PipelineStage05ValidateAndExportRelease  PipelineStage = "05_validate_and_export_release"
)

// FailureDisposition is the closed set that says why a rejection is legitimate.
type FailureDisposition string

const (
	FailureDispositionByDesign     FailureDisposition = "by_design"
	FailureDispositionCorpusDefect FailureDisposition = "corpus_defect"
	FailureDispositionExtractorGap FailureDisposition = "extractor_gap"
)

// ImplementationScope is the declared release scope. P0, P1, and P2 are
// implementation order, never task labels.
type ImplementationScope string

const (
	ScopeP0 ImplementationScope = "p0"
	ScopeP1 ImplementationScope = "p1"
	ScopeP2 ImplementationScope = "p2"
)

// PipelineStageStem is a pipeline stage directory and contract stem, such as
// "02b-execute-cadquery". The run directory, the completion marker, and the CLI
// use this spelling.
type PipelineStageStem string

const (
	Stem01aReadCADEvolveMetadata        PipelineStageStem = "01a-read-cadevolve-metadata"
	Stem01bSelectProgramPool            PipelineStageStem = "01b-select-program-pool"
	Stem01cFetchProgramPool             PipelineStageStem = "01c-fetch-program-pool"
	Stem01dNormalizePrograms            PipelineStageStem = "01d-normalize-programs"
	Stem01eWriteExternalDatasetManifest PipelineStageStem = "01e-write-external-dataset-manifest"
	Stem02aExtractCadQueryAST           PipelineStageStem = "02a-extract-cadquery-ast"
	Stem02bExecuteCadQuery              PipelineStageStem = "02b-execute-cadquery"
	Stem02cBuildCADGraph                PipelineStageStem = "02c-build-cad-graph"
	Stem03aAllocateTaskQuotas           PipelineStageStem = "03a-allocate-task-quotas"
	Stem03bConstructTaskDefinitions     PipelineStageStem = "03b-construct-task-definitions"
	Stem03cResolveDeficits              PipelineStageStem = "03c-resolve-deficits"
	Stem03dSelectReleaseTasks           PipelineStageStem = "03d-select-release-tasks"
	Stem04RenderPromptAndChoices        PipelineStageStem = "04-render-prompt-and-choices"
	Stem05ValidateAndExportRelease      PipelineStageStem = "05-validate-and-export-release"
)

// SelectableStages is the linear pass. 03c is a controller inside 03 and is not
// selected by --from or --to.
var SelectableStages = []PipelineStageStem{
	Stem01aReadCADEvolveMetadata,
	Stem01bSelectProgramPool,
	Stem01cFetchProgramPool,
	Stem01dNormalizePrograms,
	Stem01eWriteExternalDatasetManifest,
	Stem02aExtractCadQueryAST,
	Stem02bExecuteCadQuery,
	Stem02cBuildCADGraph,
	Stem03aAllocateTaskQuotas,
	Stem03bConstructTaskDefinitions,
	Stem03dSelectReleaseTasks,
	Stem04RenderPromptAndChoices,
	Stem05ValidateAndExportRelease,
}

// AllStages adds 03c, which --force may name.
var AllStages = []PipelineStageStem{
	Stem01aReadCADEvolveMetadata,
	Stem01bSelectProgramPool,
	Stem01cFetchProgramPool,
	Stem01dNormalizePrograms,
	Stem01eWriteExternalDatasetManifest,
	Stem02aExtractCadQueryAST,
	Stem02bExecuteCadQuery,
	Stem02cBuildCADGraph,
	Stem03aAllocateTaskQuotas,
	Stem03bConstructTaskDefinitions,
	Stem03cResolveDeficits,
	Stem03dSelectReleaseTasks,
	Stem04RenderPromptAndChoices,
	Stem05ValidateAndExportRelease,
}

// ShardedStages are the generator pipeline stages whose pass is one journal shard.
var ShardedStages = map[PipelineStageStem]bool{
	Stem01dNormalizePrograms:        true,
	Stem02aExtractCadQueryAST:       true,
	Stem02bExecuteCadQuery:          true,
	Stem02cBuildCADGraph:            true,
	Stem03bConstructTaskDefinitions: true,
	Stem04RenderPromptAndChoices:    true,
}

// ToleranceKind is a measurement tolerance form.
type ToleranceKind string

const (
	ToleranceExact    ToleranceKind = "exact"
	ToleranceAbsolute ToleranceKind = "absolute"
	ToleranceRelative ToleranceKind = "relative"
)

// MeasurementUnit is a unit name or stated frame. unitless covers counts and
// validity.
type MeasurementUnit string

const (
	UnitMillimetre       MeasurementUnit = "millimetre"
	UnitSquareMillimetre MeasurementUnit = "square_millimetre"
	UnitCubicMillimetre  MeasurementUnit = "cubic_millimetre"
	UnitDegree           MeasurementUnit = "degree"
	UnitRadian           MeasurementUnit = "radian"
	UnitUnitless         MeasurementUnit = "unitless"
)

// Tolerance is one measurement tolerance entry or an override.
type Tolerance struct {
	ValueKind ToleranceKind    `json:"kind" parquet:"kind"`
	Value     *float64         `json:"value" parquet:"value,optional"`
	Unit      *MeasurementUnit `json:"unit"  parquet:"unit,optional"`
}

// TolerancePolicy is the run-level policy for the six measurement units. It is
// resolved once per run and stored in RunManifest.
type TolerancePolicy struct {
	Millimetre       Tolerance `json:"millimetre"        parquet:"millimetre"`
	SquareMillimetre Tolerance `json:"square_millimetre" parquet:"square_millimetre"`
	CubicMillimetre  Tolerance `json:"cubic_millimetre"  parquet:"cubic_millimetre"`
	Degree           Tolerance `json:"degree"            parquet:"degree"`
	Radian           Tolerance `json:"radian"            parquet:"radian"`
	Unitless         Tolerance `json:"unitless"          parquet:"unitless"`
}

// ToleranceFor returns the policy entry for one unit.
func (p TolerancePolicy) ToleranceFor(unit MeasurementUnit) Tolerance {
	switch unit {
	case UnitMillimetre:
		return p.Millimetre
	case UnitSquareMillimetre:
		return p.SquareMillimetre
	case UnitCubicMillimetre:
		return p.CubicMillimetre
	case UnitDegree:
		return p.Degree
	case UnitRadian:
		return p.Radian
	default:
		return p.Unitless
	}
}
