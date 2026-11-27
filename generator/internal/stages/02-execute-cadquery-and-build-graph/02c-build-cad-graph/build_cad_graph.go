// Package build_cad_graph implements 02c build CAD graph.
//
// The walking skeleton builds the subset of the P0 rule table that the thin
// 02a/02b records support: the program, operations, features, solid states,
// entities, endpoints, profiles, workplanes, and regions, with the relations
// and measurements those records make mandatory. Point probes, pair distances,
// cadQueryProfile/region metrics, and the P1 relations are P0-W3 work; the rule set is
// named by GraphRuleSetVersion so a later pass can extend it without changing
// the graph identity.
package build_cad_graph

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// GraphRuleSetVersion names the completeness rule table this builder enforces.
const GraphRuleSetVersion = "cadqa-graph-rules-w2"

// GraphSchemaVersion is the persisted graph table schema version.
const GraphSchemaVersion = "cadqa-graph-v1"

// Input is one 02c pass for one program.
type Input struct {
	ProgramID              string
	ProgramSHA256          string
	ASTDirectory           string
	RuntimeDirectory       string
	OutputDirectory        string
	ArtifactIdentitySHA256 iocontracts.Sha256
	GeneratorVersion       string
	TolerancePolicyVersion int
	TolerancePolicySHA256  iocontracts.Sha256
}

// Output is the written graph part.
type Output struct {
	PartPath            string
	EntityCount         int
	RelationCount       int
	MeasurementCount    int
	GraphIdentitySHA256 iocontracts.Sha256
	GraphArtifactSHA256 iocontracts.Sha256
	Disposition         iocontracts.CompletenessDisposition
}

type extraction struct {
	Program            iocontracts.ASTProgramRow
	Runtime            iocontracts.RuntimeProgramRow
	Ops                []iocontracts.ASTOperationRow
	CadQueryWorkplanes []iocontracts.ASTWorkplaneRow
	Profiles           []iocontracts.ASTProfileRow
	Paths              []iocontracts.ASTPathRow
	Selectors          []iocontracts.ASTSelectorRow
	States             []iocontracts.RuntimeStateRow
	Entities           []iocontracts.RuntimeEntityRow
	Topology           []iocontracts.RuntimeTopologyRow
	RuntimeWP          []iocontracts.RuntimeWorkplaneRow
	Effects            []iocontracts.RuntimeEffectRow
}

// Run builds one complete graph and its completeness report, or writes a
// failure row.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	records, err := readExtraction(input)
	if err != nil {
		return Output{}, err
	}
	if err := verifyPair(records, input); err != nil {
		return Output{}, err
	}
	graph, err := assemble(records, input)
	if err != nil {
		return Output{}, err
	}
	report := buildReport(records, graph, input)
	metadata := shared.PartMetadata{
		PipelineStage:          iocontracts.Stem02cBuildCADGraph,
		UnitKey:                input.ProgramSHA256,
		ArtifactIdentitySHA256: input.ArtifactIdentitySHA256,
		SchemaVersion:          GraphSchemaVersion,
		GeneratorVersion:       input.GeneratorVersion,
		Complete:               true,
	}
	if err := shared.WriteMultiFilePart(input.OutputDirectory, graphFiles(graph.Nodes, graph.Relations, graph.Measurements, []iocontracts.GraphCompletenessReport{report}, metadata)); err != nil {
		return Output{}, fmt.Errorf("write graph part: %w", err)
	}
	return Output{
		PartPath:            input.OutputDirectory,
		EntityCount:         len(graph.Nodes),
		RelationCount:       len(graph.Relations),
		MeasurementCount:    len(graph.Measurements),
		GraphIdentitySHA256: graph.Identity,
		GraphArtifactSHA256: graph.ArtifactSHA256,
		Disposition:         report.Disposition,
	}, nil
}

