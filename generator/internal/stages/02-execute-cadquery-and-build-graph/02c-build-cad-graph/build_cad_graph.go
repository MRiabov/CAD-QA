// Package build_cad_graph implements 02c build CAD graph.
//
// The builder emits the subset of the P0 rule table that the 02a/02b records
// support: the program, operations, features, solid states, entities,
// endpoints, profiles, workplanes, regions, pair distances, and point probes,
// with the relations and measurements those records make mandatory. Region
// metrics and the P1 relations are later work; the rule set is named by
// GraphRuleSetVersion so extending it changes the graph identity instead of
// silently reusing one.
package build_cad_graph

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// GraphRuleSetVersion names the completeness rule table this builder enforces.
// w12 requires a region for every non-zero material change (EX-36).
const GraphRuleSetVersion = "cadqa-graph-rules-w12"

// GraphSchemaVersion is the persisted graph table schema version.
// v5 makes a region's sign the measured material-change direction (EX-36).
const GraphSchemaVersion = "cadqa-graph-v5"

// Input is one 02c pass for one program.
type Input struct {
	ProgramID              string
	ProgramSHA256          string
	ASTDirectory           string
	RuntimeDirectory       string
	OutputDirectory        string
	ArtifactIdentitySHA256 iocontracts.Sha256
	GeneratorVersion       string
	MaxStateEntities       int
	TolerancePolicyVersion int
	TolerancePolicySHA256  iocontracts.Sha256
	ScopeConstantsDigest   iocontracts.Sha256
	ImplementationScope    iocontracts.ImplementationScope
	GraphBuilderVersion    string
}

// IdentityInput is the content identity of one program's graph, per
// run-contract.md#6: the program, the AST and runtime extraction results, the
// graph schema and rule set, the tolerance policy, the scope constants the
// graph construction reads, and the implementation scope. It names no
// run-level seed.
type IdentityInput struct {
	ProgramSHA256                 string
	ASTExtractionResultSHA256     string
	RuntimeExtractionResultSHA256 string
	TolerancePolicySHA256         iocontracts.Sha256
	ScopeConstantsDigest          iocontracts.Sha256
	ImplementationScope           iocontracts.ImplementationScope
	GraphBuilderVersion           string
}

// GraphIdentity returns the program's graph identity. It is the program's unit
// identity and cache key; a shard's key is the hash of its sorted unit
// identities.
func GraphIdentity(input IdentityInput) (iocontracts.Sha256, error) {
	return shared.SHA256Canonical(struct {
		Program          string `json:"program_sha256"`
		ASTHash          string `json:"ast_extraction_result_sha256"`
		RuntimeHash      string `json:"runtime_extraction_result_sha256"`
		GraphSchema      string `json:"graph_schema_version"`
		GraphRules       string `json:"graph_rule_set_version"`
		GraphBuilder     string `json:"graph_builder_version"`
		TolerancePolicy  string `json:"tolerance_policy_sha256"`
		ScopeConstants   string `json:"scope_constants_digest"`
		ImplementationSc string `json:"implementation_scope"`
	}{
		Program:          input.ProgramSHA256,
		ASTHash:          input.ASTExtractionResultSHA256,
		RuntimeHash:      input.RuntimeExtractionResultSHA256,
		GraphSchema:      GraphSchemaVersion,
		GraphRules:       GraphRuleSetVersion,
		GraphBuilder:     input.GraphBuilderVersion,
		TolerancePolicy:  string(input.TolerancePolicySHA256),
		ScopeConstants:   string(input.ScopeConstantsDigest),
		ImplementationSc: string(input.ImplementationScope),
	})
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
	Program              iocontracts.ASTProgramRow
	Runtime              iocontracts.RuntimeProgramRow
	Ops                  []iocontracts.ASTOperationRow
	CadQueryWorkplanes   []iocontracts.ASTWorkplaneRow
	Profiles             []iocontracts.ASTProfileRow
	Selectors            []iocontracts.ASTSelectorRow
	RuntimeSelectors     []iocontracts.RuntimeSelectorRow
	States               []iocontracts.RuntimeStateRow
	Entities             []iocontracts.RuntimeEntityRow
	Topology             []iocontracts.RuntimeTopologyRow
	RuntimeWP            []iocontracts.RuntimeWorkplaneRow
	Probes               []iocontracts.RuntimePointProbeRow
	Pairs                []iocontracts.RuntimePairDistanceRow
	Effects              []iocontracts.RuntimeEffectRow
	Regions              []iocontracts.RuntimeRegionRow
	CadQueryProfileAreas []iocontracts.RuntimeProfileAreaRow
}

