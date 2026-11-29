package run

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// slowLoopProgram is one valid program that is outside the initial selection.
// Its seed order sorts before the rejection fixture, so the first supplemental
// selection adds a program that reaches a graph.
func slowLoopProgram() fixtureProgram {
	code := "import cadquery as cq\nwp1 = cq.Workplane('XY')\nwp2 = wp1.box(110, 64, 42)\nresult = wp2\n"
	text := "import cadquery as cq\n\nwp1 = cq.Workplane(\"XY\")\nwp2 = wp1.box(110, 64, 42)\nresult = wp2\n"
	return fixtureProgram{
		CADEvolveID:                 "src_slowloop14",
		NormalizedArchiveMemberPath: "CADEvolve-C/ABC-C/00000030_ad34a3f60c4a4caa99646600_trimesh_010_emitted.py",
		UpstreamSubtree:             "CADEvolve-C",
		UpstreamCollection:          "ABC-C",
		PathFamily:                  "CADEvolve-C/ABC-C/00000030_ad34a3f60c4a4caa99646600_trimesh_010",
		FeatureTags:                 []string{},
		GeneratorID:                 "cadevolve_cadevolve_c_abc_c",
		NormalizedSourceCodeHash:    "sha256:" + string(shared.SHA256Bytes([]byte(code))),
		NormalizedCode:              code,
		ProgramSHA256:               string(shared.SHA256Bytes([]byte(text))),
		NormalizedText:              text,
	}
}

