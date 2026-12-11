import { ENUMS } from './generated/shared.js';

/**
 * Enum danh mục dùng chung (FN-01..FN-05, ADR 0010) khai báo trong data/shared.json, dùng chung với backend Go.
 * Nhãn tiếng Việt nằm ở vi.catalog.
 */
export { ENUMS };
export type CropLifecycle = (typeof ENUMS.cropLifecycle)[number];
export type SeasonKind = (typeof ENUMS.seasonKind)[number];
export type SeasonStatus = (typeof ENUMS.seasonStatus)[number];
export type HarvestMode = (typeof ENUMS.harvestMode)[number];
export type YieldUnit = (typeof ENUMS.yieldUnit)[number];
export type MaterialGroup = (typeof ENUMS.materialGroup)[number];
export type FarmingStage = (typeof ENUMS.farmingStage)[number];
export type WorkUnit = (typeof ENUMS.workUnit)[number];
export type MachineDomain = (typeof ENUMS.machineDomain)[number];
export type ProcessDomain = (typeof ENUMS.processDomain)[number];
export type PlanKind = (typeof ENUMS.planKind)[number];
export type DeliveryPoint = (typeof ENUMS.deliveryPoint)[number];
export type ProcessStatus = (typeof ENUMS.processStatus)[number];
export type ProcessStepKind = (typeof ENUMS.processStepKind)[number];
export type ProcessDayRef = (typeof ENUMS.processDayRef)[number];

/** Kế hoạch, nhật ký, sản lượng (FN-14..16, G4). */
export type PlanStatus = (typeof ENUMS.planStatus)[number];
export type SeasonPlanStatus = (typeof ENUMS.seasonPlanStatus)[number];
export type MachineSource = (typeof ENUMS.machineSource)[number];
export type DiaryStepStatus = (typeof ENUMS.diaryStepStatus)[number];

/** Kho vật tư (FN-17..19, G5). */
export type StockSource = (typeof ENUMS.stockSource)[number];
export type IssuePurpose = (typeof ENUMS.issuePurpose)[number];
export type PaymentStatus = (typeof ENUMS.paymentStatus)[number];
export type StocktakeReason = (typeof ENUMS.stocktakeReason)[number];

/** Dịch vụ, hợp đồng, thu gom, bảng giá (FN-20..24, G6). */
export type ServiceKind = (typeof ENUMS.serviceKind)[number];
export type ServiceStatus = (typeof ENUMS.serviceStatus)[number];
export type ContractStatus = (typeof ENUMS.contractStatus)[number];
export type CollectionStatus = (typeof ENUMS.collectionStatus)[number];
export type CollectionVehicle = (typeof ENUMS.collectionVehicle)[number];
export type WeighBatchStatus = (typeof ENUMS.weighBatchStatus)[number];
export type PriceTrend = (typeof ENUMS.priceTrend)[number];

/**
 * Nhóm vật tư theo lĩnh vực (Diệu chốt 10/12): Thức ăn, Vắc-xin/Thuốc chỉ dùng cho vật nuôi; vật nuôi dùng hai nhóm đó
 * và Nhiên liệu; cây trồng dùng mọi nhóm trừ hai nhóm của vật nuôi. Bản Go: apps/backend/internal/modules/catalog/
 * material_domain.go, giữ hai nơi khớp nhau. Nhập kho, tồn kho, kiểm kê, báo cáo nhận mọi nhóm.
 */
export const LIVESTOCK_ONLY_MATERIAL_GROUPS = [
  'feed',
  'vet_medicine',
] as const satisfies readonly MaterialGroup[];

const MATERIAL_GROUPS_BY_DOMAIN: Record<ProcessDomain, readonly MaterialGroup[]> = {
  crop: ['fertilizer', 'pesticide', 'seed', 'fuel', 'collection'],
  livestock: ['feed', 'vet_medicine', 'fuel'],
};

/** Nhóm vật tư dùng được cho quy trình, kế hoạch thuộc lĩnh vực (kế hoạch: theo loại kế hoạch crop | livestock). */
export function materialGroupsFor(domain: ProcessDomain | PlanKind): readonly MaterialGroup[] {
  return MATERIAL_GROUPS_BY_DOMAIN[domain];
}

/** Nhóm vật tư có dùng được cho lĩnh vực không. */
export function isMaterialGroupAllowed(
  domain: ProcessDomain | PlanKind,
  group: MaterialGroup,
): boolean {
  return MATERIAL_GROUPS_BY_DOMAIN[domain].includes(group);
}

/** Nhóm vật tư chỉ dùng cho vật nuôi. */
export function isLivestockOnlyMaterialGroup(group: MaterialGroup): boolean {
  return (LIVESTOCK_ONLY_MATERIAL_GROUPS as readonly MaterialGroup[]).includes(group);
}
