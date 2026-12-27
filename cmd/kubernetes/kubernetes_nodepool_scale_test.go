package kubernetes

import (
	"testing"

	"github.com/civo/civogo"
)

func TestResolveNodePoolToScale(t *testing.T) {
	tests := []struct {
		name    string
		pools   []string
		search  string
		want    string
		wantErr string
	}{
		{
			name:   "full ID",
			pools:  []string{"aaaaaa-1111", "bbbbbb-2222"},
			search: "bbbbbb-2222",
			want:   "bbbbbb-2222",
		},
		{
			name:   "part of an ID",
			pools:  []string{"aaaaaa-1111", "bbbbbb-2222"},
			search: "bb-2222",
			want:   "bbbbbb-2222",
		},
		{
			name:   "exact ID wins over a longer ID listed first",
			pools:  []string{"worker-gpu", "my-worker", "worker"},
			search: "worker",
			want:   "worker",
		},
		{
			name:    "part of several IDs",
			pools:   []string{"worker-cpu", "worker-gpu"},
			search:  "worker",
			wantErr: "worker matches more than one node pool (worker-cpu, worker-gpu)",
		},
		{
			name:    "unknown ID",
			pools:   []string{"aaaaaa-1111"},
			search:  "zzzzzz",
			wantErr: "no node pool found matching zzzzzz",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pools := make([]civogo.RequiredPools, 0, len(tt.pools))
			for _, id := range tt.pools {
				pools = append(pools, civogo.RequiredPools{ID: id})
			}

			got, err := resolveNodePoolToScale(pools, tt.search)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("resolveNodePoolToScale(%q) = %q, %v, want error %q", tt.search, got, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveNodePoolToScale(%q) unexpected error: %v", tt.search, err)
			}
			if got != tt.want {
				t.Errorf("resolveNodePoolToScale(%q) = %q, want %q", tt.search, got, tt.want)
			}
		})
	}
}
