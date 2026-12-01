package construct_task_definitions

import (
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// ConstructionCostSample is one attempt's observed search size. The document is
// the raw sample behind a measured construction limit (scope-constants.md#51).
type ConstructionCostSample struct {
	ProgramSHA256          string                     `json:"program_sha256"`
	TargetCategory         iocontracts.TargetCategory `json:"target_category"`
	AnswerMeaning          iocontracts.AnswerMeaning  `json:"answer_meaning"`
	TaskReasoningStepCount int                        `json:"task_reasoning_step_count"`
	Candidates             int                        `json:"candidates"`
	Facts                  int                        `json:"facts"`
	Expansions             int                        `json:"expansions"`
	Rechecks               int                        `json:"rechecks"`
}

// constructionCostPlan is one plan revision's entry. A re-entry into the same
// plan merges by cell; a new plan version appends an entry.
type constructionCostPlan struct {
	PlanVersion        int                      `json:"plan_version"`
	ConstructorVersion string                   `json:"constructor_version"`
	Samples            []ConstructionCostSample `json:"samples"`
}

// constructionCostsDocument is costs.json.
type constructionCostsDocument struct {
	Plans []constructionCostPlan `json:"plans"`
}

// legacyCostsDocument is the pre-redesign top-level document, migrated on read.
type legacyCostsDocument struct {
	PlanVersion        int                      `json:"plan_version"`
	ConstructorVersion string                   `json:"constructor_version"`
	Samples            []ConstructionCostSample `json:"samples"`
}

// recordConstructionCosts appends this pass's sample to costs.json. A reused or
// skipped cell keeps the earlier sample; a recomputed cell replaces its row. The
// document keeps one entry per plan revision, so a re-entry does not erase the
// samples a reused program produced.
func recordConstructionCosts(path string, planVersion int, samples []ConstructionCostSample) error {
	if path == "" {
		return nil
	}
	document, err := readConstructionCosts(path)
	if err != nil {
		return err
	}
	position := -1
	for index, entry := range document.Plans {
		if entry.PlanVersion == planVersion {
			position = index
			break
		}
	}
	if position < 0 {
		document.Plans = append(document.Plans, constructionCostPlan{
			PlanVersion:        planVersion,
			ConstructorVersion: ConstructorVersion,
			Samples:            []ConstructionCostSample{},
		})
		position = len(document.Plans) - 1
	}
	merged := map[string]ConstructionCostSample{}
	for _, sample := range document.Plans[position].Samples {
		merged[constructionCostKey(sample)] = sample
	}
	for _, sample := range samples {
		merged[constructionCostKey(sample)] = sample
	}
	rows := make([]ConstructionCostSample, 0, len(merged))
	for _, sample := range merged {
		rows = append(rows, sample)
	}
	sort.Slice(rows, func(left, right int) bool {
		a, b := rows[left], rows[right]
		if a.ProgramSHA256 != b.ProgramSHA256 {
			return a.ProgramSHA256 < b.ProgramSHA256
		}
		if a.TargetCategory != b.TargetCategory {
			return a.TargetCategory < b.TargetCategory
		}
		if a.AnswerMeaning != b.AnswerMeaning {
			return a.AnswerMeaning < b.AnswerMeaning
		}
		return a.TaskReasoningStepCount < b.TaskReasoningStepCount
	})
	document.Plans[position].Samples = rows
	sort.Slice(document.Plans, func(left, right int) bool {
		return document.Plans[left].PlanVersion < document.Plans[right].PlanVersion
	})
	if err := shared.WriteJSONAtomic(path, document); err != nil {
		return fmt.Errorf("write construction costs: %w", err)
	}
	return nil
}

func constructionCostKey(sample ConstructionCostSample) string {
	return fmt.Sprintf("%s|%s|%s|%d", sample.ProgramSHA256, sample.TargetCategory, sample.AnswerMeaning, sample.TaskReasoningStepCount)
}

func readConstructionCosts(path string) (constructionCostsDocument, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return constructionCostsDocument{Plans: []constructionCostPlan{}}, nil
	}
	if err != nil {
		return constructionCostsDocument{}, fmt.Errorf("read construction costs: %w", err)
	}
	var document constructionCostsDocument
	if decodeErr := shared.UnmarshalJSONStrict(data, &document); decodeErr == nil && document.Plans != nil {
		return document, nil
	}
	var legacy legacyCostsDocument
	if err := shared.UnmarshalJSONStrict(data, &legacy); err != nil {
		return constructionCostsDocument{}, fmt.Errorf("decode construction costs: %w", err)
	}
	document = constructionCostsDocument{Plans: []constructionCostPlan{}}
	if legacy.PlanVersion > 0 || len(legacy.Samples) > 0 {
		document.Plans = append(document.Plans, constructionCostPlan{
			PlanVersion:        legacy.PlanVersion,
			ConstructorVersion: legacy.ConstructorVersion,
			Samples:            legacy.Samples,
		})
	}
	return document, nil
}