func readExtraction(input Input) (extraction, error) {
	var records extraction
	if err := readProgram(filepath.Join(input.ASTDirectory, "ast_program.parquet"), input.ProgramID, func(row iocontracts.ASTProgramRow) string { return row.ProgramID }, &records.Program); err != nil {
		return extraction{}, err
	}
	if err := readProgram(filepath.Join(input.RuntimeDirectory, "runtime_program.parquet"), input.ProgramID, func(row iocontracts.RuntimeProgramRow) string { return row.ProgramID }, &records.Runtime); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.ASTDirectory, "ast_operations.parquet"), input.ProgramID, func(row iocontracts.ASTOperationRow) string { return row.ProgramID }, &records.Ops); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.ASTDirectory, "ast_workplanes.parquet"), input.ProgramID, func(row iocontracts.ASTWorkplaneRow) string { return row.ProgramID }, &records.CadQueryWorkplanes); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.ASTDirectory, "ast_profiles.parquet"), input.ProgramID, func(row iocontracts.ASTProfileRow) string { return row.ProgramID }, &records.Profiles); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.ASTDirectory, "ast_paths.parquet"), input.ProgramID, func(row iocontracts.ASTPathRow) string { return row.ProgramID }, &records.Paths); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.ASTDirectory, "ast_selectors.parquet"), input.ProgramID, func(row iocontracts.ASTSelectorRow) string { return row.ProgramID }, &records.Selectors); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.RuntimeDirectory, "runtime_states.parquet"), input.ProgramID, func(row iocontracts.RuntimeStateRow) string { return row.ProgramID }, &records.States); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.RuntimeDirectory, "runtime_entities.parquet"), input.ProgramID, func(row iocontracts.RuntimeEntityRow) string { return row.ProgramID }, &records.Entities); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.RuntimeDirectory, "runtime_topology.parquet"), input.ProgramID, func(row iocontracts.RuntimeTopologyRow) string { return row.ProgramID }, &records.Topology); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.RuntimeDirectory, "runtime_workplanes.parquet"), input.ProgramID, func(row iocontracts.RuntimeWorkplaneRow) string { return row.ProgramID }, &records.RuntimeWP); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.RuntimeDirectory, "runtime_effects.parquet"), input.ProgramID, func(row iocontracts.RuntimeEffectRow) string { return row.ProgramID }, &records.Effects); err != nil {
		return extraction{}, err
	}
	return records, nil
}

func readProgram[T any](path, programID string, get func(T) string, target *T) error {
	rows, err := shared.ReadParquet[T](path)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if get(row) == programID {
			*target = row
			return nil
		}
	}
	return fmt.Errorf("%s has no row for program %s", path, programID)
}

func readFiltered[T any](path, programID string, get func(T) string, target *[]T) error {
	rows, err := shared.ReadParquet[T](path)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if get(row) == programID {
			*target = append(*target, row)
		}
	}
	return nil
}

func verifyPair(records extraction, input Input) error {
	if records.Program.ProgramID != input.ProgramID {
		return fmt.Errorf("AST program %s does not match %s", records.Program.ProgramID, input.ProgramID)
	}
	if records.Runtime.ProgramID != input.ProgramID {
		return fmt.Errorf("runtime program %s does not match %s", records.Runtime.ProgramID, input.ProgramID)
	}
	if records.Program.ASTStatus != iocontracts.ASTStatusSuccess {
		return fmt.Errorf("AST status is %s, not success", records.Program.ASTStatus)
	}
	if records.Runtime.RuntimeStatus != iocontracts.RuntimeStatusSuccess {
		return fmt.Errorf("runtime status is %s, not success", records.Runtime.RuntimeStatus)
	}
	if records.Program.ProgramSHA256 != input.ProgramSHA256 || records.Runtime.ProgramSHA256 != input.ProgramSHA256 {
		return fmt.Errorf("extraction program_sha256 does not match %s", input.ProgramSHA256)
	}
	if records.Program.ASTExtractionResultSHA256 == nil ||
		*records.Program.ASTExtractionResultSHA256 != records.Runtime.ASTExtractionResultSHA256 {
		return fmt.Errorf("AST extraction hash does not match the runtime input")
	}
	if records.Program.NormalizationVersion != records.Runtime.NormalizationVersion {
		return fmt.Errorf("AST and runtime normalization versions differ")
	}
	if records.Program.ASTSchemaVersion != iocontracts.ASTSchemaVersion {
		return fmt.Errorf("AST schema %q is not %q", records.Program.ASTSchemaVersion, iocontracts.ASTSchemaVersion)
	}
	if records.Runtime.RuntimeSchemaVersion != iocontracts.RuntimeSchemaVersion {
		return fmt.Errorf("runtime schema %q is not %q", records.Runtime.RuntimeSchemaVersion, iocontracts.RuntimeSchemaVersion)
	}
	if len(records.States) == 0 {
		return fmt.Errorf("runtime has no solid state")
	}
	return nil
}
