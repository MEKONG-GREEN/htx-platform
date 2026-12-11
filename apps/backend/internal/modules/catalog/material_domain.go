package catalog

import (
	"slices"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// Nhóm vật tư theo lĩnh vực (Diệu chốt 10/12): Thức ăn, Vắc-xin/Thuốc chỉ dùng cho vật nuôi; vật nuôi dùng hai nhóm
// đó và Nhiên liệu. Cây trồng dùng mọi nhóm trừ hai nhóm của vật nuôi. Bản TypeScript: packages/shared/src/catalog.ts
// (materialGroupsFor), giữ hai nơi khớp nhau. Nhập kho, tồn kho, kiểm kê, báo cáo nhận mọi nhóm.
var materialGroupsByDomain = map[api.ProcessDomain][]api.MaterialGroup{
	api.ProcessDomainCrop: {api.MaterialGroupFertilizer, api.MaterialGroupPesticide, api.MaterialGroupSeed,
		api.MaterialGroupFuel, api.MaterialGroupCollection},
	api.ProcessDomainLivestock: {api.MaterialGroupFeed, api.MaterialGroupVetMedicine, api.MaterialGroupFuel},
}

// MaterialGroupAllowed trả nhóm vật tư dùng được cho quy trình, kế hoạch thuộc lĩnh vực domain.
func MaterialGroupAllowed(domain api.ProcessDomain, g api.MaterialGroup) bool {
	return slices.Contains(materialGroupsByDomain[domain], g)
}

// materialGroupLosesDomain cho biết đổi nhóm vật tư từ from sang to làm vật tư không còn dùng được cho một lĩnh vực
// trước đó dùng được (ví dụ Phân bón sang Thức ăn, Nhiên liệu sang Phân bón). Đổi trong cùng lĩnh vực thì false.
func materialGroupLosesDomain(from, to api.MaterialGroup) bool {
	for d := range materialGroupsByDomain {
		if MaterialGroupAllowed(d, from) && !MaterialGroupAllowed(d, to) {
			return true
		}
	}
	return false
}

// MaterialGroupMessage là câu báo lỗi khi vật tư sai lĩnh vực.
func MaterialGroupMessage(domain api.ProcessDomain) string {
	if domain == api.ProcessDomainLivestock {
		return "Vật nuôi chỉ dùng vật tư nhóm Thức ăn, Vắc-xin/Thuốc, Nhiên liệu"
	}
	return "Vật tư nhóm Thức ăn, Vắc-xin/Thuốc chỉ dùng cho vật nuôi"
}

// machineDomainMessage là câu báo lỗi khi bước quy trình gợi ý loại máy khác lĩnh vực của quy trình.
func machineDomainMessage(domain api.ProcessDomain) string {
	if domain == api.ProcessDomainLivestock {
		return "Quy trình vật nuôi chỉ dùng loại máy Chăn nuôi"
	}
	return "Quy trình cây trồng chỉ dùng loại máy Trồng trọt"
}
