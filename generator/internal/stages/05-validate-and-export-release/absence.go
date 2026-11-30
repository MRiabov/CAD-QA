package validate_and_export_release

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// AbsenceLedgerSchemaVersion is the absence ledger Parquet schema version.
const AbsenceLedgerSchemaVersion = "cadqa-absence-ledger-v1"

// absenceProgramStages are the program-unit pipeline stages, so a
// failure row at one of them is a rejected program. A `03b` failure is a
// rejected task and is accounted for by the deficit ledger, not by a program
// row.
var absenceProgramStages = map[iocontracts.PipelineStage]bool{
	iocontracts.PipelineStage01dNormalizePrograms:  true,
	iocontracts.PipelineStage02aExtractCadqueryAst: true,
	iocontracts.PipelineStage02bExecuteCadquery:    true,
	iocontracts.PipelineStage02cBuildCadGraph:      true,
}

// relationCell is one relation identity read from a completeness report.
type relationCell struct {
	RelationKind iocontracts.RelationType
	Subject      iocontracts.CADGraphEntityType
	Object       iocontracts.CADGraphEntityType
}

// measurementCell is one measurement identity read from a completeness report.
type measurementCell struct {
	Subject         iocontracts.CADGraphEntityType
	MeasurementKind iocontracts.MeasurementType
}

// AbsenceInput is the artifact set one absence derivation reads.
type AbsenceInput struct {
	RunID     string
	ReleaseID string
	Failures  []shared.FailureRecord
	Reports   []iocontracts.GraphCompletenessReport
	Deficit   *iocontracts.DeficitLedger
}

// AbsenceBlockKind is why the absence ledger blocks the export.
type AbsenceBlockKind string

const (
	// AbsenceBlockCapability means a declared capability cell has no accepted
	// graph. The row blocks by its existence.
	AbsenceBlockCapability AbsenceBlockKind = "capability_absent"
	// AbsenceBlockExtractorGap means an absent program or capacity carries the
	// extractor_gap disposition.
	AbsenceBlockExtractorGap AbsenceBlockKind = "extractor_gap"
	// AbsenceBlockDuplicateProgram means one pipeline stage rejected one program
	// more than once, so the ledger cannot choose a disposition.
	AbsenceBlockDuplicateProgram AbsenceBlockKind = "duplicate_program_failure"
	// AbsenceBlockMissingIdentity means a program failure row has no input hash,
	// so the contract's subject identity cannot be built.
	AbsenceBlockMissingIdentity AbsenceBlockKind = "missing_identity"
)

// AbsenceBlocker is one reason the absence ledger blocks the export.
type AbsenceBlocker struct {
	BlockKind       AbsenceBlockKind
	PipelineStage   iocontracts.PipelineStage
	SubjectKind     iocontracts.AbsenceSubjectKind
	SubjectIdentity string
	Detail          string
}

// AbsenceLedger is the derived row set and the review gate result.
type AbsenceLedger struct {
	Rows     []iocontracts.AbsenceLedgerRow
	Blockers []AbsenceBlocker
}

// Blocked reports whether the ledger blocks the export.
func (l AbsenceLedger) Blocked() bool {
	return len(l.Blockers) > 0
}

// Summary names the blockers for an error message or a log line.
func (l AbsenceLedger) Summary() string {
	if len(l.Blockers) == 0 {
		return "no blockers"
	}
	lines := make([]string, 0, len(l.Blockers))
	for _, blocker := range l.Blockers {
		lines = append(lines, fmt.Sprintf("%s %s (%s)", blocker.BlockKind, blocker.SubjectIdentity, blocker.Detail))
	}
	return strings.Join(lines, "; ")
}

