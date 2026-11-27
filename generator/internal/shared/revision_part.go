package shared

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// partNamePattern matches a shard part name with an optional revision
// sequence: shard-<nn>-<sha256> or shard-<nn>-<sequence>-<sha256>, with or
// without the .parquet suffix.
var partNamePattern = regexp.MustCompile(`^shard-([0-9]{2})(?:-([0-9]{2}))?-([0-9a-f]{64})(\.parquet)?$`)

// PartRevision is the shard and revision sequence parsed from a part name. A
// part with no sequence suffix is revision zero.
type PartRevision struct {
	Shard    int
	Sequence int
}

// PartTarget names the part a row is written to: its revision sequence and the
// pipeline stage identity in its file name.
type PartTarget struct {
	Shard    int
	Sequence int
	Identity iocontracts.Sha256
}

// ParsePartTarget parses a shard part name into its write target.
func ParsePartTarget(name string) (PartTarget, bool) {
	match := partNamePattern.FindStringSubmatch(filepath.Base(name))
	if match == nil {
		return PartTarget{}, false
	}
	shard, err := strconv.Atoi(match[1])
	if err != nil {
		return PartTarget{}, false
	}
	sequence := 0
	if match[2] != "" {
		sequence, err = strconv.Atoi(match[2])
		if err != nil {
			return PartTarget{}, false
		}
	}
	return PartTarget{Shard: shard, Sequence: sequence, Identity: iocontracts.Sha256(match[3])}, true
}

// AppendTargets is a committed append-only layout. A forced recompute reuses
// each row's part so it reproduces the committed bytes instead of moving every
// row into a new revision.
type AppendTargets struct {
	ByTask  map[string]PartTarget
	ByShard map[int]PartTarget
	Default PartTarget
	// Parts lists every committed part target, so a forced recompute also
	// reproduces a part that no recomputed row touches.
	Parts []PartTarget
}

// Target returns the part a row is written to. A nil layout falls back to the
// zero target, which a normal pass never uses.
func (t *AppendTargets) Target(taskID string, shard int) PartTarget {
	if t == nil {
		return PartTarget{}
	}
	if target, ok := t.ByTask[taskID]; ok {
		return target
	}
	if target, ok := t.ByShard[shard]; ok {
		return target
	}
	// An uncovered shard is a part the force is repairing: reuse the latest
	// committed sequence and identity, but keep the row's own shard.
	return PartTarget{Shard: shard, Sequence: t.Default.Sequence, Identity: t.Default.Identity}
}

// ParsePartRevision parses a shard part name. It reports false for a one-unit
// part, such as a 02b program directory, whose name is the program hash.
func ParsePartRevision(name string) (PartRevision, bool) {
	match := partNamePattern.FindStringSubmatch(filepath.Base(name))
	if match == nil {
		return PartRevision{}, false
	}
	shard, err := strconv.Atoi(match[1])
	if err != nil {
		return PartRevision{}, false
	}
	sequence := 0
	if match[2] != "" {
		sequence, err = strconv.Atoi(match[2])
		if err != nil {
			return PartRevision{}, false
		}
	}
	return PartRevision{Shard: shard, Sequence: sequence}, true
}

// SortPartsByRevision orders part paths by revision sequence, then shard, then
// name, so a reader that keeps the last row for a unit key resolves the union
// to the latest revision. A path that carries no revision sorts first.
func SortPartsByRevision(paths []string) {
	slices.SortFunc(paths, func(left, right string) int {
		leftRevision, leftOK := ParsePartRevision(left)
		rightRevision, rightOK := ParsePartRevision(right)
		switch {
		case leftOK && rightOK:
			if leftRevision.Sequence != rightRevision.Sequence {
				return leftRevision.Sequence - rightRevision.Sequence
			}
			if leftRevision.Shard != rightRevision.Shard {
				return leftRevision.Shard - rightRevision.Shard
			}
		case leftOK != rightOK:
			if leftOK {
				return 1
			}
			return -1
		}
		return strings.Compare(left, right)
	})
}

// RevisionSequence returns the sequence to write for an append-only pipeline
// pipeline stage. When a part already carries the current pipeline stage
// identity, that revision
// is being resumed and its sequence is reused; otherwise the next sequence
// appends a new revision after every committed part.
func RevisionSequence(parts []string, pipelineStageIdentity iocontracts.Sha256) int {
	current := -1
	highest := -1
	for _, part := range parts {
		revision, ok := ParsePartRevision(part)
		if !ok {
			continue
		}
		if revision.Sequence > highest {
			highest = revision.Sequence
		}
		if !strings.Contains(filepath.Base(part), string(pipelineStageIdentity)) {
			continue
		}
		if current < 0 || revision.Sequence < current {
			current = revision.Sequence
		}
	}
	if current >= 0 {
		return current
	}
	return highest + 1
}

// RowResume is the committed resume state of an append-only pipeline stage.
type RowResume struct {
	// Sequence is the revision part this pass writes. It reuses the sequence of
	// a part that already carries the current stage identity, and otherwise
	// appends the next sequence.
	Sequence int
	// Accepted maps a unit key to its committed content identity.
	Accepted map[string]string
	// Rejected holds unit keys with a committed failure row.
	Rejected map[string]struct{}
	// Targets is set by a forced recompute: the committed layout it reproduces.
	Targets *AppendTargets
	// FailureTarget is the part a forced recompute rebuilds failure rows into.
	FailureTarget *PartTarget
	// CommittedPartsDirectory and CommittedFailuresDirectory are the moved-aside
	// directories a forced recompute reads committed rows from.
	CommittedPartsDirectory    string
	CommittedFailuresDirectory string
}

// UnitIdentity is one row's unit key and the content identity that determines
// its row. An append-only part stores the hash of the sorted pairs.
type UnitIdentity struct {
	Key      string
	Identity string
}

// UnitSetIdentity returns the hash of the sorted (unit key, content identity)
// pairs. It is the cadqa.artifact_identity_sha256 value for an append-only part
// and must not be confused with the part name's pipeline stage identity.
func UnitSetIdentity(units []UnitIdentity) (iocontracts.Sha256, error) {
	ordered := slices.Clone(units)
	slices.SortFunc(ordered, func(left, right UnitIdentity) int {
		if left.Key != right.Key {
			return strings.Compare(left.Key, right.Key)
		}
		return strings.Compare(left.Identity, right.Identity)
	})
	hash, err := SHA256Canonical(ordered)
	if err != nil {
		return "", fmt.Errorf("hash unit identities: %w", err)
	}
	return hash, nil
}
