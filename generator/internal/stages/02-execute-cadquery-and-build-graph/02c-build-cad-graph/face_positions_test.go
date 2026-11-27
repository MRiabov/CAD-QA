package build_cad_graph

import (
	"slices"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestFacePositionsFollowTheStateBoundingBox implements the position rule of
// graph-content.md §2.1: a face carries the state's extreme planes it lies in,
// and a face that only reaches an extreme does not lie in it.
func TestFacePositionsFollowTheStateBoundingBox(t *testing.T) {
	state := iocontracts.RuntimeStateRow{
		StateID: "state:op:000001",
		BBoxMin: iocontracts.Point3D{X: 0, Y: 0, Z: 0},
		BBoxMax: iocontracts.Point3D{X: 10, Y: 20, Z: 5},
	}

	cases := []struct {
		name string
		min  iocontracts.Point3D
		max  iocontracts.Point3D
		want []iocontracts.FramePosition
	}{
		{
			name: "top face lies in the state max_z plane only",
			min:  iocontracts.Point3D{X: 0, Y: 0, Z: 5},
			max:  iocontracts.Point3D{X: 10, Y: 20, Z: 5},
			want: []iocontracts.FramePosition{iocontracts.PositionMaxZ},
		},
		{
			name: "bottom face lies in the state min_z plane only",
			min:  iocontracts.Point3D{X: 0, Y: 0, Z: 0},
			max:  iocontracts.Point3D{X: 10, Y: 20, Z: 0},
			want: []iocontracts.FramePosition{iocontracts.PositionMinZ},
		},
		{
			name: "side face carries its x plane and no z plane",
			min:  iocontracts.Point3D{X: 0, Y: 0, Z: 0},
			max:  iocontracts.Point3D{X: 0, Y: 20, Z: 5},
			want: []iocontracts.FramePosition{iocontracts.PositionMinX},
		},
		{
			name: "face reaching the top without lying in it has no position",
			min:  iocontracts.Point3D{X: 0, Y: 0, Z: 0},
			max:  iocontracts.Point3D{X: 10, Y: 20, Z: 5},
			want: []iocontracts.FramePosition{},
		},
		{
			name: "face in two state planes carries both",
			min:  iocontracts.Point3D{X: 0, Y: 0, Z: 0},
			max:  iocontracts.Point3D{X: 0, Y: 0, Z: 0},
			want: []iocontracts.FramePosition{
				iocontracts.PositionMinX,
				iocontracts.PositionMinY,
				iocontracts.PositionMinZ,
			},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			entity := iocontracts.RuntimeEntityRow{
				StateID:        state.StateID,
				EntityKey:      "entity:face",
				EntityCategory: "face",
				Fingerprint: iocontracts.CADTopologyIdentity{
					BBox: &iocontracts.BoundingBox{Min: testCase.min, Max: testCase.max},
				},
			}
			got := facePositions(entity, state)
			if !slices.Equal(got, testCase.want) {
				t.Fatalf("facePositions() = %v, want %v", got, testCase.want)
			}
		})
	}
}