// DeriveAbsenceLedger builds the dataset release absence ledger from the failure
// partitions, the GraphCompletenessReport set, and the deficit ledger. It is
// exhaustive, not sampled: one row per absent subject, keyed
// (pipeline_stage, subject_kind, subject_identity). A nil deficit ledger means
// the run has no task layer; it contributes no capacity rows.
func DeriveAbsenceLedger(input AbsenceInput) (AbsenceLedger, error) {
	if input.RunID == "" {
		return AbsenceLedger{}, fmt.Errorf("absence ledger: run_id is empty")
	}
	if input.ReleaseID == "" {
		return AbsenceLedger{}, fmt.Errorf("absence ledger: release_id is empty")
	}
	ledger := AbsenceLedger{}
	seenProgram := map[string]shared.FailureRecord{}
	for _, failure := range input.Failures {
		if !absenceProgramStages[failure.PipelineStage] {
			continue
		}
		identity, err := programSubjectIdentity(failure)
		if err != nil {
			ledger.Blockers = append(ledger.Blockers, AbsenceBlocker{
				BlockKind:       AbsenceBlockMissingIdentity,
				PipelineStage:   failure.PipelineStage,
				SubjectKind:     iocontracts.AbsenceProgram,
				SubjectIdentity: failure.ProgramID,
				Detail:          err.Error(),
			})
			continue
		}
		pipelineStageKey := string(failure.PipelineStage) + "\x00" + failure.ProgramID
		if previous, duplicate := seenProgram[pipelineStageKey]; duplicate {
			if previous.ReasonCode != failure.ReasonCode || previous.Disposition != failure.Disposition {
				ledger.Blockers = append(ledger.Blockers, AbsenceBlocker{
					BlockKind:       AbsenceBlockDuplicateProgram,
					PipelineStage:   failure.PipelineStage,
					SubjectKind:     iocontracts.AbsenceProgram,
					SubjectIdentity: identity,
					Detail: fmt.Sprintf(
						"%s rejected the program with %s/%s and %s/%s",
						failure.PipelineStage,
						previous.ReasonCode, previous.Disposition,
						failure.ReasonCode, failure.Disposition,
					),
				})
			}
			continue
		}
		seenProgram[pipelineStageKey] = failure
		row, err := programAbsenceRow(input, failure, identity)
		if err != nil {
			return AbsenceLedger{}, err
		}
		ledger.Rows = append(ledger.Rows, row)
	}

	capabilityRows, blockers, err := capabilityAbsenceRows(input)
	if err != nil {
		return AbsenceLedger{}, err
	}
	ledger.Rows = append(ledger.Rows, capabilityRows...)
	ledger.Blockers = append(ledger.Blockers, blockers...)

	capacityRows, err := deficitAbsenceRows(input)
	if err != nil {
		return AbsenceLedger{}, err
	}
	ledger.Rows = append(ledger.Rows, capacityRows...)

	sort.Slice(ledger.Rows, func(left, right int) bool {
		if ledger.Rows[left].PipelineStage != ledger.Rows[right].PipelineStage {
			return ledger.Rows[left].PipelineStage < ledger.Rows[right].PipelineStage
		}
		if ledger.Rows[left].SubjectKind != ledger.Rows[right].SubjectKind {
			return ledger.Rows[left].SubjectKind < ledger.Rows[right].SubjectKind
		}
		return ledger.Rows[left].SubjectIdentity < ledger.Rows[right].SubjectIdentity
	})
	for _, row := range ledger.Rows {
		if row.Disposition != nil && *row.Disposition == iocontracts.FailureDispositionExtractorGap {
			ledger.Blockers = append(ledger.Blockers, AbsenceBlocker{
				BlockKind:       AbsenceBlockExtractorGap,
				PipelineStage:   row.PipelineStage,
				SubjectKind:     row.SubjectKind,
				SubjectIdentity: row.SubjectIdentity,
				Detail:          "upstream disposition is extractor_gap",
			})
		}
	}
	sort.Slice(ledger.Blockers, func(left, right int) bool {
		if ledger.Blockers[left].BlockKind != ledger.Blockers[right].BlockKind {
			return ledger.Blockers[left].BlockKind < ledger.Blockers[right].BlockKind
		}
		return ledger.Blockers[left].SubjectIdentity < ledger.Blockers[right].SubjectIdentity
	})
	return ledger, nil
}

func programSubjectIdentity(failure shared.FailureRecord) (string, error) {
	if failure.InputSHA256 == nil || *failure.InputSHA256 == "" {
		return "", fmt.Errorf("program failure at %s has no input_sha256", failure.PipelineStage)
	}
	return fmt.Sprintf("program:%s@%s", failure.ProgramID, *failure.InputSHA256), nil
}

func programAbsenceRow(input AbsenceInput, failure shared.FailureRecord, identity string) (iocontracts.AbsenceLedgerRow, error) {
	if failure.Disposition == "" {
		return iocontracts.AbsenceLedgerRow{}, fmt.Errorf("absence ledger: program %s at %s has no disposition", failure.ProgramID, failure.PipelineStage)
	}
	ledgerID, err := absenceLedgerID(failure.PipelineStage, iocontracts.AbsenceProgram, identity)
	if err != nil {
		return iocontracts.AbsenceLedgerRow{}, err
	}
	reason := failure.ReasonCode
	disposition := failure.Disposition
	return iocontracts.AbsenceLedgerRow{
		LedgerID:        ledgerID,
		RunID:           input.RunID,
		ReleaseID:       input.ReleaseID,
		PipelineStage:   failure.PipelineStage,
		SubjectKind:     iocontracts.AbsenceProgram,
		SubjectIdentity: identity,
		ReasonCode:      &reason,
		Disposition:     &disposition,
		Evidence:        "failure:" + failure.FailureID.String(),
	}, nil
}

