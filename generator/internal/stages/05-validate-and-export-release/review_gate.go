package validate_and_export_release

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// reviewNoClue is the pseudo clue type a row with no clue contributes to the
// review matrix. It needs no clue-type support row (05-validate-and-export-release.md#review-gate).
const reviewNoClue = "none"

// reviewTierTarget is the 6-10 tier target: at least this many tasks with a
// current pass per tier, or every task when the tier is smaller.
const reviewTierTarget = 30

// reviewFirstTieredStep is the first step count measured by task count rather
// than by the cell matrix.
const reviewFirstTieredStep = 6

// AcceptedAbsenceInput is the owner's accepted-absence document named by
// --accepted-absences. The key is the derived absence ledger identity.
type AcceptedAbsenceInput struct {
	AcceptedAbsences []AcceptedAbsence `json:"accepted_absences"`
}

// AcceptedAbsence is one accepted extractor_gap ledger identity.
type AcceptedAbsence struct {
	PipelineStage   iocontracts.PipelineStage      `json:"pipeline_stage"`
	SubjectKind     iocontracts.AbsenceSubjectKind `json:"subject_kind"`
	SubjectIdentity string                         `json:"subject_identity"`
	Reason          string                         `json:"reason"`
	Owner           string                         `json:"owner"`
}

// AcceptedAbsenceDocument is the validated document and its file hash.
type AcceptedAbsenceDocument struct {
	Entries []AcceptedAbsence
	SHA256  string
}

// absenceKey is the ledger identity the accepted-absence document keys on.
type absenceKey struct {
	PipelineStage   iocontracts.PipelineStage
	SubjectKind     iocontracts.AbsenceSubjectKind
	SubjectIdentity string
}

// ReviewGateResult is the review-gate provenance copied into the release.
type ReviewGateResult struct {
	ReviewLedgerSHA256   string
	ResidualLedgerSHA256 string
	AbsenceLedgerPath    string
	AcceptedAbsences     *AcceptedAbsenceDocument
}

// evaluateFullReviewGate derives the absence ledger, applies the owner's
// accepted-absence document, and checks the three full-mode review gates. The
// absence ledger is written before the gates run, so a blocked export still
// leaves it for the dataset browser.
//
// A policy that sets review_gate: skipped still derives and writes the absence
// ledger, because it is a derived view the browser reads, but it holds none of
// the three gates: it does not read the task review or geometry residual ledger
// and the derived absence ledger does not block. That is the declared bootstrap
// a fresh dev sample needs; a release policy leaves the review gate required.
func evaluateFullReviewGate(
	input Input,
	releaseID string,
	table iocontracts.ReleaseTable,
	supportRows []iocontracts.TaskReasoningStepSupportRow,
	failures []shared.FailureRecord,
	reports []iocontracts.GraphCompletenessReport,
) (ReviewGateResult, error) {
	absenceLedger, absencePath, err := deriveAndWriteAbsenceLedger(input, releaseID, failures, reports)
	if err != nil {
		return ReviewGateResult{}, err
	}
	if input.Checks.EffectiveReviewGate() == shared.ReviewGateSkipped {
		if input.AcceptedAbsencesPath != "" {
			return ReviewGateResult{}, fmt.Errorf(
				"05: review_gate is skipped but --accepted-absences names %s",
				input.AcceptedAbsencesPath,
			)
		}
		return ReviewGateResult{AbsenceLedgerPath: absencePath}, nil
	}
	accepted, err := loadAcceptedAbsenceDocument(input.AcceptedAbsencesPath)
	if err != nil {
		return ReviewGateResult{}, err
	}
	waived, err := applyAcceptedAbsences(absenceLedger, accepted)
	if err != nil {
		return ReviewGateResult{}, err
	}
	if waived.Blocked() {
		return ReviewGateResult{}, fmt.Errorf("05: the dataset release absence ledger blocks the export: %s", waived.Summary())
	}
	reviewHash, err := evaluateTaskReviewGate(input.ReviewLedgerPath, table, supportRows)
	if err != nil {
		return ReviewGateResult{}, err
	}
	residualHash, err := evaluateResidualLedger(input.ResidualLedgerPath, input.Manifest.RunID, releaseID, table)
	if err != nil {
		return ReviewGateResult{}, err
	}
	return ReviewGateResult{
		ReviewLedgerSHA256:   reviewHash,
		ResidualLedgerSHA256: residualHash,
		AbsenceLedgerPath:    absencePath,
		AcceptedAbsences:     accepted,
	}, nil
}

