package run

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	build_cad_graph "github.com/MRiabov/CAD-QA/generator/internal/stages/02-execute-cadquery-and-build-graph/02c-build-cad-graph"
	validate_and_export_release "github.com/MRiabov/CAD-QA/generator/internal/stages/05-validate-and-export-release"
)

type fixture struct {
	CacheRevision      string                      `json:"cache_revision"`
	CacheSchemaVersion string                      `json:"cache_schema_version"`
	SelectionPolicy    iocontracts.SelectionPolicy `json:"selection_policy"`
	Programs           []fixtureProgram            `json:"programs"`
}

type fixtureProgram struct {
	CADEvolveID                 string   `json:"source_id"`
	NormalizedArchiveMemberPath string   `json:"normalized_archive_member_path"`
	UpstreamSubtree             string   `json:"source_subtree"`
	UpstreamCollection          string   `json:"source_collection"`
	PathFamily                  string   `json:"path_family"`
	FeatureTags                 []string `json:"source_feature_tags"`
	GeneratorID                 string   `json:"generator_id"`
	NormalizedSourceCodeHash    string   `json:"normalized_source_code_hash"`
	NormalizedCode              string   `json:"normalized_code"`
	ProgramSHA256               string   `json:"program_sha256"`
	NormalizedText              string   `json:"normalized_text"`
}

type cacheRow struct {
	CADEvolveID                 string   `parquet:"source_id"`
	NormalizedArchiveMemberPath string   `parquet:"normalized_archive_member_path"`
	UpstreamSubtree             string   `parquet:"source_subtree"`
	UpstreamCollection          string   `parquet:"source_collection"`
	PathFamily                  string   `parquet:"path_family"`
	FeatureTags                 []string `parquet:"source_feature_tags"`
	GeneratorID                 string   `parquet:"generator_id"`
	NormalizedSourceCodeHash    string   `parquet:"normalized_source_code_hash"`
	NormalizedCode              string   `parquet:"normalized_code"`
}

