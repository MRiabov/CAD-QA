package render_prompt_and_choices

import (
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// testDataset loads the committed prompts.yaml and narrows every template to
// its first variant, so an assertion states the copy the template ships and the
// seed does not choose between variants.
func testDataset(t *testing.T) iocontracts.PromptNamespace {
	t.Helper()
	templates, err := shared.LoadPromptTemplates(filepath.Join("..", "..", "..", "config", "prompts.yaml"))
	if err != nil {
		t.Fatalf("load prompts: %v", err)
	}
	dataset, ok := templates.Namespaces["dataset"]
	if !ok {
		t.Fatal("prompts.yaml has no dataset namespace")
	}
	for id, template := range dataset.Templates {
		template.Variants = template.Variants[:1]
		dataset.Templates[id] = template
	}
	return dataset
}

// evidenceRefs is a reference set of n bound members.
func evidenceRefs(n int) []iocontracts.EvidenceRef {
	refs := make([]iocontracts.EvidenceRef, 0, n)
	for index := 0; index < n; index++ {
		refs = append(refs, iocontracts.EvidenceRef{
			ValueKind:   iocontracts.EvidenceRefGraphEntity,
			GraphEntity: &iocontracts.EntityEvidenceRef{},
		})
	}
	return refs
}

// filteredReference is a filtered set of one category with one condition.
func filteredReference(category, filter, value string) iocontracts.BindingRef {
	form := string(iocontracts.ReductionFiltered)
	binding := iocontracts.BindingRef{
		ValueKind:         "filtered",
		Category:          &category,
		ClueReductionForm: &form,
	}
	switch filter {
	case "position":
		binding.Position = &value
	case "surface_kind":
		binding.FaceSurfaceKind = &value
	case "":
	default:
		panic("unsupported filter " + filter)
	}
	return binding
}

// earlierClueReference is a set bound by an earlier clue.
func earlierClueReference(category, clueID string) iocontracts.BindingRef {
	form := string(iocontracts.ReductionSelectedInEarlierClue)
	return iocontracts.BindingRef{
		ValueKind:         "selected_in_earlier_clue",
		Category:          &category,
		ClueID:            &clueID,
		ClueReductionForm: &form,
	}
}

func stringPointer(value string) *string {
	return &value
}
