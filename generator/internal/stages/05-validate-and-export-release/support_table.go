package validate_and_export_release

import (
	"fmt"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// SupportTableRef is the verified support table pair the release manifest
// records.
type SupportTableRef struct {
	SchemaVersion string
	SHA256        string
}

// verifySupportTable checks the support table against the plan and the run
// manifest. The full validation mode requires them; the skeleton mode reads no
// support table (05-validate-and-export-release.md#validation-modes).
//
// The table is a run input, not a release file: the verification reads it, and
// the release directory never contains a copy.
func verifySupportTable(input Input) (*SupportTableRef, error) {
	if input.Checks.EffectiveValidationMode() != shared.ValidationModeFull {
		return nil, nil
	}
	if input.SupportTablePath == "" || len(input.PlanPartPaths) == 0 {
		return nil, fmt.Errorf("05 full validation needs the support table and the 03a plan")
	}
	plan, err := readPlanForSupport(input.PlanPartPaths)
	if err != nil {
		return nil, err
	}
	metadata, err := shared.ReadPartMetadata(input.SupportTablePath)
	if err != nil {
		return nil, fmt.Errorf("read support table metadata: %w", err)
	}
	hash, err := shared.SHA256File(input.SupportTablePath)
	if err != nil {
		return nil, fmt.Errorf("hash support table: %w", err)
	}
	schemaVersion := metadata[iocontracts.SupportMetadataSchemaVersion]
	if schemaVersion == "" {
		return nil, fmt.Errorf("support table has no %s", iocontracts.SupportMetadataSchemaVersion)
	}
	if plan.SupportSchemaVersion == "" || plan.SupportSchemaVersion != schemaVersion {
		return nil, fmt.Errorf("support table schema %q does not match the plan's %q", schemaVersion, plan.SupportSchemaVersion)
	}
	if plan.SupportTableSHA256 == "" || plan.SupportTableSHA256 != string(hash) {
		return nil, fmt.Errorf("support table hash %s does not match the plan's %s", hash, plan.SupportTableSHA256)
	}
	if got := metadata[iocontracts.SupportMetadataImplementationScope]; got != string(input.Manifest.ImplementationScope) {
		return nil, fmt.Errorf("support table scope %q does not match the run scope %q", got, input.Manifest.ImplementationScope)
	}
	if got := metadata[iocontracts.SupportMetadataFixtureSetSHA256]; got != string(input.Manifest.SupportFixtures.FixtureSetSHA256) {
		return nil, fmt.Errorf("support table fixture set %q does not match the run's %q", got, input.Manifest.SupportFixtures.FixtureSetSHA256)
	}
	for _, key := range []string{
		iocontracts.SupportMetadataVocabularyVersion,
		iocontracts.SupportMetadataConstructorVersion,
		iocontracts.SupportMetadataDerivationVersion,
	} {
		if metadata[key] == "" {
			return nil, fmt.Errorf("support table has no %s", key)
		}
	}
	return &SupportTableRef{SchemaVersion: schemaVersion, SHA256: string(hash)}, nil
}

// readSupportRows reads the run's support table rows. The full validation mode
// needs them for the review matrix even when the check policy lists no checks;
// a skeleton export reads no support table.
func readSupportRows(input Input) ([]iocontracts.TaskReasoningStepSupportRow, error) {
	if len(input.Checks.Checks) == 0 && input.Checks.EffectiveValidationMode() != shared.ValidationModeFull {
		return nil, nil
	}
	if input.SupportTablePath == "" {
		return nil, fmt.Errorf("05: the validation mode or check policy reads the support table but the run has no support table")
	}
	rows, err := shared.ReadParquet[iocontracts.TaskReasoningStepSupportRow](input.SupportTablePath)
	if err != nil {
		return nil, fmt.Errorf("read support table rows: %w", err)
	}
	return rows, nil
}

// readPlanForSupport reads the current 03a plan revision.
func readPlanForSupport(paths []string) (iocontracts.TaskQuotaPlan, error) {
	ordered := append([]string{}, paths...)
	shared.SortPartsByRevision(ordered)
	current := iocontracts.TaskQuotaPlan{PlanVersion: -1}
	for _, path := range ordered {
		rows, err := shared.ReadParquet[iocontracts.TaskQuotaPlan](path)
		if err != nil {
			return iocontracts.TaskQuotaPlan{}, fmt.Errorf("read task quota plan %s: %w", path, err)
		}
		for _, row := range rows {
			if row.PlanVersion >= current.PlanVersion {
				current = row
			}
		}
	}
	if current.PlanVersion < 0 {
		return iocontracts.TaskQuotaPlan{}, fmt.Errorf("no task quota plan part holds a row")
	}
	return current, nil
}
