package iocontracts

import (
	"fmt"
	"sort"
)

// File support.go declares the task reasoning step support table models.
//
// The table is a run artifact 03a writes and 05 reads; it is not a release
// file (DS-ADR-18). The row schema is
// docs/dataset/implementation/task-step-support.md#the-produced-table.

// SupportSchemaVersion is the only task reasoning step support table schema.
const SupportSchemaVersion = "cadqa-task-support-v2"

// SupportDerivationVersion identifies the derivation that produced a table. A
// change to the probe, to the scope-only validity gates the probe runs, or to
// the reason assignment bumps it, because a rerun with the same version must
// produce byte-identical rows.
const SupportDerivationVersion = "support-derivation-v4"

// SupportVocabularyVersion identifies the implemented scope's value set.
const SupportVocabularyVersion = "support-vocabulary-v1"

// SupportTableMetadataKeys are the Parquet key/value metadata entries a
// support table carries. They are read by 05 and by the structural test tier.
const (
	SupportMetadataSchemaVersion       = "cadqa.support.schema_version"
	SupportMetadataVocabularyVersion   = "cadqa.support.vocabulary_version"
	SupportMetadataConstructorVersion  = "cadqa.support.constructor_version"
	SupportMetadataDerivationVersion   = "cadqa.support.derivation_version"
	SupportMetadataImplementationScope = "cadqa.support.implementation_scope"
	SupportMetadataFixtureSetSHA256    = "cadqa.support.fixture_set_sha256"
	// SupportMetadataCacheKey is the content key of the derivation. A restored
	// entry must carry the key the current run computes.
	SupportMetadataCacheKey = "cadqa.support.cache_key_sha256"
)

// SupportDimension is one of the five quota dimensions the support table
// observes. It is the same closed set as QuotaDimension.
type SupportDimension string

const (
	SupportTargetCategory    SupportDimension = SupportDimension(DimensionTargetCategory)
	SupportClueType          SupportDimension = SupportDimension(DimensionClueType)
	SupportClueReductionForm SupportDimension = SupportDimension(DimensionClueReductionForm)
	SupportAnswerMeaning     SupportDimension = SupportDimension(DimensionAnswerMeaning)
	SupportAnswerFormat      SupportDimension = SupportDimension(DimensionAnswerFormat)
)

// SupportReason is the closed reason code an unsupported row carries. The
// document defines the precedence order; the derivation assigns the first
// applicable code.
type SupportReason string

const (
	SupportReasonStepTooLow            SupportReason = "task_reasoning_step_count_too_low"
	SupportReasonStepTooHigh           SupportReason = "task_reasoning_step_count_too_high"
	SupportReasonPriorCandidates       SupportReason = "prior_candidates_required"
	SupportReasonReferenceEntity       SupportReason = "reference_entity_required"
	SupportReasonFormatIncompatible    SupportReason = "answer_format_incompatible"
	SupportReasonTargetNotIdentifiable SupportReason = "target_not_identifiable"
	SupportReasonAmbiguousTarget       SupportReason = "ambiguous_target"
	SupportReasonNoValidConstruction   SupportReason = "no_valid_construction"
	// SupportReasonUnknownBudget marks a cell whose candidates stopped on the
	// cover-search cap without a decision. It is not an absence: the search did
	// not resolve the cell (task-step-support.md#reason-code).
	SupportReasonUnknownBudget SupportReason = "unknown_budget"
)

// supportReasonOrder is the document's precedence order: when more than one
// reason applies, the first one is written.
var supportReasonOrder = []SupportReason{
	SupportReasonStepTooLow,
	SupportReasonStepTooHigh,
	SupportReasonPriorCandidates,
	SupportReasonReferenceEntity,
	SupportReasonFormatIncompatible,
	SupportReasonTargetNotIdentifiable,
	SupportReasonAmbiguousTarget,
	SupportReasonNoValidConstruction,
	SupportReasonUnknownBudget,
}

// SupportReasonPrecedence returns the closed precedence order.
func SupportReasonPrecedence() []SupportReason {
	return append([]SupportReason(nil), supportReasonOrder...)
}

// TaskReasoningStepSupportRow is one dimension value at one task reasoning
// step count. ReasonCode is null exactly when Supported is true, and
// WitnessProgramSHA256 is non-null exactly when Supported is true.
type TaskReasoningStepSupportRow struct {
	Dimension              SupportDimension    `json:"dimension"                parquet:"dimension"`
	Value                  string              `json:"dimension_value"          parquet:"dimension_value"`
	TaskReasoningStepCount int16               `json:"task_reasoning_step_count" parquet:"task_reasoning_step_count"`
	Supported              bool                `json:"supported"                parquet:"supported"`
	ImplementationScope    ImplementationScope `json:"implementation_scope"     parquet:"implementation_scope"`
	ReasonCode             *SupportReason      `json:"reason_code"              parquet:"reason_code,optional"`
	WitnessProgramSHA256   *string             `json:"witness_program_sha256"   parquet:"witness_program_sha256,optional"`
}

