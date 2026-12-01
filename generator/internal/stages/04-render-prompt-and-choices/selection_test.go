package render_prompt_and_choices

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestRenderRendersOnlyTheSelectedTasks pins that `04` is the renderer of the
// `03d` release, not of the candidate pool.
func TestRenderRendersOnlyTheSelectedTasks(t *testing.T) {
	templates, err := shared.LoadPromptTemplates(filepath.Join("..", "..", "..", "config", "prompts.yaml"))
	if err != nil {
		t.Fatalf("load prompts: %v", err)
	}
	definitions := []iocontracts.TaskDefinition{
		renderDefinition("1"),
		renderDefinition("2"),
		renderDefinition("3"),
	}
	selectionPath := filepath.Join(t.TempDir(), "release-selection.json")
	selection := iocontracts.ReleaseSelection{
		PlanVersion:     1,
		SelectedTaskIDs: []string{definitions[0].TaskID, definitions[2].TaskID},
	}
	if err := shared.WriteJSONAtomic(selectionPath, selection); err != nil {
		t.Fatalf("write selection: %v", err)
	}
	parts := t.TempDir()
	output, err := Run(context.Background(), Input{
		Definitions:            definitions,
		ProgramText:            map[string]string{definitions[0].ProgramSHA256: "import cadquery as cq\nBox(10, 10, 10)\n"},
		Templates:              templates,
		ReleaseSeed:            7,
		PartsDirectory:         parts,
		ShardCount:             1,
		Jobs:                   1,
		ArtifactIdentitySHA256: renderFirstRevision,
		GeneratorVersion:       "test",
		SelectionPath:          selectionPath,
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if output.RowCount != 2 {
		t.Fatalf("rendered %d rows, want 2", output.RowCount)
	}
	rows := readRenderRows(t, output.PartPaths[0])
	if len(rows) != 2 {
		t.Fatalf("part has %d rows, want 2", len(rows))
	}
	for _, row := range rows {
		if row.TaskID == definitions[1].TaskID {
			t.Fatalf("an unselected task was rendered: %s", row.TaskID)
		}
	}
}

// TestRenderRefusesASelectionOutsideThePool pins that a selected id with no
// definition is a defect, not a task to skip.
func TestRenderRefusesASelectionOutsideThePool(t *testing.T) {
	templates, err := shared.LoadPromptTemplates(filepath.Join("..", "..", "..", "config", "prompts.yaml"))
	if err != nil {
		t.Fatalf("load prompts: %v", err)
	}
	selectionPath := filepath.Join(t.TempDir(), "release-selection.json")
	if err := shared.WriteJSONAtomic(selectionPath, iocontracts.ReleaseSelection{
		PlanVersion:     1,
		SelectedTaskIDs: []string{"cadqatask:not-in-the-pool"},
	}); err != nil {
		t.Fatalf("write selection: %v", err)
	}
	definition := renderDefinition("1")
	_, err = Run(context.Background(), Input{
		Definitions:            []iocontracts.TaskDefinition{definition},
		ProgramText:            map[string]string{definition.ProgramSHA256: "import cadquery as cq\nBox(10, 10, 10)\n"},
		Templates:              templates,
		ReleaseSeed:            7,
		PartsDirectory:         t.TempDir(),
		ShardCount:             1,
		Jobs:                   1,
		ArtifactIdentitySHA256: renderFirstRevision,
		GeneratorVersion:       "test",
		SelectionPath:          selectionPath,
	})
	if err == nil {
		t.Fatal("a selection outside the candidate pool was accepted")
	}
}

// TestRenderWithoutASelectionRendersThePool pins the dev path: no selection
// record means every definition is a release row.
func TestRenderWithoutASelectionRendersThePool(t *testing.T) {
	templates, err := shared.LoadPromptTemplates(filepath.Join("..", "..", "..", "config", "prompts.yaml"))
	if err != nil {
		t.Fatalf("load prompts: %v", err)
	}
	definitions := []iocontracts.TaskDefinition{renderDefinition("1"), renderDefinition("2")}
	output, err := Run(context.Background(), Input{
		Definitions:            definitions,
		ProgramText:            map[string]string{definitions[0].ProgramSHA256: "import cadquery as cq\nBox(10, 10, 10)\n"},
		Templates:              templates,
		ReleaseSeed:            7,
		PartsDirectory:         t.TempDir(),
		ShardCount:             1,
		Jobs:                   1,
		ArtifactIdentitySHA256: renderFirstRevision,
		GeneratorVersion:       "test",
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if output.RowCount != 2 {
		t.Fatalf("rendered %d rows, want 2", output.RowCount)
	}
}
