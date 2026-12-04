package run

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// finishMemo sums the question-memo counters across every pass of one
// pipeline stage in a JSON log stream. A deficit replan can finish that
// pipeline stage several times, and the last pass may have no work left, so a
// single finish line is not the whole run.
func finishMemo(t *testing.T, logs, pipelineStage string) (hits, searches int) {
	t.Helper()
	for _, line := range strings.Split(logs, "\n") {
		var event struct {
			Message       string `json:"msg"`
			PipelineStage string `json:"pipeline_stage"`
			MemoHits      int    `json:"memo_hits"`
			MemoSearches  int    `json:"memo_searches"`
		}
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			continue
		}
		if event.Message != "pipeline stage finish" || event.PipelineStage != pipelineStage {
			continue
		}
		hits += event.MemoHits
		searches += event.MemoSearches
	}
	return hits, searches
}

// TestPipelineEndToEndQuestionMemoReusesASecondRun implements the config-switch
// claim: a second run directory over the same graphs and seed reads the 03b
// question memo from the shared cache, so its constructor searches are already
// answered and every definition it constructs is the first run's exact
// definition. A shorter first-cover harvest is not part of the question answer,
// so the reused run may carry fewer definitions.
func TestPipelineEndToEndQuestionMemoReusesASecondRun(t *testing.T) {
	t.Parallel()
	setup := newEndToEndSetup(t)
	options := setup.options
	options.To = string(iocontracts.Stem03bConstructTaskDefinitions)
	// The exact mode keeps the 03b dev cache out of the way, so the memo is the
	// only reuse path the second run can take.
	options.CacheMode = CacheModeExact

	var logs bytes.Buffer
	if err := Run(context.Background(), options, &logs); err != nil {
		t.Fatalf("first run: %v\nlogs:\n%s", err, logs.String())
	}
	firstDir := filepath.Join(options.RunsRoot, "run0001")
	first := readDefinitions(t, firstDir)
	if len(first) == 0 {
		t.Fatalf("the first run constructed no task definitions")
	}
	memoPath := filepath.Join(options.RunsRoot, "cache", string(iocontracts.Stem03bConstructTaskDefinitions), "memo", "question-memo.parquet")
	memoInfo, err := os.Stat(memoPath)
	if err != nil {
		t.Fatalf("stat first-run memo: %v", err)
	}
	if memoInfo.Size() == 0 {
		t.Fatalf("the first run wrote an empty memo")
	}
	firstHits, firstSearches := finishMemo(t, logs.String(), string(iocontracts.Stem03bConstructTaskDefinitions))
	if firstSearches == 0 && firstHits == 0 {
		t.Fatalf("the first run neither searched nor hit the empty memo")
	}

	options.NewRun = true
	logs.Reset()
	if err := Run(context.Background(), options, &logs); err != nil {
		t.Fatalf("second run: %v\nlogs:\n%s", err, logs.String())
	}
	secondDir := filepath.Join(options.RunsRoot, "run0002")
	second := readDefinitions(t, secondDir)
	if len(second) == 0 {
		t.Fatalf("the second run constructed no task definitions")
	}
	// A memo hit answers the question's target-step definition. A shorter
	// first-cover harvest is an opportunistic by-product of the search, so the
	// reused run may carry fewer definitions. Every definition it does carry
	// must be the first run's exact definition.
	for taskID, definition := range second {
		firstDefinition, ok := first[taskID]
		if !ok {
			t.Fatalf("the second run constructed task %s that the first run did not", taskID)
		}
		if firstDefinition.DefinitionSHA256 != definition.DefinitionSHA256 {
			t.Fatalf("task %s changed its definition hash across the memo reuse", taskID)
		}
	}
	secondHits, secondSearches := finishMemo(t, logs.String(), string(iocontracts.Stem03bConstructTaskDefinitions))
	if secondHits == 0 {
		t.Fatalf("the second run used no memo entry; first run hits=%d searches=%d", firstHits, firstSearches)
	}
	if secondSearches != 0 {
		t.Fatalf("the second run searched %d questions, want none; memo hits %d", secondSearches, secondHits)
	}
}
