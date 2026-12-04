package run

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

var runDirectoryPattern = regexp.MustCompile(`^run[0-9]{4}$`)

// Version is the declared generator version. A release records it.
var Version = "cadqa-generator/0.1.0"

// Exit codes from the run contract. A malformed invocation and a blocked run
// both exit 1; the stderr message says which, because nothing consumes the
// difference and one condition cannot be classified reliably.
const (
	ExitOK          = 0
	ExitBlocked     = 1
	ExitInterrupted = 130
)

// DefaultShardCount is the journal shard count used when --shard-count is unset.
const DefaultShardCount = 16

// DevSampleChecksPath is the check policy a dev sample defaults to. It uses the
// release-checks.yaml schema and the dev thresholds.
const DevSampleChecksPath = "generator/config/release-checks-dev.yaml"

// Scope is the declared implementation scope. It aliases the iocontracts type.
type Scope = iocontracts.ImplementationScope

const (
	ScopeP0 = iocontracts.ScopeP0
	ScopeP1 = iocontracts.ScopeP1
	ScopeP2 = iocontracts.ScopeP2
)

// LogLevel is the slog threshold.
type LogLevel string

const (
	LogLevelDebug LogLevel = "debug"
	LogLevelInfo  LogLevel = "info"
	LogLevelWarn  LogLevel = "warn"
	LogLevelError LogLevel = "error"
)

// RunOptions is the typed form of `generator run` flags.
type RunOptions struct {
	RunsRoot                  string
	RunDir                    string
	NewRun                    bool
	ExternalDataset           string
	ExternalDatasetRevision   string
	SelectionPolicy           string
	PlanSeed                  *int64
	ReleaseSeed               *int64
	Scope                     Scope
	Balance                   string
	Checks                    string
	Prompts                   string
	TolerancePolicy           string
	ScopeConstants            string
	CoverageFixtures          string
	Invalidations             string
	ExternalBenchmark         string
	ExternalBenchmarkID       string
	ExternalBenchmarkRevision string
	ExternalBenchmarkSplit    string
	ReviewLedger              string
	ResidualLedger            string
	KnownMisses               string
	AcceptedAbsences          string
	// DevSample runs the dev sample mode: 500 tasks from the first 100 programs
	// of the stable slice, no candidate oversampling. The output is a dev sample,
	// never a release.
	DevSample bool
	// AddTasks raises the release target by N in the same run and a new plan
	// revision. Zero is no top-up.
	AddTasks int
	From     string
	To       string
	Force    []string
	Jobs     int
	// CadQueryJobs bounds the 02b CadQuery child workers. It is separate from
	// Jobs because one child already saturates a core with OCP work: raising the
	// logic bound must not multiply execution children. Zero follows Jobs.
	CadQueryJobs  int
	ShardCount    int
	FlushInterval time.Duration
	FlushRows     int64
	// Interrupt is closed by the first SIGINT. Run stops scheduling new units
	// and gives an in-flight unit its shutdown budget before its context is
	// cancelled. A second SIGINT cancels the context immediately.
	Interrupt <-chan struct{}
	// observeUnitStart is a test seam: the interrupt test closes Interrupt at a
	// known unit boundary instead of racing a directory poll. Production leaves
	// it nil.
	observeUnitStart func(iocontracts.NormalizedProgram)
	// observeUnitExecution is a test seam that fires immediately before a 02b
	// worker executes a program, after every skip check. It proves that resume
	// does not retry a committed unit.
	observeUnitExecution func(iocontracts.NormalizedProgram)
	CacheDir             string
	// CacheMode selects the dev cache. The empty value is exact, so a caller
	// that does not opt in keeps the exact identity; `generator run` sets dev.
	CacheMode CacheMode
	NoCache   bool
	// DryRun plans the 02b dev reuse set and stops after 02b, without
	// executing a unit or writing a pipeline stage marker.
	DryRun   bool
	LogLevel LogLevel
}

// UsageError is a command-line or input-contract error. It exits 2.
type UsageError struct{ Message string }

// Error implements error.
func (e *UsageError) Error() string { return e.Message }