// capabilityAbsenceRows derives one row per declared must-extract cell that no
// accepted graph realizes. A report set that does not carry a declared cell is a
// contract gap, not an absence: it is returned as an error so the report is
// fixed instead of the cell being reported missing from the pool.
func capabilityAbsenceRows(input AbsenceInput) ([]iocontracts.AbsenceLedgerRow, []AbsenceBlocker, error) {
	if len(input.Reports) == 0 {
		return nil, nil, fmt.Errorf("absence ledger: no GraphCompletenessReport to derive capability cells from")
	}
	entities := map[iocontracts.CADGraphEntityType]int64{}
	relations := map[relationCell]int64{}
	measurements := map[measurementCell]int64{}
	for _, report := range input.Reports {
		for _, row := range report.EntityRows {
			entities[row.EntityType] = maxCount(entities[row.EntityType], row.ActualCount)
		}
		for _, row := range report.Rows {
			cell := relationCell{RelationKind: row.RelationKind, Subject: row.SubjectKind, Object: row.ObjectKind}
			relations[cell] = maxCount(relations[cell], row.ActualCount)
		}
		for _, row := range report.MeasurementRows {
			cell := measurementCell{Subject: row.SubjectKind, MeasurementKind: row.MeasurementKind}
			measurements[cell] = maxCount(measurements[cell], row.ActualCount)
		}
	}
	rows := []iocontracts.AbsenceLedgerRow{}
	blockers := []AbsenceBlocker{}
	for _, capability := range MustExtractCapabilities() {
		switch capability.CellKind {
		case CapabilityDerived:
			continue
		case CapabilityEntity:
			count, ok := entities[*capability.EntityKind]
			if !ok {
				return nil, nil, fmt.Errorf("absence ledger: report set carries no row for %s", capability.Cell)
			}
			if count > 0 {
				continue
			}
		case CapabilityRelation:
			count, ok := relations[relationCell{RelationKind: *capability.RelationKind, Subject: *capability.SubjectKind, Object: *capability.ObjectKind}]
			if !ok {
				return nil, nil, fmt.Errorf("absence ledger: report set carries no row for %s", capability.Cell)
			}
			if count > 0 {
				continue
			}
		case CapabilityMeasurement:
			count, ok := measurements[measurementCell{Subject: *capability.SubjectKind, MeasurementKind: *capability.MeasurementKind}]
			if !ok {
				return nil, nil, fmt.Errorf("absence ledger: report set carries no row for %s", capability.Cell)
			}
			if count > 0 {
				continue
			}
		default:
			return nil, nil, fmt.Errorf("absence ledger: unknown capability cell kind %q", capability.CellKind)
		}
		identity := "extraction:" + capability.Cell
		ledgerID, err := absenceLedgerID(iocontracts.PipelineStage02cBuildCadGraph, iocontracts.AbsenceCapability, identity)
		if err != nil {
			return nil, nil, err
		}
		rows = append(rows, iocontracts.AbsenceLedgerRow{
			LedgerID:        ledgerID,
			RunID:           input.RunID,
			ReleaseID:       input.ReleaseID,
			PipelineStage:   iocontracts.PipelineStage02cBuildCadGraph,
			SubjectKind:     iocontracts.AbsenceCapability,
			SubjectIdentity: identity,
			Evidence:        "completeness:" + capability.Cell,
		})
		blockers = append(blockers, AbsenceBlocker{
			BlockKind:       AbsenceBlockCapability,
			PipelineStage:   iocontracts.PipelineStage02cBuildCadGraph,
			SubjectKind:     iocontracts.AbsenceCapability,
			SubjectIdentity: identity,
			Detail:          "no accepted graph realizes the cell",
		})
	}
	return rows, blockers, nil
}

