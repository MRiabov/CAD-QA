package construct_task_definitions

import (
	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// taskIdentity is the canonical task identity: program, target binding,
// canonical clue sequence, and answer meaning (c-definition-identity). The gold
// answer, format, choices, and prompt wording are not part of it.
type taskIdentity struct {
	ProgramSHA256     string                          `json:"program_sha256"`
	TargetBinding     iocontracts.TargetBinding       `json:"target_binding"`
	ReferenceSets     []iocontracts.NamedReferenceSet `json:"reference_sets,omitempty"`
	TaskClues         []iocontracts.TaskClue          `json:"task_clues"`
	AnswerMeaning     iocontracts.AnswerMeaning       `json:"answer_meaning"`
	ReferenceClueID   *string                         `json:"reference_clue_id"`
	ReferenceSetLabel *string                         `json:"reference_set_label,omitempty"`
}

// taskIDOf computes `cadqatask:<sha256>` over the canonical task identity. The
// clue results are the graph's evaluation state, not the identity: a builder
// version that changes a count supersedes the definition by
// `definition_sha256` instead of minting a new task_id (DS-ADR-07).
func taskIDOf(definition iocontracts.TaskDefinition) (string, error) {
	hash, err := shared.SHA256Canonical(taskIdentity{
		ProgramSHA256:     definition.ProgramSHA256,
		TargetBinding:     definition.TargetBinding,
		ReferenceSets:     definition.ReferenceSets,
		TaskClues:         normalizedClues(definition.TaskClues),
		AnswerMeaning:     definition.AnswerMeaning,
		ReferenceClueID:   definition.ReferenceClueID,
		ReferenceSetLabel: definition.ReferenceSetLabel,
	})
	if err != nil {
		return "", err
	}
	return "cadqatask:" + string(hash), nil
}

// definitionIdentityDocument is the canonical content a definition hash covers.
// It excludes the definition and task hashes themselves, and the assignment
// fields (plan version, family, split) that a replan changes (TG-3).
func definitionIdentityDocument(definition iocontracts.TaskDefinition) any {
	return struct {
		ProgramSHA256            string                               `json:"program_sha256"`
		GraphIdentitySHA256      string                               `json:"graph_identity_sha256"`
		GraphSchemaVersion       string                               `json:"graph_schema_version"`
		RuntimeExtractionSHA256  string                               `json:"runtime_extraction_sha256"`
		ConstructorVersion       string                               `json:"constructor_version"`
		DefinitionSchemaVersion  string                               `json:"definition_schema_version"`
		ConstructionSeed         int64                                `json:"construction_seed"`
		StateScope               iocontracts.StateScope               `json:"state_scope"`
		TargetStateMultiBody     bool                                 `json:"target_state_multi_body"`
		PossibleAnswerCount      int                                  `json:"possible_answer_count"`
		TargetBinding            iocontracts.TargetBinding            `json:"target_binding"`
		ReferenceSets            []iocontracts.NamedReferenceSet      `json:"reference_sets,omitempty"`
		TaskClues                []iocontracts.TaskClue               `json:"task_clues"`
		ClueReductionFormProfile []iocontracts.ClueReductionFormEntry `json:"clue_reduction_form_profile"`
		AnswerMeaning            iocontracts.AnswerMeaning            `json:"answer_meaning"`
		ReferenceClueID          *string                              `json:"reference_clue_id"`
		ReferenceSetLabel        *string                              `json:"reference_set_label,omitempty"`
		AnswerParameter          *iocontracts.AnswerParameter         `json:"answer_parameter"`
		GoldAnswer               iocontracts.AnswerValue              `json:"gold_answer"`
		ScoringRule              iocontracts.ScoringRule              `json:"scoring_rule"`
		AnswerEvidence           iocontracts.AnswerEvidence           `json:"answer_evidence"`
		ChoicePool               []iocontracts.ChoicePoolEntry        `json:"choice_pool"`
	}{
		ProgramSHA256:            definition.ProgramSHA256,
		GraphIdentitySHA256:      definition.Provenance.GraphIdentitySHA256,
		GraphSchemaVersion:       definition.GraphSchemaVersion,
		RuntimeExtractionSHA256:  definition.Provenance.RuntimeExtractionSHA256,
		ConstructorVersion:       definition.Provenance.ConstructorVersion,
		DefinitionSchemaVersion:  definition.DefinitionSchemaVersion,
		ConstructionSeed:         definition.Provenance.ConstructionSeed,
		StateScope:               definition.StateScope,
		TargetStateMultiBody:     definition.TargetStateMultiBody,
		PossibleAnswerCount:      definition.PossibleAnswerCount,
		TargetBinding:            definition.TargetBinding,
		ReferenceSets:            definition.ReferenceSets,
		TaskClues:                definition.TaskClues,
		ClueReductionFormProfile: definition.ClueReductionFormProfile,
		AnswerMeaning:            definition.AnswerMeaning,
		ReferenceClueID:          definition.ReferenceClueID,
		ReferenceSetLabel:        definition.ReferenceSetLabel,
		AnswerParameter:          definition.AnswerParameter,
		GoldAnswer:               definition.GoldAnswer,
		ScoringRule:              definition.ScoringRule,
		AnswerEvidence:           definition.AnswerEvidence,
		ChoicePool:               definition.ChoicePool,
	}
}

// promptIdentity is the grouping key of DS-REQ-35: program, target category,
// canonical clue sequence, answer meaning, answer format, and choice pool. The
// clue results are evaluation state, not part of the prompt, so they are
// cleared; the target binding is excluded because two equal-answer witnesses
// share a prompt. A region target's sign is prompt-relevant because it selects
// added material or removed material (DS-REQ-47), so it stays in the key.
type promptIdentity struct {
	ProgramSHA256     string                          `json:"program_sha256"`
	TargetCategory    iocontracts.TargetCategory      `json:"target_category"`
	TargetRegionSign  *iocontracts.RegionSign         `json:"target_region_sign,omitempty"`
	ReferenceSets     []iocontracts.NamedReferenceSet `json:"reference_sets,omitempty"`
	TaskClues         []iocontracts.TaskClue          `json:"task_clues"`
	AnswerMeaning     iocontracts.AnswerMeaning       `json:"answer_meaning"`
	AnswerFormat      iocontracts.AnswerFormat        `json:"answer_format"`
	ReferenceClueID   *string                         `json:"reference_clue_id"`
	ReferenceSetLabel *string                         `json:"reference_set_label,omitempty"`
	ChoicePool        []iocontracts.ChoicePoolEntry   `json:"choice_pool"`
}

// normalizedClues returns the typed clues with their evaluation results
// cleared, so an identity hash covers the clue expression and not the graph's
// answer candidate set.
func normalizedClues(clues []iocontracts.TaskClue) []iocontracts.TaskClue {
	normalized := make([]iocontracts.TaskClue, len(clues))
	for index, clue := range clues {
		clue.Result = iocontracts.ClueResult{}
		normalized[index] = clue
	}
	return normalized
}

// promptIdentityOf hashes the prompt identity of one definition.
func promptIdentityOf(definition iocontracts.TaskDefinition) (string, error) {
	hash, err := shared.SHA256Canonical(promptIdentity{
		ProgramSHA256:     definition.ProgramSHA256,
		TargetCategory:    definition.TargetCategory,
		TargetRegionSign:  definition.TargetBinding.RegionSign,
		ReferenceSets:     definition.ReferenceSets,
		TaskClues:         normalizedClues(definition.TaskClues),
		AnswerMeaning:     definition.AnswerMeaning,
		AnswerFormat:      definition.AnswerFormat,
		ReferenceClueID:   definition.ReferenceClueID,
		ReferenceSetLabel: definition.ReferenceSetLabel,
		ChoicePool:        definition.ChoicePool,
	})
	if err != nil {
		return "", err
	}
	return string(hash), nil
}
