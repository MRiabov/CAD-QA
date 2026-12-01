package run

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	construct_task_definitions "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03b-construct-task-definitions"
)

const definitionDevProvenanceSchemaVersion = "cadqa-03b-dev-provenance-v1"

// The one dev entry of a 03b unit: the accepted definitions and the rejection
// rows are Parquet parts, and the deficits are the control document 03c reads
// through the deficit ledger.
const (
	definitionDevDefinitionsPart    = "definitions.parquet"
	definitionDevFailuresPart       = "failures.parquet"
	definitionDevProvenanceDocument = "provenance.json"
	definitionDevDeficitsDocument   = "deficits.json"
	definitionDevCapabilityDocument = "capability.json"
)

// definitionTraits is the selection record a 03b declared rule is evaluated
// against: the constructible traits of the definitions the entry holds. A trait
// list is sorted and deduplicated, so a rule names a value, not a position.
type definitionTraits struct {
	TargetCategories []string `json:"target_categories"`
	AnswerMeanings   []string `json:"answer_meanings"`
	AnswerFormats    []string `json:"answer_formats"`
	ClueTypes        []string `json:"clue_types"`
	Measurements     []string `json:"measurements"`
	HasDeficit       bool     `json:"has_deficit"`
}

// definitionDevProvenance is the control document beside a 03b dev entry. It
// records the atoms the entry was produced under and the traits a declared rule
// selects on.
type definitionDevProvenance struct {
	SchemaVersion      string           `json:"schema_version"`
	RunID              string           `json:"run_id"`
	ProgramSHA256      string           `json:"program_sha256"`
	ConstructorVersion string           `json:"constructor_version"`
	ConstructionSeed   int64            `json:"construction_seed"`
	PlanVersion        int              `json:"plan_version"`
	Traits             definitionTraits `json:"traits"`
}

// atom returns the atom value the entry was produced under. The 03b dev key does
// not name the constructor code version or the construction seed, so they are
// the atoms a declared rule narrows.
func (provenance definitionDevProvenance) atom(name string) (string, bool) {
	switch name {
	case "constructor_version":
		return provenance.ConstructorVersion, true
	case "construction_seed":
		return strconv.FormatInt(provenance.ConstructionSeed, 10), true
	}
	return "", false
}

// definitionDevCache is the 03b dev cache over the shared cache. The run package
// owns the dev key's provenance, the declared rules, and the entry layout; the
// 03b pass owns the rows.
type definitionDevCache struct {
	environment *environment
	plan        iocontracts.TaskQuotaPlan
}

// definitionDevCache is the dev cache a 03b pass reads, or nil when the run is
// exact: an exact run never reads or writes a dev entry.
func (e *environment) definitionDevCache(plan iocontracts.TaskQuotaPlan) construct_task_definitions.DevCache {
	if e.options.CacheMode != CacheModeDev || e.cache.Disabled || e.cache.Root == "" {
		return nil
	}
	return definitionDevCache{environment: e, plan: plan}
}

// Reuse restores one program's dev unit unless a declared rule selects that unit
// for recompute. An entry with no provenance document is incomplete: the pass
// wrote the rows but not the atoms, so it cannot say what they apply to, and the
// unit is constructed again. A read or restore failure is a miss and a warning.
func (c definitionDevCache) Reuse(program construct_task_definitions.ProgramGraph, key iocontracts.Sha256) (construct_task_definitions.DevUnit, bool) {
	environment := c.environment
	pipelineStage := iocontracts.Stem03bConstructTaskDefinitions
	provenance, ok, err := environment.readDefinitionDevProvenance(key)
	if err != nil {
		environment.logger.Warn("dev cache provenance read failed", "pipeline_stage", pipelineStage, "unit", program.ProgramSHA256, "error", err)
		return construct_task_definitions.DevUnit{}, false
	}
	if !ok {
		return construct_task_definitions.DevUnit{}, false
	}
	record := invalidationProfile{ProgramSHA256: program.ProgramSHA256, Definitions: provenance.Traits}
	recompute, ruleID, atom := environment.devRecompute(pipelineStage, provenance, record)
	environment.logDevDecision(pipelineStage, program.ProgramSHA256, recompute, ruleID, atom, environment.undeclaredAtoms(pipelineStage, provenance))
	if recompute {
		return construct_task_definitions.DevUnit{}, false
	}
	return environment.restoreDefinitionDev(program, key)
}

