// Package validate_and_export_release implements 05 validate and export release.
//
// The walking skeleton exports under the skeleton validation mode: it enforces
// release-table validation, failure reconciliation, and graph_completeness,
// and reads no support table and no review ledger.
// The coverage and balance check evaluator, the absence ledger derivation, and
// the release report rows are implemented. The full-mode review gate over the
// three ledgers, and the owner's accepted-miss input, still land with P0-W6c.
package validate_and_export_release

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// ExporterVersion is the 05 exporter version.
const ExporterVersion = "1"

// Input is one 05 pass.
type Input struct {
	RunDir                string
	RunNumber             int
	Manifest              iocontracts.RunManifest
	Checks                shared.CheckPolicy
	Balance               shared.BalancePolicy
	PromptTemplateVersion string
	ExternalManifestPath  string
	ReleaseTableParts     []string
	// SelectionPath is the 03d ReleaseSelection. When set, the release table is
	// filtered to the selected task IDs, so a re-selection that drops tasks
	// cannot leave a stale earlier revision in the exported release.
	SelectionPath     string
	FailurePartPaths  []string
	CompletenessParts []string
	TargetLedgerPath  string
	// SupportTablePath is the run's support/support.parquet. PlanPartPaths names
	// the 03a plan parts it must match. The full validation mode reads both; the
	// skeleton mode reads neither.
	SupportTablePath string
	PlanPartPaths    []string
	// KnownMisses are the owner's accepted enforced misses. The report rows the
	// evaluator writes carry the measured counts; an enforced miss without an
	// entry here refuses the export.
	KnownMisses []iocontracts.KnownMiss
	// ReviewLedgerPath, ResidualLedgerPath, and AcceptedAbsencesPath are the
	// full-mode review-gate inputs. The first two are required in that mode; the
	// accepted-absence document is optional.
	ReviewLedgerPath       string
	ResidualLedgerPath     string
	AcceptedAbsencesPath   string
	ReleaseRoot            string
	ArtifactIdentitySHA256 iocontracts.Sha256
	GeneratorVersion       string
}

// Output is the written release.
type Output struct {
	ReleaseID          string
	ReleasePath        string
	ReleaseTableSHA256 iocontracts.Sha256
	TaskCount          int
	FailureCount       int
	// Advisories are non-blocking release-table findings. The run layer logs
	// them; they do not change the release rows or the manifest (DS-ADR-29).
	Advisories []string
}

