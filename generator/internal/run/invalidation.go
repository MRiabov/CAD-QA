package run

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	"gopkg.in/yaml.v3"
)

const invalidationSchemaVersion = 1

// runtimeSelection is the AST-derived part of a unit's selection record: the
// operations and families a declared rule can match.
type runtimeSelection struct {
	Methods        []string `json:"methods"`
	OperationKinds []string `json:"operation_kinds"`
	FeatureKinds   []string `json:"feature_kinds"`
	StateCount     int      `json:"state_count"`
}

// runtimeSelectionFromDocument reads the operation vocabulary a rule can name.
func runtimeSelectionFromDocument(document iocontracts.ASTDocument, plan runtimeCapturePlan) runtimeSelection {
	selection := runtimeSelection{StateCount: plan.CapturedStates}
	for _, operation := range document.Operations {
		if operation.Method != "" {
			selection.Methods = append(selection.Methods, operation.Method)
		}
		if operation.OperationKind != "" {
			selection.OperationKinds = append(selection.OperationKinds, operation.OperationKind)
		}
		if operation.FeatureKind != nil && *operation.FeatureKind != "" {
			selection.FeatureKinds = append(selection.FeatureKinds, *operation.FeatureKind)
		}
	}
	slices.Sort(selection.Methods)
	selection.Methods = slices.Compact(selection.Methods)
	slices.Sort(selection.OperationKinds)
	selection.OperationKinds = slices.Compact(selection.OperationKinds)
	slices.Sort(selection.FeatureKinds)
	selection.FeatureKinds = slices.Compact(selection.FeatureKinds)
	return selection
}

// invalidationRule is one declared change: it names the changed atom and the
// selection criteria of the units the change demands.
type invalidationRule struct {
	SchemaVersion int                           `yaml:"schema_version"`
	ID            string                        `yaml:"id"`
	PipelineStage iocontracts.PipelineStageStem `yaml:"pipeline_stage"`
	Change        invalidationChange            `yaml:"change"`
	When          invalidationWhen              `yaml:"when"`
	Reason        string                        `yaml:"reason"`
}

type invalidationChange struct {
	Atom string `yaml:"atom"`
	From string `yaml:"from"`
	To   string `yaml:"to"`
}

type invalidationWhen struct {
	All                bool               `yaml:"all"`
	ProgramsAny        []string           `yaml:"programs_any"`
	ASTMethodsAny      []string           `yaml:"ast_methods_any"`
	OperationKindsAny  []string           `yaml:"operation_kinds_any"`
	FeatureKindsAny    []string           `yaml:"feature_kinds_any"`
	CaptureFamiliesAny []string           `yaml:"capture_families_any"`
	StateCountGTE      *int               `yaml:"state_count_gte"`
	AnyState           *invalidationState `yaml:"any_state"`
	RuntimeStatusAny   []string           `yaml:"runtime_status_any"`
}

type invalidationState struct {
	FaceCountGTE   *int64   `yaml:"face_count_gte"`
	EdgeCountGTE   *int64   `yaml:"edge_count_gte"`
	VertexCountGTE *int64   `yaml:"vertex_count_gte"`
	VolumeGTE      *float64 `yaml:"volume_gte"`
	IsValid        *bool    `yaml:"is_valid"`
}

// knownInvalidationAtoms is the closed atom vocabulary. A rule that names an
// atom outside it is an input error, not a silent no-op.
var knownInvalidationAtoms = []string{
	"ast_extractor",
	"ast_schema",
	"cadquery",
	"canonicalization",
	"implementation_scope",
	"ocp",
	"python",
	"runtime_extractor",
	"runtime_schema",
	"execution_environment.memory_limit_bytes",
	"execution_environment.os_arch",
	"execution_environment.timeout_seconds",
	"execution_environment.worker_preload",
	"execution_environment.worker_request_limit",
	"scope_constants.max_anchor_class_size",
	"scope_constants.probe_attempt_limit",
	"scope_constants.probe_grid_mm",
	"scope_constants.probe_offset_limit_mm",
	"scope_constants.probe_sampling_tolerance_mm",
}

