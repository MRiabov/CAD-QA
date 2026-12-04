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
	splitStepCounts := map[iocontracts.Split]map[int]int{}
	for _, split := range []iocontracts.Split{iocontracts.SplitTrain, iocontracts.SplitValidation, iocontracts.SplitTest} {
		splitStepCounts[split] = map[int]int{}
	}
	distinctModels := map[string]struct{}{}
	answerSet := map[answerIdentity]struct{}{}
	for _, row := range table {
		splitCounts[row.Split]++
		if steps, ok := splitStepCounts[row.Split]; ok {
			steps[row.TaskReasoningStepCount]++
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
		SchemaVersion:                     2,
		CreatedAt:                         nowUTC(),
		ImplementationScope:               input.Manifest.ImplementationScope,
		RunMode:                           input.Manifest.RunMode,
		DevSample:                         input.Manifest.DevSample,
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
		SplitTaskReasoningStepCounts:      splitStepCounts,
		DistinctCADModelCount:             len(distinctModels),
		DistinctAnswerCount:               len(answers),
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

func datasetCard(manifest iocontracts.ReleaseManifest, table iocontracts.ReleaseTable) string {
	var builder strings.Builder
	builder.WriteString("# CAD-QA dataset release\n\n")
	builder.WriteString("## What this is\n\n")
	fmt.Fprintf(&builder, "This is release `%s`, a `%s` dataset of %d tasks built from %d distinct CAD programs in %d CADEvolve program families.\n",
		manifest.ReleaseID, manifest.ImplementationScope, manifest.TaskCount, manifest.DistinctCADModelCount, manifest.ProgramFamilyCount)
	builder.WriteString("Each task asks for one measured property of a CadQuery-built solid state.\n\n")
	builder.WriteString("## What a task is\n\n")
	builder.WriteString("The `prompt` column is the user message. It carries the conventions block (`+x` is right, `+y` is back, `+z` is up), the CadQuery program, the question, and the clue list. The dataset supplies no system prompt and no answer instruction; a harness owns those.\n\n")
	builder.WriteString("## Columns\n\n")
	builder.WriteString("`release.parquet` has one row per task. `prompt` is the only LLM-facing column. The answer columns are for training, scoring, and audit: `answer_format`, `answer_meaning`, `gold_answer`, `scoring_rule`, `choices`, `answer_evidence`, and `answer_sha256`. The file has no `release_id` column; the release identity is in this manifest. The answer-free serving view is produced by `generator eval prompt-only`.\n\n")
	builder.WriteString("## Counts and splits\n\n")
	builder.WriteString("| Split | Tasks |\n|---|---|\n")
	for _, split := range []iocontracts.Split{iocontracts.SplitTrain, iocontracts.SplitValidation, iocontracts.SplitTest} {
		fmt.Fprintf(&builder, "| %s | %d |\n", split, manifest.SplitCounts[split])
	}
	fmt.Fprintf(&builder, "| distinct CAD models | %d |\n", manifest.DistinctCADModelCount)
	fmt.Fprintf(&builder, "| distinct correct answers | %d |\n\n", manifest.DistinctAnswerCount)
	builder.WriteString("Task reasoning steps per split:\n\n")
	builder.WriteString("| Steps | Train | Validation | Test | Release |\n|---|---|---|---|---|\n")
	steps := sortedStepCounts(manifest)
	for _, step := range steps {
		fmt.Fprintf(&builder, "| %d | %d | %d | %d | %d |\n",
			step,
			manifest.SplitTaskReasoningStepCounts[iocontracts.SplitTrain][step],
			manifest.SplitTaskReasoningStepCounts[iocontracts.SplitValidation][step],
			manifest.SplitTaskReasoningStepCounts[iocontracts.SplitTest][step],
			manifest.TaskReasoningStepCounts[step],
		)
	}
	builder.WriteString("\nThe `test` split is held out: it is never trained on (R-14).\n\n")
	builder.WriteString("## Answer conventions\n\n")
	builder.WriteString("| Convention | The card states |\n|---|---|\n")
	meanings := answerMeanings(table)
	for _, meaning := range meanings {
		fmt.Fprintf(&builder, "| %s | %s |\n", answerMeaningLabel(meaning), answerConvention(meaning))
	}
	builder.WriteString("| Answer precision | Four significant figures (`DS-REQ-14`). The gold value is stored exactly and projected to this precision for display and scoring; the precision is stated once for the release. |\n")
	builder.WriteString("| Units | No per-row unit column. CadQuery is unitless; the graph declares a measurement unit for tolerance selection, and this card states the convention once: 1 CAD unit = 1 mm, areas mm², volumes mm³, angles degrees. |\n\n")
	builder.WriteString("## Provenance\n\n")
	fmt.Fprintf(&builder, "- `generator_version`: `%s`\n", manifest.GeneratorVersion)
	fmt.Fprintf(&builder, "- `upstream_dataset_version`: `%s`\n", manifest.UpstreamDatasetVersion)
	fmt.Fprintf(&builder, "- `external_dataset_manifest_sha256`: `%s`\n", manifest.ExternalDatasetManifestSHA256)
	fmt.Fprintf(&builder, "- `balance_policy_version`, `balance_policy_sha256`: `%d`, `%s`\n", manifest.BalancePolicyVersion, manifest.BalancePolicySHA256)
	fmt.Fprintf(&builder, "- `checks_policy_version`, `checks_policy_sha256`: `%d`, `%s`\n", manifest.ChecksPolicyVersion, manifest.ChecksPolicySHA256)
	fmt.Fprintf(&builder, "- `prompt_template_version`, `prompts_yaml_sha256`: `%s`, `%s`\n", manifest.PromptTemplateVersion, manifest.PromptsYAMLSHA256)
	fmt.Fprintf(&builder, "- `release_seed`: `%d`\n", manifest.ReleaseSeed)
	if manifest.SupportSchemaVersion != nil && manifest.SupportTableSHA256 != nil {
		fmt.Fprintf(&builder, "- `support_schema_version`, `support_table_sha256`: `%s`, `%s`\n", *manifest.SupportSchemaVersion, *manifest.SupportTableSHA256)
	}
	if manifest.FamilySplitRegistrySHA256 != nil {
		fmt.Fprintf(&builder, "- `family_split_registry_sha256`: `%s`\n", *manifest.FamilySplitRegistrySHA256)
	}
	fmt.Fprintf(&builder, "- `release_table_sha256`: `%s`\n", manifest.ReleaseTableSHA256)
	builder.WriteString("\n## Known misses\n\n")
	if len(manifest.KnownMisses) == 0 {
		builder.WriteString("This release has no accepted release-check misses.\n\n")
	} else {
		builder.WriteString("| Check | Scope | Value | Reason | Owner |\n|---|---|---|---|---|\n")
		for _, miss := range manifest.KnownMisses {
			fmt.Fprintf(&builder, "| %s | %s | %s | %s | %s |\n",
				miss.CheckID, miss.Scope, miss.Value, escapeCard(miss.Reason), miss.Owner)
		}
		builder.WriteString("\n")
	}
	builder.WriteString("## Regenerating this release\n\n")
	builder.WriteString("The entry point is `docs/dataset/implementation/pipeline/00-end-to-end.md`. Supply the inputs under Provenance (the external dataset, selection policy, plan and release seeds, balance policy, check policy, prompt templates, tolerance policy, scope constants, and the support-table-verified run), and rerun the pipeline through `05`. The run manifest records the component versions that make each stage reproducible.\n\n")
	builder.WriteString("## Validation\n\n")
	mode := "full"
	if manifest.SupportSchemaVersion == nil {
		mode = "skeleton"
	}
	fmt.Fprintf(&builder, "The release was validated under the `%s` validation mode. Every check row is in `manifest.json`; an enforced miss blocks the export unless `known_misses` records the owner's acceptance.\n", mode)
	return builder.String()
}

func sortedStepCounts(manifest iocontracts.ReleaseManifest) []int {
	seen := map[int]struct{}{}
	for step := range manifest.TaskReasoningStepCounts {
		seen[step] = struct{}{}
	}
	for _, steps := range manifest.SplitTaskReasoningStepCounts {
		for step := range steps {
			seen[step] = struct{}{}
		}
	}
	steps := make([]int, 0, len(seen))
	for step := range seen {
		steps = append(steps, step)
	}
	sort.Ints(steps)
	return steps
}

func answerMeanings(table iocontracts.ReleaseTable) []iocontracts.AnswerMeaning {
	seen := map[iocontracts.AnswerMeaning]struct{}{}
	for _, row := range table {
		seen[row.AnswerMeaning] = struct{}{}
	}
	meanings := make([]iocontracts.AnswerMeaning, 0, len(seen))
	for meaning := range seen {
		meanings = append(meanings, meaning)
	}
	sort.Slice(meanings, func(left, right int) bool {
		return string(meanings[left]) < string(meanings[right])
	})
	return meanings
}

func answerMeaningLabel(meaning iocontracts.AnswerMeaning) string {
	switch meaning {
	case iocontracts.AnswerIdentity:
		return "Identity"
	case iocontracts.AnswerVolume:
		return "Volume"
	case iocontracts.AnswerArea:
		return "Area"
	case iocontracts.AnswerLength:
		return "Length"
	case iocontracts.AnswerDistance:
		return "Distance"
	case iocontracts.AnswerAngle:
		return "Angle"
	case iocontracts.AnswerCount:
		return "Count"
	case iocontracts.AnswerRank:
		return "Rank"
	case iocontracts.AnswerMembership:
		return "Membership"
	case iocontracts.AnswerValidity:
		return "Validity"
	case iocontracts.AnswerPosition:
		return "Position"
	case iocontracts.AnswerExtent:
		return "Extent"
	case iocontracts.AnswerWorkplaneState:
		return "CadQuery workplane state"
	case iocontracts.AnswerMaterialChange:
		return "Material change"
	case iocontracts.AnswerTopologyChange:
		return "Topology change"
	default:
		return string(meaning)
	}
}

func answerConvention(meaning iocontracts.AnswerMeaning) string {
	switch meaning {
	case iocontracts.AnswerAngle:
		return "Two planar faces: the angle between the outward normals, 0-180 degrees. A planar face and a directed program axis: the angle between the outward normal and the axis, 0-180 degrees. Two edges: the acute angle between the lines, 0-90 degrees. A curved face has no single outward normal and is not part of an angle; a cylindrical face's axis is not an angle operand. Degrees. Parallel and perpendicular are renderings of 0 or 180 and 90, not separate values (`DS-REQ-36`)."
	case iocontracts.AnswerDistance:
		return "The shortest distance between the two entities' geometry, at their closest points, or from the point to the nearest point of the entity. Millimetres; 0 when they touch or intersect. Never the distance between centroids."
	case iocontracts.AnswerMaterialChange:
		return "Signed: added material is positive, a cut is negative."
	case iocontracts.AnswerPosition:
		return "The point the question declares: a face area centroid, an edge length centroid, a vertex point, an added or removed material center of mass, or a solid state center of mass. A centroid is the measure-weighted center; the center of the bounding box is a different point and is never this answer."
	case iocontracts.AnswerTopologyChange:
		return "The signed change in the entity category the question declares."
	case iocontracts.AnswerMembership:
		return "Inside or outside. A point within the clear-case margin of a face surface is not used, so \"on the boundary\" is never an answer."
	case iocontracts.AnswerIdentity:
		return "Which entity is the answer, returned as a multiple-choice label; the candidate is the entity ID and type for audit."
	case iocontracts.AnswerVolume:
		return "The volume of a solid state, a feature, or a region, in mm3. The volume of added or removed material is a positive magnitude; not signed. Only a material change is signed: added material is positive and removed material is negative."
	case iocontracts.AnswerArea:
		return "The area of a face or CadQuery profile, in mm2."
	case iocontracts.AnswerLength:
		return "A length, in mm."
	case iocontracts.AnswerCount:
		return "A number of entities; an exact integer."
	case iocontracts.AnswerRank:
		return "A position in an ordered set; an exact integer."
	case iocontracts.AnswerExtent:
		return "A minimum and maximum corner of an axis-aligned bounding box, in mm."
	case iocontracts.AnswerWorkplaneState:
		return "The frame of a CadQuery workplane: its origin and direction."
	case iocontracts.AnswerValidity:
		return "Whether a shape is valid: true or false."
	default:
		return ""
	}
}

func escapeCard(text string) string {
	return strings.ReplaceAll(text, "|", "\\|")
}