// Run validates the release and writes it atomically.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	table, err := readReleaseTable(input.ReleaseTableParts)
	if err != nil {
		return Output{}, err
	}
	if input.SelectionPath != "" {
		table, err = filterReleaseTable(table, input.SelectionPath)
		if err != nil {
			return Output{}, err
		}
	}
	failures, err := mergeFailures(input.FailurePartPaths)
	if err != nil {
		return Output{}, err
	}
	completeness, err := readCompleteness(input.CompletenessParts)
	if err != nil {
		return Output{}, err
	}
	advisories, err := validateTable(table, completeness)
	if err != nil {
		return Output{}, err
	}
	if err := reconcile(input, table, failures); err != nil {
		return Output{}, err
	}
	supportTable, err := verifySupportTable(input)
	if err != nil {
		return Output{}, err
	}
	supportRows, err := readSupportRows(input)
	if err != nil {
		return Output{}, err
	}
	evaluation, err := EvaluateChecks(CheckInput{
		Table:        table,
		Support:      supportRows,
		Scope:        input.Manifest.ImplementationScope,
		Balance:      input.Balance,
		Policy:       input.Checks,
		Completeness: completeness,
		KnownMisses:  input.KnownMisses,
	})
	if err != nil {
		return Output{}, err
	}
	releaseID, err := releaseID(input)
	if err != nil {
		return Output{}, err
	}
	registry := familySplitRegistry(table)
	reviewGate := ReviewGateResult{}
	if input.Checks.EffectiveValidationMode() == shared.ValidationModeFull {
		reviewGate, err = evaluateFullReviewGate(input, releaseID, table, supportRows, failures, completeness)
		if err != nil {
			return Output{}, err
		}
	}
	releasePath := filepath.Join(input.ReleaseRoot, releaseID)
	staging := filepath.Join(input.ReleaseRoot, ".tmp-"+releaseID)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return Output{}, fmt.Errorf("create release staging directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(staging) }
	releaseFile := filepath.Join(staging, "release.parquet")
	if err := shared.WriteParquetPart(releaseFile, table, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem05ValidateAndExportRelease,
		ArtifactIdentitySHA256: input.ArtifactIdentitySHA256,
		SchemaVersion:          "cadqa-release-v1",
		GeneratorVersion:       input.GeneratorVersion,
		Complete:               true,
	}); err != nil {
		cleanup()
		return Output{}, err
	}
	tableHash, err := shared.SHA256File(releaseFile)
	if err != nil {
		cleanup()
		return Output{}, err
	}
	if err := shared.WriteParquetPart(filepath.Join(staging, "failures.parquet"), failures, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem05ValidateAndExportRelease,
		ArtifactIdentitySHA256: input.ArtifactIdentitySHA256,
		SchemaVersion:          "cadqa-failure-record-v1",
		GeneratorVersion:       input.GeneratorVersion,
		Complete:               true,
	}); err != nil {
		cleanup()
		return Output{}, err
	}
	registryFile := filepath.Join(staging, "family-split-registry.parquet")
	if err := shared.WriteParquetPart(registryFile, registry, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem05ValidateAndExportRelease,
		ArtifactIdentitySHA256: input.ArtifactIdentitySHA256,
		SchemaVersion:          FamilySplitRegistrySchemaVersion,
		GeneratorVersion:       input.GeneratorVersion,
		Complete:               true,
	}); err != nil {
		cleanup()
		return Output{}, err
	}
	registryHash, err := shared.SHA256File(registryFile)
	if err != nil {
		cleanup()
		return Output{}, err
	}
	if reviewGate.AbsenceLedgerPath != "" {
		if err := copyFile(reviewGate.AbsenceLedgerPath, filepath.Join(staging, "absence-ledger.parquet")); err != nil {
			cleanup()
			return Output{}, err
		}
	}
	if reviewGate.ReviewLedgerSHA256 != "" {
		if err := copyFile(input.ReviewLedgerPath, filepath.Join(staging, "review-ledger.parquet")); err != nil {
			cleanup()
			return Output{}, err
		}
		if err := copyFile(input.ResidualLedgerPath, filepath.Join(staging, "residual-ledger.parquet")); err != nil {
			cleanup()
			return Output{}, err
		}
	}
	if reviewGate.AcceptedAbsences != nil {
		if err := copyFile(input.AcceptedAbsencesPath, filepath.Join(staging, "accepted-absences.json")); err != nil {
			cleanup()
			return Output{}, err
		}
	}
	manifest, err := buildManifest(input, table, failures, completeness, releaseID, tableHash, supportTable, evaluation)
	if err != nil {
		cleanup()
		return Output{}, err
	}
	if reviewGate.AbsenceLedgerPath != "" {
		absenceLedgerHash, err := shared.SHA256File(filepath.Join(staging, "absence-ledger.parquet"))
		if err != nil {
			cleanup()
			return Output{}, err
		}
		absenceLedgerHashText := string(absenceLedgerHash)
		manifest.AbsenceLedgerSHA256 = &absenceLedgerHashText
	}
	if reviewGate.ReviewLedgerSHA256 != "" {
		reviewLedgerHashText := reviewGate.ReviewLedgerSHA256
		manifest.ReviewLedgerSHA256 = &reviewLedgerHashText
		residualLedgerHashText := reviewGate.ResidualLedgerSHA256
		manifest.ResidualLedgerSHA256 = &residualLedgerHashText
	}
	if reviewGate.AcceptedAbsences != nil {
		acceptedHashText := reviewGate.AcceptedAbsences.SHA256
		manifest.AcceptedAbsencesSHA256 = &acceptedHashText
		manifest.AcceptedAbsenceCount = len(reviewGate.AcceptedAbsences.Entries)
	}
	registryHashText := string(registryHash)
	manifest.FamilySplitRegistrySHA256 = &registryHashText
	if err := shared.WriteJSONAtomic(filepath.Join(staging, "manifest.json"), manifest); err != nil {
		cleanup()
		return Output{}, err
	}
	if err := os.WriteFile(filepath.Join(staging, "dataset-card.md"), []byte(datasetCard(manifest, table)), 0o644); err != nil {
		cleanup()
		return Output{}, err
	}
	if err := syncTree(staging); err != nil {
		cleanup()
		return Output{}, err
	}
	// The release id names the release inputs, not the rendered rows, so a plan
	// revision that selects a different set of tasks re-exports under the same
	// id. Replace the directory atomically when the bytes differ, and leave it
	// alone when they agree. The previous release stays visible until the new
	// one is durable, so a failed export leaves
	// `release/current` pointing at the last good release
	// (run-contract.md#10).
	previousPath := ""
	if existingHash, hashErr := shared.SHA256File(filepath.Join(releasePath, "release.parquet")); hashErr == nil {
		if existingHash == tableHash {
			cleanup()
			if err := replaceCurrent(input.ReleaseRoot, releaseID); err != nil {
				return Output{}, err
			}
			return Output{
				ReleaseID:          releaseID,
				ReleasePath:        releasePath,
				ReleaseTableSHA256: tableHash,
				TaskCount:          len(table),
				FailureCount:       len(failures),
			}, nil
		}
		previousPath = filepath.Join(input.ReleaseRoot, ".previous-"+releaseID)
		if err := os.RemoveAll(previousPath); err != nil {
			cleanup()
			return Output{}, err
		}
		if err := os.Rename(releasePath, previousPath); err != nil {
			cleanup()
			return Output{}, fmt.Errorf("move the previous release aside: %w", err)
		}
	}
	if err := os.Rename(staging, releasePath); err != nil {
		cleanup()
		if previousPath != "" {
			_ = os.Rename(previousPath, releasePath)
		}
		return Output{}, fmt.Errorf("rename release into place: %w", err)
	}
	if previousPath != "" {
		_ = os.RemoveAll(previousPath)
	}
	if err := replaceCurrent(input.ReleaseRoot, releaseID); err != nil {
		return Output{}, err
	}
	return Output{
		ReleaseID:          releaseID,
		ReleasePath:        releasePath,
		ReleaseTableSHA256: tableHash,
		TaskCount:          len(table),
		FailureCount:       len(failures),
		Advisories:         advisories,
	}, nil
}

