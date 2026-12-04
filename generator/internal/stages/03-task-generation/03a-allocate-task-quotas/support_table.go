package allocate_task_quotas

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	construct_task_definitions "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03b-construct-task-definitions"
)

// deriveRunSupport derives the run's task reasoning step support table over the
// coverage fixture set, writes it to support/support.parquet, and returns the
// plan projection plus the schema version and file hash the plan records.
//
// The table is a QA projection of the constructor, not a planning input: 03a
// calls the same derivation that writes it, so the plan and the table cannot
// disagree (TG-4).
func deriveRunSupport(ctx context.Context, input Input, programs []ProgramGraph) (planSupport, string, string, error) {
	if input.SupportPath == "" {
		return planSupport{}, "", "", fmt.Errorf("03a needs a support table path")
	}
	if len(input.SupportFixtures) == 0 {
		return planSupport{}, "", "", fmt.Errorf("03a needs the coverage fixture set")
	}
	if input.Limits.Candidates < 1 || input.Limits.Facts < 1 ||
		input.Limits.Expansions < 1 || input.Limits.Rechecks < 1 {
		return planSupport{}, "", "", fmt.Errorf("03a needs positive construction limits, got %+v", input.Limits)
	}
	bySHA := make(map[string]ProgramGraph, len(programs))
	for _, program := range programs {
		bySHA[program.ProgramSHA256] = program
	}
	fixtures := make([]construct_task_definitions.SupportFixture, 0, len(input.SupportFixtures))
	for _, ref := range input.SupportFixtures {
		program, ok := bySHA[ref.ProgramSHA256]
		if !ok {
			return planSupport{}, "", "", fmt.Errorf(
				"support fixture %s (%s) has no accepted graph in the selected pool",
				fixtureName(ref), ref.ProgramSHA256,
			)
		}
		fixtures = append(fixtures, construct_task_definitions.SupportFixture{
			FixtureID:                fixtureName(ref),
			ProgramID:                program.ProgramID,
			ProgramSHA256:            program.ProgramSHA256,
			CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
			GraphDirectory:           program.GraphDirectory,
		})
	}
	supportInput := construct_task_definitions.SupportInput{
		Fixtures:         fixtures,
		Scope:            input.ImplementationScope,
		Steps:            input.Balance.PlanStepCounts(),
		Seed:             input.PlanSeed,
		Jobs:             input.Jobs,
		PlanVersion:      PlanVersion,
		Limits:           input.Limits,
		FixtureSetSHA256: string(input.SupportFixtureSetSHA256),
	}
	// The table depends only on the derivation inputs, not on release or
	// candidate targets, so a balance edit that changes only targets restores it
	// from the shared cache instead of running the constructor over the fixtures
	// again. A changed graph identity is a different key.
	key, err := construct_task_definitions.SupportCacheKey(supportInput)
	if err != nil {
		return planSupport{}, "", "", err
	}
	if restored, ok, restoreErr := restoreSupportTable(input, key); restoreErr != nil {
		warnSupportCache(input, "restore failed", restoreErr)
	} else if ok {
		return restored.support, restored.schemaVersion, restored.hash, nil
	}
	derived, err := construct_task_definitions.DeriveSupportTable(ctx, supportInput)
	if err != nil {
		return planSupport{}, "", "", err
	}
	if err := writeSupportTable(input, derived, key); err != nil {
		return planSupport{}, "", "", err
	}
	if err := writeJointSupportTable(input, derived, key); err != nil {
		return planSupport{}, "", "", err
	}
	hash, err := shared.SHA256File(input.SupportPath)
	if err != nil {
		return planSupport{}, "", "", fmt.Errorf("hash support table: %w", err)
	}
	if err := input.SupportCache.StoreDirectory(
		iocontracts.Stem03aAllocateTaskQuotas, key, filepath.Dir(input.SupportPath),
	); err != nil {
		warnSupportCache(input, "store failed", err)
	}
	return planSupportFromRows(derived.Rows, derived.JointRows), iocontracts.SupportSchemaVersion, string(hash), nil
}

// restoredSupport is one cache hit projected into the plan's support views.
type restoredSupport struct {
	support       planSupport
	schemaVersion string
	hash          string
}

