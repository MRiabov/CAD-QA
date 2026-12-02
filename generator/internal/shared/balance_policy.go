package shared

import (
	"errors"
	"fmt"
	"math"
	"os"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Split is a release split name.
type Split string

const (
	SplitTrain      Split = "train"
	SplitValidation Split = "validation"
	SplitTest       Split = "test"
)

// BalancePolicy is the typed root balance.yaml document. It carries every
// tunable quota and balance number; coverage and scope come from the task
// reasoning step support tables, not from this file.
type BalancePolicy struct {
	Version                int                  `yaml:"version"`
	Release                ReleaseBalancePolicy `yaml:"release"`
	TaskReasoningStepShare map[int]float64      `yaml:"task_reasoning_step_share"`
	// MaxTaskReasoningStepCount caps the planned step set. Zero takes the
	// largest positive task_reasoning_step_share key, so a new tier is a
	// share-map edit, not a code change.
	MaxTaskReasoningStepCount int                               `yaml:"max_task_reasoning_step_count"`
	Expansion                 ExpansionBalancePolicy            `yaml:"expansion"`
	Fill                      FillBalancePolicy                 `yaml:"fill"`
	Dimensions                map[string]DimensionBalancePolicy `yaml:"dimensions"`
}

// PlanStepCounts is the sorted set of task reasoning step counts the plan may
// target: every positive share at or below the configured cap.
func (p BalancePolicy) PlanStepCounts() []int {
	maximum := p.MaxTaskReasoningStepCount
	if maximum < 1 {
		for step := range p.TaskReasoningStepShare {
			if step > maximum {
				maximum = step
			}
		}
	}
	steps := make([]int, 0, len(p.TaskReasoningStepShare))
	for step, share := range p.TaskReasoningStepShare {
		if share > 0 && step >= 1 && step <= maximum {
			steps = append(steps, step)
		}
	}
	sort.Ints(steps)
	return steps
}

// MaxPlanStep is the highest step in PlanStepCounts.
func (p BalancePolicy) MaxPlanStep() int {
	steps := p.PlanStepCounts()
	if len(steps) == 0 {
		return 0
	}
	return steps[len(steps)-1]
}

// ReleaseBalancePolicy holds release-level floors, caps, and split shares.
type ReleaseBalancePolicy struct {
	TasksMin                int               `yaml:"tasks_min"`
	ProgramsMin             int               `yaml:"programs_min"`
	BuiltShapeMinShare      float64           `yaml:"built_shape_min_share"`
	ThreeOrMoreStepMinShare float64           `yaml:"three_or_more_step_min_share"`
	CadModelMaxShare        float64           `yaml:"cad_model_max_share"`
	ShareTolerance          float64           `yaml:"share_tolerance"`
	Splits                  map[Split]float64 `yaml:"splits"`
	DistinctAnswerMin       int               `yaml:"distinct_answer_min"`
	CorrectAnswerMaxShare   float64           `yaml:"correct_answer_max_share"`
	// CandidateOversampling is the candidate pool multiple of the release task
	// floor. 03b fills candidate_task_target = tasks_min * this factor.
	CandidateOversampling float64 `yaml:"candidate_oversampling"`
	// RepairSwaps bounds the 03d one-for-one clue-row repair.
	RepairSwaps int `yaml:"repair_swaps"`
}

// ExpansionBalancePolicy holds the slow-loop expansion rounds.
type ExpansionBalancePolicy struct {
	Rounds              int     `yaml:"rounds"`
	GrowthSharePerRound float64 `yaml:"growth_share_per_round"`
}

// FillBalancePolicy holds the fill scheduler's count budgets. The attempt and
// search budgets are per request; the totals bound one run.
type FillBalancePolicy struct {
	BatchSize int `yaml:"batch_size"`
	MaxRounds int `yaml:"max_rounds"`
	// MaxTotalAttempts and MaxTotalExpansions bound one run across plan
	// revisions. Zero derives the total from the plan's candidate task target
	// and the per-candidate-task estimates below; a positive value overrides
	// the derivation.
	MaxTotalAttempts   int `yaml:"max_total_attempts"`
	MaxTotalExpansions int `yaml:"max_total_expansions"`
	// AttemptsPerCandidateTask and ExpansionsPerCandidateTask are the run
	// budget per candidate task. They scale a release and a dev sample to the
	// same budget per task; the committed estimates come from the 2026-12-01
	// and 2026-12-01b dev samples
	// (d-fill-scheduler.md#budgets-and-stop-details).
	AttemptsPerCandidateTask   int `yaml:"attempts_per_candidate_task"`
	ExpansionsPerCandidateTask int `yaml:"expansions_per_candidate_task"`
	AttemptBudget              int `yaml:"attempt_budget"`
	SearchBudget               int `yaml:"search_budget"`
	ExplorationBudget          int `yaml:"exploration_budget"`
	// OperationPreference is the ordered clue operations the cover search tries
	// first. It is the operation-preference pilot: a soft order, not a target.
	// An empty list leaves the broad-to-narrow fact order untouched
	// (d-fill-scheduler.md#request-shape).
	OperationPreference []iocontracts.ClueOperation `yaml:"operation_preference"`
	// ProgramAttemptCeiling bounds one program's witnesses in one plan
	// revision. Zero is unlimited; a positive value is a hard ceiling beside
	// the per-request budget.
	ProgramAttemptCeiling int `yaml:"program_attempt_ceiling"`
	// CellAttemptShare bounds one request's share of the program ceiling, so a
	// single cell cannot spend the whole program's effort. It is a positive
	// share at most one; the committed default is 0.5.
	CellAttemptShare float64 `yaml:"cell_attempt_share"`
}

// DimensionBalancePolicy holds the default and per-value bounds for one
// coverage dimension. A nil bound is absent and takes the dimension meaning.
type DimensionBalancePolicy struct {
	Min    *float64                      `yaml:"min"`
	Max    *float64                      `yaml:"max"`
	Target *DimensionTarget              `yaml:"target"`
	Severe *SevereBalancePolicy          `yaml:"severe"`
	Values map[string]ValueBalancePolicy `yaml:"values"`
}

// ValueBalancePolicy overrides one dimension value.
type ValueBalancePolicy struct {
	Min    *float64         `yaml:"min"`
	Max    *float64         `yaml:"max"`
	Target *DimensionTarget `yaml:"target"`
}

// SevereBalancePolicy holds the multiples that make an imbalance severe.
type SevereBalancePolicy struct {
	Below float64 `yaml:"below"`
	Above float64 `yaml:"above"`
}

// DimensionTarget is either the literal `equal` or a numeric share.
type DimensionTarget struct {
	Equal bool
	Share float64
}

// UnmarshalYAML accepts `equal` or a number.
func (t *DimensionTarget) UnmarshalYAML(yamlNode *yaml.Node) error {
	if yamlNode.Kind != yaml.ScalarNode {
		return fmt.Errorf("target must be a scalar, got %s", yamlNode.Tag)
	}
	if yamlNode.Value == "equal" {
		t.Equal = true
		t.Share = 0
		return nil
	}
	var share float64
	if err := yamlNode.Decode(&share); err != nil {
		return fmt.Errorf("target must be `equal` or a number: %w", err)
	}
	t.Equal = false
	t.Share = share
	return nil
}

// PolicyShare returns the global share target for one dimension value. A
// dimension or value with no target uses an equal share, represented as 1
// before normalization.
//
// The definition lives here because both 03a allocate task quotas and 05
// validate and export release need it: the plan and the release check must
// agree on the target they measure (03a/b-balance.md#conditional-share).
func PolicyShare(policy BalancePolicy, dimension, value string) float64 {
	dimensionPolicy := policy.Dimensions[dimension]
	target := dimensionPolicy.Target
	if override, ok := dimensionPolicy.Values[value]; ok && override.Target != nil {
		target = override.Target
	}
	if target == nil || target.Equal {
		return 1
	}
	return target.Share
}

// ConditionalShares normalizes PolicyShare over the values supported at one
// scope, so a value's reference share is its global share divided by the sum of
// the supported values' global shares.
func ConditionalShares(policy BalancePolicy, dimension string, values []string) map[string]float64 {
	shares := map[string]float64{}
	sum := 0.0
	for _, value := range values {
		share := PolicyShare(policy, dimension, value)
		shares[value] = share
		sum += share
	}
	if sum <= 0 {
		for _, value := range values {
			shares[value] = 1
		}
		sum = float64(len(values))
	}
	for _, value := range values {
		shares[value] /= sum
	}
	return shares
}

// shareEpsilon absorbs binary floating-point noise in a share product, so a
// bound that is exact in decimal stays exact in counts. Without it
// 0.05 * 10000 is 500.00000000000006 and rounds up to 501.
const shareEpsilon = 1e-9

// CeilShare converts a lower-bound share to a count. A lower bound rounds up,
// so an accepted count is inside the range in shares too.
func CeilShare(share float64, denominator int) int {
	return int(math.Ceil(share*float64(denominator) - shareEpsilon))
}

// FloorShare converts an upper-bound share to a count. An upper bound rounds
// down, for the same reason.
func FloorShare(share float64, denominator int) int {
	return int(math.Floor(share*float64(denominator) + shareEpsilon))
}

// LoadBalancePolicy reads and validates one balance.yaml file. Unknown fields
// are a load error, not a silently ignored setting.
func LoadBalancePolicy(path string) (BalancePolicy, error) {
	file, err := os.Open(path)
	if err != nil {
		return BalancePolicy{}, fmt.Errorf("open balance policy %s: %w", path, err)
	}
	defer file.Close()

	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)

	var policy BalancePolicy
	if err := decoder.Decode(&policy); err != nil {
		return BalancePolicy{}, fmt.Errorf("decode balance policy %s: %w", path, err)
	}
	if err := policy.Validate(); err != nil {
		return BalancePolicy{}, fmt.Errorf("validate balance policy %s: %w", path, err)
	}
	return policy, nil
}