// JointSupportRow is one target category and answer meaning at one task
// reasoning step count. A marginal row says a value is constructible
// somewhere; this row says one task can carry both values at that step (TG-32).
// It is split-independent: the split enters only when 03a intersects it with
// the split's census.
type JointSupportRow struct {
	TaskReasoningStepCount int16               `json:"task_reasoning_step_count" parquet:"task_reasoning_step_count"`
	TargetCategory         TargetCategory      `json:"target_category"          parquet:"target_category"`
	AnswerMeaning          AnswerMeaning       `json:"answer_meaning"           parquet:"answer_meaning"`
	Supported              bool                `json:"supported"                parquet:"supported"`
	ReasonCode             *SupportReason      `json:"reason_code"              parquet:"reason_code,optional"`
	WitnessProgramSHA256   *string             `json:"witness_program_sha256"   parquet:"witness_program_sha256,optional"`
	WitnessClueTypes       []ClueType          `json:"witness_clue_types"       parquet:"witness_clue_types,list"`
	WitnessReductionForms  []ClueReductionForm `json:"witness_reduction_forms"  parquet:"witness_reduction_forms,list"`
	// WitnessOperations is the set of clue operations the witness applies,
	// including a reference binding's measured predicate. It is the support set
	// the operation balance target is normalized over, not a demand tuple.
	WitnessOperations []ClueOperation `json:"witness_operations" parquet:"witness_operations,list"`
}

// SupportStepCounts returns the validated, ordered task reasoning step set the
// support derivation observes. The set comes from the balance policy, not a
// scope constant, so a new tier is a policy edit.
func SupportStepCounts(steps []int) ([]int, error) {
	if len(steps) == 0 {
		return nil, fmt.Errorf("the support step set is empty")
	}
	ordered := append([]int(nil), steps...)
	sort.Ints(ordered)
	result := make([]int, 0, len(ordered))
	for _, step := range ordered {
		if step < 1 {
			return nil, fmt.Errorf("support step %d is below 1", step)
		}
		if len(result) == 0 || result[len(result)-1] != step {
			result = append(result, step)
		}
	}
	return result, nil
}

// SupportValue is one in-scope value of one dimension.
type SupportValue struct {
	Dimension SupportDimension
	Value     string
}

// SupportVocabulary is the implemented value set the derivation observes. It
// is one vocabulary, shared by every release: implementation_scope is metadata
// for the batch that landed a value, not a filter (TG-33).
func SupportVocabulary(scope ImplementationScope) ([]SupportValue, error) {
	switch scope {
	case ScopeP0, ScopeP1, ScopeP2:
	default:
		return nil, &unsupportedScopeError{scope: scope}
	}
	return ImplementedSupportVocabulary(), nil
}

// ImplementedSupportVocabulary is the one vocabulary the constructor can emit,
// independent of any release label. A value is added here when the constructor
// implements it, not when a release wants it.
func ImplementedSupportVocabulary() []SupportValue {
	values := []SupportValue{}
	for _, value := range []TargetCategory{
		TargetOperation,
		TargetSolidState,
		TargetFace,
		TargetEdge,
		TargetVertex,
		TargetCadQueryProfile,
		TargetRegion,
		TargetFeature,
		TargetCadQuerySelectorResult,
	} {
		values = append(values, SupportValue{Dimension: SupportTargetCategory, Value: string(value)})
	}
	for _, value := range []ClueType{ClueProperty, ClueRelation, ClueComparison, ClueProvenance, ClueAggregation} {
		values = append(values, SupportValue{Dimension: SupportClueType, Value: string(value)})
	}
	for _, value := range []ClueReductionForm{ReductionFiltered, ReductionSelectedInEarlierClue, ReductionAggregated, ReductionNamedReferenceSet} {
		values = append(values, SupportValue{Dimension: SupportClueReductionForm, Value: string(value)})
	}
	for _, value := range []AnswerMeaning{
		AnswerIdentity,
		AnswerVolume,
		AnswerArea,
		AnswerLength,
		AnswerDistance,
		AnswerAngle,
		AnswerCount,
		AnswerRank,
		AnswerMembership,
		AnswerPosition,
		AnswerExtent,
		AnswerMaterialChange,
		AnswerTopologyChange,
	} {
		values = append(values, SupportValue{Dimension: SupportAnswerMeaning, Value: string(value)})
	}
	for _, value := range []AnswerFormat{
		FormatMultipleChoice,
		FormatNumber,
		FormatInteger,
		FormatBoolean,
		FormatCoordinate,
		FormatBoundingBox,
	} {
		values = append(values, SupportValue{Dimension: SupportAnswerFormat, Value: string(value)})
	}
	sortSupportValues(values)
	return values
}

// SupportValuesFor returns the in-scope values of one dimension.
func SupportValuesFor(scope ImplementationScope, dimension SupportDimension) ([]string, error) {
	values, err := SupportVocabulary(scope)
	if err != nil {
		return nil, err
	}
	result := []string{}
	for _, value := range values {
		if value.Dimension == dimension {
			result = append(result, value.Value)
		}
	}
	return result, nil
}

// sortSupportValues orders the vocabulary by dimension and value, so the
// derived table does not depend on the declaration order.
func sortSupportValues(values []SupportValue) {
	dimensionOrder := map[SupportDimension]int{}
	for index, dimension := range []SupportDimension{
		SupportTargetCategory,
		SupportClueType,
		SupportClueReductionForm,
		SupportAnswerMeaning,
		SupportAnswerFormat,
	} {
		dimensionOrder[dimension] = index
	}
	sort.Slice(values, func(left, right int) bool {
		if values[left].Dimension != values[right].Dimension {
			return dimensionOrder[values[left].Dimension] < dimensionOrder[values[right].Dimension]
		}
		return values[left].Value < values[right].Value
	})
}

// unsupportedScopeError reports a scope with no declared vocabulary.
type unsupportedScopeError struct {
	scope ImplementationScope
}

func (e *unsupportedScopeError) Error() string {
	return "the support vocabulary is declared for p0, p1, and p2, got " + string(e.scope)
}