// restoreSupportTable restores the cached support pair under one derivation
// key. The entry must name the key the current run computed; a directory hit
// with different provenance is removed and reported as a miss.
func restoreSupportTable(input Input, key iocontracts.Sha256) (restoredSupport, bool, error) {
	if input.SupportCache.Disabled || input.SupportCache.Root == "" {
		return restoredSupport{}, false, nil
	}
	directory := filepath.Dir(input.SupportPath)
	// RestoreDirectory links into the target and leaves an existing file in
	// place, so remove the pair first: a previous revision's table must not
	// survive a hit.
	for _, path := range []string{input.SupportPath, filepath.Join(directory, JointSupportFileName)} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return restoredSupport{}, false, err
		}
	}
	hit, err := input.SupportCache.RestoreDirectory(iocontracts.Stem03aAllocateTaskQuotas, key, directory)
	if err != nil || !hit {
		return restoredSupport{}, false, err
	}
	metadata, err := shared.ReadPartMetadata(input.SupportPath)
	if err != nil {
		return restoredSupport{}, false, err
	}
	if metadata[iocontracts.SupportMetadataCacheKey] != string(key) {
		if err := input.SupportCache.RemoveEntry(iocontracts.Stem03aAllocateTaskQuotas, key); err != nil {
			return restoredSupport{}, false, err
		}
		for _, path := range []string{input.SupportPath, filepath.Join(directory, JointSupportFileName)} {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return restoredSupport{}, false, err
			}
		}
		return restoredSupport{}, false, nil
	}
	rows, err := shared.ReadParquet[iocontracts.TaskReasoningStepSupportRow](input.SupportPath)
	if err != nil {
		return restoredSupport{}, false, err
	}
	jointRows, err := shared.ReadParquet[iocontracts.JointSupportRow](filepath.Join(directory, JointSupportFileName))
	if err != nil {
		return restoredSupport{}, false, err
	}
	hash, err := shared.SHA256File(input.SupportPath)
	if err != nil {
		return restoredSupport{}, false, err
	}
	return restoredSupport{
		support:       planSupportFromRows(rows, jointRows),
		schemaVersion: metadata[iocontracts.SupportMetadataSchemaVersion],
		hash:          string(hash),
	}, true, nil
}

// warnSupportCache records a cache failure. The cache is an optimization: a
// miss or a store failure is never a run failure.
func warnSupportCache(input Input, message string, err error) {
	if input.Logger == nil {
		return
	}
	input.Logger.Warn("03a support cache "+message, "error", err)
}

// JointSupportFileName is the split-independent joint table the derivation
// writes beside the marginal table.
const JointSupportFileName = "joint-support.parquet"

// writeJointSupportTable writes the joint table. It is a plan input, not a
// release artifact; 05 reads only the marginal table.
func writeJointSupportTable(input Input, derived construct_task_definitions.SupportOutput, key iocontracts.Sha256) error {
	path := filepath.Join(filepath.Dir(input.SupportPath), JointSupportFileName)
	return shared.WriteParquetPart(path, derived.JointRows, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem03aAllocateTaskQuotas,
		ArtifactIdentitySHA256: input.ArtifactIdentitySHA256,
		SchemaVersion:          iocontracts.SupportSchemaVersion,
		GeneratorVersion:       input.GeneratorVersion,
		Complete:               true,
		Extra: map[string]string{
			iocontracts.SupportMetadataSchemaVersion:       iocontracts.SupportSchemaVersion,
			iocontracts.SupportMetadataVocabularyVersion:   derived.VocabularyVersion,
			iocontracts.SupportMetadataConstructorVersion:  derived.ConstructorVersion,
			iocontracts.SupportMetadataDerivationVersion:   derived.DerivationVersion,
			iocontracts.SupportMetadataImplementationScope: string(input.ImplementationScope),
			iocontracts.SupportMetadataFixtureSetSHA256:    derived.FixtureSetSHA256,
			iocontracts.SupportMetadataCacheKey:            string(key),
		},
	})
}

// fixtureName is the stable name a failure message uses.
func fixtureName(ref SupportFixtureRef) string {
	if ref.FixtureID != "" {
		return ref.FixtureID
	}
	return ref.ProgramSHA256
}

// writeSupportTable writes the one support table artifact. It is not a release
// copy; 05 reads this path and verifies its hash against the plan.
func writeSupportTable(input Input, derived construct_task_definitions.SupportOutput, key iocontracts.Sha256) error {
	return shared.WriteParquetPart(input.SupportPath, derived.Rows, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem03aAllocateTaskQuotas,
		ArtifactIdentitySHA256: input.ArtifactIdentitySHA256,
		SchemaVersion:          iocontracts.SupportSchemaVersion,
		GeneratorVersion:       input.GeneratorVersion,
		Complete:               true,
		Extra: map[string]string{
			iocontracts.SupportMetadataSchemaVersion:       iocontracts.SupportSchemaVersion,
			iocontracts.SupportMetadataVocabularyVersion:   derived.VocabularyVersion,
			iocontracts.SupportMetadataConstructorVersion:  derived.ConstructorVersion,
			iocontracts.SupportMetadataDerivationVersion:   derived.DerivationVersion,
			iocontracts.SupportMetadataImplementationScope: string(input.ImplementationScope),
			iocontracts.SupportMetadataFixtureSetSHA256:    derived.FixtureSetSHA256,
			iocontracts.SupportMetadataCacheKey:            string(key),
		},
	})
}