// deficitAbsenceRows derives one row per quota target whose deficit remains. A
// capacity deficit is a `capacity_deficit`; every other class is a task-shape
// capability deficit, which is why its identity carries the class.
func deficitAbsenceRows(input AbsenceInput) ([]iocontracts.AbsenceLedgerRow, error) {
	if input.Deficit == nil {
		return nil, nil
	}
	rows := []iocontracts.AbsenceLedgerRow{}
	for _, entry := range input.Deficit.Entries {
		if entry.RemainingCount <= 0 {
			continue
		}
		family := "unassigned"
		if entry.CadevolveProgramFamilyID != nil {
			family = *entry.CadevolveProgramFamilyID
		}
		quotaTarget := fmt.Sprintf("%s=%s", entry.QuotaTarget.QuotaDimension, entry.QuotaTarget.DimensionValue)
		step := entry.QuotaTarget.TaskReasoningStepCount
		classText := "unclassified"
		if entry.DeficitClass != nil {
			classText = string(*entry.DeficitClass)
		}
		subjectKind := iocontracts.AbsenceCapability
		identity := fmt.Sprintf("capability:%s@%s@%d@%s", quotaTarget, family, step, classText)
		if entry.DeficitClass != nil && *entry.DeficitClass == iocontracts.DeficitCapacity {
			subjectKind = iocontracts.AbsenceCapacity
			identity = fmt.Sprintf("capacity:%s@%s@%d", quotaTarget, family, step)
		}
		ledgerID, err := absenceLedgerID(iocontracts.PipelineStage03bConstructTaskDefinitions, subjectKind, identity)
		if err != nil {
			return nil, err
		}
		row := iocontracts.AbsenceLedgerRow{
			LedgerID:        ledgerID,
			RunID:           input.RunID,
			ReleaseID:       input.ReleaseID,
			PipelineStage:   iocontracts.PipelineStage03bConstructTaskDefinitions,
			SubjectKind:     subjectKind,
			SubjectIdentity: identity,
			DeficitClass:    entry.DeficitClass,
			Evidence:        "deficit:" + identity[strings.IndexByte(identity, ':')+1:],
		}
		if entry.AllocationDetail != nil {
			detail := string(*entry.AllocationDetail)
			row.ReasonCode = &detail
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func absenceLedgerID(pipelineStage iocontracts.PipelineStage, subjectKind iocontracts.AbsenceSubjectKind, identity string) (uuid.UUID, error) {
	payload, err := shared.CanonicalJSON(struct {
		PipelineStage   iocontracts.PipelineStage      `json:"pipeline_stage"`
		SubjectKind     iocontracts.AbsenceSubjectKind `json:"subject_kind"`
		SubjectIdentity string                         `json:"subject_identity"`
	}{
		PipelineStage:   pipelineStage,
		SubjectKind:     subjectKind,
		SubjectIdentity: identity,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return uuid.NewSHA1(iocontracts.DatasetReviewLedgerNamespace, payload), nil
}

// deriveAndWriteAbsenceLedger derives the ledger for one full-mode export and
// writes it into the `05` pipeline-stage directory before the review gate runs.
// It returns the ledger and its path; a blocked ledger is not an error here,
// because the review gate applies the owner's accepted-absence document first.
// The ledger is written even when it blocks, so the dataset browser can show
// why the export stopped.
func deriveAndWriteAbsenceLedger(
	input Input,
	releaseID string,
	failures []shared.FailureRecord,
	reports []iocontracts.GraphCompletenessReport,
) (AbsenceLedger, string, error) {
	deficit, err := readDeficitLedger(input.DeficitLedgerPath)
	if err != nil {
		return AbsenceLedger{}, "", err
	}
	ledger, err := DeriveAbsenceLedger(AbsenceInput{
		RunID:     input.Manifest.RunID,
		ReleaseID: releaseID,
		Failures:  failures,
		Reports:   reports,
		Deficit:   deficit,
	})
	if err != nil {
		return AbsenceLedger{}, "", err
	}
	path := filepath.Join(
		shared.PipelineStageDirectory(input.RunDir, iocontracts.Stem05ValidateAndExportRelease),
		"absence-ledger.parquet",
	)
	if err := WriteAbsenceLedger(path, ledger.Rows, input.ArtifactIdentitySHA256, input.GeneratorVersion); err != nil {
		return AbsenceLedger{}, "", err
	}
	return ledger, path, nil
}

// WriteAbsenceLedger writes the derived absence rows as one Parquet part.
func WriteAbsenceLedger(path string, rows []iocontracts.AbsenceLedgerRow, identity iocontracts.Sha256, generatorVersion string) error {
	return shared.WriteParquetPart(path, rows, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem05ValidateAndExportRelease,
		ArtifactIdentitySHA256: identity,
		SchemaVersion:          AbsenceLedgerSchemaVersion,
		GeneratorVersion:       generatorVersion,
		Complete:               true,
	})
}

func readDeficitLedger(path string) (*iocontracts.DeficitLedger, error) {
	if path == "" {
		return nil, fmt.Errorf("05: the full validation mode requires the 03b deficit ledger")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read deficit ledger: %w", err)
	}
	var ledger iocontracts.DeficitLedger
	if err := shared.UnmarshalJSONStrict(data, &ledger); err != nil {
		return nil, fmt.Errorf("decode deficit ledger: %w", err)
	}
	return &ledger, nil
}

func copyFile(fromPath, toPath string) error {
	data, err := os.ReadFile(fromPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", fromPath, err)
	}
	if err := os.WriteFile(toPath, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", toPath, err)
	}
	return nil
}

func maxCount(current, candidate int64) int64 {
	if candidate > current {
		return candidate
	}
	return current
}