// Build assembles one program's graph and completeness report in memory. It
// writes nothing; Run persists the result.
func Build(ctx context.Context, input Input) (Tables, iocontracts.Sha256, error) {
	if err := ctx.Err(); err != nil {
		return Tables{}, "", err
	}
	records, err := readExtraction(input)
	if err != nil {
		return Tables{}, "", err
	}
	if err := verifyPair(records, input); err != nil {
		return Tables{}, "", err
	}
	if err := checkFinalStateValidity(records.States); err != nil {
		return Tables{}, "", err
	}
	if err := checkFinalStateDegeneracy(records.States); err != nil {
		return Tables{}, "", err
	}
	if err := checkStateSize(records.States, input.MaxStateEntities); err != nil {
		return Tables{}, "", err
	}
	graph, err := assemble(records, input)
	if err != nil {
		return Tables{}, "", err
	}
	report := buildReport(records, graph, input)
	return Tables{
		Nodes:        graph.Nodes,
		Relations:    graph.Relations,
		Measurements: graph.Measurements,
		Report:       report,
	}, graph.Identity, nil
}

// Run builds one complete graph and its completeness report, or writes a
// failure row.
func Run(ctx context.Context, input Input) (Output, error) {
	tables, identity, err := Build(ctx, input)
	if err != nil {
		return Output{}, err
	}
	metadata := shared.PartMetadata{
		PipelineStage:          iocontracts.Stem02cBuildCADGraph,
		UnitKey:                input.ProgramSHA256,
		ArtifactIdentitySHA256: input.ArtifactIdentitySHA256,
		SchemaVersion:          GraphSchemaVersion,
		GeneratorVersion:       input.GeneratorVersion,
		Complete:               true,
	}
	if err := shared.WriteMultiFilePart(input.OutputDirectory, graphFiles(tables.Nodes, tables.Relations, tables.Measurements, []iocontracts.GraphCompletenessReport{tables.Report}, metadata)); err != nil {
		return Output{}, fmt.Errorf("write graph part: %w", err)
	}
	return Output{
		PartPath:            input.OutputDirectory,
		EntityCount:         len(tables.Nodes),
		RelationCount:       len(tables.Relations),
		MeasurementCount:    len(tables.Measurements),
		GraphIdentitySHA256: identity,
		GraphArtifactSHA256: iocontracts.Sha256(tables.Report.GraphArtifactSHA256),
		Disposition:         tables.Report.Disposition,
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
	if records.Program.ASTJSON == nil {
		return extraction{}, fmt.Errorf("ast_program row for %s has no ast_json", input.ProgramID)
	}
	var document iocontracts.ASTDocument
	if err := json.Unmarshal([]byte(*records.Program.ASTJSON), &document); err != nil {
		return extraction{}, fmt.Errorf("decode ast_json for %s: %w", input.ProgramID, err)
	}
	records.Ops = document.Operations
	records.CadQueryWorkplanes = document.Workplanes
	records.Profiles = document.Profiles
	records.Selectors = document.Selectors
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
	if err := readFiltered(filepath.Join(input.RuntimeDirectory, "runtime_selectors.parquet"), input.ProgramID, func(row iocontracts.RuntimeSelectorRow) string { return row.ProgramID }, &records.RuntimeSelectors); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.RuntimeDirectory, "runtime_point_probes.parquet"), input.ProgramID, func(row iocontracts.RuntimePointProbeRow) string { return row.ProgramID }, &records.Probes); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.RuntimeDirectory, "runtime_pair_distances.parquet"), input.ProgramID, func(row iocontracts.RuntimePairDistanceRow) string { return row.ProgramID }, &records.Pairs); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.RuntimeDirectory, "runtime_effects.parquet"), input.ProgramID, func(row iocontracts.RuntimeEffectRow) string { return row.ProgramID }, &records.Effects); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.RuntimeDirectory, "runtime_regions.parquet"), input.ProgramID, func(row iocontracts.RuntimeRegionRow) string { return row.ProgramID }, &records.Regions); err != nil {
		return extraction{}, err
	}
	if err := readFiltered(filepath.Join(input.RuntimeDirectory, "runtime_profile_areas.parquet"), input.ProgramID, func(row iocontracts.RuntimeProfileAreaRow) string { return row.ProgramID }, &records.CadQueryProfileAreas); err != nil {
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