// loadAcceptedAbsenceDocument reads and validates the optional control document.
// A nil result means no document was supplied.
func loadAcceptedAbsenceDocument(path string) (*AcceptedAbsenceDocument, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read accepted absences %s: %w", path, err)
	}
	var input AcceptedAbsenceInput
	if err := shared.UnmarshalJSONStrict(data, &input); err != nil {
		return nil, fmt.Errorf("decode accepted absences %s: %w", path, err)
	}
	seen := map[absenceKey]bool{}
	for index, entry := range input.AcceptedAbsences {
		if err := entry.validate(); err != nil {
			return nil, fmt.Errorf("accepted_absences[%d]: %w", index, err)
		}
		key := entry.key()
		if seen[key] {
			return nil, fmt.Errorf("accepted_absences[%d]: key repeats an earlier entry", index)
		}
		seen[key] = true
		input.AcceptedAbsences[index] = entry
	}
	hash := shared.SHA256Bytes(data)
	return &AcceptedAbsenceDocument{Entries: input.AcceptedAbsences, SHA256: string(hash)}, nil
}

func (entry AcceptedAbsence) key() absenceKey {
	return absenceKey{
		PipelineStage:   entry.PipelineStage,
		SubjectKind:     entry.SubjectKind,
		SubjectIdentity: entry.SubjectIdentity,
	}
}

func (entry AcceptedAbsence) validate() error {
	if entry.PipelineStage == "" {
		return fmt.Errorf("pipeline_stage is empty")
	}
	if entry.SubjectKind == "" {
		return fmt.Errorf("subject_kind is empty")
	}
	if strings.TrimSpace(entry.SubjectIdentity) == "" {
		return fmt.Errorf("subject_identity is empty")
	}
	if strings.TrimSpace(entry.Reason) == "" {
		return fmt.Errorf("reason is empty")
	}
	if strings.TrimSpace(entry.Owner) == "" {
		return fmt.Errorf("owner is empty")
	}
	return nil
}

// applyAcceptedAbsences removes the blocker of every accepted extractor_gap row.
// An entry that matches no row, or a row that is not an extractor_gap, is an
// input error: the document cannot accept a capability, duplicate-program, or
// missing-identity row. The row itself stays in the ledger.
func applyAcceptedAbsences(ledger AbsenceLedger, document *AcceptedAbsenceDocument) (AbsenceLedger, error) {
	if document == nil || len(document.Entries) == 0 {
		return ledger, nil
	}
	rows := make(map[absenceKey]iocontracts.AbsenceLedgerRow, len(ledger.Rows))
	for _, row := range ledger.Rows {
		rows[absenceKey{
			PipelineStage:   row.PipelineStage,
			SubjectKind:     row.SubjectKind,
			SubjectIdentity: row.SubjectIdentity,
		}] = row
	}
	accepted := map[absenceKey]bool{}
	for index, entry := range document.Entries {
		key := entry.key()
		row, ok := rows[key]
		if !ok {
			return AbsenceLedger{}, fmt.Errorf("accepted_absences[%d]: matches no derived absence row", index)
		}
		if row.SubjectKind == iocontracts.AbsenceCapability {
			return AbsenceLedger{}, fmt.Errorf("accepted_absences[%d]: a capability row is never acceptable", index)
		}
		if row.Disposition == nil || *row.Disposition != iocontracts.FailureDispositionExtractorGap {
			return AbsenceLedger{}, fmt.Errorf(
				"accepted_absences[%d]: row %s does not carry the extractor_gap disposition",
				index, row.SubjectIdentity,
			)
		}
		accepted[key] = true
	}
	blockers := make([]AbsenceBlocker, 0, len(ledger.Blockers))
	for _, blocker := range ledger.Blockers {
		if blocker.BlockKind == AbsenceBlockExtractorGap && accepted[absenceKey{
			PipelineStage:   blocker.PipelineStage,
			SubjectKind:     blocker.SubjectKind,
			SubjectIdentity: blocker.SubjectIdentity,
		}] {
			continue
		}
		blockers = append(blockers, blocker)
	}
	ledger.Blockers = blockers
	return ledger, nil
}