var captureFamilyNames = []string{"state", "workplane", "selector", "record"}

// loadInvalidations reads every YAML rule in one directory. A missing
// directory is no rules; a malformed rule is an input error.
func loadInvalidations(directory string) ([]invalidationRule, error) {
	if directory == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read invalidations %s: %w", directory, err)
	}
	rules := make([]invalidationRule, 0, len(entries))
	ids := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		path := filepath.Join(directory, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read invalidation %s: %w", path, err)
		}
		decoder := yaml.NewDecoder(bytes.NewReader(data))
		decoder.KnownFields(true)
		var rule invalidationRule
		if err := decoder.Decode(&rule); err != nil {
			return nil, fmt.Errorf("decode invalidation %s: %w", path, err)
		}
		if err := rule.validate(); err != nil {
			return nil, fmt.Errorf("validate invalidation %s: %w", path, err)
		}
		if ids[rule.ID] {
			return nil, fmt.Errorf("duplicate invalidation id %q", rule.ID)
		}
		ids[rule.ID] = true
		rules = append(rules, rule)
	}
	slices.SortFunc(rules, func(left, right invalidationRule) int {
		return strings.Compare(left.ID, right.ID)
	})
	return rules, nil
}

func (rule invalidationRule) validate() error {
	if rule.SchemaVersion != invalidationSchemaVersion {
		return fmt.Errorf("schema_version is %d, want %d", rule.SchemaVersion, invalidationSchemaVersion)
	}
	if rule.ID == "" {
		return errors.New("id is empty")
	}
	if !slices.Contains(iocontracts.SelectableStages, rule.PipelineStage) {
		return fmt.Errorf("pipeline_stage %q is not a selectable pipeline stage", rule.PipelineStage)
	}
	if !slices.Contains(knownInvalidationAtoms, rule.Change.Atom) {
		return fmt.Errorf("change.atom %q is not a known atom", rule.Change.Atom)
	}
	if rule.Change.From == "" || rule.Change.To == "" {
		return errors.New("change.from and change.to are required")
	}
	if rule.Reason == "" {
		return errors.New("reason is required")
	}
	return rule.When.validate()
}

func (when invalidationWhen) validate() error {
	if when.All {
		if when.hasCriteria() {
			return errors.New("when.all cannot be combined with criteria")
		}
		return nil
	}
	if !when.hasCriteria() {
		return errors.New("when has no criteria")
	}
	if when.StateCountGTE != nil && *when.StateCountGTE < 0 {
		return errors.New("when.state_count_gte is negative")
	}
	for _, family := range when.CaptureFamiliesAny {
		if !slices.Contains(captureFamilyNames, family) {
			return fmt.Errorf("capture family %q is unknown", family)
		}
	}
	for _, status := range when.RuntimeStatusAny {
		if status != string(iocontracts.RuntimeStatusSuccess) && status != string(iocontracts.RuntimeStatusFailure) {
			return fmt.Errorf("runtime status %q is unknown", status)
		}
	}
	if when.AnyState != nil {
		if when.AnyState.isEmpty() {
			return errors.New("when.any_state has no criteria")
		}
		if when.AnyState.FaceCountGTE != nil && *when.AnyState.FaceCountGTE < 0 {
			return errors.New("when.any_state.face_count_gte is negative")
		}
		if when.AnyState.EdgeCountGTE != nil && *when.AnyState.EdgeCountGTE < 0 {
			return errors.New("when.any_state.edge_count_gte is negative")
		}
		if when.AnyState.VertexCountGTE != nil && *when.AnyState.VertexCountGTE < 0 {
			return errors.New("when.any_state.vertex_count_gte is negative")
		}
	}
	return nil
}

