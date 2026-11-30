package validate_and_export_release

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// resolvedBound is one release-check bound after resolution against
// balance.yaml. A scalar bound applies to every measured value; a mapping
// bound is indexed by the dimension value, which is what "a path that names a
// mapping is indexed by the dimension value" means
// (05-validate-and-export-release/release-checks.md#bound-references).
type resolvedBound struct {
	scalar  *float64
	mapping map[string]float64
}

// forValue returns the bound that applies to one dimension value.
func (b resolvedBound) forValue(value string) (float64, bool, error) {
	if b.scalar != nil {
		return *b.scalar, true, nil
	}
	if b.mapping == nil {
		return 0, false, nil
	}
	resolved, ok := b.mapping[value]
	if !ok {
		return 0, false, fmt.Errorf("bound has no entry for %q", value)
	}
	return resolved, true, nil
}

// keys returns the mapping keys in sorted order, so a report row set does not
// depend on map order.
func (b resolvedBound) keys() []string {
	keys := make([]string, 0, len(b.mapping))
	for key := range b.mapping {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// resolveBound resolves one raw bound. A dotted path that does not name a
// balance.yaml field is a policy error, so a typo cannot fall back to a
// default.
func resolveBound(raw shared.Bound, balance shared.BalancePolicy) (resolvedBound, error) {
	if raw.IsNumber() {
		number, err := raw.Number()
		if err != nil {
			return resolvedBound{}, err
		}
		return resolvedBound{scalar: &number}, nil
	}
	return resolvePath(raw.Raw, balance)
}

func resolvePath(path string, balance shared.BalancePolicy) (resolvedBound, error) {
	switch path {
	case "task_reasoning_step_share":
		return mappingBound(balance.TaskReasoningStepShare, path)
	case "task_reasoning_step_share_p0_fallback":
		return mappingBound(balance.TaskReasoningStepShareP0Fallback, path)
	}
	parts := strings.Split(path, ".")
	if len(parts) < 2 {
		return resolvedBound{}, fmt.Errorf("bound %q does not resolve in balance.yaml", path)
	}
	switch parts[0] {
	case "release":
		return resolveReleasePath(parts[1:], balance.Release, path)
	case "dimensions":
		return resolveDimensionPath(parts[1:], balance, path)
	default:
		return resolvedBound{}, fmt.Errorf("bound %q does not resolve in balance.yaml", path)
	}
}

func resolveReleasePath(parts []string, release shared.ReleaseBalancePolicy, path string) (resolvedBound, error) {
	if len(parts) == 1 && parts[0] == "splits" {
		mapping := map[string]float64{}
		for split, share := range release.Splits {
			mapping[string(split)] = share
		}
		return resolvedBound{mapping: mapping}, nil
	}
	if len(parts) != 1 {
		return resolvedBound{}, fmt.Errorf("bound %q does not resolve in balance.yaml", path)
	}
	numbers := map[string]float64{
		"tasks_min":                    float64(release.TasksMin),
		"programs_min":                 float64(release.ProgramsMin),
		"built_shape_min_share":        release.BuiltShapeMinShare,
		"three_or_more_step_min_share": release.ThreeOrMoreStepMinShare,
		"cad_model_max_share":          release.CadModelMaxShare,
		"share_tolerance":              release.ShareTolerance,
		"distinct_answer_min":          float64(release.DistinctAnswerMin),
		"correct_answer_max_share":     release.CorrectAnswerMaxShare,
	}
	number, ok := numbers[parts[0]]
	if !ok {
		return resolvedBound{}, fmt.Errorf("bound %q does not resolve in balance.yaml", path)
	}
	return resolvedBound{scalar: &number}, nil
}

func resolveDimensionPath(parts []string, balance shared.BalancePolicy, path string) (resolvedBound, error) {
	if len(parts) < 2 {
		return resolvedBound{}, fmt.Errorf("bound %q does not resolve in balance.yaml", path)
	}
	dimension, ok := balance.Dimensions[parts[0]]
	if !ok {
		return resolvedBound{}, fmt.Errorf("bound %q names a dimension balance.yaml does not carry", path)
	}
	rest := parts[1:]
	switch {
	case len(rest) == 1 && rest[0] == "min":
		return scalarBound(dimension.Min, path)
	case len(rest) == 1 && rest[0] == "max":
		return scalarBound(dimension.Max, path)
	case len(rest) == 1 && rest[0] == "target":
		return targetBound(dimension.Target, path)
	case len(rest) == 2 && rest[0] == "severe" && rest[1] == "below":
		if dimension.Severe == nil {
			return resolvedBound{}, fmt.Errorf("bound %q does not resolve in balance.yaml", path)
		}
		number := dimension.Severe.Below
		return resolvedBound{scalar: &number}, nil
	case len(rest) == 2 && rest[0] == "severe" && rest[1] == "above":
		if dimension.Severe == nil {
			return resolvedBound{}, fmt.Errorf("bound %q does not resolve in balance.yaml", path)
		}
		number := dimension.Severe.Above
		return resolvedBound{scalar: &number}, nil
	case len(rest) == 3 && rest[0] == "values":
		override, exists := dimension.Values[rest[1]]
		if !exists {
			return resolvedBound{}, fmt.Errorf("bound %q does not resolve in balance.yaml", path)
		}
		switch rest[2] {
		case "min":
			return scalarBound(override.Min, path)
		case "max":
			return scalarBound(override.Max, path)
		case "target":
			return targetBound(override.Target, path)
		}
	}
	return resolvedBound{}, fmt.Errorf("bound %q does not resolve in balance.yaml", path)
}

func scalarBound(value *float64, path string) (resolvedBound, error) {
	if value == nil {
		return resolvedBound{}, fmt.Errorf("bound %q does not resolve in balance.yaml", path)
	}
	return resolvedBound{scalar: value}, nil
}

func targetBound(target *shared.DimensionTarget, path string) (resolvedBound, error) {
	if target == nil || target.Equal {
		return resolvedBound{}, fmt.Errorf("bound %q is a target with no share; it cannot be a bound", path)
	}
	number := target.Share
	return resolvedBound{scalar: &number}, nil
}

func mappingBound(values map[int]float64, path string) (resolvedBound, error) {
	if len(values) == 0 {
		return resolvedBound{}, fmt.Errorf("bound %q does not resolve in balance.yaml", path)
	}
	mapping := make(map[string]float64, len(values))
	for key, value := range values {
		mapping[strconv.Itoa(key)] = value
	}
	return resolvedBound{mapping: mapping}, nil
}

// resolvedCheck is one policy check with every bound resolved.
type resolvedCheck struct {
	policy    shared.ReleaseCheck
	minimum   *resolvedBound
	maximum   *resolvedBound
	target    *resolvedBound
	tolerance *resolvedBound
	below     *resolvedBound
	above     *resolvedBound
}

// resolveChecks resolves every bound in the policy before any check runs. A
// bound reference that does not resolve is a policy error, not a check miss.
func resolveChecks(policy shared.CheckPolicy, balance shared.BalancePolicy) ([]resolvedCheck, error) {
	resolved := make([]resolvedCheck, 0, len(policy.Checks))
	for _, check := range policy.Checks {
		entry := resolvedCheck{policy: check}
		named := []struct {
			name string
			raw  *shared.Bound
		}{
			{"minimum", check.Minimum},
			{"maximum", check.Maximum},
			{"target", check.Target},
			{"tolerance", check.Tolerance},
			{"below", check.Below},
			{"above", check.Above},
		}
		for _, bound := range named {
			if bound.raw == nil {
				continue
			}
			value, err := resolveBound(*bound.raw, balance)
			if err != nil {
				return nil, fmt.Errorf("check %q: %s: %w", check.ID, bound.name, err)
			}
			valueCopy := value
			switch bound.name {
			case "minimum":
				entry.minimum = &valueCopy
			case "maximum":
				entry.maximum = &valueCopy
			case "target":
				entry.target = &valueCopy
			case "tolerance":
				entry.tolerance = &valueCopy
			case "below":
				entry.below = &valueCopy
			case "above":
				entry.above = &valueCopy
			}
		}
		resolved = append(resolved, entry)
	}
	return resolved, nil
}
