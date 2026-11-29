package run

import (
	"bytes"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	construct_task_definitions "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03b-construct-task-definitions"
)

func definitionCacheFixture(t *testing.T) *environment {
	t.Helper()
	environment := devCacheFixture(t)
	environment.logger = newLogger(LogLevelInfo, &bytes.Buffer{})
	environment.manifest.GeneratorVersion = "test"
	return environment
}

func definitionDevProgram() construct_task_definitions.ProgramGraph {
	return construct_task_definitions.ProgramGraph{
		ProgramID:                "cadqaprog:dev-03b",
		ProgramSHA256:            "dev-03b-program",
		CadevolveProgramFamilyID: "dev-03b-family",
		Split:                    iocontracts.SplitTrain,
	}
}

// definitionDevSample is one constructed unit: a definition with one property
// clue over a face count, and one underfilled request.
func definitionDevSample() construct_task_definitions.DevUnit {
	return construct_task_definitions.DevUnit{
		Definitions: []iocontracts.TaskDefinition{{
			TaskID:           "cadqatask:dev-03b",
			TargetCategory:   iocontracts.TargetFace,
			AnswerMeaning:    iocontracts.AnswerCount,
			AnswerFormat:     iocontracts.FormatInteger,
			DefinitionSHA256: "definition-sha",
			TaskClues: []iocontracts.TaskClue{{
				ClueID:   "clue-1",
				ClueType: iocontracts.ClueProperty,
				Check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
					Measurement: "face_count",
					Comparator:  "gte",
				}},
			}},
		}},
		Deficits: []iocontracts.DeficitEntry{{RemainingCount: 1}},
	}
}

// Test03bDevEntryRoundTripsOneUnit pins the entry layout: the rows, the
// rejection rows, and the deficits a unit produced come back as the same unit.
func Test03bDevEntryRoundTripsOneUnit(t *testing.T) {
	environment := definitionCacheFixture(t)
	program := definitionDevProgram()
	key := iocontracts.Sha256("dev-03b-key")
	unit := definitionDevSample()
	unit.Failures = []shared.FailureRecord{{FailureID: [16]byte{1}, ReasonCode: "no_cover", OccurrenceCount: 1}}

	definitionDevCache{environment: environment}.Store(program, key, unit)
	restored, ok := environment.restoreDefinitionDev(program, key)
	if !ok {
		t.Fatal("the stored unit was not found")
	}
	if len(restored.Definitions) != 1 || restored.Definitions[0].TaskID != "cadqatask:dev-03b" {
		t.Fatalf("definitions = %+v, want the stored row", restored.Definitions)
	}
	if len(restored.Failures) != 1 || restored.Failures[0].ReasonCode != "no_cover" {
		t.Fatalf("failures = %+v, want the stored row", restored.Failures)
	}
	if len(restored.Deficits) != 1 {
		t.Fatalf("deficits = %+v, want the stored entry", restored.Deficits)
	}
	provenance, ok, err := environment.readDefinitionDevProvenance(key)
	if err != nil || !ok {
		t.Fatalf("provenance: ok=%v err=%v", ok, err)
	}
	if provenance.ConstructorVersion != construct_task_definitions.ConstructorVersion {
		t.Fatalf("provenance constructor version = %q", provenance.ConstructorVersion)
	}
	if !provenance.Traits.HasDeficit {
		t.Fatal("the selection record does not report the deficit")
	}
	if len(provenance.Traits.ClueTypes) != 1 || provenance.Traits.ClueTypes[0] != string(iocontracts.ClueProperty) {
		t.Fatalf("clue types = %v", provenance.Traits.ClueTypes)
	}
	if len(provenance.Traits.Measurements) != 1 || provenance.Traits.Measurements[0] != "face_count" {
		t.Fatalf("measurements = %v", provenance.Traits.Measurements)
	}
}

