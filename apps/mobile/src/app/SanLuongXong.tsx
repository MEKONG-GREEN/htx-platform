import { router, useLocalSearchParams } from 'expo-router';
import { formatArea, formatNumber, vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useHarvest } from '@/hooks/useProduction';
import { isLivestock, planAmount } from '@/logic/livestock';
import { dmy, qtyText } from '@/logic/production';

/** Màn ghi sản lượng xong (FN-16 B5): đã thu, tổng đến nay, dự kiến cả kế hoạch; xuất chuồng ghi số con. */
export default function SanLuongXong() {
  const { planId, qty, date, area, heads } = useLocalSearchParams<{
    planId: string;
    qty: string;
    date: string;
    area?: string;
    heads?: string;
  }>();
  const q = useHarvest(planId);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const { plan: p, totalQuantity, finished, headOut } = q.data;
  const livestock = isLivestock(p);
  const name = vi.plan.planRow(p.cropName, p.varietyName);
  const rows: [string, string][] = [];
  if (area) rows.push([vi.harvest.kvHarvested, formatArea(area)]);
  if (heads) rows.push([vi.harvest.kvHarvested, vi.plan.heads(formatNumber(heads))]);
  if (livestock)
    rows.push([vi.harvest.out.kvOut, vi.plan.heads(formatNumber(String(headOut ?? 0)))]);
  rows.push([vi.harvest.kvTotal, qtyText(totalQuantity, p.yieldUnit)]);
  rows.push([vi.harvest.kvExpected, qtyText(p.expectedYield, p.yieldUnit)]);
  const next = [...vi.harvest.nextSteps(name)];
  if (!finished)
    next.push(
      livestock
        ? vi.harvest.out.nextAuto(planAmount(p))
        : p.harvestMode === 'single'
          ? vi.harvest.nextAuto(formatArea(p.areaHa))
          : vi.harvest.nextFinish,
    );
  const t = livestock ? vi.harvest.out : vi.harvest;
  return (
    <DoneView
      bar={t.savedBar}
      title={vi.harvest.savedTitle(qtyText(qty, p.yieldUnit), dmy(date))}
      sub={name}
      rows={rows}
      next={next}
      primary={{
        title: t.back,
        onPress: () => router.replace({ pathname: '/DSSanLuong', params: { planId } }),
      }}
      secondary={
        finished
          ? undefined
          : {
              title: t.another,
              onPress: () => router.replace({ pathname: '/KhaiBaoSanLuong', params: { planId } }),
            }
      }
    />
  );
}