// BlockedError is a run that cannot proceed. It exits 1.
type BlockedError struct{ Message string }

// Error implements error.
func (e *BlockedError) Error() string { return e.Message }

// Main runs the generator command line and returns the process exit code.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	interrupt := make(chan struct{})
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt)
	defer signal.Stop(signals)
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		select {
		case <-signals:
			close(interrupt)
		case <-finished:
			return
		}
		select {
		case <-signals:
			cancel()
		case <-finished:
		}
	}()

	if len(args) == 0 {
		printUsage(stderr)
		return ExitBlocked
	}
	switch args[0] {
	case "run":
		return runCommand(ctx, interrupt, args[1:], stdout, stderr)
	case "status":
		return statusCommand(ctx, args[1:], stdout, stderr)
	case "list":
		return listCommand(ctx, args[1:], stdout, stderr)
	case "eval":
		return evalCommand(ctx, args[1:], stdout, stderr)
	case "version", "--version", "-version":
		fmt.Fprintf(stdout, "generator %s\n", Version)
		return ExitOK
	case "help", "-h", "--help":
		printUsage(stdout)
		return ExitOK
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		printUsage(stderr)
		return ExitBlocked
	}
}

func runCommand(ctx context.Context, interrupt <-chan struct{}, args []string, stdout, stderr io.Writer) int {
	flags := newFlagSet("run", stderr)
	options := defaultRunOptions()
	options.Interrupt = interrupt
	var planSeed, releaseSeed int64
	var force string
	var exact bool
	flags.StringVar(&options.RunsRoot, "runs-root", options.RunsRoot, "root for new runs and for list")
	flags.StringVar(&options.RunDir, "run-dir", "", "resume an existing run directory")
	flags.BoolVar(&options.NewRun, "new-run", false, "allocate a new run directory even on a run_id match")
	flags.StringVar(&options.ExternalDataset, "external-dataset", "", "CADEvolve Parquet cache path or URI")
	flags.StringVar(&options.ExternalDatasetRevision, "external-dataset-revision", "", "expected upstream revision")
	flags.StringVar(&options.SelectionPolicy, "selection-policy", "", "selection policy file, including the seed")
	flags.Int64Var(&planSeed, "plan-seed", 0, "deterministic task quota plan seed")
	flags.Int64Var(&releaseSeed, "release-seed", 0, "RenderConfig.release_seed")
	flags.StringVar((*string)(&options.Scope), "scope", string(options.Scope), "p0, p1, or p2")
	flags.StringVar(&options.Balance, "balance", options.Balance, "balance policy file")
	flags.StringVar(&options.Checks, "checks", options.Checks, "check policy file")
	flags.StringVar(&options.Prompts, "prompts", options.Prompts, "prompt template file")
	flags.StringVar(&options.TolerancePolicy, "tolerance-policy", options.TolerancePolicy, "tolerance policy file")
	flags.StringVar(&options.ScopeConstants, "scope-constants", options.ScopeConstants, "implementation-scope constants file")
	flags.StringVar(&options.CoverageFixtures, "coverage-fixtures", options.CoverageFixtures, "committed coverage fixture set the support table is derived over")
	flags.StringVar(&options.Invalidations, "invalidations", options.Invalidations, "declared dev cache invalidation rules directory")
	flags.StringVar(&options.ExternalBenchmark, "external-benchmark", "", "pinned external benchmark program set")
	flags.StringVar(&options.ExternalBenchmarkID, "external-benchmark-id", "", "benchmark name")
	flags.StringVar(&options.ExternalBenchmarkRevision, "external-benchmark-revision", "", "benchmark revision")
	flags.StringVar(&options.ExternalBenchmarkSplit, "external-benchmark-split", "", "declared benchmark split")
	flags.StringVar(&options.ReviewLedger, "review-ledger", "", "dataset release task review ledger read by 05 under the full validation mode")
	flags.StringVar(&options.ResidualLedger, "residual-ledger", "", "dataset release geometry residual ledger read by 05 under the full validation mode")
	flags.StringVar(&options.KnownMisses, "known-misses", "", "JSON document of enforced release-check misses the owner accepts")
	flags.StringVar(&options.AcceptedAbsences, "accepted-absences", "", "JSON document of extractor_gap absence rows the owner accepts")
	flags.BoolVar(&options.DevSample, "dev-sample", false, "run the dev sample mode: 500 tasks from the first 100 programs, never a release")
	flags.IntVar(&options.AddTasks, "add-tasks", 0, "raise the release target by N in the same run and a new plan revision")
	flags.StringVar(&options.From, "from", "", "first pipeline stage doc stem")
	flags.StringVar(&options.To, "to", "", "last pipeline stage doc stem")
	flags.StringVar(&force, "force", "", "comma-separated pipeline stage stems or all")
	flags.IntVar(&options.Jobs, "jobs", options.Jobs, "maximum concurrent logic passes")
	flags.IntVar(&options.CadQueryJobs, "cadquery-jobs", options.CadQueryJobs, "maximum concurrent 02b CadQuery children; 0 follows --jobs")
	flags.IntVar(&options.ShardCount, "shard-count", options.ShardCount, "journal shards")
	flags.DurationVar(&options.FlushInterval, "flush-interval", options.FlushInterval, "maximum interval between Parquet commits")
	flags.Int64Var(&options.FlushRows, "flush-rows", options.FlushRows, "maximum rows between Parquet commits")
	flags.StringVar(&options.CacheDir, "cache-dir", "", "shared cache directory")
	flags.BoolVar(&exact, "exact", false, "use the exact unit identity; never read a dev entry")
	flags.BoolVar(&options.DryRun, "dry-run", false, "write the 02b dev reuse plan and stop, without executing a unit")
	flags.BoolVar(&options.NoCache, "no-cache", false, "disable the shared cache")
	flags.StringVar((*string)(&options.LogLevel), "log-level", string(options.LogLevel), "debug, info, warn, or error")

	if code := parseFlags(flags, args); code != ExitOK {
		return code
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %v\n", flags.Args())
		return ExitBlocked
	}
	visited := make(map[string]bool)
	flags.Visit(func(visitedFlag *flag.Flag) { visited[visitedFlag.Name] = true })
	if visited["plan-seed"] {
		options.PlanSeed = &planSeed
	}
	if visited["release-seed"] {
		options.ReleaseSeed = &releaseSeed
	}
	if exact {
		options.CacheMode = CacheModeExact
	}
	options.Force = splitForce(force)
	if options.DevSample && !visited["checks"] {
		options.Checks = DevSampleChecksPath
	}
	if options.AddTasks > 0 && visited["from"] {
		fromIndex, ok := selectableIndex(iocontracts.PipelineStageStem(options.From))
		topUpIndex, _ := selectableIndex(iocontracts.Stem03aAllocateTaskQuotas)
		if !ok || fromIndex < topUpIndex {
			fmt.Fprintf(stderr, "usage: --add-tasks starts at %s; --from %q would re-run an earlier pipeline stage\n",
				iocontracts.Stem03aAllocateTaskQuotas, options.From)
			return ExitBlocked
		}
	}
	options = options.normalized()

	if err := options.Validate(); err != nil {
		return reportError(err, stderr)
	}
	if err := Run(ctx, options, stdout); err != nil {
		return reportError(err, stderr)
	}
	return ExitOK
}

func statusCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := newFlagSet("status", stderr)
	var runDir string
	flags.StringVar(&runDir, "run-dir", "", "existing run directory")
	if code := parseFlags(flags, args); code != ExitOK {
		return code
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %v\n", flags.Args())
		return ExitBlocked
	}
	if runDir == "" {
		fmt.Fprintln(stderr, "status: --run-dir is required")
		return ExitBlocked
	}
	if err := Status(ctx, runDir, stdout); err != nil {
		return reportError(err, stderr)
	}
	return ExitOK
}

func listCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := newFlagSet("list", stderr)
	runsRoot := "runs"
	flags.StringVar(&runsRoot, "runs-root", runsRoot, "root for run directories")
	if code := parseFlags(flags, args); code != ExitOK {
		return code
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %v\n", flags.Args())
		return ExitBlocked
	}
	if err := List(ctx, runsRoot, stdout); err != nil {
		return reportError(err, stderr)
	}
	return ExitOK
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintf(stderr, "usage: generator %s [flags]\n", name)
		flags.PrintDefaults()
	}
	return flags
}

func parseFlags(flags *flag.FlagSet, args []string) int {
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitBlocked
	}
	return ExitOK
}

// reportError turns an error into the process exit code. Every failure exits 1
// except an interrupt; a UsageError keeps a "usage: " prefix so a log reader can
// tell a malformed invocation from a blocked run without a second code.
func reportError(err error, stderr io.Writer) int {
	var usage *UsageError
	if errors.As(err, &usage) {
		fmt.Fprintf(stderr, "usage: %s\n", usage)
		return ExitBlocked
	}
	if errors.Is(err, context.Canceled) {
		fmt.Fprintln(stderr, "interrupted")
		return ExitInterrupted
	}
	fmt.Fprintln(stderr, err)
	return ExitBlocked
}

