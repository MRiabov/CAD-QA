package construct_task_definitions

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// planMaxStep reads the plan's step bound, falling back to the highest quota
// when an older or hand-built plan omits the field.
func planMaxStep(plan iocontracts.TaskQuotaPlan) int {
	maxStep := plan.MaxTaskReasoningStepCount
	for _, quotas := range []map[iocontracts.Split]map[int]int{
		plan.ReleaseStepQuotas,
		plan.CandidateStepQuotas,
	} {
		for _, byStep := range quotas {
			for step := range byStep {
				if step > maxStep {
					maxStep = step
				}
			}
		}
	}
	if maxStep < 1 {
		return 1
	}
	return maxStep
}

// Run constructs definitions into the plan's candidate targets. The fill loop
// scores the live target ledger, takes a bounded batch, constructs it grouped by
// 02c part, updates the ledger and the measured capability profiles, and
// re-scores (d-fill-scheduler.md#round).
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if len(input.Programs) == 0 {
		return Output{}, fmt.Errorf("03b needs at least one program graph")
	}
	if input.Limits.Candidates < 1 || input.Limits.Facts < 1 || input.Limits.Expansions < 1 || input.Limits.Rechecks < 1 {
		return Output{}, fmt.Errorf("03b needs positive construction limits, got %+v", input.Limits)
	}
	fill := normalizedFill(input.Fill, input.Plan.CandidateTaskTarget)
	programTaskCap := input.ProgramTaskCap
	if programTaskCap < 1 {
		programTaskCap = 1_000_000
	}
	maxStep := planMaxStep(input.Plan)
	ledger, err := readTargetLedger(input.LedgerPath)
	if err != nil {
		return Output{}, err
	}
	if ledger.ProgramAttempts == nil {
		ledger.ProgramAttempts = map[string]int{}
	}
	if ledger.ProgramProbes == nil {
		ledger.ProgramProbes = map[string]int{}
	}
	profiles, err := loadCapabilityProfiles(input.CapabilityProfilePath)
	if err != nil {
		return Output{}, err
	}
	if input.Targets != nil {
		// A forced recompute starts from the cold state; anything warmer would
		// schedule a different request set and fail both the byte-identity and
		// the dev-cache reuse the force is there to prove.
		ledger = coldTargetLedger(ledger, input.Plan)
		profiles = map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile{}
	} else {
		ensureLedgerRows(&ledger, input.Plan)
		reconcileLedgerAccepted(&ledger, input.Plan, input.AcceptedDefinitions)
		if input.MemoPath != "" {
			memo, err := loadQuestionMemo(input.MemoPath)
			if err != nil {
				return Output{}, err
			}
			input.memo = memo
		}
	}
	// A settled ruling is scoped to the supply it was made under. Recompute the
	// identity before the first batch, so a program the plan promoted since the
	// ruling reopens its construction and capacity rows (TG-31). A resume with
	// unchanged supply keeps them.
	supply := SupplyIdentity(input.Plan, capabilityProfileRows(profiles))
	invalidateSettledRulings(&ledger, supply)
	ledger.SupplyIdentity = supply
	censuses := planCensuses(input.Plan)
	input.programAttempts = ledger.ProgramAttempts
	writer := newPassWriter(ctx, input)

	contentHash, err := planContentHash(input.Plan)
	if err != nil {
		return Output{}, err
	}
	if input.Targets == nil && ledger.PlanContentSHA256 == string(contentHash) && ledger.FillComplete {
		// The plan version may have moved, but its content did not. A pass
		// already ran for this content, so re-running it would append the
		// remaining demand a second time (00-end-to-end.md#walking-skeleton).
		// The accepted set is still reported: it is the committed accepted set.
		taskIDs := make([]string, 0, len(input.Accepted))
		for taskID := range input.Accepted {
			taskIDs = append(taskIDs, taskID)
		}
		sort.Strings(taskIDs)
		return Output{
			TaskIDs:               taskIDs,
			DeficitCount:          remainingRows(ledger),
			CapabilityProfileRows: len(profiles),
		}, nil
	}
	ledger.PlanContentSHA256 = string(contentHash)
	ledger.FillComplete = false

	output := Output{RejectionCounts: map[string]int{}}
	spend := runSpend{attempts: ledger.AttemptsSpent, expansions: ledger.ExpansionsSpent}
	// A dev-cache unit is one program, not one request: a program scheduled in
	// several rounds (one cell or step per batch) is still one unit, and it is
	// reused only when every construction of it came from the dev entry.
	units := map[string]bool{}
	var budgetSpent bool
	for round := 0; round < fill.MaxRounds; round++ {
		output.Rounds = round + 1
		requests, spent := scheduleFillBatch(
			input.Plan, &ledger, input.Programs, censuses, profiles,
			fill, input.ConstructionSeed, programTaskCap, maxStep, spend,
		)
		if len(requests) == 0 {
			budgetSpent = spent
			break
		}
		results := constructBatch(ctx, input, input.Programs, requests)
		newDefinitions := []iocontracts.TaskDefinition{}
		for result := range results {
			spend.attempts += result.attempts
			spend.expansions += result.expansions
			output.MemoHits += result.memoHits
			output.MemoSearches += result.memoSearches
			artifact := result.program
			if reused, seen := units[artifact.ProgramSHA256]; seen {
				units[artifact.ProgramSHA256] = reused && result.reused
			} else {
				units[artifact.ProgramSHA256] = result.reused
			}
			writer.addFailures(result.failures)
			output.RejectionCounts = addRejectionCounts(output.RejectionCounts, result.failures)
			ledger.ProgramAttempts[artifact.ProgramSHA256] += result.ceilingAttempts
			ledger.ProgramProbes[artifact.ProgramSHA256] += result.probes
			for _, stop := range result.stops {
				if stop.probeDeficit {
					recordProbeDeficit(&ledger, stop.ref, stop.remaining)
					continue
				}
				recordStopDetail(&ledger, stop.ref, stop.detail, stop.class, stop.attempts, stop.rejected, stop.rejections)
			}
			updateCapabilityProfiles(profiles, artifact, graphIdentityOf(input.Plan, artifact.ProgramSHA256), result.counts)
			for _, definition := range result.definitions {
				output.TaskIDs = append(output.TaskIDs, definition.TaskID)
				if stored, ok := input.Accepted[definition.TaskID]; ok && stored == definition.DefinitionSHA256 {
					continue
				}
				if _, ok := input.Rejected[definition.TaskID]; ok {
					continue
				}
				if err := writer.addDefinition(definition); err != nil {
					return Output{}, err
				}
				newDefinitions = append(newDefinitions, definition)
			}
			writer.addCosts(result.costs, artifact.ProgramSHA256)
		}
		applyAcceptedDefinitions(&ledger, input.Plan, newDefinitions)
		writer.flushDirty()
		ledger.AttemptsSpent = spend.attempts
		ledger.ExpansionsSpent = spend.expansions
		if err := writeTargetLedger(input.LedgerPath, ledger); err != nil {
			return Output{}, err
		}
		if err := saveCapabilityProfiles(input.CapabilityProfilePath, profiles, input.ArtifactIdentitySHA256, input.GeneratorVersion); err != nil {
			return Output{}, err
		}
		if err := recordConstructionCosts(input.CostsPath, input.Plan.PlanVersion, writer.costs); err != nil {
			return Output{}, err
		}
		// The memo is a cache: a write failure does not fail construction, and a
		// later pass re-searches the questions it did not persist.
		_ = input.memo.flush()
		if spent {
			// The batch could not keep one attempt under the run totals, so
			// there is no room left to schedule.
			budgetSpent = true
			break
		}
		if !hasRemaining(ledger) {
			break
		}
	}
	for _, reused := range units {
		if reused {
			output.UnitsReused++
		} else {
			output.UnitsRecomputed++
		}
	}
	if err := writer.finish(); err != nil {
		return Output{}, err
	}
	output.PartPaths = writer.partPaths()
	output.TaskIDs = writer.acceptedTaskIDs()
	output.FailureCount = writer.failureCount
	output.FlushCount = writer.flushCount
	output.BudgetSpent = budgetSpent
	output.CapabilityProfileRows = len(profiles)
	output.DeficitCount = remainingRows(ledger)
	ledger.FillComplete = true
	if err := writeTargetLedger(input.LedgerPath, ledger); err != nil {
		return Output{}, err
	}
	if err := saveCapabilityProfiles(input.CapabilityProfilePath, profiles, input.ArtifactIdentitySHA256, input.GeneratorVersion); err != nil {
		return Output{}, err
	}
	if len(writer.costs) > 0 {
		if err := recordConstructionCosts(input.CostsPath, input.Plan.PlanVersion, writer.costs); err != nil {
			return Output{}, err
		}
	}
	return output, nil
}