// Validate reports whether the policy is internally consistent.
func (p BalancePolicy) Validate() error {
	if p.Version < 1 {
		return fmt.Errorf("version is %d, minimum is 1", p.Version)
	}
	if err := p.Release.validate(); err != nil {
		return err
	}
	if err := validateStepShare("task_reasoning_step_share", p.TaskReasoningStepShare); err != nil {
		return err
	}
	if p.MaxTaskReasoningStepCount < 0 {
		return fmt.Errorf("max_task_reasoning_step_count is %d, minimum is 0", p.MaxTaskReasoningStepCount)
	}
	if p.MaxTaskReasoningStepCount > 0 && p.MaxTaskReasoningStepCount > maxStepShareKey(p.TaskReasoningStepShare) {
		return fmt.Errorf(
			"max_task_reasoning_step_count %d is above the largest task_reasoning_step_share key %d",
			p.MaxTaskReasoningStepCount, maxStepShareKey(p.TaskReasoningStepShare),
		)
	}
	if p.Expansion.Rounds < 1 {
		return fmt.Errorf("expansion.rounds is %d, minimum is 1", p.Expansion.Rounds)
	}
	if err := share("expansion.growth_share_per_round", p.Expansion.GrowthSharePerRound); err != nil {
		return err
	}
	if p.Fill.BatchSize < 1 {
		return fmt.Errorf("fill.batch_size is %d, minimum is 1", p.Fill.BatchSize)
	}
	if p.Fill.MaxRounds < 1 {
		return fmt.Errorf("fill.max_rounds is %d, minimum is 1", p.Fill.MaxRounds)
	}
	if p.Fill.MaxTotalAttempts < 0 {
		return fmt.Errorf("fill.max_total_attempts is %d, minimum is 0", p.Fill.MaxTotalAttempts)
	}
	if p.Fill.MaxTotalExpansions < 0 {
		return fmt.Errorf("fill.max_total_expansions is %d, minimum is 0", p.Fill.MaxTotalExpansions)
	}
	if p.Fill.AttemptsPerCandidateTask < 0 {
		return fmt.Errorf("fill.attempts_per_candidate_task is %d, minimum is 0", p.Fill.AttemptsPerCandidateTask)
	}
	if p.Fill.ExpansionsPerCandidateTask < 0 {
		return fmt.Errorf("fill.expansions_per_candidate_task is %d, minimum is 0", p.Fill.ExpansionsPerCandidateTask)
	}
	if p.Fill.MaxTotalAttempts == 0 && p.Fill.AttemptsPerCandidateTask == 0 {
		return fmt.Errorf("fill.max_total_attempts is 0 and fill.attempts_per_candidate_task is 0: a run total or a per-task estimate is required")
	}
	if p.Fill.MaxTotalExpansions == 0 && p.Fill.ExpansionsPerCandidateTask == 0 {
		return fmt.Errorf("fill.max_total_expansions is 0 and fill.expansions_per_candidate_task is 0: a run total or a per-task estimate is required")
	}
	if p.Fill.AttemptBudget < 1 {
		return fmt.Errorf("fill.attempt_budget is %d, minimum is 1", p.Fill.AttemptBudget)
	}
	if p.Fill.SearchBudget < 1 {
		return fmt.Errorf("fill.search_budget is %d, minimum is 1", p.Fill.SearchBudget)
	}
	if p.Fill.ExplorationBudget < 0 {
		return fmt.Errorf("fill.exploration_budget is %d, minimum is 0", p.Fill.ExplorationBudget)
	}
	if p.Fill.ProgramAttemptCeiling < 0 {
		return fmt.Errorf("fill.program_attempt_ceiling is %d, minimum is 0", p.Fill.ProgramAttemptCeiling)
	}
	if p.Fill.CellAttemptShare <= 0 || p.Fill.CellAttemptShare > 1 {
		return fmt.Errorf("fill.cell_attempt_share is %g, want a share in (0, 1]", p.Fill.CellAttemptShare)
	}
	seenOperations := map[iocontracts.ClueOperation]struct{}{}
	for _, operation := range p.Fill.OperationPreference {
		if !iocontracts.IsClueOperation(operation) {
			return fmt.Errorf("fill.operation_preference names unknown operation %q", operation)
		}
		if _, seen := seenOperations[operation]; seen {
			return fmt.Errorf("fill.operation_preference repeats operation %q", operation)
		}
		seenOperations[operation] = struct{}{}
	}
	for name, dimension := range p.Dimensions {
		if err := dimension.validate(name); err != nil {
			return err
		}
	}
	return nil
}