func splitForce(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	stages := make([]string, 0, len(parts))
	for _, part := range parts {
		pipelineStage := strings.TrimSpace(part)
		if pipelineStage != "" {
			stages = append(stages, pipelineStage)
		}
	}
	return stages
}

// defaultRunOptions returns the values `generator run` uses when a flag is
// omitted. --scope defaults to P1; the balance and scope-constants paths are
// filled from it by normalized.
func defaultRunOptions() RunOptions {
	return RunOptions{
		RunsRoot:         "runs",
		Scope:            ScopeP1,
		Balance:          "",
		Checks:           "generator/config/release-checks.yaml",
		Prompts:          "generator/config/prompts.yaml",
		TolerancePolicy:  "generator/config/tolerance.yaml",
		ScopeConstants:   "",
		CoverageFixtures: DefaultCoverageFixturesPath,
		Invalidations:    "generator/config/invalidations",
		Jobs:             runtime.NumCPU(),
		ShardCount:       DefaultShardCount,
		FlushInterval:    30 * time.Second,
		FlushRows:        10000,
		CacheMode:        CacheModeDev,
		LogLevel:         LogLevelInfo,
	}
}

// normalized applies the mode defaults a programmatic caller does not repeat.
// The CLI records an explicit --from; this only fills the top-up range.
func (o RunOptions) normalized() RunOptions {
	if o.Balance == "" {
		o.Balance = filepath.Join("generator/config", string(o.Scope), "balance.yaml")
	}
	if o.ScopeConstants == "" {
		o.ScopeConstants = defaultScopeConstantsPath(o.Scope)
	}
	if o.AddTasks > 0 && o.From == "" {
		o.From = string(iocontracts.Stem03aAllocateTaskQuotas)
	}
	return o
}

// defaultScopeConstantsPath returns the scope's record: P0 keeps the root file,
// and P1 has its own under p1/.
func defaultScopeConstantsPath(scope Scope) string {
	if scope == ScopeP0 {
		return "generator/config/scope-constants.yaml"
	}
	return filepath.Join("generator/config", string(scope), "scope-constants.yaml")
}

