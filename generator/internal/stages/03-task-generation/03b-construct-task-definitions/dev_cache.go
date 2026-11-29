package construct_task_definitions

import (
	"slices"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// definitionDevKeySchemaVersion is the dev key's own structural version. A
// change to the key document's shape rewrites every dev key.
const definitionDevKeySchemaVersion = "cadqa-03b-dev-v1"

// DevUnit is one program's construction result as the dev cache holds it: the
// definitions the pass accepted, the rejection rows it wrote, and the deficits
// it left. It is the unit a dev run reuses when no declared rule selects the
// program.
type DevUnit struct {
	Definitions []iocontracts.TaskDefinition
	Failures    []shared.FailureRecord
	Deficits    []iocontracts.DeficitEntry
}

// DevCache is the per-program dev cache a pass reads and writes. The run package
// owns the dev key's provenance and the declared invalidation rules; the pass
// owns the rows it constructs. A nil DevCache is the exact path: every unit is
// constructed.
type DevCache interface {
	// Reuse restores one program's dev unit when an entry exists and no declared
	// rule selects that unit. A lookup, restore, or rule failure is a miss: the
	// pass constructs the unit, which is always correct.
	Reuse(program ProgramGraph, key iocontracts.Sha256) (DevUnit, bool)
	// Store replaces one program's dev entry with the unit this pass constructed.
	// A store failure is a warning; the constructed rows are still the output of
	// this pass.
	Store(program ProgramGraph, key iocontracts.Sha256, unit DevUnit)
}

// definitionDevKeyDocument is the dev key of one program's task definitions: the
// graph identity, the plan inputs that decide the program's task count, and the
// constructor vocabulary. It does not name the constructor code version, the
// construction seed, or the search limits: a declared invalidation rule decides
// which units those atoms force to recompute.
type definitionDevKeyDocument struct {
	SchemaVersion       string              `json:"schema_version"`
	ProgramSHA256       string              `json:"program_sha256"`
	GraphIdentitySHA256 string              `json:"graph_identity_sha256"`
	Split               string              `json:"split"`
	Family              string              `json:"cadevolve_program_family_id"`
	DefinitionSchema    string              `json:"definition_schema_version"`
	AnswerSchema        string              `json:"answer_schema_version"`
	Vocabulary          string              `json:"constructor_vocabulary"`
	Requests            []definitionRequest `json:"requests"`
	Steps               []definitionStep    `json:"steps"`
}

// definitionRequest is one cell the plan assigns to the program, with the quota
// the program's share of the family budget gives it. The list is exactly what
// the pass attempts, so a plan change that moves no request reuses the unit.
type definitionRequest struct {
	Steps    int    `json:"steps"`
	Category string `json:"target_category"`
	Meaning  string `json:"answer_meaning"`
	Format   string `json:"answer_format"`
	Quota    int    `json:"quota"`
}

// definitionStep is one task reasoning step count the plan funds for the
// program: the attempt budget bounds the search, and the subset names the
// assignment the row carries.
type definitionStep struct {
	Steps         int    `json:"steps"`
	AttemptBudget int    `json:"attempt_budget"`
	Subset        string `json:"subset"`
}

// definitionDevKeySchemas are the structural versions of one dev key: the key's
// own version and the versions of everything a definition row's shape depends on.
// They are a parameter so a test can prove that each one moves the key.
type definitionDevKeySchemas struct {
	Key        string
	Definition string
	Answer     string
	Vocabulary string
}

// devKey hashes the dev key of one program's construction pass with the current
// structural versions. members and memberIndex are the program's position in its
// family, which decides its share of the family quota, so two members of one
// family hold different keys.
func devKey(program ProgramGraph, graphIdentity string, plan iocontracts.TaskQuotaPlan, census iocontracts.ProgramCapabilityCensus, members, memberIndex int) (iocontracts.Sha256, error) {
	return definitionDevKeyFor(program, graphIdentity, plan, census, members, memberIndex, definitionDevKeySchemas{
		Key:        definitionDevKeySchemaVersion,
		Definition: TaskDefinitionSchemaVersion,
		Answer:     AnswerSchemaVersion,
		Vocabulary: ConstructorVocabularyVersion,
	})
}

// definitionDevKeyFor is the pure composition of the dev key.
func definitionDevKeyFor(program ProgramGraph, graphIdentity string, plan iocontracts.TaskQuotaPlan, census iocontracts.ProgramCapabilityCensus, members, memberIndex int, schemas definitionDevKeySchemas) (iocontracts.Sha256, error) {
	share := planShare(plan, program.CadevolveProgramFamilyID, members, memberIndex)
	requests := requestsFor(plan, program.CadevolveProgramFamilyID, share, census)
	document := definitionDevKeyDocument{
		SchemaVersion:       schemas.Key,
		ProgramSHA256:       program.ProgramSHA256,
		GraphIdentitySHA256: graphIdentity,
		Split:               string(program.Split),
		Family:              program.CadevolveProgramFamilyID,
		DefinitionSchema:    schemas.Definition,
		AnswerSchema:        schemas.Answer,
		Vocabulary:          schemas.Vocabulary,
		Requests:            make([]definitionRequest, 0, len(requests)),
		Steps:               make([]definitionStep, 0, len(share.quotaPerProgram)),
	}
	for _, request := range requests {
		document.Requests = append(document.Requests, definitionRequest{
			Steps:    request.steps,
			Category: string(request.category),
			Meaning:  string(request.meaning),
			Format:   string(request.format),
			Quota:    request.quota,
		})
	}
	steps := make([]int, 0, len(share.quotaPerProgram)+len(share.attemptsPerProgram))
	for step := range share.quotaPerProgram {
		steps = append(steps, step)
	}
	for step := range share.attemptsPerProgram {
		if _, ok := share.quotaPerProgram[step]; !ok {
			steps = append(steps, step)
		}
	}
	slices.Sort(steps)
	for _, step := range steps {
		document.Steps = append(document.Steps, definitionStep{
			Steps:         step,
			AttemptBudget: share.attemptsPerProgram[step],
			Subset:        string(plan.Subset[step]),
		})
	}
	return shared.SHA256Canonical(document)
}

// devUnitOf is the cacheable part of one program pass. The cost samples stay
// out: a reused unit did not search, so it records no search size.
func devUnitOf(outcome programOutcome) DevUnit {
	return DevUnit{
		Definitions: outcome.definitions,
		Failures:    outcome.failures,
		Deficits:    outcome.deficits,
	}
}