// filterReleaseTable keeps the rows the 03d selection names. The release is a
// selected subset of the candidate pool, so a stale earlier revision for an
// unselected task must not reach the release table.
func filterReleaseTable(table iocontracts.ReleaseTable, selectionPath string) (iocontracts.ReleaseTable, error) {
	var selection iocontracts.ReleaseSelection
	if err := shared.ReadJSONFile(selectionPath, &selection); err != nil {
		return nil, fmt.Errorf("05: read the 03d release selection: %w", err)
	}
	selected := make(map[string]struct{}, len(selection.SelectedTaskIDs))
	for _, id := range selection.SelectedTaskIDs {
		selected[id] = struct{}{}
	}
	filtered := make(iocontracts.ReleaseTable, 0, len(selected))
	found := make(map[string]struct{}, len(selected))
	for _, row := range table {
		if _, ok := selected[row.TaskID]; !ok {
			continue
		}
		filtered = append(filtered, row)
		found[row.TaskID] = struct{}{}
	}
	if len(found) != len(selected) {
		missing := make([]string, 0, len(selected)-len(found))
		for id := range selected {
			if _, ok := found[id]; !ok {
				missing = append(missing, id)
			}
		}
		return nil, fmt.Errorf("05: the release table is missing %d selected task(s), first %s", len(missing), missing[0])
	}
	sort.Slice(filtered, func(left, right int) bool { return filtered[left].TaskID < filtered[right].TaskID })
	return filtered, nil
}

func readReleaseTable(paths []string) (iocontracts.ReleaseTable, error) {
	// 04 appends revision parts, so the same task_id may appear more than once.
	// The latest revision supersedes the earlier row; within one revision a
	// duplicate is a defect (run-contract.md §4.1).
	ordered := append([]string{}, paths...)
	shared.SortPartsByRevision(ordered)
	byTask := map[string]iocontracts.ReleaseRow{}
	seen := map[string]int{}
	for _, path := range ordered {
		revision, _ := shared.ParsePartRevision(path)
		rows, err := shared.ReadParquet[iocontracts.ReleaseRow](path)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if previous, duplicate := seen[row.TaskID]; duplicate && previous == revision.Sequence {
				return nil, fmt.Errorf("release table part %s repeats task_id %q in revision %d", path, row.TaskID, revision.Sequence)
			}
			seen[row.TaskID] = revision.Sequence
			byTask[row.TaskID] = row
		}
	}
	table := make(iocontracts.ReleaseTable, 0, len(byTask))
	for _, row := range byTask {
		table = append(table, row)
	}
	sort.Slice(table, func(left, right int) bool {
		return table[left].TaskID < table[right].TaskID
	})
	return table, nil
}