func (p ReleaseBalancePolicy) validate() error {
	if p.TasksMin < 1 {
		return fmt.Errorf("release.tasks_min is %d, minimum is 1", p.TasksMin)
	}
	if p.ProgramsMin < 1 {
		return fmt.Errorf("release.programs_min is %d, minimum is 1", p.ProgramsMin)
	}
	if p.DistinctAnswerMin < 1 {
		return fmt.Errorf("release.distinct_answer_min is %d, minimum is 1", p.DistinctAnswerMin)
	}
	if p.CandidateOversampling < 1 {
		return fmt.Errorf("release.candidate_oversampling is %g, minimum is 1", p.CandidateOversampling)
	}
	if p.RepairSwaps < 0 {
		return fmt.Errorf("release.repair_swaps is %d, minimum is 0", p.RepairSwaps)
	}
	shares := map[string]float64{
		"release.built_shape_min_share":        p.BuiltShapeMinShare,
		"release.three_or_more_step_min_share": p.ThreeOrMoreStepMinShare,
		"release.cad_model_max_share":          p.CadModelMaxShare,
		"release.share_tolerance":              p.ShareTolerance,
		"release.correct_answer_max_share":     p.CorrectAnswerMaxShare,
	}
	for name, value := range shares {
		if err := share(name, value); err != nil {
			return err
		}
	}
	return validateSplits(p.Splits)
}