// normalizedFill keeps a direct package test runnable when it does not carry the
// policy loader's fill section. The production run always supplies balance.yaml.
func normalizedFill(fill shared.FillBalancePolicy, candidateTarget int) shared.FillBalancePolicy {
	if fill.BatchSize < 1 {
		fill.BatchSize = 1024
	}
	if fill.MaxRounds < 1 {
		fill.MaxRounds = 1
	}
	// A zero total takes the per-candidate-task estimate times the plan's
	// candidate target, so a release and a dev sample carry the same budget per
	// task (d-fill-scheduler.md#budgets-and-stop-details). No target and no
	// explicit total keeps the run unlimited for a direct package test.
	if fill.MaxTotalAttempts < 1 {
		fill.MaxTotalAttempts = scaledTotal(fill.AttemptsPerCandidateTask, candidateTarget)
	}
	if fill.MaxTotalExpansions < 1 {
		fill.MaxTotalExpansions = scaledTotal(fill.ExpansionsPerCandidateTask, candidateTarget)
	}
	if fill.AttemptBudget < 1 {
		fill.AttemptBudget = 1
	}
	if fill.CellAttemptShare <= 0 || fill.CellAttemptShare > 1 {
		fill.CellAttemptShare = 0.5
	}
	return fill
}

func addRejectionCounts(counts map[string]int, failures []shared.FailureRecord) map[string]int {
	for _, failure := range failures {
		counts[failure.ReasonCode] += int(failure.OccurrenceCount)
	}
	return counts
}

