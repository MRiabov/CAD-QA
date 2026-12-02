package iocontracts

// Measurement names a clue check may read. They are the graph-content names,
// not a clue dimension: a threshold, a comparison, and an aggregation can all
// read the same measurement.
const (
	MeasurementArea          = "area"
	MeasurementLength        = "length"
	MeasurementVolume        = "volume"
	MeasurementVolumeChange  = "volume_change"
	MeasurementAngle         = "angle"
	MeasurementFaceCount     = "face_count"
	MeasurementEdgeCount     = "edge_count"
	MeasurementVertexCount   = "vertex_count"
	MeasurementSelectedCount = "selected_count"
	MeasurementCentroidX     = "centroid_x"
	MeasurementCentroidY     = "centroid_y"
	MeasurementCentroidZ     = "centroid_z"
)

// OperationOfMeasurement collapses a measurement family to its clue operation:
// the three centroid axes are one centroid operation, and a volume change is a
// volume reading. A measurement outside the declared vocabulary returns the
// empty operation.
func OperationOfMeasurement(name string) ClueOperation {
	switch name {
	case MeasurementCentroidX, MeasurementCentroidY, MeasurementCentroidZ:
		return OperationCentroid
	case MeasurementArea:
		return OperationArea
	case MeasurementLength:
		return OperationLength
	case MeasurementVolume, MeasurementVolumeChange:
		return OperationVolume
	case MeasurementAngle:
		return OperationAngle
	default:
		return ""
	}
}

// OperationOf names the geometric operation a clue check applies. The clue type
// is the predicate form; the operation is its content, so two clues of
// different forms can apply the same operation and two clues of one form can
// apply different operations.
func OperationOf(check ClueCheck) ClueOperation {
	switch {
	case check.Categorical != nil:
		return OperationCategorical
	case check.Property != nil:
		return OperationOfMeasurement(check.Property.Measurement)
	case check.Comparison != nil:
		return OperationOfMeasurement(check.Comparison.Measurement)
	case check.AngleRelation != nil:
		return OperationAngle
	case check.Aggregation != nil:
		return OperationOfMeasurement(check.Aggregation.Measurement)
	case check.Relation != nil:
		return OperationOfRelation(check.Relation.RelationType)
	case check.Provenance != nil:
		return OperationProvenance
	default:
		return ""
	}
}

// OperationOfRelation maps a graph relation to its clue operation.
func OperationOfRelation(name string) ClueOperation {
	switch RelationType(name) {
	case RelHasEdge:
		return OperationHasEdge
	case RelAdjacentTo:
		return OperationAdjacentTo
	default:
		return ""
	}
}

// OperationOfBinding names the operation a reference binding's own condition
// applies, if any. A measured predicate, an aggregation, and a provenance
// expression each apply one; a categorical filter names an attribute rather
// than a measurement, so it contributes none.
func OperationOfBinding(binding BindingRef) ClueOperation {
	if binding.Predicate != nil {
		return OperationOfMeasurement(binding.Predicate.Measurement)
	}
	if binding.Aggregation != nil {
		return OperationOfMeasurement(binding.Aggregation.Measurement)
	}
	if binding.Provenance != nil {
		return OperationProvenance
	}
	return ""
}

// OperationsOfCheck returns every operation one clue applies: its predicate's
// operation plus the measured condition of its reference binding. A comparison
// therefore contributes the compared measurement and the reference predicate;
// a categorical reference filter contributes nothing. The result preserves the
// precedence [predicate, reference] and may repeat an operation, because a
// balance count is a multiset; a support row deduplicates it.
func OperationsOfCheck(check ClueCheck) []ClueOperation {
	operations := make([]ClueOperation, 0, 2)
	add := func(operation ClueOperation) {
		if operation != "" {
			operations = append(operations, operation)
		}
	}
	add(OperationOf(check))
	switch {
	case check.Comparison != nil:
		add(OperationOfBinding(check.Comparison.Reference))
	case check.AngleRelation != nil:
		add(OperationOfBinding(check.AngleRelation.Object))
	case check.Relation != nil:
		add(OperationOfBinding(check.Relation.Object))
	}
	return operations
}