// reviewKey is one task review ledger key.
type reviewKey struct {
	TaskID           string
	DefinitionSHA256 string
	PromptSHA256     string
}

// reviewCellKey is one required review cell.
type reviewCellKey struct {
	Step          int
	ClueType      string
	AnswerMeaning string
	AnswerFormat  string
}

func (key reviewCellKey) String() string {
	return fmt.Sprintf(
		"step_%d/%s/%s/%s",
		key.Step, key.ClueType, key.AnswerMeaning, key.AnswerFormat,
	)
}

// evaluateTaskReviewGate requires a current pass for every required cell and
// blocks a defect whose key still matches a release row. It returns the review
// ledger file hash.
func evaluateTaskReviewGate(
	path string,
	table iocontracts.ReleaseTable,
	supportRows []iocontracts.TaskReasoningStepSupportRow,
) (string, error) {
	if path == "" {
		return "", fmt.Errorf("05: the full validation mode requires the task review ledger")
	}
	reviews, err := shared.ReadParquet[iocontracts.TaskReviewLedgerRow](path)
	if err != nil {
		return "", fmt.Errorf("read task review ledger: %w", err)
	}
	hash, err := shared.SHA256File(path)
	if err != nil {
		return "", fmt.Errorf("hash task review ledger: %w", err)
	}
	latest := latestReviews(reviews)
	passing := map[string]bool{}
	defects := []string{}
	for _, row := range table {
		review, ok := latest[reviewKey{
			TaskID:           row.TaskID,
			DefinitionSHA256: row.DefinitionSHA256,
			PromptSHA256:     row.PromptSHA256,
		}]
		if !ok {
			continue
		}
		switch review.Verdict {
		case iocontracts.TaskReviewPass:
			passing[row.TaskID] = true
		case iocontracts.TaskReviewDefect:
			defects = append(defects, row.TaskID)
		}
	}
	missing, tierGaps := uncoveredReviewCells(table, supportRows, passing)
	sort.Strings(defects)
	sort.Strings(missing)
	sort.Strings(tierGaps)
	if len(defects) > 0 || len(missing) > 0 || len(tierGaps) > 0 {
		parts := []string{}
		if len(missing) > 0 {
			parts = append(parts, "missing pass for "+strings.Join(missing, ", "))
		}
		if len(tierGaps) > 0 {
			parts = append(parts, "6-10 tier short: "+strings.Join(tierGaps, ", "))
		}
		if len(defects) > 0 {
			parts = append(parts, "defect verdict for "+strings.Join(defects, ", "))
		}
		return "", fmt.Errorf("05: the dataset release task review ledger blocks the export: %s", strings.Join(parts, "; "))
	}
	return string(hash), nil
}

// latestReviews keeps the last row per review key. The ledger is append-only,
// so file order is the append order and the last row supersedes an earlier
// verdict for the same key. This mirrors the dataset browser's ReviewStore.
func latestReviews(rows []iocontracts.TaskReviewLedgerRow) map[reviewKey]iocontracts.TaskReviewLedgerRow {
	latest := make(map[reviewKey]iocontracts.TaskReviewLedgerRow, len(rows))
	for _, row := range rows {
		latest[reviewKey{
			TaskID:           row.TaskID,
			DefinitionSHA256: string(row.DefinitionSHA256),
			PromptSHA256:     string(row.PromptSHA256),
		}] = row
	}
	return latest
}