func validateSplits(splits map[Split]float64) error {
	if len(splits) == 0 {
		return errors.New("release.splits is empty")
	}
	total := 0.0
	for split, value := range splits {
		switch split {
		case SplitTrain, SplitValidation, SplitTest:
		default:
			return fmt.Errorf("release.splits has unknown split %q", split)
		}
		if err := share("release.splits."+string(split), value); err != nil {
			return err
		}
		total += value
	}
	if math.Abs(total-1) > 1e-9 {
		return fmt.Errorf("release.splits sums to %g, expected 1", total)
	}
	return nil
}

func validateStepShare(name string, stepShare map[int]float64) error {
	if len(stepShare) == 0 {
		return fmt.Errorf("%s is empty", name)
	}
	total := 0.0
	for step, value := range stepShare {
		if step < 1 {
			return fmt.Errorf("%s has step %d, minimum is 1", name, step)
		}
		if err := share(fmt.Sprintf("%s.%d", name, step), value); err != nil {
			return err
		}
		total += value
	}
	if math.Abs(total-1) > 1e-9 {
		return fmt.Errorf("%s sums to %g, expected 1", name, total)
	}
	return nil
}

func maxStepShareKey(stepShare map[int]float64) int {
	maximum := 0
	for step, value := range stepShare {
		if value > 0 && step > maximum {
			maximum = step
		}
	}
	return maximum
}