// Validate reports whether the run can start.
func (o RunOptions) Validate() error {
	required := []struct {
		name  string
		value string
	}{
		{"--external-dataset", o.ExternalDataset},
		{"--external-dataset-revision", o.ExternalDatasetRevision},
		{"--selection-policy", o.SelectionPolicy},
	}
	for _, field := range required {
		if strings.TrimSpace(field.value) == "" {
			return &UsageError{Message: field.name + " is required"}
		}
	}
	if o.PlanSeed == nil {
		return &UsageError{Message: "--plan-seed is required"}
	}
	if o.ReleaseSeed == nil {
		return &UsageError{Message: "--release-seed is required"}
	}
	switch o.Scope {
	case ScopeP0, ScopeP1, ScopeP2:
	default:
		return &UsageError{Message: fmt.Sprintf("--scope must be p0, p1, or p2, got %q", o.Scope)}
	}
	switch o.LogLevel {
	case LogLevelDebug, LogLevelInfo, LogLevelWarn, LogLevelError:
	default:
		return &UsageError{Message: fmt.Sprintf("--log-level must be debug, info, warn, or error, got %q", o.LogLevel)}
	}
	if o.NewRun && o.RunDir != "" {
		return &UsageError{Message: "--new-run and --run-dir are incompatible"}
	}
	if o.AddTasks < 0 {
		return &UsageError{Message: fmt.Sprintf("--add-tasks is %d, minimum is 0", o.AddTasks)}
	}
	if o.AddTasks > 0 && o.DryRun {
		return &UsageError{Message: "--add-tasks and --dry-run are incompatible"}
	}
	if o.AddTasks > 0 && o.isForced(iocontracts.Stem03aAllocateTaskQuotas) {
		return &UsageError{Message: "--add-tasks appends a plan revision; --force 03a-allocate-task-quotas is incompatible"}
	}
	if o.AddTasks > 0 && o.From != "" {
		fromIndex, fromOK := selectableIndex(iocontracts.PipelineStageStem(o.From))
		topUpIndex, _ := selectableIndex(iocontracts.Stem03aAllocateTaskQuotas)
		if fromOK && fromIndex < topUpIndex {
			return &UsageError{Message: fmt.Sprintf(
				"--add-tasks starts at %s; --from %q would re-run an earlier pipeline stage",
				iocontracts.Stem03aAllocateTaskQuotas, o.From,
			)}
		}
	}
	if o.RunDir != "" {
		if err := validateRunDir(o.RunDir); err != nil {
			return err
		}
	}
	if err := o.validateRange(); err != nil {
		return err
	}
	if err := o.validateForce(); err != nil {
		return err
	}
	if o.Jobs < 0 {
		return &UsageError{Message: fmt.Sprintf("--jobs is %d, minimum is 0", o.Jobs)}
	}
	if o.CadQueryJobs < 0 {
		return &UsageError{Message: fmt.Sprintf("--cadquery-jobs is %d, minimum is 0", o.CadQueryJobs)}
	}
	if o.ShardCount < 1 {
		return &UsageError{Message: fmt.Sprintf("--shard-count is %d, minimum is 1", o.ShardCount)}
	}
	if o.FlushInterval <= 0 {
		return &UsageError{Message: fmt.Sprintf("--flush-interval is %s, must be positive", o.FlushInterval)}
	}
	if o.FlushRows < 1 {
		return &UsageError{Message: fmt.Sprintf("--flush-rows is %d, minimum is 1", o.FlushRows)}
	}
	if o.ExternalBenchmark != "" && o.Scope != ScopeP1 {
		return &UsageError{Message: "--external-benchmark is a P1 input; a P0 run does not pass it"}
	}
	return nil
}

// PipelineStageConcurrency returns the number of concurrent passes for one
// pipeline stage. A non-positive Jobs selects the host's logical CPU count. A
// sharded pipeline stage is capped by the journal shard count. 02b execute
// CadQuery uses CadQueryJobs when it is positive, so the cheap logic stages can
// use more workers without multiplying OCP children.
func (o RunOptions) PipelineStageConcurrency(pipelineStage iocontracts.PipelineStageStem) int {
	jobs := o.Jobs
	if pipelineStage == iocontracts.Stem02bExecuteCadQuery && o.CadQueryJobs > 0 {
		jobs = o.CadQueryJobs
	}
	if jobs <= 0 {
		jobs = runtime.NumCPU()
	}
	shardCount := o.ShardCount
	if shardCount <= 0 {
		shardCount = DefaultShardCount
	}
	if iocontracts.ShardedStages[pipelineStage] && shardCount < jobs {
		jobs = shardCount
	}
	return jobs
}

// MemoryBoundJobs returns how many 02b children fit in available memory.
func MemoryBoundJobs(availableMemory, memoryLimit, workerResident int64) int {
	if availableMemory <= 0 {
		return 0
	}
	perChild := memoryLimit + workerResident
	if perChild <= 0 {
		return 0
	}
	return int(availableMemory / perChild)
}

