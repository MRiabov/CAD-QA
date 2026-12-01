package render_prompt_and_choices

import (
	"fmt"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// selectedDefinitions restricts a candidate pool to the release selection `03d`
// wrote. Selection runs before render (TG-21): the unselected candidates are not
// release rows and are not rendered, and `04` never rejects a definition.
//
// An empty path renders every definition: that is the dev path, where no
// selection record exists. A set path must name the record, and every task it
// names must be in the candidate pool; a selected id with no definition is a
// defect, not a task to skip.
func selectedDefinitions(definitions []iocontracts.TaskDefinition, selectionPath string) ([]iocontracts.TaskDefinition, error) {
	if selectionPath == "" {
		return definitions, nil
	}
	var selection iocontracts.ReleaseSelection
	if err := shared.ReadJSONFile(selectionPath, &selection); err != nil {
		return nil, fmt.Errorf("04: read the 03d release selection: %w", err)
	}
	selected := make(map[string]struct{}, len(selection.SelectedTaskIDs))
	for _, id := range selection.SelectedTaskIDs {
		selected[id] = struct{}{}
	}
	result := make([]iocontracts.TaskDefinition, 0, len(selected))
	seen := make(map[string]struct{}, len(selected))
	for _, definition := range definitions {
		if _, ok := selected[definition.TaskID]; !ok {
			continue
		}
		seen[definition.TaskID] = struct{}{}
		result = append(result, definition)
	}
	missing := make([]string, 0)
	for id := range selected {
		if _, ok := seen[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("04: the release selection names %d task(s) the candidate pool does not hold: %v", len(missing), missing)
	}
	return result, nil
}
