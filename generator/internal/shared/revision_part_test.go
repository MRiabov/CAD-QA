package shared_test

import (
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func TestParsePartRevision(t *testing.T) {
	tests := []struct {
		name   string
		want   shared.PartRevision
		wantOK bool
	}{
		{"shard-03-00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff.parquet", shared.PartRevision{Shard: 3}, true},
		{"shard-03-02-00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff.parquet", shared.PartRevision{Shard: 3, Sequence: 2}, true},
		{"shard-14-00-00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff", shared.PartRevision{Shard: 14, Sequence: 0}, true},
		{"00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff", shared.PartRevision{}, false},
		{"nodes.parquet", shared.PartRevision{}, false},
		{"shard-1-00-00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff.parquet", shared.PartRevision{}, false},
	}
	for _, test := range tests {
		got, ok := shared.ParsePartRevision(test.name)
		if ok != test.wantOK || got != test.want {
			t.Errorf("ParsePartRevision(%q) = %+v, %v; want %+v, %v", test.name, got, ok, test.want, test.wantOK)
		}
	}
}

func TestRevisionSequence(t *testing.T) {
	identity := iocontracts.Sha256("aa11bb22cc33dd44ee55ff66aa11bb22cc33dd44ee55ff66aa11bb22cc33dd44")
	other := iocontracts.Sha256("bb22cc33dd44ee55ff66aa11bb22cc33dd44ee55ff66aa11bb22cc33dd44ee55")
	dir := "/run/03b/parts"
	part := func(shard, sequence int, hash iocontracts.Sha256) string {
		return filepath.Join(dir, "shard-0"+string(rune('0'+shard))+"-0"+string(rune('0'+sequence))+"-"+string(hash)+".parquet")
	}

	if got := shared.RevisionSequence(nil, identity); got != 0 {
		t.Fatalf("empty parts sequence = %d, want 0", got)
	}
	priorOnly := []string{part(1, 0, other)}
	if got := shared.RevisionSequence(priorOnly, identity); got != 1 {
		t.Fatalf("new revision sequence = %d, want 1", got)
	}
	resume := []string{part(1, 0, other), part(1, 1, identity), part(2, 1, identity)}
	if got := shared.RevisionSequence(resume, identity); got != 1 {
		t.Fatalf("resumed revision sequence = %d, want 1", got)
	}
	prior := []string{part(1, 0, other), part(1, 1, other)}
	if got := shared.RevisionSequence(prior, identity); got != 2 {
		t.Fatalf("next revision sequence = %d, want 2", got)
	}
}

func TestSortPartsByRevision(t *testing.T) {
	hash := "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	parts := []string{
		"parts/shard-02-01-" + hash + ".parquet",
		"parts/shard-01-00-" + hash + ".parquet",
		"parts/shard-01-01-" + hash + ".parquet",
	}
	shared.SortPartsByRevision(parts)
	want := []string{
		"parts/shard-01-00-" + hash + ".parquet",
		"parts/shard-01-01-" + hash + ".parquet",
		"parts/shard-02-01-" + hash + ".parquet",
	}
	for index := range want {
		if parts[index] != want[index] {
			t.Fatalf("sorted parts[%d] = %s, want %s", index, parts[index], want[index])
		}
	}
}

func TestUnitSetIdentityIsOrderIndependent(t *testing.T) {
	units := []shared.UnitIdentity{
		{Key: "cadqatask:b", Identity: "2"},
		{Key: "cadqatask:a", Identity: "1"},
	}
	reversed := []shared.UnitIdentity{units[1], units[0]}
	first, err := shared.UnitSetIdentity(units)
	if err != nil {
		t.Fatalf("hash units: %v", err)
	}
	second, err := shared.UnitSetIdentity(reversed)
	if err != nil {
		t.Fatalf("hash reversed units: %v", err)
	}
	if first != second {
		t.Fatalf("unit set identity depends on input order")
	}
	changed, err := shared.UnitSetIdentity([]shared.UnitIdentity{
		{Key: "cadqatask:a", Identity: "9"},
		{Key: "cadqatask:b", Identity: "2"},
	})
	if err != nil {
		t.Fatalf("hash changed units: %v", err)
	}
	if first == changed {
		t.Fatalf("unit set identity did not change with a row identity")
	}
}
