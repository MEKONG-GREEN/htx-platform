import { router, useLocalSearchParams } from 'expo-router';
import { formatArea, vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useHarvest } from '@/hooks/useProduction';
import { dmy, qtyText } from '@/logic/production';

/** Màn ghi sản lượng xong (FN-16 B5): đã thu, tổng đến nay, dự kiến cả kế hoạch. */
export default function SanLuongXong() {
  const { planId, qty, date, area } = useLocalSearchParams<{
    planId: string;
    qty: string;
    date: string;
    area?: string;
  }>();
  const q = useHarvest(planId);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const { plan: p, totalQuantity, finished } = q.data;
  const name = vi.plan.planRow(p.cropName, p.varietyName);
  const rows: [string, string][] = [];
  if (area) rows.push([vi.harvest.kvHarvested, formatArea(area)]);
  rows.push([vi.harvest.kvTotal, qtyText(totalQuantity, p.yieldUnit)]);
  rows.push([vi.harvest.kvExpected, qtyText(p.expectedYield, p.yieldUnit)]);
  const next = [...vi.harvest.nextSteps(name)];
  if (!finished)
    next.push(
      p.harvestMode === 'single'
        ? vi.harvest.nextAuto(formatArea(p.areaHa))
        : vi.harvest.nextFinish,
    );
  return (
    <DoneView
      bar={vi.harvest.savedBar}
      title={vi.harvest.savedTitle(qtyText(qty, p.yieldUnit), dmy(date))}
      sub={name}
      rows={rows}
      next={next}
      primary={{
        title: vi.harvest.back,
        onPress: () => router.replace({ pathname: '/DSSanLuong', params: { planId } }),
      }}
      secondary={
        finished
          ? undefined
          : {
              title: vi.harvest.another,
              onPress: () => router.replace({ pathname: '/KhaiBaoSanLuong', params: { planId } }),
            }
      }
    />
  );
}
