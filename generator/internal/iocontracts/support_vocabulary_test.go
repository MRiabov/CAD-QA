package iocontracts

import (
	"reflect"
	"testing"
)

// TestSupportVocabularyIsOneImplementedSet pins TG-33: P0, P1, and P2 observe
// the same values, and a value the constructor implements is present whatever
// release label it carries.
func TestSupportVocabularyIsOneImplementedSet(t *testing.T) {
	p0, err := SupportVocabulary(ScopeP0)
	if err != nil {
		t.Fatalf("p0 vocabulary: %v", err)
	}
	p1, err := SupportVocabulary(ScopeP1)
	if err != nil {
		t.Fatalf("p1 vocabulary: %v", err)
	}
	p2, err := SupportVocabulary(ScopeP2)
	if err != nil {
		t.Fatalf("p2 vocabulary: %v", err)
	}
	if !reflect.DeepEqual(p0, p1) || !reflect.DeepEqual(p1, p2) {
		t.Fatalf("the vocabulary still depends on the release label")
	}
	if !reflect.DeepEqual(p0, ImplementedSupportVocabulary()) {
		t.Fatalf("SupportVocabulary disagrees with ImplementedSupportVocabulary")
	}
	has := func(dimension SupportDimension, value string) bool {
		for _, entry := range p0 {
			if entry.Dimension == dimension && entry.Value == value {
				return true
			}
		}
		return false
	}
	if !has(SupportClueType, string(ClueProvenance)) {
		t.Fatalf("the implemented provenance clue has no row")
	}
	if !has(SupportClueType, string(ClueAggregation)) {
		t.Fatalf("the implemented aggregation clue has no row")
	}
	if !has(SupportClueReductionForm, string(ReductionAggregated)) {
		t.Fatalf("the implemented aggregated reduction has no row")
	}
	if !has(SupportTargetCategory, string(TargetFeature)) {
		t.Fatalf("the implemented feature target has no row")
	}
	if !has(SupportAnswerMeaning, string(AnswerRank)) {
		t.Fatalf("the implemented rank meaning has no row")
	}
	// DS-REQ-54 defers the operation target and its signed effect answers to
	// P2; the one implemented vocabulary must not advertise them.
	if has(SupportTargetCategory, string(TargetOperation)) {
		t.Fatalf("the deferred operation target still has a row")
	}
	if has(SupportAnswerMeaning, string(AnswerMaterialChange)) {
		t.Fatalf("the deferred material-change meaning still has a row")
	}
	if has(SupportAnswerMeaning, string(AnswerTopologyChange)) {
		t.Fatalf("the deferred topology-change meaning still has a row")
	}
}
