import { ENUMS } from './generated/shared.js';

/**
 * Enum danh mục dùng chung (FN-01..FN-05, ADR 0010) khai báo trong data/shared.json, dùng chung với backend Go.
 * Nhãn tiếng Việt nằm ở vi.catalog.
 */
export { ENUMS };
export type CropGroup = (typeof ENUMS.cropGroup)[number];
export type CropLifecycle = (typeof ENUMS.cropLifecycle)[number];
export type SeasonKind = (typeof ENUMS.seasonKind)[number];
export type SeasonStatus = (typeof ENUMS.seasonStatus)[number];
export type HarvestMode = (typeof ENUMS.harvestMode)[number];
export type YieldUnit = (typeof ENUMS.yieldUnit)[number];
export type MaterialGroup = (typeof ENUMS.materialGroup)[number];
export type FarmingStage = (typeof ENUMS.farmingStage)[number];
export type WorkUnit = (typeof ENUMS.workUnit)[number];
export type DeliveryPoint = (typeof ENUMS.deliveryPoint)[number];
export type ProcessStatus = (typeof ENUMS.processStatus)[number];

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
