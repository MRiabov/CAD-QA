package resolve_deficits

import (
	"fmt"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Classify returns the closed class of one live target row. 03b records a class
// when it knows it; otherwise 03a's allocation detail and the capability
// profiles decide (03c-resolve-deficits.md#classifying-an-allocation-detail).
func Classify(row iocontracts.TargetRow, profiles map[string]iocontracts.FamilyProfile, measured []iocontracts.ProgramCapabilityProfile) (iocontracts.DeficitClass, error) {
	if row.DeficitClass != nil {
		return *row.DeficitClass, nil
	}
	if row.AllocationDetail == nil {
		if row.PipelineStage == iocontracts.Stem03bConstructTaskDefinitions {
			return iocontracts.DeficitConstruction, nil
		}
		// A 03a row with no allocation detail is feasible by construction; it
		// was left unfilled because no program in its split was scheduled. The
		// capability profiles still distinguish "capable but no room" from
		// "no program can do this".
		if anyFamilyHasCapability(profiles, row.QuotaTarget) || anyProgramHasCapability(measured, row.QuotaTarget) {
			return iocontracts.DeficitCapacity, nil
		}
		return iocontracts.DeficitCapability, nil
	}
	switch *row.AllocationDetail {
	case iocontracts.DetailCoverageInfeasible,
		iocontracts.DetailAnswerMeaningInfeasible,
		iocontracts.DetailClueCoverageInfeasible,
		iocontracts.DetailIdentityQuotaInfeasible:
		return iocontracts.DeficitStructural, nil
	case iocontracts.DetailCapConflict:
		return iocontracts.DeficitPlanConflict, nil
	case iocontracts.DetailSplitCapacityShort,
		iocontracts.DetailProgramFloorShort,
		iocontracts.DetailQuotaTargetInfeasible:
		return iocontracts.DeficitCapacity, nil
	case iocontracts.DetailQuotaTargetUnassigned:
		if anyFamilyHasCapability(profiles, row.QuotaTarget) || anyProgramHasCapability(measured, row.QuotaTarget) {
			return iocontracts.DeficitCapacity, nil
		}
		return iocontracts.DeficitCapability, nil
	case iocontracts.DetailAttemptGate,
		iocontracts.DetailSearchBudget,
		iocontracts.DetailAnswerCandidatesExhausted,
		iocontracts.DetailNoCover:
		return iocontracts.DeficitConstruction, nil
	default:
		if isRejectionDetail(*row.AllocationDetail) {
			return iocontracts.DeficitConstruction, nil
		}
		return "", fmt.Errorf("allocation detail %q is not in the closed set", *row.AllocationDetail)
	}
}

// isRejectionDetail reports the closed `rejected_<check>` stop detail.
func isRejectionDetail(detail iocontracts.AllocationDetail) bool {
	const prefix = "rejected_"
	return len(detail) > len(prefix) && string(detail[:len(prefix)]) == prefix
}

// anyFamilyHasCapability reads the plan's family roll-up, never the graphs.
func anyFamilyHasCapability(profiles map[string]iocontracts.FamilyProfile, target iocontracts.QuotaTargetRef) bool {
	for _, familyProfile := range profiles {
		if familyHasCapability(familyProfile, target) {
			return true
		}
	}
	return false
}

// anyProgramHasCapability reads the measured per-program capabilityProfile table.
func anyProgramHasCapability(profiles []iocontracts.ProgramCapabilityProfile, target iocontracts.QuotaTargetRef) bool {
	for _, capabilityProfile := range profiles {
		switch target.QuotaDimension {
		case iocontracts.DimensionTargetCategory:
			if string(capabilityProfile.TargetCategory) == target.DimensionValue {
				return true
			}
		case iocontracts.DimensionAnswerMeaning:
			if string(capabilityProfile.AnswerMeaning) == target.DimensionValue {
				return true
			}
		case iocontracts.DimensionAnswerFormat:
			if format, err := nativeFormatOf(capabilityProfile.AnswerMeaning); err == nil && string(format) == target.DimensionValue {
				return true
			}
		}
	}
	return false
}

func familyHasCapability(familyProfile iocontracts.FamilyProfile, target iocontracts.QuotaTargetRef) bool {
	switch target.QuotaDimension {
	case iocontracts.DimensionTargetCategory:
		return contains(familyProfile.TargetCategories, iocontracts.TargetCategory(target.DimensionValue))
	case iocontracts.DimensionAnswerMeaning:
		return contains(familyProfile.AnswerMeanings, iocontracts.AnswerMeaning(target.DimensionValue))
	case iocontracts.DimensionAnswerFormat:
		return contains(familyProfile.AnswerFormats, iocontracts.AnswerFormat(target.DimensionValue))
	case iocontracts.DimensionClueType:
		for _, constructor := range familyProfile.ClueConstructors {
			if constructor.ClueType == iocontracts.ClueType(target.DimensionValue) {
				return true
			}
		}
		return false
	case iocontracts.DimensionClueReductionForm:
		for _, forms := range familyProfile.ClueReductionForms {
			if contains(forms, iocontracts.ClueReductionForm(target.DimensionValue)) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func contains[T comparable](values []T, want T) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// nativeFormatOf is the answer meaning's native format, mirrored from the 03a
// and 03b projections so a format capability check reads the same mapping.
func nativeFormatOf(meaning iocontracts.AnswerMeaning) (iocontracts.AnswerFormat, error) {
	switch meaning {
	case iocontracts.AnswerVolume, iocontracts.AnswerArea, iocontracts.AnswerLength,
		iocontracts.AnswerDistance, iocontracts.AnswerAngle, iocontracts.AnswerMaterialChange:
		return iocontracts.FormatNumber, nil
	case iocontracts.AnswerCount, iocontracts.AnswerRank, iocontracts.AnswerTopologyChange:
		return iocontracts.FormatInteger, nil
	case iocontracts.AnswerMembership, iocontracts.AnswerValidity:
		return iocontracts.FormatBoolean, nil
	case iocontracts.AnswerPosition:
		return iocontracts.FormatCoordinate, nil
	case iocontracts.AnswerExtent:
		return iocontracts.FormatBoundingBox, nil
	case iocontracts.AnswerWorkplaneState:
		return iocontracts.FormatStructured, nil
	case iocontracts.AnswerIdentity:
		return iocontracts.FormatMultipleChoice, nil
	default:
		return "", fmt.Errorf("answer meaning %q has no native format", meaning)
	}
}
