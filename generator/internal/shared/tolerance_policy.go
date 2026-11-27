package shared

import (
	"bytes"
	"fmt"
	"os"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"gopkg.in/yaml.v3"
)

// tolerancePolicyEntry is one YAML policy entry.
type tolerancePolicyEntry struct {
	ValueKind string   `yaml:"kind"`
	Value     *float64 `yaml:"value"`
}

// tolerancePolicyFile is the YAML document.
type tolerancePolicyFile struct {
	Version int                             `yaml:"version"`
	Policy  map[string]tolerancePolicyEntry `yaml:"policy"`
}

var tolerancePolicyUnits = []iocontracts.MeasurementUnit{
	iocontracts.UnitMillimetre,
	iocontracts.UnitSquareMillimetre,
	iocontracts.UnitCubicMillimetre,
	iocontracts.UnitDegree,
	iocontracts.UnitRadian,
	iocontracts.UnitUnitless,
}

// LoadTolerancePolicy reads and validates tolerance.yaml. It returns the
// declared version, the typed policy, the file hash, and the canonical policy
// hash.
func LoadTolerancePolicy(path string) (int, iocontracts.TolerancePolicy, iocontracts.Sha256, iocontracts.Sha256, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, iocontracts.TolerancePolicy{}, "", "", fmt.Errorf("read tolerance policy %s: %w", path, err)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var document tolerancePolicyFile
	if err := decoder.Decode(&document); err != nil {
		return 0, iocontracts.TolerancePolicy{}, "", "", fmt.Errorf("decode tolerance policy %s: %w", path, err)
	}
	policy, err := document.policy()
	if err != nil {
		return 0, iocontracts.TolerancePolicy{}, "", "", fmt.Errorf("validate tolerance policy %s: %w", path, err)
	}
	policyHash, err := SHA256Canonical(policy)
	if err != nil {
		return 0, iocontracts.TolerancePolicy{}, "", "", err
	}
	return document.Version, policy, SHA256Bytes(data), policyHash, nil
}

func (f tolerancePolicyFile) policy() (iocontracts.TolerancePolicy, error) {
	if f.Version < 1 {
		return iocontracts.TolerancePolicy{}, fmt.Errorf("version is %d, minimum is 1", f.Version)
	}
	if len(f.Policy) != len(tolerancePolicyUnits) {
		return iocontracts.TolerancePolicy{}, fmt.Errorf("policy has %d entries, want %d", len(f.Policy), len(tolerancePolicyUnits))
	}
	entries := make(map[iocontracts.MeasurementUnit]iocontracts.Tolerance, len(f.Policy))
	for name, entry := range f.Policy {
		unit := iocontracts.MeasurementUnit(name)
		found := false
		for _, known := range tolerancePolicyUnits {
			if unit == known {
				found = true
				break
			}
		}
		if !found {
			return iocontracts.TolerancePolicy{}, fmt.Errorf("unknown unit %q", name)
		}
		tolerance, err := entry.validate(unit)
		if err != nil {
			return iocontracts.TolerancePolicy{}, fmt.Errorf("%s: %w", name, err)
		}
		entries[unit] = tolerance
	}
	return iocontracts.TolerancePolicy{
		Millimetre:       entries[iocontracts.UnitMillimetre],
		SquareMillimetre: entries[iocontracts.UnitSquareMillimetre],
		CubicMillimetre:  entries[iocontracts.UnitCubicMillimetre],
		Degree:           entries[iocontracts.UnitDegree],
		Radian:           entries[iocontracts.UnitRadian],
		Unitless:         entries[iocontracts.UnitUnitless],
	}, nil
}

func (e tolerancePolicyEntry) validate(unit iocontracts.MeasurementUnit) (iocontracts.Tolerance, error) {
	valueKind := iocontracts.ToleranceKind(e.ValueKind)
	switch valueKind {
	case iocontracts.ToleranceExact:
		if e.Value != nil {
			return iocontracts.Tolerance{}, fmt.Errorf("exact must not carry a value")
		}
		return iocontracts.Tolerance{ValueKind: valueKind}, nil
	case iocontracts.ToleranceAbsolute:
		if e.Value == nil {
			return iocontracts.Tolerance{}, fmt.Errorf("absolute needs a value")
		}
		if *e.Value < 0 {
			return iocontracts.Tolerance{}, fmt.Errorf("absolute value %v must not be negative", *e.Value)
		}
		if unit == iocontracts.UnitUnitless {
			return iocontracts.Tolerance{}, fmt.Errorf("absolute is not allowed for unitless")
		}
		entryUnit := unit
		return iocontracts.Tolerance{ValueKind: valueKind, Value: e.Value, Unit: &entryUnit}, nil
	case iocontracts.ToleranceRelative:
		if e.Value == nil {
			return iocontracts.Tolerance{}, fmt.Errorf("relative needs a value")
		}
		if *e.Value < 0 {
			return iocontracts.Tolerance{}, fmt.Errorf("relative value %v must not be negative", *e.Value)
		}
		return iocontracts.Tolerance{ValueKind: valueKind, Value: e.Value}, nil
	default:
		return iocontracts.Tolerance{}, fmt.Errorf("unknown kind %q", e.ValueKind)
	}
}