// Test03bRuleSelectsTheUnitsItCharacterizes pins the declared rule: a rule that
// names the old constructor version and the trait the change affects recomputes
// a matching unit and holds one the criteria exclude.
func Test03bRuleSelectsTheUnitsItCharacterizes(t *testing.T) {
	environment := definitionCacheFixture(t)
	environment.invalidationRules = []invalidationRule{{
		SchemaVersion: 1,
		ID:            "face-count-threshold",
		PipelineStage: iocontracts.Stem03bConstructTaskDefinitions,
		Change:        invalidationChange{Atom: "constructor_version", From: "03b-m3-v3", To: construct_task_definitions.ConstructorVersion},
		When:          invalidationWhen{MeasurementsAny: []string{"face_count"}},
		Reason:        "the property threshold moved",
	}}
	provenance := definitionDevProvenance{
		ConstructorVersion: "03b-m3-v3",
		Traits:             definitionTraits{Measurements: []string{"face_count"}},
	}
	recompute, ruleID, atom := environment.devRecompute(iocontracts.Stem03bConstructTaskDefinitions, provenance, invalidationProfile{
		ProgramSHA256: "dev-03b-program",
		Definitions:   provenance.Traits,
	})
	if !recompute || ruleID != "face-count-threshold" || atom != "constructor_version" {
		t.Fatalf("decision = %v %q %q, want a recompute by the rule", recompute, ruleID, atom)
	}
	volumeOnly := definitionDevProvenance{
		ConstructorVersion: "03b-m3-v3",
		Traits:             definitionTraits{Measurements: []string{"volume"}},
	}
	recompute, _, _ = environment.devRecompute(iocontracts.Stem03bConstructTaskDefinitions, volumeOnly, invalidationProfile{
		ProgramSHA256: "dev-03b-program",
		Definitions:   volumeOnly.Traits,
	})
	if recompute {
		t.Fatal("a rule selected a unit its criteria exclude")
	}
}

// Test03bUndeclaredConstructorChangeIsLoggedAndReused pins the undeclared path:
// a constructor version move no rule names leaves the unit reusable and writes
// the atoms to the run log.
func Test03bUndeclaredConstructorChangeIsLoggedAndReused(t *testing.T) {
	logs := &bytes.Buffer{}
	environment := definitionCacheFixture(t)
	environment.logger = newLogger(LogLevelInfo, logs)
	program := definitionDevProgram()
	key := iocontracts.Sha256("dev-03b-key")
	unit := definitionDevSample()
	unit.Deficits = nil
	definitionDevCache{environment: environment}.Store(program, key, unit)

	// The entry was produced under an older constructor version, and no rule
	// declares the transition.
	provenance, ok, err := environment.readDefinitionDevProvenance(key)
	if err != nil || !ok {
		t.Fatalf("provenance: ok=%v err=%v", ok, err)
	}
	provenance.ConstructorVersion = "03b-m3-v3"
	provenance.ConstructionSeed = environment.manifest.PlanSeed - 1
	if err := environment.cache.WriteDevDocument(iocontracts.Stem03bConstructTaskDefinitions, key, "provenance.json", provenance); err != nil {
		t.Fatalf("rewrite provenance: %v", err)
	}

	restored, reused := (definitionDevCache{environment: environment}).Reuse(program, key)
	if !reused {
		t.Fatal("an undeclared change did not reuse the entry")
	}
	if len(restored.Definitions) != 1 {
		t.Fatalf("definitions = %d, want one", len(restored.Definitions))
	}
	line := logs.String()
	if !strings.Contains(line, "dev cache reuse with undeclared change") {
		t.Fatalf("log = %s, want the undeclared-change warning", line)
	}
	if !strings.Contains(line, "constructor_version") || !strings.Contains(line, "construction_seed") {
		t.Fatalf("log = %s, want both undeclared atoms named", line)
	}
	if !strings.Contains(line, string(iocontracts.Stem03bConstructTaskDefinitions)) {
		t.Fatalf("log = %s, want the pipeline stage named", line)
	}
}