func writeFixtureCache(t *testing.T, path string, programs []fixtureProgram, schema string) {
	t.Helper()
	rows := make([]cacheRow, 0, len(programs))
	for _, program := range programs {
		rows = append(rows, cacheRow{
			CADEvolveID:                 program.CADEvolveID,
			NormalizedArchiveMemberPath: program.NormalizedArchiveMemberPath,
			UpstreamSubtree:             program.UpstreamSubtree,
			UpstreamCollection:          program.UpstreamCollection,
			PathFamily:                  program.PathFamily,
			FeatureTags:                 program.FeatureTags,
			GeneratorID:                 program.GeneratorID,
			NormalizedSourceCodeHash:    program.NormalizedSourceCodeHash,
			NormalizedCode:              program.NormalizedCode,
		})
	}
	if err := shared.WriteParquetPart(path, rows, shared.PartMetadata{
		SchemaVersion:    schema,
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("write fixture cache: %v", err)
	}
}

// TestSlowLoopExpandsThePool exercises one expansion round: a program request
// adds a program, the delta is fetched and graphed, the plan is revised, and
// 03b resumes without losing its accepted definitions.
func TestSlowLoopExpandsThePool(t *testing.T) {
	root := testRepositoryRoot(t)
	fixturePath := filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "fixtures", "pipeline-pool.json")
	data, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read fixture pool: %v", err)
	}
	var pool fixture
	if err := json.Unmarshal(data, &pool); err != nil {
		t.Fatalf("decode fixture pool: %v", err)
	}
	programs := append([]fixtureProgram{}, pool.Programs...)
	added := slowLoopProgram()
	programs = append(programs, added)

	work := t.TempDir()
	cachePath := filepath.Join(work, "cadevolve_sources.parquet")
	writeFixtureCache(t, cachePath, programs, pool.CacheSchemaVersion)

	// Two required fixtures seat the initial active set; the added program and
	// the first pool program stay outside it and sort before the rejection
	// fixture, so the first supplemental selection takes the added program.
	policy := pool.SelectionPolicy
	policy.ActiveCount = 2
	policy.ReserveCount = iocontracts.CountRange{Min: 0, Max: 1}
	policy.UsableFloor = 3
	policy.FamilyCap = 100
	selectionPath := filepath.Join(work, "selection-policy.yaml")
	selectionYAML, err := yaml.Marshal(policy)
	if err != nil {
		t.Fatalf("encode selection policy: %v", err)
	}
	if err := os.WriteFile(selectionPath, selectionYAML, 0o644); err != nil {
		t.Fatalf("write selection policy: %v", err)
	}

	supportFixturePath := filepath.Join(work, "coverage-fixtures.json")
	document := coverageFixtureDocument{
		FixtureSetVersion:  1,
		CacheRevision:      pool.CacheRevision,
		CacheSchemaVersion: pool.CacheSchemaVersion,
		PoolRowCount:       int64(len(programs)),
	}
	for index, program := range pool.Programs[1:] {
		document.Programs = append(document.Programs, coverageFixture{
			FixtureID:                   fmt.Sprintf("slow-loop-fixture-%d", index),
			CADEvolveID:                 program.CADEvolveID,
			NormalizedArchiveMemberPath: program.NormalizedArchiveMemberPath,
			UpstreamSubtree:             program.UpstreamSubtree,
			UpstreamCollection:          program.UpstreamCollection,
			PathFamily:                  program.PathFamily,
			FeatureTags:                 program.FeatureTags,
			GeneratorID:                 program.GeneratorID,
			NormalizedSourceCodeHash:    program.NormalizedSourceCodeHash,
			NormalizedCode:              program.NormalizedCode,
			NormalizedText:              program.NormalizedText,
			ProgramSHA256:               program.ProgramSHA256,
		})
	}
	fixtureData, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("encode support fixtures: %v", err)
	}
	if err := os.WriteFile(supportFixturePath, fixtureData, 0o644); err != nil {
		t.Fatalf("write support fixtures: %v", err)
	}

	runsRoot := filepath.Join(work, "runs")
	planSeed := int64(7)
	releaseSeed := int64(11)
	options := RunOptions{
		RunsRoot:                runsRoot,
		ExternalDataset:         cachePath,
		ExternalDatasetRevision: pool.CacheRevision,
		SelectionPolicy:         selectionPath,
		PlanSeed:                &planSeed,
		ReleaseSeed:             &releaseSeed,
		Scope:                   ScopeP0,
		Balance:                 filepath.Join(root, "generator", "config", "balance.yaml"),
		Checks:                  filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "fixtures", "release-checks-skeleton.yaml"),
		Prompts:                 filepath.Join(root, "generator", "config", "prompts.yaml"),
		TolerancePolicy:         filepath.Join(root, "generator", "config", "tolerance.yaml"),
		ScopeConstants:          filepath.Join(root, "generator", "config", "scope-constants.yaml"),
		CoverageFixtures:        supportFixturePath,
		Jobs:                    1,
		ShardCount:              16,
		FlushInterval:           time.Second,
		FlushRows:               100,
		LogLevel:                LogLevelInfo,
	}
	if err := options.Validate(); err != nil {
		t.Fatalf("validate options: %v", err)
	}
	var logs bytes.Buffer
	if err := Run(context.Background(), options, &logs); err != nil {
		t.Fatalf("run: %v\nlogs:\n%s", err, logs.String())
	}
	runDir := filepath.Join(runsRoot, "run0001")

	// The supplemental selection is a second 01b part that adds the program.
	selectionParts, err := os.ReadDir(filepath.Join(runDir, string(iocontracts.Stem01bSelectProgramPool), "parts"))
	if err != nil {
		t.Fatalf("read 01b parts: %v", err)
	}
	if len(selectionParts) < 2 {
		var diagnostic iocontracts.DeficitLedger
		_ = shared.ReadJSONFile(filepath.Join(runDir, string(iocontracts.Stem03bConstructTaskDefinitions), "deficit-ledger.json"), &diagnostic)
		t.Fatalf("01b parts = %d, want the initial part and at least one delta; ledger round %d entries %d decisions %+v", len(selectionParts), diagnostic.ExpansionRound, len(diagnostic.Entries), diagnostic.Decisions)
	}
	addedProgramCADEvolveID := added.CADEvolveID
	foundDelta := false
	for _, entry := range selectionParts {
		path := filepath.Join(runDir, string(iocontracts.Stem01bSelectProgramPool), "parts", entry.Name())
		rows, err := shared.ReadParquet[iocontracts.ProgramSelection](path)
		if err != nil || len(rows) != 1 {
			t.Fatalf("read selection part %s: %v", path, err)
		}
		for _, delta := range rows[0].Deltas {
			if containsString(delta.AddedIDs, addedProgramCADEvolveID) {
				foundDelta = true
			}
		}
	}
	if !foundDelta {
		t.Fatalf("no delta added %s", addedProgramCADEvolveID)
	}

	// The slow loop built a graph for the added program.
	foundGraph := false
	graphParts, err := os.ReadDir(filepath.Join(runDir, string(iocontracts.Stem02cBuildCADGraph), "parts"))
	if err != nil {
		t.Fatalf("read 02c parts: %v", err)
	}
	for _, entry := range graphParts {
		path := filepath.Join(runDir, string(iocontracts.Stem02cBuildCADGraph), "parts", entry.Name(), "completeness.parquet")
		rows, err := shared.ReadParquet[iocontracts.GraphCompletenessReport](path)
		if err != nil {
			t.Fatalf("read completeness %s: %v", path, err)
		}
		for _, row := range rows {
			if row.ProgramID == "cadqaprog:"+added.ProgramSHA256 {
				foundGraph = true
			}
		}
	}
	if !foundGraph {
		t.Fatalf("the added program has no graph")
	}

	// The plan was revised over the larger pool and the ledger records the
	// expansion round.
	planParts, err := os.ReadDir(filepath.Join(runDir, string(iocontracts.Stem03aAllocateTaskQuotas), "parts"))
	if err != nil {
		t.Fatalf("read 03a parts: %v", err)
	}
	if len(planParts) < 2 {
		t.Fatalf("03a parts = %d, want at least two revisions", len(planParts))
	}
	latest := iocontracts.TaskQuotaPlan{PlanVersion: -1}
	for _, entry := range planParts {
		path := filepath.Join(runDir, string(iocontracts.Stem03aAllocateTaskQuotas), "parts", entry.Name())
		rows, err := shared.ReadParquet[iocontracts.TaskQuotaPlan](path)
		if err != nil {
			t.Fatalf("read plan %s: %v", path, err)
		}
		for _, row := range rows {
			if row.PlanVersion >= latest.PlanVersion {
				latest = row
			}
		}
	}
	if latest.PlanVersion <= 3 {
		t.Fatalf("plan version = %d, want a revision above the initial 3", latest.PlanVersion)
	}
	var ledger iocontracts.DeficitLedger
	if err := shared.ReadJSONFile(filepath.Join(runDir, string(iocontracts.Stem03bConstructTaskDefinitions), "deficit-ledger.json"), &ledger); err != nil {
		t.Fatalf("read deficit ledger: %v", err)
	}
	if ledger.ExpansionRound < 1 {
		t.Fatalf("expansion round = %d, want at least one exercised round", ledger.ExpansionRound)
	}
	releasePath := filepath.Join(runDir, "release", "current", "release.parquet")
	releaseHash, err := shared.SHA256File(releasePath)
	if err != nil {
		t.Fatalf("hash release: %v", err)
	}

	// A forced 03c runs the controller again without re-entering a pipeline stage.
	beforeSequence := ledger.UpdateSequence
	forced := options
	forced.Force = []string{string(iocontracts.Stem03cResolveDeficits)}
	logs.Reset()
	if err := Run(context.Background(), forced, &logs); err != nil {
		t.Fatalf("forced 03c run: %v\nlogs:\n%s", err, logs.String())
	}
	var forcedLedger iocontracts.DeficitLedger
	if err := shared.ReadJSONFile(filepath.Join(runDir, string(iocontracts.Stem03bConstructTaskDefinitions), "deficit-ledger.json"), &forcedLedger); err != nil {
		t.Fatalf("read forced ledger: %v", err)
	}
	if forcedLedger.UpdateSequence <= beforeSequence {
		t.Fatalf("forced 03c did not rewrite the ledger: sequence %d, was %d", forcedLedger.UpdateSequence, beforeSequence)
	}
	if got, err := shared.SHA256File(releasePath); err != nil || got != releaseHash {
		t.Fatalf("forced 03c changed the release: %v", err)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