func (d DimensionBalancePolicy) validate(name string) error {
	if d.Min != nil {
		if err := share("dimensions."+name+".min", *d.Min); err != nil {
			return err
		}
	}
	if d.Max != nil {
		if err := share("dimensions."+name+".max", *d.Max); err != nil {
			return err
		}
	}
	if d.Min != nil && d.Max != nil && *d.Min > *d.Max {
		return fmt.Errorf("dimensions.%s.min %g is above max %g", name, *d.Min, *d.Max)
	}
	if d.Target != nil {
		if err := d.Target.validate("dimensions." + name + ".target"); err != nil {
			return err
		}
	}
	if d.Severe != nil {
		if d.Severe.Below <= 0 {
			return fmt.Errorf("dimensions.%s.severe.below is %g, must be positive", name, d.Severe.Below)
		}
		if d.Severe.Above <= 0 {
			return fmt.Errorf("dimensions.%s.severe.above is %g, must be positive", name, d.Severe.Above)
		}
	}
	for value, override := range d.Values {
		if override.Min != nil {
			if err := share("dimensions."+name+".values."+value+".min", *override.Min); err != nil {
				return err
			}
		}
		if override.Max != nil {
			if err := share("dimensions."+name+".values."+value+".max", *override.Max); err != nil {
				return err
			}
		}
		if override.Min != nil && override.Max != nil && *override.Min > *override.Max {
			return fmt.Errorf(
				"dimensions.%s.values.%s.min %g is above max %g",
				name, value, *override.Min, *override.Max,
			)
		}
		if override.Target != nil {
			if err := override.Target.validate("dimensions." + name + ".values." + value + ".target"); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t DimensionTarget) validate(name string) error {
	if t.Equal {
		return nil
	}
	return share(name, t.Share)
}

func share(name string, value float64) error {
	if math.IsNaN(value) || value < 0 || value > 1 {
		return fmt.Errorf("%s is %g, expected a share in [0, 1]", name, value)
	}
	return nil
}
