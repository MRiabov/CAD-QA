package construct_task_definitions

import (
	"errors"
	"sort"
	"strings"
	"sync"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

const (
	// QuestionMemoFileName is the shared question memo. It is a cache, not a
	// release artifact.
	QuestionMemoFileName = "question-memo.parquet"
	questionMemoSchema   = "cadqa-03b-question-memo-v3"
)

type memoStatus string

const (
	memoDefinition memoStatus = "definition"
	memoRejected   memoStatus = "rejected"
	memoProvenNone memoStatus = "proven_none"
	memoUnknown    memoStatus = "unknown"
)

// questionKey names one constructor question. Quota and request budgets are
// excluded, so a changed sample count reuses the answer.
type questionKey struct {
	programSHA256       string
	graphIdentitySHA256 string
	constructorVersion  string
	limits              shared.ConstructionLimits
	constructionSeed    int64
	category            string
	meaning             string
	format              string
	steps               int
	witness             int
	// preferredOperations is the joined operation order that produced the
	// answer. A different order asks a different question, because the cover
	// search keeps the first chain it finds.
	preferredOperations string
}

// questionKeyFor builds the key of one witness question. The request's quota
// and budgets are deliberately absent: they change how many tasks are wanted,
// not whether a chain exists.
func questionKeyFor(program ProgramGraph, graphIdentity string, limits shared.ConstructionLimits, seed int64, request constructionRequest, witness int) questionKey {
	return questionKey{
		programSHA256:       program.ProgramSHA256,
		graphIdentitySHA256: graphIdentity,
		constructorVersion:  ConstructorVersion,
		limits:              limits,
		constructionSeed:    seed,
		category:            string(request.category),
		meaning:             string(request.meaning),
		format:              string(request.format),
		steps:               request.steps,
		witness:             witness,
		preferredOperations: joinOperations(request.preferredOperations),
	}
}

// joinOperations is the stable text of one operation order.
func joinOperations(values []iocontracts.ClueOperation) string {
	if len(values) == 0 {
		return ""
	}
	names := make([]string, 0, len(values))
	for _, value := range values {
		names = append(names, string(value))
	}
	return strings.Join(names, ",")
}

// optionalText stores a non-empty text as an optional Parquet value.
func optionalText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

type memoEntry struct {
	status          memoStatus
	rejectionReason string
	rejectionDetail string
	// searchCap is the expansion cap that stopped an `unknown` answer. A later
	// question with a larger cap retries it; the same or a smaller cap reuses
	// the miss.
	searchCap  int
	definition *iocontracts.TaskDefinition
}

// questionMemo is the in-memory memo plus its Parquet backing file. A nil
// pointer is a disabled memo.
type questionMemo struct {
	mu      sync.Mutex
	path    string
	entries map[questionKey]memoEntry
	dirty   bool
}

type questionMemoRow struct {
	ProgramSHA256       string                      `parquet:"program_sha256"`
	GraphIdentitySHA256 string                      `parquet:"graph_identity_sha256"`
	ConstructorVersion  string                      `parquet:"constructor_version"`
	LimitCandidates     int                         `parquet:"limit_candidates"`
	LimitFacts          int                         `parquet:"limit_facts"`
	LimitExpansions     int                         `parquet:"limit_expansions"`
	LimitRechecks       int                         `parquet:"limit_rechecks"`
	ConstructionSeed    int64                       `parquet:"construction_seed"`
	Category            string                      `parquet:"target_category"`
	Meaning             string                      `parquet:"answer_meaning"`
	Format              string                      `parquet:"answer_format"`
	Steps               int16                       `parquet:"task_reasoning_step_count"`
	Witness             int                         `parquet:"witness"`
	PreferredOperations *string                     `parquet:"preferred_operations,optional"`
	Status              string                      `parquet:"status"`
	SearchCap           int                         `parquet:"search_cap,optional"`
	RejectionReason     string                      `parquet:"rejection_reason,optional"`
	RejectionDetail     string                      `parquet:"rejection_detail,optional"`
	Definition          *iocontracts.TaskDefinition `parquet:"definition,optional"`
}

// loadQuestionMemo reads the memo once. A missing file is an empty memo.
func loadQuestionMemo(path string) (*questionMemo, error) {
	memo := &questionMemo{path: path, entries: map[questionKey]memoEntry{}}
	if path == "" {
		return memo, nil
	}
	rows, err := shared.ReadParquetIfExists[questionMemoRow](path)
	if err != nil {
		// A cache miss is not a failure: start empty and overwrite on flush.
		return memo, nil
	}
	for _, row := range rows {
		key := questionKey{
			programSHA256:       row.ProgramSHA256,
			graphIdentitySHA256: row.GraphIdentitySHA256,
			constructorVersion:  row.ConstructorVersion,
			limits: shared.ConstructionLimits{
				Candidates: row.LimitCandidates,
				Facts:      row.LimitFacts,
				Expansions: row.LimitExpansions,
				Rechecks:   row.LimitRechecks,
			},
			constructionSeed:    row.ConstructionSeed,
			category:            row.Category,
			meaning:             row.Meaning,
			format:              row.Format,
			steps:               int(row.Steps),
			witness:             row.Witness,
			preferredOperations: derefText(row.PreferredOperations),
		}
		memo.entries[key] = memoEntry{
			status:          memoStatus(row.Status),
			searchCap:       row.SearchCap,
			rejectionReason: row.RejectionReason,
			rejectionDetail: row.RejectionDetail,
			definition:      row.Definition,
		}
	}
	return memo, nil
}

// memoEntryFor classifies one construction result. A search stopped by the
// expansion cap is `unknown`; only a search that exhausted the candidate space
// is `proven_none`. A recheck-budget stop and an internal error are not cached.
func memoEntryFor(definition iocontracts.TaskDefinition, rejected *rejection, err error, searchCap int) memoEntry {
	switch {
	case errors.Is(err, errSearchBudget):
		return memoEntry{status: memoUnknown, searchCap: searchCap}
	case err != nil:
		return memoEntry{}
	case rejected != nil && rejected.provenNone:
		return memoEntry{status: memoProvenNone, rejectionDetail: rejected.detail}
	case rejected != nil:
		return memoEntry{status: memoRejected, rejectionReason: rejected.reason, rejectionDetail: rejected.detail}
	case definition.TaskID != "":
		copied := definition
		return memoEntry{status: memoDefinition, definition: &copied}
	default:
		return memoEntry{}
	}
}

func (m *questionMemo) lookup(key questionKey) (memoEntry, bool) {
	if m == nil {
		return memoEntry{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.entries[key]
	return entry, ok
}

// lookupReusable returns a memo answer that still holds under the current
// expansion cap. An `unknown` answer is retried only when the cap is larger.
func (m *questionMemo) lookupReusable(key questionKey, searchCap int) (memoEntry, bool) {
	entry, ok := m.lookup(key)
	if !ok {
		return memoEntry{}, false
	}
	if entry.status == memoUnknown && searchCap > entry.searchCap {
		return memoEntry{}, false
	}
	return entry, true
}

func (m *questionMemo) store(key questionKey, entry memoEntry) {
	if m == nil || entry.status == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[key] = entry
	m.dirty = true
}

// flush writes the memo atomically. A cache write failure is not a
// construction failure, so the caller may log and continue.
func (m *questionMemo) flush() error {
	if m == nil || m.path == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.dirty {
		return nil
	}
	keys := make([]questionKey, 0, len(m.entries))
	for key := range m.entries {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(left, right int) bool {
		return questionKeyLess(keys[left], keys[right])
	})
	rows := make([]questionMemoRow, 0, len(keys))
	for _, key := range keys {
		entry := m.entries[key]
		rows = append(rows, questionMemoRow{
			ProgramSHA256:       key.programSHA256,
			GraphIdentitySHA256: key.graphIdentitySHA256,
			ConstructorVersion:  key.constructorVersion,
			LimitCandidates:     key.limits.Candidates,
			LimitFacts:          key.limits.Facts,
			LimitExpansions:     key.limits.Expansions,
			LimitRechecks:       key.limits.Rechecks,
			ConstructionSeed:    key.constructionSeed,
			Category:            key.category,
			Meaning:             key.meaning,
			Format:              key.format,
			Steps:               int16(key.steps),
			Witness:             key.witness,
			PreferredOperations: optionalText(key.preferredOperations),
			Status:              string(entry.status),
			SearchCap:           entry.searchCap,
			RejectionReason:     entry.rejectionReason,
			RejectionDetail:     entry.rejectionDetail,
			Definition:          entry.definition,
		})
	}
	if err := shared.WriteParquetPart(m.path, rows, shared.PartMetadata{
		PipelineStage: iocontracts.Stem03bConstructTaskDefinitions,
		SchemaVersion: questionMemoSchema,
		Complete:      true,
	}); err != nil {
		return err
	}
	m.dirty = false
	return nil
}

func questionKeyLess(left, right questionKey) bool {
	if left.programSHA256 != right.programSHA256 {
		return left.programSHA256 < right.programSHA256
	}
	if left.graphIdentitySHA256 != right.graphIdentitySHA256 {
		return left.graphIdentitySHA256 < right.graphIdentitySHA256
	}
	if left.constructorVersion != right.constructorVersion {
		return left.constructorVersion < right.constructorVersion
	}
	if left.limits.Candidates != right.limits.Candidates {
		return left.limits.Candidates < right.limits.Candidates
	}
	if left.limits.Facts != right.limits.Facts {
		return left.limits.Facts < right.limits.Facts
	}
	if left.limits.Expansions != right.limits.Expansions {
		return left.limits.Expansions < right.limits.Expansions
	}
	if left.limits.Rechecks != right.limits.Rechecks {
		return left.limits.Rechecks < right.limits.Rechecks
	}
	if left.constructionSeed != right.constructionSeed {
		return left.constructionSeed < right.constructionSeed
	}
	if left.category != right.category {
		return left.category < right.category
	}
	if left.meaning != right.meaning {
		return left.meaning < right.meaning
	}
	if left.format != right.format {
		return left.format < right.format
	}
	if left.steps != right.steps {
		return left.steps < right.steps
	}
	return left.witness < right.witness
}