func planCensuses(plan iocontracts.TaskQuotaPlan) map[string]iocontracts.ProgramCapabilityCensus {
	censuses := make(map[string]iocontracts.ProgramCapabilityCensus, len(plan.ProgramCensus))
	for _, entry := range plan.ProgramCensus {
		censuses[entry.ProgramSHA256] = entry.Census
	}
	return censuses
}

func graphIdentityOf(plan iocontracts.TaskQuotaPlan, programSHA256 string) string {
	for _, entry := range plan.ProgramCensus {
		if entry.ProgramSHA256 == programSHA256 {
			return entry.GraphIdentitySHA256
		}
	}
	return ""
}

// constructBatch decodes each part that has scheduled work once and constructs
// that part's programs. Scoring is global; construction is per part (TG-16).
func constructBatch(ctx context.Context, input Input, programs []ProgramGraph, requests map[string][]constructionRequest) <-chan programBuild {
	selected := make([]ProgramGraph, 0, len(requests))
	indexOf := map[string]int{}
	for _, program := range programs {
		if len(requests[program.ProgramSHA256]) == 0 {
			continue
		}
		indexOf[program.ProgramSHA256] = len(selected)
		selected = append(selected, program)
	}
	jobs := input.Jobs
	if jobs < 1 {
		jobs = 1
	}
	results := make(chan programBuild, 2*jobs)
	semaphore := make(chan struct{}, jobs)
	budget := newShardBudget()
	var wait sync.WaitGroup
	go func() {
		defer close(results)
		for decoded := range decodeShards(ctx, groupProgramsByShard(selected)) {
			if ctx.Err() != nil {
				break
			}
			// Hold the decoded part against the memory budget before launching
			// it, so a fast decoder cannot outrun the bound. The jobs semaphore
			// still caps the constructors across every live shard.
			charge := shardMemoryCharge(decoded.shard)
			budget.acquire(charge)
			if ctx.Err() != nil {
				budget.release(charge)
				break
			}
			wait.Add(1)
			go func(decoded decodedShard, charge int64) {
				defer wait.Done()
				defer budget.release(charge)
				constructShard(ctx, decoded, input, requests, semaphore, results)
			}(decoded, charge)
		}
		wait.Wait()
	}()
	return results
}

