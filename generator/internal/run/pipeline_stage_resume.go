package run

import (
	"fmt"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	render_prompt_and_choices "github.com/MRiabov/CAD-QA/generator/internal/stages/04-render-prompt-and-choices"
)

// taskDefinitionResume reads the committed 03b parts into the row-level resume
// state. A normal pass skips a matching task_id and appends a changed one. A
// forced pass instead builds the committed part layout from the moved-aside
// directory, so a repair reproduces the accepted parts byte for byte.
func (e *environment) taskDefinitionResume() (shared.RowResume, error) {
	partsDirectory := shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem03bConstructTaskDefinitions)
	failuresDirectory := shared.PipelineStageFailuresDirectory(e.runDir, iocontracts.Stem03bConstructTaskDefinitions)
	forced := e.committedPartsDirectory != ""
	if forced {
		partsDirectory = e.committedPartsDirectory
		failuresDirectory = e.committedFailuresDirectory
	}
	parts, err := shared.ListPartPaths(partsDirectory)
	if err != nil {
		return shared.RowResume{}, err
	}
	shared.SortPartsByRevision(parts)
	resume := shared.RowResume{Accepted: map[string]string{}, Rejected: map[string]struct{}{}}
	var targets *shared.AppendTargets
	if forced {
		targets = &shared.AppendTargets{ByTask: map[string]shared.PartTarget{}, ByShard: map[int]shared.PartTarget{}}
		resume.Targets = targets
		resume.CommittedPartsDirectory = partsDirectory
		resume.CommittedFailuresDirectory = failuresDirectory
	}
	seen := map[string]int{}
	for _, part := range parts {
		target, ok := shared.ParsePartTarget(part)
		if !ok {
			return resume, fmt.Errorf("03b part %s is not a sequenced shard part", part)
		}
		if forced {
			targets.Parts = append(targets.Parts, target)
			targets.Default = target
			targets.ByShard[target.Shard] = target
		}
		rows, err := shared.ReadParquet[iocontracts.TaskDefinition](part)
		if err != nil {
			if forced {
				// The repaired part is recomputed and rewritten.
				continue
			}
			return resume, err
		}
		for _, row := range rows {
			if forced {
				targets.ByTask[row.TaskID] = target
			}
			if previous, duplicate := seen[row.TaskID]; duplicate && previous == target.Sequence {
				return resume, fmt.Errorf("03b part %s repeats task %s in revision %d", part, row.TaskID, target.Sequence)
			}
			seen[row.TaskID] = target.Sequence
			if !forced {
				resume.Accepted[row.TaskID] = row.DefinitionSHA256
			}
		}
	}
	failureParts, err := shared.ListPartPaths(failuresDirectory)
	if err != nil {
		return resume, err
	}
	shared.SortPartsByRevision(failureParts)
	for _, part := range failureParts {
		target, ok := shared.ParsePartTarget(part)
		if !ok {
			return resume, fmt.Errorf("03b failure part %s is not a sequenced shard part", part)
		}
		if forced {
			resume.FailureTarget = &target
			continue
		}
		rows, err := shared.ReadParquet[shared.FailureRecord](part)
		if err != nil {
			return resume, err
		}
		for _, row := range rows {
			if row.TaskID != nil && !forced {
				resume.Rejected[*row.TaskID] = struct{}{}
			}
		}
	}
	identity := e.pipelineStageIdentityValue(iocontracts.Stem03bConstructTaskDefinitions)
	if forced {
		if targets.Default.Identity == "" {
			targets.Default = shared.PartTarget{Sequence: shared.RevisionSequence(parts, identity), Identity: identity}
		}
		resume.Sequence = targets.Default.Sequence
	} else {
		resume.Sequence = shared.RevisionSequence(parts, identity)
	}
	return resume, nil
}

// releaseRowResume reads the committed 04 parts into the row-level resume
// state. A normal pass skips a row with the same content identity. A forced
// pass instead builds the committed part layout so a repair reproduces the
// accepted parts byte for byte.
func (e *environment) releaseRowResume() (shared.RowResume, error) {
	partsDirectory := shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem04RenderPromptAndChoices)
	forced := e.committedPartsDirectory != ""
	if forced {
		partsDirectory = e.committedPartsDirectory
	}
	parts, err := shared.ListPartPaths(partsDirectory)
	if err != nil {
		return shared.RowResume{}, err
	}
	shared.SortPartsByRevision(parts)
	resume := shared.RowResume{Accepted: map[string]string{}}
	var targets *shared.AppendTargets
	if forced {
		targets = &shared.AppendTargets{ByTask: map[string]shared.PartTarget{}, ByShard: map[int]shared.PartTarget{}}
		resume.Targets = targets
		resume.CommittedPartsDirectory = partsDirectory
	}
	seen := map[string]int{}
	for _, part := range parts {
		target, ok := shared.ParsePartTarget(part)
		if !ok {
			return resume, fmt.Errorf("04 part %s is not a sequenced shard part", part)
		}
		if forced {
			targets.Parts = append(targets.Parts, target)
			targets.Default = target
			targets.ByShard[target.Shard] = target
		}
		rows, err := shared.ReadParquet[iocontracts.ReleaseRow](part)
		if err != nil {
			if forced {
				// The repaired part is recomputed and rewritten.
				continue
			}
			return resume, err
		}
		for _, row := range rows {
			if forced {
				targets.ByTask[row.TaskID] = target
			}
			if previous, duplicate := seen[row.TaskID]; duplicate && previous == target.Sequence {
				return resume, fmt.Errorf("04 part %s repeats task %s in revision %d", part, row.TaskID, target.Sequence)
			}
			identity, err := render_prompt_and_choices.RowIdentity(row)
			if err != nil {
				return resume, err
			}
			seen[row.TaskID] = target.Sequence
			if !forced {
				resume.Accepted[row.TaskID] = string(identity)
			}
		}
	}
	identity := e.pipelineStageIdentityValue(iocontracts.Stem04RenderPromptAndChoices)
	if forced {
		if targets.Default.Identity == "" {
			targets.Default = shared.PartTarget{Sequence: shared.RevisionSequence(parts, identity), Identity: identity}
		}
		resume.Sequence = targets.Default.Sequence
	} else {
		resume.Sequence = shared.RevisionSequence(parts, identity)
	}
	return resume, nil
}

// taskDefinitions reads the union of the committed 03b parts. A task_id that
// appears in more than one revision resolves to the latest revision, so a
// superseded definition never reaches 04.
func (e *environment) taskDefinitions() ([]iocontracts.TaskDefinition, error) {
	parts, err := e.successParts(iocontracts.Stem03bConstructTaskDefinitions)
	if err != nil {
		return nil, err
	}
	shared.SortPartsByRevision(parts)
	byTask := map[string]iocontracts.TaskDefinition{}
	for _, path := range parts {
		rows, err := shared.ReadParquet[iocontracts.TaskDefinition](path)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			byTask[row.TaskID] = row
		}
	}
	definitions := make([]iocontracts.TaskDefinition, 0, len(byTask))
	for _, row := range byTask {
		definitions = append(definitions, row)
	}
	sort.Slice(definitions, func(left, right int) bool {
		return definitions[left].TaskID < definitions[right].TaskID
	})
	return definitions, nil
}