// TestPipelineEndToEnd implements the test_pipeline_end_to_end contract in
// docs/dataset/implementation/pipeline/testing/00-end-to-end.md.
func TestPipelineEndToEnd(t *testing.T) {
	t.Parallel()
	setup := newEndToEndSetup(t)
	options, pool, runsRoot, work := setup.options, setup.pool, setup.runsRoot, setup.work
	var logs bytes.Buffer
	if err := Run(context.Background(), options, &logs); err != nil {
		t.Fatalf("first run: %v\nlogs:\n%s", err, logs.String())
	}
	runDir := filepath.Join(options.RunsRoot, "run0001")
	if _, err := os.Stat(runDir); err != nil {
		t.Fatalf("run directory: %v", err)
	}
	manifestPath := filepath.Join(runDir, "run.json")
	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read run manifest: %v", err)
	}
	var runManifest iocontracts.RunManifest
	if err := json.Unmarshal(manifestData, &runManifest); err != nil {
		t.Fatalf("decode run manifest: %v", err)
	}
	if runManifest.RunNumber != 1 {
		t.Fatalf("run_number = %d, want 1", runManifest.RunNumber)
	}
	recomputed, err := shared.RunID(runManifest.Identity())
	if err != nil {
		t.Fatalf("recompute run_id: %v", err)
	}
	if recomputed != runManifest.RunID {
		t.Fatalf("run_id = %s, recomputed %s", runManifest.RunID, recomputed)
	}

	releaseLink := filepath.Join(runDir, "release", "current")
	releaseDir, err := filepath.EvalSymlinks(releaseLink)
	if err != nil {
		t.Fatalf("resolve release/current: %v", err)
	}
	for _, name := range []string{"release.parquet", "failures.parquet", "manifest.json", "dataset-card.md"} {
		if _, err := os.Stat(filepath.Join(releaseDir, name)); err != nil {
			t.Fatalf("release artifact %s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(runDir, "03a-allocate-task-quotas", "support", "support.parquet")); err != nil {
		t.Fatalf("03a wrote no support table: %v", err)
	}
	if _, err := os.Stat(filepath.Join(releaseDir, "support")); err == nil {
		t.Fatalf("the release contains a support copy")
	}
	for _, ledger := range []string{"review-ledger.parquet", "residual-ledger.parquet", "absence-ledger.parquet"} {
		if _, err := os.Stat(filepath.Join(runDir, "05-validate-and-export-release", ledger)); err == nil {
			t.Fatalf("skeleton export wrote %s", ledger)
		}
	}

	normalizedParts, err := os.ReadDir(filepath.Join(runDir, "01d-normalize-programs", "parts"))
	if err != nil {
		t.Fatalf("read normalized parts: %v", err)
	}
	normalizedByHash := map[string]string{}
	programIDByHash := map[string]string{}
	for _, part := range normalizedParts {
		rows, err := shared.ReadParquet[iocontracts.NormalizedProgram](filepath.Join(runDir, "01d-normalize-programs", "parts", part.Name()))
		if err != nil {
			t.Fatalf("read normalized part %s: %v", part.Name(), err)
		}
		for _, row := range rows {
			normalizedByHash[row.ProgramSHA256] = row.CanonicalText
			programIDByHash[row.ProgramSHA256] = row.ProgramID
		}
	}
	for _, program := range pool.Programs {
		text, ok := normalizedByHash[program.ProgramSHA256]
		if !ok {
			t.Fatalf("fixture program %s is missing from 01d", program.CADEvolveID)
		}
		if text != program.NormalizedText {
			t.Fatalf("fixture program %s normalized text drifted", program.CADEvolveID)
		}
	}
	assertPointProbes(t, runDir, pool)

	release, err := shared.ReadParquet[iocontracts.ReleaseRow](filepath.Join(releaseDir, "release.parquet"))
	if err != nil {
		t.Fatalf("read release: %v", err)
	}
	if len(release) == 0 {
		t.Fatalf("release has no rows")
	}
	failures, err := shared.ReadParquet[shared.FailureRecord](filepath.Join(releaseDir, "failures.parquet"))
	if err != nil {
		t.Fatalf("read failures: %v", err)
	}
	// A failure is a row, not a broken run (DS-ADR-06). The full P0 plan asks
	// for cells a small fixture cannot cover, so a `no_cover` rejection is
	// by-design; an extractor gap or corpus defect is not.
	failedPrograms := map[string]struct{}{}
	for _, failure := range failures {
		if failure.Disposition != shared.FailureDispositionByDesign {
			t.Fatalf("release failure %s (%s) is %s, want by_design", failure.ReasonCode, failure.Detail, failure.Disposition)
		}
		failedPrograms[failure.ProgramID] = struct{}{}
	}
	assertExecuteCadqueryTimings(t, runDir, len(pool.Programs), "executed")
	for _, pipelineStage := range []string{"01d-normalize-programs", "02a-extract-cadquery-ast", "02b-execute-cadquery", "02c-build-cad-graph"} {
		entries, err := os.ReadDir(filepath.Join(runsRoot, "cache", pipelineStage))
		if err != nil {
			t.Fatalf("read %s cache: %v", pipelineStage, err)
		}
		if len(entries) == 0 {
			t.Fatalf("%s wrote no cache entry", pipelineStage)
		}
	}
	definitions := readDefinitions(t, runDir)
	if len(definitions) != len(release) {
		t.Fatalf("release has %d rows, %d definitions were constructed", len(release), len(definitions))
	}
	seenTasks := map[string]struct{}{}
	familySplits := map[string]iocontracts.Split{}
	programsWithTasks := map[string]struct{}{}
	groups := map[string]struct{}{}
	for _, row := range release {
		if strings.TrimSpace(row.Prompt) == "" {
			t.Fatalf("task %s has an empty prompt", row.TaskID)
		}
		if sha256Text(row.Prompt) != row.PromptSHA256 {
			t.Fatalf("task %s prompt_sha256 does not recompute", row.TaskID)
		}
		if _, duplicate := seenTasks[row.TaskID]; duplicate {
			t.Fatalf("task_id %s appears twice", row.TaskID)
		}
		seenTasks[row.TaskID] = struct{}{}
		if previous, ok := familySplits[row.CadevolveProgramFamilyID]; ok && previous != row.Split {
			t.Fatalf("family %s sits in %s and %s", row.CadevolveProgramFamilyID, previous, row.Split)
		}
		familySplits[row.CadevolveProgramFamilyID] = row.Split
		definition, ok := definitions[row.TaskID]
		if !ok {
			t.Fatalf("task %s has no definition", row.TaskID)
		}
		programsWithTasks[row.ProgramSHA256] = struct{}{}
		groups[string(definition.TargetCategory)+"/"+string(definition.AnswerMeaning)] = struct{}{}
		if definition.TaskReasoningStepCount < 1 || definition.TaskReasoningStepCount > 5 {
			t.Fatalf("task %s has %d reasoning steps, want 1..5", row.TaskID, definition.TaskReasoningStepCount)
		}
		if definition.TaskClueStepCount < len(definition.TaskClues) ||
			definition.TaskReasoningStepCount != definition.TaskClueStepCount+1 {
			t.Fatalf("task %s step count does not match its clue and reference condition steps", row.TaskID)
		}
		if row.TaskReasoningStepCount != definition.TaskReasoningStepCount || len(row.ClueTypes) != len(definition.TaskClues) {
			t.Fatalf("task %s release step accounting differs from its definition", row.TaskID)
		}
		if canonicalAnswer(definition.GoldAnswer) != canonicalAnswer(row.GoldAnswer) {
			t.Fatalf("task %s release gold answer differs from the definition", row.TaskID)
		}
		assertReleaseAnswer(t, runDir, row, definition)
		if row.AnswerSHA256 == "" || row.AnswerSHA256 != definition.AnswerSHA256 {
			t.Fatalf("task %s answer_sha256 does not match its definition", row.TaskID)
		}
		if row.AnswerEvidence.AnswerEquivalentCount < 1 ||
			int(row.AnswerEvidence.AnswerEquivalentCount) != definition.ValidityRecord.AnswerEquivalentSize {
			t.Fatalf("task %s answer set size %d disagrees with the definition %d",
				row.TaskID, row.AnswerEvidence.AnswerEquivalentCount, definition.ValidityRecord.AnswerEquivalentSize)
		}
	}
	assertProgramsHaveTasksOrFailures(t, pool.Programs[1:], programsWithTasks, programIDByHash, failedPrograms)
	// The fixture pool's only non-seam edges are circular rims, so the sample
	// covers edge position rather than edge length. Edge length stays covered by
	// the box-with-hole golden record and the edge oracle.
	for _, group := range []string{
		string(iocontracts.TargetSolidState) + "/" + string(iocontracts.AnswerVolume),
		string(iocontracts.TargetFace) + "/" + string(iocontracts.AnswerArea),
		string(iocontracts.TargetEdge) + "/" + string(iocontracts.AnswerPosition),
	} {
		if _, ok := groups[group]; !ok {
			t.Fatalf("the M2 sample has no %s task", group)
		}
	}
	assertStageCountsReconcile(t, runDir, len(release))

	releaseManifestData, err := os.ReadFile(filepath.Join(releaseDir, "manifest.json"))
	if err != nil {
		t.Fatalf("read release manifest: %v", err)
	}
	var releaseManifest iocontracts.ReleaseManifest
	if err := json.Unmarshal(releaseManifestData, &releaseManifest); err != nil {
		t.Fatalf("decode release manifest: %v", err)
	}
	if releaseManifest.TaskCount != len(release) {
		t.Fatalf("manifest task_count = %d, want %d", releaseManifest.TaskCount, len(release))
	}
	if releaseManifest.GeneratorVersion == "" || releaseManifest.PromptTemplateVersion == "" ||
		releaseManifest.PromptsYAMLSHA256 == "" || releaseManifest.BalancePolicySHA256 == "" ||
		releaseManifest.ChecksPolicySHA256 == "" || releaseManifest.ReleaseSeed != iocontracts.RenderSeed(*options.ReleaseSeed) {
		t.Fatalf("manifest is missing a required field: %#v", releaseManifest)
	}
	if releaseManifest.SupportSchemaVersion != nil || releaseManifest.SupportTableSHA256 != nil ||
		releaseManifest.ReviewLedgerSHA256 != nil || releaseManifest.AbsenceLedgerSHA256 != nil ||
		releaseManifest.ResidualLedgerSHA256 != nil {
		t.Fatalf("skeleton manifest carries a support or ledger hash")
	}
	if releaseManifest.ExternalBenchmarkID != nil || releaseManifest.ExternalBenchmarkRevision != nil ||
		releaseManifest.ExternalBenchmarkSplit != nil || releaseManifest.ExternalBenchmarkProgramSetSHA256 != nil {
		t.Fatalf("P0 manifest carries benchmark fields")
	}
	registryPath := filepath.Join(releaseDir, "family-split-registry.parquet")
	registry, err := shared.ReadParquet[iocontracts.FamilySplitRegistryRow](registryPath)
	if err != nil {
		t.Fatalf("read family split registry: %v", err)
	}
	if len(registry) == 0 {
		t.Fatal("family split registry is empty")
	}
	checked := false
	for index, entry := range registry {
		if index > 0 && registry[index-1].CadevolveProgramFamilyID >= entry.CadevolveProgramFamilyID {
			t.Fatalf("family split registry is not sorted by family id")
		}
		for _, row := range release {
			if row.CadevolveProgramFamilyID == entry.CadevolveProgramFamilyID {
				if row.Split != entry.Split {
					t.Fatalf("registry split for %s = %s, release row carries %s", entry.CadevolveProgramFamilyID, entry.Split, row.Split)
				}
				checked = true
				break
			}
		}
	}
	if !checked {
		t.Fatal("registry does not describe a release family")
	}
	registryHash, err := shared.SHA256File(registryPath)
	if err != nil {
		t.Fatalf("hash family split registry: %v", err)
	}
	if releaseManifest.FamilySplitRegistrySHA256 == nil || *releaseManifest.FamilySplitRegistrySHA256 != string(registryHash) {
		t.Fatalf("manifest family_split_registry_sha256 does not match the file")
	}
	if releaseManifest.DistinctAnswerCount == 0 {
		t.Fatal("manifest distinct_answer_count is zero")
	}
	splitStepTotal := 0
	for _, steps := range releaseManifest.SplitTaskReasoningStepCounts {
		for _, count := range steps {
			splitStepTotal += count
		}
	}
	if splitStepTotal != len(release) {
		t.Fatalf("split task reasoning step counts sum to %d, want %d", splitStepTotal, len(release))
	}
	graphRow := false
	for _, check := range releaseManifest.Checks {
		if check.CheckID == "graph_completeness" {
			graphRow = true
			if check.Outcome != "pass" {
				t.Fatalf("graph_completeness outcome = %s, want pass", check.Outcome)
			}
		}
	}
	if !graphRow {
		t.Fatalf("manifest has no graph_completeness row")
	}

	releaseHash := fileHash(t, filepath.Join(releaseDir, "release.parquet"))
	markerHashesBefore := markerHashes(t, runDir)
	partCountBefore := partCount(t, runDir)
	firstLogs := logs.String()
	logs.Reset()
	if err := Run(context.Background(), options, &logs); err != nil {
		t.Fatalf("second run: %v\nlogs:\n%s", err, logs.String())
	}
	if got := fileHash(t, filepath.Join(releaseDir, "release.parquet")); got != releaseHash {
		t.Fatalf("second run changed release.parquet")
	}
	if got := markerHashes(t, runDir); !equalMaps(markerHashesBefore, got) {
		for name, hash := range got {
			if markerHashesBefore[name] != hash {
				t.Fatalf("second run changed the %s marker: %s, was %s\nfirst logs:\n%s\nsecond logs:\n%s", name, hash, markerHashesBefore[name], firstLogs, logs.String())
			}
		}
		t.Fatalf("second run changed a pipeline stage marker")
	}
	if got := partCount(t, runDir); got != partCountBefore {
		t.Fatalf("second run wrote parts: %d, was %d", got, partCountBefore)
	}

	t.Run("a replan appends no definition and skips the render", func(t *testing.T) {
		definitions := committedPartFiles(t, filepath.Join(runDir, "03b-construct-task-definitions", "parts"))
		renders := committedPartFiles(t, filepath.Join(runDir, "04-render-prompt-and-choices", "parts"))
		replanTaskQuotaPlan(t, runDir)
		logs.Reset()
		if err := Run(context.Background(), options, &logs); err != nil {
			t.Fatalf("replanned run: %v\nlogs:\n%s", err, logs.String())
		}
		assertPartFilesUnchanged(t, definitions)
		assertPartFilesUnchanged(t, renders)
		if got := fileHash(t, filepath.Join(releaseDir, "release.parquet")); got != releaseHash {
			t.Fatalf("a replan changed release.parquet")
		}
		if !strings.Contains(logs.String(), `"pipeline_stage":"03b-construct-task-definitions","event":"start"`) {
			t.Fatalf("a replan did not rerun 03b")
		}
		if !strings.Contains(logs.String(), `"pipeline_stage":"04-render-prompt-and-choices","event":"skip"`) {
			t.Fatalf("a replan rebuilt the render:\n%s", logs.String())
		}
	})

	interruptedProgram := pool.Programs[0].ProgramSHA256
	for _, pipelineStage := range []string{"02a-extract-cadquery-ast", "02b-execute-cadquery", "02c-build-cad-graph", "03b-construct-task-definitions"} {
		markerPath := filepath.Join(runDir, pipelineStage, "stage.json")
		if err := os.Remove(markerPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("remove %s: %v", markerPath, err)
		}
	}
	// A committed definition part is not part of the interrupted state: an
	// accepted task is immutable, and a deleted definition part is an integrity
	// error the force path repairs (the "missing part" subtest below). The
	// interrupt simulation removes the markers and the extraction captures, so
	// the run re-enters 03b with its accepted definitions on disk and must
	// append nothing.
	unitPartPath := filepath.Join(runDir, "02b-execute-cadquery", "parts", interruptedProgram)
	if err := os.RemoveAll(unitPartPath); err != nil {
		t.Fatalf("remove %s: %v", unitPartPath, err)
	}
	graphParts, err := os.ReadDir(filepath.Join(runDir, "02c-build-cad-graph", "parts"))
	if err != nil {
		t.Fatalf("read 02c parts: %v", err)
	}
	for _, part := range graphParts {
		partPath := filepath.Join(runDir, "02c-build-cad-graph", "parts", part.Name())
		if err := os.RemoveAll(partPath); err != nil {
			t.Fatalf("remove %s: %v", partPath, err)
		}
	}
	logs.Reset()
	if err := Run(context.Background(), options, &logs); err != nil {
		t.Fatalf("resume run: %v\nlogs:\n%s", err, logs.String())
	}
	if got := fileHash(t, filepath.Join(releaseDir, "release.parquet")); got != releaseHash {
		t.Fatalf("resume run changed release.parquet")
	}
	assertExecuteCadqueryTimings(t, runDir, len(pool.Programs), "cache_hit")

	var status bytes.Buffer
	if err := Status(context.Background(), runDir, &status); err != nil {
		t.Fatalf("status: %v", err)
	}
	for _, pipelineStage := range iocontracts.SelectableStages {
		if !strings.Contains(status.String(), string(pipelineStage)) {
			t.Fatalf("status does not report %s:\n%s", pipelineStage, status.String())
		}
	}
	assertShardParts(t, runDir, []string{
		"01d-normalize-programs",
		"02a-extract-cadquery-ast",
		"02c-build-cad-graph",
		"03b-construct-task-definitions",
		"04-render-prompt-and-choices",
	})

	t.Run("a missing template blocks the release", func(t *testing.T) {
		promptData, err := os.ReadFile(options.Prompts)
		if err != nil {
			t.Fatalf("read prompts: %v", err)
		}
		var document map[string]any
		if err := yaml.Unmarshal(promptData, &document); err != nil {
			t.Fatalf("decode prompts: %v", err)
		}
		namespaces := document["namespaces"].(map[string]any)
		dataset := namespaces["dataset"].(map[string]any)
		templates := dataset["templates"].(map[string]any)
		delete(templates, "dataset.question.volume")
		changed, err := yaml.Marshal(document)
		if err != nil {
			t.Fatalf("encode prompts: %v", err)
		}
		promptPath := filepath.Join(work, "prompts-missing.yaml")
		if err := os.WriteFile(promptPath, changed, 0o644); err != nil {
			t.Fatalf("write prompts: %v", err)
		}
		missing := options
		missing.RunsRoot = filepath.Join(work, "missing-template-runs")
		missing.Prompts = promptPath
		logs.Reset()
		if err := Run(context.Background(), missing, &logs); err == nil {
			t.Fatalf("run with a missing template succeeded")
		}
		if _, err := os.Stat(filepath.Join(missing.RunsRoot, "run0001", "release", "current")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("failed run left a release/current: %v", err)
		}
	})

	t.Run("a missing check policy blocks the release", func(t *testing.T) {
		missing := options
		missing.RunsRoot = filepath.Join(work, "missing-checks-runs")
		missing.Checks = filepath.Join(work, "missing-checks.yaml")
		logs.Reset()
		if err := Run(context.Background(), missing, &logs); err == nil {
			t.Fatalf("run with a missing check policy succeeded")
		}
		if _, err := os.Stat(filepath.Join(missing.RunsRoot, "run0001", "release", "current")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("failed run left a release/current: %v", err)
		}
	})

	t.Run("a held run lock blocks a second run", func(t *testing.T) {
		release, err := shared.AcquireRunLock(runDir, runManifest.RunID)
		if err != nil {
			t.Fatalf("acquire run lock: %v", err)
		}
		defer func() { _ = release() }()
		logs.Reset()
		if err := Run(context.Background(), options, &logs); err == nil {
			t.Fatalf("second run with a held lock succeeded")
		}
	})

	t.Run("a forced stage is byte-identical", func(t *testing.T) {
		forced := options
		forced.Force = []string{"04-render-prompt-and-choices"}
		logs.Reset()
		if err := Run(context.Background(), forced, &logs); err != nil {
			t.Fatalf("forced run: %v\nlogs:\n%s", err, logs.String())
		}
		if got := fileHash(t, filepath.Join(releaseDir, "release.parquet")); got != releaseHash {
			t.Fatalf("forced run changed release.parquet")
		}
	})

	t.Run("a flush row limit rewrites the same bytes", func(t *testing.T) {
		before := map[string]string{}
		for _, pipelineStage := range []string{
			"01d-normalize-programs",
			"02a-extract-cadquery-ast",
			"02c-build-cad-graph",
			"03b-construct-task-definitions",
		} {
			entries, err := os.ReadDir(filepath.Join(runDir, pipelineStage, "parts"))
			if err != nil || len(entries) == 0 {
				t.Fatalf("read %s parts: %v", pipelineStage, err)
			}
			path := filepath.Join(runDir, pipelineStage, "parts", entries[0].Name())
			before[path] = partHash(t, path)
		}
		flushed := options
		flushed.Force = []string{
			"01d-normalize-programs",
			"02a-extract-cadquery-ast",
			"02c-build-cad-graph",
			"03b-construct-task-definitions",
			"04-render-prompt-and-choices",
		}
		flushed.FlushRows = 1
		logs.Reset()
		if err := Run(context.Background(), flushed, &logs); err != nil {
			t.Fatalf("flush-limited run: %v\nlogs:\n%s", err, logs.String())
		}
		for path, want := range before {
			if got := partHash(t, path); got != want {
				t.Fatalf("a flush-limited run changed %s", path)
			}
		}
		if got := fileHash(t, filepath.Join(releaseDir, "release.parquet")); got != releaseHash {
			t.Fatalf("a flush-limited run changed release.parquet")
		}
		if !regexp.MustCompile(`"flush_count":[1-9]`).MatchString(logs.String()) {
			t.Fatalf("flush-limited run reported no intermediate commit:\n%s", logs.String())
		}
		logs.Reset()
		if err := Run(context.Background(), options, &logs); err != nil {
			t.Fatalf("a no-op run after a forced pipeline stage: %v\nlogs:\n%s", err, logs.String())
		}
	})

	t.Run("a corrupt part is named and force repairs it", func(t *testing.T) {
		partsDirectory := filepath.Join(runDir, "04-render-prompt-and-choices", "parts")
		entries, err := os.ReadDir(partsDirectory)
		if err != nil || len(entries) == 0 {
			t.Fatalf("read 04 parts: %v", err)
		}
		partPath := filepath.Join(partsDirectory, entries[0].Name())
		original := fileHash(t, partPath)
		if err := os.Truncate(partPath, 64); err != nil {
			t.Fatalf("truncate %s: %v", partPath, err)
		}
		logs.Reset()
		if err := Run(context.Background(), options, &logs); err == nil || !strings.Contains(err.Error(), partPath) {
			t.Fatalf("run with a corrupt part error = %v, want it to name %s", err, partPath)
		}
		repaired := options
		repaired.Force = []string{"04-render-prompt-and-choices"}
		logs.Reset()
		if err := Run(context.Background(), repaired, &logs); err != nil {
			t.Fatalf("force after corruption: %v\nlogs:\n%s", err, logs.String())
		}
		if got := fileHash(t, partPath); got != original {
			t.Fatalf("force did not restore the corrupt part")
		}
		if got := fileHash(t, filepath.Join(releaseDir, "release.parquet")); got != releaseHash {
			t.Fatalf("repairing a corrupt part changed release.parquet")
		}
	})

	t.Run("a missing part is an integrity error and force restores it", func(t *testing.T) {
		partsDirectory := filepath.Join(runDir, "04-render-prompt-and-choices", "parts")
		entries, err := os.ReadDir(partsDirectory)
		if err != nil || len(entries) == 0 {
			t.Fatalf("read 04 parts: %v", err)
		}
		partPath := filepath.Join(partsDirectory, entries[0].Name())
		original := fileHash(t, partPath)
		if err := os.Remove(partPath); err != nil {
			t.Fatalf("remove %s: %v", partPath, err)
		}
		logs.Reset()
		if err := Run(context.Background(), options, &logs); err == nil {
			t.Fatalf("run with a missing part succeeded")
		}
		repaired := options
		repaired.Force = []string{"04-render-prompt-and-choices"}
		logs.Reset()
		if err := Run(context.Background(), repaired, &logs); err != nil {
			t.Fatalf("force after a missing part: %v\nlogs:\n%s", err, logs.String())
		}
		if got := fileHash(t, partPath); got != original {
			t.Fatalf("force did not restore the missing part")
		}
	})

	t.Run("a tampered manifest is an integrity error", func(t *testing.T) {
		mismatchRoot := filepath.Join(work, "mismatch")
		mismatchDir := filepath.Join(mismatchRoot, "run0001")
		if err := os.MkdirAll(mismatchDir, 0o755); err != nil {
			t.Fatalf("create mismatch root: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(runDir, "run.json"))
		if err != nil {
			t.Fatalf("read run manifest: %v", err)
		}
		var document map[string]any
		if err := json.Unmarshal(data, &document); err != nil {
			t.Fatalf("decode run manifest: %v", err)
		}
		document["plan_seed"] = 8
		changed, err := json.Marshal(document)
		if err != nil {
			t.Fatalf("encode run manifest: %v", err)
		}
		if err := os.WriteFile(filepath.Join(mismatchDir, "run.json"), changed, 0o644); err != nil {
			t.Fatalf("write changed manifest: %v", err)
		}
		mismatched := options
		mismatched.RunsRoot = mismatchRoot
		mismatched.RunDir = mismatchDir
		logs.Reset()
		err = Run(context.Background(), mismatched, &logs)
		if err == nil {
			t.Fatalf("run with a changed manifest succeeded")
		}
		var blocked *BlockedError
		if !errors.As(err, &blocked) {
			t.Fatalf("tampered manifest error = %v, want a BlockedError", err)
		}
		if code := reportError(err, io.Discard); code != ExitBlocked {
			t.Fatalf("tampered manifest exit code = %d, want %d", code, ExitBlocked)
		}
	})

	t.Run("a changed input on resume names the field and exits 1", func(t *testing.T) {
		before := markerHashes(t, runDir)
		changed := options
		changed.RunDir = runDir
		otherSeed := *options.ReleaseSeed + 1
		changed.ReleaseSeed = &otherSeed
		logs.Reset()
		err := Run(context.Background(), changed, &logs)
		if err == nil {
			t.Fatalf("resuming with a changed release seed succeeded")
		}
		var blocked *BlockedError
		if !errors.As(err, &blocked) {
			t.Fatalf("error = %v, want a BlockedError", err)
		}
		if !strings.Contains(err.Error(), "release_seed") {
			t.Fatalf("error does not name release_seed: %v", err)
		}
		var stderr bytes.Buffer
		if code := reportError(err, &stderr); code != ExitBlocked {
			t.Fatalf("exit code = %d, want %d", code, ExitBlocked)
		}
		if !strings.Contains(stderr.String(), "release_seed") {
			t.Fatalf("stderr does not name release_seed: %s", stderr.String())
		}
		if !equalMaps(before, markerHashes(t, runDir)) {
			t.Fatalf("a manifest mismatch rewrote a pipeline stage marker")
		}
	})
	t.Run("a graph rejection is a failure row", func(t *testing.T) {
		failed := pool.Programs[1]
		part := filepath.Join(runDir, "02c-build-cad-graph", "parts")
		if err := os.RemoveAll(part); err != nil {
			t.Fatalf("remove graph parts: %v", err)
		}
		original := buildGraph
		buildGraph = func(ctx context.Context, input build_cad_graph.Input) (build_cad_graph.Tables, iocontracts.Sha256, error) {
			if input.ProgramSHA256 == failed.ProgramSHA256 {
				return build_cad_graph.Tables{}, "", errors.New("test rejection")
			}
			return original(ctx, input)
		}
		defer func() { buildGraph = original }()
		environment, err := newEnvironment(runDir, runManifest, options, newLogger(LogLevelError, &bytes.Buffer{}))
		if err != nil {
			t.Fatalf("new environment: %v", err)
		}
		// A fresh cache keeps this test from restoring the pre-rejection shard.
		// The first pass builds the rejection into a cache entry; the second
		// removes the run parts and proves the entry restores the failure row.
		environment.cache = shared.Cache{Root: t.TempDir()}
		result, err := environment.pipelineStage02c(context.Background())
		if err != nil {
			t.Fatalf("02c: %v", err)
		}
		if result.FailureCount != 1 {
			t.Fatalf("02c failures = %d, want 1", result.FailureCount)
		}
		failures, err := environment.failureRecords(iocontracts.Stem02cBuildCADGraph)
		if err != nil {
			t.Fatalf("read 02c failures: %v", err)
		}
		if len(failures) != 1 || failures[0].InputSHA256 == nil || *failures[0].InputSHA256 != failed.ProgramSHA256 {
			t.Fatalf("02c failure rows = %#v", failures)
		}
		parts, err := os.ReadDir(part)
		if err != nil {
			t.Fatalf("read 02c parts: %v", err)
		}
		for _, entry := range parts {
			if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "shard-") {
				t.Fatalf("02c wrote a non-shard part %q", entry.Name())
			}
			if !shared.PartHasFailureTable(filepath.Join(part, entry.Name())) {
				t.Fatalf("02c part %q has no %s", entry.Name(), shared.FailureTableName)
			}
		}
		if entries, err := os.ReadDir(filepath.Join(runDir, "02c-build-cad-graph", "failures")); err == nil && len(entries) != 0 {
			t.Fatalf("02c wrote %d standalone failure parts", len(entries))
		}
		if err := os.RemoveAll(part); err != nil {
			t.Fatalf("remove graph parts before the cache pass: %v", err)
		}
		resumed, err := environment.pipelineStage02c(context.Background())
		if err != nil {
			t.Fatalf("resume 02c: %v", err)
		}
		if resumed.UnitsRecomputed != 0 || resumed.UnitsReused == 0 {
			t.Fatalf("02c resume recomputed %d units and reused %d, want 0 and >0", resumed.UnitsRecomputed, resumed.UnitsReused)
		}
		if resumed.FailureCount != 1 {
			t.Fatalf("02c resume reports %d failures, want the shard's own row", resumed.FailureCount)
		}
		// The direct stage calls wrote a rejection part set without a marker.
		// Drop it and let a normal pass restore the committed graph from the
		// shared cache so the later run-contract subtests start from the
		// committed part set.
		if err := os.RemoveAll(part); err != nil {
			t.Fatalf("remove graph parts before the restore: %v", err)
		}
		if err := os.Remove(filepath.Join(runDir, "02c-build-cad-graph", "stage.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("remove the 02c marker before the restore: %v", err)
		}
		logs.Reset()
		if err := Run(context.Background(), options, &logs); err != nil {
			t.Fatalf("restore 02c after the rejection test: %v\nlogs:\n%s", err, logs.String())
		}
	})

	t.Run("an AST rejection is one failure row and does not cascade", func(t *testing.T) {
		rejectedRows := slices.Clone(setup.cacheRows)
		rejectedRows[0].NormalizedCode = "import cadquery as cq\nresult = cq.Workplane(\"XY\").box(10, 10, 10).faces(\">Z\").workplane().hole(2)\n"
		rejectedCache := filepath.Join(work, "cadevolve_sources_rejected.parquet")
		if err := shared.WriteParquetPart(rejectedCache, rejectedRows, shared.PartMetadata{
			SchemaVersion:    pool.CacheSchemaVersion,
			GeneratorVersion: "test",
			Complete:         true,
		}); err != nil {
			t.Fatalf("write rejected fixture cache: %v", err)
		}
		rejectedRoot := filepath.Join(work, "reject-runs")
		rejectedOptions := options
		rejectedOptions.RunsRoot = rejectedRoot
		rejectedOptions.ExternalDataset = rejectedCache
		logs.Reset()
		if err := Run(context.Background(), rejectedOptions, &logs); err != nil {
			t.Fatalf("run with an AST rejection: %v\nlogs:\n%s", err, logs.String())
		}
		rejectedRunDir := filepath.Join(rejectedRoot, "run0001")
		releaseRows, err := shared.ReadParquet[iocontracts.ReleaseRow](filepath.Join(rejectedRunDir, "release", "current", "release.parquet"))
		if err != nil {
			t.Fatalf("read rejected release: %v", err)
		}
		if len(releaseRows) == 0 {
			t.Fatalf("release has no rows for the two accepted programs")
		}
		accepted := map[string]struct{}{}
		for _, program := range pool.Programs[1:] {
			accepted[program.ProgramSHA256] = struct{}{}
		}
		for _, row := range releaseRows {
			if _, ok := accepted[row.ProgramSHA256]; !ok {
				t.Fatalf("release row for %s does not belong to an accepted program", row.ProgramSHA256)
			}
		}
		failures, err := shared.ReadParquet[shared.FailureRecord](filepath.Join(rejectedRunDir, "release", "current", "failures.parquet"))
		if err != nil {
			t.Fatalf("read rejected failures: %v", err)
		}
		// The rejected program contributes exactly one 02a row and must not
		// cascade; a later by-design 03b rejection on an accepted program is
		// still a row, not a cascade.
		astRejections := 0
		rejectedProgram := ""
		for _, failure := range failures {
			if failure.PipelineStage == iocontracts.PipelineStage02aExtractCadqueryAst {
				if failure.ReasonCode == "" {
					t.Fatalf("02a failure row = %#v, want a reason", failure)
				}
				if failure.InputSHA256 == nil {
					t.Fatalf("02a failure row = %#v, want an input hash", failure)
				}
				rejectedProgram = *failure.InputSHA256
				astRejections++
				continue
			}
			if failure.Disposition != shared.FailureDispositionByDesign {
				t.Fatalf("failure %s (%s) is %s, want by_design", failure.ReasonCode, failure.Detail, failure.Disposition)
			}
		}
		if astRejections != 1 {
			t.Fatalf("release has %d 02a rejections, want 1", astRejections)
		}
		parts, err := os.ReadDir(filepath.Join(rejectedRunDir, "02b-execute-cadquery", "parts"))
		if err != nil {
			t.Fatalf("read rejected 02b parts: %v", err)
		}
		if len(parts) != len(pool.Programs)-1 {
			t.Fatalf("02b committed %d parts, want %d", len(parts), len(pool.Programs)-1)
		}

		// The rejected shard's failure row is inside its cacheable part. Drop
		// the run parts, restore from cache, and require the rejection back.
		rejectedManifest, err := shared.ReadRunManifest(rejectedRunDir)
		if err != nil {
			t.Fatalf("read rejected run manifest: %v", err)
		}
		environment, err := newEnvironment(rejectedRunDir, rejectedManifest, rejectedOptions, newLogger(LogLevelError, &bytes.Buffer{}))
		if err != nil {
			t.Fatalf("new rejected environment: %v", err)
		}
		partsDirectory := filepath.Join(rejectedRunDir, "02a-extract-cadquery-ast", "parts")
		if err := os.RemoveAll(partsDirectory); err != nil {
			t.Fatalf("remove rejected AST parts: %v", err)
		}
		identity := environment.pipelineStageIdentityValue(iocontracts.Stem02aExtractCadQueryAST)
		rejectedShard := shared.ShardFor(rejectedProgram, rejectedManifest.JournalShardCount)
		cacheIdentity := shared.SHA256Bytes([]byte(fmt.Sprintf("%s\x00%d", identity, rejectedShard)))
		cacheEntry := environment.cache.EntryDirectory(iocontracts.Stem02aExtractCadQueryAST, cacheIdentity)
		cachedFailureTable := filepath.Join(cacheEntry, shared.FailureTableName)
		if !shared.PartHasFailureTable(cacheEntry) {
			t.Fatalf("rejected shard cache entry %s has no %s", cacheEntry, shared.FailureTableName)
		}
		restored, err := environment.pipelineStage02a(context.Background())
		if err != nil {
			t.Fatalf("cached 02a: %v", err)
		}
		if restored.FailureCount != 1 {
			t.Fatalf("cached 02a reports %d failures, want 1", restored.FailureCount)
		}
		restoredFailures, err := environment.failureRecords(iocontracts.Stem02aExtractCadQueryAST)
		if err != nil {
			t.Fatalf("read restored 02a failures: %v", err)
		}
		if len(restoredFailures) != 1 || restoredFailures[0].ReasonCode == "" {
			t.Fatalf("restored 02a failures = %#v", restoredFailures)
		}
		// A restored cache entry links its file into the run part, so the same
		// inode proves the worker did not produce the rejection.
		restoredPart := filepath.Join(partsDirectory, fmt.Sprintf("shard-%02d-%s", rejectedShard, identity))
		cachedInfo, err := os.Stat(cachedFailureTable)
		if err != nil {
			t.Fatalf("stat cached failure table: %v", err)
		}
		restoredInfo, err := os.Stat(filepath.Join(restoredPart, shared.FailureTableName))
		if err != nil {
			t.Fatalf("stat restored failure table: %v", err)
		}
		if !os.SameFile(cachedInfo, restoredInfo) {
			t.Fatalf("restored failure table is not the cache entry's file")
		}
	})

	t.Run("two 02b workers produce the same release", func(t *testing.T) {
		parallelRoot := filepath.Join(work, "parallel-runs")
		parallelOptions := options
		parallelOptions.RunsRoot = parallelRoot
		parallelOptions.Jobs = 2
		logs.Reset()
		if err := Run(context.Background(), parallelOptions, &logs); err != nil {
			t.Fatalf("parallel run: %v\nlogs:\n%s", err, logs.String())
		}
		parallelRelease := filepath.Join(parallelRoot, "run0001", "release", "current", "release.parquet")
		if got := fileHash(t, parallelRelease); got != releaseHash {
			t.Fatalf("a parallel 02b run changed release.parquet")
		}
		marker, err := shared.ReadPipelineStageMarker(filepath.Join(parallelRoot, "run0001"), iocontracts.Stem02bExecuteCadQuery)
		if err != nil || marker == nil {
			t.Fatalf("parallel 02b marker = %#v, %v", marker, err)
		}
		if marker.PartCount != len(pool.Programs) {
			t.Fatalf("parallel 02b wrote %d parts, want %d", marker.PartCount, len(pool.Programs))
		}
	})

	t.Run("list reports invalid run directories and ignores other folders", func(t *testing.T) {
		listRoot := filepath.Join(work, "list-runs")
		if err := os.MkdirAll(filepath.Join(listRoot, "run0004"), 0o755); err != nil {
			t.Fatalf("create run0004: %v", err)
		}
		if err := os.MkdirAll(filepath.Join(listRoot, "run0005"), 0o755); err != nil {
			t.Fatalf("create run0005: %v", err)
		}
		if err := os.MkdirAll(filepath.Join(listRoot, "notes"), 0o755); err != nil {
			t.Fatalf("create notes: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(runDir, "run.json"))
		if err != nil {
			t.Fatalf("read run manifest: %v", err)
		}
		var document map[string]any
		if err := json.Unmarshal(data, &document); err != nil {
			t.Fatalf("decode run manifest: %v", err)
		}
		document["run_number"] = 6
		changed, err := json.Marshal(document)
		if err != nil {
			t.Fatalf("encode run manifest: %v", err)
		}
		if err := os.WriteFile(filepath.Join(listRoot, "run0005", "run.json"), changed, 0o644); err != nil {
			t.Fatalf("write run0005 manifest: %v", err)
		}
		var listOut, listErr bytes.Buffer
		if code := Main(context.Background(), []string{"list", "--runs-root", listRoot}, &listOut, &listErr); code != ExitBlocked {
			t.Fatalf("list exit code = %d, want %d", code, ExitBlocked)
		}
		for _, want := range []string{"run0004\tinvalid", "run0005\tinvalid"} {
			if !strings.Contains(listOut.String(), want) {
				t.Fatalf("list output does not hold %q:\n%s", want, listOut.String())
			}
		}
		if strings.Contains(listOut.String(), "notes") {
			t.Fatalf("list printed a non-run folder:\n%s", listOut.String())
		}
	})

	t.Run("a shared cache reproduces the run", func(t *testing.T) {
		cachedRoot := filepath.Join(work, "cached-runs")
		cachedOptions := options
		cachedOptions.RunsRoot = cachedRoot
		cachedOptions.CacheDir = filepath.Join(runsRoot, "cache")
		logs.Reset()
		if err := Run(context.Background(), cachedOptions, &logs); err != nil {
			t.Fatalf("cached run: %v\nlogs:\n%s", err, logs.String())
		}
		cachedRunDir := filepath.Join(cachedRoot, "run0001")
		cachedRelease := filepath.Join(cachedRunDir, "release", "current", "release.parquet")
		if got := fileHash(t, cachedRelease); got != releaseHash {
			t.Fatalf("a cache-hit run changed release.parquet")
		}
		originalReleaseID := releaseIDFromManifest(t, releaseDir)
		cachedReleaseDir := filepath.Join(cachedRunDir, "release", "current")
		if got := releaseIDFromManifest(t, cachedReleaseDir); got != originalReleaseID {
			t.Fatalf("a cache-hit run changed release_id: %q, want %q", got, originalReleaseID)
		}
		originalParts, err := os.ReadDir(filepath.Join(runDir, "02b-execute-cadquery", "parts"))
		if err != nil {
			t.Fatalf("read original 02b parts: %v", err)
		}
		for _, part := range originalParts {
			original := partHash(t, filepath.Join(runDir, "02b-execute-cadquery", "parts", part.Name()))
			cached := partHash(t, filepath.Join(cachedRunDir, "02b-execute-cadquery", "parts", part.Name()))
			if cached != original {
				t.Fatalf("cache-hit 02b part %s is not byte-identical", part.Name())
			}
		}
	})

	t.Run("a force of 05 re-exports the same release", func(t *testing.T) {
		forced := options
		forced.Force = []string{"05-validate-and-export-release"}
		logs.Reset()
		if err := Run(context.Background(), forced, &logs); err != nil {
			t.Fatalf("force 05: %v\nlogs:\n%s", err, logs.String())
		}
		if got := fileHash(t, filepath.Join(releaseDir, "release.parquet")); got != releaseHash {
			t.Fatalf("force 05 changed release.parquet")
		}
		entries, err := os.ReadDir(filepath.Join(runDir, "release"))
		if err != nil {
			t.Fatalf("read release root: %v", err)
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".force-backup-") {
				t.Fatalf("force 05 left a backup directory %s", entry.Name())
			}
		}
	})

	t.Run("a valid altered part aborts a force", func(t *testing.T) {
		partsDirectory := filepath.Join(runDir, "04-render-prompt-and-choices", "parts")
		entries, err := os.ReadDir(partsDirectory)
		if err != nil || len(entries) == 0 {
			t.Fatalf("read 04 parts: %v", err)
		}
		partPath := filepath.Join(partsDirectory, entries[0].Name())
		originalHash := fileHash(t, partPath)
		rows, err := shared.ReadParquet[iocontracts.ReleaseRow](partPath)
		if err != nil {
			t.Fatalf("read 04 part: %v", err)
		}
		if len(rows) == 0 {
			t.Fatalf("04 part has no rows")
		}
		metadata, err := shared.ReadPartMetadata(partPath)
		if err != nil {
			t.Fatalf("read 04 part metadata: %v", err)
		}
		doctoredRows := slices.Clone(rows)
		doctoredRows[0].Prompt += "\n"
		if err := shared.WriteParquetPart(partPath, doctoredRows, shared.PartMetadata{
			PipelineStage:          iocontracts.Stem04RenderPromptAndChoices,
			Shard:                  metadata["cadqa.shard"],
			ArtifactIdentitySHA256: iocontracts.Sha256(metadata["cadqa.artifact_identity_sha256"]),
			SchemaVersion:          metadata["cadqa.schema_version"],
			GeneratorVersion:       metadata["cadqa.generator_version"],
			Complete:               true,
		}); err != nil {
			t.Fatalf("write doctored part: %v", err)
		}
		doctoredHash := fileHash(t, partPath)
		forced := options
		forced.Force = []string{"04-render-prompt-and-choices"}
		logs.Reset()
		if err := Run(context.Background(), forced, &logs); err == nil {
			t.Fatalf("force accepted a valid but altered part")
		}
		if got := fileHash(t, partPath); got != doctoredHash {
			t.Fatalf("a failed force did not leave the committed part in place")
		}
		if err := shared.WriteParquetPart(partPath, rows, shared.PartMetadata{
			PipelineStage:          iocontracts.Stem04RenderPromptAndChoices,
			Shard:                  metadata["cadqa.shard"],
			ArtifactIdentitySHA256: iocontracts.Sha256(metadata["cadqa.artifact_identity_sha256"]),
			SchemaVersion:          metadata["cadqa.schema_version"],
			GeneratorVersion:       metadata["cadqa.generator_version"],
			Complete:               true,
		}); err != nil {
			t.Fatalf("restore 04 part: %v", err)
		}
		if got := fileHash(t, partPath); got != originalHash {
			t.Fatalf("restoring the 04 part did not reproduce its bytes")
		}
	})

	t.Run("a failed export leaves the previous release untouched", func(t *testing.T) {
		link := filepath.Join(runDir, "release", "current")
		originalTarget, err := os.Readlink(link)
		if err != nil {
			t.Fatalf("read release/current: %v", err)
		}
		originalExport := exportRelease
		exportRelease = func(context.Context, validate_and_export_release.Input) (validate_and_export_release.Output, error) {
			return validate_and_export_release.Output{}, errors.New("injected export failure")
		}
		defer func() { exportRelease = originalExport }()
		failed := options
		failed.Force = []string{"05-validate-and-export-release"}
		logs.Reset()
		if err := Run(context.Background(), failed, &logs); err == nil {
			t.Fatalf("a failed export reported success")
		}
		target, err := os.Readlink(link)
		if err != nil {
			t.Fatalf("read release/current after failure: %v", err)
		}
		if target != originalTarget {
			t.Fatalf("release/current moved on a failed export: %q, want %q", target, originalTarget)
		}
		if got := fileHash(t, filepath.Join(releaseDir, "release.parquet")); got != releaseHash {
			t.Fatalf("a failed export changed the previous release")
		}
	})

	t.Run("an interrupt keeps committed units and resume finishes the run", func(t *testing.T) {
		interruptRoot := filepath.Join(work, "interrupt-runs")
		interrupt := make(chan struct{})
		closed := false
		interruptedOptions := options
		interruptedOptions.RunsRoot = interruptRoot
		interruptedOptions.Interrupt = interrupt
		interruptedOptions.FlushInterval = 30 * time.Second
		interruptedOptions.observeUnitStart = func(iocontracts.NormalizedProgram) {
			if !closed {
				closed = true
				close(interrupt)
			}
		}
		var executionMu sync.Mutex
		var executed []string
		interruptedOptions.observeUnitExecution = func(program iocontracts.NormalizedProgram) {
			executionMu.Lock()
			executed = append(executed, program.ProgramSHA256)
			executionMu.Unlock()
		}
		logs.Reset()
		if err := Run(context.Background(), interruptedOptions, &logs); !errors.Is(err, context.Canceled) {
			t.Fatalf("interrupted run error = %v, want context.Canceled", err)
		}
		if len(executed) != 1 {
			t.Fatalf("interrupted run executed %d programs, want 1", len(executed))
		}
		interruptedDir := filepath.Join(interruptRoot, "run0001")
		if _, err := os.Stat(filepath.Join(interruptedDir, "02b-execute-cadquery", "stage.json")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("an interrupted 02b wrote a completion marker: %v", err)
		}
		parts, err := os.ReadDir(filepath.Join(interruptedDir, "02b-execute-cadquery", "parts"))
		if err != nil {
			t.Fatalf("read interrupted 02b parts: %v", err)
		}
		if len(parts) != 1 {
			t.Fatalf("interrupted 02b committed %d parts, want 1", len(parts))
		}
		metadata, err := shared.ReadPartMetadata(filepath.Join(interruptedDir, "02b-execute-cadquery", "parts", parts[0].Name()))
		if err != nil {
			t.Fatalf("read interrupted part metadata: %v", err)
		}
		if metadata["cadqa.complete"] != "true" || metadata["cadqa.unit_key"] == "" {
			t.Fatalf("interrupted part metadata = %#v, want a complete unit part", metadata)
		}
		var statusOut, statusErr bytes.Buffer
		if code := Main(context.Background(), []string{"status", "--run-dir", interruptedDir}, &statusOut, &statusErr); code != ExitOK {
			t.Fatalf("status after interrupt = %d: %s", code, statusErr.String())
		}
		if !regexp.MustCompile(`02b-execute-cadquery\s+partial\s+1\s+`).MatchString(statusOut.String()) {
			t.Fatalf("status does not report one partial 02b unit:\n%s", statusOut.String())
		}

		resumedOptions := interruptedOptions
		resumedOptions.Interrupt = nil
		resumedOptions.observeUnitStart = nil
		logs.Reset()
		if err := Run(context.Background(), resumedOptions, &logs); err != nil {
			t.Fatalf("resume after interrupt: %v\nlogs:\n%s", err, logs.String())
		}
		if len(executed) != len(pool.Programs) {
			t.Fatalf("interrupt and resume executed %d programs, want %d (%v)\nlogs:\n%s", len(executed), len(pool.Programs), executed, logs.String())
		}
		seen := map[string]int{}
		for _, hash := range executed {
			seen[hash]++
		}
		for _, program := range pool.Programs {
			if seen[program.ProgramSHA256] != 1 {
				t.Fatalf("program %s executed %d times, want 1", program.ProgramSHA256, seen[program.ProgramSHA256])
			}
		}
		parts, err = os.ReadDir(filepath.Join(interruptedDir, "02b-execute-cadquery", "parts"))
		if err != nil {
			t.Fatalf("read resumed 02b parts: %v", err)
		}
		if len(parts) != len(pool.Programs) {
			t.Fatalf("resumed 02b committed %d parts, want %d", len(parts), len(pool.Programs))
		}
		marker, err := shared.ReadPipelineStageMarker(interruptedDir, iocontracts.Stem02bExecuteCadQuery)
		if err != nil || marker == nil {
			t.Fatalf("resumed 02b marker = %#v, %v", marker, err)
		}
		if marker.PartCount != len(pool.Programs) || marker.RowCount != int64(len(pool.Programs)) {
			t.Fatalf("resumed 02b marker has %d parts and %d rows", marker.PartCount, marker.RowCount)
		}
		releasePath := filepath.Join(interruptedDir, "release", "current", "release.parquet")
		resumedRelease := fileHash(t, releasePath)
		logs.Reset()
		if err := Run(context.Background(), resumedOptions, &logs); err != nil {
			t.Fatalf("third run: %v", err)
		}
		if got := fileHash(t, releasePath); got != resumedRelease {
			t.Fatalf("a no-op run changed release.parquet")
		}
	})

}

// assertExecuteCadqueryTimings checks the run-level timing report: one row per
// selected program, sorted by program hash, with the pass's cache status.
func assertExecuteCadqueryTimings(t *testing.T, runDir string, expected int, cacheStatus string) {
	t.Helper()
	rows, err := shared.ReadParquet[iocontracts.RuntimeTimingRow](filepath.Join(runDir, "02b-execute-cadquery", "timings.parquet"))
	if err != nil {
		t.Fatalf("read 02b timings: %v", err)
	}
	if len(rows) != expected {
		t.Fatalf("02b timings has %d rows, want %d", len(rows), expected)
	}
	for index, row := range rows {
		if index > 0 && rows[index-1].ProgramSHA256 >= row.ProgramSHA256 {
			t.Fatalf("02b timings are not sorted by program hash at row %d", index)
		}
		if row.Status != "success" || row.CacheStatus != cacheStatus {
			t.Fatalf("timing row %s = %s/%s, want success/%s", row.ProgramSHA256, row.Status, row.CacheStatus, cacheStatus)
		}
		if row.TimeoutSeconds != 60 || row.MemoryLimitBytes != 2<<30 || row.EnvironmentID == "" {
			t.Fatalf("timing row %s has limits %d/%d in %q", row.ProgramSHA256, row.TimeoutSeconds, row.MemoryLimitBytes, row.EnvironmentID)
		}
		if cacheStatus == "cache_hit" {
			if row.WorkerReadyMS != nil || row.ExecutionWallMS != nil || row.CPUMs != nil || row.PeakRSSBytes != nil || row.ImportMS != nil {
				t.Fatalf("cache-hit timing row %s carries timings", row.ProgramSHA256)
			}
			continue
		}
		if row.WorkerReadyMS == nil || row.ExecutionWallMS == nil || row.PeakRSSBytes == nil || *row.PeakRSSBytes <= 0 {
			t.Fatalf("executed timing row %s is incomplete: %+v", row.ProgramSHA256, row)
		}
	}
}