// Store replaces one program's dev entry with the unit this pass constructed, so
// a rule-selected unit supersedes its older result under the same dev key. It
// runs on a shard worker goroutine; each unit owns its own entry directory, so
// two stores never share a path.
func (c definitionDevCache) Store(program construct_task_definitions.ProgramGraph, key iocontracts.Sha256, unit construct_task_definitions.DevUnit) {
	environment := c.environment
	pipelineStage := iocontracts.Stem03bConstructTaskDefinitions
	parent := shared.PipelineStageDirectory(environment.runDir, pipelineStage)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		environment.logger.Warn("dev cache store failed", "pipeline_stage", pipelineStage, "unit", program.ProgramSHA256, "error", err)
		return
	}
	staging, err := os.MkdirTemp(parent, ".dev-unit-*")
	if err != nil {
		environment.logger.Warn("dev cache store failed", "pipeline_stage", pipelineStage, "unit", program.ProgramSHA256, "error", err)
		return
	}
	defer func() { _ = os.RemoveAll(staging) }()
	if err := writeDefinitionDevParts(staging, program, key, unit, environment.manifest.GeneratorVersion); err != nil {
		environment.logger.Warn("dev cache store failed", "pipeline_stage", pipelineStage, "unit", program.ProgramSHA256, "error", err)
		return
	}
	if err := environment.cache.StoreDevDirectory(pipelineStage, key, staging, true); err != nil {
		environment.logger.Warn("dev cache store failed", "pipeline_stage", pipelineStage, "unit", program.ProgramSHA256, "error", err)
		return
	}
	environment.writeDefinitionDevProvenance(c.plan, program, key, unit)
	if err := environment.cache.WriteDevDocument(pipelineStage, key, definitionDevDeficitsDocument, unit.Stops); err != nil {
		environment.logger.Warn("dev cache deficits write failed", "pipeline_stage", pipelineStage, "unit", program.ProgramSHA256, "error", err)
	}
	if err := environment.cache.WriteDevDocument(pipelineStage, key, definitionDevCapabilityDocument, unit.Counts); err != nil {
		environment.logger.Warn("dev cache capability write failed", "pipeline_stage", pipelineStage, "unit", program.ProgramSHA256, "error", err)
	}
}

// writeDefinitionDevParts writes one unit's rows as the entry's Parquet parts. A
// graph that yields neither a definition nor a rejection row still writes an
// empty definitions part, so the entry is a valid part and its empty result is
// reusable.
func writeDefinitionDevParts(directory string, program construct_task_definitions.ProgramGraph, key iocontracts.Sha256, unit construct_task_definitions.DevUnit, generatorVersion string) error {
	metadata := shared.PartMetadata{
		PipelineStage:          iocontracts.Stem03bConstructTaskDefinitions,
		UnitKey:                program.ProgramSHA256,
		ArtifactIdentitySHA256: key,
		SchemaVersion:          construct_task_definitions.TaskDefinitionSchemaVersion,
		GeneratorVersion:       generatorVersion,
		Complete:               true,
	}
	if err := shared.WriteParquetPart(filepath.Join(directory, definitionDevDefinitionsPart), unit.Definitions, metadata); err != nil {
		return fmt.Errorf("write dev definitions: %w", err)
	}
	if len(unit.Failures) == 0 {
		return nil
	}
	if err := shared.WriteParquetPart(filepath.Join(directory, definitionDevFailuresPart), unit.Failures, metadata); err != nil {
		return fmt.Errorf("write dev failures: %w", err)
	}
	return nil
}

// restoreDefinitionDev reads one unit's dev entry. The rows are read from the
// entry instead of linked into the run, because 03b merges a unit's definitions
// into its shard parts rather than writing a part per program.
func (e *environment) restoreDefinitionDev(program construct_task_definitions.ProgramGraph, key iocontracts.Sha256) (construct_task_definitions.DevUnit, bool) {
	pipelineStage := iocontracts.Stem03bConstructTaskDefinitions
	if !e.cache.HasDevEntry(pipelineStage, key) {
		return construct_task_definitions.DevUnit{}, false
	}
	entry := e.cache.DevEntryPartDirectory(pipelineStage, key)
	if err := shared.ValidatePart(entry); err != nil {
		e.logger.Warn("dev cache entry is corrupt", "pipeline_stage", pipelineStage, "unit", program.ProgramSHA256, "error", err)
		e.removeDefinitionDev(key)
		return construct_task_definitions.DevUnit{}, false
	}
	definitions, err := shared.ReadParquet[iocontracts.TaskDefinition](filepath.Join(entry, definitionDevDefinitionsPart))
	if err != nil {
		e.logger.Warn("dev cache restore failed", "pipeline_stage", pipelineStage, "unit", program.ProgramSHA256, "error", err)
		e.removeDefinitionDev(key)
		return construct_task_definitions.DevUnit{}, false
	}
	failures, err := shared.ReadParquetIfExists[shared.FailureRecord](filepath.Join(entry, definitionDevFailuresPart))
	if err != nil {
		e.logger.Warn("dev cache restore failed", "pipeline_stage", pipelineStage, "unit", program.ProgramSHA256, "error", err)
		e.removeDefinitionDev(key)
		return construct_task_definitions.DevUnit{}, false
	}
	var deficits []construct_task_definitions.DevStop
	present, err := e.cache.ReadDevDocument(pipelineStage, key, definitionDevDeficitsDocument, &deficits)
	if err != nil {
		e.logger.Warn("dev cache restore failed", "pipeline_stage", pipelineStage, "unit", program.ProgramSHA256, "error", err)
		return construct_task_definitions.DevUnit{}, false
	}
	if !present {
		// The documents are written after the rows, so an entry without its
		// deficits is a store that did not finish. Constructing it again is
		// cheaper than a unit whose deficits silently vanish from the ledger.
		return construct_task_definitions.DevUnit{}, false
	}
	var counts []construct_task_definitions.DevCapabilityCount
	present, err = e.cache.ReadDevDocument(pipelineStage, key, definitionDevCapabilityDocument, &counts)
	if err != nil {
		e.logger.Warn("dev cache restore failed", "pipeline_stage", pipelineStage, "unit", program.ProgramSHA256, "error", err)
		return construct_task_definitions.DevUnit{}, false
	}
	if !present {
		// A unit without its measured cells cannot move the capability profiles
		// the way its construction did, so reusing it would schedule a different
		// next batch.
		return construct_task_definitions.DevUnit{}, false
	}
	return construct_task_definitions.DevUnit{Definitions: definitions, Failures: failures, Stops: deficits, Counts: counts}, true
}

