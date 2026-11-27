package build_cad_graph

import (
	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// graphFiles renders the four files of a graph part from already selected
// rows. The per-program builder and the shard writer share it; only their
// metadata differs.
func graphFiles(
	nodes []iocontracts.CADGraphEntity,
	relations []iocontracts.GraphRelation,
	measurements []iocontracts.GraphMeasurement,
	reports []iocontracts.GraphCompletenessReport,
	metadata shared.PartMetadata,
) map[string]func(path string) error {
	return map[string]func(path string) error{
		"nodes.parquet": func(path string) error {
			return shared.WriteParquetPart(path, nodes, metadata)
		},
		"relations.parquet": func(path string) error {
			return shared.WriteParquetPart(path, relations, metadata)
		},
		"measurements.parquet": func(path string) error {
			return shared.WriteParquetPart(path, measurements, metadata)
		},
		"completeness.parquet": func(path string) error {
			return shared.WriteParquetPart(path, reports, metadata)
		},
	}
}