const (
	// shardDecodeInflation is the measured decode-and-view inflation: a 226 MB
	// part peaked at 2.0 GiB with its program views live (TG-16), about nine
	// times its file bytes. Eight keeps the charge below that measurement.
	shardDecodeInflation int64 = 8
	// minShardCharge keeps a tiny part from making the budget meaningless.
	minShardCharge int64 = 64 << 20
	// defaultShardCharge is the charge when a part's bytes cannot be read.
	defaultShardCharge int64 = 2 << 30
	// defaultShardBudget bounds the live parts when the host's available memory
	// cannot be read.
	defaultShardBudget int64 = 4 << 30
)

// shardMemoryCharge is the memory one live decoded part is charged. The part's
// Parquet bytes are the only size the pass knows before decoding, so the charge
// is their inflated size, not the number of programs in the shard.
func shardMemoryCharge(shard programShard) int64 {
	var bytes int64
	entries, err := os.ReadDir(shard.directory)
	if err != nil {
		return defaultShardCharge
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".parquet") {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return defaultShardCharge
		}
		bytes += info.Size()
	}
	if bytes <= 0 {
		return defaultShardCharge
	}
	charge := bytes * shardDecodeInflation
	if charge < minShardCharge {
		charge = minShardCharge
	}
	return charge
}

// shardBudget bounds how many decoded parts are live at once. One part's tail
// constructs while the next parts are already decoded, so the jobs permits do
// not idle between parts; the decoded parts themselves are the memory bound.
type shardBudget struct {
	mu        sync.Mutex
	cond      *sync.Cond
	remaining int64
	total     int64
}

func newShardBudget() *shardBudget {
	available := shared.AvailableMemoryBytes()
	total := defaultShardBudget
	if available > 0 {
		// Half of available memory leaves room for the constructors' views and
		// the writer, which the part charge does not include.
		total = available / 2
	}
	if total < minShardCharge {
		total = minShardCharge
	}
	budget := &shardBudget{remaining: total, total: total}
	budget.cond = sync.NewCond(&budget.mu)
	return budget
}

