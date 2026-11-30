package validate_and_export_release

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func buildManifest(
	input Input,
	table iocontracts.ReleaseTable,
	failures []shared.FailureRecord,
	completeness []iocontracts.GraphCompletenessReport,
	releaseID string,
	tableHash iocontracts.Sha256,
	supportTable *SupportTableRef,
	evaluation CheckEvaluation,
) (iocontracts.ReleaseManifest, error) {
	external, err := readExternalManifest(input.ExternalManifestPath)
	if err != nil {
		return iocontracts.ReleaseManifest{}, err
	}
	splitCounts := map[iocontracts.Split]int{}
	familySplits := map[string]iocontracts.Split{}
	stepCounts := map[int]int{}
	warmup := 0
	distinctModels := map[string]struct{}{}
	answerSet := map[answerIdentity]struct{}{}
	for _, row := range table {
		splitCounts[row.Split]++
		if row.Subset == iocontracts.SubsetWarmup {
			warmup++
		}
		stepCounts[row.TaskReasoningStepCount]++
		distinctModels[row.ProgramID] = struct{}{}
		familySplits[row.CadevolveProgramFamilyID] = row.Split
		answerSet[answerIdentity{
			AnswerFormat:  string(row.AnswerFormat),
			AnswerMeaning: string(row.AnswerMeaning),
			Answer:        canonicalAnswerText(row.GoldAnswer),
		}] = struct{}{}
	}
	familySplitCounts := map[iocontracts.Split]int{}
	for _, split := range familySplits {
		familySplitCounts[split]++
	}
	answers := make([]answerIdentity, 0, len(answerSet))
	for answer := range answerSet {
		answers = append(answers, answer)
	}
	sort.Slice(answers, func(left, right int) bool {
		if answers[left].AnswerFormat != answers[right].AnswerFormat {
			return answers[left].AnswerFormat < answers[right].AnswerFormat
		}
		if answers[left].AnswerMeaning != answers[right].AnswerMeaning {
			return answers[left].AnswerMeaning < answers[right].AnswerMeaning
		}
		return answers[left].Answer < answers[right].Answer
	})
	encodedAnswers := make([][3]string, 0, len(answers))
	for _, answer := range answers {
		encodedAnswers = append(encodedAnswers, [3]string{answer.AnswerFormat, answer.AnswerMeaning, answer.Answer})
	}
	answerSetHash, err := shared.SHA256Canonical(encodedAnswers)
	if err != nil {
		return iocontracts.ReleaseManifest{}, err
	}
	checks := append([]iocontracts.CheckReportRow{graphCompletenessRow(completeness)}, evaluation.Checks...)
	sortCheckRows(checks)
	var supportSchemaVersion *string
	var supportTableSHA256 *string
	if supportTable != nil {
		schema := supportTable.SchemaVersion
		hash := supportTable.SHA256
		supportSchemaVersion = &schema
		supportTableSHA256 = &hash
	}
	return iocontracts.ReleaseManifest{
		ReleaseID:                         releaseID,
		SchemaVersion:                     1,
		CreatedAt:                         nowUTC(),
		ImplementationScope:               input.Manifest.ImplementationScope,
		GeneratorVersion:                  input.GeneratorVersion,
		UpstreamDatasetVersion:            external.CacheRevision,
		ExternalDatasetManifestSHA256:     string(externalManifestHash(input)),
		ReleaseTableSHA256:                string(tableHash),
		ExternalBenchmarkID:               nil,
		ExternalBenchmarkRevision:         nil,
		ExternalBenchmarkSplit:            nil,
		ExternalBenchmarkProgramSetSHA256: nil,
		TaskCount:                         len(table),
		SplitCounts:                       splitCounts,
		ProgramFamilyCount:                len(familySplits),
		ProgramFamilySplitCounts:          familySplitCounts,
		TaskReasoningStepCounts:           stepCounts,
		WarmupTaskCount:                   warmup,
		DistinctCADModelCount:             len(distinctModels),
		AnswerSetSHA256:                   string(answerSetHash),
		PromptTemplateVersion:             input.PromptTemplateVersion,
		PromptsYAMLSHA256:                 string(input.Manifest.PolicyFiles.Prompts.SHA256),
		ReleaseSeed:                       iocontracts.RenderSeed(input.Manifest.ReleaseSeed),
		BalancePolicyVersion:              input.Manifest.PolicyFiles.Balance.Version,
		BalancePolicySHA256:               string(input.Manifest.PolicyFiles.Balance.SHA256),
		ChecksPolicyVersion:               input.Manifest.PolicyFiles.Checks.Version,
		ChecksPolicySHA256:                string(input.Manifest.PolicyFiles.Checks.SHA256),
		SupportSchemaVersion:              supportSchemaVersion,
		SupportTableSHA256:                supportTableSHA256,
		Checks:                            checks,
		KnownMisses:                       evaluation.KnownMisses,
		ReviewLedgerSHA256:                nil,
		AbsenceLedgerSHA256:               nil,
		ResidualLedgerSHA256:              nil,
		FailureCount:                      len(failures),
	}, nil
}

