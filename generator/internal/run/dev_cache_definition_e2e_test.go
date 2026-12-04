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
	t.Parallel()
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

	// A forced recompute is a cold pass over the final plan, and the first run
	// ended on a revised plan, so its request set is a new dev key: this pass
	// constructs and seeds the entries a repeat can reuse (RB10: a changed
	// request set recomputes the program's pass).
	options.Force = []string{string(iocontracts.Stem03bConstructTaskDefinitions)}
	logs.Reset()
	if err := Run(context.Background(), options, &logs); err != nil {
		t.Fatalf("forced run: %v\nlogs:\n%s", err, logs.String())
	}
	seeded := readDefinitions(t, runDir)
	if len(seeded) == 0 {
		t.Fatalf("the forced pass constructed no task definitions")
	}

	// The same cold pass again has the same request set, so every dev entry hits
	// and the pass rewrites the same rows.
	logs.Reset()
	if err := Run(context.Background(), options, &logs); err != nil {
		t.Fatalf("reuse run: %v\nlogs:\n%s", err, logs.String())
	}
	reused := readDefinitions(t, runDir)
	if len(reused) != len(seeded) {
		t.Fatalf("reuse pass wrote %d definitions, want the %d of the forced pass", len(reused), len(seeded))
	}
	for taskID, definition := range seeded {
		if reused[taskID].DefinitionSHA256 != definition.DefinitionSHA256 {
			t.Fatalf("task %s changed its definition hash across a dev reuse", taskID)
		}
	}
	if units := finishUnits(t, logs.String(), string(iocontracts.Stem03bConstructTaskDefinitions)); units.Reused != programs || units.Recomputed != 0 {
		t.Fatalf("reuse pass units = %+v, want %d reused and 0 recomputed", units, programs)
	}
}