func (b *shardBudget) acquire(bytes int64) {
	if bytes > b.total {
		bytes = b.total
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for b.remaining < bytes {
		b.cond.Wait()
	}
	b.remaining -= bytes
}

func (b *shardBudget) release(bytes int64) {
	if bytes > b.total {
		bytes = b.total
	}
	b.mu.Lock()
	b.remaining += bytes
	b.cond.Broadcast()
	b.mu.Unlock()
}

func hasRemaining(ledger iocontracts.TargetLedger) bool {
	return remainingRows(ledger) > 0
}

// remainingRows counts the underfilled task-cell rows. The synthetic pool row
// (step 0) is a controller capacity row, not a task cell.
func remainingRows(ledger iocontracts.TargetLedger) int {
	count := 0
	for _, row := range ledger.Rows {
		if row.RemainingCount <= 0 || row.QuotaTarget == iocontracts.ProgramFloorTarget {
			continue
		}
		count++
	}
	return count
}

// passWriter owns the definition parts, the failure partition, and the cost
// sample. A part keeps the rows already committed for this revision, so a
// resumed or forced part is completed rather than narrowed.
type passWriter struct {
	ctx               context.Context
	input             Input
	parts             map[shared.PartTarget]*partState
	partOrder         []shared.PartTarget
	failures          []shared.FailureRecord
	existingFailures  []shared.FailureRecord
	failureTracker    *shared.FlushTracker
	writer            *shared.PartWriter
	costs             []ConstructionCostSample
	failureCount      int
	flushCount        int
	submitErr         error
	loadErr           error
	committedDir      string
	committedFailures string
	shardCount        int
}

type partState struct {
	target  shared.PartTarget
	rows    []iocontracts.TaskDefinition
	dirty   bool
	tracker *shared.FlushTracker
}

func newPassWriter(ctx context.Context, input Input) *passWriter {
	shardCount := input.ShardCount
	if shardCount < 1 {
		shardCount = 1
	}
	committedDir := input.CommittedDirectory
	if committedDir == "" {
		committedDir = input.OutputDirectory
	}
	committedFailures := input.CommittedFailureDirectory
	if committedFailures == "" {
		committedFailures = input.FailureDirectory
	}
	writer := &passWriter{
		ctx:               ctx,
		input:             input,
		parts:             map[shared.PartTarget]*partState{},
		failureTracker:    shared.NewFlushTracker(input.FlushPolicy),
		writer:            shared.NewPartWriter(ctx, 2*maxIntValue(1, input.Jobs)),
		committedDir:      committedDir,
		committedFailures: committedFailures,
		shardCount:        shardCount,
	}
	writer.existingFailures, _ = shared.ReadParquetIfExists[shared.FailureRecord](input.committedFailurePartPath())
	if input.Targets != nil {
		for _, target := range input.Targets.Parts {
			if state := writer.loadPart(target); state != nil {
				// A forced recompute reproduces the committed parts: the rows are
				// already the accepted set, so rewriting each loaded part is what
				// makes the repair byte-identical.
				state.dirty = true
			}
		}
	}
	return writer
}

func (w *passWriter) loadPart(target shared.PartTarget) *partState {
	if state, ok := w.parts[target]; ok {
		return state
	}
	path := shared.SequencedPartPath(w.committedDir, target.Shard, target.Sequence, w.shardCount, string(target.Identity))
	rows, err := shared.ReadParquetIfExists[iocontracts.TaskDefinition](path)
	if err != nil {
		if w.input.CommittedDirectory == "" {
			w.loadErr = err
			return nil
		}
		rows = nil
	}
	state := &partState{target: target, rows: rows, tracker: shared.NewFlushTracker(w.input.FlushPolicy)}
	w.parts[target] = state
	w.partOrder = append(w.partOrder, target)
	return state
}

func (w *passWriter) addDefinition(definition iocontracts.TaskDefinition) error {
	if w.loadErr != nil {
		return w.loadErr
	}
	shard := shared.ShardFor(definition.ProgramSHA256, w.shardCount)
	target := w.input.targetFor(definition.TaskID, shard)
	state := w.loadPart(target)
	if state == nil {
		return w.loadErr
	}
	state.rows = mergeDefinitionRows(state.rows, []iocontracts.TaskDefinition{definition}, w.input.CommittedDirectory != "")
	state.dirty = true
	state.tracker.Add(1)
	if state.tracker.Due() {
		rows := slices.Clone(state.rows)
		w.submit(func() error { return writeDefinitionPart(w.input, target, w.shardCount, rows, false) })
		state.tracker.Reset()
		w.flushCount++
	}
	return nil
}

func (w *passWriter) addFailures(failures []shared.FailureRecord) {
	w.failures = append(w.failures, failures...)
	w.failureCount += len(failures)
	for range failures {
		w.failureTracker.Add(1)
	}
	if w.failureTracker.Due() {
		rows := mergeFailureRows(w.existingFailures, w.failures)
		w.submit(func() error { return writeFailurePart(w.input, rows, false) })
		w.failureTracker.Reset()
		w.flushCount++
	}
}

func (w *passWriter) addCosts(costs []constructionCost, programSHA256 string) {
	for _, cost := range costs {
		w.costs = append(w.costs, ConstructionCostSample{
			ProgramSHA256:          programSHA256,
			TargetCategory:         cost.Category,
			AnswerMeaning:          cost.Meaning,
			TaskReasoningStepCount: cost.Steps,
			Candidates:             cost.Candidates,
			Facts:                  cost.Facts,
			Expansions:             cost.Expansions,
			Rechecks:               cost.Rechecks,
		})
	}
}

func (w *passWriter) flushDirty() {
	targets := append([]shared.PartTarget(nil), w.partOrder...)
	sort.Slice(targets, func(left, right int) bool {
		if targets[left].Sequence != targets[right].Sequence {
			return targets[left].Sequence < targets[right].Sequence
		}
		return targets[left].Shard < targets[right].Shard
	})
	for _, target := range targets {
		state := w.parts[target]
		if !state.dirty {
			continue
		}
		rows := slices.Clone(state.rows)
		sort.Slice(rows, func(left, right int) bool { return rows[left].TaskID < rows[right].TaskID })
		w.submit(func() error { return writeDefinitionPart(w.input, target, w.shardCount, rows, true) })
		state.dirty = false
	}
}

func (w *passWriter) finish() error {
	w.flushDirty()
	if len(w.failures) > 0 || (w.input.CommittedFailureDirectory != "" && len(w.existingFailures) > 0) {
		rows := mergeFailureRows(w.existingFailures, w.failures)
		w.submit(func() error { return writeFailurePart(w.input, rows, true) })
	}
	if err := w.writer.Close(); err != nil {
		return err
	}
	if w.submitErr != nil {
		return w.submitErr
	}
	return w.loadErr
}

func (w *passWriter) submit(write func() error) {
	if w.submitErr != nil {
		return
	}
	if err := w.writer.Submit(write); err != nil {
		w.submitErr = err
	}
}

// acceptedTaskIDs is the accepted set the parts hold. The marker counts this
// set, not only the rows this pass recomputed, so a controller re-entry keeps
// the task chain reconcilable with 04.
func (w *passWriter) acceptedTaskIDs() []string {
	seen := map[string]struct{}{}
	for taskID := range w.input.Accepted {
		seen[taskID] = struct{}{}
	}
	for _, state := range w.parts {
		for _, row := range state.rows {
			seen[row.TaskID] = struct{}{}
		}
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (w *passWriter) partPaths() []string {
	paths := []string{}
	for _, target := range w.partOrder {
		state := w.parts[target]
		if state == nil || len(state.rows) == 0 {
			continue
		}
		paths = append(paths, w.input.partPath(target, w.shardCount))
	}
	sort.Strings(paths)
	return paths
}

// planContentHash names the plan without its version. The plan version is
// scheduling metadata (TG-3); a version bump with the same targets must not
// construct new definitions.
func planContentHash(plan iocontracts.TaskQuotaPlan) (iocontracts.Sha256, error) {
	content := plan
	content.PlanVersion = 0
	content.ParentPlanVersion = nil
	return shared.SHA256Canonical(content)
}

// scaledTotal is one run total derived from its per-candidate-task estimate.
// Zero means no bound: a direct package test with no candidate target spends
// the same 1<<30 as before.
func scaledTotal(perCandidateTask, candidateTarget int) int {
	if perCandidateTask < 1 || candidateTarget < 1 {
		return 1 << 30
	}
	return perCandidateTask * candidateTarget
}