func readExternalManifest(path string) (iocontracts.ExternalDatasetManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return iocontracts.ExternalDatasetManifest{}, fmt.Errorf("read external dataset manifest: %w", err)
	}
	var manifest iocontracts.ExternalDatasetManifest
	if err := shared.UnmarshalJSONStrict(data, &manifest); err != nil {
		return iocontracts.ExternalDatasetManifest{}, fmt.Errorf("decode external dataset manifest: %w", err)
	}
	return manifest, nil
}

func graphCompletenessRow(reports []iocontracts.GraphCompletenessReport) iocontracts.CheckReportRow {
	complete := 0
	for _, report := range reports {
		if report.Disposition == iocontracts.CompletenessComplete {
			complete++
		}
	}
	outcome := iocontracts.CheckOutcomePass
	if complete != len(reports) || len(reports) == 0 {
		outcome = iocontracts.CheckOutcomeMiss
	}
	return iocontracts.CheckReportRow{
		CheckID:      "graph_completeness",
		Arithmetic:   "count_floor",
		Scope:        "release",
		Dimension:    "program",
		Value:        "complete_graph",
		Count:        intPointer(complete),
		Denominator:  intPointer(len(reports)),
		MinimumCount: intPointer(len(reports)),
		Outcome:      outcome,
		Disposition:  "enforced",
		Detail:       "02c GraphCompletenessReport set",
	}
}

type answerIdentity struct {
	AnswerFormat  string
	AnswerMeaning string
	Answer        string
}

func intPointer(value int) *int { return &value }

func datasetCard(manifest iocontracts.ReleaseManifest) string {
	var builder strings.Builder
	builder.WriteString("# CAD-QA dataset release\n\n")
	builder.WriteString("## What this is\n\n")
	fmt.Fprintf(&builder, "This is release `%s`, a `%s` dataset of %d tasks built from %d distinct CAD programs.\n",
		manifest.ReleaseID, manifest.ImplementationScope, manifest.TaskCount, manifest.DistinctCADModelCount)
	builder.WriteString("Each task asks for one measured property of a CadQuery-built solid state.\n\n")
	builder.WriteString("## What a task is\n\n")
	builder.WriteString("The `prompt` column is the user message. It carries the program frame convention, the CadQuery program, the question, and no system prompt or answer instruction.\n\n")
	builder.WriteString("## Columns\n\n")
	builder.WriteString("`prompt` is the only LLM-facing column. The answer columns are for training, scoring, and audit. `release.parquet` has no `release_id` column; the release identity is in this manifest.\n\n")
	builder.WriteString("## Splits and counts\n\n")
	builder.WriteString("| Split | Tasks |\n|---|---|\n")
	for _, split := range []iocontracts.Split{iocontracts.SplitTrain, iocontracts.SplitValidation, iocontracts.SplitTest} {
		fmt.Fprintf(&builder, "| %s | %d |\n", split, manifest.SplitCounts[split])
	}
	fmt.Fprintf(&builder, "| warmup tasks | %d |\n", manifest.WarmupTaskCount)
	fmt.Fprintf(&builder, "| failures | %d |\n", manifest.FailureCount)
	builder.WriteString("\n## Validation\n\n")
	builder.WriteString("The release was validated under the skeleton validation mode: release-table validation, failure reconciliation, and graph completeness.\n\n")
	fmt.Fprintf(&builder, "Release table SHA-256: `%s`.\n", manifest.ReleaseTableSHA256)
	return builder.String()
}
