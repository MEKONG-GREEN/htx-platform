package catalog

import (
	"testing"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

func TestMaterialGroupLosesDomain(t *testing.T) {
	tests := []struct {
		from, to api.MaterialGroup
		want     bool
	}{
		{api.MaterialGroupFertilizer, api.MaterialGroupPesticide, false},
		{api.MaterialGroupFeed, api.MaterialGroupVetMedicine, false},
		{api.MaterialGroupFertilizer, api.MaterialGroupFuel, false},
		{api.MaterialGroupFeed, api.MaterialGroupFuel, false},
		{api.MaterialGroupFertilizer, api.MaterialGroupFeed, true},
		{api.MaterialGroupVetMedicine, api.MaterialGroupSeed, true},
		{api.MaterialGroupFuel, api.MaterialGroupFertilizer, true},
		{api.MaterialGroupFuel, api.MaterialGroupFeed, true},
		{api.MaterialGroupFuel, api.MaterialGroupFuel, false},
	}
	for _, tt := range tests {
		if got := materialGroupLosesDomain(tt.from, tt.to); got != tt.want {
			t.Errorf("%s → %s: %v, cần %v", tt.from, tt.to, got, tt.want)
		}
	}
}

func TestMaterialGroupAllowed(t *testing.T) {
	livestockOnly := map[api.MaterialGroup]bool{api.MaterialGroupFeed: true, api.MaterialGroupVetMedicine: true}
	for _, sg := range shared.MaterialGroupValues() {
		g := api.MaterialGroup(sg)
		if got, want := MaterialGroupAllowed(api.ProcessDomainCrop, g), !livestockOnly[g]; got != want {
			t.Errorf("cây trồng, nhóm %s: %v, cần %v", g, got, want)
		}
		want := livestockOnly[g] || g == api.MaterialGroupFuel
		if got := MaterialGroupAllowed(api.ProcessDomainLivestock, g); got != want {
			t.Errorf("vật nuôi, nhóm %s: %v, cần %v", g, got, want)
		}
	}
}