// Selects reports whether the run range includes one selectable pipeline stage.
func (o RunOptions) Selects(pipelineStage string) bool {
	from, to := o.rangeBounds()
	fromIndex, fromOK := selectableIndex(from)
	toIndex, toOK := selectableIndex(to)
	pipelineStageIndex, pipelineStageOK := selectableIndex(iocontracts.PipelineStageStem(pipelineStage))
	if !fromOK || !toOK || !pipelineStageOK {
		return false
	}
	return pipelineStageIndex >= fromIndex && pipelineStageIndex <= toIndex
}

func (o RunOptions) rangeBounds() (iocontracts.PipelineStageStem, iocontracts.PipelineStageStem) {
	from := iocontracts.PipelineStageStem(o.From)
	if from == "" {
		from = iocontracts.SelectableStages[0]
	}
	to := iocontracts.PipelineStageStem(o.To)
	if to == "" {
		to = iocontracts.SelectableStages[len(iocontracts.SelectableStages)-1]
	}
	return from, to
}

func (o RunOptions) validateRange() error {
	fromIndex := 0
	toIndex := len(iocontracts.SelectableStages) - 1
	if o.From != "" {
		index, ok := selectableIndex(iocontracts.PipelineStageStem(o.From))
		if !ok {
			return &UsageError{Message: fmt.Sprintf("--from %q is not a selectable pipeline stage", o.From)}
		}
		fromIndex = index
	}
	if o.To != "" {
		index, ok := selectableIndex(iocontracts.PipelineStageStem(o.To))
		if !ok {
			return &UsageError{Message: fmt.Sprintf("--to %q is not a selectable pipeline stage", o.To)}
		}
		toIndex = index
	}
	if fromIndex > toIndex {
		return &UsageError{Message: fmt.Sprintf("--from %q is after --to %q", o.From, o.To)}
	}
	return nil
}

func (o RunOptions) validateForce() error {
	if len(o.Force) == 0 {
		return nil
	}
	if len(o.Force) > 1 {
		for _, pipelineStage := range o.Force {
			if pipelineStage == "all" {
				return &UsageError{Message: "--force all cannot be combined with other stages"}
			}
		}
	}
	for _, pipelineStage := range o.Force {
		if pipelineStage == "all" {
			continue
		}
		if _, ok := allIndex(iocontracts.PipelineStageStem(pipelineStage)); !ok {
			return &UsageError{Message: fmt.Sprintf("--force names unknown pipeline stage %q", pipelineStage)}
		}
	}
	return nil
}

func selectableIndex(pipelineStage iocontracts.PipelineStageStem) (int, bool) {
	for index, candidate := range iocontracts.SelectableStages {
		if candidate == pipelineStage {
			return index, true
		}
	}
	return 0, false
}

func allIndex(pipelineStage iocontracts.PipelineStageStem) (int, bool) {
	for index, candidate := range iocontracts.AllStages {
		if candidate == pipelineStage {
			return index, true
		}
	}
	return 0, false
}

func NewFlagSet(name string, stderr io.Writer) *flag.FlagSet { return newFlagSet(name, stderr) }

func (o RunOptions) isForced(pipelineStage iocontracts.PipelineStageStem) bool {
	for _, forced := range o.Force {
		if forced == "all" || forced == string(pipelineStage) {
			return true
		}
	}
	return false
}

func validateRunDir(runDir string) error {
	base := filepath.Base(runDir)
	if !runDirectoryPattern.MatchString(base) {
		return &UsageError{Message: fmt.Sprintf("--run-dir basename %q does not match run<NNNN>", base)}
	}
	info, err := os.Stat(runDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &UsageError{Message: fmt.Sprintf("--run-dir %q does not exist", runDir)}
		}
		return &UsageError{Message: fmt.Sprintf("--run-dir %q: %v", runDir, err)}
	}
	if !info.IsDir() {
		return &UsageError{Message: fmt.Sprintf("--run-dir %q is not a directory", runDir)}
	}
	return nil
}

func printUsage(output io.Writer) {
	fmt.Fprintln(output, `usage:
  generator run [flags]
  generator status --run-dir <runs_root>/run<NNNN>
  generator list [--runs-root <path>]
  generator eval prompt-only --release <release.parquet> --out <prompt-only.parquet>
  generator eval grade --release <release.parquet> --responses <responses.jsonl> --out <grades.parquet>
  generator version`)
}
