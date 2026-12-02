package construct_task_definitions

import (
	"slices"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// definitionDevKeySchemaVersion is the dev key's own structural version. A
// change to the key document's shape rewrites every dev key.
const definitionDevKeySchemaVersion = "cadqa-03b-dev-v3"

// DevUnit is one program's construction result as the dev cache holds it: the
// definitions the pass accepted, the rejection rows it wrote, the stop details
// it left, and the capability counts it measured. It is the unit a dev run
// reuses when no declared rule selects the program. The counts travel with the
// unit because a reused unit must move the capability profiles exactly as the
// constructed one did; otherwise the warm pass schedules a different set from
// the pass whose entries it is reusing.
type DevUnit struct {
	Definitions []iocontracts.TaskDefinition
	Failures    []shared.FailureRecord
	Stops       []DevStop
	Counts      []DevCapabilityCount
	// Probes is the number of probes that advanced the measured maximum.
	Probes int `json:"probes,omitempty"`
}

// DevCapabilityCount is one measured cell of a dev unit.
type DevCapabilityCount struct {
	TargetCategory   string `json:"target_category"`
	AnswerMeaning    string `json:"answer_meaning"`
	Attempts         int    `json:"attempts"`
	Accepted         int    `json:"accepted"`
	MaxSteps         int    `json:"max_steps"`
	ProbeStatus      string `json:"probe_status,omitempty"`
	CompletionStatus string `json:"completion_status,omitempty"`
	LastStop         string `json:"last_stop,omitempty"`
}

// DevStop is the cacheable form of one underfilled request's stop detail.
type DevStop struct {
	QuotaTarget      iocontracts.QuotaTargetRef   `json:"quota_target"`
	AllocationDetail iocontracts.AllocationDetail `json:"allocation_detail,omitempty"`
	DeficitClass     iocontracts.DeficitClass     `json:"deficit_class,omitempty"`
	AttemptCount     int                          `json:"attempt_count"`
	RejectedCount    int                          `json:"rejected_count"`
	RejectionCounts  map[string]int               `json:"rejection_counts,omitempty"`
	RemainingCount   int                          `json:"remaining_count"`
	ProbeDeficit     bool                         `json:"probe_deficit,omitempty"`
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
// graph identity, the split, the request set the scheduler assigned, and the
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

// definitionRequest is one scheduled request, with the quotas and per-request
// budgets the scheduler assigned. The list is exactly what the pass attempts, so
// a plan change that moves no request reuses the unit.
type definitionRequest struct {
	Steps              int           `json:"steps"`
	Category           string        `json:"target_category"`
	Meaning            string        `json:"answer_meaning"`
	Format             string        `json:"answer_format"`
	Quota              int           `json:"quota"`
	AttemptBudget      int           `json:"attempt_budget"`
	SearchBudget       int           `json:"search_budget"`
	PreferredClueType  []string      `json:"preferred_clue_types"`
	PreferredOperation []string      `json:"preferred_operations,omitempty"`
	HarvestSteps       []harvestStep `json:"harvest_steps,omitempty"`
	HarvestCap         int           `json:"harvest_cap,omitempty"`
}

// definitionStep is one task reasoning step count with its subset assignment.
type harvestStep struct {
	Steps int `json:"steps"`
	Count int `json:"count"`
}

type definitionStep struct {
	Steps  int    `json:"steps"`
	Subset string `json:"subset"`
}

// definitionDevKeySchemas are the structural versions of one dev key.
type definitionDevKeySchemas struct {
	Key        string
	Definition string
	Answer     string
	Vocabulary string
}

// devKey hashes the dev key of one program's construction pass with the current
// structural versions.
func devKey(program ProgramGraph, graphIdentity string, plan iocontracts.TaskQuotaPlan, census iocontracts.ProgramCapabilityCensus, requests []constructionRequest) (iocontracts.Sha256, error) {
	return definitionDevKeyFor(program, graphIdentity, plan, census, requests, definitionDevKeySchemas{
		Key:        definitionDevKeySchemaVersion,
		Definition: TaskDefinitionSchemaVersion,
		Answer:     AnswerSchemaVersion,
		Vocabulary: ConstructorVocabularyVersion,
	})
}

// definitionDevKeyFor is the pure composition of the dev key.
func definitionDevKeyFor(program ProgramGraph, graphIdentity string, plan iocontracts.TaskQuotaPlan, census iocontracts.ProgramCapabilityCensus, requests []constructionRequest, schemas definitionDevKeySchemas) (iocontracts.Sha256, error) {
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
		Steps:               make([]definitionStep, 0, len(requests)),
	}
	stepSet := map[int]struct{}{}
	for _, request := range requests {
		document.Requests = append(document.Requests, definitionRequest{
			Steps:              request.steps,
			Category:           string(request.category),
			Meaning:            string(request.meaning),
			Format:             string(request.format),
			Quota:              request.quota,
			AttemptBudget:      request.attemptBudget,
			SearchBudget:       request.searchBudget,
			PreferredClueType:  clueTypeNames(request.preferredClueTypes),
			PreferredOperation: operationNames(request.preferredOperations),
			HarvestSteps:       sortedHarvestSteps(request.harvestSteps),
			HarvestCap:         request.harvestCap,
		})
		stepSet[request.steps] = struct{}{}
		for step, count := range request.harvestSteps {
			if count > 0 {
				stepSet[step] = struct{}{}
			}
		}
	}
	steps := make([]int, 0, len(stepSet))
	for step := range stepSet {
		steps = append(steps, step)
	}
	slices.Sort(steps)
	for _, step := range steps {
		document.Steps = append(document.Steps, definitionStep{Steps: step, Subset: string(plan.Subset[step])})
	}
	return shared.SHA256Canonical(document)
}

func sortedHarvestSteps(steps map[int]int) []harvestStep {
	if len(steps) == 0 {
		return nil
	}
	result := make([]harvestStep, 0, len(steps))
	for step, count := range steps {
		if count > 0 {
			result = append(result, harvestStep{Steps: step, Count: count})
		}
	}
	slices.SortFunc(result, func(left, right harvestStep) int {
		return left.Steps - right.Steps
	})
	return result
}

func clueTypeNames(values []iocontracts.ClueType) []string {
	names := make([]string, 0, len(values))
	for _, value := range values {
		names = append(names, string(value))
	}
	return names
}

func operationNames(values []iocontracts.ClueOperation) []string {
	names := make([]string, 0, len(values))
	for _, value := range values {
		names = append(names, string(value))
	}
	return names
}

// devUnitAttempts is the attempt spend a reused unit restores to the per-program
// ceiling. The cached capability counts carry the per-cell attempts.
func devUnitAttempts(unit DevUnit) int {
	attempts := 0
	for _, count := range unit.Counts {
		attempts += count.Attempts
	}
	return attempts
}

// devUnitOf is the cacheable part of one program pass. The cost samples stay
// out: a reused unit did not search, so it records no search size.
func devUnitOf(outcome programOutcome) DevUnit {
	stops := make([]DevStop, 0, len(outcome.stops))
	for _, stop := range outcome.stops {
		stops = append(stops, DevStop{
			QuotaTarget:      stop.ref,
			AllocationDetail: stop.detail,
			DeficitClass:     stop.class,
			AttemptCount:     stop.attempts,
			RejectedCount:    stop.rejected,
			RejectionCounts:  stop.rejections,
			RemainingCount:   stop.remaining,
			ProbeDeficit:     stop.probeDeficit,
		})
	}
	counts := make([]DevCapabilityCount, 0, len(outcome.counts))
	for cell, count := range outcome.counts {
		counts = append(counts, DevCapabilityCount{
			TargetCategory:   string(cell.category),
			AnswerMeaning:    string(cell.meaning),
			Attempts:         count.attempts,
			Accepted:         count.accepted,
			MaxSteps:         count.maxSteps,
			ProbeStatus:      string(count.probeStatus),
			CompletionStatus: string(count.completion),
			LastStop:         string(count.lastStop),
		})
	}
	slices.SortFunc(counts, func(left, right DevCapabilityCount) int {
		if left.TargetCategory != right.TargetCategory {
			return strings.Compare(left.TargetCategory, right.TargetCategory)
		}
		return strings.Compare(left.AnswerMeaning, right.AnswerMeaning)
	})
	return DevUnit{
		Definitions: outcome.definitions,
		Failures:    outcome.failures,
		Stops:       stops,
		Counts:      counts,
		Probes:      outcome.probes,
	}
}

// capabilityCountsOf restores a reused unit's measured cells as the pass's own
// running counts.
func capabilityCountsOf(unit DevUnit) map[capabilityCell]*capabilityCount {
	if len(unit.Counts) == 0 {
		return nil
	}
	counts := make(map[capabilityCell]*capabilityCount, len(unit.Counts))
	for _, count := range unit.Counts {
		counts[capabilityCell{
			category: iocontracts.TargetCategory(count.TargetCategory),
			meaning:  iocontracts.AnswerMeaning(count.AnswerMeaning),
		}] = &capabilityCount{
			attempts:    count.Attempts,
			accepted:    count.Accepted,
			maxSteps:    count.MaxSteps,
			probeStatus: iocontracts.ProbeStatus(count.ProbeStatus),
			completion:  iocontracts.CapabilityCompletion(count.CompletionStatus),
			lastStop:    iocontracts.AllocationDetail(count.LastStop),
		}
	}
	return counts
}

// requestStopsOf restores the pass's internal stop rows from a cached unit.
func requestStopsOf(unit DevUnit) []requestStop {
	stops := make([]requestStop, 0, len(unit.Stops))
	for _, stop := range unit.Stops {
		stops = append(stops, requestStop{
			ref:          stop.QuotaTarget,
			detail:       stop.AllocationDetail,
			class:        stop.DeficitClass,
			attempts:     stop.AttemptCount,
			rejected:     stop.RejectedCount,
			rejections:   stop.RejectionCounts,
			remaining:    stop.RemainingCount,
			probeDeficit: stop.ProbeDeficit,
		})
	}
	return stops
}