func readCompleteness(paths []string) ([]iocontracts.GraphCompletenessReport, error) {
	var reports []iocontracts.GraphCompletenessReport
	for _, path := range paths {
		rows, err := shared.ReadParquet[iocontracts.GraphCompletenessReport](path)
		if err != nil {
			return nil, err
		}
		reports = append(reports, rows...)
	}
	sort.Slice(reports, func(left, right int) bool {
		return reports[left].ProgramID < reports[right].ProgramID
	})
	return reports, nil
}

func releaseID(input Input) (string, error) {
	identity := struct {
		GeneratorVersion              string                          `json:"generator_version"`
		ImplementationScope           iocontracts.ImplementationScope `json:"implementation_scope"`
		ExternalDatasetManifestSHA256 iocontracts.Sha256              `json:"external_dataset_manifest_sha256"`
		BalancePolicySHA256           iocontracts.Sha256              `json:"balance_policy_sha256"`
		PromptTemplateVersion         string                          `json:"prompt_template_version"`
		PromptsYAMLSHA256             iocontracts.Sha256              `json:"prompts_yaml_sha256"`
		ReleaseSeed                   int64                           `json:"release_seed"`
	}{
		GeneratorVersion:              input.GeneratorVersion,
		ImplementationScope:           input.Manifest.ImplementationScope,
		ExternalDatasetManifestSHA256: externalManifestHash(input),
		BalancePolicySHA256:           input.Manifest.PolicyFiles.Balance.SHA256,
		PromptTemplateVersion:         input.PromptTemplateVersion,
		PromptsYAMLSHA256:             input.Manifest.PolicyFiles.Prompts.SHA256,
		ReleaseSeed:                   input.Manifest.ReleaseSeed,
	}
	hash, err := shared.SHA256Canonical(identity)
	if err != nil {
		return "", err
	}
	return "cadqarel:" + string(hash), nil
}

func externalManifestHash(input Input) iocontracts.Sha256 {
	manifest, err := readExternalManifest(input.ExternalManifestPath)
	if err != nil {
		return ""
	}
	hash, err := shared.ExternalDatasetManifestSHA256(manifest)
	if err != nil {
		return ""
	}
	return hash
}

