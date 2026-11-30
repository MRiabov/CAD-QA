package validate_and_export_release

import (
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// FamilySplitRegistrySchemaVersion versions family-split-registry.parquet.
const FamilySplitRegistrySchemaVersion = "cadqa-family-split-registry-v1"

// familySplitRegistry returns the release's durable family-to-split assignment,
// sorted by family id. validateTable already rejects a family that appears in
// two splits, so each family has exactly one row.
func familySplitRegistry(table iocontracts.ReleaseTable) []iocontracts.FamilySplitRegistryRow {
	byFamily := make(map[string]iocontracts.Split, len(table))
	for _, row := range table {
		byFamily[row.CadevolveProgramFamilyID] = row.Split
	}
	families := make([]string, 0, len(byFamily))
	for family := range byFamily {
		families = append(families, family)
	}
	sort.Strings(families)
	registry := make([]iocontracts.FamilySplitRegistryRow, 0, len(families))
	for _, family := range families {
		registry = append(registry, iocontracts.FamilySplitRegistryRow{
			CadevolveProgramFamilyID: family,
			Split:                    byFamily[family],
		})
	}
	return registry
}