func (when invalidationWhen) hasCriteria() bool {
	return len(when.ProgramsAny) > 0 ||
		len(when.ASTMethodsAny) > 0 ||
		len(when.OperationKindsAny) > 0 ||
		len(when.FeatureKindsAny) > 0 ||
		len(when.CaptureFamiliesAny) > 0 ||
		when.StateCountGTE != nil ||
		when.AnyState != nil ||
		len(when.RuntimeStatusAny) > 0
}

func (state invalidationState) isEmpty() bool {
	return state.FaceCountGTE == nil &&
		state.EdgeCountGTE == nil &&
		state.VertexCountGTE == nil &&
		state.VolumeGTE == nil &&
		state.IsValid == nil
}

// invalidationProfile is the selection record a rule is evaluated against.
type invalidationProfile struct {
	ProgramSHA256 string
	Selection     runtimeSelection
	Plan          runtimeCapturePlan
	States        []iocontracts.RuntimeStateRow
	Status        iocontracts.RuntimeStatus
}

// matches reports whether the rule's atom change applies to one unit and the
// unit's selection record satisfies the criteria.
func (rule invalidationRule) matches(environment *environment, provenance runtimeDevProvenance, record invalidationProfile) bool {
	old, ok := provenanceAtom(provenance, rule.Change.Atom)
	if !ok || old != rule.Change.From {
		return false
	}
	current, ok := environment.currentAtom(rule.Change.Atom)
	if !ok || current != rule.Change.To {
		return false
	}
	return rule.When.matches(record)
}

func (when invalidationWhen) matches(record invalidationProfile) bool {
	if when.All {
		return true
	}
	if len(when.ProgramsAny) > 0 && !slices.Contains(when.ProgramsAny, record.ProgramSHA256) {
		return false
	}
	if len(when.ASTMethodsAny) > 0 && !intersects(when.ASTMethodsAny, record.Selection.Methods) {
		return false
	}
	if len(when.OperationKindsAny) > 0 && !intersects(when.OperationKindsAny, record.Selection.OperationKinds) {
		return false
	}
	if len(when.FeatureKindsAny) > 0 && !intersects(when.FeatureKindsAny, record.Selection.FeatureKinds) {
		return false
	}
	if len(when.CaptureFamiliesAny) > 0 && !intersects(when.CaptureFamiliesAny, captureFamilies(record.Plan)) {
		return false
	}
	if when.StateCountGTE != nil && record.Selection.StateCount < *when.StateCountGTE {
		return false
	}
	if len(when.RuntimeStatusAny) > 0 && !slices.Contains(when.RuntimeStatusAny, string(record.Status)) {
		return false
	}
	if when.AnyState != nil && !anyStateMatches(*when.AnyState, record.States) {
		return false
	}
	return true
}

func captureFamilies(plan runtimeCapturePlan) []string {
	families := make([]string, 0, 4)
	if plan.CapturedStates > 0 {
		families = append(families, "state")
	}
	if plan.CadQueryWorkplane {
		families = append(families, "workplane")
	}
	if plan.CadQuerySelector {
		families = append(families, "selector")
	}
	if plan.CadQueryProfile {
		families = append(families, "record")
	}
	return families
}

func anyStateMatches(predicate invalidationState, states []iocontracts.RuntimeStateRow) bool {
	for _, state := range states {
		if predicate.FaceCountGTE != nil && state.FaceCount < *predicate.FaceCountGTE {
			continue
		}
		if predicate.EdgeCountGTE != nil && state.EdgeCount < *predicate.EdgeCountGTE {
			continue
		}
		if predicate.VertexCountGTE != nil && state.VertexCount < *predicate.VertexCountGTE {
			continue
		}
		if predicate.VolumeGTE != nil && state.Volume < *predicate.VolumeGTE {
			continue
		}
		if predicate.IsValid != nil && state.IsValid != *predicate.IsValid {
			continue
		}
		return true
	}
	return false
}

func intersects(wanted, have []string) bool {
	for _, value := range wanted {
		if slices.Contains(have, value) {
			return true
		}
	}
	return false
}