// uncoveredReviewCells reports the required cells with no current pass and the
// 6-10 tiers below their task target. A cell is required when the support table
// supports its answer meaning, answer format, and clue type (or the row has no
// clue) at that step count and at least one release row is in it.
func uncoveredReviewCells(
	table iocontracts.ReleaseTable,
	supportRows []iocontracts.TaskReasoningStepSupportRow,
	passing map[string]bool,
) ([]string, []string) {
	supported := map[string]bool{}
	for _, row := range supportRows {
		if !row.Supported {
			continue
		}
		supported[supportKey(
			row.Dimension,
			row.Value,
			int(row.TaskReasoningStepCount),
		)] = true
	}
	cellTasks := map[reviewCellKey]map[string]bool{}
	cellPass := map[reviewCellKey]bool{}
	tierTasks := map[int]map[string]bool{}
	tierPass := map[int]map[string]bool{}
	for _, row := range table {
		step := row.TaskReasoningStepCount
		if tierTasks[step] == nil {
			tierTasks[step] = map[string]bool{}
		}
		tierTasks[step][row.TaskID] = true
		if passing[row.TaskID] {
			if tierPass[step] == nil {
				tierPass[step] = map[string]bool{}
			}
			tierPass[step][row.TaskID] = true
		}
		for _, cell := range requiredReviewCells(row, supported) {
			if cellTasks[cell] == nil {
				cellTasks[cell] = map[string]bool{}
			}
			cellTasks[cell][row.TaskID] = true
			if passing[row.TaskID] {
				cellPass[cell] = true
			}
		}
	}
	missing := []string{}
	for cell := range cellTasks {
		if !cellPass[cell] {
			missing = append(missing, cell.String())
		}
	}
	tierGaps := []string{}
	for step, tasks := range tierTasks {
		if step < reviewFirstTieredStep {
			continue
		}
		target := min(reviewTierTarget, len(tasks))
		if len(tierPass[step]) < target {
			tierGaps = append(tierGaps, fmt.Sprintf(
				"step_%d has %d of %d passing tasks",
				step, len(tierPass[step]), target,
			))
		}
	}
	return missing, tierGaps
}

// requiredReviewCells mirrors the dataset browser's queue matrix.
func requiredReviewCells(row iocontracts.ReleaseRow, supported map[string]bool) []reviewCellKey {
	step := row.TaskReasoningStepCount
	if !supported[supportKey(iocontracts.SupportAnswerMeaning, string(row.AnswerMeaning), step)] {
		return nil
	}
	if !supported[supportKey(iocontracts.SupportAnswerFormat, string(row.AnswerFormat), step)] {
		return nil
	}
	clueTypes := make([]string, 0, len(row.ClueTypes))
	seen := map[string]bool{}
	for _, clueType := range row.ClueTypes {
		value := string(clueType)
		if !seen[value] {
			seen[value] = true
			clueTypes = append(clueTypes, value)
		}
	}
	if len(clueTypes) == 0 {
		clueTypes = []string{reviewNoClue}
	}
	sort.Strings(clueTypes)
	cells := make([]reviewCellKey, 0, len(clueTypes))
	for _, clueType := range clueTypes {
		if clueType != reviewNoClue && !supported[supportKey(iocontracts.SupportClueType, clueType, step)] {
			continue
		}
		cells = append(cells, reviewCellKey{
			Step:          step,
			ClueType:      clueType,
			AnswerMeaning: string(row.AnswerMeaning),
			AnswerFormat:  string(row.AnswerFormat),
		})
	}
	return cells
}

func supportKey(dimension iocontracts.SupportDimension, value string, step int) string {
	return string(dimension) + "\x00" + value + "\x00" + strconv.Itoa(step)
}

