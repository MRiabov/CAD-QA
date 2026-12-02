package construct_task_definitions

import (
	"fmt"
	"sort"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// chainBindings records the set each clue leaves, keyed by its clue ID. The
// set an earlier selected_in_earlier_clue reads is the set the earlier clue
// left, which is also what bound_entities records.
func chainBindings(projected *projection, possible mask, chain []evaluatedClue) map[string][]uuid.UUID {
	bindings := make(map[string][]uuid.UUID, len(chain))
	current := possible.clone()
	for index, clue := range chain {
		current = current.with(clue.apply(current))
		members := make([]uuid.UUID, 0, current.count())
		for _, row := range current.indices() {
			members = append(members, projected.rows[row].entityKey)
		}
		bindings[fmt.Sprintf("clue-%d", index+1)] = members
		if clue.fact.namedSet != nil {
			bindings[clue.fact.namedSet.label] = append([]uuid.UUID{}, clue.fact.namedSet.members...)
		}
	}
	return bindings
}

// referenceOfCheck returns the set expression a clue names, if it names one.
func referenceOfCheck(check iocontracts.ClueCheck) (iocontracts.BindingRef, bool) {
	switch {
	case check.Relation != nil:
		return check.Relation.Object, true
	case check.Comparison != nil:
		return check.Comparison.Reference, true
	case check.AngleRelation != nil:
		return check.AngleRelation.Object, true
	default:
		return iocontracts.BindingRef{}, false
	}
}

// clueEvidence names the graph rows one clue read, so the definition is
// auditable without the graph being re-read.
func (p *constructionPass) clueEvidence(projected *projection, witness int, clue evaluatedClue) []iocontracts.EvidenceRef {
	return p.clueEvidenceWithBindings(projected, witness, clue, nil)
}

func (p *constructionPass) clueEvidenceWithBindings(projected *projection, witness int, clue evaluatedClue, bindings map[string][]uuid.UUID) []iocontracts.EvidenceRef {
	if reference, ok := referenceOfCheck(clue.fact.check); ok {
		members, err := p.graph.referenceSetFor(reference, bindings)
		if err != nil {
			return nil
		}
		sort.Slice(members, func(left, right int) bool { return members[left].String() < members[right].String() })
		refs := make([]iocontracts.EvidenceRef, 0, len(members))
		for _, member := range members {
			refs = append(refs, graphEntityEvidence(member))
		}
		return refs
	}
	if clue.fact.check.Property != nil {
		if row, ok := p.graph.measurement(projected.rows[witness].entityKey, measureForName(clue.fact.check.Property.Measurement)); ok {
			return []iocontracts.EvidenceRef{measurementEvidence(row.MeasurementID)}
		}
	}
	return nil
}

// referenceClueID names the clue whose bound set a pair answer reads. The
// definition content carries it, so the answer cannot silently change which
// clue supplied the set. A named reference set is recorded by label instead,
// because it is not one clue's result.
func (p *constructionPass) referenceClueID(chain []evaluatedClue, projected *projection, bindings map[string][]uuid.UUID) (*string, *string) {
	if len(projected.referenceMembers) == 0 {
		return nil, nil
	}
	want := map[uuid.UUID]struct{}{}
	for _, member := range projected.referenceMembers {
		want[member] = struct{}{}
	}
	for index, clue := range chain {
		reference, ok := referenceOfCheck(clue.fact.check)
		if !ok {
			continue
		}
		members, err := p.graph.referenceSetFor(reference, bindings)
		if err != nil || len(members) != len(want) {
			continue
		}
		matches := true
		for _, member := range members {
			if _, ok := want[member]; !ok {
				matches = false
				break
			}
		}
		if !matches {
			continue
		}
		if clue.fact.namedSet != nil {
			label := clue.fact.namedSet.label
			return nil, &label
		}
		clueID := fmt.Sprintf("clue-%d", index+1)
		return &clueID, nil
	}
	return nil, nil
}