// currentAtom returns the run's value for one atom.
func (e *environment) currentAtom(atom string) (string, bool) {
	versions := e.manifest.ComponentVersions
	switch atom {
	case "ast_extractor":
		return versions.ASTExtractor, true
	case "ast_schema":
		return iocontracts.ASTSchemaVersion, true
	case "cadquery":
		return versions.CadQuery, true
	case "canonicalization":
		return versions.Canonicalization, true
	case "implementation_scope":
		return string(e.manifest.ImplementationScope), true
	case "ocp":
		return versions.OCP, true
	case "python":
		return versions.Python, true
	case "runtime_extractor":
		return versions.RuntimeExtractor, true
	case "runtime_schema":
		return iocontracts.RuntimeSchemaVersion, true
	case "execution_environment.memory_limit_bytes":
		return strconv.FormatInt(e.manifest.ExecutionEnvironment.MemoryLimitBytes, 10), true
	case "execution_environment.os_arch":
		return e.manifest.ExecutionEnvironment.OSArch, true
	case "execution_environment.timeout_seconds":
		return strconv.Itoa(int(e.manifest.ExecutionEnvironment.TimeoutSeconds)), true
	case "execution_environment.worker_preload":
		return strconv.FormatBool(e.manifest.ExecutionEnvironment.WorkerPreload), true
	case "execution_environment.worker_request_limit":
		return strconv.Itoa(e.manifest.ExecutionEnvironment.WorkerRequestLimit), true
	}
	scope, err := e.cadqueryScopeConstants()
	if err != nil {
		return "", false
	}
	return scopeConstantAtom(atom, runtimeScopeConstants{
		MaxAnchorClassSize:       scope.maxAnchorClassSize,
		ProbeGridMM:              scope.probeGridMM,
		ProbeSamplingToleranceMM: scope.probeSamplingToleranceMM,
		ProbeOffsetLimitMM:       scope.probeOffsetLimitMM,
		ProbeAttemptLimit:        scope.probeAttemptLimit,
	})
}

// provenanceAtom returns the atom value an entry was produced under.
func provenanceAtom(provenance runtimeDevProvenance, atom string) (string, bool) {
	versions := provenance.ComponentVersions
	switch atom {
	case "ast_extractor":
		return versions.ASTExtractor, true
	case "ast_schema":
		return iocontracts.ASTSchemaVersion, true
	case "cadquery":
		return versions.CadQuery, true
	case "canonicalization":
		return versions.Canonicalization, true
	case "implementation_scope":
		return string(provenance.ImplementationScope), true
	case "ocp":
		return versions.OCP, true
	case "python":
		return versions.Python, true
	case "runtime_extractor":
		return versions.RuntimeExtractor, true
	case "runtime_schema":
		return iocontracts.RuntimeSchemaVersion, true
	case "execution_environment.memory_limit_bytes":
		return strconv.FormatInt(provenance.ExecutionEnvironment.MemoryLimitBytes, 10), true
	case "execution_environment.os_arch":
		return provenance.ExecutionEnvironment.OSArch, true
	case "execution_environment.timeout_seconds":
		return strconv.Itoa(int(provenance.ExecutionEnvironment.TimeoutSeconds)), true
	case "execution_environment.worker_preload":
		return strconv.FormatBool(provenance.ExecutionEnvironment.WorkerPreload), true
	case "execution_environment.worker_request_limit":
		return strconv.Itoa(provenance.ExecutionEnvironment.WorkerRequestLimit), true
	}
	return scopeConstantAtom(atom, provenance.ScopeConstants)
}

