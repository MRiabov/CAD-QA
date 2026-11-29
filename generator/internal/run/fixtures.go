package run

import (
	"errors"
	"fmt"
	"os"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Committed fixture set paths, relative to the repository root the CLI assumes
// for its other policy defaults.
const (
	// DefaultCoverageFixturesPath is the committed coverage fixture set the
	// support table is derived over. A run may name another file.
	DefaultCoverageFixturesPath = "docs/dataset/implementation/pipeline/testing/fixtures/coverage-fixtures.json"
	coverageFixturesPath        = DefaultCoverageFixturesPath
	rejectionFixturesPath       = "docs/dataset/implementation/pipeline/testing/fixtures/rejection-fixtures.json"
)

// FixtureCapability is why a coverage fixture was chosen from the pinned pool.
// The list is closed by pipeline/testing/fixtures/README.md.
type FixtureCapability string

const (
	FixtureSeveralSolidStates FixtureCapability = "several_solid_states"
	FixturePairRelation       FixtureCapability = "pair_relation"
	FixtureCadQueryProfile    FixtureCapability = "cadquery_profile"
	FixtureCadQueryWorkplane  FixtureCapability = "cadquery_workplane"
	FixtureFeatureAddedRegion FixtureCapability = "feature_added_region"
)

// coverageFixtureDocument is the committed coverage fixture set: the programs
// the support table's "supported" is an observation over.
type coverageFixtureDocument struct {
	FixtureSetVersion  int               `json:"fixture_set_version"`
	CacheRevision      string            `json:"cache_revision"`
	CacheSchemaVersion string            `json:"cache_schema_version"`
	PoolRowCount       int64             `json:"pool_row_count"`
	Programs           []coverageFixture `json:"programs"`
}

// coverageFixture is one pool program and the capabilities it was chosen for.
type coverageFixture struct {
	FixtureID                   string   `json:"fixture_id"`
	Capabilities                []string `json:"capabilities"`
	CADEvolveID                 string   `json:"source_id"`
	NormalizedArchiveMemberPath string   `json:"normalized_archive_member_path"`
	UpstreamSubtree             string   `json:"source_subtree"`
	UpstreamCollection          string   `json:"source_collection"`
	PathFamily                  string   `json:"path_family"`
	FeatureTags                 []string `json:"source_feature_tags"`
	GeneratorID                 string   `json:"generator_id"`
	NormalizedSourceCodeHash    string   `json:"normalized_source_code_hash"`
	NormalizedCode              string   `json:"normalized_code"`
	NormalizedText              string   `json:"normalized_text"`
	ProgramSHA256               string   `json:"program_sha256"`
}

// rejectionFixtureDocument is the committed rejection fixture set: programs a
// pipeline stage must reject, each with the failure it must produce.
type rejectionFixtureDocument struct {
	FixtureSetVersion int                `json:"fixture_set_version"`
	Programs          []rejectionFixture `json:"programs"`
}

// rejectionFixture is one deliberately degenerate program and its failure.
type rejectionFixture struct {
	FixtureID           string                         `json:"fixture_id"`
	RejectsAt           iocontracts.PipelineStageStem  `json:"rejects_at"`
	ExpectedReasonCode  string                         `json:"expected_reason_code"`
	ExpectedDisposition iocontracts.FailureDisposition `json:"expected_disposition"`
	ProgramText         string                         `json:"program_text"`
	ProgramSHA256       string                         `json:"program_sha256"`
}

// loadCoverageFixtures reads the committed coverage fixture set. A missing file
// is not an error: a checkout without the set has no support-table input, and
// the run records a zero count.
func loadCoverageFixtures() (coverageFixtureDocument, error) {
	return loadCoverageFixturesFrom(coverageFixturesPath)
}

func loadCoverageFixturesFrom(path string) (coverageFixtureDocument, error) {
	var document coverageFixtureDocument
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return document, nil
		}
		return document, err
	}
	if err := shared.UnmarshalJSONStrict(data, &document); err != nil {
		return document, fmt.Errorf("decode coverage fixtures %s: %w", path, err)
	}
	return document, nil
}

// loadRejectionFixtures reads the committed rejection fixture set.
func loadRejectionFixtures() (rejectionFixtureDocument, error) {
	return loadRejectionFixturesFrom(rejectionFixturesPath)
}

func loadRejectionFixturesFrom(path string) (rejectionFixtureDocument, error) {
	var document rejectionFixtureDocument
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return document, nil
		}
		return document, err
	}
	if err := shared.UnmarshalJSONStrict(data, &document); err != nil {
		return document, fmt.Errorf("decode rejection fixtures %s: %w", path, err)
	}
	return document, nil
}

// supportFixtureRef is one coverage fixture's stable ID, upstream `source_id`,
// and program hash. 01b pins the `source_id` into the active pool, and 03a finds
// the graph in the run's 02c output by the hash.
type supportFixtureRef struct {
	FixtureID     string
	CADEvolveID   string
	ProgramSHA256 string
}

// loadSupportFixtureRefs reads the committed coverage fixture set's IDs and
// hashes in file order.
func loadSupportFixtureRefs() ([]supportFixtureRef, error) {
	return loadSupportFixtureRefsFrom(coverageFixturesPath)
}

func loadSupportFixtureRefsFrom(path string) ([]supportFixtureRef, error) {
	document, err := loadCoverageFixturesFrom(path)
	if err != nil {
		return nil, err
	}
	refs := make([]supportFixtureRef, 0, len(document.Programs))
	for _, program := range document.Programs {
		refs = append(refs, supportFixtureRef{
			FixtureID:     program.FixtureID,
			CADEvolveID:   program.CADEvolveID,
			ProgramSHA256: program.ProgramSHA256,
		})
	}
	return refs, nil
}

// loadSupportFixtures hashes the sorted program_sha256 values of the committed
// coverage fixture set, which is what the support table is derived from.
func loadSupportFixtures() (iocontracts.SupportFixtures, error) {
	return loadSupportFixturesFrom(coverageFixturesPath)
}

func loadSupportFixturesFrom(path string) (iocontracts.SupportFixtures, error) {
	document, err := loadCoverageFixturesFrom(path)
	if err != nil {
		return iocontracts.SupportFixtures{}, err
	}
	hashes := make([]string, 0, len(document.Programs))
	for _, program := range document.Programs {
		hashes = append(hashes, program.ProgramSHA256)
	}
	return supportFixturesFromHashes(hashes)
}

// supportFixturesFromHashes is the manifest entry for one fixture hash set.
func supportFixturesFromHashes(hashes []string) (iocontracts.SupportFixtures, error) {
	sortStrings(hashes)
	hash, err := shared.SHA256Canonical(hashes)
	if err != nil {
		return iocontracts.SupportFixtures{}, err
	}
	return iocontracts.SupportFixtures{FixtureSetSHA256: hash, Count: len(hashes)}, nil
}