// evaluateResidualLedger requires a full, clean draw over the pinned release
// program pool and returns the ledger file hash.
func evaluateResidualLedger(
	path string,
	runID string,
	releaseID string,
	table iocontracts.ReleaseTable,
) (string, error) {
	if path == "" {
		return "", fmt.Errorf("05: the full validation mode requires the geometry residual ledger")
	}
	rows, err := shared.ReadParquet[iocontracts.ResidualLedgerRow](path)
	if err != nil {
		return "", fmt.Errorf("read geometry residual ledger: %w", err)
	}
	if len(rows) == 0 {
		return "", fmt.Errorf("05: the geometry residual ledger has no rows")
	}
	first := rows[0]
	if first.RunID != runID {
		return "", fmt.Errorf("05: the geometry residual ledger names run %q, not %q", first.RunID, runID)
	}
	if first.ReleaseID != releaseID {
		return "", fmt.Errorf("05: the geometry residual ledger names release %q, not %q", first.ReleaseID, releaseID)
	}
	if first.BoundP != "0.01" {
		return "", fmt.Errorf("05: the geometry residual ledger has bound_p %q, not 0.01", first.BoundP)
	}
	if first.SampleSize != len(rows) {
		return "", fmt.Errorf("05: the geometry residual ledger has %d rows for sample_size %d", len(rows), first.SampleSize)
	}
	if first.SampleSize > first.PoolSize {
		return "", fmt.Errorf(
			"05: the geometry residual ledger draws %d programs from a pool of %d",
			first.SampleSize, first.PoolSize,
		)
	}
	if first.SampleKind != iocontracts.ResidualSample && first.SampleKind != iocontracts.ResidualCensus {
		return "", fmt.Errorf("05: the geometry residual ledger has sample_kind %q", first.SampleKind)
	}
	floor := min(first.PoolSize, 300)
	if first.SampleSize < floor {
		return "", fmt.Errorf("05: the geometry residual ledger draws %d programs, below min(pool_size, 300) = %d", first.SampleSize, floor)
	}
	releasePrograms := map[string]bool{}
	for _, row := range table {
		releasePrograms[row.ProgramID] = true
	}
	if first.PoolSize < len(releasePrograms) {
		return "", fmt.Errorf(
			"05: the geometry residual ledger pool has %d programs, fewer than the release's %d",
			first.PoolSize, len(releasePrograms),
		)
	}
	if first.PoolSHA256 == "" || first.DrawSHA256 == "" || first.SampleSeed == "" {
		return "", fmt.Errorf("05: the geometry residual ledger does not name its draw")
	}
	seenDraw := map[int]bool{}
	seenProgram := map[string]bool{}
	mismatches := []string{}
	for _, row := range rows {
		if row.RunID != first.RunID || row.ReleaseID != first.ReleaseID ||
			row.PoolSHA256 != first.PoolSHA256 || row.PoolSize != first.PoolSize ||
			row.SampleSize != first.SampleSize || row.SampleSeed != first.SampleSeed ||
			row.DrawSHA256 != first.DrawSHA256 || row.BoundP != first.BoundP {
			return "", fmt.Errorf("05: geometry residual row %s disagrees with the draw-level fields", row.ProgramID)
		}
		if seenDraw[row.DrawIndex] {
			return "", fmt.Errorf("05: geometry residual draw index %d repeats", row.DrawIndex)
		}
		seenDraw[row.DrawIndex] = true
		if seenProgram[row.ProgramID] {
			return "", fmt.Errorf("05: geometry residual program %s repeats", row.ProgramID)
		}
		seenProgram[row.ProgramID] = true
		if row.Status == iocontracts.ResidualMismatch || row.MismatchCount != 0 {
			mismatches = append(mismatches, row.ProgramID)
		}
	}
	if len(mismatches) > 0 {
		sort.Strings(mismatches)
		return "", fmt.Errorf("05: the geometry residual ledger has a mismatch: %s", strings.Join(mismatches, ", "))
	}
	hash, err := shared.SHA256File(path)
	if err != nil {
		return "", fmt.Errorf("hash geometry residual ledger: %w", err)
	}
	return string(hash), nil
}