func scopeConstantAtom(atom string, scope runtimeScopeConstants) (string, bool) {
	switch atom {
	case "scope_constants.max_anchor_class_size":
		return strconv.Itoa(scope.MaxAnchorClassSize), true
	case "scope_constants.probe_attempt_limit":
		return strconv.Itoa(scope.ProbeAttemptLimit), true
	case "scope_constants.probe_grid_mm":
		return strconv.FormatFloat(scope.ProbeGridMM, 'g', -1, 64), true
	case "scope_constants.probe_offset_limit_mm":
		return strconv.FormatFloat(scope.ProbeOffsetLimitMM, 'g', -1, 64), true
	case "scope_constants.probe_sampling_tolerance_mm":
		return strconv.FormatFloat(scope.ProbeSamplingToleranceMM, 'g', -1, 64), true
	}
	return "", false
}

// devRecomputeDecision reports whether a declared rule demands a recompute of
// one dev entry, and which atom transitions no rule declares. A missing
// provenance is not a rule match: the entry is reused.
func (e *environment) devRecomputeDecision(programSHA256 string, selection runtimeSelection, devKey iocontracts.Sha256) (bool, string, string, []string, error) {
	provenance, ok, err := e.readRuntimeDevProvenance(devKey)
	if err != nil || !ok {
		return false, "", "", nil, err
	}
	undeclared := e.undeclaredAtoms(provenance)
	if len(e.invalidationRules) == 0 {
		return false, "", "", undeclared, nil
	}
	states, err := e.readRuntimeDevStates(devKey)
	if err != nil {
		return false, "", "", undeclared, err
	}
	record := invalidationProfile{
		ProgramSHA256: programSHA256,
		Selection:     selection,
		Plan:          provenance.CapturePlan,
		States:        states,
		Status:        provenance.RuntimeStatus,
	}
	for _, rule := range e.invalidationRules {
		if rule.PipelineStage != iocontracts.Stem02bExecuteCadQuery {
			continue
		}
		if rule.matches(e, provenance, record) {
			return true, rule.ID, rule.Change.Atom, nil, nil
		}
	}
	return false, "", "", undeclared, nil
}

// undeclaredAtoms lists the atoms whose current run value differs from what the
// dev entry recorded and whose transition no rule of that pipeline stage
// declares. An
// atom a rule names but whose criteria exclude this unit is declared: the rule
// is the analyst's statement that the change is scoped. An atom with no rule
// covering its transition is the undeclared reuse the finish line reports.
func (e *environment) undeclaredAtoms(provenance runtimeDevProvenance) []string {
	undeclared := make([]string, 0, len(knownInvalidationAtoms))
	for _, atom := range knownInvalidationAtoms {
		old, ok := provenanceAtom(provenance, atom)
		if !ok {
			continue
		}
		current, ok := e.currentAtom(atom)
		if !ok || old == current {
			continue
		}
		if e.transitionDeclared(atom, old, current) {
			continue
		}
		undeclared = append(undeclared, atom)
	}
	return undeclared
}

// transitionDeclared reports whether any rule of that pipeline stage names this
// exact atom transition, whether or not the rule selects the unit.
func (e *environment) transitionDeclared(atom, from, to string) bool {
	for _, rule := range e.invalidationRules {
		if rule.PipelineStage != iocontracts.Stem02bExecuteCadQuery {
			continue
		}
		if rule.Change.Atom == atom && rule.Change.From == from && rule.Change.To == to {
			return true
		}
	}
	return false
}

func (e *environment) readRuntimeDevProvenance(devKey iocontracts.Sha256) (runtimeDevProvenance, bool, error) {
	var provenance runtimeDevProvenance
	path := e.cache.DevProvenancePath(iocontracts.Stem02bExecuteCadQuery, devKey)
	if err := shared.ReadJSONFile(path, &provenance); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return runtimeDevProvenance{}, false, nil
		}
		return runtimeDevProvenance{}, false, err
	}
	return provenance, true, nil
}

func (e *environment) readRuntimeDevStates(devKey iocontracts.Sha256) ([]iocontracts.RuntimeStateRow, error) {
	path := filepath.Join(e.cache.DevEntryPartDirectory(iocontracts.Stem02bExecuteCadQuery, devKey), "runtime_states.parquet")
	return shared.ReadParquetIfExists[iocontracts.RuntimeStateRow](path)
}
