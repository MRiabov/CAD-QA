package select_program_pool

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func testPolicy(seed int64, activeCount int) iocontracts.SelectionPolicy {
	return testPolicyWithCollections(seed, activeCount, []iocontracts.UpstreamCollection{iocontracts.CollectionABCC})
}

func testPolicyWithCollections(seed int64, activeCount int, collections []iocontracts.UpstreamCollection) iocontracts.SelectionPolicy {
	return iocontracts.SelectionPolicy{
		Version: 1,
		Scope: iocontracts.SelectionScope{
			Tiers:       []iocontracts.Tier{iocontracts.TierC},
			Collections: collections,
		},
		Seed:         seed,
		ActiveCount:  activeCount,
		ReserveCount: iocontracts.CountRange{Min: 0, Max: 0},
		FamilyCap:    100,
	}
}

func testMetadata(cadevolveID, hash string) iocontracts.ProgramMetadata {
	return testMetadataIn(iocontracts.CollectionABCC, cadevolveID, hash)
}

func testMetadataIn(collection iocontracts.UpstreamCollection, cadevolveID, hash string) iocontracts.ProgramMetadata {
	return iocontracts.ProgramMetadata{
		CADEvolveID:              cadevolveID,
		UpstreamSubtree:          "CADEvolve-C",
		UpstreamCollection:       collection,
		PathFamily:               "abc/" + cadevolveID + ".py",
		NormalizedSourceCodeHash: hash,
	}
}

