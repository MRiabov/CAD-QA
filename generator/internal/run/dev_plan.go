package run

import (
	"path/filepath"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

const devReusePlanSchemaVersion = "cadqa-02b-dev-reuse-plan-v1"

// The three decisions a dry run reports per program. Undeclared is a reuse: the
// atoms moved, no rule selected the unit, and the run reuses the entry anyway.
const (
	devPlanReuse      = "reuse"
	devPlanRecompute  = "recompute"
	devPlanUndeclared = "undeclared"
)

// devReusePlan is the dry-run report: what a dev run would do with every
// program before it spends execution time.
type devReusePlan struct {
	SchemaVersion string         `json:"schema_version"`
	PipelineStage string         `json:"pipeline_stage"`
	RunID         string         `json:"run_id"`
	Reuse         int            `json:"reuse"`
	Recompute     int            `json:"recompute"`
	Undeclared    int            `json:"undeclared"`
	Miss          int            `json:"miss"`
	Entries       []devPlanEntry `json:"entries"`
}

// devPlanEntry is one program's place in the plan. Origin names where a reuse
// comes from; RuleID and Atom name the declared rule that demands a recompute;
// ChangedAtoms lists the atoms that moved without a rule.
type devPlanEntry struct {
	ProgramID     string   `json:"program_id"`
	ProgramSHA256 string   `json:"program_sha256"`
	Decision      string   `json:"decision"`
	Origin        string   `json:"origin,omitempty"`
	RuleID        string   `json:"rule_id,omitempty"`
	Atom          string   `json:"atom,omitempty"`
	ChangedAtoms  []string `json:"changed_atoms,omitempty"`
}

// planFilePath is the dry-run report's home in the run directory.
func (e *environment) planFilePath() string {
	return filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem02bExecuteCadQuery), "dev-reuse-plan.json")
}

// devPlanEntryFor reports what a dev run would do with one program, mirroring
// the order execution uses: a part already committed in this run directory,
// then a declared rule, then the dev, exact, and legacy cache lookups.
func (e *environment) devPlanEntryFor(
	program iocontracts.NormalizedProgram,
	ast astAcceptedProgram,
	completed map[string]struct{},
) (devPlanEntry, error) {
	entry := devPlanEntry{
		ProgramID:     program.ProgramID,
		ProgramSHA256: program.ProgramSHA256,
	}
	if _, done := completed[program.ProgramSHA256]; done {
		entry.Decision = devPlanReuse
		entry.Origin = "run"
		return entry, nil
	}
	devKey, err := e.runtimeDevKey(program.ProgramSHA256, ast.ExtractionResultSHA256)
	if err != nil {
		return entry, err
	}
	recompute, ruleID, atom, changed, err := e.devRecomputeDecision(program.ProgramSHA256, ast.Selection, devKey)
	if err != nil {
		return entry, err
	}
	if recompute {
		entry.Decision = devPlanRecompute
		entry.RuleID = ruleID
		entry.Atom = atom
		return entry, nil
	}
	origin, err := e.devReuseOrigin(program.ProgramSHA256, ast.ExtractionResultSHA256, devKey, ast.CapturePlan)
	if err != nil {
		return entry, err
	}
	if origin == "" {
		entry.Decision = devPlanRecompute
		return entry, nil
	}
	entry.Origin = origin
	if len(changed) > 0 {
		entry.Decision = devPlanUndeclared
		entry.ChangedAtoms = changed
		return entry, nil
	}
	entry.Decision = devPlanReuse
	return entry, nil
}

// devReuseOrigin reports which cache entry a dev lookup would restore, without
// restoring it. An empty origin is a miss.
func (e *environment) devReuseOrigin(
	programSHA256, astExtractionResultSHA256 string,
	devKey iocontracts.Sha256,
	plan runtimeCapturePlan,
) (string, error) {
	pipelineStage := iocontracts.Stem02bExecuteCadQuery
	if e.cache.HasDevEntry(pipelineStage, devKey) {
		return "dev", nil
	}
	exactKey, err := e.runtimeUnitIdentity(programSHA256, astExtractionResultSHA256, plan)
	if err != nil {
		return "", err
	}
	if e.cache.HasEntry(pipelineStage, exactKey) {
		return "exact", nil
	}
	legacyKey, err := e.legacyRuntimeUnitIdentity(programSHA256, astExtractionResultSHA256)
	if err != nil {
		return "", err
	}
	if legacyKey != exactKey && e.cache.HasEntry(pipelineStage, legacyKey) {
		return "legacy", nil
	}
	return "", nil
}

// planDevReuse writes the dry-run report for the selected programs and returns
// its totals. It neither restores nor executes: the cache and the run directory
// keep exactly what they had.
func (e *environment) planDevReuse(
	programs []iocontracts.NormalizedProgram,
	accepted map[string]astAcceptedProgram,
	completed map[string]struct{},
) (devReusePlan, error) {
	plan := devReusePlan{
		SchemaVersion: devReusePlanSchemaVersion,
		PipelineStage: string(iocontracts.Stem02bExecuteCadQuery),
		RunID:         e.manifest.RunID,
		Entries:       make([]devPlanEntry, 0, len(programs)),
	}
	for _, program := range programs {
		entry, err := e.devPlanEntryFor(program, accepted[program.ProgramSHA256], completed)
		if err != nil {
			return devReusePlan{}, err
		}
		plan.Entries = append(plan.Entries, entry)
		switch entry.Decision {
		case devPlanReuse:
			plan.Reuse++
		case devPlanUndeclared:
			plan.Reuse++
			plan.Undeclared++
		case devPlanRecompute:
			plan.Recompute++
			if entry.RuleID == "" {
				plan.Miss++
			}
		}
	}
	if err := shared.WriteJSONAtomic(e.planFilePath(), plan); err != nil {
		return devReusePlan{}, err
	}
	return plan, nil
}