func (e *environment) removeDefinitionDev(key iocontracts.Sha256) {
	if err := e.cache.RemoveDevEntry(iocontracts.Stem03bConstructTaskDefinitions, key); err != nil {
		e.logger.Warn("dev cache remove failed", "pipeline_stage", iocontracts.Stem03bConstructTaskDefinitions, "dev_key", key, "error", err)
	}
}

func (e *environment) readDefinitionDevProvenance(key iocontracts.Sha256) (definitionDevProvenance, bool, error) {
	var provenance definitionDevProvenance
	ok, err := e.cache.ReadDevDocument(iocontracts.Stem03bConstructTaskDefinitions, key, definitionDevProvenanceDocument, &provenance)
	if err != nil {
		return definitionDevProvenance{}, false, err
	}
	return provenance, ok, nil
}

// writeDefinitionDevProvenance writes the provenance document of one unit's dev
// entry. A write failure is a warning: the rows are already stored, and the entry
// is then incomplete, so the next pass constructs the unit again rather than reuse
// it with no recorded atoms.
func (e *environment) writeDefinitionDevProvenance(plan iocontracts.TaskQuotaPlan, program construct_task_definitions.ProgramGraph, key iocontracts.Sha256, unit construct_task_definitions.DevUnit) {
	provenance := definitionDevProvenance{
		SchemaVersion:      definitionDevProvenanceSchemaVersion,
		RunID:              e.manifest.RunID,
		ProgramSHA256:      program.ProgramSHA256,
		ConstructorVersion: construct_task_definitions.ConstructorVersion,
		ConstructionSeed:   e.manifest.PlanSeed,
		PlanVersion:        plan.PlanVersion,
		Traits:             definitionTraitsOf(unit),
	}
	if err := e.cache.WriteDevDocument(iocontracts.Stem03bConstructTaskDefinitions, key, definitionDevProvenanceDocument, provenance); err != nil {
		e.logger.Warn("dev cache provenance write failed", "pipeline_stage", iocontracts.Stem03bConstructTaskDefinitions, "unit", program.ProgramSHA256, "error", err)
	}
}

// definitionTraitsOf reads the constructible traits of one unit's definitions.
func definitionTraitsOf(unit construct_task_definitions.DevUnit) definitionTraits {
	traits := definitionTraits{HasDeficit: len(unit.Stops) > 0}
	for _, definition := range unit.Definitions {
		traits.TargetCategories = append(traits.TargetCategories, string(definition.TargetCategory))
		traits.AnswerMeanings = append(traits.AnswerMeanings, string(definition.AnswerMeaning))
		traits.AnswerFormats = append(traits.AnswerFormats, string(definition.AnswerFormat))
		for _, clue := range definition.TaskClues {
			traits.ClueTypes = append(traits.ClueTypes, string(clue.ClueType))
			if clue.Check.Property != nil && clue.Check.Property.Measurement != "" {
				traits.Measurements = append(traits.Measurements, clue.Check.Property.Measurement)
			}
		}
	}
	traits.TargetCategories = sortedUnique(traits.TargetCategories)
	traits.AnswerMeanings = sortedUnique(traits.AnswerMeanings)
	traits.AnswerFormats = sortedUnique(traits.AnswerFormats)
	traits.ClueTypes = sortedUnique(traits.ClueTypes)
	traits.Measurements = sortedUnique(traits.Measurements)
	return traits
}

func sortedUnique(values []string) []string {
	slices.Sort(values)
	return slices.Compact(values)
}