// runSelectionPart writes the part and returns its bytes.
func runSelectionPart(t *testing.T, rows []iocontracts.ProgramMetadata, policy iocontracts.SelectionPolicy) []byte {
	t.Helper()
	output := filepath.Join(t.TempDir(), "program-selection-initial.parquet")
	if _, err := Run(context.Background(), Input{
		MetadataRows:           rows,
		Policy:                 policy,
		OutputPath:             output,
		ArtifactIdentitySHA256: iocontracts.Sha256("test"),
		GeneratorVersion:       "test",
	}); err != nil {
		t.Fatalf("run selection: %v", err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("read selection part: %v", err)
	}
	return data
}

func runSelection(t *testing.T, rows []iocontracts.ProgramMetadata, policy iocontracts.SelectionPolicy) iocontracts.ProgramSelection {
	t.Helper()
	output := filepath.Join(t.TempDir(), "program-selection-initial.parquet")
	if _, err := Run(context.Background(), Input{
		MetadataRows:           rows,
		Policy:                 policy,
		OutputPath:             output,
		ArtifactIdentitySHA256: iocontracts.Sha256("test"),
		GeneratorVersion:       "test",
	}); err != nil {
		t.Fatalf("run selection: %v", err)
	}
	parts, err := shared.ReadParquet[iocontracts.ProgramSelection](output)
	if err != nil {
		t.Fatalf("read selection: %v", err)
	}
	return parts[0]
}

// duplicateFixture returns three rows that share one normalized hash plus one
// row with its own hash, chosen so the earliest row in selection order is not
// the smallest CADEvolveID and the solo row sorts after all three.
func duplicateFixture(t *testing.T, seed int64) (duplicates []iocontracts.ProgramMetadata, solo iocontracts.ProgramMetadata) {
	t.Helper()
	duplicates = make([]iocontracts.ProgramMetadata, 0, 3)
	for group := 0; group < 5000; group++ {
		base := fmt.Sprintf("prog-dup-%04d", group)
		candidate := []iocontracts.ProgramMetadata{
			testMetadata(base+"-a", "shared-hash"),
			testMetadata(base+"-b", "shared-hash"),
			testMetadata(base+"-c", "shared-hash"),
		}
		earliest := candidate[0]
		for _, row := range candidate[1:] {
			if strings.Compare(selectionOrder(seed, row.CADEvolveID), selectionOrder(seed, earliest.CADEvolveID)) < 0 {
				earliest = row
			}
		}
		if earliest.CADEvolveID == candidate[0].CADEvolveID {
			continue
		}
		for index := 0; index < 500; index++ {
			candidateSolo := testMetadata(fmt.Sprintf("prog-solo-%04d", index), "solo-hash")
			soloOrder := selectionOrder(seed, candidateSolo.CADEvolveID)
			afterAll := true
			for _, row := range candidate {
				if strings.Compare(selectionOrder(seed, row.CADEvolveID), soloOrder) >= 0 {
					afterAll = false
					break
				}
			}
			if afterAll {
				return candidate, candidateSolo
			}
		}
	}
	t.Fatal("no fixture found")
	return nil, iocontracts.ProgramMetadata{}
}

func TestDuplicateHashKeepsSmallestIDInItsOrderSlot(t *testing.T) {
	const seed int64 = 20261128
	duplicates, solo := duplicateFixture(t, seed)
	rows := append(slices.Clone(duplicates), solo)
	selection := runSelection(t, rows, testPolicy(seed, 2))

	// The hash's slot is the first row of the group in selection order; the
	// smallest CADEvolveID takes that slot, not its own sort position.
	if got, want := selection.Rows[0].CADEvolveID, duplicates[0].CADEvolveID; got != want {
		t.Fatalf("first selected id is %q, want the smallest id %q", got, want)
	}
	if got, want := selection.Rows[1].CADEvolveID, solo.CADEvolveID; got != want {
		t.Fatalf("second selected id is %q, want %q", got, want)
	}
	excluded := make([]string, 0, len(selection.Exclusions))
	for _, exclusion := range selection.Exclusions {
		if exclusion.Reason != iocontracts.ExclusionDuplicateHash {
			t.Fatalf("excluded %q as %q, want %q", exclusion.CADEvolveID, exclusion.Reason, iocontracts.ExclusionDuplicateHash)
		}
		excluded = append(excluded, exclusion.CADEvolveID)
	}
	slices.Sort(excluded)
	want := []string{duplicates[1].CADEvolveID, duplicates[2].CADEvolveID}
	slices.Sort(want)
	if !slices.Equal(excluded, want) {
		t.Fatalf("excluded %v, want %v", excluded, want)
	}
}

func TestSelectionDoesNotDependOnRowOrder(t *testing.T) {
	const seed int64 = 20261128
	duplicates, solo := duplicateFixture(t, seed)
	forward := runSelection(t, append(slices.Clone(duplicates), solo), testPolicy(seed, 2))
	backwardRows := []iocontracts.ProgramMetadata{solo, duplicates[2], duplicates[1], duplicates[0]}
	backward := runSelection(t, backwardRows, testPolicy(seed, 2))

	if !slices.EqualFunc(forward.Rows, backward.Rows, func(left, right iocontracts.ProgramSelectionRow) bool {
		return left == right
	}) {
		t.Fatalf("rows depend on input order:\n%v\n%v", forward.Rows, backward.Rows)
	}
	keys := func(selection iocontracts.ProgramSelection) []string {
		out := make([]string, 0, len(selection.Exclusions))
		for _, exclusion := range selection.Exclusions {
			out = append(out, string(exclusion.CADEvolveID)+"/"+string(exclusion.Reason))
		}
		slices.Sort(out)
		return out
	}
	if !slices.Equal(keys(forward), keys(backward)) {
		t.Fatalf("exclusions depend on input order:\n%v\n%v", keys(forward), keys(backward))
	}
}

var allCollections = []iocontracts.UpstreamCollection{
	iocontracts.CollectionABCC,
	iocontracts.CollectionCADEvolveCore,
	iocontracts.CollectionShapeNetC,
}

func multiCollectionFixture() []iocontracts.ProgramMetadata {
	rows := make([]iocontracts.ProgramMetadata, 0, 2*len(allCollections))
	for _, collection := range allCollections {
		for pair := 0; pair < 2; pair++ {
			hash := fmt.Sprintf("%s-pair-%d", collection, pair)
			rows = append(rows,
				testMetadataIn(collection, fmt.Sprintf("%s-%d-a", collection, pair), hash),
				testMetadataIn(collection, fmt.Sprintf("%s-%d-b", collection, pair), hash),
			)
		}
	}
	return rows
}

// TestDuplicateExclusionsFollowPolicyCollectionOrder pins the emission order.
// The deduplication loop appends a duplicate exclusion per discarded row, so
// ranging the collection map instead of the policy list permuted those rows
// between runs and made one input produce different part bytes.
func TestDuplicateExclusionsFollowPolicyCollectionOrder(t *testing.T) {
	selection := runSelection(t, multiCollectionFixture(), testPolicyWithCollections(20261128, 6, allCollections))
	got := make([]iocontracts.UpstreamCollection, 0)
	for _, exclusion := range selection.Exclusions {
		if exclusion.Reason == iocontracts.ExclusionDuplicateHash {
			got = append(got, exclusion.UpstreamCollection)
		}
	}
	want := []iocontracts.UpstreamCollection{
		iocontracts.CollectionABCC, iocontracts.CollectionABCC,
		iocontracts.CollectionCADEvolveCore, iocontracts.CollectionCADEvolveCore,
		iocontracts.CollectionShapeNetC, iocontracts.CollectionShapeNetC,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("duplicate exclusions follow %v, want the policy collection order %v", got, want)
	}
}

func TestSelectionPartIsByteStable(t *testing.T) {
	rows := multiCollectionFixture()
	policy := testPolicyWithCollections(20261128, 6, allCollections)
	first := runSelectionPart(t, rows, policy)
	for attempt := 0; attempt < 5; attempt++ {
		if second := runSelectionPart(t, rows, policy); !bytes.Equal(first, second) {
			t.Fatalf("attempt %d: one input produced different part bytes", attempt)
		}
	}
}

func taggedMetadata(collection iocontracts.UpstreamCollection, cadevolveID, hash string, tags ...iocontracts.FeatureTag) iocontracts.ProgramMetadata {
	row := testMetadataIn(collection, cadevolveID, hash)
	row.FeatureTags = tags
	return row
}

func TestTagMinimumReservesSeatsForEveryTag(t *testing.T) {
	policy := testPolicyWithCollections(20261128, 6, []iocontracts.UpstreamCollection{iocontracts.CollectionABCC})
	policy.FeatureTagMinimum = 2
	policy.TagList = []iocontracts.FeatureTag{iocontracts.TagVoidCut, iocontracts.TagPathCurve}
	rows := []iocontracts.ProgramMetadata{
		taggedMetadata(iocontracts.CollectionABCC, "a1", "h1", iocontracts.TagVoidCut),
		taggedMetadata(iocontracts.CollectionABCC, "a2", "h2", iocontracts.TagVoidCut),
		taggedMetadata(iocontracts.CollectionABCC, "a3", "h3", iocontracts.TagVoidCut),
		taggedMetadata(iocontracts.CollectionABCC, "b1", "h4", iocontracts.TagPathCurve),
		taggedMetadata(iocontracts.CollectionABCC, "b2", "h5", iocontracts.TagPathCurve),
		taggedMetadata(iocontracts.CollectionABCC, "b3", "h6", iocontracts.TagPathCurve),
		testMetadata("c1", "h7"), testMetadata("c2", "h8"), testMetadata("c3", "h9"),
	}
	selection := runSelection(t, rows, policy)
	counts := map[iocontracts.FeatureTag]int{}
	byID := map[string]iocontracts.ProgramMetadata{}
	for _, row := range rows {
		byID[row.CADEvolveID] = row
	}
	for _, row := range selection.Rows {
		for _, tag := range byID[row.CADEvolveID].FeatureTags {
			counts[tag]++
		}
	}
	for _, tag := range policy.TagList {
		if counts[tag] < policy.FeatureTagMinimum {
			t.Fatalf("tag %s has %d active seats, want at least %d", tag, counts[tag], policy.FeatureTagMinimum)
		}
	}
}

func TestCollectionMinimumFillsBeforeProportionalSplit(t *testing.T) {
	policy := testPolicyWithCollections(20261128, 9, allCollections)
	policy.CollectionMinimum = 3
	rows := make([]iocontracts.ProgramMetadata, 0, 60)
	for _, collection := range allCollections {
		for index := 0; index < 20; index++ {
			id := fmt.Sprintf("%s-%02d", collection, index)
			rows = append(rows, testMetadataIn(collection, id, "hash-"+id))
		}
	}
	selection := runSelection(t, rows, policy)
	counts := map[iocontracts.UpstreamCollection]int{}
	for _, row := range selection.Rows {
		counts[row.UpstreamCollection]++
	}
	for _, collection := range allCollections {
		if counts[collection] < policy.CollectionMinimum {
			t.Fatalf("%s has %d active, want at least %d", collection, counts[collection], policy.CollectionMinimum)
		}
	}
	if len(selection.Rows) != policy.ActiveCount {
		t.Fatalf("active set is %d rows, want %d", len(selection.Rows), policy.ActiveCount)
	}
}

func TestProportionalSplitFollowsCollectionSize(t *testing.T) {
	policy := testPolicyWithCollections(20261128, 8, []iocontracts.UpstreamCollection{
		iocontracts.CollectionABCC, iocontracts.CollectionShapeNetC,
	})
	policy.CollectionMinimum = 1
	rows := make([]iocontracts.ProgramMetadata, 0, 40)
	for index := 0; index < 30; index++ {
		id := fmt.Sprintf("abc-%02d", index)
		rows = append(rows, testMetadataIn(iocontracts.CollectionABCC, id, "hash-"+id))
	}
	for index := 0; index < 10; index++ {
		id := fmt.Sprintf("shapenet-%02d", index)
		rows = append(rows, testMetadataIn(iocontracts.CollectionShapeNetC, id, "hash-"+id))
	}
	selection := runSelection(t, rows, policy)
	counts := map[iocontracts.UpstreamCollection]int{}
	for _, row := range selection.Rows {
		counts[row.UpstreamCollection]++
	}
	// One seat each at the minimum, then the six remaining seats split 3:1.
	if counts[iocontracts.CollectionABCC] != 6 || counts[iocontracts.CollectionShapeNetC] != 2 {
		t.Fatalf("proportional split is %d/%d, want 6/2", counts[iocontracts.CollectionABCC], counts[iocontracts.CollectionShapeNetC])
	}
}

func TestHardCapBeatsLowerPriorityTargets(t *testing.T) {
	policy := testPolicyWithCollections(20261128, 5, allCollections)
	policy.CollectionMinimum = 3
	policy.FeatureTagMinimum = 4
	policy.TagList = []iocontracts.FeatureTag{iocontracts.TagVoidCut}
	rows := make([]iocontracts.ProgramMetadata, 0, 30)
	for _, collection := range allCollections {
		for index := 0; index < 10; index++ {
			id := fmt.Sprintf("%s-%02d", collection, index)
			rows = append(rows, taggedMetadata(collection, id, "hash-"+id, iocontracts.TagVoidCut))
		}
	}
	selection := runSelection(t, rows, policy)
	if len(selection.Rows) != policy.ActiveCount {
		t.Fatalf("active set is %d rows, want the hard cap %d", len(selection.Rows), policy.ActiveCount)
	}
	if len(selection.Rows)+len(selection.Exclusions) != len(rows) {
		t.Fatalf("selection does not reconcile: %d active + %d exclusions for %d rows", len(selection.Rows), len(selection.Exclusions), len(rows))
	}
}