func reconcile(input Input, table iocontracts.ReleaseTable, failures []shared.FailureRecord) error {
	pipelineStageRows := map[iocontracts.PipelineStageStem]int64{}
	for _, pipelineStage := range []iocontracts.PipelineStageStem{
		iocontracts.Stem01bSelectProgramPool,
		iocontracts.Stem01cFetchProgramPool,
		iocontracts.Stem01dNormalizePrograms,
		iocontracts.Stem02aExtractCadQueryAST,
		iocontracts.Stem02bExecuteCadQuery,
		iocontracts.Stem02cBuildCADGraph,
		iocontracts.Stem03bConstructTaskDefinitions,
		iocontracts.Stem04RenderPromptAndChoices,
	} {
		marker, err := shared.ReadPipelineStageMarker(input.RunDir, pipelineStage)
		if err != nil {
			return err
		}
		if marker == nil {
			return fmt.Errorf("pipeline stage %s has no completion marker", pipelineStage)
		}
		pipelineStageRows[pipelineStage] = marker.RowCount
	}
	// The program chain ends at 02c: each pipeline stage enters programs and leaves
	// programs or a failure row. It enters at 01b's selected active set, not at
	// 01c's fetched pool: 01c also fetches the reserve rows, which 01d neither
	// normalizes nor graphs until 03c promotes one (01c-fetch-program-pool.md).
	// Anchoring on 01c made every policy with a reserve range fail reconciliation.
	programChain := []iocontracts.PipelineStageStem{
		iocontracts.Stem01dNormalizePrograms,
		iocontracts.Stem02aExtractCadQueryAST,
		iocontracts.Stem02bExecuteCadQuery,
		iocontracts.Stem02cBuildCADGraph,
	}
	previous := pipelineStageRows[iocontracts.Stem01bSelectProgramPool]
	for _, pipelineStage := range programChain {
		recordedFailures := countFailuresAt(failures, pipelineStage)
		if pipelineStageRows[pipelineStage]+int64(recordedFailures) != previous {
			return fmt.Errorf(
				"failure reconciliation at %s: %d entered, %d left, %d recorded",
				pipelineStage, previous, pipelineStageRows[pipelineStage], recordedFailures,
			)
		}
		previous = pipelineStageRows[pipelineStage]
	}
	// 03b is the program-to-task boundary. Its marker counts accepted
	// definitions, and its failure rows count rejected construction attempts,
	// so neither is subtracted from the entering program count. The task chain
	// starts at 03b and runs through 04 to the exported table.
	taskRows := pipelineStageRows[iocontracts.Stem03bConstructTaskDefinitions]
	renderFailures := countFailuresAt(failures, iocontracts.Stem04RenderPromptAndChoices)
	rendered := pipelineStageRows[iocontracts.Stem04RenderPromptAndChoices] + int64(renderFailures)
	if input.SelectionPath != "" {
		// 03d selects a release subset from the accepted candidate pool, so
		// rendered rows reconcile against the selection, not the whole pool.
		var selection iocontracts.ReleaseSelection
		if err := shared.ReadJSONFile(input.SelectionPath, &selection); err != nil {
			return fmt.Errorf("05: read the 03d release selection: %w", err)
		}
		if int64(len(selection.SelectedTaskIDs)) != rendered {
			return fmt.Errorf(
				"task reconciliation at %s: %d selected, %d rendered, %d recorded",
				iocontracts.Stem04RenderPromptAndChoices, len(selection.SelectedTaskIDs), rendered, renderFailures,
			)
		}
	} else if rendered != taskRows {
		return fmt.Errorf(
			"task reconciliation at %s: %d constructed, %d rendered, %d recorded",
			iocontracts.Stem04RenderPromptAndChoices, taskRows, rendered, renderFailures,
		)
	}
	if int64(len(table)) != pipelineStageRows[iocontracts.Stem04RenderPromptAndChoices] {
		return fmt.Errorf(
			"release has %d tasks, 04 rendered %d",
			len(table), pipelineStageRows[iocontracts.Stem04RenderPromptAndChoices],
		)
	}
	return nil
}

func countFailuresAt(failures []shared.FailureRecord, pipelineStage iocontracts.PipelineStageStem) int {
	count := 0
	for _, failure := range failures {
		if string(failure.PipelineStage) == pipelineStageFailureName(pipelineStage) {
			count++
		}
	}
	return count
}

func pipelineStageFailureName(pipelineStage iocontracts.PipelineStageStem) string {
	switch pipelineStage {
	case iocontracts.Stem01dNormalizePrograms:
		return string(iocontracts.PipelineStage01dNormalizePrograms)
	case iocontracts.Stem02aExtractCadQueryAST:
		return string(iocontracts.PipelineStage02aExtractCadqueryAst)
	case iocontracts.Stem02bExecuteCadQuery:
		return string(iocontracts.PipelineStage02bExecuteCadquery)
	case iocontracts.Stem02cBuildCADGraph:
		return string(iocontracts.PipelineStage02cBuildCadGraph)
	case iocontracts.Stem03bConstructTaskDefinitions:
		return string(iocontracts.PipelineStage03bConstructTaskDefinitions)
	default:
		return ""
	}
}

func replaceCurrent(root, releaseID string) error {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	temporary := filepath.Join(root, ".current.tmp")
	_ = os.Remove(temporary)
	if err := os.Symlink(releaseID, temporary); err != nil {
		return fmt.Errorf("create release/current symlink: %w", err)
	}
	if err := os.Rename(temporary, filepath.Join(root, "current")); err != nil {
		_ = os.Remove(temporary)
		return fmt.Errorf("replace release/current: %w", err)
	}
	return nil
}

func syncTree(directory string) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		handle, err := os.Open(filepath.Join(directory, entry.Name()))
		if err != nil {
			return err
		}
		if err := handle.Sync(); err != nil {
			handle.Close()
			return err
		}
		handle.Close()
	}
	handle, err := os.Open(directory)
	if err != nil {
		return err
	}
	defer handle.Close()
	return handle.Sync()
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }
