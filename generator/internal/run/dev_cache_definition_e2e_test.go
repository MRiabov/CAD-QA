package run

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// pipelineStageUnits is the pair of dev cache counters a pipeline stage finish
// line reports.
type pipelineStageUnits struct {
	Reused     int `json:"units_reused"`
	Recomputed int `json:"units_recomputed"`
}

// finishUnits reads the last finish line of one pipeline stage out of a JSON log
// stream. A later pass of the same pipeline stage inside one run, from a deficit
// replan, is the one that counts.
func finishUnits(t *testing.T, logs, pipelineStage string) pipelineStageUnits {
	t.Helper()
	var units pipelineStageUnits
	found := false
	for _, line := range strings.Split(logs, "\n") {
		var event struct {
			Message       string `json:"msg"`
			PipelineStage string `json:"pipeline_stage"`
			pipelineStageUnits
		}
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			continue
		}
		if event.Message != "pipeline stage finish" || event.PipelineStage != pipelineStage {
			continue
		}
		units = event.pipelineStageUnits
		found = true
	}
	if !found {
		t.Fatalf("no %s finish line in the run log", pipelineStage)
	}
	return units
}

// TestPipelineEndToEndDevCacheReuses03bUnits implements the 03b dev cache
// contract end to end: a first dev pass constructs every program and writes its
// dev entry, and a second pass over the same pool reuses every one of them and
// reproduces the same definitions.
func TestPipelineEndToEndDevCacheReuses03bUnits(t *testing.T) {
	setup := newEndToEndSetup(t)
	programs := len(setup.pool.Programs)
	options := setup.options
	options.To = string(iocontracts.Stem03bConstructTaskDefinitions)
	options.CacheMode = CacheModeDev

	var logs bytes.Buffer
	if err := Run(context.Background(), options, &logs); err != nil {
		t.Fatalf("first run: %v\nlogs:\n%s", err, logs.String())
	}
	runDir := filepath.Join(options.RunsRoot, "run0001")
	constructed := readDefinitions(t, runDir)
	if len(constructed) == 0 {
		t.Fatalf("the first pass constructed no task definitions")
	}
	if units := finishUnits(t, logs.String(), string(iocontracts.Stem03bConstructTaskDefinitions)); units.Reused != 0 || units.Recomputed != programs {
		t.Fatalf("first pass units = %+v, want 0 reused and %d recomputed", units, programs)
	}

	// A forced rerun is a new 03b pass over the same inputs: every unit has a dev
	// entry, so the pass reuses all of them and rewrites the same rows.
	options.Force = []string{string(iocontracts.Stem03bConstructTaskDefinitions)}
	logs.Reset()
	if err := Run(context.Background(), options, &logs); err != nil {
		t.Fatalf("second run: %v\nlogs:\n%s", err, logs.String())
	}
	reused := readDefinitions(t, runDir)
	if len(reused) != len(constructed) {
		t.Fatalf("second pass wrote %d definitions, want the %d of the first pass", len(reused), len(constructed))
	}
	for taskID, definition := range constructed {
		if reused[taskID].DefinitionSHA256 != definition.DefinitionSHA256 {
			t.Fatalf("task %s changed its definition hash across a dev reuse", taskID)
		}
	}
	if units := finishUnits(t, logs.String(), string(iocontracts.Stem03bConstructTaskDefinitions)); units.Reused != programs || units.Recomputed != 0 {
		t.Fatalf("second pass units = %+v, want %d reused and 0 recomputed", units, programs)
	}
}
