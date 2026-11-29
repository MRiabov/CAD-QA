package resolve_deficits

import (
	"fmt"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Classify returns the closed class of one deficit. 03b records a class when it
// knows it; otherwise 03a's allocation detail and the family profiles decide.
func Classify(entry iocontracts.DeficitEntry, profiles map[string]iocontracts.FamilyProfile) (iocontracts.DeficitClass, error) {
	if entry.DeficitClass != nil {
		return *entry.DeficitClass, nil
	}
	if entry.AllocationDetail == nil {
		return "", fmt.Errorf("deficit %+v has neither a class nor an allocation detail", entry.QuotaTarget)
	}
	switch *entry.AllocationDetail {
	case iocontracts.DetailCoverageInfeasible,
		iocontracts.DetailAnswerMeaningInfeasible,
		iocontracts.DetailClueCoverageInfeasible,
		iocontracts.DetailIdentityQuotaInfeasible:
		return iocontracts.DeficitStructural, nil
	case iocontracts.DetailCapConflict:
		return iocontracts.DeficitPlanConflict, nil
	case iocontracts.DetailSplitCapacityShort,
		iocontracts.DetailFamilyQuotaShort,
		iocontracts.DetailFamilyTargetConflict,
		iocontracts.DetailProgramFloorShort:
		return iocontracts.DeficitCapacity, nil
	case iocontracts.DetailQuotaTargetUnassigned:
		if anyFamilyHasCapability(profiles, entry.QuotaTarget) {
			return iocontracts.DeficitCapacity, nil
		}
		return iocontracts.DeficitCapability, nil
	case iocontracts.DetailConstructionBudget:
		return iocontracts.DeficitConstruction, nil
	default:
		return "", fmt.Errorf("allocation detail %q is not in the closed set", *entry.AllocationDetail)
	}
}

// anyFamilyHasCapability reads the plan's family profiles, never the graphs. A
// capability absent from every family profile is absent from every program.
func anyFamilyHasCapability(profiles map[string]iocontracts.FamilyProfile, target iocontracts.QuotaTargetRef) bool {
	for _, familyProfile := range profiles {
		if familyHasCapability(familyProfile, target) {
			return true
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
