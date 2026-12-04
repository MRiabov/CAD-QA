package run

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// programMetadata reads the committed 01a metadata rows.
func (e *environment) programMetadata() ([]iocontracts.ProgramMetadata, error) {
	parts, err := e.successParts(iocontracts.Stem01aReadCADEvolveMetadata)
	if err != nil {
		return nil, err
	}
	var metadata []iocontracts.ProgramMetadata
	for _, path := range parts {
		rows, err := shared.ReadParquet[iocontracts.ProgramMetadata](path)
		if err != nil {
			return nil, err
		}
		metadata = append(metadata, rows...)
	}
	return metadata, nil
}

// selection merges the initial selection part with every supplemental delta.
// The initial part is read first, so a promoted reserve row keeps its position
// and takes the delta's active status. The result is a view; the committed
// parts stay immutable.
func (e *environment) selection() (iocontracts.ProgramSelection, error) {
	parts, err := e.selectionParts()
	if err != nil {
		return iocontracts.ProgramSelection{}, err
	}
	if len(parts) == 0 {
		return iocontracts.ProgramSelection{}, fmt.Errorf("01b has no selection part")
	}
	var merged iocontracts.ProgramSelection
	index := map[string]int{}
	for _, path := range parts {
		rows, err := shared.ReadParquet[iocontracts.ProgramSelection](path)
		if err != nil {
			return iocontracts.ProgramSelection{}, err
		}
		if len(rows) != 1 {
			return iocontracts.ProgramSelection{}, fmt.Errorf("selection part %s has %d rows, want 1", path, len(rows))
		}
		part := rows[0]
		if merged.Policy.Version == 0 {
			merged.Policy = part.Policy
			merged.Seed = part.Seed
		}
		merged.Deltas = append(merged.Deltas, part.Deltas...)
		merged.Exclusions = append(merged.Exclusions, part.Exclusions...)
		for _, row := range part.Rows {
			if existing, ok := index[row.CADEvolveID]; ok {
				merged.Rows[existing] = row
				continue
			}
			index[row.CADEvolveID] = len(merged.Rows)
			merged.Rows = append(merged.Rows, row)
		}
	}
	merged.ActiveIDs = merged.ActiveIDs[:0]
	merged.ReserveIDs = merged.ReserveIDs[:0]
	merged.CollectionCounts = map[string]int{}
	merged.FamilyCounts = map[string]int{}
	for _, row := range merged.Rows {
		switch row.Status {
		case iocontracts.PoolActive:
			merged.ActiveIDs = append(merged.ActiveIDs, row.CADEvolveID)
			merged.CollectionCounts[string(row.UpstreamCollection)]++
			merged.FamilyCounts[row.CadevolveProgramFamilyID]++
		case iocontracts.PoolReserve:
			merged.ReserveIDs = append(merged.ReserveIDs, row.CADEvolveID)
		}
	}
	return merged, nil
}

// selectionParts orders the initial selection before the delta parts. The
// part name is a human label; the order is what makes a promotion replace the
// reserve row rather than append a second copy.
func (e *environment) selectionParts() ([]string, error) {
	parts, err := e.successParts(iocontracts.Stem01bSelectProgramPool)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(parts, func(left, right int) bool {
		leftInitial := strings.Contains(filepath.Base(parts[left]), "-initial")
		rightInitial := strings.Contains(filepath.Base(parts[right]), "-initial")
		if leftInitial != rightInitial {
			return leftInitial
		}
		return parts[left] < parts[right]
	})
	return parts, nil
}

// planPartPaths lists the 03a plan revisions a derivation reads: the committed
// backup while a forced pass recomputes 03a, otherwise the live parts.
func (e *environment) planPartPaths() ([]string, error) {
	if e.committedPlanPartsDirectory != "" {
		parts, err := listPartPaths(e.committedPlanPartsDirectory)
		if err != nil {
			return nil, err
		}
		sort.Strings(parts)
		return parts, nil
	}
	return e.successParts(iocontracts.Stem03aAllocateTaskQuotas)
}

// latestPlan reads the current 03a plan revision. A residual replan appends a
// part; the highest plan version is the work list.
func (e *environment) latestPlan() (iocontracts.TaskQuotaPlan, string, error) {
	parts, err := e.planPartPaths()
	if err != nil {
		return iocontracts.TaskQuotaPlan{}, "", err
	}
	current := iocontracts.TaskQuotaPlan{PlanVersion: -1}
	currentPath := ""
	for _, path := range parts {
		rows, err := shared.ReadParquet[iocontracts.TaskQuotaPlan](path)
		if err != nil {
			return iocontracts.TaskQuotaPlan{}, "", err
		}
		for _, row := range rows {
			if row.PlanVersion >= current.PlanVersion {
				current = row
				currentPath = path
			}
		}
	}
	if current.PlanVersion < 0 {
		return iocontracts.TaskQuotaPlan{}, "", fmt.Errorf("03a has no plan part")
	}
	return current, currentPath, nil
}