// planSupportFromRows projects the supported rows and the joint rows into the
// plan's conditional-share denominator and its joint admission gate. A value
// the constructor does not implement has no row, so it is neither planned nor
// accepted.
func planSupportFromRows(rows []iocontracts.TaskReasoningStepSupportRow, jointRows []iocontracts.JointSupportRow) planSupport {
	support := planSupport{
		categoriesByStep:     map[int][]iocontracts.TargetCategory{},
		meaningsByStep:       map[int][]iocontracts.AnswerMeaning{},
		formatsByStep:        map[int][]iocontracts.AnswerFormat{},
		clueTypesByStep:      map[int][]iocontracts.ClueType{},
		reductionFormsByStep: map[int][]iocontracts.ClueReductionForm{},
		jointByStep:          map[int][]jointCell{},
		operationsByCell:     map[int]map[jointCell][]iocontracts.ClueOperation{},
		operationsByStep:     map[int][]iocontracts.ClueOperation{},
	}
	for _, row := range jointRows {
		if !row.Supported {
			continue
		}
		step := int(row.TaskReasoningStepCount)
		cells := support.jointByStep[step]
		cell := jointCell{category: row.TargetCategory, meaning: row.AnswerMeaning}
		seen := false
		for _, existing := range cells {
			if existing == cell {
				seen = true
				break
			}
		}
		if !seen {
			support.jointByStep[step] = append(cells, cell)
		}
		if support.operationsByCell[step] == nil {
			support.operationsByCell[step] = map[jointCell][]iocontracts.ClueOperation{}
		}
		operations := support.operationsByCell[step][cell]
		for _, operation := range row.WitnessOperations {
			operations = appendUniqueValue(operations, operation)
			support.operationsByStep[step] = appendUniqueValue(support.operationsByStep[step], operation)
		}
		support.operationsByCell[step][cell] = operations
	}
	stepSet := map[int]struct{}{}
	for _, row := range rows {
		if !row.Supported {
			continue
		}
		step := int(row.TaskReasoningStepCount)
		stepSet[step] = struct{}{}
		switch row.Dimension {
		case iocontracts.SupportTargetCategory:
			support.categoriesByStep[step] = appendUniqueValue(support.categoriesByStep[step], iocontracts.TargetCategory(row.Value))
		case iocontracts.SupportAnswerMeaning:
			support.meaningsByStep[step] = appendUniqueValue(support.meaningsByStep[step], iocontracts.AnswerMeaning(row.Value))
		case iocontracts.SupportAnswerFormat:
			support.formatsByStep[step] = appendUniqueValue(support.formatsByStep[step], iocontracts.AnswerFormat(row.Value))
		case iocontracts.SupportClueType:
			support.clueTypesByStep[step] = appendUniqueValue(support.clueTypesByStep[step], iocontracts.ClueType(row.Value))
		case iocontracts.SupportClueReductionForm:
			support.reductionFormsByStep[step] = appendUniqueValue(support.reductionFormsByStep[step], iocontracts.ClueReductionForm(row.Value))
		}
	}
	for step := range stepSet {
		support.steps = append(support.steps, step)
	}
	sort.Ints(support.steps)
	for _, step := range support.steps {
		sort.Slice(support.categoriesByStep[step], func(left, right int) bool {
			return support.categoriesByStep[step][left] < support.categoriesByStep[step][right]
		})
		sort.Slice(support.meaningsByStep[step], func(left, right int) bool {
			return support.meaningsByStep[step][left] < support.meaningsByStep[step][right]
		})
		sort.Slice(support.formatsByStep[step], func(left, right int) bool {
			return support.formatsByStep[step][left] < support.formatsByStep[step][right]
		})
		sort.Slice(support.clueTypesByStep[step], func(left, right int) bool {
			return support.clueTypesByStep[step][left] < support.clueTypesByStep[step][right]
		})
		sort.Slice(support.reductionFormsByStep[step], func(left, right int) bool {
			return support.reductionFormsByStep[step][left] < support.reductionFormsByStep[step][right]
		})
	}
	return support
}
