import type { HarvestOverview } from '@htx/api-client';
import { formatNumber, vi } from '@htx/shared';
import { parseArea } from './area';
import { headsLeft, isLivestock, parseHeads } from './livestock';
import { harvestLeft, normalizeQty, showMoisture } from './production';

export interface HarvestFormValue {
  date: string;
  area: string;
  heads: string;
  quantity: string;
  moisture: string;
  reason: string;
}

/** Phần của đợt đang sửa, được trừ ra khỏi số đã thu. */
export interface HarvestEditing {
  areaHa?: string | undefined;
  headCount?: number | undefined;
}

/** Diện tích, số con còn chưa thu của kế hoạch (không kể đợt đang sửa). */
export const harvestRemaining = (data: HarvestOverview, editing?: HarvestEditing) => ({
  areaHa: harvestLeft(data.plan.areaHa, data.harvestedHa, editing?.areaHa ?? null),
  heads: headsLeft(data.plan.headCount ?? 0, data.headOut ?? 0, editing?.headCount ?? null),
});

const MOISTURE = /^\d{1,3}(\.\d{1,2})?$/;

function areaError(area: string, single: boolean, left: string): string | null {
  if (!area.trim()) return single ? vi.plan.err.area : null;
  const a = parseArea(area) ?? 0n;
  if (a <= 0n) return vi.plan.err.area;
  return single && a > (parseArea(left) ?? 0n) ? vi.harvest.err.areaOver(formatNumber(left)) : null;
}

function headsError(heads: string, left: number): string | null {
  const n = parseHeads(heads);
  if (n === null) return vi.harvest.out.err.heads;
  return n > left ? vi.harvest.out.err.over(formatNumber(String(left))) : null;
}

function moistureError(moisture: string): string | null {
  if (!moisture.trim()) return null;
  const m = normalizeQty(moisture);
  return MOISTURE.test(m) && Number(m) <= 100 ? null : vi.harvest.err.moisture;
}

/** Kiểm đợt thu trước khi lưu, cùng luật với máy chủ (production.checkHarvest), để mất mạng cũng báo ngay trên form. */
export function harvestErrors(
  v: HarvestFormValue,
  data: HarvestOverview,
  today: string,
  editing?: HarvestEditing,
): Record<string, string> {
  const { plan } = data;
  const left = harvestRemaining(data, editing);
  const livestock = isLivestock(plan);
  const found: Record<string, string | null> = {
    harvestedOn: v.date > today ? vi.harvest.err.future : null,
    quantity: (parseArea(v.quantity) ?? 0n) > 0n ? null : vi.harvest.err.quantity,
    areaHa: livestock ? null : areaError(v.area, plan.harvestMode === 'single', left.areaHa),
    headCount: livestock ? headsError(v.heads, left.heads) : null,
    moisturePct: showMoisture(plan) ? moistureError(v.moisture) : null,
    reason: plan.status === 'closed' && !v.reason.trim() ? vi.diary.reasonHint : null,
  };
  return Object.fromEntries(
    Object.entries(found).filter((e): e is [string, string] => e[1] !== null),
  );
}
