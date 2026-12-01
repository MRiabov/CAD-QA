package select_release_tasks

import (
	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// promptIdentity is the grouping key of DS-REQ-35, as `03b` computes it:
// program, target category, canonical clue sequence, answer meaning, answer
// format, and choice pool. The clue results are evaluation state, not part of
// the prompt, so they are cleared. The target binding is excluded because two
// equal-answer witnesses share a prompt.
//
// `03b` keeps the only other implementation of this document
// (`construct_task_definitions.promptIdentity`) and does not export it, so the
// selection restates the same fields instead of importing a pipeline stage package. A
// change to the identity is a change to both, and `TestPromptIdentityMatches03b`
// pins the fields the selection hashes.
type promptIdentity struct {
	ProgramSHA256    string                        `json:"program_sha256"`
	TargetCategory   iocontracts.TargetCategory    `json:"target_category"`
	TargetRegionSign *iocontracts.RegionSign       `json:"target_region_sign,omitempty"`
	TaskClues        []iocontracts.TaskClue        `json:"task_clues"`
	AnswerMeaning    iocontracts.AnswerMeaning     `json:"answer_meaning"`
	AnswerFormat     iocontracts.AnswerFormat      `json:"answer_format"`
	ReferenceClueID  *string                       `json:"reference_clue_id"`
	ChoicePool       []iocontracts.ChoicePoolEntry `json:"choice_pool"`
}

// promptIdentityOf hashes the prompt identity of one definition. The selection
// releases at most one definition per identity, so the release cannot ship the
// same question twice.
func promptIdentityOf(definition iocontracts.TaskDefinition) (string, error) {
	clues := make([]iocontracts.TaskClue, len(definition.TaskClues))
	for index, clue := range definition.TaskClues {
		clue.Result = iocontracts.ClueResult{}
		clues[index] = clue
	}
	hash, err := shared.SHA256Canonical(promptIdentity{
		ProgramSHA256:    definition.ProgramSHA256,
		TargetCategory:   definition.TargetCategory,
		TargetRegionSign: definition.TargetBinding.RegionSign,
		TaskClues:        clues,
		AnswerMeaning:    definition.AnswerMeaning,
		AnswerFormat:     definition.AnswerFormat,
		ReferenceClueID:  definition.ReferenceClueID,
		ChoicePool:       definition.ChoicePool,
	})
	if err != nil {
		return "", err
	}
	return string(hash), nil
}
